// Package gst holds the rules of the tool: which GST treatment a restaurant
// falls under, whether it may use the composition scheme, and what a month's
// or a quarter's sales come to as tax and as return-ready figures.
//
// Every amount is an integer number of paise. Nothing here touches a float.
package gst

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Paise is an amount of Indian money in paise (1 rupee = 100 paise).
type Paise int64

// MaxEntry caps a single sales entry at ₹100 crore. A restaurant's daily
// takings are nowhere near it; the cap keeps every product of an amount and a
// rate well inside int64.
const MaxEntry Paise = 100_00_00_000_00

// Rupees builds an amount from whole rupees.
func Rupees(r int64) Paise { return Paise(r * 100) }

// ParseRupees reads an amount typed the way people type money in India:
// "1,25,000", "₹ 2,500.50", "Rs. 99". At most two decimal places; no sign.
func ParseRupees(raw string) (Paise, error) {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"₹", "Rs.", "Rs", "INR"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, nil
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if !digits(whole) || (hasDot && (!digits(frac) || len(frac) > 2)) || (hasDot && frac == "") {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Paise(w*100 + f), nil
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// String formats with Indian digit grouping: ₹1,23,45,678.90.
func (p Paise) String() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s₹%s.%02d", sign, groupIndian(v/100), v%100)
}

// Plain formats for a spreadsheet cell: 12345678.90, no symbol, no grouping.
func (p Paise) Plain() string {
	v := int64(p)
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

func groupIndian(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// mulDiv returns a*num/den rounded half up, for a ≥ 0, without overflowing
// for the num ≤ den ratios this package uses (a rate, or a tax back-out).
func mulDiv(a Paise, num, den int64) Paise {
	if den <= 0 {
		panic("gst: mulDiv by a non-positive denominator")
	}
	q, r := int64(a)/den, int64(a)%den
	return Paise(q*num + (r*num+den/2)/den)
}

// TaxAt is the tax on a taxable value at a rate in basis points (500 = 5%).
func TaxAt(value Paise, bps int) Paise { return mulDiv(value, int64(bps), 10_000) }

// BackOut splits a tax-inclusive amount into its taxable value and the tax in
// it, at a rate in basis points. The two always add back to the gross exactly.
func BackOut(gross Paise, bps int) (taxable, tax Paise) {
	taxable = mulDiv(gross, 10_000, int64(10_000+bps))
	return taxable, gross - taxable
}

// Halves splits a tax into its CGST and SGST shares. Where the paise do not
// divide evenly the odd paisa goes to CGST, so the shares always sum to tax.
func Halves(tax Paise) (cgst, sgst Paise) {
	sgst = tax / 2
	return tax - sgst, sgst
}

var errNegative = errors.New("amounts cannot be negative — record a refund as a smaller day's total")
