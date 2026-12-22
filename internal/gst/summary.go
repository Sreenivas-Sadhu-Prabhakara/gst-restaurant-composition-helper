package gst

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Tax is a value and the CGST and SGST on it.
type Tax struct {
	Value Paise `json:"value"`
	CGST  Paise `json:"cgst"`
	SGST  Paise `json:"sgst"`
}

func (t *Tax) add(o Tax) { t.Value += o.Value; t.CGST += o.CGST; t.SGST += o.SGST }

// B2BRow is the taxable sales to one registered customer.
type B2BRow struct {
	GSTIN    string `json:"gstin"`
	Invoices int    `json:"invoices"`
	Tax
}

// ECORow is the sales through one e-commerce operator. The tax is the
// restaurant's own, and is zero where the operator pays it under s. 9(5).
type ECORow struct {
	Operator string `json:"operator"`
	GSTIN    string `json:"gstin"`
	Entries  int    `json:"entries"`
	Tax
}

// Credit is input tax credit by head.
type Credit struct {
	CGST Paise `json:"cgst"`
	SGST Paise `json:"sgst"`
	IGST Paise `json:"igst"`
}

// ReturnRow is one figure to carry into a return.
type ReturnRow struct {
	Form  string `json:"form"`
	Table string `json:"table"`
	What  string `json:"what"`
	Tax
}

// Due is one filing and its default due date.
type Due struct {
	Form string `json:"form"`
	Date string `json:"date"`
	What string `json:"what"`
}

// Summary is a filing period worked out: the liability and the figures for
// the returns.
type Summary struct {
	Period    string    `json:"period"` // "2026-11" or "2026-10 to 2026-12"
	From      string    `json:"from"`
	To        string    `json:"to"`
	Treatment Treatment `json:"treatment"`
	Entries   int       `json:"entries"`

	B2C         Tax         `json:"b2c"`
	B2B         []B2BRow    `json:"b2b"`
	ECO         []ECORow    `json:"eco"`
	ECOTotal    Paise       `json:"ecoTotal"`
	NonGST      Paise       `json:"nonGst"`
	Composition Tax         `json:"composition"` // turnover and composition tax
	Output      Tax         `json:"output"`      // all tax this business owes for the period
	CreditTaken Credit      `json:"creditTaken"` // ITC the period may use
	CreditOld   Tax         `json:"creditOld"`   // the part of CreditTaken left over from last month, where entered apart
	CreditUsed  Credit      `json:"creditUsed"`
	CreditLeft  Credit      `json:"creditLeft"`
	Cash        Tax         `json:"cash"` // to pay in cash (Value unused)
	Returns     []ReturnRow `json:"returns"`
	Dues        []Due       `json:"dues"`
	Warnings    []string    `json:"warnings"`
}

// PeriodFor is the filing period that contains month: the month itself for a
// regular taxpayer, the quarter for a composition one.
func PeriodFor(scheme Scheme, month time.Time) (from, to time.Time) {
	from = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	if scheme == Composition {
		from = time.Date(month.Year(), ((month.Month()-1)/3)*3+1, 1, 0, 0, 0, 0, time.UTC)
		return from, from.AddDate(0, 3, -1)
	}
	return from, from.AddDate(0, 1, -1)
}

