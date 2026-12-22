package gst

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Channel is how the food reached the customer.
type Channel string

const (
	DineIn      Channel = "dine-in"
	Takeaway    Channel = "takeaway"
	OwnDelivery Channel = "own-delivery"
	Aggregator  Channel = "aggregator" // through an e-commerce operator
	Catering    Channel = "catering"
)

// Category separates what GST taxes from what it does not.
type Category string

const (
	Food   Category = "food"   // food and non-alcoholic drink: restaurant service
	Liquor Category = "liquor" // alcoholic liquor for human consumption: outside GST
)

// Sale is one line of the sales register: usually a day's total for one
// channel from the billing machine, or one invoice to a business customer.
type Sale struct {
	ID              string   `json:"id"`
	Date            string   `json:"date"` // YYYY-MM-DD
	Channel         Channel  `json:"channel"`
	Category        Category `json:"category"`
	Aggregator      string   `json:"aggregator"`      // operator name, for aggregator sales
	AggregatorGSTIN string   `json:"aggregatorGstin"` // operator's GSTIN, for the return
	RecipientGSTIN  string   `json:"recipientGstin"`  // customer's GSTIN, for a B2B invoice
	Amount          Paise    `json:"amount"`
	TaxInclusive    bool     `json:"taxInclusive"` // the amount already has GST in it
	Note            string   `json:"note"`
}

// ITCEntry is the input tax credit available for one month, as shown in the
// owner's GSTR-2B and books. The three heads count only at the
// specified-premises rate; SameLine counts only at 5%, from SameLineCreditFrom.
type ITCEntry struct {
	Month string `json:"month"` // YYYY-MM
	CGST  Paise  `json:"cgst"`
	SGST  Paise  `json:"sgst"`
	IGST  Paise  `json:"igst"`
	Note  string `json:"note"`

	SameLine SameLine `json:"sameLine,omitzero"`
}

// SameLine is the tax charged on the two bought-in services that a 5% supplier
// may take credit on. Value is needed only for Catering, which has a cap.
type SameLine struct {
	Restaurant Tax `json:"restaurant"` // from another restaurant, not at specified premises
	Catering   Tax `json:"catering"`   // from another caterer, tax as charged
	Brought    Tax `json:"brought"`    // left over from the month before
}

// Allowed is the credit after the cap, and the tax the cap leaves out.
func (s SameLine) Allowed() (credit Credit, overCap Paise) {
	limit := TaxAt(s.Catering.Value, SameLineCapHalfBps)
	c, sg := min(s.Catering.CGST, limit), min(s.Catering.SGST, limit)
	return Credit{CGST: s.Restaurant.CGST + c + s.Brought.CGST, SGST: s.Restaurant.SGST + sg + s.Brought.SGST},
		s.Catering.CGST - c + s.Catering.SGST - sg
}

func (s SameLine) validate(month time.Time) error {
	if s == (SameLine{}) {
		return nil
	}
	if month.Before(SameLineCreditFrom) {
		return fmt.Errorf("credit on bought-in restaurant service or catering is allowed only from %s", SameLineCreditFrom.Format("2 January 2006"))
	}
	if month.Equal(SameLineCreditFrom) && s.Brought != (Tax{}) {
		return fmt.Errorf("nothing can be left over from before %s: no credit was allowed at 5%% then", SameLineCreditFrom.Format("January 2006"))
	}
	for _, t := range []Tax{s.Restaurant, s.Catering, s.Brought} {
		for _, v := range []Paise{t.Value, t.CGST, t.SGST} {
			if v < 0 {
				return errNegative
			}
			if v > MaxEntry {
				return fmt.Errorf("%s is larger than this tool handles", v)
			}
		}
	}
	if s.Catering.Value == 0 && s.Catering.CGST+s.Catering.SGST > 0 {
		return fmt.Errorf("enter what the other caterer charged before tax: the credit is capped at 5%% of it")
	}
	return nil
}

