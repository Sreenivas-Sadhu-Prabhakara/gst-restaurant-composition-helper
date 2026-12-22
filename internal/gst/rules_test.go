package gst

import (
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, time.December, 22, 0, 0, 0, 0, time.UTC)

const validGSTIN = "27AAPFU0939F1ZV" // widely published as a GSTIN format example; checks the algorithm independently

func TestCheckGSTIN(t *testing.T) {
	if g, err := CheckGSTIN(" 27aapfu0939f1zv "); err != nil || g != validGSTIN {
		t.Fatalf("valid GSTIN refused: %q %v", g, err)
	}
	if g, err := CheckGSTIN(""); err != nil || g != "" {
		t.Fatalf("empty GSTIN should pass as unregistered")
	}
	for _, bad := range []string{"27AAPFU0939F1ZX", "27AAPFU0939F1Z", "XXAAPFU0939F1ZV", "27AAPFU0939F1YV"} {
		if _, err := CheckGSTIN(bad); err == nil {
			t.Errorf("CheckGSTIN(%q) should fail", bad)
		}
	}
}

func TestDetermineStandalone(t *testing.T) {
	p := DefaultParams()
	for _, kind := range []Kind{Standalone, CloudKitchen, OutdoorCatering} {
		tr := Determine(Business{Kind: kind, Scheme: Regular}, p, today)
		if tr.RateBps != 500 || tr.ITC || !tr.CollectTax || tr.Document != "tax invoice" {
			t.Errorf("%s: got %+v", kind, tr)
		}
	}
	tr := Determine(Business{Kind: Standalone, Scheme: Regular}, p, today)
	if !hasBasis(tr, "15 November 2017") {
		t.Error("the AC/non-AC note should be shown")
	}
}

func TestDetermineSpecifiedPremises(t *testing.T) {
	p := DefaultParams()
	at := Business{Kind: HotelRestaurant, Scheme: Regular, HotelMaxUnitValuePrevFY: Rupees(7_500)}
	if tr := Determine(at, p, today); tr.RateBps != 500 || tr.ITC || tr.SpecifiedPremises {
		t.Errorf("exactly ₹7,500 is not above the threshold: %+v", tr)
	}
	above := at
	above.HotelMaxUnitValuePrevFY = Rupees(7_501)
	if tr := Determine(above, p, today); tr.RateBps != 1800 || !tr.ITC || !tr.SpecifiedPremises || tr.OperatorPays || tr.ECORateBps != 0 {
		t.Errorf("above ₹7,500 is specified premises at 18%% with ITC: %+v", tr)
	}
	declared := at
	declared.DeclaredSpecified = true
	if tr := Determine(declared, p, today); tr.RateBps != 1800 {
		t.Errorf("a declaration makes the premises specified: %+v", tr)
	}
	// a standalone restaurant cannot be specified premises whatever is typed
	stand := above
	stand.Kind = Standalone
	if tr := Determine(stand, p, today); tr.SpecifiedPremises {
		t.Error("only a hotel restaurant can be specified premises")
	}
	// an edited threshold is followed
	p.SpecifiedUnitValue = Rupees(10_000)
	if tr := Determine(above, p, today); tr.SpecifiedPremises {
		t.Error("the edited threshold should be used")
	}
}

func TestDetermineComposition(t *testing.T) {
	tr := Determine(Business{Kind: Standalone, Scheme: Composition}, DefaultParams(), today)
	if tr.RateBps != 500 || tr.ITC || tr.CollectTax || tr.Document != "bill of supply" {
		t.Errorf("composition: %+v", tr)
	}
	if !hasBasis(tr, "s. 10(4)") {
		t.Error("composition should cite s. 10(4)")
	}
}

func TestDetermineMentionsAggregatorAndLiquor(t *testing.T) {
	tr := Determine(Business{Kind: Standalone, Scheme: Regular, SellsViaAggregator: true, ServesLiquor: true}, DefaultParams(), today)
	if !hasBasis(tr, "9(5)") || !hasBasis(tr, "9(1)") {
		t.Errorf("missing aggregator or liquor basis: %+v", tr.Basis)
	}
}

func hasBasis(tr Treatment, needle string) bool {
	for _, b := range tr.Basis {
		if strings.Contains(b.Rule, needle) || strings.Contains(b.Text, needle) {
			return true
		}
	}
	return false
}

func TestBusinessValidate(t *testing.T) {
	ok := Business{Kind: Standalone, Scheme: Regular, GSTIN: validGSTIN, PrevFYTurnover: Rupees(100)}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []Business{
		{Kind: "bar", Scheme: Regular},
		{Kind: Standalone, Scheme: "flat"},
		{Kind: Standalone, Scheme: Regular, GSTIN: "nonsense"},
		{Kind: Standalone, Scheme: Regular, PrevFYTurnover: -1},
		{Kind: Standalone, Scheme: Regular, PrevFYTurnover: 10, PrevFYOtherServices: 20},
	}
	for _, b := range bad {
		if err := b.Validate(); err == nil {
			t.Errorf("%+v should be refused", b)
		}
	}
}

