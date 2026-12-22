package gst

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Kind is what sort of food business this is, which is what decides the rate.
type Kind string

const (
	Standalone      Kind = "standalone"       // restaurant, dhaba, eatery, café, takeaway counter
	CloudKitchen    Kind = "cloud-kitchen"    // delivery-only kitchen
	HotelRestaurant Kind = "hotel-restaurant" // restaurant inside premises that also let rooms
	OutdoorCatering Kind = "outdoor-catering" // catering at the customer's venue
)

// Scheme is how the business is registered for GST.
type Scheme string

const (
	Regular     Scheme = "regular"
	Composition Scheme = "composition"
)

// Business is the owner's answers about the business, kept in the data file.
type Business struct {
	Name  string `json:"name"`
	GSTIN string `json:"gstin"`
	// Where the business is registered, for the composition limit: the GST code
	// of one of lowerLimitStates, OtherState, or empty if not answered (then the
	// GSTIN, if there is one, says).
	State  string `json:"state"`
	Kind   Kind   `json:"kind"`
	Scheme Scheme `json:"scheme"`
	// Highest value of supply of any one unit of accommodation per day in the
	// preceding financial year. Only meaningful for a hotel restaurant.
	HotelMaxUnitValuePrevFY Paise `json:"hotelMaxUnitValuePrevFY"`
	// The hotel has declared its premises "specified premises" for the year.
	DeclaredSpecified bool `json:"declaredSpecified"`
	// Alcoholic liquor for human consumption is outside GST.
	ServesLiquor bool `json:"servesLiquor"`
	// Any supply to a customer in another State.
	InterStateSupplies bool `json:"interStateSupplies"`
	// Sells through Swiggy, Zomato or any other e-commerce operator.
	SellsViaAggregator bool `json:"sellsViaAggregator"`
	// Aggregate turnover of the preceding financial year (all India, same PAN).
	PrevFYTurnover Paise `json:"prevFYTurnover"`
	// Of that, services other than restaurant service (room rent, hall hire).
	PrevFYOtherServices Paise `json:"prevFYOtherServices"`
}

// OtherState is any State or Union Territory outside lowerLimitStates.
const OtherState = "other"

// stateOf turns the first two characters of a GSTIN into a State answer.
func stateOf(gstin string) string {
	if len(gstin) < 2 {
		return ""
	}
	if _, lower := lowerLimitStates[gstin[:2]]; lower {
		return gstin[:2]
	}
	return OtherState
}

// homeState is the State answer: as chosen, else from the GSTIN, else empty.
func (b Business) homeState() string {
	if b.State != "" {
		return b.State
	}
	return stateOf(b.GSTIN)
}

// CompositionLimit is the turnover limit for this business, the name of the
// lower-limit State it is in (if it is in one), and whether the State is known.
func CompositionLimit(b Business, p Params) (limit Paise, lowerState string, known bool) {
	state := b.homeState()
	if name, lower := lowerLimitStates[state]; lower {
		return p.CompositionThresholdSpecial, name, true
	}
	return p.CompositionThreshold, "", state != ""
}

var gstinShape = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

const gstinAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// CheckGSTIN accepts an empty value (unregistered, or not typed yet) or a
// fifteen-character GSTIN whose shape and check character are right. It does
// not, and cannot, say that the GSTIN is registered: this tool is offline.
func CheckGSTIN(raw string) (string, error) {
	g := strings.ToUpper(strings.TrimSpace(raw))
	if g == "" {
		return "", nil
	}
	if !gstinShape.MatchString(g) {
		return "", fmt.Errorf("%q is not shaped like a GSTIN (2-digit state code, 10-character PAN, entity number, Z, check character)", raw)
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(gstinAlphabet, g[i])
		product := v * (1 + i%2)
		sum += product/36 + product%36
	}
	want := gstinAlphabet[(36-sum%36)%36]
	if g[14] != want {
		return "", fmt.Errorf("%q has the wrong check character — look for a mistyped letter or digit", raw)
	}
	return g, nil
}

// Normalise tidies the answers and fills the defaults.
func (b *Business) Normalise() {
	b.Name = strings.TrimSpace(b.Name)
	b.GSTIN = strings.ToUpper(strings.TrimSpace(b.GSTIN))
	if b.Kind == "" {
		b.Kind = Standalone
	}
	if b.Scheme == "" {
		b.Scheme = Regular
	}
}

