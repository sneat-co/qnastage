package showpurchase

import (
	"context"
	"strings"
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionCatalogAndLiveBoundedOrders(t *testing.T) {
	weekly0 := p.HostedPrice{ID: "price_w0", LookupKey: "qnastage_weekly_0_v1", ProductID: "prod_sub", ProductMarker: "qnastage", TaxCode: "txcd_10103001", Interval: "week", Count: 4, AmountMinor: 3600}
	monthly5 := p.HostedPrice{ID: "price_m5", LookupKey: "qnastage_monthly_5_v1", ProductID: "prod_sub", ProductMarker: "qnastage", TaxCode: "txcd_10103001", Interval: "year", Count: 1, AmountMinor: 33600}
	retired := p.HostedPrice{ID: "price_w0_old", LookupKey: "qnastage_weekly_0_v1", ProductID: "prod_sub", ProductMarker: "qnastage", TaxCode: "txcd_10103001", Interval: "week", Count: 4, AmountMinor: 3600}

	cat, err := NewSubscriptionCatalog(map[string]p.HostedPrice{
		weekly0.LookupKey:  weekly0,
		monthly5.LookupKey: monthly5,
	}, retired)
	require.NoError(t, err)

	require.NoError(t, cat.CheckPlan("weekly"))
	require.NoError(t, cat.CheckPlan("monthly"))
	require.ErrorIs(t, cat.CheckPlan("pack5"), ErrCheckoutPlanUnavailable)

	wOffer, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	gotPrice, notice, err := cat.Price(wOffer)
	require.NoError(t, err)
	require.Equal(t, weekly0, gotPrice)
	require.Equal(t, "I authorize EUR 36.00 every 4 weeks for 4 AskStage shows.", notice)

	mOffer, err := SelectOffer("monthly", "5")
	require.NoError(t, err)
	gotPrice, notice, err = cat.Price(mOffer)
	require.NoError(t, err)
	require.Equal(t, monthly5, gotPrice)
	require.Equal(t, "I authorize EUR 336.00 every year for 12 AskStage shows.", notice)

	// Missing tier returns ErrCheckoutPlanUnavailable
	w1, _ := SelectOffer("weekly", "1")
	_, _, err = cat.Price(w1)
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)

	// SubscriptionNotice rejects non-recurring / tampered offers
	pack5, _ := SelectOffer("pack5", "0")
	_, err = SubscriptionNotice(pack5)
	require.ErrorIs(t, err, ErrInvalid)
	n, err := SubscriptionNotice(wOffer)
	require.NoError(t, err)
	require.Contains(t, n, "EUR 36.00")

	// OriginalOffer resolves both active and retired prices, and rejects mismatches
	gotOffer, gotNotice, err := cat.OriginalOffer(p.HostedOrder{PriceID: retired.ID, SKU: retired.LookupKey, AmountMinor: retired.AmountMinor, Interval: "week", IntervalCount: 4})
	require.NoError(t, err)
	require.Equal(t, wOffer, gotOffer)
	require.Equal(t, n, gotNotice)

	_, _, err = cat.OriginalOffer(p.HostedOrder{PriceID: retired.ID, SKU: retired.LookupKey, AmountMinor: 3500, Interval: "week", IntervalCount: 4})
	require.ErrorIs(t, err, ErrConflict)

	// Validation errors in NewSubscriptionCatalog
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{"mismatch": weekly0})
	require.ErrorIs(t, err, ErrInvalid)
	badKey := weekly0
	badKey.LookupKey = "qnastage_weekly_0_v2"
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{badKey.LookupKey: badKey})
	require.ErrorIs(t, err, ErrInvalid)
	badWeeklyInterval := weekly0
	badWeeklyInterval.Count = 1
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{badWeeklyInterval.LookupKey: badWeeklyInterval})
	require.ErrorIs(t, err, ErrInvalid)
	badMonthlyInterval := monthly5
	badMonthlyInterval.Interval = "month"
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{badMonthlyInterval.LookupKey: badMonthlyInterval})
	require.ErrorIs(t, err, ErrInvalid)
	badPlan := weekly0
	badPlan.LookupKey = "qnastage_pack5_0_v1"
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{badPlan.LookupKey: badPlan})
	require.ErrorIs(t, err, ErrInvalid)
	badAmount := weekly0
	badAmount.AmountMinor = 100
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{badAmount.LookupKey: badAmount})
	require.ErrorIs(t, err, ErrInvalid)
	// Duplicate price ID
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{weekly0.LookupKey: weekly0}, weekly0)
	require.ErrorIs(t, err, ErrConflict)
	// Bad retired price
	_, err = NewSubscriptionCatalog(nil, badAmount)
	require.ErrorIs(t, err, ErrInvalid)
	// Direct subscriptionOfferV1 guards (invalid tier and invalid plan)
	_, err = subscriptionOfferV1("weekly", "9")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = subscriptionOfferV1("pack5", "0")
	require.ErrorIs(t, err, ErrInvalid)

	// NewBoundedOrders accepts mode="live" and rejects invalid modes
	keys, err := NewQuoteKeys("k1", map[string][]byte{"k1": []byte(strings.Repeat("k", 32))})
	require.NoError(t, err)
	rail := &planCheckingBoundedRail{allowed: map[string]bool{"weekly": true}}
	_, err = NewBoundedOrders(rail, keys, "staging", "acct_live", time.Now)
	require.ErrorIs(t, err, ErrInvalid)
	orders, err := NewBoundedOrders(rail, keys, "live", "acct_live", time.Now)
	require.NoError(t, err)
	require.NoError(t, orders.CheckCheckoutPlan("weekly"))
	require.ErrorIs(t, orders.CheckCheckoutPlan("monthly"), ErrCheckoutPlanUnavailable)

	// AudienceCheckout.OpenPlans reflects open plans and admission policy
	ac, err := NewAudienceCheckout(stubAudienceResolver{}, orders, orders, time.Now, time.Hour, keys)
	require.NoError(t, err)
	require.Equal(t, []string{"weekly"}, ac.OpenPlans())

	acStopped, err := NewAudienceCheckout(stubAudienceResolver{}, orders, orders, time.Now, time.Hour, keys, AdmissionPolicy{Stopped: true})
	require.NoError(t, err)
	require.Empty(t, acStopped.OpenPlans())
}

type planCheckingBoundedRail struct {
	allowed map[string]bool
}

func (r *planCheckingBoundedRail) CheckCheckoutPlan(plan string) error {
	if r.allowed[plan] {
		return nil
	}
	return ErrCheckoutPlanUnavailable
}
func (*planCheckingBoundedRail) ReadBoundedOrder(context.Context, Scope, string) (Order, bool, error) {
	return Order{}, false, nil
}
func (*planCheckingBoundedRail) AdmitBoundedOrder(context.Context, Order, string) (Order, error) {
	return Order{}, nil
}
func (*planCheckingBoundedRail) ReadBoundedReference(context.Context, Order) (string, error) {
	return "", nil
}
func (*planCheckingBoundedRail) OpenBoundedSetup(context.Context, string) (string, error) {
	return "", nil
}

type stubAudienceResolver struct{}

func (stubAudienceResolver) ResolvePurchaseAudience(context.Context, Scope, ChannelLocator) (VerifiedAudience, error) {
	return VerifiedAudience{}, nil
}
