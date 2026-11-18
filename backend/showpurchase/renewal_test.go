package showpurchase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type reviewReceipt struct {
	paid         Purchase
	readError    error
	beforeUpdate func()
}

func (s *reviewReceipt) ReadRenewal(context.Context, Scope, string) (Purchase, error) {
	return s.paid, s.readError
}
func (s *reviewReceipt) UpdateRenewal(_ context.Context, _ Scope, _ string, edit func(*Purchase) error) error {
	if s.beforeUpdate != nil {
		s.beforeUpdate()
	}
	copy := s.paid
	if copy.NextRenewal != nil {
		n := *copy.NextRenewal
		copy.NextRenewal = &n
	}
	if err := edit(&copy); err != nil {
		return err
	}
	s.paid = copy
	return nil
}

func TestRenewalConsentFollowsFreshPriceAndOnlyOneDispatch(t *testing.T) {
	ctx := t.Context()
	_, audience, scope, _ := audienceEnv(t)
	at := audience.evidence.MeasuredAt
	clock := func() time.Time { return at }
	offer, _ := SelectOffer("weekly", "0")
	receipt := &reviewReceipt{paid: Purchase{Settlement: Settlement{ID: "in_original", OrderID: "order", Scope: scope, Offer: offer, Start: at.Add(-time.Hour), End: at.Add(5 * time.Minute)}, Renewing: true, RenewalReference: &RenewalReference{Platform: "youtube", ChannelID: audience.evidence.ChannelID}}}
	_, err := NewRenewals(nil, audience, clock, time.Minute)
	require.ErrorIs(t, err, ErrInvalid)
	service, err := NewRenewals(receipt, audience, clock, 10*time.Minute)
	require.NoError(t, err)
	id := receipt.paid.ID
	receipt.readError = errors.New("unavailable receipt")
	_, err = service.Review(ctx, scope, id)
	require.ErrorIs(t, err, receipt.readError)
	receipt.readError = nil
	_, err = service.Review(ctx, Scope{}, id)
	require.ErrorIs(t, err, ErrConflict)
	audience.lookupErr = errors.New("channel unavailable")
	_, err = service.Review(ctx, scope, id)
	require.ErrorIs(t, err, audience.lookupErr)
	audience.lookupErr = nil
	audience.evidence.MeasuredAt = at.Add(-24 * time.Hour)
	_, err = service.Review(ctx, scope, id)
	require.ErrorIs(t, err, ErrAudienceUnverified)
	audience.evidence.MeasuredAt = at
	receipt.beforeUpdate = func() { receipt.paid.Restricted = true }
	_, err = service.Review(ctx, scope, id)
	require.ErrorIs(t, err, ErrConflict)
	receipt.beforeUpdate = nil
	receipt.paid.Restricted = false
	q, err := service.Review(ctx, scope, id)
	require.NoError(t, err)
	require.Equal(t, RenewalUnchanged, q.Decision)
	receipt.paid.End = at.Add(30 * time.Minute)
	receipt.paid.NextRenewal = nil
	_, err = service.Authorize(ctx, scope, id)
	require.ErrorIs(t, err, ErrConflict)
	receipt.paid.End = at.Add(5 * time.Minute)
	audience.evidence.Subscribers = 1000
	p, err := service.Authorize(ctx, scope, id)
	require.ErrorIs(t, err, ErrRenewalNeedsAcceptance)
	require.False(t, p.FirstSend)
	_, err = service.Accept(ctx, scope, id, q.Revision)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	q, err = service.Review(ctx, scope, id)
	require.NoError(t, err)
	require.Equal(t, RenewalAwaiting, q.Decision)
	q, err = service.Accept(ctx, scope, id, q.Revision)
	require.NoError(t, err)
	require.Equal(t, RenewalAccepted, q.Decision)
	first, err := service.Authorize(ctx, scope, id)
	require.NoError(t, err)
	require.True(t, first.FirstSend)
	retry, err := service.Authorize(ctx, scope, id)
	require.NoError(t, err)
	require.False(t, retry.FirstSend)
	require.Equal(t, first.RenewalQuote, retry.RenewalQuote)
	next, _ := SelectOffer(first.Plan, first.Tier)
	child := Order{ID: NextRenewalOrderID(receipt.paid), Scope: scope, Offer: next}
	invoice := Invoice{OrderID: child.ID, Start: receipt.paid.End}
	ref := ProviderRenewalReference{Channel: *receipt.paid.RenewalReference, PreviousInvoice: id}
	require.True(t, MatchesAuthorizedRenewal(receipt.paid, child, invoice, ref))
	lostConsent := *receipt.paid.NextRenewal
	lostConsent.AcceptedAt, lostConsent.AcceptedBy = nil, ""
	corrupt := receipt.paid
	corrupt.NextRenewal = &lostConsent
	require.False(t, MatchesAuthorizedRenewal(corrupt, child, invoice, ref))
	audience.evidence.Subscribers = 0
	_, err = service.Authorize(ctx, scope, id)
	require.ErrorIs(t, err, ErrConflict)
	at = receipt.paid.End.Add(time.Hour)
	audience.lookupErr = errors.New("offline")
	resume, err := service.Reconcile(ctx, scope, id, child)
	require.NoError(t, err)
	require.Equal(t, retry, resume)
	wrong := child
	wrong.Offer = offer
	_, err = service.Reconcile(ctx, scope, id, wrong)
	require.ErrorIs(t, err, ErrConflict)
	_, err = service.Reconcile(ctx, scope, "other", child)
	require.ErrorIs(t, err, ErrConflict)
	receipt.readError = errors.New("receipt outage")
	_, err = service.Reconcile(ctx, scope, id, child)
	require.ErrorIs(t, err, receipt.readError)
}

