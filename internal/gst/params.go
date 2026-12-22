package gst

import (
	"errors"
	"fmt"
	"time"
)

// SameLineCreditFrom is the first day on which a 5% supplier may take one kind
// of input tax credit: on restaurant service bought from another restaurant
// (not at specified premises), and on outdoor catering bought from another
// caterer. Up to 31 October 2026 no credit at all was allowed at 5%.
// Source: Notification 06/2026-Central Tax (Rate), 27 October 2026, items
// 7(ii), (iv) and (v). https://www.caalley.com/gst26/cgst-rate-notification-06.pdf
var SameLineCreditFrom = time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)

// SameLineCapHalfBps caps the credit on bought-in catering, per head, at 2.5%
// of what the other caterer charged before tax. Same source.
const SameLineCapHalfBps = 250

// lowerLimitStates are the States, by GST State code, where the composition
// turnover limit is CompositionThresholdSpecial.
// Source: Notification 14/2019-Central Tax, 7 March 2019, in force 1 April 2019.
// https://www.gstcouncil.gov.in/sites/default/files/2024-05/notfctn-14-central-tax-english-2019.pdf
var lowerLimitStates = map[string]string{
	"05": "Uttarakhand", "11": "Sikkim", "12": "Arunachal Pradesh", "13": "Nagaland",
	"14": "Manipur", "15": "Mizoram", "16": "Tripura", "17": "Meghalaya",
}

// lowRegistrationStates are the special category States of CGST Act s. 22, where
// a business must register above lowRegistrationThreshold.
// https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/acts/2017_CGST_act/active/chapter6/section22_v1.00.html
var lowRegistrationStates = []string{"13", "14", "15", "16"} // Nagaland, Manipur, Mizoram, Tripura

const lowRegistrationThreshold = Paise(10_00_000 * 100)

// Params are every rate, threshold and due day the tool uses. Each one has a
// default below and each one is editable in the tool, because rates and
// thresholds are changed by notification and the owner must be able to follow
// the current rule without waiting for a new release.
type Params struct {
	// Restaurant service other than in specified premises: 5%, no input tax
	// credit. Since 15 November 2017 whether the room is air-conditioned does
	// not matter.
	StandardRateBps int `json:"standardRateBps"`
	// Restaurant service in specified premises (a hotel whose accommodation
	// crosses the value test, or that has declared itself): 18% with credit.
	SpecifiedRateBps int `json:"specifiedRateBps"`
	// Composition rate for restaurant service (Schedule II para 6(b)
	// suppliers): 5% of turnover, CGST and SGST half each.
	CompositionRateBps int `json:"compositionRateBps"`
	// Composition is open to a person whose aggregate turnover in the
	// preceding financial year did not exceed this: ₹1.5 crore, or ₹75 lakh
	// for a business registered in one of lowerLimitStates.
	CompositionThreshold        Paise `json:"compositionThreshold"`
	CompositionThresholdSpecial Paise `json:"compositionThresholdSpecial"`
	// Registration threshold for a supplier of services: ₹20 lakh, except in
	// lowRegistrationStates.
	RegistrationThreshold Paise `json:"registrationThreshold"`
	// Specified premises: a hotel where the value of supply of any unit of
	// accommodation in the preceding financial year exceeded this per day.
	SpecifiedUnitValue Paise `json:"specifiedUnitValue"`
	// A composition person may also supply other services up to this share of
	// the preceding year's turnover in the State, or the floor, whichever is
	// higher.
	OtherServicesPercent int   `json:"otherServicesPercent"`
	OtherServicesFloor   Paise `json:"otherServicesFloor"`
	// Due day of the month after the period. Check current rules: these move
	// by notification, and quarterly (QRMP) filers have different days.
	GSTR1DueDay  int `json:"gstr1DueDay"`
	GSTR3BDueDay int `json:"gstr3bDueDay"`
	CMP08DueDay  int `json:"cmp08DueDay"`
}

// DefaultParams are the figures the tool ships with.
func DefaultParams() Params {
	return Params{
		StandardRateBps:             500,
		SpecifiedRateBps:            1800,
		CompositionRateBps:          500,
		CompositionThreshold:        Rupees(1_50_00_000),
		CompositionThresholdSpecial: Rupees(75_00_000),
		RegistrationThreshold:       Rupees(20_00_000),
		SpecifiedUnitValue:          Rupees(7_500),
		OtherServicesPercent:        10,
		OtherServicesFloor:          Rupees(5_00_000),
		GSTR1DueDay:                 11,
		GSTR3BDueDay:                20,
		CMP08DueDay:                 18,
	}
}

// Validate refuses figures that would produce nonsense. A rate must be even
// in basis points so its CGST and SGST halves are whole basis points.
func (p Params) Validate() error {
	for name, bps := range map[string]int{
		"standard rate": p.StandardRateBps, "specified-premises rate": p.SpecifiedRateBps,
		"composition rate": p.CompositionRateBps,
	} {
		if bps < 0 || bps > 4000 {
			return fmt.Errorf("the %s must be between 0%% and 40%%", name)
		}
		if bps%2 != 0 {
			return fmt.Errorf("the %s must split evenly into CGST and SGST (use steps of 0.02%%)", name)
		}
	}
	for name, v := range map[string]Paise{
		"composition threshold": p.CompositionThreshold, "composition threshold for the eight lower-limit States": p.CompositionThresholdSpecial,
		"registration threshold":   p.RegistrationThreshold,
		"specified-premises value": p.SpecifiedUnitValue, "other-services floor": p.OtherServicesFloor,
	} {
		if v <= 0 || v > MaxEntry {
			return fmt.Errorf("the %s must be a positive amount", name)
		}
	}
	if p.OtherServicesPercent < 0 || p.OtherServicesPercent > 100 {
		return errors.New("the other-services share must be between 0 and 100 per cent")
	}
	for name, d := range map[string]int{"GSTR-1": p.GSTR1DueDay, "GSTR-3B": p.GSTR3BDueDay, "CMP-08": p.CMP08DueDay} {
		if d < 1 || d > 28 {
			return fmt.Errorf("the %s due day must be between 1 and 28", name)
		}
	}
	return nil
}
