package gst

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

const customerGSTIN = "29ABCDE1234F1ZW" // made up, with a valid check character

func mustMonth(t *testing.T, s string) time.Time {
	t.Helper()
	m, err := ParseMonth(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func mustPut(t *testing.T, r *Register, s Sale) Sale {
	t.Helper()
	out, err := r.PutSale(s)
	if err != nil {
		t.Fatalf("PutSale(%+v): %v", s, err)
	}
	return out
}

// workedExample is the November register used in the README and docs.
func workedExample(t *testing.T) *Register {
	r := New()
	r.Business = Business{Kind: Standalone, Scheme: Regular, SellsViaAggregator: true, ServesLiquor: true}
	mustPut(t, r, Sale{Date: "2026-11-01", Channel: DineIn, Amount: Rupees(42_000)})
	mustPut(t, r, Sale{Date: "2026-11-01", Channel: DineIn, Category: Liquor, Amount: Rupees(15_000)})
	mustPut(t, r, Sale{Date: "2026-11-02", Channel: Takeaway, Amount: Rupees(10_500), TaxInclusive: true})
	mustPut(t, r, Sale{Date: "2026-11-03", Channel: Aggregator, Aggregator: "Swiggy", Amount: Rupees(20_000)})
	mustPut(t, r, Sale{Date: "2026-11-10", Channel: Catering, RecipientGSTIN: customerGSTIN, Amount: Rupees(50_000)})
	mustPut(t, r, Sale{Date: "2026-12-01", Channel: DineIn, Amount: Rupees(999)})
	return r
}

func TestSummariseRegularMonth(t *testing.T) {
	r := workedExample(t)
	s := r.Summarise(mustMonth(t, "2026-11"))
	if s.Period != "2026-11" || s.From != "2026-11-01" || s.To != "2026-11-30" || s.Entries != 5 {
		t.Fatalf("period: %+v", s)
	}
	if s.B2C != (Tax{Value: Rupees(52_000), CGST: Rupees(1_300), SGST: Rupees(1_300)}) {
		t.Errorf("B2C: %+v", s.B2C)
	}
	if len(s.B2B) != 1 || s.B2B[0].GSTIN != customerGSTIN || s.B2B[0].CGST != Rupees(1_250) {
		t.Errorf("B2B: %+v", s.B2B)
	}
	if s.ECOTotal != Rupees(20_000) || len(s.ECO) != 1 || s.ECO[0].Operator != "Swiggy" {
		t.Errorf("ECO: %+v", s.ECO)
	}
	if s.NonGST != Rupees(15_000) {
		t.Errorf("non-GST: %s", s.NonGST)
	}
	want := Tax{Value: Rupees(1_02_000), CGST: Rupees(2_550), SGST: Rupees(2_550)}
	if s.Output != want {
		t.Errorf("output %+v, want %+v", s.Output, want)
	}
	if s.Cash.CGST != Rupees(2_550) || s.Cash.SGST != Rupees(2_550) {
		t.Errorf("cash: %+v", s.Cash)
	}
	forms := map[string]bool{}
	for _, row := range s.Returns {
		forms[row.Form+" "+row.Table] = true
	}
	for _, need := range []string{"GSTR-1 4A (B2B)", "GSTR-1 7 (B2C others)", "GSTR-1 8 (non-GST)", "GSTR-3B 3.1(a)", "GSTR-3B 3.1(e)", "GSTR-3B 3.1.1(ii)", "GSTR-3B 6.1"} {
		if !forms[need] {
			t.Errorf("missing return row %s in %v", need, forms)
		}
	}
	if forms["GSTR-3B 4(A)"] {
		t.Error("a 5% restaurant has no ITC row")
	}
	if len(s.Dues) != 2 || s.Dues[0].Date != "2026-12-11" || s.Dues[1].Date != "2026-12-20" {
		t.Errorf("dues: %+v", s.Dues)
	}
}

func TestSummariseIgnoresITCAtFivePercent(t *testing.T) {
	r := workedExample(t)
	if _, err := r.PutITC(ITCEntry{Month: "2026-11", CGST: Rupees(1_000)}); err != nil {
		t.Fatal(err)
	}
	s := r.Summarise(mustMonth(t, "2026-11"))
	if s.Cash.CGST != Rupees(2_550) {
		t.Errorf("ITC must not reduce cash at 5%%: %+v", s.Cash)
	}
	if !anyContains(s.Warnings, "At 5% it is ignored") {
		t.Errorf("warnings: %v", s.Warnings)
	}
}

func TestSummariseSpecifiedPremisesWithITC(t *testing.T) {
	r := New()
	r.Business = Business{Kind: HotelRestaurant, Scheme: Regular, HotelMaxUnitValuePrevFY: Rupees(9_000)}
	mustPut(t, r, Sale{Date: "2026-11-05", Amount: Rupees(1_00_000)})
	mustPut(t, r, Sale{Date: "2026-11-06", Channel: Aggregator, Aggregator: "Zomato", Amount: Rupees(11_800), TaxInclusive: true})
	if _, err := r.PutITC(ITCEntry{Month: "2026-11", CGST: Rupees(2_000), SGST: Rupees(12_000), IGST: Rupees(3_000)}); err != nil {
		t.Fatal(err)
	}
	s := r.Summarise(mustMonth(t, "2026-11"))
	// ₹1,00,000 dine-in and ₹10,000 through Zomato, both the restaurant's own 18%
	if s.Output != (Tax{Value: Rupees(1_10_000), CGST: Rupees(9_900), SGST: Rupees(9_900)}) || s.B2C != s.Output {
		t.Fatalf("18%% output: %+v", s.Output)
	}
	if s.ECOTotal != Rupees(10_000) || s.ECO[0].CGST != Rupees(900) {
		t.Errorf("the Zomato sale carries ₹1,800 of the restaurant's own tax: %+v", s.ECO)
	}
	for _, row := range s.Returns {
		if strings.Contains(row.Table, "9(5)") || row.Table == "3.1.1(ii)" {
			t.Errorf("a specified-premises restaurant has no s. 9(5) row: %+v", row)
		}
		if strings.Contains(row.Table, "s. 52") && row.Tax != (Tax{Value: Rupees(10_000), CGST: Rupees(900), SGST: Rupees(900)}) {
			t.Errorf("s. 52 row: %+v", row)
		}
	}
	if !anyContains(s.Warnings, "tax is still due") {
		t.Errorf("the owner must be told that earlier figures were short: %v", s.Warnings)
	}
	var csv bytes.Buffer
	if err := WriteSummaryCSV(&csv, s); err != nil || !strings.Contains(csv.String(), "Zomato,10000.00,900.00,900.00") {
		t.Errorf("CSV: %v\n%s", err, csv.String())
	}
	if s.Cash.CGST != Rupees(4_900) || s.Cash.SGST != 0 {
		t.Errorf("cash: %+v", s.Cash)
	}
	if s.CreditLeft != (Credit{SGST: Rupees(2_100)}) {
		t.Errorf("left: %+v", s.CreditLeft)
	}
}

func TestSetOff(t *testing.T) {
	cases := []struct {
		out        Tax
		credit     Credit
		used, left Credit
		cash       Tax
	}{
		// IGST aimed at the head its own credit cannot cover
		{Tax{CGST: 9000, SGST: 9000}, Credit{CGST: 2000, SGST: 12000, IGST: 3000},
			Credit{CGST: 2000, SGST: 9000, IGST: 3000}, Credit{SGST: 3000}, Tax{CGST: 4000}},
		// IGST must still be used first even when own credit would cover it
		{Tax{CGST: 1000, SGST: 1000}, Credit{CGST: 1000, SGST: 1000, IGST: 500},
			Credit{CGST: 500, SGST: 1000, IGST: 500}, Credit{CGST: 500}, Tax{}},
		// more IGST than liability carries forward
		{Tax{CGST: 100, SGST: 100}, Credit{IGST: 500},
			Credit{IGST: 200}, Credit{IGST: 300}, Tax{}},
		// no credit at all
		{Tax{CGST: 700, SGST: 700}, Credit{}, Credit{}, Credit{}, Tax{CGST: 700, SGST: 700}},
		// CGST credit never pays SGST
		{Tax{CGST: 100, SGST: 100}, Credit{CGST: 1000}, Credit{CGST: 100}, Credit{CGST: 900}, Tax{SGST: 100}},
	}
	for i, c := range cases {
		used, left, cash := SetOff(c.out, c.credit)
		if used != c.used || left != c.left || cash != c.cash {
			t.Errorf("case %d: used %+v left %+v cash %+v", i, used, left, cash)
		}
		if used.CGST+used.SGST+used.IGST+cash.CGST+cash.SGST != c.out.CGST+c.out.SGST {
			t.Errorf("case %d: credit used plus cash does not equal output", i)
		}
	}
}

func TestSummariseCompositionQuarter(t *testing.T) {
	r := New()
	r.Business = Business{Kind: Standalone, Scheme: Composition}
	for _, d := range []string{"2026-10-15", "2026-11-15", "2026-12-15"} {
		mustPut(t, r, Sale{Date: d, Amount: Rupees(1_00_000), TaxInclusive: true})
	}
	mustPut(t, r, Sale{Date: "2026-11-20", Channel: Aggregator, Aggregator: "Swiggy", Amount: Rupees(50_000)})
	mustPut(t, r, Sale{Date: "2027-01-01", Amount: Rupees(1)})
	s := r.Summarise(mustMonth(t, "2026-11"))
	if s.Period != "2026-10 to 2026-12" || s.From != "2026-10-01" || s.To != "2026-12-31" {
		t.Fatalf("quarter: %s %s %s", s.Period, s.From, s.To)
	}
	if s.Composition != (Tax{Value: Rupees(3_00_000), CGST: Rupees(7_500), SGST: Rupees(7_500)}) {
		t.Errorf("composition: %+v", s.Composition)
	}
	if s.Cash.CGST != Rupees(7_500) || len(s.Dues) != 1 || s.Dues[0].Form != "CMP-08" || s.Dues[0].Date != "2027-01-18" {
		t.Errorf("cash %+v dues %+v", s.Cash, s.Dues)
	}
	if !anyContains(s.Warnings, "operator pays the tax") {
		t.Errorf("warnings: %v", s.Warnings)
	}
}

func TestSummariseEmptyPeriod(t *testing.T) {
	s := New().Summarise(mustMonth(t, "2027-03"))
	if s.Entries != 0 || !anyContains(s.Warnings, "nil return") || s.Dues[1].Date != "2027-04-20" {
		t.Errorf("%+v", s)
	}
}

func TestPeriodForJanuaryQuarter(t *testing.T) {
	from, to := PeriodFor(Composition, mustMonth(t, "2027-02"))
	if from.Format(time.DateOnly) != "2027-01-01" || to.Format(time.DateOnly) != "2027-03-31" {
		t.Errorf("%s %s", from, to)
	}
}

func TestFinancialYearAndTurnover(t *testing.T) {
	day, _ := ParseDay("2027-02-10")
	from, to, label := FinancialYear(day)
	if from.Format(time.DateOnly) != "2026-04-01" || to.Format(time.DateOnly) != "2027-03-31" || label != "2026-27" {
		t.Errorf("%s %s %s", from, to, label)
	}
	day, _ = ParseDay("2026-04-01")
	if _, _, label := FinancialYear(day); label != "2026-27" {
		t.Errorf("1 April starts the year: %s", label)
	}
	r := workedExample(t)
	// 42,000 + 15,000 liquor + 10,000 (ex tax) + 20,000 aggregator + 50,000 + 999
	if got := r.TurnoverBetween(from, to); got != Rupees(1_37_999) {
		t.Errorf("aggregate turnover %s", got)
	}
}

func TestPutSaleValidation(t *testing.T) {
	r := New()
	bad := []Sale{
		{Date: "2026-13-01", Amount: 100},
		{Date: "2026-11-01", Amount: 0},
		{Date: "2026-11-01", Amount: -5},
		{Date: "2026-11-01", Amount: 100, Channel: "drone"},
		{Date: "2026-11-01", Amount: 100, Category: "tobacco"},
		{Date: "2026-11-01", Amount: 100, Channel: Aggregator},
		{Date: "2026-11-01", Amount: 100, RecipientGSTIN: "123"},
		{Date: "2026-11-01", Amount: MaxEntry + 1},
		{Date: "2026-11-01", Amount: 100, Channel: Aggregator, Aggregator: "Swiggy", Category: Liquor},
	}
	for _, s := range bad {
		if _, err := r.PutSale(s); err == nil {
			t.Errorf("%+v should be refused", s)
		}
	}
	if len(r.Sales) != 0 {
		t.Error("a refused sale must not be stored")
	}
	s := mustPut(t, r, Sale{Date: "2026-11-01", Amount: 100, Aggregator: "ignored", Category: Liquor, TaxInclusive: true})
	if s.ID != "S00000" || s.Aggregator != "" || s.TaxInclusive || s.Channel != DineIn {
		t.Errorf("cleaned: %+v", s)
	}
	s.Amount = 200
	if _, err := r.PutSale(s); err != nil || r.Sales[0].Amount != 200 || len(r.Sales) != 1 {
		t.Errorf("edit in place: %v %+v", err, r.Sales)
	}
	if _, err := r.PutSale(Sale{ID: "S99", Date: "2026-11-01", Amount: 1}); err == nil {
		t.Error("editing a missing sale should fail")
	}
	if !r.RemoveSale("S00000") || r.RemoveSale("S00000") {
		t.Error("remove once")
	}
}

func TestNormaliseContinuesIDs(t *testing.T) {
	r := &Register{Sales: []Sale{{ID: "S00007", Date: "2026-11-02"}, {ID: "S00003", Date: "2026-11-01"}}}
	r.Normalise()
	if r.NextID != 8 || r.Sales[0].ID != "S00003" || r.Params != DefaultParams() {
		t.Errorf("%+v", r)
	}
}

func TestITCEntries(t *testing.T) {
	r := New()
	if _, err := r.PutITC(ITCEntry{Month: "2026-11", CGST: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutITC(ITCEntry{Month: "2026-11", CGST: 20}); err != nil || len(r.ITC) != 1 || r.ITC[0].CGST != 20 {
		t.Errorf("replace: %+v", r.ITC)
	}
	if _, err := r.PutITC(ITCEntry{Month: "Nov", CGST: 1}); err == nil {
		t.Error("bad month")
	}
	if _, err := r.PutITC(ITCEntry{Month: "2026-12", SGST: -1}); err == nil {
		t.Error("negative credit")
	}
	if !r.RemoveITC("2026-11") || r.RemoveITC("2026-11") {
		t.Error("remove once")
	}
}

func TestSalesCSVRoundTrip(t *testing.T) {
	r := workedExample(t)
	r.Sales[0].Note = "=HYPERLINK(\"x\")"
	var buf bytes.Buffer
	if err := WriteSalesCSV(&buf, r.Sales); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), ",=HYPERLINK") {
		t.Error("a formula must not reach the spreadsheet unescaped")
	}
	back, warnings, err := ReadSalesCSV(&buf, true)
	if err != nil || len(warnings) != 0 || len(back) != len(r.Sales) {
		t.Fatalf("%v %v %d", err, warnings, len(back))
	}
	for i := range back {
		back[i].ID = r.Sales[i].ID
		if back[i] != r.Sales[i] {
			t.Errorf("row %d: %+v != %+v", i, back[i], r.Sales[i])
		}
	}
}

func TestReadSalesCSVWarnsPerLine(t *testing.T) {
	in := "\ufeffAmount,Date,Channel\n\"1,250.50\",2026-11-01,takeaway\nabc,2026-11-02,\n100,not-a-date,\n"
	sales, warnings, err := ReadSalesCSV(strings.NewReader(in), true)
	if err != nil || len(sales) != 1 || sales[0].Amount != 125050 || len(warnings) != 2 {
		t.Fatalf("%v %+v %v", err, sales, warnings)
	}
	if !strings.HasPrefix(warnings[0], "line 3") || !strings.HasPrefix(warnings[1], "line 4") {
		t.Errorf("warnings should name lines: %v", warnings)
	}
	if _, _, err := ReadSalesCSV(strings.NewReader("date,channel\n"), true); err == nil {
		t.Error("a file without an amount column should be refused")
	}
	if _, _, err := ReadSalesCSV(strings.NewReader(""), true); err == nil {
		t.Error("an empty file should be refused")
	}
}

func TestSummaryCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteSummaryCSV(&buf, workedExample(t).Summarise(mustMonth(t, "2026-11"))); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, need := range []string{"GSTR-3B,3.1(a),Outward taxable supplies,102000.00,2550.00,2550.00", "B2B " + customerGSTIN, "due,GSTR-3B"} {
		if !strings.Contains(out, need) {
			t.Errorf("summary CSV missing %q:\n%s", need, out)
		}
	}
}

func anyContains(list []string, needle string) bool {
	for _, s := range list {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}
