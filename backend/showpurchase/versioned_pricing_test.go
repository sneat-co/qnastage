package showpurchase

import (
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

func TestVersionedStudioTermsMatchTheApprovedCatalogue(t *testing.T) {
	for _, tc := range []struct {
		version, family string
		single          int
		totals          [5]int
	}{
		{OfferSoloV1, "solo", 1200, [5]int{1200, 5700, 10800, 4200, 13200}},
		{OfferStudioV1, "studio", 1900, [5]int{1900, 9025, 17100, 6600, 21000}},
	} {
		for i, plan := range []struct {
			name     string
			units    int
			interval string
			count    int64
		}{
			{"pack1", 1, "", 0}, {"pack5", 5, "", 0}, {"pack10", 10, "", 0},
			{"weekly", 4, "week", 4}, {"monthly", 12, "year", 1},
		} {
			offer, term, err := versionedOffer(tc.version, plan.name)
			require.NoError(t, err)
			require.Equal(t, Offer{Plan: tc.family + "-" + plan.name, OfferVersion: tc.version, Units: plan.units, SingleCents: tc.single, PaidCents: tc.totals[i]}, offer)
			require.Equal(t, priceTerm{Units: plan.units, TotalCents: tc.totals[i], Interval: plan.interval, IntervalCount: plan.count}, term)
			price := p.HostedPrice{
				ID: "price_" + tc.family, LookupKey: "qnastage_" + tc.family + "_" + plan.name + "_v1",
				ProductID: "prod_" + tc.family, ProductMarker: "qnastage", AmountMinor: int64(offer.PaidCents), Interval: plan.interval, Count: plan.count,
			}
			order := p.HostedOrder{PriceID: price.ID, SKU: price.LookupKey, AmountMinor: price.AmountMinor, Interval: price.Interval, IntervalCount: price.Count}
			active := map[string]p.HostedPrice{price.LookupKey: price}
			if offer.Recurring() {
				catalog, err := NewSubscriptionCatalog(active)
				require.NoError(t, err)
				gotPrice, _, err := catalog.Price(offer)
				require.NoError(t, err)
				require.Equal(t, price.ID, gotPrice.ID)
				got, notice, err := catalog.OriginalOffer(order)
				require.NoError(t, err)
				require.Equal(t, offer, got)
				require.Equal(t, subscriptionNotice(offer), notice)
				cents, err := offer.SubscriptionUnitCentsV1()
				require.NoError(t, err)
				require.Equal(t, term.TotalCents/term.Units, cents)
				_, err = offer.PackUnitCentsV1()
				require.ErrorIs(t, err, ErrConflict)
			} else {
				catalog, err := NewPackCatalog(active)
				require.NoError(t, err)
				gotPrice, err := catalog.price(offer)
				require.NoError(t, err)
				require.Equal(t, price.ID, gotPrice.ID)
				got, err := catalog.OriginalOffer(order)
				require.NoError(t, err)
				require.Equal(t, offer, got)
				cents, err := offer.PackUnitCentsV1()
				require.NoError(t, err)
				require.Equal(t, term.TotalCents/term.Units, cents)
				_, err = offer.SubscriptionUnitCentsV1()
				require.ErrorIs(t, err, ErrConflict)
				badPrice := price
				badPrice.AmountMinor++
				_, err = NewPackCatalog(nil, badPrice)
				require.ErrorIs(t, err, ErrInvalid)
			}
			require.False(t, offer.CoversTier("0"))
		}
	}
	_, _, err := versionedOffer(OfferStudioV1, "unknown")
	require.ErrorIs(t, err, ErrInvalid)
	require.Panics(t, func() { loadVersionedPricing([]byte("{")) })
}

func TestVersionedWeeklySettlementKeepsTheFourWeekPeriod(t *testing.T) {
	offer, _, err := versionedOffer(OfferStudioV1, "weekly")
	require.NoError(t, err)
	start := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)
	row := Settlement{
		OrderID: "order_week", ID: "invoice_week", PaymentID: "payment_week",
		Scope: Scope{SpaceID: "space", PayerUserID: "payer"}, Offer: offer,
		Start: start, PaidAt: start, End: start.AddDate(0, 0, 28),
	}
	var book Book
	require.NoError(t, book.ApplySettlement(row))
	require.NoError(t, book.ApplySettlement(row))
	require.Len(t, book, 1)
	require.Equal(t, 1, book[0].Summary(start).Available)
	require.Equal(t, 4, book[0].Summary(start.AddDate(0, 0, 21)).Available)
	require.Empty(t, book[0].Summary(start.AddDate(0, 0, 21)).ScheduledGrants)
	_, err = book.Reserve(row.Scope, "show", "0", start, start)
	require.ErrorIs(t, err, ErrConflict)
	for _, end := range []time.Time{start.AddDate(0, 1, 0).Add(time.Hour), row.End.Add(time.Second)} {
		row.End = end
		var empty Book
		require.ErrorIs(t, empty.ApplySettlement(row), ErrInvalid)
	}
	pack, _, err := versionedOffer(OfferStudioV1, "pack1")
	require.NoError(t, err)
	// Changing the weekly invoice into a one-off pack cannot make the
	// four-week billing period a valid pack period, or rebind the invoice.
	row.Offer = pack
	var empty Book
	require.ErrorIs(t, empty.ApplySettlement(row), ErrInvalid)
	row.End = PackPeriodEnd(start)
	require.ErrorIs(t, book.ApplySettlement(row), ErrConflict)
}

