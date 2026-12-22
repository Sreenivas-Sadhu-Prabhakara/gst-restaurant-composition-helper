package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/gst-restaurant-composition-helper/internal/gst"
)

// maxBodyBytes caps every request body. A year of daily sales lines is well
// inside it.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no outbound request.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	today func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), today: func() time.Time {
		y, m, d := time.Now().Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/summary", s.handleSummary)
	s.mux.HandleFunc("GET /api/summary.csv", s.handleSummaryCSV)
	s.mux.HandleFunc("GET /api/sales.csv", s.handleExportSales)
	s.mux.HandleFunc("POST /api/bill-check", s.handleBillCheck)

	s.mux.HandleFunc("PUT /api/business", s.handlePutBusiness)
	s.mux.HandleFunc("PUT /api/params", s.handlePutParams)
	s.mux.HandleFunc("PUT /api/sale", s.handlePutSale)
	s.mux.HandleFunc("DELETE /api/sale", s.handleDeleteSale)
	s.mux.HandleFunc("PUT /api/itc", s.handlePutITC)
	s.mux.HandleFunc("DELETE /api/itc", s.handleDeleteITC)
	s.mux.HandleFunc("POST /api/sales.csv", s.handleImportSales)
}

// ---------- reads ----------

type stateResponse struct {
	Today       string          `json:"today"`
	DataFile    string          `json:"dataFile"`
	Business    gst.Business    `json:"business"`
	Params      gst.Params      `json:"params"`
	Defaults    gst.Params      `json:"defaults"`
	Sales       []gst.Sale      `json:"sales"`
	ITC         []gst.ITCEntry  `json:"itc"`
	Treatment   gst.Treatment   `json:"treatment"`
	Eligibility gst.Eligibility `json:"eligibility"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	from, _, label := gst.FinancialYear(today)
	out := stateResponse{Today: today.Format(time.DateOnly), DataFile: s.store.Path(), Defaults: gst.DefaultParams()}
	s.store.Read(func(reg *gst.Register) {
		out.Business = reg.Business
		out.Params = reg.Params
		out.Sales = append([]gst.Sale{}, reg.Sales...)
		out.ITC = append([]gst.ITCEntry{}, reg.ITC...)
		out.Treatment = gst.Determine(reg.Business, reg.Params, today)
		out.Eligibility = gst.CheckComposition(reg.Business, reg.Params, reg.TurnoverBetween(from, today), label, today)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) summary(r *http.Request) (gst.Summary, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("month"))
	month := s.today()
	if raw != "" {
		var err error
		if month, err = gst.ParseMonth(raw); err != nil {
			return gst.Summary{}, err
		}
	}
	var out gst.Summary
	s.store.Read(func(reg *gst.Register) { out = reg.Summarise(month) })
	return out, nil
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	out, err := s.summary(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSummaryCSV(w http.ResponseWriter, r *http.Request) {
	out, err := s.summary(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gst-summary-%s.csv"`, out.From[:7]))
	// Headers are gone with the first byte; a failed write can only stop, and
	// nothing is lost — the summary is recomputed on the next download.
	_ = gst.WriteSummaryCSV(w, out)
}

func (s *Server) handleExportSales(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="sales-register.csv"`)
	s.store.Read(func(reg *gst.Register) { _ = gst.WriteSalesCSV(w, reg.Sales) })
}

func (s *Server) handleBillCheck(w http.ResponseWriter, r *http.Request) {
	var in gst.Bill
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var t gst.Treatment
	s.store.Read(func(reg *gst.Register) { t = gst.Determine(reg.Business, reg.Params, s.today()) })
	out, err := gst.CheckBill(in, t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePutBusiness(w http.ResponseWriter, r *http.Request) {
	var in gst.Business
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Normalise()
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *gst.Register) error { reg.Business = in; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutParams(w http.ResponseWriter, r *http.Request) {
	var in gst.Params
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *gst.Register) error { reg.Params = in; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutSale(w http.ResponseWriter, r *http.Request) {
	var in gst.Sale
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved gst.Sale
	if err := s.store.Write(func(reg *gst.Register) error {
		var err error
		saved, err = reg.PutSale(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteSale(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *gst.Register) error {
		if !reg.RemoveSale(id) {
			return fmt.Errorf("there is no sale %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutITC(w http.ResponseWriter, r *http.Request) {
	var in gst.ITCEntry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved gst.ITCEntry
	if err := s.store.Write(func(reg *gst.Register) error {
		var err error
		saved, err = reg.PutITC(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteITC(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if err := s.store.Write(func(reg *gst.Register) error {
		if !reg.RemoveITC(month) {
			return fmt.Errorf("there is no credit entered for %q", month)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": month})
}

type importResponse struct {
	Mode     string   `json:"mode"`
	Imported int      `json:"imported"`
	Sales    int      `json:"sales"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImportSales(w http.ResponseWriter, r *http.Request) {
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	if mode != "merge" && mode != "replace" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	var operatorPays bool
	s.store.Read(func(reg *gst.Register) { operatorPays = !gst.SpecifiedPremises(reg.Business, reg.Params) })
	imported, warnings, err := gst.ReadSalesCSV(strings.NewReader(string(body)), operatorPays)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if mode == "replace" && len(imported) == 0 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("no sale in that file could be read, so your register was not replaced. %s", strings.Join(warnings, "; ")))
		return
	}
	out := importResponse{Mode: mode, Imported: len(imported), Warnings: append([]string{}, warnings...)}

	if mode == "replace" {
		err = s.store.ReplaceSales(imported)
	} else {
		err = s.store.Write(func(reg *gst.Register) error {
			for _, sale := range imported {
				sale.ID = ""
				if _, err := reg.PutSale(sale); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.store.Read(func(reg *gst.Register) { out.Sales = len(reg.Sales) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