// Register is everything in the data file.
type Register struct {
	Business Business   `json:"business"`
	Params   Params     `json:"params"`
	Sales    []Sale     `json:"sales"`
	ITC      []ITCEntry `json:"itc"`
	NextID   int        `json:"nextId"`
}

// New is an empty register with the default figures.
func New() *Register {
	r := &Register{Params: DefaultParams(), Sales: []Sale{}, ITC: []ITCEntry{}}
	r.Business.Normalise()
	return r
}

// Normalise fixes up a register read from disk: defaults for anything left
// out, and rows in date order.
func (r *Register) Normalise() {
	r.Business.Normalise()
	if r.Params == (Params{}) {
		r.Params = DefaultParams()
	}
	if r.Sales == nil {
		r.Sales = []Sale{}
	}
	if r.ITC == nil {
		r.ITC = []ITCEntry{}
	}
	for _, s := range r.Sales {
		if n, err := strconv.Atoi(strings.TrimPrefix(s.ID, "S")); err == nil && n >= r.NextID {
			r.NextID = n + 1
		}
	}
	slices.SortStableFunc(r.Sales, func(a, b Sale) int { return strings.Compare(a.Date, b.Date) })
	slices.SortFunc(r.ITC, func(a, b ITCEntry) int { return strings.Compare(a.Month, b.Month) })
}

// ParseDay reads YYYY-MM-DD.
func ParseDay(raw string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (use YYYY-MM-DD)", raw)
	}
	return t, nil
}

// ParseMonth reads YYYY-MM.
func ParseMonth(raw string) (time.Time, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a month (use YYYY-MM)", raw)
	}
	return t, nil
}

// clean validates a sale and puts it in canonical form. operatorPays is
// Treatment.OperatorPays for this business.
func (s Sale) clean(operatorPays bool) (Sale, error) {
	day, err := ParseDay(s.Date)
	if err != nil {
		return s, err
	}
	s.Date = day.Format(time.DateOnly)
	if s.Channel == "" {
		s.Channel = DineIn
	}
	switch s.Channel {
	case DineIn, Takeaway, OwnDelivery, Aggregator, Catering:
	default:
		return s, fmt.Errorf("%q is not a channel: use dine-in, takeaway, own-delivery, aggregator or catering", s.Channel)
	}
	if s.Category == "" {
		s.Category = Food
	}
	if s.Category != Food && s.Category != Liquor {
		return s, fmt.Errorf("%q is not a category: use food or liquor", s.Category)
	}
	if s.Amount < 0 {
		return s, errNegative
	}
	if s.Amount == 0 {
		return s, fmt.Errorf("the sale on %s has no amount", s.Date)
	}
	if s.Amount > MaxEntry {
		return s, fmt.Errorf("%s is more than one entry can hold — split it across days", s.Amount)
	}
	s.Aggregator = strings.TrimSpace(s.Aggregator)
	s.Note = strings.TrimSpace(s.Note)
	if s.AggregatorGSTIN, err = CheckGSTIN(s.AggregatorGSTIN); err != nil {
		return s, fmt.Errorf("operator GSTIN: %w", err)
	}
	if s.RecipientGSTIN, err = CheckGSTIN(s.RecipientGSTIN); err != nil {
		return s, fmt.Errorf("customer GSTIN: %w", err)
	}
	if s.Channel == Aggregator {
		if s.Aggregator == "" {
			return s, fmt.Errorf("an aggregator sale needs the operator's name")
		}
		if s.RecipientGSTIN != "" && operatorPays {
			return s, fmt.Errorf("an aggregator sale is reported against the operator, not a customer GSTIN")
		}
		if s.Category == Liquor {
			return s, fmt.Errorf("liquor through an aggregator is not something this tool models")
		}
	} else {
		s.Aggregator, s.AggregatorGSTIN = "", ""
	}
	if s.Category == Liquor {
		s.TaxInclusive, s.RecipientGSTIN = false, ""
	}
	return s, nil
}