// Summarise works out the period containing month.
func (r *Register) Summarise(month time.Time) Summary {
	from, to := PeriodFor(r.Business.Scheme, month)
	t := Determine(r.Business, r.Params, from)
	s := Summary{
		From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Treatment: t,
		B2B: []B2BRow{}, ECO: []ECORow{}, Returns: []ReturnRow{}, Dues: []Due{}, Warnings: []string{},
	}
	s.Period = from.Format("2006-01")
	if t.Scheme == Composition {
		s.Period += " to " + to.Format("2006-01")
	}
	half := t.RateBps / 2

	b2b := map[string]*B2BRow{}
	eco := map[string]*ECORow{}
	liquorSeen := false
	// What this business supplies, for the credit allowed at 5%: it is only for
	// buying in the same service as the one supplied.
	sellsCatering := r.Business.Kind == OutdoorCatering
	sellsRestaurant := !sellsCatering
	for _, sale := range r.Sales {
		day, err := ParseDay(sale.Date)
		if err != nil || day.Before(from) || day.After(to) {
			continue
		}
		s.Entries++
		value := valueOf(sale, t)
		if sale.Category == Liquor {
			s.NonGST += value
			liquorSeen = true
			continue
		}
		if sale.Channel == Catering {
			sellsCatering = true
		} else {
			sellsRestaurant = true
		}
		var line Tax
		if t.Scheme != Composition && (sale.Channel != Aggregator || !t.OperatorPays) {
			line = lineTax(sale, value, half, t.RateBps)
		}
		if sale.Channel == Aggregator {
			key := sale.Aggregator + "\x00" + sale.AggregatorGSTIN
			row := eco[key]
			if row == nil {
				row = &ECORow{Operator: sale.Aggregator, GSTIN: sale.AggregatorGSTIN}
				eco[key] = row
			}
			row.Entries++
			row.add(Tax{Value: value, CGST: line.CGST, SGST: line.SGST})
			s.ECOTotal += value
			if t.OperatorPays {
				continue
			}
		}
		switch {
		case t.Scheme == Composition:
			s.Composition.Value += value
		case sale.RecipientGSTIN == "":
			s.B2C.add(line)
		default:
			row := b2b[sale.RecipientGSTIN]
			if row == nil {
				row = &B2BRow{GSTIN: sale.RecipientGSTIN}
				b2b[sale.RecipientGSTIN] = row
			}
			row.Invoices++
			row.add(line)
		}
	}
	for _, row := range b2b {
		s.B2B = append(s.B2B, *row)
	}
	slices.SortFunc(s.B2B, func(a, b B2BRow) int { return strings.Compare(a.GSTIN, b.GSTIN) })
	for _, row := range eco {
		s.ECO = append(s.ECO, *row)
	}
	slices.SortFunc(s.ECO, func(a, b ECORow) int { return strings.Compare(a.Operator+a.GSTIN, b.Operator+b.GSTIN) })

	if t.Scheme == Composition {
		c := TaxAt(s.Composition.Value, half)
		s.Composition.CGST, s.Composition.SGST = c, c
		s.Output = s.Composition
		s.Cash = s.Composition
		s.Cash.Value = 0
		if liquorSeen {
			s.Warnings = append(s.Warnings, "Liquor sales are recorded in this quarter. A business making supplies outside GST cannot be under composition (CGST Act s. 10(2)(b)).")
		}
		if len(s.ECO) > 0 && !t.OperatorPays {
			s.Warnings = append(s.Warnings, "Aggregator sales are counted in composition turnover: s. 9(5) does not cover a restaurant at specified premises, so the operator does not pay the tax. Selling services through an operator that collects tax at source also bars composition (CGST Act s. 10(2)(d)). Speak to your tax adviser."+oldAggregatorFigures(to))
		} else if len(s.ECO) > 0 {
			s.Warnings = append(s.Warnings, "Aggregator sales are left out of composition turnover because the operator pays the tax on them under s. 9(5). Confirm this treatment with your tax adviser.")
		}
		if len(r.itcIn(from, to)) > 0 {
			s.Warnings = append(s.Warnings, "Input tax credit is recorded for this quarter, but a composition taxpayer cannot claim it (CGST Act s. 10(4)). It is ignored.")
		}
	} else {
		s.Output = s.B2C
		for _, row := range s.B2B {
			s.Output.add(row.Tax)
		}
		if len(s.ECO) > 0 && !t.OperatorPays {
			s.Warnings = append(s.Warnings, fmt.Sprintf("Aggregator sales of %s are taxed here at your own %s. Section 9(5) does not cover a restaurant at specified premises, so the operator does not pay this GST.%s", s.ECOTotal, pct(t.RateBps), oldAggregatorFigures(to)))
		}
		var general, sameLine Credit
		var brought Tax
		var overCap Paise
		if entries := r.itcIn(from, to); len(entries) > 0 { // one a month, and the period is a month
			e := entries[0]
			general = Credit{CGST: e.CGST, SGST: e.SGST, IGST: e.IGST}
			if t.SameLineITC {
				if out := e.SameLine.Catering.CGST + e.SameLine.Catering.SGST; out > 0 && !sellsCatering {
					s.Warnings = append(s.Warnings, fmt.Sprintf("Credit of %s on bought-in catering is left out. Only a business that supplies outdoor catering itself may take it, and no sale this month is on the Catering channel. If the event is in a later month, enter this credit in that month.", out))
					e.SameLine.Catering = Tax{}
				}
				if out := e.SameLine.Restaurant.CGST + e.SameLine.Restaurant.SGST; out > 0 && !sellsRestaurant {
					s.Warnings = append(s.Warnings, fmt.Sprintf("Credit of %s on bought-in restaurant service is left out. Only a business that supplies restaurant service itself may take it, and every sale this month is catering.", out))
					e.SameLine.Restaurant = Tax{}
				}
			}
			sameLine, overCap = e.SameLine.Allowed()
			brought = e.SameLine.Brought
		}
		switch {
		case t.ITC:
			s.CreditTaken = general
			if sameLine != (Credit{}) {
				s.Warnings = append(s.Warnings, fmt.Sprintf("Credit on bought-in restaurant service or catering is recorded in its own boxes for this month and is not counted. At %s put it in the main credit boxes, without the 5%% cap.", pct(t.RateBps)))
			}
		case t.SameLineITC:
			s.CreditTaken, s.CreditOld = sameLine, brought
			if general != (Credit{}) {
				s.Warnings = append(s.Warnings, fmt.Sprintf("General input tax credit is recorded for this month. At %s it is ignored — do not claim it in GSTR-3B. Only tax on bought-in restaurant service or outdoor catering counts. If some of this is for that, enter it in those boxes below.", pct(t.RateBps)))
			}
			if overCap > 0 {
				s.Warnings = append(s.Warnings, fmt.Sprintf("%s of the tax on bought-in catering is above the cap of 2.5%% CGST and 2.5%% SGST. It is left out — do not claim it in GSTR-3B.", overCap))
			}
		case general != (Credit{}) || sameLine != (Credit{}):
			s.Warnings = append(s.Warnings, fmt.Sprintf("Input tax credit is recorded for this month, but up to 31 October 2026 service at %s was taxed on condition that no credit is taken. It is ignored — do not claim it in GSTR-3B.", pct(t.RateBps)))
		}
		s.CreditUsed, s.CreditLeft, s.Cash = SetOff(s.Output, s.CreditTaken)
	}
	if len(s.ECO) > 0 && t.OperatorPays && r.Business.Kind == OutdoorCatering {
		s.Warnings = append(s.Warnings, cateringOnPlatform)
	}
	if len(s.ECO) > 0 && t.OperatorPays && to.Before(operatorPaysFrom) {
		s.Warnings = append(s.Warnings, "Operators have paid the GST on restaurant service only since 1 January 2022. For this period the restaurant owed it, and the figures here leave it out.")
	}
	if s.Entries == 0 {
		s.Warnings = append(s.Warnings, "No sales are recorded for this period. A nil return still has to be filed.")
	}
	s.Returns = returnRows(s)
	s.Dues = dues(t.Scheme, to, r.Params)
	return s
}

