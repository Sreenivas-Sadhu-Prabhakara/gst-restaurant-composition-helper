package gst

import (
	"strings"
	"testing"
	"time"
)

// The rules corrected on 22 December 2026: s. 9(5) at specified premises, the
// credit allowed at 5% from 1 November 2026, and the ₹75 lakh States.

func TestSpecifiedPremisesTaxesItsAggregatorSales(t *testing.T) {
	hotel := Business{Kind: HotelRestaurant, Scheme: Regular, DeclaredSpecified: true, SellsViaAggregator: true}
	tr := Determine(hotel, DefaultParams(), today)
	if hasBasis(tr, "the operator, not the restaurant, pays") || !hasBasis(tr, "17/2017") {
		t.Errorf("basis: %+v", tr.Basis)
	}

	// a business order through the operator goes in the B2B row
	r := New()
	r.Business = hotel
	mustPut(t, r, Sale{Date: "2026-10-05", Channel: Aggregator, Aggregator: "Zomato", RecipientGSTIN: customerGSTIN, Amount: Rupees(10_000)})
	s := r.Summarise(mustMonth(t, "2026-10"))
	if len(s.B2B) != 1 || s.B2B[0].CGST != Rupees(900) || s.B2C != (Tax{}) || s.Cash.SGST != Rupees(900) {
		t.Errorf("B2B through an operator: %+v", s)
	}

	// everywhere else the operator still pays, and there is no customer GSTIN to report
	r = New()
	if _, err := r.PutSale(Sale{Date: "2026-10-05", Channel: Aggregator, Aggregator: "Zomato", RecipientGSTIN: customerGSTIN, Amount: 100}); err == nil {
		t.Error("an s. 9(5) sale has no customer GSTIN")
	}

	// under composition the sales are turnover, and the scheme is not open
	hotel.Scheme = Composition
	r = New()
	r.Business = hotel
	mustPut(t, r, Sale{Date: "2026-10-05", Channel: Aggregator, Aggregator: "Zomato", Amount: Rupees(10_000)})
	if s := r.Summarise(mustMonth(t, "2026-10")); s.Composition.Value != Rupees(10_000) || s.Cash.CGST != Rupees(250) || !anyContains(s.Warnings, "10(2)(d)") {
		t.Errorf("composition: %+v", s)
	}
	if e := CheckComposition(hotel, DefaultParams(), 0, "", today); e.Eligible || checkNamed(e, "CGST Act 2017, s. 10(2)(d) and s. 52").Advice {
		t.Errorf("s. 10(2)(d) bars it: %+v", e.Checks)
	}
}

func TestSameLineCreditStartsOn1November2026(t *testing.T) {
	last := time.Date(2026, time.October, 31, 0, 0, 0, 0, time.UTC)
	for _, kind := range []Kind{Standalone, CloudKitchen, OutdoorCatering, HotelRestaurant} {
		b := Business{Kind: kind, Scheme: Regular}
		if tr := Determine(b, DefaultParams(), last); tr.SameLineITC || !strings.Contains(tr.Headline, "no input tax credit") {
			t.Errorf("%s on 31 October: %+v", kind, tr)
		}
		if tr := Determine(b, DefaultParams(), SameLineCreditFrom); !tr.SameLineITC || tr.ITC || !hasBasis(tr, "06/2026") {
			t.Errorf("%s on 1 November: %+v", kind, tr)
		}
	}
	for _, b := range []Business{{Kind: HotelRestaurant, Scheme: Regular, DeclaredSpecified: true}, {Kind: Standalone, Scheme: Composition}} {
		if Determine(b, DefaultParams(), SameLineCreditFrom).SameLineITC {
			t.Errorf("%+v has no such credit", b)
		}
	}

	// the notification's own illustration: ₹1,00,000 job, ₹60,000 sub-contract billed at 18%
	job := SameLine{Catering: Tax{Value: Rupees(60_000), CGST: Rupees(5_400), SGST: Rupees(5_400)}}
	r := New()
	r.Business = Business{Kind: OutdoorCatering, Scheme: Regular}
	mustPut(t, r, Sale{Date: "2026-10-31", Channel: Catering, Amount: Rupees(1_00_000)})
	mustPut(t, r, Sale{Date: "2026-11-01", Channel: Catering, Amount: Rupees(1_00_000)})
	if _, err := r.PutITC(ITCEntry{Month: "2026-10", SameLine: job}); err == nil {
		t.Error("October has no such credit")
	}
	if _, err := r.PutITC(ITCEntry{Month: "2026-11", CGST: Rupees(700), SameLine: job}); err != nil {
		t.Fatal(err)
	}
	if s := r.Summarise(mustMonth(t, "2026-10")); s.Cash.CGST != Rupees(2_500) {
		t.Errorf("October: %+v", s.Cash)
	}
	s := r.Summarise(mustMonth(t, "2026-11"))
	if s.CreditUsed != (Credit{CGST: Rupees(1_500), SGST: Rupees(1_500)}) || s.Cash != (Tax{CGST: Rupees(1_000), SGST: Rupees(1_000)}) {
		t.Errorf("November: used %+v cash %+v", s.CreditUsed, s.Cash)
	}
	if !anyContains(s.Warnings, "₹7,800.00 of the tax on bought-in catering") || !anyContains(s.Warnings, "General input tax credit") {
		t.Errorf("warnings: %v", s.Warnings)
	}
}

