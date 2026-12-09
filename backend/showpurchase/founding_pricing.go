package showpurchase

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed founding-membership-v1.json
var foundingMembershipV1JSON []byte

// FoundingOffer is the canonical versioned commercial configuration for a
// Founding Membership campaign, shared between Go and websites/qnastage.tv.
type FoundingOffer struct {
	CampaignID        string             `json:"campaignId"`
	OfferVersion      string             `json:"offerVersion"`
	Currency          string             `json:"currency"`
	MilestoneEurCents int                `json:"milestoneEurCents"`
	Tiers             []FoundingTierSpec `json:"tiers"`
}

// FoundingTierSpec defines one Founding Membership tier in integer minor units
// and basis points (100 bp = 1%).
type FoundingTierSpec struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	ContributionCents    int    `json:"contributionCents"`
	CreditsCents         int    `json:"creditsCents"`
	ContributionCentsUSD int    `json:"contributionCentsUsd"`
	CreditsCentsUSD      int    `json:"creditsCentsUsd"`
	DiscountBP           int    `json:"discountBp"`
	InitialAllocation    int    `json:"initialAllocation"`
}

// ResolveCurrencyForBillingCountry applies AskStage's billing-country currency
// lock: US billing addresses lock to USD; all other countries lock to EUR.
func ResolveCurrencyForBillingCountry(countryCode string) string {
	if strings.EqualFold(strings.TrimSpace(countryCode), "US") {
		return "USD"
	}
	return "EUR"
}

// TierContribution returns the upfront contribution, granted credits, EUR-equivalent
// milestone value, and discount basis points for tierID and currency ("EUR" or "USD").
func (f FoundingOffer) TierContribution(tierID, currency string) (contributionMinor, creditsMinor, eurEquivalentCents, discountBP int, ok bool) {
	t, found := f.TierSpec(tierID)
	if !found {
		return 0, 0, 0, 0, false
	}
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "", "EUR":
		return t.ContributionCents, t.CreditsCents, t.ContributionCents, t.DiscountBP, true
	case "USD":
		if t.ContributionCentsUSD <= 0 || t.CreditsCentsUSD <= 0 {
			return 0, 0, 0, 0, false
		}
		return t.ContributionCentsUSD, t.CreditsCentsUSD, t.ContributionCents, t.DiscountBP, true
	default:
		return 0, 0, 0, 0, false
	}
}

// VersionedOfferInCurrency returns the canonical versioned hosting Offer for
// version ("solo-v1" or "studio-v1"), plan ("pack1", "pack5", "pack10",
// "weekly", "monthly"), and currency ("EUR" or "USD").
func VersionedOfferInCurrency(version, plan, currency string) (Offer, error) {
	offer, _, err := versionedOfferInCurrency(version, plan, currency)
	return offer, err
}

var embeddedFoundingOffer = loadFoundingOffer(foundingMembershipV1JSON)

func loadFoundingOffer(data []byte) FoundingOffer {
	var offer FoundingOffer
	if err := json.Unmarshal(data, &offer); err != nil {
		panic("invalid embedded AskStage founding membership offer: " + err.Error())
	}
	return offer
}

// DefaultFoundingOffer returns a copy of the canonical founding-v1 offer.
func DefaultFoundingOffer() FoundingOffer {
	out := embeddedFoundingOffer
	out.Tiers = append([]FoundingTierSpec(nil), embeddedFoundingOffer.Tiers...)
	return out
}

// TierSpec returns the FoundingTierSpec for id (backer, believer, champion).
func (f FoundingOffer) TierSpec(id string) (FoundingTierSpec, bool) {
	for _, t := range f.Tiers {
		if t.ID == id {
			return t, true
		}
	}
	return FoundingTierSpec{}, false
}

// DiscountEligible reports whether this offer belongs to standard hosting
// plans eligible for Founding Membership lifetime discounts (solo-v1/studio-v1).
func (o Offer) DiscountEligible() bool {
	if o.OfferVersion != OfferSoloV1 && o.OfferVersion != OfferStudioV1 {
		return false
	}
	_, err := o.versionedTerm()
	return err == nil
}

// VersionedOffer returns the canonical versioned hosting Offer for version
// ("solo-v1" or "studio-v1") and plan ("pack1", "pack5", "pack10", "weekly", "monthly").
func VersionedOffer(version, plan string) (Offer, error) {
	offer, _, err := versionedOffer(version, plan)
	return offer, err
}

// DiscountSource identifies which discount produced the final quoted price.
type DiscountSource string

const (
	DiscountSourceNone     DiscountSource = "none"
	DiscountSourceFounding DiscountSource = "founding"
	DiscountSourcePromo    DiscountSource = "promo"
)

// PriceQuote is the deterministic server-side price output of ResolvePrice.
type PriceQuote struct {
	RegularCents          int
	FinalCents            int
	AppliedDiscountBP     int
	AppliedDiscountSource DiscountSource
}

// ResolvePrice computes the single best eligible non-stacking price for offer.
// For multi-show packs (pack5, pack10), the founding percentage discount is
// applied off the single-show base (SingleCents * Units), never stacked on top
// of the built-in 5%/10% pack discount, and returns the lower of regular vs
// founding vs promo price.
func ResolvePrice(offer Offer, foundingDiscountBP int, promoDiscountBP int) (PriceQuote, error) {
	if foundingDiscountBP < 0 || foundingDiscountBP > 10000 || promoDiscountBP < 0 || promoDiscountBP > 10000 {
		return PriceQuote{}, ErrInvalid
	}
	if offer.PaidCents <= 0 || offer.Units <= 0 {
		return PriceQuote{}, ErrInvalid
	}
	q := PriceQuote{
		RegularCents:          offer.PaidCents,
		FinalCents:            offer.PaidCents,
		AppliedDiscountSource: DiscountSourceNone,
	}

	// Best promotional discount against regular price.
	if promoDiscountBP > 0 {
		promoCents := applyBasisPointsDiscount(offer.PaidCents, promoDiscountBP)
		if promoCents < q.FinalCents {
			q.FinalCents = promoCents
			q.AppliedDiscountBP = promoDiscountBP
			q.AppliedDiscountSource = DiscountSourcePromo
		}
	}

	// Founding lifetime discount applies only to DiscountEligible hosting plans.
	if foundingDiscountBP > 0 && offer.DiscountEligible() {
		base := offer.PaidCents
		if isVersionedPack(offer.Plan) && offer.SingleCents > 0 {
			base = offer.SingleCents * offer.Units
		}
		foundingCents := applyBasisPointsDiscount(base, foundingDiscountBP)
		if foundingCents < q.FinalCents {
			q.FinalCents = foundingCents
			q.AppliedDiscountBP = foundingDiscountBP
			q.AppliedDiscountSource = DiscountSourceFounding
		}
	}

	return q, nil
}

func isVersionedPack(plan string) bool {
	_, suffix, ok := strings.Cut(plan, "-")
	if !ok {
		return isPack(plan)
	}
	return isPack(suffix)
}

// applyBasisPointsDiscount subtracts round-half-up basis points from baseCents.
func applyBasisPointsDiscount(baseCents, bp int) int {
	discount := (baseCents*bp + 5000) / 10000
	if discount >= baseCents {
		return 0
	}
	return baseCents - discount
}