// lineTax is the taxable value and CGST and SGST of one sale. An exclusive
// amount is taxed head by head at half the rate, as a bill shows it; an
// inclusive one has its tax backed out and split, so the parts add back to
// what the customer paid.
func lineTax(sale Sale, value Paise, halfBps, rateBps int) Tax {
	if sale.TaxInclusive {
		_, tax := BackOut(sale.Amount, rateBps)
		c, sg := Halves(tax)
		return Tax{Value: value, CGST: c, SGST: sg}
	}
	h := TaxAt(value, halfBps)
	return Tax{Value: value, CGST: h, SGST: h}
}

func (r *Register) itcIn(from, to time.Time) []ITCEntry {
	var out []ITCEntry
	for _, e := range r.ITC {
		m, err := ParseMonth(e.Month)
		if err == nil && !m.Before(from) && !m.After(to) {
			out = append(out, e)
		}
	}
	return out
}

// SetOff uses input tax credit against CGST and SGST output tax and returns
// what was used, what is left to carry forward, and the cash still to pay.
//
// IGST credit goes first, as CGST Rules r. 88A requires, and is pointed at
// whichever head its own credit cannot cover, so the cash outgo is the least
// the rules allow. CGST credit is never used against SGST nor the other way
// round (CGST Act s. 49(5)).
func SetOff(out Tax, credit Credit) (used, left Credit, cash Tax) {
	needC := max(0, out.CGST-credit.CGST)
	needS := max(0, out.SGST-credit.SGST)
	iC := min(credit.IGST, needC)
	iS := min(credit.IGST-iC, needS)
	rest := credit.IGST - iC - iS
	// IGST must be exhausted before CGST/SGST credit is touched.
	eC := min(rest, out.CGST-iC)
	rest -= eC
	eS := min(rest, out.SGST-iS)
	rest -= eS
	iC, iS = iC+eC, iS+eS

	usedC := min(credit.CGST, out.CGST-iC)
	usedS := min(credit.SGST, out.SGST-iS)
	used = Credit{CGST: usedC, SGST: usedS, IGST: iC + iS}
	left = Credit{CGST: credit.CGST - usedC, SGST: credit.SGST - usedS, IGST: rest}
	cash = Tax{CGST: out.CGST - iC - usedC, SGST: out.SGST - iS - usedS}
	return used, left, cash
}

// operatorPaysFrom is the day s. 9(5) began to cover restaurant service:
// Notification 17/2021-Central Tax (Rate).
var operatorPaysFrom = time.Date(2022, time.January, 1, 0, 0, 0, 0, time.UTC)