// Validate refuses an answer the rules cannot work with.
func (b Business) Validate() error {
	switch b.Kind {
	case Standalone, CloudKitchen, HotelRestaurant, OutdoorCatering:
	default:
		return fmt.Errorf("%q is not a business type: use standalone, cloud-kitchen, hotel-restaurant or outdoor-catering", b.Kind)
	}
	switch b.Scheme {
	case Regular, Composition:
	default:
		return fmt.Errorf("%q is not a scheme: use regular or composition", b.Scheme)
	}
	if _, err := CheckGSTIN(b.GSTIN); err != nil {
		return err
	}
	if _, lower := lowerLimitStates[b.State]; b.State != "" && b.State != OtherState && !lower {
		return fmt.Errorf("%q is not a State choice", b.State)
	}
	if fromGSTIN := stateOf(b.GSTIN); b.State != "" && fromGSTIN != "" && b.State != fromGSTIN {
		return fmt.Errorf("the State chosen does not match the GSTIN, which starts with State code %s", b.GSTIN[:2])
	}
	for _, v := range []Paise{b.HotelMaxUnitValuePrevFY, b.PrevFYTurnover, b.PrevFYOtherServices} {
		if v < 0 {
			return errNegative
		}
		if v > MaxEntry*100 {
			return fmt.Errorf("%s is larger than this tool handles", v)
		}
	}
	if b.PrevFYOtherServices > b.PrevFYTurnover {
		return fmt.Errorf("other services (%s) cannot be more than the whole turnover (%s)", b.PrevFYOtherServices, b.PrevFYTurnover)
	}
	return nil
}

// Basis is one reason behind a result, with the rule it comes from.
type Basis struct {
	Rule string `json:"rule"`
	Text string `json:"text"`
}

// Treatment is the answer to "how do I charge and file GST?".
type Treatment struct {
	Scheme            Scheme   `json:"scheme"`
	RateBps           int      `json:"rateBps"`
	OperatorPays      bool     `json:"operatorPays"` // an e-commerce operator pays the GST on its orders, s. 9(5)
	ECORateBps        int      `json:"ecoRateBps"`   // the rate it pays; 0 when the restaurant pays its own
	ITC               bool     `json:"itc"`
	SameLineITC       bool     `json:"sameLineItc"` // only the credit allowed at 5% since SameLineCreditFrom
	CollectTax        bool     `json:"collectTax"`
	Document          string   `json:"document"`
	SpecifiedPremises bool     `json:"specifiedPremises"`
	Headline          string   `json:"headline"`
	Basis             []Basis  `json:"basis"`
	Warnings          []string `json:"warnings"`
}

// cateringOnPlatform is said to a caterer who sells through an operator: s. 9(5)
// names restaurant service, and Notification 11/2017-CT(Rate), para 4 (xxxii)
// and (xxxiii), defines outdoor catering apart from it.
const cateringOnPlatform = "The operator pays the GST only on restaurant service, such as meals ordered for delivery. Catering for an event booked through a platform is outdoor catering, so you pay that GST yourself. Enter it on the Catering channel, not Aggregator."

// SpecifiedPremises reports whether a hotel restaurant is in "specified
// premises": the value test on the preceding year's accommodation, or the
// hotel's own declaration. Only a hotel restaurant can be.
func SpecifiedPremises(b Business, p Params) bool {
	return b.Kind == HotelRestaurant && (b.DeclaredSpecified || b.HotelMaxUnitValuePrevFY > p.SpecifiedUnitValue)
}

