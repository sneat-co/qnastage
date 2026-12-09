package showpurchase

import (
	"fmt"
	"strings"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// SubscriptionCatalog binds one merchant/environment's registered recurring
// Stripe prices to QnAStage's versioned weekly and monthly commercial terms.
type SubscriptionCatalog struct {
	active   map[Offer]p.HostedPrice
	original map[string]subscriptionRegistration
}

type subscriptionRegistration struct {
	sku           string
	interval      string
	intervalCount int64
	offer         Offer
}

// SubscriptionNotice returns the deterministic checkout consent notice for a
// recurring QnAStage subscription offer.
func SubscriptionNotice(offer Offer) (string, error) {
	if _, err := offer.SubscriptionUnitCentsV1(); err != nil {
		return "", ErrInvalid
	}
	return subscriptionNotice(offer), nil
}

func subscriptionNotice(offer Offer) string {
	cur := offer.EffectiveCurrency()
	major, minor := offer.PaidCents/100, offer.PaidCents%100
	weekly := offer.Plan == "weekly"
	if offer.OfferVersion != "" {
		term, _ := offer.versionedTerm()
		if term.Interval == "month" {
			return fmt.Sprintf("I authorize %s %d.%02d every month for 1 AskStage show.", cur, major, minor)
		}
		weekly = term.Interval == "week"
	}
	if weekly {
		return fmt.Sprintf("I authorize %s %d.%02d every 4 weeks for 4 AskStage shows.", cur, major, minor)
	}
	return fmt.Sprintf("I authorize %s %d.%02d every year for 12 AskStage shows.", cur, major, minor)
}

func subscriptionOfferV1(plan, tier string) (Offer, error) {
	single, err := singleShowCentsV1(tier)
	if err != nil {
		return Offer{}, err
	}
	tierIdx := int(tier[0] - '0')
	var units, unitCents int
	switch plan {
	case "weekly":
		units, unitCents = 4, 900+500*tierIdx
	case "monthly":
		units, unitCents = 12, 800+400*tierIdx
	default:
		return Offer{}, ErrInvalid
	}
	return Offer{Plan: plan, Tier: tier, Units: units, PaidCents: units * unitCents, SingleCents: single}, nil
}

func registeredSubscriptionOffer(price p.HostedPrice) (Offer, error) {
	parts := strings.Split(price.LookupKey, "_")
	if price.ProductMarker != "qnastage" || !packPriceID.MatchString(price.ID) || !packProductID.MatchString(price.ProductID) {
		return Offer{}, ErrInvalid
	}
	if len(parts) == 5 && parts[0] == "qnastage" && parts[3] == "v1" && parts[4] == "usd" &&
		(parts[2] == "monthly" || parts[2] == "weekly") && price.CurrencyCode() == "USD" {
		offer, term, err := versionedOfferInCurrency(parts[1]+"-v1", parts[2], "USD")
		if err != nil || price.Interval != term.Interval || price.Count != term.IntervalCount || int64(offer.PaidCents) != price.AmountMinor {
			return Offer{}, ErrInvalid
		}
		return offer, nil
	}
	if len(parts) != 4 || parts[0] != "qnastage" || parts[3] != "v1" || price.CurrencyCode() != packCurrency {
		return Offer{}, ErrInvalid
	}
	plan := parts[1]
	if parts[2] == "monthly" || parts[2] == "weekly" {
		offer, term, err := versionedOffer(plan+"-v1", parts[2])
		if err != nil || price.Interval != term.Interval || price.Count != term.IntervalCount || int64(offer.PaidCents) != price.AmountMinor {
			return Offer{}, ErrInvalid
		}
		return offer, nil
	}
	switch plan {
	case "weekly":
		if price.Interval != "week" || price.Count != 4 {
			return Offer{}, ErrInvalid
		}
	case "monthly":
		if price.Interval != "year" || price.Count != 1 {
			return Offer{}, ErrInvalid
		}
	default:
		return Offer{}, ErrInvalid
	}
	offer, err := subscriptionOfferV1(plan, parts[2])
	if err != nil || int64(offer.PaidCents) != price.AmountMinor {
		return Offer{}, ErrInvalid
	}
	return offer, nil
}

// NewSubscriptionCatalog validates active and retired recurring price entries
// from the Paymentus registry for the same verified merchant and mode.
func NewSubscriptionCatalog(active map[string]p.HostedPrice, retired ...p.HostedPrice) (*SubscriptionCatalog, error) {
	c := &SubscriptionCatalog{active: map[Offer]p.HostedPrice{}, original: map[string]subscriptionRegistration{}}
	register := func(price p.HostedPrice) (Offer, error) {
		offer, err := registeredSubscriptionOffer(price)
		if err != nil {
			return Offer{}, err
		}
		if _, ok := c.original[price.ID]; ok {
			return Offer{}, ErrConflict
		}
		c.original[price.ID] = subscriptionRegistration{
			sku:           price.LookupKey,
			interval:      price.Interval,
			intervalCount: price.Count,
			offer:         offer,
		}
		return offer, nil
	}
	for sku, price := range active {
		if sku != price.LookupKey {
			return nil, ErrInvalid
		}
		offer, err := register(price)
		if err != nil {
			return nil, err
		}
		c.active[offer] = price
	}
	for _, price := range retired {
		if _, err := register(price); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// CheckPlan reports whether at least one tier of plan is active for sale.
func (c *SubscriptionCatalog) CheckPlan(plan string) error {
	for offer := range c.active {
		if offer.Plan == plan {
			return nil
		}
	}
	return ErrCheckoutPlanUnavailable
}

// Price returns the active registered price and consent notice for offer.
func (c *SubscriptionCatalog) Price(offer Offer) (p.HostedPrice, string, error) {
	price, ok := c.active[offer]
	if !ok {
		return p.HostedPrice{}, "", ErrCheckoutPlanUnavailable
	}
	return price, subscriptionNotice(offer), nil
}

// OriginalOffer resolves an active or retired subscription order to its
// original offer and consent notice.
func (c *SubscriptionCatalog) OriginalOffer(order p.HostedOrder) (Offer, string, error) {
	original, ok := c.original[order.PriceID]
	if !ok || order.SKU != original.sku || order.AmountMinor != int64(original.offer.PaidCents) ||
		order.Interval != original.interval || order.IntervalCount != original.intervalCount {
		return Offer{}, "", ErrConflict
	}
	return original.offer, subscriptionNotice(original.offer), nil
}
