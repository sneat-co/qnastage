package showpurchase

import (
	"fmt"
	"regexp"
	"strings"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

func isPack(plan string) bool { return plan == "pack1" || plan == "pack5" || plan == "pack10" }

// packOfferV1 is shared by today's quote and historical v1 receipts. A new
// commercial version gets its own pricing rule and SKU, including when only
// the regular single-show price used for a return changes.
func packOfferV1(plan, tier string) (Offer, error) {
	single, err := singleShowCentsV1(tier)
	if err != nil {
		return Offer{}, err
	}
	units, discount := 5, 400
	switch plan {
	case "pack1":
		units, discount = 1, 0
	case "pack5":
	case "pack10":
		units, discount = 10, 800
	default:
		return Offer{}, ErrInvalid
	}
	return Offer{Plan: plan, Tier: tier, Units: units, PaidCents: units * (single - discount), SingleCents: single}, nil
}

// PackUnitCentsV1 resolves a delivered unit only when the entire original
// offer matches the fixed-price v1 catalog. Other pricing models need their
// own allocation rule.
func (o Offer) PackUnitCentsV1() (int, error) {
	if o.OfferVersion != "" {
		term, err := o.versionedTerm()
		if err != nil || term.Interval != "" {
			return 0, ErrConflict
		}
		return term.TotalCents / term.Units, nil
	}
	registered, err := packOfferV1(o.Plan, o.Tier)
	if err != nil || registered != o {
		return 0, ErrConflict
	}
	return registered.PaidCents / registered.Units, nil
}

// PackCatalog binds one merchant/environment's registered Stripe prices to
// QnAStage's versioned commercial terms. Paymentus verifies the provider objects.
type PackCatalog struct {
	active   map[Offer]p.HostedPrice
	original map[string]packRegistration
}

type packRegistration struct {
	sku   string
	offer Offer
}

var packPriceID = regexp.MustCompile(`^price_[A-Za-z0-9_-]+$`)
var packProductID = regexp.MustCompile(`^prod_[A-Za-z0-9_-]+$`)

// packCurrency is the only currency QnAStage sells packs in: its quotes,
// orders and settlement are EUR, so a pack price in any other currency would
// be quoted in EUR and then refused at checkout.
const packCurrency = "EUR"

var errPackCurrency = fmt.Errorf("%w: a pack price is not in %s; QnAStage packs are sold in %s only", ErrInvalid, packCurrency, packCurrency)

func registeredPackOffer(price p.HostedPrice) (Offer, error) {
	if !packPriceID.MatchString(price.ID) || !packProductID.MatchString(price.ProductID) || price.ProductMarker != "qnastage" || price.Interval != "" || price.Count != 0 {
		if price.CurrencyCode() != packCurrency {
			return Offer{}, errPackCurrency
		}
		return Offer{}, ErrInvalid
	}
	parts := strings.Split(price.LookupKey, "_")
	if len(parts) == 5 && parts[0] == "qnastage" && parts[3] == "v1" && parts[4] == "usd" {
		if price.CurrencyCode() != "USD" {
			return Offer{}, ErrInvalid
		}
		offer, term, err := versionedOfferInCurrency(parts[1]+"-v1", parts[2], "USD")
		if err != nil || term.Interval != "" || int64(offer.PaidCents) != price.AmountMinor {
			return Offer{}, ErrInvalid
		}
		return offer, nil
	}
	// The message names no configured value: startup logs it, and an
	// unvalidated field could hold anything an operator pasted.
	if price.CurrencyCode() != packCurrency {
		return Offer{}, errPackCurrency
	}
	if len(parts) != 4 || parts[0] != "qnastage" {
		return Offer{}, ErrInvalid
	}
	if parts[3] == "v1" {
		offer, term, err := versionedOffer(parts[1]+"-v1", parts[2])
		if err != nil || term.Interval != "" || int64(offer.PaidCents) != price.AmountMinor {
			return Offer{}, ErrInvalid
		}
		return offer, nil
	}
	if parts[3] != "v2" {
		return Offer{}, ErrInvalid
	}
	offer, err := packOfferV1(parts[1], parts[2])
	if err != nil || int64(offer.PaidCents) != price.AmountMinor {
		return Offer{}, ErrInvalid
	}
	return offer, nil
}

// NewPackCatalog takes the current pack entries from the Paymentus price
// registry, plus any older registrations still needed for existing orders.
// Both collections must belong to the same verified merchant and mode.
func NewPackCatalog(active map[string]p.HostedPrice, retired ...p.HostedPrice) (*PackCatalog, error) {
	c := &PackCatalog{active: map[Offer]p.HostedPrice{}, original: map[string]packRegistration{}}
	register := func(price p.HostedPrice) (Offer, error) {
		offer, err := registeredPackOffer(price)
		if err != nil {
			return Offer{}, err
		}
		if _, ok := c.original[price.ID]; ok {
			return Offer{}, ErrConflict
		}
		c.original[price.ID] = packRegistration{price.LookupKey, offer}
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

func (c *PackCatalog) price(offer Offer) (p.HostedPrice, error) {
	price, ok := c.active[offer]
	if !ok {
		return p.HostedPrice{}, ErrCheckoutPlanUnavailable
	}
	return price, nil
}

// OriginalOffer resolves a verified order even after withdrawal of its price
// from sale. A different price ID, amount, SKU or cadence cannot grant a pack.
func (c *PackCatalog) OriginalOffer(order p.HostedOrder) (Offer, error) {
	original, ok := c.original[order.PriceID]
	if !ok || order.SKU != original.sku || order.AmountMinor != int64(original.offer.PaidCents) || order.Interval != "" || order.IntervalCount != 0 {
		return Offer{}, ErrConflict
	}
	return original.offer, nil
}
