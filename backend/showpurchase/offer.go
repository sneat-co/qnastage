// Package showpurchase defines organizer show entitlements. Paymentus owns
// provider settlement, balance credits and return amounts.
package showpurchase

import (
	"errors"
	"fmt"
	"time"
)

var ErrCheckoutPlanUnavailable = errors.New("plan checkout unavailable")
var ErrInvalid = errors.New("invalid show purchase")
var ErrCheckoutExpiredUnpaid = errors.New("checkout expired before payment")
var ErrConflict = errors.New("show purchase changed or unavailable")

var (
	ErrRedemptionAudienceExceedsBand = fmt.Errorf("%w: verified show exceeds available capacity", ErrConflict)
	ErrRedemptionAudienceUnverified  = fmt.Errorf("%w: show audience needs verification", ErrConflict)
	ErrRedemptionAudienceUnavailable = errors.New("show audience verification is temporarily unavailable")
)

type Scope struct{ SpaceID, PayerUserID string }
type Offer struct {
	Plan, Tier                    string
	Units, PaidCents, SingleCents int
	OfferVersion                  string `json:"offerVersion,omitempty"`
}

const (
	OfferSoloV1       = "solo-v1"
	OfferStudioV1     = "studio-v1"
	planSoloMonthly   = "solo-monthly"
	planStudioMonthly = "studio-monthly"
)

// monthlySubscriptionOffer freezes the commercial terms associated with the
// new monthly provider SKUs. They carry no legacy audience-tier entitlement.
func monthlySubscriptionOffer(version string) (Offer, error) {
	switch version {
	case OfferSoloV1:
		return Offer{Plan: planSoloMonthly, Units: 1, PaidCents: 1100, SingleCents: 1200, OfferVersion: version}, nil
	case OfferStudioV1:
		return Offer{Plan: planStudioMonthly, Units: 1, PaidCents: 1750, SingleCents: 1900, OfferVersion: version}, nil
	default:
		return Offer{}, ErrInvalid
	}
}

// DemoShowCents is the EUR price of one paid demo show (L37), whatever the
// audience: a demo has the free demo's limits.
const DemoShowCents = 500

// SingleShowSelectionCents is a single show's price: the demo's, or the tier's.
func SingleShowSelectionCents(tier string, demo bool) (int, error) {
	if demo {
		return DemoShowCents, nil
	}
	return SingleShowCents(tier)
}

// SingleShowCents is the purchase-time EUR list price for one audience tier.
func SingleShowCents(tier string) (int, error) { return singleShowCentsV1(tier) }

// singleShowCentsV1 returns the purchase-time EUR list price in cents for one
// audience tier (€19 + €5 × tier).
func singleShowCentsV1(tier string) (int, error) {
	if len(tier) != 1 || tier[0] < '0' || tier[0] > '5' {
		return 0, ErrInvalid
	}
	return 1900 + 500*int(tier[0]-'0'), nil
}

// SelectOffer is the server-side catalogue. Client-supplied amounts never
// determine a checkout, grant or refundable value.
func SelectOffer(plan, tier string) (Offer, error) {
	if isPack(plan) {
		return packOfferV1(plan, tier)
	}
	single, err := SingleShowCents(tier)
	if err != nil {
		return Offer{}, err
	}
	tierIdx := int(tier[0] - '0')
	var units, unitCents int
	switch plan {
	case "weekly":
		units, unitCents = 4, single-1000
	case "monthly":
		units, unitCents = 12, 800+400*tierIdx
	default:
		return Offer{}, ErrInvalid
	}
	return Offer{Plan: plan, Tier: tier, Units: units, PaidCents: units * unitCents, SingleCents: single}, nil
}

// SubscriptionUnitCentsV1 validates the offer against its frozen catalogue.
// Keep this snapshot independent of SelectOffer so a change to the sale price
// cannot reprice a delivered show.
func (o Offer) SubscriptionUnitCentsV1() (int, error) {
	if o.OfferVersion != "" {
		want, err := monthlySubscriptionOffer(o.OfferVersion)
		if err != nil || o != want {
			return 0, ErrConflict
		}
		return want.PaidCents, nil
	}
	single, err := singleShowCentsV1(o.Tier)
	if err != nil || o.SingleCents != single {
		return 0, ErrConflict
	}
	tier := int(o.Tier[0] - '0')
	var units, unitCents int
	switch o.Plan {
	case "weekly":
		units, unitCents = 4, 900+500*tier
	case "monthly":
		units, unitCents = 12, 800+400*tier
	default:
		return 0, ErrConflict
	}
	if o.Units != units || o.PaidCents != units*unitCents {
		return 0, ErrConflict
	}
	return unitCents, nil
}

func (o Offer) Recurring() bool {
	switch o.OfferVersion {
	case "":
		return o.Plan == "weekly" || o.Plan == "monthly"
	case OfferSoloV1:
		return o.Plan == planSoloMonthly
	case OfferStudioV1:
		return o.Plan == planStudioMonthly
	default:
		return false
	}
}

// anniversary preserves the original UTC day where possible, clamping Jan 31
// to Feb 28/29 rather than accidentally unlocking March's show in March twice.
func anniversary(start time.Time, months int) time.Time {
	first := start.AddDate(0, 0, 1-start.Day()).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(start.Day(), last)-1)
}

// CoversTier checks a verified show's size against the purchased capacity.
// Both values must be one of the six published bands.
func (o Offer) CoversTier(showTier string) bool {
	return o.OfferVersion == "" && len(o.Tier) == 1 && o.Tier[0] >= '0' && o.Tier[0] <= '5' &&
		len(showTier) == 1 && showTier[0] >= '0' && showTier[0] <= o.Tier[0]
}