// Determine works out the GST treatment on a day for the business as the owner
// has described it.
func Determine(b Business, p Params, on time.Time) Treatment {
	t := Treatment{Scheme: b.Scheme, Basis: []Basis{}, Warnings: []string{}}
	t.SpecifiedPremises = SpecifiedPremises(b, p)
	// Section 9(5) leaves out restaurants at specified premises: Notification
	// 17/2017-CT(Rate) as amended by 17/2021 (from 1 January 2022) and 08/2025.
	t.OperatorPays = !t.SpecifiedPremises
	if t.OperatorPays {
		t.ECORateBps = p.StandardRateBps
		if b.SellsViaAggregator && b.Kind == OutdoorCatering {
			t.Warnings = append(t.Warnings, cateringOnPlatform)
		}
	}

	if b.Scheme == Composition {
		t.RateBps = p.CompositionRateBps
		t.Document = "bill of supply"
		t.Headline = fmt.Sprintf("Composition: pay %s of turnover yourself, charge the customer no GST, issue a bill of supply", pct(p.CompositionRateBps))
		t.Basis = append(t.Basis,
			Basis{"CGST Act 2017, s. 10(1)(b); CGST Rules, r. 7", fmt.Sprintf("A restaurant under composition pays %s of its turnover in the State (half CGST, half SGST). Check current rules.", pct(p.CompositionRateBps))},
			Basis{"CGST Act 2017, s. 10(4)", "A composition taxpayer may not collect tax from the customer and may not claim input tax credit."},
			Basis{"CGST Rules, r. 5", "The bill must be a bill of supply marked as issued by a composition taxable person; the same words go on the signboard."},
		)
		if t.SpecifiedPremises {
			t.Warnings = append(t.Warnings, "These are specified premises: a hotel letting rooms supplies accommodation, a service the restaurant composition scheme only allows up to a small share of turnover. Check eligibility below.")
		}
		return t
	}

	t.Document = "tax invoice"
	t.CollectTax = true
	t.SameLineITC = !t.SpecifiedPremises && !on.Before(SameLineCreditFrom)
	credit, condition := "no input tax credit", "on condition that no input tax credit is taken"
	if t.SameLineITC {
		credit = "input tax credit only on the same service bought in"
		condition = "on condition that no input tax credit is taken, except on the same service bought in from another supplier"
	}
	switch {
	case t.SpecifiedPremises:
		t.RateBps, t.ITC = p.SpecifiedRateBps, true
		t.Headline = fmt.Sprintf("Specified premises: charge %s on food and drink, and claim input tax credit", pct(p.SpecifiedRateBps))
		reason := fmt.Sprintf("a unit of accommodation was supplied above %s a day in the preceding financial year", p.SpecifiedUnitValue)
		if b.DeclaredSpecified {
			reason = "the hotel has declared its premises specified premises for the year"
		}
		t.Basis = append(t.Basis,
			Basis{"Notification 11/2017-Central Tax (Rate), as amended", fmt.Sprintf("Restaurant service in specified premises is taxed at %s with input tax credit; the premises are specified because %s. Check current rules.", pct(p.SpecifiedRateBps), reason)},
		)
	case b.Kind == OutdoorCatering:
		t.RateBps = p.StandardRateBps
		t.Headline = fmt.Sprintf("Outdoor catering: charge %s, %s", pct(p.StandardRateBps), credit)
		t.Basis = append(t.Basis, Basis{"Notification 11/2017-Central Tax (Rate), as amended", fmt.Sprintf("Outdoor catering other than at specified premises is taxed at %s, %s. Catering at a specified-premises hotel is taxed like the hotel's restaurant. Check current rules.", pct(p.StandardRateBps), condition)})
	default:
		t.RateBps = p.StandardRateBps
		t.Headline = fmt.Sprintf("Restaurant service: charge %s, %s", pct(p.StandardRateBps), credit)
		t.Basis = append(t.Basis, Basis{"Notification 11/2017-Central Tax (Rate), as amended", fmt.Sprintf("Restaurant service other than in specified premises — dine-in, takeaway and the restaurant's own delivery alike — is taxed at %s, %s. Check current rules.", pct(p.StandardRateBps), condition)})
		if b.Kind == CloudKitchen {
			t.Basis = append(t.Basis, Basis{"CBIC clarification, 2021", "A cloud kitchen or central kitchen supplies restaurant service and is taxed the same way."})
		}
		if b.Kind == HotelRestaurant {
			t.Basis = append(t.Basis, Basis{"Specified-premises test", fmt.Sprintf("No unit of accommodation crossed %s a day last year and no declaration has been made, so a restaurant inside a hotel is taxed like a standalone one.", p.SpecifiedUnitValue)})
		}
	}
	if t.SameLineITC {
		t.Basis = append(t.Basis, Basis{"Notification 06/2026-Central Tax (Rate), from 1 November 2026", "Credit is now allowed at 5% on the same service as the one you supply. For restaurant service: tax on restaurant service bought from another restaurant that is not at specified premises. For outdoor catering: tax on outdoor catering bought from another caterer, up to 2.5% CGST and 2.5% SGST of its price. Credit on everything else (groceries, rent, gas, equipment, platform commission) stays barred. Up to 31 October 2026 no credit at all was allowed."})
	}
	t.Basis = append(t.Basis, Basis{"Since 15 November 2017", "Air-conditioning no longer changes the rate. An AC restaurant outside specified premises charges the same as a non-AC one."})
	if b.SellsViaAggregator && t.SpecifiedPremises {
		t.Basis = append(t.Basis, Basis{"Notification 17/2017-Central Tax (Rate), as amended by 17/2021 and 08/2025", fmt.Sprintf("Section 9(5) does not cover a restaurant at specified premises. On orders through Swiggy, Zomato and the like you charge and pay the %s yourself, and may claim input tax credit. The operator does not pay that GST. It collects tax at source under s. 52 (0.5%% in total since 10 July 2024), which you claim in your cash ledger.", pct(p.SpecifiedRateBps))})
	} else if b.SellsViaAggregator {
		t.Basis = append(t.Basis, Basis{"CGST Act 2017, s. 9(5)", "On orders through an e-commerce operator (Swiggy, Zomato and the like) the operator, not the restaurant, pays the GST. Report those sales, but do not pay tax on them again."})
	}
	if b.ServesLiquor {
		t.Basis = append(t.Basis, Basis{"CGST Act 2017, s. 9(1)", "Alcoholic liquor for human consumption is outside GST. Bill it separately; State excise or VAT applies, which this tool does not compute."})
	}
	return t
}

// pct renders basis points as a percentage: 500 → "5%", 250 → "2.5%".
func pct(bps int) string {
	whole, frac := bps/100, bps%100
	if frac == 0 {
		return fmt.Sprintf("%d%%", whole)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%02d", whole, frac), "0") + "%"
}