type reviewedStoreFixture struct{ *checkoutFixture }

func (f *reviewedStoreFixture) ApplyReviewedPayment(_ context.Context, _ Order, _ Invoice, _ ProviderRenewalReference, apply func(*Book) error) error {
	return apply(&f.book)
}

func TestBoundedSettlementFreezesOnlyTheOriginalPeriodAndReference(t *testing.T) {
	ctx := t.Context()
	start := time.Now().UTC()
	scope := Scope{"team", "creator"}
	offer, _ := SelectOffer("weekly", "0")
	base := &checkoutFixture{order: Order{ID: "order", Scope: scope, Offer: offer}}
	legacy, _ := NewService(base, base, time.Now)
	invoice := Invoice{ID: "invoice", PaymentID: "payment", OrderID: "order", Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: start, Start: start, End: start.AddDate(0, 0, 28)}
	ref := ProviderRenewalReference{Channel: RenewalReference{"youtube", "UCaaaaaaaaaaaaaaaaaaaaaa"}}
	require.ErrorIs(t, legacy.SettleReviewed(ctx, invoice, ref), ErrRenewalUnavailable)
	service, _ := NewService(&reviewedStoreFixture{base}, base, time.Now)
	require.ErrorIs(t, service.SettleReviewed(ctx, invoice, ProviderRenewalReference{}), ErrInvalid)
	require.NoError(t, service.SettleReviewed(ctx, invoice, ref))
	require.NoError(t, service.SettleReviewed(ctx, invoice, ref))
	require.ErrorIs(t, service.Settle(ctx, invoice), ErrConflict)
	newInvoice := invoice
	newInvoice.ID = "another"
	require.ErrorIs(t, service.SettleReviewed(ctx, newInvoice, ref), ErrConflict)
	base.book[0].RenewalReference = nil
	require.ErrorIs(t, service.SettleReviewed(ctx, invoice, ref), ErrConflict)
	base.book[0].RenewalReference = &ref.Channel
	parent := &base.book[0]
	parent.NextRenewal = &NextRenewal{PeriodStart: parent.End, QuotedRevision: renewalRevision(*parent, ref.Channel, offer), Decision: RenewalAuthorized}
	child := *parent
	child.OrderID = NextRenewalOrderID(*parent)
	child.ID = "second"
	child.End = parent.End.AddDate(0, 0, 28)
	child.NextRenewal = nil
	base.book = append(base.book, child)
	rows, err := service.BillingSubscriptions(ctx, scope)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "second", rows[0].PurchaseID)
	require.Equal(t, "review_due", rows[0].RenewalDecision)
	require.True(t, rows[0].Renewing)
	service.now = func() time.Time { return child.End }
	expired, err := service.BillingSubscriptions(ctx, scope)
	require.NoError(t, err)
	require.False(t, expired[0].Renewing)
	ref.PreviousInvoice = "unrelated"
	require.ErrorIs(t, service.SettleReviewed(ctx, invoice, ref), ErrConflict)
	pack, _ := SelectOffer("pack5", "0")
	require.False(t, (Purchase{Settlement: Settlement{Offer: pack}, RenewalReference: &ref.Channel}).ValidRenewalState())
}

func TestRecurringAdmissionRequiresBoundedProviderForQuoteAndReplay(t *testing.T) {
	ctx := t.Context()
	c, a, scope, locator := audienceEnv(t)
	q, err := c.Quote(ctx, scope, locator, "weekly", "renewal")
	require.NoError(t, err)
	_, err = c.Confirm(ctx, scope, locator, "weekly", q.Revision, "renewal")
	require.NoError(t, err)
	require.Len(t, a.posted, 1)
	c.payments = struct{ HostedCheckout }{a}
	_, err = c.Quote(ctx, scope, locator, "weekly", "renewal")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	_, err = c.Confirm(ctx, scope, locator, "weekly", q.Revision, "renewal")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Len(t, a.posted, 1)
}
