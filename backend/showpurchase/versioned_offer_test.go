package showpurchase

import (
	"strings"
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

func monthlySubscriptionOffer(version string) (Offer, error) {
	offer, _, err := versionedOffer(version, "monthly")
	return offer, err
}

func TestOriginalMonthlyOffersRequireExactTrustedRegistration(t *testing.T) {
	solo := p.HostedPrice{
		ID: "price_solo_new", LookupKey: "qnastage_solo_monthly_v1", ProductID: "prod_solo",
		ProductMarker: "qnastage", Interval: "year", Count: 1, AmountMinor: 13200,
	}
	studio := p.HostedPrice{
		ID: "price_studio_new", LookupKey: "qnastage_studio_monthly_v1", ProductID: "prod_studio",
		ProductMarker: "qnastage", Interval: "year", Count: 1, AmountMinor: 21000,
	}
	catalog, err := NewSubscriptionCatalog(nil, solo, studio)
	require.NoError(t, err)
	for _, tc := range []struct {
		price   p.HostedPrice
		version string
		plan    string
	}{
		{solo, OfferSoloV1, "solo-monthly"},
		{studio, OfferStudioV1, "studio-monthly"},
	} {
		order := p.HostedOrder{
			PriceID: tc.price.ID, SKU: tc.price.LookupKey, AmountMinor: tc.price.AmountMinor,
			Interval: tc.price.Interval, IntervalCount: tc.price.Count,
		}
		offer, notice, err := catalog.OriginalOffer(order)
		require.NoError(t, err)
		require.Equal(t, tc.version, offer.OfferVersion)
		require.Equal(t, tc.plan, offer.Plan)
		require.Equal(t, 12, offer.Units)
		require.True(t, offer.Recurring())
		unit, err := offer.SubscriptionUnitCentsV1()
		require.NoError(t, err)
		require.Equal(t, int(tc.price.AmountMinor)/12, unit)
		require.Contains(t, notice, "every year for 12 AskStage shows.")
		require.False(t, offer.CoversTier("0"))
		require.ErrorIs(t, catalog.CheckPlan(tc.plan), ErrCheckoutPlanUnavailable)
		activeCat, err := NewSubscriptionCatalog(map[string]p.HostedPrice{tc.price.LookupKey: tc.price})
		require.NoError(t, err)
		require.NoError(t, activeCat.CheckPlan(tc.plan))
	}
	require.False(t, (Offer{Plan: "monthly", OfferVersion: "unknown-v1"}).Recurring())
	for _, change := range []func(*p.HostedPrice){
		func(price *p.HostedPrice) { price.LookupKey = "qnastage_confounder_monthly_v1" },
		func(price *p.HostedPrice) { price.Interval = "month" },
		func(price *p.HostedPrice) { price.Count = 2 },
		func(price *p.HostedPrice) { price.AmountMinor = 1200 },
	} {
		bad := solo
		change(&bad)
		_, err = NewSubscriptionCatalog(nil, bad)
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, _, err = catalog.OriginalOffer(p.HostedOrder{
		PriceID: solo.ID, SKU: studio.LookupKey, AmountMinor: solo.AmountMinor, Interval: "year", IntervalCount: 1,
	})
	require.ErrorIs(t, err, ErrConflict)
}

func TestLegacySignedQuoteKeepsExactBytesWithOfferVersion(t *testing.T) {
	const legacyToken = "legacy.eyJiIjoiY2hlY2tvdXQtYmluZGluZyIsInQiOiJmcm96ZW4tdGVybXMiLCJvIjp7IlBsYW4iOiJtb250aGx5IiwiVGllciI6IjAiLCJVbml0cyI6MTIsIlBhaWRDZW50cyI6OTYwMCwiU2luZ2xlQ2VudHMiOjE5MDB9LCJlIjoxNzY2MDAwMDAwfQ.3kCpPX4pEji7QjiiDcQX-g8eLqGEUU8DUmpB37f6jLY"
	keys, err := NewQuoteKeys("legacy", map[string][]byte{"legacy": []byte(strings.Repeat("k", 32))})
	require.NoError(t, err)
	legacy, err := SelectOffer("monthly", "0")
	require.NoError(t, err)
	claims := quoteClaims{Binding: "checkout-binding", Terms: "frozen-terms", Offer: legacy, Expires: 1766000000}
	require.Equal(t, legacyToken, keys.sign(claims))
	decoded, err := keys.verify(legacyToken)
	require.NoError(t, err)
	require.Equal(t, claims, decoded)

	claims.Offer, err = monthlySubscriptionOffer(OfferStudioV1)
	require.NoError(t, err)
	decoded, err = keys.verify(keys.sign(claims))
	require.NoError(t, err)
	require.Equal(t, claims.Offer, decoded.Offer)
}

func TestVersionedMonthlySettlementSeparatesLegacyAndAllowsYearlyLeapDay(t *testing.T) {
	offer, err := monthlySubscriptionOffer(OfferSoloV1)
	require.NoError(t, err)
	start := time.Date(2027, 2, 28, 12, 5, 0, 0, time.UTC)
	row := Settlement{
		ID: "in_solo", PaymentID: "pi_solo", OrderID: "order_solo", Scope: Scope{SpaceID: "space", PayerUserID: "payer"},
		Offer: offer, PaidAt: start, Start: start, End: time.Date(2028, 2, 29, 12, 5, 0, 0, time.UTC),
	}
	var book Book
	require.NoError(t, book.ApplySettlement(row))
	require.NoError(t, book.ApplySettlement(row))
	require.Len(t, book, 1)
	require.Equal(t, 1, book[0].Summary(start).Available)
	require.Len(t, book[0].Summary(start).ScheduledGrants, 11)
	require.Equal(t, 12, book[0].Summary(row.End.Add(-time.Second)).Available)
	require.Empty(t, book[0].Summary(row.End.Add(-time.Second)).ScheduledGrants)
	_, err = book.Reserve(row.Scope, "show", "0", start, start)
	require.ErrorIs(t, err, ErrConflict)
	next := row
	next.ID, next.PaymentID, next.Start, next.PaidAt = "in_next", "pi_next", row.End, row.End
	next.End = anniversary(next.Start, 12)
	next.Offer, err = monthlySubscriptionOffer(OfferStudioV1)
	require.NoError(t, err)
	require.ErrorIs(t, book.ApplySettlement(next), ErrConflict)
	next.Offer = row.Offer
	require.NoError(t, book.ApplySettlement(next))
	for _, bad := range []func(*Settlement){
		func(s *Settlement) { s.End = s.Start.AddDate(0, 1, 0) },
		func(s *Settlement) { s.End = s.End.Add(time.Second) },
		func(s *Settlement) { s.Offer.OfferVersion = "unknown-v1" },
		func(s *Settlement) { s.Offer.Tier = "0" },
		func(s *Settlement) { s.Offer.PaidCents++ },
	} {
		candidate := row
		bad(&candidate)
		var empty Book
		require.ErrorIs(t, empty.ApplySettlement(candidate), ErrInvalid)
	}
}

func TestVersionedMonthlyRenewalRequiresApprovedTerms(t *testing.T) {
	_, audience, scope, _ := audienceEnv(t)
	at := audience.evidence.MeasuredAt
	offer, err := monthlySubscriptionOffer(OfferSoloV1)
	require.NoError(t, err)
	receipt := &reviewReceipt{paid: Purchase{
		Settlement: Settlement{ID: "in_solo", OrderID: "order_solo", Scope: scope, Offer: offer, Start: at.Add(-time.Hour), End: at.Add(time.Minute)},
		Renewing:   true, RenewalReference: &RenewalReference{Platform: "youtube", ChannelID: audience.evidence.ChannelID},
	}}
	r, err := NewRenewals(receipt, audience, func() time.Time { return at }, 10*time.Minute)
	require.NoError(t, err)
	_, err = r.Authorize(t.Context(), scope, receipt.paid.ID)
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Nil(t, receipt.paid.NextRenewal)
}