// oldAggregatorFigures tells an owner whose earlier months were worked out
// wrongly by this tool that those figures were short. A period still open when
// this was put right cannot have been filed on them.
func oldAggregatorFigures(to time.Time) string {
	if !to.Before(time.Date(2026, time.December, 22, 0, 0, 0, 0, time.UTC)) {
		return ""
	}
	return " Versions of this tool before 22 December 2026 left these sales out of your tax. If you filed on those figures, tax is still due: ask your tax adviser how to correct the return."
}

const dueNote = "default due day, check current rules"

func returnRows(s Summary) []ReturnRow {
	var rows []ReturnRow
	if s.Treatment.Scheme == Composition {
		rows = append(rows,
			ReturnRow{Form: "CMP-08", Table: "Outward supplies", What: "Turnover for the quarter and composition tax on it", Tax: s.Composition},
		)
		if s.ECOTotal > 0 && s.Treatment.OperatorPays {
			rows = append(rows, ReturnRow{Form: "CMP-08", Table: "—", What: "Aggregator sales, tax paid by the operator under s. 9(5) — kept out of turnover above; confirm with your adviser", Tax: Tax{Value: s.ECOTotal}})
		}
		return rows
	}
	var b2b Tax
	for _, row := range s.B2B {
		b2b.add(row.Tax)
	}
	if b2b.Value > 0 {
		rows = append(rows, ReturnRow{Form: "GSTR-1", Table: "4A (B2B)", What: fmt.Sprintf("Invoices to registered customers at %s, one line per invoice", pct(s.Treatment.RateBps)), Tax: b2b})
	}
	rows = append(rows, ReturnRow{Form: "GSTR-1", Table: "7 (B2C others)", What: fmt.Sprintf("Sales to unregistered customers at %s, intra-State", pct(s.Treatment.RateBps)), Tax: s.B2C})
	if s.NonGST > 0 {
		rows = append(rows, ReturnRow{Form: "GSTR-1", Table: "8 (non-GST)", What: "Alcoholic liquor, outside GST", Tax: Tax{Value: s.NonGST}})
	}
	if s.ECOTotal > 0 && !s.Treatment.OperatorPays {
		eco := Tax{Value: s.ECOTotal}
		for _, row := range s.ECO {
			eco.CGST += row.CGST
			eco.SGST += row.SGST
		}
		rows = append(rows, ReturnRow{Form: "GSTR-1", Table: "14 (through e-commerce, s. 52)", What: "Of the sales above, those through operators who collect tax at source — by operator GSTIN", Tax: eco})
	} else if s.ECOTotal > 0 {
		rows = append(rows, ReturnRow{Form: "GSTR-1", Table: "14 (through e-commerce, s. 9(5))", What: "Sales through operators who pay the tax — by operator GSTIN", Tax: Tax{Value: s.ECOTotal}})
	}
	rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "3.1(a)", What: "Outward taxable supplies", Tax: s.Output})
	if s.NonGST > 0 {
		rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "3.1(e)", What: "Non-GST outward supplies", Tax: Tax{Value: s.NonGST}})
	}
	if s.ECOTotal > 0 && s.Treatment.OperatorPays {
		rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "3.1.1(ii)", What: "Supplies through e-commerce operators on which they pay tax", Tax: Tax{Value: s.ECOTotal}})
	}
	if s.Treatment.ITC {
		rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "4(A)", What: "Input tax credit available (IGST is not shown in these columns: " + s.CreditTaken.IGST.String() + ")", Tax: Tax{CGST: s.CreditTaken.CGST, SGST: s.CreditTaken.SGST}})
	}
	if fresh := (Tax{CGST: s.CreditTaken.CGST - s.CreditOld.CGST, SGST: s.CreditTaken.SGST - s.CreditOld.SGST}); s.Treatment.SameLineITC && fresh != (Tax{}) {
		rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "4(A)", What: "This month's input tax credit on bought-in restaurant service or outdoor catering, after the cap", Tax: fresh})
	}
	rows = append(rows, ReturnRow{Form: "GSTR-3B", Table: "6.1", What: "Tax paid in cash", Tax: s.Cash})
	return rows
}

func dues(scheme Scheme, end time.Time, p Params) []Due {
	next := time.Date(end.Year(), end.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	on := func(day int) string { return next.AddDate(0, 0, day-1).Format(time.DateOnly) }
	if scheme == Composition {
		return []Due{{Form: "CMP-08", Date: on(p.CMP08DueDay), What: "quarterly statement and payment — " + dueNote}}
	}
	return []Due{
		{Form: "GSTR-1", Date: on(p.GSTR1DueDay), What: "monthly outward supplies — " + dueNote},
		{Form: "GSTR-3B", Date: on(p.GSTR3BDueDay), What: "monthly summary return and payment — " + dueNote},
	}
}