func TestSameLineCreditRestaurantAndLeftOver(t *testing.T) {
	r := New()
	mustPut(t, r, Sale{Date: "2026-12-05", Amount: Rupees(10_000)}) // ₹250 a head
	in := SameLine{Restaurant: Tax{CGST: Rupees(300), SGST: Rupees(100)}, Brought: Tax{CGST: Rupees(50), SGST: Rupees(50)}}
	if _, err := r.PutITC(ITCEntry{Month: "2026-12", SameLine: in}); err != nil {
		t.Fatal(err)
	}
	s := r.Summarise(mustMonth(t, "2026-12"))
	if s.Cash != (Tax{SGST: Rupees(100)}) || s.CreditLeft != (Credit{CGST: Rupees(100)}) {
		t.Errorf("cash %+v left %+v", s.Cash, s.CreditLeft)
	}
	found := false
	for _, row := range s.Returns {
		if row.Table == "4(A)" {
			found = true
			if row.Tax != in.Restaurant {
				t.Errorf("table 4(A) takes this month's credit only: %+v", row)
			}
		}
	}
	if !found {
		t.Error("no 4(A) row")
	}
	for month, bad := range map[string]SameLine{
		"2026-11": {Brought: Tax{CGST: 1}},
		"2026-12": {Catering: Tax{CGST: 1}},
		"2027-01": {Restaurant: Tax{SGST: -1}},
	} {
		if _, err := r.PutITC(ITCEntry{Month: month, SameLine: bad}); err == nil {
			t.Errorf("%s %+v should be refused", month, bad)
		}
	}
	// at 18% the separate boxes do not count, and the owner is told
	r.Business = Business{Kind: HotelRestaurant, Scheme: Regular, DeclaredSpecified: true}
	if s := r.Summarise(mustMonth(t, "2026-12")); s.CreditTaken != (Credit{}) || !anyContains(s.Warnings, "main credit boxes") {
		t.Errorf("%+v", s)
	}
}

func TestCompositionLimitByState(t *testing.T) {
	p := DefaultParams()
	check := func(b Business, fy Paise) Eligibility {
		b.Kind, b.Scheme = Standalone, Regular
		return CheckComposition(b, p, fy, "2026-27", today)
	}
	for code, name := range lowerLimitStates {
		if e := check(Business{State: code, PrevFYTurnover: Rupees(75_00_000)}, 0); !e.Eligible {
			t.Errorf("%s: exactly ₹75 lakh is within the limit", name)
		}
		e := check(Business{State: code, PrevFYTurnover: Rupees(75_00_001)}, 0)
		if e.Eligible || !strings.Contains(checkNamed(e, "Notification 14/2019-Central Tax").Detail, name) {
			t.Errorf("%s: above ₹75 lakh is not: %+v", name, e.Checks)
		}
	}
	if len(lowerLimitStates) != 8 {
		t.Errorf("%d States", len(lowerLimitStates))
	}
	if check(Business{State: "05"}, Rupees(80_00_000)).Eligible {
		t.Error("this year's turnover is held to the same limit")
	}
	// the GSTIN answers when the State was not chosen, as in files saved before
	if e := check(Business{GSTIN: validGSTIN, PrevFYTurnover: Rupees(1_00_00_000)}, 0); !e.Eligible || e.NeedsState {
		t.Errorf("Maharashtra GSTIN: %+v", e)
	}
	if limit, name, _ := CompositionLimit(Business{GSTIN: "05AAPFU0939F1Z1"}, p); limit != Rupees(75_00_000) || name != "Uttarakhand" {
		t.Errorf("Uttarakhand GSTIN: %s %s", limit, name)
	}
	// neither given: no yes between the two limits, and no question outside them
	if e := check(Business{PrevFYTurnover: Rupees(1_00_00_000)}, 0); e.Eligible || !e.NeedsState {
		t.Errorf("State unknown: %+v", e)
	}
	if e := check(Business{PrevFYTurnover: Rupees(75_00_000)}, 0); !e.Eligible || e.NeedsState {
		t.Errorf("within both limits: %+v", e)
	}
	for _, b := range []Business{{State: "27"}, {State: "05", GSTIN: validGSTIN}} {
		b.Kind, b.Scheme = Standalone, Regular
		if b.Validate() == nil {
			t.Errorf("%+v should be refused", b)
		}
	}
}

