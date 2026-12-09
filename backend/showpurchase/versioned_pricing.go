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

type usdPriceTerm struct {
	USDTotalCents int `json:"usdTotalCents"`
}

type usdVersionedProduct struct {
	USDSingleCents int                     `json:"usdSingleCents"`
	Plans          map[string]usdPriceTerm `json:"plans"`
}

func loadVersionedPricing(data []byte) map[string]versionedProduct {
	var catalog map[string]versionedProduct
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic("invalid embedded QnAStage pricing: " + err.Error())
	}
	return catalog
}

func loadVersionedPricingUSD(data []byte) map[string]usdVersionedProduct {
	var catalog map[string]usdVersionedProduct
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic("invalid embedded QnAStage USD pricing: " + err.Error())
	}
	return catalog
}

var (
	versionedPricing    = loadVersionedPricing(studioPricingV1JSON)
	versionedPricingUSD = loadVersionedPricingUSD(studioPricingV1JSON)
)

func versionedOffer(version, plan string) (Offer, priceTerm, error) {
	return versionedOfferInCurrency(version, plan, "EUR")
}

func versionedOfferInCurrency(version, plan, currency string) (Offer, priceTerm, error) {
	product, exists := versionedPricing[version]
	if !exists {
		return Offer{}, priceTerm{}, ErrInvalid
	}
	term, exists := product.Plans[plan]
	if !exists {
		return Offer{}, priceTerm{}, ErrInvalid
	}
	singleCents, totalCents, curTag := product.SingleCents, term.TotalCents, ""
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "", "EUR":
	case "USD":
		usdProduct, okP := versionedPricingUSD[version]
		usdTerm, okT := usdProduct.Plans[plan]
		if !okP || !okT || usdProduct.USDSingleCents <= 0 || usdTerm.USDTotalCents <= 0 {
			return Offer{}, priceTerm{}, ErrInvalid
		}
		singleCents, totalCents, curTag = usdProduct.USDSingleCents, usdTerm.USDTotalCents, "USD"
	default:
		return Offer{}, priceTerm{}, ErrInvalid
	}
	family, _, _ := strings.Cut(version, "-")
	return Offer{
		Plan: family + "-" + plan, OfferVersion: version, Currency: curTag,
		Units: term.Units, SingleCents: singleCents, PaidCents: totalCents,
	}, term, nil
}

func (o Offer) versionedTerm() (priceTerm, error) {
	_, plan, _ := strings.Cut(o.Plan, "-")
	cur := o.Currency
	if cur == "" {
		cur = "EUR"
	}
	want, term, err := versionedOfferInCurrency(o.OfferVersion, plan, cur)
	if err != nil || o != want {
		return priceTerm{}, ErrConflict
	}
	return term, nil
}