func TestVersionedPackFreezesExactTermsAndUsesVerifiedShow(t *testing.T) {
	start := time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC)
	for _, version := range []string{OfferSoloV1, OfferStudioV1} {
		for _, plan := range []string{"pack1", "pack5", "pack10"} {
			offer, err := VersionedOffer(version, plan)
			require.NoError(t, err)
			row := Settlement{
				ID: "in_pack", OrderID: "ord_pack", PaymentID: "pi_pack",
				Scope: Scope{SpaceID: "space", PayerUserID: "payer"}, Offer: offer,
				Start: start, PaidAt: start, End: time.Date(2029, 2, 28, 12, 0, 0, 0, time.UTC),
			}
			var book Book
			require.NoError(t, book.ApplySettlement(row))
			require.NoError(t, book.ApplySettlement(row))
			require.Len(t, book, 1)
			require.Equal(t, offer.Units, book[0].Summary(start).Available)
			_, err = book.Reserve(row.Scope, "show", "", start, start)
			require.ErrorIs(t, err, ErrRedemptionAudienceUnverified)
			_, err = book.Reserve(row.Scope, "show", "5", start, row.End)
			require.ErrorIs(t, err, ErrConflict)
			for range 2 {
				got, err := book.Reserve(row.Scope, "show", "5", start, start)
				require.NoError(t, err)
				require.Equal(t, row.ID, got)
			}
			require.Equal(t, offer.Units-1, book[0].Summary(start).Available)
			for _, mutate := range []func(*Settlement){
				func(st *Settlement) { st.End = st.End.Add(time.Second) },
				func(st *Settlement) { st.PaidAt = st.Start.Add(-time.Hour) },
				func(st *Settlement) { st.Offer.Tier = "0" },
				func(st *Settlement) { st.Offer.PaidCents++ },
				func(st *Settlement) { st.Offer.Units++ },
				func(st *Settlement) { st.Offer.OfferVersion = "other" },
				func(st *Settlement) { st.Offer, _ = VersionedOfferInCurrency(version, plan, "USD") },
			} {
				bad := row
				mutate(&bad)
				var empty Book
				require.ErrorIs(t, empty.ApplySettlement(bad), ErrInvalid)
			}
		}
	}
}

func TestPackCheckoutRequiresActiveEURPriceForExactPlan(t *testing.T) {
	usd := p.HostedPrice{ID: "price_usd", ProductID: "prod_solo", ProductMarker: "qnastage", LookupKey: "qnastage_solo_pack5_v1_usd", Currency: "USD", AmountMinor: 6270}
	eur := p.HostedPrice{ID: "price_eur", ProductID: "prod_solo", ProductMarker: "qnastage", LookupKey: "qnastage_solo_pack5_v1", Currency: "EUR", AmountMinor: 5700}
	prices := packPrices()
	prices[usd.LookupKey] = usd
	catalog, err := NewPackCatalog(prices, eur)
	require.NoError(t, err)
	orders := &PackOrders{catalog: catalog}
	require.ErrorIs(t, orders.CheckCheckoutPlan("solo-pack5"), ErrCheckoutPlanUnavailable)
	require.NoError(t, orders.CheckCheckoutPlan("pack5"))
	original, err := catalog.OriginalOffer(p.HostedOrder{PriceID: eur.ID, SKU: eur.LookupKey, AmountMinor: eur.AmountMinor})
	require.NoError(t, err)
	require.Equal(t, "solo-pack5", original.Plan)

	prices[eur.LookupKey] = eur
	orders.catalog, err = NewPackCatalog(prices)
	require.NoError(t, err)
	require.NoError(t, orders.CheckCheckoutPlan("solo-pack5"))
	require.ErrorIs(t, orders.CheckCheckoutPlan("studio-pack5"), ErrCheckoutPlanUnavailable)
}
