package showpurchase

import (
	"context"
	"errors"
	"fmt"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func packPrices() map[string]p.HostedPrice {
	prices := map[string]p.HostedPrice{}
	// Independent expected cents from the approved EUR price sheet.
	for plan, amounts := range map[string][]int64{"pack5": {7500, 10000, 12500, 15000, 17500, 20000}, "pack10": {11000, 16000, 21000, 26000, 31000, 36000}} {
		for tier, amount := range amounts {
			sku := fmt.Sprintf("qnastage_%s_%d_v2", plan, tier)
			prices[sku] = p.HostedPrice{ID: fmt.Sprintf("price_fixture_%s_%d", plan, tier), LookupKey: sku, ProductID: "prod_fixture", ProductMarker: "qnastage", TaxCode: "txcd_fixture", AmountMinor: amount}
		}
	}
	return prices
}
func TestPackCatalogVersionsAndOriginalTerms(t *testing.T) {
	prices := packPrices()
	catalog, err := NewPackCatalog(prices)
	require.NoError(t, err)
	singles := []int{1900, 2400, 2900, 3400, 3900, 4400}
	for i, single := range singles {
		for plan, units := range map[string]int{"pack5": 5, "pack10": 10} {
			sku := fmt.Sprintf("qnastage_%s_%d_v2", plan, i)
			price := prices[sku]
			order := p.HostedOrder{SKU: sku, PriceID: price.ID, AmountMinor: price.AmountMinor}
			got, err := catalog.OriginalOffer(order)
			require.NoError(t, err)
			require.Equal(t, Offer{Plan: plan, Tier: fmt.Sprint(i), Units: units, PaidCents: int(price.AmountMinor), SingleCents: single}, got)
			current, err := SelectOffer(plan, fmt.Sprint(i))
			require.NoError(t, err)
			require.Equal(t, got, current)
			admitted, err := catalog.price(current)
			require.NoError(t, err)
			require.Equal(t, price, admitted)
		}
	}
	price := prices["qnastage_pack5_0_v2"]
	for _, mutate := range []func(*p.HostedPrice){
		func(v *p.HostedPrice) { v.ID = "" },
		func(v *p.HostedPrice) { v.ProductID = "" },
		func(v *p.HostedPrice) { v.ProductMarker = "other" },
		func(v *p.HostedPrice) { v.AmountMinor++ },
		func(v *p.HostedPrice) { v.Interval = "month" },
		func(v *p.HostedPrice) { v.Count = 1 },
		func(v *p.HostedPrice) { v.LookupKey = "qnastage_pack5_0_v9" },
		func(v *p.HostedPrice) { v.LookupKey = "qnastage_single_0_v2" },
		func(v *p.HostedPrice) { v.LookupKey = "qnastage_pack5_6_v2" },
	} {
		bad := price
		mutate(&bad)
		_, err = NewPackCatalog(map[string]p.HostedPrice{bad.LookupKey: bad})
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, err = NewPackCatalog(map[string]p.HostedPrice{"other": price})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = NewPackCatalog(prices, price)
	require.ErrorIs(t, err, ErrConflict)
	bad := price
	bad.ID = ""
	_, err = NewPackCatalog(nil, bad)
	require.ErrorIs(t, err, ErrInvalid)
	for _, change := range []func(*p.HostedOrder){
		func(v *p.HostedOrder) { v.PriceID = "price_foreign" },
		func(v *p.HostedOrder) { v.AmountMinor++ },
		func(v *p.HostedOrder) { v.SKU = "qnastage_pack10_0_v2" },
		func(v *p.HostedOrder) { v.Interval = "week" },
		func(v *p.HostedOrder) { v.IntervalCount = 4 },
	} {
		o := p.HostedOrder{SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor}
		change(&o)
		_, err = catalog.OriginalOffer(o)
		require.ErrorIs(t, err, ErrConflict)
	}
}

type packRailFixture struct {
	openErr           error
	row               p.HostedOrder
	admissions, opens int
	fail, admitErr    error
	reported          *bool
	// createdAt is what Paymentus stamps on an admitted order.
	createdAt time.Time
}

func (f *packRailFixture) FindPackOrder(_ context.Context, sp, payer, id string) (p.HostedOrder, bool, error) {
	if f.reported != nil {
		return f.row, *f.reported, f.fail
	}
	if f.row.ID != id || f.row.SpaceID != sp || f.row.PayerUserID != payer {
		return p.HostedOrder{}, false, f.fail
	}
	return f.row, true, f.fail
}
func (f *packRailFixture) Admit(_ context.Context, o p.HostedOrder) (p.HostedOrder, error) {
	if f.admitErr != nil {
		return p.HostedOrder{}, f.admitErr
	}
	if f.row.ID == "" {
		if o.CreatedAt.IsZero() {
			o.CreatedAt = f.createdAt
		}
		f.row = o
		f.admissions++
	}
	return f.row, f.fail
}
func (f *packRailFixture) Open(_ context.Context, sp, payer, id string) (string, error) {
	if sp != f.row.SpaceID || payer != f.row.PayerUserID || id != f.row.ID {
		return "", ErrInvalid
	}
	f.opens++
	return "hosted", f.openErr
}
func TestVerifiedPackCheckoutAndRetiredPaidPrice(t *testing.T) {
	ctx := t.Context()
	c, a, scope, loc := audienceEnv(t)
	now := a.evidence.MeasuredAt
	c.now = func() time.Time { return now }
	rail := new(packRailFixture)
	all := packPrices()
	price := all["qnastage_pack5_0_v2"]
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{price.LookupKey: price})
	require.NoError(t, err)
	o, err := NewPackOrders(rail, catalog, c.now)
	require.NoError(t, err)
	c.orders, c.payments = o, o
	_, err = c.Quote(ctx, scope, loc, "weekly", "req")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Zero(t, a.resolves)
	_, err = c.Quote(ctx, scope, loc, "pack10", "req")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Zero(t, a.resolves)
	a.evidence.Subscribers = 10000
	_, err = c.Quote(ctx, scope, loc, "pack5", "req")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	a.evidence.Subscribers = 999
	q, err := c.Quote(ctx, scope, loc, "pack5", "req")
	require.NoError(t, err)
	require.Equal(t, 7500, q.AmountMinor)
	_, err = c.Confirm(ctx, Scope{scope.SpaceID, "another"}, loc, "pack5", q.Revision, "req", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Zero(t, rail.admissions)
	for _, unticked := range []WithdrawalConsent{{}, {Version: WithdrawalConsentVersion}, {Accepted: true, Version: "qnastage-withdrawal-older"}} {
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", unticked)
		require.ErrorIs(t, err, ErrInvalid)
	}
	require.Zero(t, rail.admissions)
	url, err := c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
	require.NoError(t, err)
	require.Equal(t, "hosted", url)
	require.Equal(t, 1, rail.admissions)
	require.Equal(t, price.ID, rail.row.PriceID)
	// Paymentus stamps the time; QnAStage names the version the payer ticked.
	require.Equal(t, p.HostedConsent{Version: WithdrawalConsentVersion}, rail.row.Consent)
	other := all["qnastage_pack5_1_v2"]
	retired, err := NewPackCatalog(map[string]p.HostedPrice{other.LookupKey: other}, price)
	require.NoError(t, err)
	o.catalog = retired
	now = now.Add(24 * time.Hour)
	a.lookupErr = errors.New("measurement unavailable")
	url, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
	require.NoError(t, err)
	require.Equal(t, "hosted", url)
	require.Equal(t, 1, rail.admissions)
	frozen, err := retired.OriginalOffer(rail.row)
	require.NoError(t, err)
	_, err = retired.price(frozen)
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	settlement := &checkoutFixture{order: Order{ID: rail.row.ID, Scope: scope, Offer: frozen}}
	service, err := NewService(settlement, settlement, c.now)
	require.NoError(t, err)
	paid := Invoice{OrderID: rail.row.ID, ID: "in_pack", PaymentID: "pi_settled", Currency: "EUR", AmountCents: 7500, PaidAt: now}
	for range 2 {
		require.NoError(t, service.Settle(ctx, paid))
	}
	require.Len(t, settlement.book, 1)
	for _, show := range []string{"first", "second", "third"} {
		id, err := settlement.book.Reserve(scope, show, "0", now, now)
		require.NoError(t, err)
		require.NoError(t, settlement.book.Finish(scope, id, show, true))
	}
	summaries, err := service.Purchases(ctx, scope)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	require.Equal(t, 2, summaries[0].Available)
	require.Equal(t, int64(1800), *summaries[0].RefundEstimateCents)
}

func TestPackOrdersRequireVerifiedTermsAndRecoverOnlyTheOriginal(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	req := "request"
	ctx := t.Context()
	price := packPrices()["qnastage_pack5_0_v2"]
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{price.LookupKey: price})
	require.NoError(t, err)
	want, err := c.verified(ctx, scope, loc, "pack5")
	require.NoError(t, err)
	want.AdmitBefore = c.now().Add(time.Minute)
	want.ConsentVersion = WithdrawalConsentVersion
	_, err = NewPackOrders(nil, catalog, c.now)
	require.ErrorIs(t, err, ErrInvalid)
	rail := new(packRailFixture)
	orders, err := NewPackOrders(rail, catalog, c.now)
	require.NoError(t, err)
	_, err = SelectOffer("weekly", "6")
	require.ErrorIs(t, err, ErrInvalid)
	_, _, err = orders.OriginalAudienceOrder(ctx, Scope{}, req)
	require.ErrorIs(t, err, ErrInvalid)
	var original Order
	for _, tc := range []struct {
		name     string
		change   func(*AudienceOrder)
		expected error
	}{
		{"different payer", func(o *AudienceOrder) { o.Scope.PayerUserID = "different" }, ErrInvalid},
		{"no withdrawal consent", func(o *AudienceOrder) { o.ConsentVersion = "" }, ErrInvalid},
		{"older withdrawal consent", func(o *AudienceOrder) { o.ConsentVersion = "qnastage-withdrawal-older" }, ErrInvalid},
		{"expired", func(o *AudienceOrder) { o.AdmitBefore = c.now() }, ErrPurchaseQuoteChanged},
		{"unverified", func(o *AudienceOrder) { o.Audience.Source = "buyer" }, ErrAudienceUnverified},
		{"smaller band", func(o *AudienceOrder) { o.Audience.Subscribers = 1000 }, ErrPurchaseQuoteChanged},
		{"other revision", func(o *AudienceOrder) { o.Revision = "unrelated" }, ErrPurchaseQuoteChanged},
		{"unregistered offer", func(o *AudienceOrder) {
			o.Offer.SingleCents++
			o.Revision = audienceRevision(scope, loc, a.evidence, o.Offer)
		}, ErrCheckoutPlanUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := want
			tc.change(&bad)
			_, err := orders.AdmitAudienceOrder(ctx, scope, req, bad)
			require.ErrorIs(t, err, tc.expected)
			require.Zero(t, rail.admissions)
		})
	}
	stop := *orders
	stop.admission.Stopped = true
	_, err = stop.AdmitAudienceOrder(ctx, scope, req, want)
	require.ErrorIs(t, err, ErrAdmissionStopped)
	_, err = stop.Checkout(ctx, Order{})
	require.ErrorIs(t, err, ErrAdmissionStopped)
	_, err = orders.Checkout(ctx, Order{})
	require.ErrorIs(t, err, ErrInvalid)
	rail.fail = context.DeadlineExceeded
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, req)
	require.ErrorIs(t, err, rail.fail)
	_, err = orders.AdmitAudienceOrder(ctx, scope, req, want)
	require.ErrorIs(t, err, rail.fail)
	rail.fail = nil
	original, err = orders.AdmitAudienceOrder(ctx, scope, req, want)
	require.NoError(t, err)
	row := rail.row
	yes, no := true, false
	rail.reported = &no
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, req)
	require.ErrorIs(t, err, ErrConflict)
	rail.reported = &yes
	rail.row.SpaceID = "other"
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, req)
	require.ErrorIs(t, err, ErrConflict)
	rail.row = row
	rail.row.Interval = "year"
	_, err = orders.AdmitAudienceOrder(ctx, scope, req, want)
	require.ErrorIs(t, err, ErrConflict)
	rail.fail = context.Canceled
	_, err = orders.Checkout(ctx, original)
	require.ErrorIs(t, err, rail.fail)
	rail.fail = nil
	rail.row = row
	modified := original
	modified.Offer.SingleCents++
	_, err = orders.Checkout(ctx, modified)
	require.ErrorIs(t, err, ErrConflict)
	require.Zero(t, rail.opens)
	prices := packPrices()
	orders.catalog, err = NewPackCatalog(prices)
	require.NoError(t, err)
	other := prices["qnastage_pack10_0_v2"]
	rail.row.SKU, rail.row.PriceID, rail.row.AmountMinor = other.LookupKey, other.ID, other.AmountMinor
	_, err = orders.AdmitAudienceOrder(ctx, scope, req, want)
	require.ErrorIs(t, err, ErrConflict)
}

func TestPackCheckoutMapsOnlyAnAuthoritativelyExpiredUnpaidSession(t *testing.T) {
	price := packPrices()["qnastage_pack5_0_v2"]
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{price.LookupKey: price})
	require.NoError(t, err)
	row := p.HostedOrder{ID: "original", SpaceID: "space", PayerUserID: "buyer", SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor}
	rail := &packRailFixture{row: row}
	orders, err := NewPackOrders(rail, catalog, time.Now)
	require.NoError(t, err)
	offer, err := catalog.OriginalOffer(row)
	require.NoError(t, err)
	original := Order{ID: row.ID, Scope: Scope{row.SpaceID, row.PayerUserID}, Offer: offer}
	rail.openErr = fmt.Errorf("receipt: %w", p.ErrTestHostedExpired)
	url, err := orders.Checkout(t.Context(), original)
	require.ErrorIs(t, err, ErrCheckoutExpiredUnpaid)
	require.Empty(t, url)
	rail.openErr = context.DeadlineExceeded
	_, err = orders.Checkout(t.Context(), original)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ErrCheckoutExpiredUnpaid)
}