// The credit at 5% is only for the same service as the one supplied, so a
// restaurant that does no catering cannot take the catering credit.
func TestSameLineCreditNeedsTheSameLineOfBusiness(t *testing.T) {
	bills := SameLine{
		Restaurant: Tax{CGST: Rupees(100), SGST: Rupees(100)},
		Catering:   Tax{Value: Rupees(60_000), CGST: Rupees(5_400), SGST: Rupees(5_400)},
	}
	const restaurantOnly, cateringOnly, both = 100, 1_500, 1_600
	for _, c := range []struct {
		kind     Kind
		channels []Channel
		want     int64
	}{
		{Standalone, []Channel{DineIn}, restaurantOnly},
		{Standalone, nil, restaurantOnly},
		{Standalone, []Channel{DineIn, Catering}, both},
		{OutdoorCatering, []Channel{Catering}, cateringOnly},
		{OutdoorCatering, []Channel{Catering, Takeaway}, both},
	} {
		r := New()
		r.Business = Business{Kind: c.kind, Scheme: Regular}
		for _, ch := range c.channels {
			mustPut(t, r, Sale{Date: "2026-11-01", Channel: ch, Amount: Rupees(1_00_000)})
		}
		if _, err := r.PutITC(ITCEntry{Month: "2026-11", SameLine: bills}); err != nil {
			t.Fatal(err)
		}
		s := r.Summarise(mustMonth(t, "2026-11"))
		if s.CreditTaken != (Credit{CGST: Rupees(c.want), SGST: Rupees(c.want)}) {
			t.Errorf("%s %v: credit %+v, want %d a head", c.kind, c.channels, s.CreditTaken, c.want)
		}
		if left := anyContains(s.Warnings, "is left out. Only a business"); left != (c.want != both) {
			t.Errorf("%s %v: warnings %v", c.kind, c.channels, s.Warnings)
		}
		if r.ITC[0].SameLine != bills {
			t.Error("the entry itself must stay as typed")
		}
	}
}

func TestCateringThroughAPlatformIsNotRestaurantService(t *testing.T) {
	r := New()
	r.Business = Business{Kind: OutdoorCatering, Scheme: Regular, SellsViaAggregator: true}
	mustPut(t, r, Sale{Date: "2026-11-05", Channel: Aggregator, Aggregator: "Zomato", Amount: Rupees(10_000)})
	if !anyContains(Determine(r.Business, r.Params, today).Warnings, "Catering channel") || !anyContains(r.Summarise(mustMonth(t, "2026-11")).Warnings, "Catering channel") {
		t.Error("a caterer must be told that s. 9(5) does not cover catering")
	}
	r.Business.Kind = Standalone
	if anyContains(r.Summarise(mustMonth(t, "2026-11")).Warnings, "Catering channel") {
		t.Error("a restaurant need not be")
	}
}

func TestAggregatorWarningsByPeriod(t *testing.T) {
	r := New()
	r.Business = Business{Kind: HotelRestaurant, Scheme: Regular, DeclaredSpecified: true}
	for _, day := range []string{"2021-12-31", "2022-01-01", "2026-11-30", "2026-12-31"} {
		mustPut(t, r, Sale{Date: day, Channel: Aggregator, Aggregator: "Zomato", Amount: Rupees(10_000)})
	}
	// only a month that could have been filed on the old figures says so
	for month, want := range map[string]bool{"2026-11": true, "2026-12": false} {
		if got := anyContains(r.Summarise(mustMonth(t, month)).Warnings, "If you filed on those figures"); got != want {
			t.Errorf("%s: %v", month, got)
		}
	}
	// under composition the tax is in the turnover, not beside the operator
	r.Business.Scheme = Composition
	var out strings.Builder
	if err := WriteSummaryCSV(&out, r.Summarise(mustMonth(t, "2026-11"))); err != nil || !strings.Contains(out.String(), "Zomato,20000.00,,\n") {
		t.Errorf("%v %s", err, out.String())
	}
	// s. 9(5) covers restaurant service from 1 January 2022
	r.Business = Business{Kind: Standalone, Scheme: Regular}
	for month, want := range map[string]bool{"2021-12": true, "2022-01": false} {
		if got := anyContains(r.Summarise(mustMonth(t, month)).Warnings, "only since 1 January 2022"); got != want {
			t.Errorf("%s: %v", month, got)
		}
	}
}