func TestParamsValidate(t *testing.T) {
	if err := DefaultParams().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Params){
		func(p *Params) { p.StandardRateBps = 501 },
		func(p *Params) { p.SpecifiedRateBps = 5000 },
		func(p *Params) { p.CompositionThreshold = 0 },
		func(p *Params) { p.GSTR3BDueDay = 31 },
		func(p *Params) { p.OtherServicesPercent = 101 },
	} {
		p := DefaultParams()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%+v should be refused", p)
		}
	}
}

func checkNamed(e Eligibility, rule string) Check {
	for _, c := range e.Checks {
		if c.Rule == rule {
			return c
		}
	}
	return Check{Rule: "missing"}
}

func TestCompositionEligibility(t *testing.T) {
	p := DefaultParams()
	b := Business{Kind: Standalone, Scheme: Regular, State: OtherState, PrevFYTurnover: Rupees(1_20_00_000)}
	e := CheckComposition(b, p, Rupees(40_00_000), "2026-27", today)
	if !e.Eligible {
		t.Fatalf("₹1.2 crore, no liquor: should be eligible: %+v", e.Checks)
	}

	b.PrevFYTurnover = Rupees(1_50_00_000)
	if !CheckComposition(b, p, 0, "", today).Eligible {
		t.Error("exactly ₹1.5 crore is not above the threshold")
	}
	b.PrevFYTurnover = Rupees(1_50_00_001)
	if e := CheckComposition(b, p, 0, "", today); e.Eligible || checkNamed(e, "CGST Act 2017, s. 10(1)").Pass {
		t.Error("above ₹1.5 crore last year is not eligible")
	}

	b.PrevFYTurnover = Rupees(1_00_00_000)
	if e := CheckComposition(b, p, Rupees(1_60_00_000), "", today); e.Eligible || checkNamed(e, "CGST Act 2017, s. 10(3)").Pass {
		t.Error("crossing the threshold this year ends eligibility")
	}

	liquor := b
	liquor.ServesLiquor = true
	if e := CheckComposition(liquor, p, 0, "", today); e.Eligible || checkNamed(e, "CGST Act 2017, s. 10(2)(b)").Pass {
		t.Error("a bar serving liquor cannot opt for composition")
	}

	inter := b
	inter.InterStateSupplies = true
	if CheckComposition(inter, p, 0, "", today).Eligible {
		t.Error("inter-State supplies bar composition")
	}
}

func TestCompositionOtherServicesCap(t *testing.T) {
	p := DefaultParams()
	// 10% of ₹1 crore = ₹10 lakh beats the ₹5 lakh floor
	b := Business{Kind: HotelRestaurant, PrevFYTurnover: Rupees(1_00_00_000), PrevFYOtherServices: Rupees(12_00_000)}
	e := CheckComposition(b, p, 0, "", today)
	if e.OtherServicesCap != Rupees(10_00_000) || e.Eligible {
		t.Errorf("cap %s, eligible %v", e.OtherServicesCap, e.Eligible)
	}
	// 10% of ₹30 lakh = ₹3 lakh, so the ₹5 lakh floor applies
	b = Business{Kind: HotelRestaurant, PrevFYTurnover: Rupees(30_00_000), PrevFYOtherServices: Rupees(4_00_000)}
	e = CheckComposition(b, p, 0, "", today)
	if e.OtherServicesCap != Rupees(5_00_000) || !e.Eligible {
		t.Errorf("cap %s, eligible %v", e.OtherServicesCap, e.Eligible)
	}
}

func TestCompositionAggregatorIsAdviceNotBar(t *testing.T) {
	b := Business{Kind: CloudKitchen, PrevFYTurnover: Rupees(50_00_000), SellsViaAggregator: true}
	e := CheckComposition(b, DefaultParams(), 0, "", today)
	if !e.Eligible {
		t.Error("the aggregator caution should not on its own make the business ineligible")
	}
	if c := checkNamed(e, "CGST Act 2017, s. 10(2)(d) and s. 9(5)"); !c.Advice {
		t.Error("the aggregator caution should be shown")
	}
}

