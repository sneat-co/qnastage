package showpurchase

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAdmissionStopPreservesSettlementAndPurchaseServicing(t *testing.T) {
	ctx := t.Context()
	scope := Scope{"space", "payer"}
	at := time.Now().UTC()
	offer, _ := SelectOffer("pack5", "0")
	f := &checkoutFixture{order: Order{ID: "order", Scope: scope, Offer: offer}, quote: Quote{Revision: "1", RefundCents: 7500, Remaining: 5}}
	stopped, err := NewService(f, f, func() time.Time { return at }, AdmissionPolicy{Stopped: true}, AdmissionPolicy{})
	require.NoError(t, err)
	_, err = stopped.OpenCheckout(ctx, scope, "new", offer)
	require.ErrorIs(t, err, ErrAdmissionStopped)
	require.Empty(t, f.openKey)
	require.Empty(t, f.checkoutID)
	// A previously issued hosted URL may still settle after the stop.
	paid := Invoice{ID: "invoice", PaymentID: "payment", OrderID: "order", Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: at}
	require.NoError(t, stopped.Settle(ctx, paid))
	require.NoError(t, stopped.Settle(ctx, paid))
	require.Len(t, f.book, 1)
	bound, err := f.book.Reserve(scope, "paid-show", offer.Tier, at, at)
	require.NoError(t, err)
	require.Equal(t, paid.ID, bound)
	require.NoError(t, f.book.Finish(scope, bound, "paid-show", true))
	rows, err := stopped.Purchases(ctx, scope)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	quote, err := stopped.QuoteReturn(ctx, scope, "invoice")
	require.NoError(t, err)
	require.Equal(t, f.quote, quote)
	_, err = stopped.ConfirmReturn(ctx, scope, "invoice", "confirm", "1")
	require.NoError(t, err)
	reopened, err := NewService(f, f, func() time.Time { return at }, AdmissionPolicy{})
	require.NoError(t, err)
	_, err = reopened.OpenCheckout(ctx, scope, "new", offer)
	require.NoError(t, err)
	require.Equal(t, "order", f.checkoutID)
	weekly, _ := SelectOffer("weekly", "0")
	h := &subscriptionHistory{ack: at, book: Book{{Settlement: Settlement{ID: "paid", OrderID: "subscription", Scope: scope, Offer: weekly, Start: at.Add(-time.Hour), End: at.Add(time.Hour)}, Renewing: true}}}
	service, err := NewService(h, h, time.Now, AdmissionPolicy{Stopped: true})
	require.NoError(t, err)
	_, err = service.BillingSubscriptions(ctx, scope)
	require.NoError(t, err)
	require.NoError(t, service.StopRenewal(ctx, scope, "paid", "stop"))
	require.Equal(t, "subscription", h.stopped)
}

func TestAdmissionStopBlocksQuotesAndExistingOrderCheckoutRecovery(t *testing.T) {
	for _, plan := range []string{"pack5", "weekly"} {
		t.Run(plan, func(t *testing.T) {
			open, a, scope, locator := audienceEnv(t)
			q, err := open.Quote(t.Context(), scope, locator, plan, "request")
			require.NoError(t, err)
			stopped, err := NewAudienceCheckout(a, a, a, open.now, open.maxEvidenceAge, open.keys, AdmissionPolicy{Stopped: true})
			require.NoError(t, err)
			reads := a.resolves
			_, err = stopped.Quote(t.Context(), scope, locator, plan, "another")
			require.ErrorIs(t, err, ErrAdmissionStopped)
			_, err = stopped.Confirm(t.Context(), scope, locator, plan, q.Revision, "request", consented)
			require.ErrorIs(t, err, ErrAdmissionStopped)
			require.Equal(t, reads, a.resolves)
			require.Empty(t, a.existing.ID)
			require.Empty(t, a.posted)
			_, err = open.Confirm(t.Context(), scope, locator, plan, q.Revision, "request", consented)
			require.NoError(t, err)
			original := a.existing
			_, err = stopped.Confirm(t.Context(), scope, locator, plan, q.Revision, "request", consented)
			require.ErrorIs(t, err, ErrAdmissionStopped)
			require.Equal(t, original, a.existing)
			require.Len(t, a.posted, 1)
			reopened, err := NewAudienceCheckout(a, a, a, open.now, open.maxEvidenceAge, open.keys, AdmissionPolicy{})
			require.NoError(t, err)
			_, err = reopened.Confirm(t.Context(), scope, locator, plan, q.Revision, "request", consented)
			require.NoError(t, err)
			require.Len(t, a.posted, 2)
		})
	}
}

