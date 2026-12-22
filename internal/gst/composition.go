package gst

import (
	"fmt"
	"slices"
	"time"
)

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
	NeedsState       bool    `json:"needsState"` // the answer turns on a State the owner has not given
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
// sales register, and on is the day the question is asked.
func CheckComposition(b Business, p Params, fyToDate Paise, fyLabel string, on time.Time) Eligibility {
	e := Eligibility{Eligible: true, FYToDate: fyToDate, FYLabel: fyLabel}
	add := func(c Check) {
		if !c.Pass && !c.Advice {
			e.Eligible = false
		}
		e.Checks = append(e.Checks, c)
	}

	limit, lowerState, known := CompositionLimit(b, p)
	turnover := max(b.PrevFYTurnover, fyToDate)
	add(Check{
		Rule: "CGST Act 2017, s. 10(1)",
		Test: fmt.Sprintf("Aggregate turnover last financial year not above %s", limit),
		Pass: b.PrevFYTurnover <= limit,
		Detail: fmt.Sprintf("You entered %s for last year.", b.PrevFYTurnover) +
			ternary(known, "", fmt.Sprintf(" No State is chosen, so this is the limit of most States. In eight States it is %s.", p.CompositionThresholdSpecial)),
	})
	if lowerState != "" {
		detail := fmt.Sprintf("The limit is %s in %s, not the %s of most States.", limit, lowerState, p.CompositionThreshold)
		if turnover > limit && turnover <= p.CompositionThreshold {
			detail += " Versions of this tool before 22 December 2026 used the higher figure in every State, so it may have told you that you qualify. At this turnover you do not."
		}
		add(Check{Rule: "Notification 14/2019-Central Tax", Test: "Lower limit in your State", Pass: true, Advice: true, Detail: detail})
	}
	if !known && turnover > p.CompositionThresholdSpecial && turnover <= p.CompositionThreshold {
		e.NeedsState = true
		add(Check{Rule: "Notification 14/2019-Central Tax", Test: "Which State you are registered in", Pass: false, Advice: true,
			Detail: fmt.Sprintf("Choose your State above. In Arunachal Pradesh, Manipur, Meghalaya, Mizoram, Nagaland, Sikkim, Tripura and Uttarakhand the limit is %s, and your turnover is above that.", p.CompositionThresholdSpecial)})
	}
	add(Check{
		Rule:   "CGST Act 2017, s. 10(3)",
		Test:   fmt.Sprintf("Turnover so far in %s not above %s", fyLabel, limit),
		Pass:   fyToDate <= limit,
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
	if b.SellsViaAggregator && SpecifiedPremises(b, p) {
		add(Check{
			Rule:   "CGST Act 2017, s. 10(2)(d) and s. 52",
			Test:   "No services sold through an operator that collects tax at source",
			Pass:   false,
			Detail: "Section 9(5) does not cover a restaurant at specified premises, so the operator collects tax at source on its orders. Section 10(2)(d) bars composition for a supplier of services through such an operator.",
		})
	} else if b.SellsViaAggregator {
		add(Check{
			Rule:   "CGST Act 2017, s. 10(2)(d) and s. 9(5)",
			Test:   "Selling through an e-commerce operator",
			Pass:   false,
			Advice: true,
			Detail: "Section 10(2)(d) bars composition for supplies through an operator that must collect tax at source; for restaurant service the operator pays the tax itself under s. 9(5) instead. How the two meet for a composition restaurant has been read differently — confirm with your tax adviser before you opt in.",
		})
	}

	state, threshold := b.homeState(), p.RegistrationThreshold
	if slices.Contains(lowRegistrationStates, state) {
		threshold = min(threshold, lowRegistrationThreshold)
	}
	switch {
	case b.PrevFYTurnover > threshold:
		e.RegistrationNote = fmt.Sprintf("Last year's turnover of %s is above the %s registration threshold (CGST Act s. 22), so registration is required.", b.PrevFYTurnover, threshold)
	case fyToDate > threshold:
		e.RegistrationNote = fmt.Sprintf("This year's turnover in your sales register, %s, is above the %s registration threshold (CGST Act s. 22), so registration is required.", fyToDate, threshold)
	case state == "" && b.PrevFYTurnover > lowRegistrationThreshold:
		e.RegistrationNote = fmt.Sprintf("Last year's turnover of %s is within the %s registration threshold of most States, but above the %s one of Manipur, Mizoram, Nagaland and Tripura (CGST Act s. 22). Choose your State above to see which applies.", b.PrevFYTurnover, threshold, lowRegistrationThreshold)
	default:
		e.RegistrationNote = fmt.Sprintf("Last year's turnover of %s is within the %s registration threshold for a supplier of services (CGST Act s. 22; check current rules). You may not need to register at all, unless another rule makes registration compulsory.", b.PrevFYTurnover, threshold)
	}

	if e.NeedsState {
		e.Eligible = false
	}
	e.Comparison = compareSchemes(b, p)
	if !on.Before(SameLineCreditFrom) && !SpecifiedPremises(b, p) && b.PrevFYTurnover > 0 {
		e.Comparison.Note += " The regular figure leaves out the credit now allowed on bought-in restaurant service or outdoor catering. If you sub-contract a lot, regular is better than it looks here."
	}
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