func TestCompareSchemes(t *testing.T) {
	b := Business{Kind: Standalone, PrevFYTurnover: Rupees(1_05_00_000)}
	c := CheckComposition(b, DefaultParams(), 0, "", today).Comparison
	if c.RegularTax != Rupees(5_00_000) || c.CompositionTax != Rupees(5_25_000) || c.Difference != -Rupees(25_000) {
		t.Errorf("comparison: %+v", c)
	}
	if !strings.Contains(c.Note, "costs slightly more") {
		t.Errorf("note should explain that composition costs more at the same rate: %s", c.Note)
	}
	if c := CheckComposition(Business{}, DefaultParams(), 0, "", today).Comparison; !strings.Contains(c.Note, "Enter last year") {
		t.Errorf("no turnover, no verdict: %s", c.Note)
	}
	// at the 18% specified-premises rate the embedded tax is larger than 5% of takings
	hotel := Business{Kind: HotelRestaurant, DeclaredSpecified: true, PrevFYTurnover: Rupees(1_18_00_000)}
	if c := CheckComposition(hotel, DefaultParams(), 0, "", today).Comparison; c.RegularTax != Rupees(18_00_000) || c.Difference <= 0 {
		t.Errorf("specified premises comparison: %+v", c)
	}
}

func TestRegistrationNote(t *testing.T) {
	for _, c := range []struct {
		state    string
		prev, fy Paise
		want     string
	}{
		{OtherState, Rupees(20_00_000), 0, "may not need to register"},
		{OtherState, Rupees(20_00_001), 0, "registration is required"},
		{"13", Rupees(10_00_000), 0, "may not need to register"}, // Nagaland: ₹10 lakh
		{"13", Rupees(10_00_001), 0, "above the ₹10,00,000.00 registration threshold"},
		{"11", Rupees(15_00_000), 0, "may not need to register"}, // Sikkim: lower composition limit only
		{"", Rupees(10_00_000), 0, "may not need to register"},
		{"", Rupees(15_00_000), 0, "Choose your State"},
		{OtherState, 0, Rupees(20_00_001), "This year's turnover"}, // a new business
	} {
		e := CheckComposition(Business{State: c.state, PrevFYTurnover: c.prev}, DefaultParams(), c.fy, "", today)
		if !strings.Contains(e.RegistrationNote, c.want) {
			t.Errorf("%+v: %s", c, e.RegistrationNote)
		}
	}
}

func TestCheckBill(t *testing.T) {
	regular := Determine(Business{Kind: Standalone, Scheme: Regular}, DefaultParams(), today)
	c, err := CheckBill(Bill{FoodSubtotal: Rupees(1000), ServiceCharge: Rupees(100), ChargedCGST: 2750, ChargedSGST: 2750}, regular)
	if err != nil || !c.OK || c.Taxable != Rupees(1100) || c.CGST != 2750 || c.Total != Rupees(1155) {
		t.Errorf("correct bill: %+v %v", c, err)
	}
	if len(c.Notes) == 0 {
		t.Error("a service charge should draw a note")
	}

	c, _ = CheckBill(Bill{FoodSubtotal: Rupees(1000), ChargedCGST: Rupees(90), ChargedSGST: Rupees(90)}, regular)
	if c.OK || c.Difference != Rupees(130) || c.ChargedRate != "18%" || !strings.Contains(c.Verdict, "Overcharged") {
		t.Errorf("18%% on a 5%% restaurant: %+v", c)
	}

	c, _ = CheckBill(Bill{FoodSubtotal: Rupees(1000), ChargedCGST: Rupees(20), ChargedSGST: Rupees(20)}, regular)
	if c.OK || !strings.Contains(c.Verdict, "Undercharged by ₹10.00") {
		t.Errorf("undercharge: %+v", c)
	}

	// within a rupee is rounding
	c, _ = CheckBill(Bill{FoodSubtotal: Rupees(1000), ChargedCGST: 2500, ChargedSGST: 2550}, regular)
	if !c.OK {
		t.Errorf("50 paise out is rounding: %+v", c)
	}

	comp := Determine(Business{Kind: Standalone, Scheme: Composition}, DefaultParams(), today)
	c, _ = CheckBill(Bill{FoodSubtotal: Rupees(1000), ChargedCGST: Rupees(25), ChargedSGST: Rupees(25)}, comp)
	if c.OK || !strings.Contains(c.Verdict, "must not charge GST") {
		t.Errorf("composition charging tax: %+v", c)
	}
	c, _ = CheckBill(Bill{FoodSubtotal: Rupees(1000), Liquor: Rupees(500)}, comp)
	if !c.OK || c.Total != Rupees(1500) {
		t.Errorf("composition without tax: %+v", c)
	}

	if _, err := CheckBill(Bill{FoodSubtotal: 100, Discount: 200}, regular); err == nil {
		t.Error("a discount larger than the bill should be refused")
	}
	if _, err := CheckBill(Bill{FoodSubtotal: -1}, regular); err == nil {
		t.Error("negative amounts should be refused")
	}
}
