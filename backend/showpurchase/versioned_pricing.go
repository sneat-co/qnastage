package showpurchase

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// This file is also the public pricing preview's data source. A price or
// entitlement change needs a new catalogue version so old receipts stay valid.
//
//go:embed studio-pricing-v1.json
var studioPricingV1JSON []byte

type priceTerm struct {
	Units         int    `json:"units"`
	TotalCents    int    `json:"totalCents"`
	Interval      string `json:"interval"`
	IntervalCount int64  `json:"intervalCount"`
}

type versionedProduct struct {
	SingleCents int                  `json:"singleCents"`
	Plans       map[string]priceTerm `json:"plans"`
}

func loadVersionedPricing(data []byte) map[string]versionedProduct {
	var catalog map[string]versionedProduct
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic("invalid embedded QnAStage pricing: " + err.Error())
	}
	return catalog
}

var versionedPricing = loadVersionedPricing(studioPricingV1JSON)

func versionedOffer(version, plan string) (Offer, priceTerm, error) {
	product, exists := versionedPricing[version]
	if !exists {
		return Offer{}, priceTerm{}, ErrInvalid
	}
	term, exists := product.Plans[plan]
	if !exists {
		return Offer{}, priceTerm{}, ErrInvalid
	}
	family, _, _ := strings.Cut(version, "-")
	return Offer{
		Plan: family + "-" + plan, OfferVersion: version,
		Units: term.Units, SingleCents: product.SingleCents, PaidCents: term.TotalCents,
	}, term, nil
}

func (o Offer) versionedTerm() (priceTerm, error) {
	_, plan, _ := strings.Cut(o.Plan, "-")
	want, term, err := versionedOffer(o.OfferVersion, plan)
	if err != nil || o != want {
		return priceTerm{}, ErrConflict
	}
	return term, nil
}
