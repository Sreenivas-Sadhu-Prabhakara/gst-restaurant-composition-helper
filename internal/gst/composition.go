package gst

import "fmt"

// Check is one test of composition eligibility.
type Check struct {
	Rule   string `json:"rule"`
	Test   string `json:"test"`
	Pass   bool   `json:"pass"`
	Advice bool   `json:"advice"` // a caution to confirm, not a bar
	Detail string `json:"detail"`
}

// Eligibility is the composition verdict and the regular-versus-composition
// comparison at the turnover the owner gave.
type Eligibility struct {
	Eligible         bool    `json:"eligible"`
	Checks           []Check `json:"checks"`
	FYToDate         Paise   `json:"fyToDate"`
	FYLabel          string  `json:"fyLabel"`
	OtherServicesCap Paise   `json:"otherServicesCap"`
	RegistrationNote string  `json:"registrationNote"`
	Comparison       Compare `json:"comparison"`
}

// Compare puts the two schemes side by side on the same gross receipts — the
// money customers actually paid in the preceding year, menu prices unchanged.
type Compare struct {
	Gross             Paise  `json:"gross"`
	RegularTax        Paise  `json:"regularTax"`       // tax inside the gross at the regular rate
	RegularKeeps      Paise  `json:"regularKeeps"`     // what the business keeps
	CompositionTax    Paise  `json:"compositionTax"`   // composition rate on the whole gross
	CompositionKeeps  Paise  `json:"compositionKeeps"` // what the business keeps
	Difference        Paise  `json:"difference"`       // CompositionKeeps − RegularKeeps
	RegularReturns    string `json:"regularReturns"`   // what each scheme files
	CompositionReturn string `json:"compositionReturns"`
	Note              string `json:"note"`
}

// CheckComposition tests every condition the tool knows for the restaurant
// composition scheme. fyToDate is the current year's turnover so far, from the
// sales register.
func CheckComposition(b Business, p Params, fyToDate Paise, fyLabel string) Eligibility {
	e := Eligibility{Eligible: true, FYToDate: fyToDate, FYLabel: fyLabel}
	add := func(c Check) {
		if !c.Pass && !c.Advice {
			e.Eligible = false
		}
		e.Checks = append(e.Checks, c)
	}

	add(Check{
		Rule: "CGST Act 2017, s. 10(1)",
		Test: fmt.Sprintf("Aggregate turnover last financial year not above %s", p.CompositionThreshold),
		Pass: b.PrevFYTurnover <= p.CompositionThreshold,
		Detail: fmt.Sprintf("You entered %s for last year. The threshold is lower in some special category States — check current rules.",
			b.PrevFYTurnover),
	})
	add(Check{
		Rule:   "CGST Act 2017, s. 10(3)",
		Test:   fmt.Sprintf("Turnover so far in %s not above %s", fyLabel, p.CompositionThreshold),
		Pass:   fyToDate <= p.CompositionThreshold,
		Detail: fmt.Sprintf("Your sales register shows %s this year. Composition lapses from the day turnover crosses the threshold, and the business must move to the regular scheme from then.", fyToDate),
	})
	add(Check{
		Rule:   "CGST Act 2017, s. 10(2)(b)",
		Test:   "No supplies that are not leviable to GST",
		Pass:   !b.ServesLiquor,
		Detail: ternary(b.ServesLiquor, "You serve alcoholic liquor, which is outside GST. A person making non-taxable supplies cannot opt for composition.", "No liquor or other non-GST supplies declared."),
	})
	add(Check{
		Rule:   "CGST Act 2017, s. 10(2)(c)",
		Test:   "No inter-State outward supplies",
		Pass:   !b.InterStateSupplies,
		Detail: ternary(b.InterStateSupplies, "You declared supplies to customers in another State.", "All supplies are within your State."),
	})

	base := mulDiv(b.PrevFYTurnover, int64(p.OtherServicesPercent), 100)
	e.OtherServicesCap = max(base, p.OtherServicesFloor)
	add(Check{
		Rule: "CGST Act 2017, s. 10(1), second proviso",
		Test: fmt.Sprintf("Other services not above %s (%d%% of last year's turnover or %s, whichever is higher)", e.OtherServicesCap, p.OtherServicesPercent, p.OtherServicesFloor),
		Pass: b.PrevFYOtherServices <= e.OtherServicesCap,
		Detail: fmt.Sprintf("You entered %s of services other than restaurant service — room rent, hall hire and the like. The tool uses last year's whole turnover as the base; the Act says turnover in the State.",
			b.PrevFYOtherServices),
	})
	if b.SellsViaAggregator {
		add(Check{
			Rule:   "CGST Act 2017, s. 10(2)(d) and s. 9(5)",
			Test:   "Selling through an e-commerce operator",
			Pass:   false,
			Advice: true,
			Detail: "Section 10(2)(d) bars composition for supplies through an operator that must collect tax at source; for restaurant service the operator pays the tax itself under s. 9(5) instead. How the two meet for a composition restaurant has been read differently — confirm with your tax adviser before you opt in.",
		})
	}

	switch {
	case b.PrevFYTurnover <= p.RegistrationThreshold:
		e.RegistrationNote = fmt.Sprintf("Last year's turnover of %s is within the %s registration threshold for a supplier of services (CGST Act s. 22; lower in special category States — check current rules). You may not need to register at all, unless another rule makes registration compulsory.", b.PrevFYTurnover, p.RegistrationThreshold)
	default:
		e.RegistrationNote = fmt.Sprintf("Last year's turnover of %s is above the %s registration threshold (CGST Act s. 22), so registration is required.", b.PrevFYTurnover, p.RegistrationThreshold)
	}

	e.Comparison = compareSchemes(b, p)
	return e
}

func compareSchemes(b Business, p Params) Compare {
	rate := p.StandardRateBps
	if SpecifiedPremises(b, p) {
		rate = p.SpecifiedRateBps
	}
	c := Compare{Gross: b.PrevFYTurnover}
	_, c.RegularTax = BackOut(c.Gross, rate)
	c.RegularKeeps = c.Gross - c.RegularTax
	c.CompositionTax = TaxAt(c.Gross, p.CompositionRateBps)
	c.CompositionKeeps = c.Gross - c.CompositionTax
	c.Difference = c.CompositionKeeps - c.RegularKeeps
	c.RegularReturns = "GSTR-1 and GSTR-3B every month (or quarterly under QRMP), annual return"
	c.CompositionReturn = "CMP-08 statement and payment every quarter, GSTR-4 once a year"
	c.Note = fmt.Sprintf("Same menu prices either way. Under the regular scheme at %s the tax is already inside what the customer pays; under composition you pay %s of the whole amount out of your own takings. ", pct(rate), pct(p.CompositionRateBps))
	switch {
	case c.Gross == 0:
		c.Note += "Enter last year's turnover to see the two side by side."
	case c.Difference < 0:
		c.Note += "At the same rate, composition costs slightly more in tax — the trade is fewer returns, not less tax."
	default:
		c.Note += "Here composition leaves you with more."
	}
	if rate == p.SpecifiedRateBps && SpecifiedPremises(b, p) {
		c.Note += " The regular figure ignores the input tax credit you could claim at the specified-premises rate."
	}
	return c
}

func ternary(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}