func TestAdmissionStopProtectsDirectBoundedOrderEntryPoints(t *testing.T) {
	c, _, scope, _ := audienceEnv(t)
	rail := &testCombinedRail{}
	stopped, err := NewBoundedOrders(rail, c.keys, "test", "acct_one", time.Now, AdmissionPolicy{Stopped: true})
	require.NoError(t, err)
	for _, plan := range []string{"pack5", "weekly"} {
		offer, _ := SelectOffer(plan, "0")
		want := AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Order: Order{Scope: scope, Offer: offer}, Audience: VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}, AdmitBefore: time.Now().Add(time.Minute)}
		_, err = stopped.AdmitAudienceOrder(t.Context(), scope, "request", want)
		require.ErrorIs(t, err, ErrAdmissionStopped)
	}
	_, err = stopped.Checkout(t.Context(), Order{})
	require.ErrorIs(t, err, ErrAdmissionStopped)
	_, err = stopped.CheckoutReviewedSubscription(t.Context(), Order{}, RenewalReference{})
	require.ErrorIs(t, err, ErrAdmissionStopped)
	require.False(t, rail.found)
	require.Zero(t, rail.sends)
	// Restarting against the same authority restores admission.
	reopened, err := NewBoundedOrders(rail, c.keys, "test", "acct_one", time.Now, AdmissionPolicy{})
	require.NoError(t, err)
	offer, _ := SelectOffer("pack5", "0")
	order, err := reopened.AdmitAudienceOrder(t.Context(), scope, "request", AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Order: Order{Scope: scope, Offer: offer}, AdmitBefore: time.Now().Add(time.Minute)})
	require.NoError(t, err)
	_, err = reopened.Checkout(t.Context(), order)
	require.NoError(t, err)
	require.Equal(t, 1, rail.sends)
}

func TestAdmissionStopBlocksRenewalConsentAndDispatchButPreservesReconciliation(t *testing.T) {
	_, a, scope, _ := audienceEnv(t)
	at := a.evidence.MeasuredAt
	clock := func() time.Time { return at }
	offer, _ := SelectOffer("weekly", "1")
	receipt := &reviewReceipt{paid: Purchase{Settlement: Settlement{ID: "paid", OrderID: "original", Scope: scope, Offer: offer, Start: at.Add(-time.Hour), End: at.Add(5 * time.Minute)}, Renewing: true, RenewalReference: &RenewalReference{Platform: "youtube", ChannelID: a.evidence.ChannelID}}}
	open, err := NewRenewals(receipt, a, clock, 10*time.Minute)
	require.NoError(t, err)
	quote, err := open.Review(t.Context(), scope, "paid")
	require.NoError(t, err)
	require.Equal(t, RenewalAwaiting, quote.Decision)
	stopped, err := NewRenewals(receipt, a, clock, 10*time.Minute, AdmissionPolicy{Stopped: true})
	require.NoError(t, err)
	before := *receipt.paid.NextRenewal
	_, err = stopped.Accept(t.Context(), scope, "paid", quote.Revision)
	require.ErrorIs(t, err, ErrAdmissionStopped)
	permit, err := stopped.Authorize(t.Context(), scope, "paid")
	require.ErrorIs(t, err, ErrAdmissionStopped)
	require.False(t, permit.FirstSend)
	require.Equal(t, before, *receipt.paid.NextRenewal)
	_, err = stopped.Review(t.Context(), scope, "paid")
	require.NoError(t, err)
	// Reopening permits the old still-current terms, without inventing consent.
	_, err = open.Accept(t.Context(), scope, "paid", quote.Revision)
	require.NoError(t, err)
	permit, err = open.Authorize(t.Context(), scope, "paid")
	require.NoError(t, err)
	require.True(t, permit.FirstSend)
	next, _ := SelectOffer(permit.Plan, permit.Tier)
	frozen := Order{ID: NextRenewalOrderID(receipt.paid), Scope: scope, Offer: next}
	recovered, err := stopped.Reconcile(t.Context(), scope, "paid", frozen)
	require.NoError(t, err)
	require.False(t, recovered.FirstSend)
	require.Equal(t, permit.RenewalQuote, recovered.RenewalQuote)
	// Even a previously authorized period cannot yield a new send via Authorize.
	_, err = stopped.Authorize(t.Context(), scope, "paid")
	require.ErrorIs(t, err, ErrAdmissionStopped)
}
