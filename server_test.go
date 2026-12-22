package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/gst-restaurant-composition-helper/internal/gst"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>ok</title>")}}
	s := NewServer(store, ui)
	s.today = func() time.Time { return time.Date(2026, time.November, 20, 0, 0, 0, 0, time.UTC) }
	return s, path
}

func call(t *testing.T, s *Server, method, target, body string, wantStatus int) []byte {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s", method, target, rec.Code, wantStatus, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func TestEndToEnd(t *testing.T) {
	s, path := newTestServer(t)

	call(t, s, "GET", "/", "", http.StatusOK)

	var st stateResponse
	json.Unmarshal(call(t, s, "PUT", "/api/business",
		`{"name":"Annapoorna Mess","kind":"standalone","scheme":"regular","state":"other","prevFYTurnover":800000000,"sellsViaAggregator":true}`, http.StatusOK), &st)
	if st.Treatment.RateBps != 500 || !st.Eligibility.Eligible || st.Eligibility.FYLabel != "2026-27" {
		t.Fatalf("state after business: %+v", st)
	}

	call(t, s, "PUT", "/api/sale", `{"date":"2026-11-01","channel":"dine-in","amount":4200000}`, http.StatusOK)
	call(t, s, "PUT", "/api/sale", `{"date":"2026-11-02","channel":"aggregator","aggregator":"Swiggy","amount":2000000}`, http.StatusOK)
	call(t, s, "PUT", "/api/sale", `{"date":"2026-11-02","amount":-1}`, http.StatusBadRequest)
	call(t, s, "PUT", "/api/sale", `{"date":"2026-11-02","amount":1,"surprise":true}`, http.StatusBadRequest)

	var sum gst.Summary
	json.Unmarshal(call(t, s, "GET", "/api/summary?month=2026-11", "", http.StatusOK), &sum)
	if sum.Output.CGST != 105000 || sum.ECOTotal != 2000000 {
		t.Fatalf("summary: %+v", sum)
	}
	call(t, s, "GET", "/api/summary?month=November", "", http.StatusBadRequest)

	csv := string(call(t, s, "GET", "/api/summary.csv?month=2026-11", "", http.StatusOK))
	if !strings.Contains(csv, "3.1.1(ii)") {
		t.Errorf("summary CSV: %s", csv)
	}

	// state reflects the year-to-date turnover from the register
	json.Unmarshal(call(t, s, "GET", "/api/state", "", http.StatusOK), &st)
	if st.Eligibility.FYToDate != 6200000 || len(st.Sales) != 2 {
		t.Errorf("fy to date %d, sales %d", st.Eligibility.FYToDate, len(st.Sales))
	}

	call(t, s, "DELETE", "/api/sale?id="+st.Sales[0].ID, "", http.StatusOK)
	call(t, s, "DELETE", "/api/sale?id=nope", "", http.StatusNotFound)

	// the file is on disk, owner-only
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file: %v %v", info, err)
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *gst.Register) {
		if r.Business.Name != "Annapoorna Mess" || len(r.Sales) != 1 {
			t.Errorf("reloaded: %+v", r)
		}
	})
}

func TestBillCheckFollowsTreatment(t *testing.T) {
	s, _ := newTestServer(t)
	var c gst.BillCheck
	json.Unmarshal(call(t, s, "POST", "/api/bill-check", `{"foodSubtotal":100000,"chargedCgst":9000,"chargedSgst":9000}`, http.StatusOK), &c)
	if c.OK || c.Difference != 13000 {
		t.Errorf("18%% on a 5%% restaurant: %+v", c)
	}
	call(t, s, "PUT", "/api/business", `{"kind":"standalone","scheme":"composition"}`, http.StatusOK)
	json.Unmarshal(call(t, s, "POST", "/api/bill-check", `{"foodSubtotal":100000,"chargedCgst":2500,"chargedSgst":2500}`, http.StatusOK), &c)
	if c.OK || !strings.Contains(c.Verdict, "must not charge GST") {
		t.Errorf("composition: %+v", c)
	}
}

func TestParamsAndITC(t *testing.T) {
	s, _ := newTestServer(t)
	p := gst.DefaultParams()
	p.StandardRateBps = 501
	body, _ := json.Marshal(p)
	call(t, s, "PUT", "/api/params", string(body), http.StatusBadRequest)
	p.StandardRateBps = 600
	body, _ = json.Marshal(p)
	var st stateResponse
	json.Unmarshal(call(t, s, "PUT", "/api/params", string(body), http.StatusOK), &st)
	if st.Treatment.RateBps != 600 || st.Defaults.StandardRateBps != 500 {
		t.Errorf("edited rate should apply, defaults stay: %+v", st.Treatment)
	}
	call(t, s, "PUT", "/api/itc", `{"month":"2026-11","cgst":100}`, http.StatusOK)
	call(t, s, "PUT", "/api/itc", `{"month":"11/2026"}`, http.StatusBadRequest)
	call(t, s, "DELETE", "/api/itc?month=2026-11", "", http.StatusOK)
	call(t, s, "DELETE", "/api/itc?month=2026-11", "", http.StatusNotFound)
	call(t, s, "PUT", "/api/business", `{"kind":"bar"}`, http.StatusBadRequest)
}

func TestImportMergeAndReplace(t *testing.T) {
	s, _ := newTestServer(t)
	call(t, s, "PUT", "/api/sale", `{"date":"2026-10-01","amount":100}`, http.StatusOK)
	file := "date,channel,amount\n2026-11-01,dine-in,\"1,000\"\nbad,dine-in,5\n"
	var out importResponse
	json.Unmarshal(call(t, s, "POST", "/api/sales.csv?mode=merge", file, http.StatusOK), &out)
	if out.Imported != 1 || out.Sales != 2 || len(out.Warnings) != 1 {
		t.Errorf("merge: %+v", out)
	}
	json.Unmarshal(call(t, s, "POST", "/api/sales.csv?mode=replace", file, http.StatusOK), &out)
	if out.Sales != 1 {
		t.Errorf("replace: %+v", out)
	}
	call(t, s, "POST", "/api/sales.csv?mode=wipe", file, http.StatusBadRequest)
	call(t, s, "POST", "/api/sales.csv?mode=replace", "date,amount\nbad,5\n", http.StatusBadRequest)
	if left := string(call(t, s, "GET", "/api/sales.csv", "", http.StatusOK)); !strings.Contains(left, "2026-11-01") {
		t.Errorf("a file with no readable line must not empty the register: %s", left)
	}
	call(t, s, "POST", "/api/sales.csv", "", http.StatusBadRequest)

	exported := string(call(t, s, "GET", "/api/sales.csv", "", http.StatusOK))
	if !strings.Contains(exported, "2026-11-01,dine-in,food,1000.00,no") {
		t.Errorf("export: %s", exported)
	}
}

func TestOpenStoreRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(path, []byte("{not json"), 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Error("a corrupt data file must not be silently replaced")
	}
	os.WriteFile(path, nil, 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Error("an empty data file is a lost register, not a new one")
	}
}
