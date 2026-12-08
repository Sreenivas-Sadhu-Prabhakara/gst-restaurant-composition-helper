package gst

import (
	"errors"
	"fmt"
)

// Bill is one customer bill as printed, for checking.
type Bill struct {
	FoodSubtotal  Paise `json:"foodSubtotal"`  // food and soft drinks, before tax
	ServiceCharge Paise `json:"serviceCharge"` // if one was added
	Discount      Paise `json:"discount"`      // given before tax
	Liquor        Paise `json:"liquor"`        // alcoholic drinks on the same bill
	ChargedCGST   Paise `json:"chargedCgst"`
	ChargedSGST   Paise `json:"chargedSgst"`
}

// BillCheck is what the bill should have said and how far it was off.
type BillCheck struct {
	Taxable     Paise    `json:"taxable"`
	CGST        Paise    `json:"cgst"`
	SGST        Paise    `json:"sgst"`
	Total       Paise    `json:"total"` // what the customer should pay, liquor included
	Charged     Paise    `json:"charged"`
	Difference  Paise    `json:"difference"` // charged − correct tax; positive is overcharged
	ChargedRate string   `json:"chargedRate"`
	OK          bool     `json:"ok"`
	Verdict     string   `json:"verdict"`
	Notes       []string `json:"notes"`
}

// CheckBill recomputes the GST on a bill under the business's treatment and
// says whether the bill charged the right amount. A rupee either way is
// rounding, not a mistake.
func CheckBill(b Bill, t Treatment) (BillCheck, error) {
	for _, v := range []Paise{b.FoodSubtotal, b.ServiceCharge, b.Discount, b.Liquor, b.ChargedCGST, b.ChargedSGST} {
		if v < 0 {
			return BillCheck{}, errNegative
		}
		if v > MaxEntry {
			return BillCheck{}, fmt.Errorf("%s is larger than one bill can be", v)
		}
	}
	if b.Discount > b.FoodSubtotal+b.ServiceCharge {
		return BillCheck{}, errors.New("the discount is more than the bill")
	}
	c := BillCheck{Notes: []string{}}
	c.Taxable = b.FoodSubtotal + b.ServiceCharge - b.Discount
	c.Charged = b.ChargedCGST + b.ChargedSGST
	if c.Taxable > 0 {
		c.ChargedRate = pct(int(mulDiv(c.Charged, 10_000, int64(c.Taxable))))
	}
	if t.CollectTax {
		h := TaxAt(c.Taxable, t.RateBps/2)
		c.CGST, c.SGST = h, h
	}
	c.Total = c.Taxable + c.CGST + c.SGST + b.Liquor
	c.Difference = c.Charged - c.CGST - c.SGST
	c.OK = c.Difference >= -100 && c.Difference <= 100

	switch {
	case !t.CollectTax && c.Charged > 0:
		c.OK = false
		c.Verdict = fmt.Sprintf("A composition business must not charge GST at all (CGST Act s. 10(4)). This bill collected %s that the customer should get back; the bill should be a bill of supply.", c.Charged)
	case !t.CollectTax:
		c.Verdict = "Correct: no GST on a composition bill of supply. Your own composition tax is paid out of turnover, not shown to the customer."
	case c.OK:
		c.Verdict = fmt.Sprintf("Correct: %s on %s is %s CGST and %s SGST.", pct(t.RateBps), c.Taxable, c.CGST, c.SGST)
	case c.Difference > 0:
		c.Verdict = fmt.Sprintf("Overcharged by %s. The bill charged about %s; the rate for this business is %s.", c.Difference, c.ChargedRate, pct(t.RateBps))
	default:
		c.Verdict = fmt.Sprintf("Undercharged by %s. The bill charged about %s; the rate for this business is %s, and the shortfall is still yours to pay.", -c.Difference, c.ChargedRate, pct(t.RateBps))
	}
	if b.ChargedCGST != b.ChargedSGST && t.CollectTax {
		c.Notes = append(c.Notes, "CGST and SGST on an intra-State bill should be equal halves.")
	}
	if b.ServiceCharge > 0 {
		c.Notes = append(c.Notes, "A service charge is part of the value of the supply, so GST is charged on it too. Under the CCPA's 2022 guidelines it cannot be added by default or made compulsory.")
	}
	if b.Liquor > 0 {
		c.Notes = append(c.Notes, "Liquor is outside GST and is left out of the tax above. Bill it separately with the State's excise or VAT, which this tool does not compute.")
	}
	return c, nil
}