// PutSale adds a sale, or replaces the one with the same ID.
func (r *Register) PutSale(in Sale) (Sale, error) {
	s, err := in.clean(!SpecifiedPremises(r.Business, r.Params))
	if err != nil {
		return in, err
	}
	if s.ID == "" {
		s.ID = fmt.Sprintf("S%05d", r.NextID)
		r.NextID++
		r.Sales = append(r.Sales, s)
	} else if i := r.saleIndex(s.ID); i >= 0 {
		r.Sales[i] = s
	} else {
		return in, fmt.Errorf("there is no sale %q to change", s.ID)
	}
	slices.SortStableFunc(r.Sales, func(a, b Sale) int { return strings.Compare(a.Date, b.Date) })
	return s, nil
}

// RemoveSale deletes a sale by ID.
func (r *Register) RemoveSale(id string) bool {
	i := r.saleIndex(id)
	if i < 0 {
		return false
	}
	r.Sales = slices.Delete(r.Sales, i, i+1)
	return true
}

func (r *Register) saleIndex(id string) int {
	return slices.IndexFunc(r.Sales, func(s Sale) bool { return s.ID == id })
}

// PutITC sets the credit for a month, replacing any earlier figure.
func (r *Register) PutITC(in ITCEntry) (ITCEntry, error) {
	m, err := ParseMonth(in.Month)
	if err != nil {
		return in, err
	}
	in.Month = m.Format("2006-01")
	in.Note = strings.TrimSpace(in.Note)
	for _, v := range []Paise{in.CGST, in.SGST, in.IGST} {
		if v < 0 {
			return in, errNegative
		}
		if v > MaxEntry {
			return in, fmt.Errorf("%s is larger than this tool handles", v)
		}
	}
	if err := in.SameLine.validate(m); err != nil {
		return in, err
	}
	if i := slices.IndexFunc(r.ITC, func(e ITCEntry) bool { return e.Month == in.Month }); i >= 0 {
		r.ITC[i] = in
	} else {
		r.ITC = append(r.ITC, in)
	}
	slices.SortFunc(r.ITC, func(a, b ITCEntry) int { return strings.Compare(a.Month, b.Month) })
	return in, nil
}

// RemoveITC deletes a month's credit.
func (r *Register) RemoveITC(month string) bool {
	i := slices.IndexFunc(r.ITC, func(e ITCEntry) bool { return e.Month == month })
	if i < 0 {
		return false
	}
	r.ITC = slices.Delete(r.ITC, i, i+1)
	return true
}

// FinancialYear returns the Indian financial year (1 April – 31 March) that
// contains day, and its label such as "2026-27".
func FinancialYear(day time.Time) (from, to time.Time, label string) {
	y := day.Year()
	if day.Month() < time.April {
		y--
	}
	from = time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC)
	to = time.Date(y+1, time.March, 31, 0, 0, 0, 0, time.UTC)
	return from, to, fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// TurnoverBetween is aggregate turnover from the register for a span of days
// (inclusive): every sale, taxable or not, through any channel, without tax.
// Aggregator sales count — they are the restaurant's supplies even though the
// operator pays the tax on them.
func (r *Register) TurnoverBetween(from, to time.Time) Paise {
	t := Determine(r.Business, r.Params, to)
	var total Paise
	for _, s := range r.Sales {
		day, err := ParseDay(s.Date)
		if err != nil || day.Before(from) || day.After(to) {
			continue
		}
		total += valueOf(s, t)
	}
	return total
}

// valueOf is a sale's value without tax. A composition bill has no tax in it;
// an aggregator's figure, if it includes tax, includes the operator's tax where
// the operator pays it, and the restaurant's own where it does not.
func valueOf(s Sale, t Treatment) Paise {
	switch {
	case !s.TaxInclusive || s.Category == Liquor:
		return s.Amount
	case s.Channel == Aggregator && t.OperatorPays:
		v, _ := BackOut(s.Amount, t.ECORateBps)
		return v
	case t.Scheme == Composition:
		return s.Amount
	}
	v, _ := BackOut(s.Amount, t.RateBps)
	return v
}
