package showpurchase

import (
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDeliveredUnitUsesEntireOriginalPackOffer(t *testing.T) {
	for _, plan := range []string{"pack1", "pack5", "pack10"} {
		for _, tier := range []string{"0", "1", "2", "3", "4", "5"} {
			o, err := packOfferV1(plan, tier)
			require.NoError(t, err)
			unit, err := o.PackUnitCentsV1()
			require.NoError(t, err)
			require.Equal(t, o.PaidCents, unit*o.Units)
			if plan == "pack1" {
				require.Equal(t, 1, o.Units)
				require.Equal(t, o.SingleCents, unit)
			} else {
				require.Less(t, unit, o.SingleCents)
			}
		}
	}
	o, err := packOfferV1("pack5", "0")
	require.NoError(t, err)
	for _, change := range []func(*Offer){
		func(o *Offer) { o.Plan = "monthly" },
		func(o *Offer) { o.Tier = "unknown" },
		func(o *Offer) { o.Units++ },
		func(o *Offer) { o.PaidCents += o.Units },
		func(o *Offer) { o.SingleCents++ },
	} {
		q := o
		change(&q)
		_, err := q.PackUnitCentsV1()
		require.Error(t, err)
	}
}

func TestSubscriptionUnitCentsV1UsesTheOriginalTierAndPeriod(t *testing.T) {
	for _, tc := range []struct {
		plan, other string
		units       int
		prices      [6]int
	}{
		{"weekly", "monthly", 4, [6]int{900, 1400, 1900, 2400, 2900, 3400}},
		{"monthly", "weekly", 12, [6]int{800, 1200, 1600, 2000, 2400, 2800}},
	} {
		for n, tier := range []string{"0", "1", "2", "3", "4", "5"} {
			original, err := SelectOffer(tc.plan, tier)
			require.NoError(t, err)
			require.Equal(t, tc.units, original.Units)
			require.Equal(t, tc.units*tc.prices[n], original.PaidCents)
			cents, err := original.SubscriptionUnitCentsV1()
			require.NoError(t, err)
			require.Equal(t, tc.prices[n], cents)
			for _, mutate := range []func(*Offer){
				func(o *Offer) { o.Plan = tc.other },
				func(o *Offer) { o.Plan = "pack5" },
				func(o *Offer) { o.PaidCents++ },
				func(o *Offer) { o.Units++ },
				func(o *Offer) { o.SingleCents++ },
				func(o *Offer) { o.Tier = "unknown" },
				func(o *Offer) {
					if tier == "0" {
						o.Tier = "1"
					} else {
						o.Tier = "0"
					}
				},
			} {
				changed := original
				mutate(&changed)
				_, err := changed.SubscriptionUnitCentsV1()
				require.ErrorIs(t, err, ErrConflict)
			}
		}
	}
}

// QnAStage quotes, admits and settles packs in EUR only, so a pack price in
// any other currency is refused when the catalogue is built.
func TestPackCatalogRefusesNonEURPrices(t *testing.T) {
	prices := packPrices()
	price := prices["qnastage_pack5_0_v2"]
	for _, currency := range []string{"", "EUR"} {
		ok := price
		ok.Currency = currency
		_, err := NewPackCatalog(map[string]p.HostedPrice{ok.LookupKey: ok})
		require.NoError(t, err, currency)
	}
	for _, currency := range []string{"USD", "eur", "GBP"} {
		bad := price
		bad.Currency = currency
		_, err := NewPackCatalog(map[string]p.HostedPrice{bad.LookupKey: bad})
		require.ErrorIs(t, err, ErrInvalid, currency)
		require.EqualError(t, err, "invalid show purchase: a pack price is not in EUR; QnAStage packs are sold in EUR only")
		require.NotContains(t, err.Error(), price.ID)
		_, err = NewPackCatalog(nil, bad)
		require.ErrorIs(t, err, ErrInvalid, currency)
	}
}
