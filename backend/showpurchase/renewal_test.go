package showpurchase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type reviewReceipt struct {
	paid          Purchase
	readError     error
	beforeUpdate  func()
	commitFailure error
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
	if s.commitFailure != nil {
		return s.commitFailure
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
	receipt.commitFailure = errors.New("commit outcome unknown")
	indeterminate, err := service.Authorize(ctx, scope, id)
	require.ErrorIs(t, err, receipt.commitFailure)
	require.False(t, indeterminate.FirstSend)
	receipt.commitFailure = nil
	_, err = service.PrepareSuccessor(ctx, scope, id, nil, "test", "acct_one")
	require.ErrorIs(t, err, ErrInvalid)
	keys, err := NewQuoteKeys("active", map[string][]byte{"active": make([]byte, 32)})
	require.NoError(t, err)
	_, err = service.PrepareSuccessor(ctx, scope, id, new(QuoteKeys), "test", "acct_one")
	require.ErrorIs(t, err, ErrQuoteKeyUnavailable)
	require.Equal(t, RenewalAccepted, receipt.paid.NextRenewal.Decision)
	_, err = service.PrepareSuccessor(ctx, scope, id, keys, "test", "wrong")
	require.ErrorIs(t, err, ErrInvalid)
	disabled := *service
	disabled.admission.Stopped = true
	_, err = disabled.PrepareSuccessor(ctx, scope, id, keys, "test", "acct_one")
	require.ErrorIs(t, err, ErrAdmissionStopped)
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
	prepared, err := service.PrepareSuccessor(ctx, scope, id, keys, "test", "acct_one")
	require.NoError(t, err)
	require.Equal(t, child, prepared.Order)
	require.Equal(t, receipt.paid.OrderID, prepared.PreviousOrderID)
	require.Equal(t, id, prepared.PreviousInvoice)
	require.Equal(t, receipt.paid.End, prepared.StartsAt)
	require.Equal(t, first.Revision, prepared.Revision)
	decoded, err := keys.OpenRenewalReference("test", "acct_one", child, prepared.Reference)
	require.NoError(t, err)
	require.Equal(t, ref, decoded)
	repeated, err := service.PrepareSuccessor(ctx, scope, id, keys, "test", "acct_one")
	require.NoError(t, err)
	require.Equal(t, prepared, repeated)
	// The reference is sealed for the rail's mode: a live rail's opens only live.
	_, err = keys.OpenRenewalReference("live", "acct_one", child, prepared.Reference)
	require.Error(t, err)
	live, err := service.PrepareSuccessor(ctx, scope, id, keys, "live", "acct_one")
	require.NoError(t, err)
	decoded, err = keys.OpenRenewalReference("live", "acct_one", child, live.Reference)
	require.NoError(t, err)
	require.Equal(t, ref, decoded)
	_, err = keys.OpenRenewalReference("test", "acct_one", child, live.Reference)
	require.Error(t, err)
	_, err = service.PrepareSuccessor(ctx, scope, id, keys, "prod", "acct_one")
	require.ErrorIs(t, err, ErrInvalid)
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
	_, err = c.Confirm(ctx, scope, locator, "weekly", q.Revision, "renewal", consented)
	require.NoError(t, err)
	require.Len(t, a.posted, 1)
	c.payments = struct{ HostedCheckout }{a}
	_, err = c.Quote(ctx, scope, locator, "weekly", "renewal")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	_, err = c.Confirm(ctx, scope, locator, "weekly", q.Revision, "renewal", consented)
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Len(t, a.posted, 1)
}

type legacyProjectionFixture struct{ *checkoutFixture }

func (f *legacyProjectionFixture) ApplyLegacyRecurringPayment(_ context.Context, _ Order, _ Invoice, apply func(*Book) error) error {
	return apply(&f.book)
}

func TestGenericCheckoutCannotOpenOrSettleAnUnclassifiedRecurringOrder(t *testing.T) {
	a := time.Now().UTC()
	scope := Scope{"team", "payer"}
	o, _ := SelectOffer("weekly", "0")
	f := &checkoutFixture{order: Order{ID: "order", Scope: scope, Offer: o}}
	service, _ := NewService(f, f, time.Now)
	_, err := service.OpenCheckout(t.Context(), scope, "key", o)
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Empty(t, f.openKey)
	i := Invoice{ID: "in_paid", PaymentID: "pi_paid", OrderID: "order", PaidAt: a, Currency: "EUR", Start: a, End: a.AddDate(0, 0, 28), AmountCents: o.PaidCents}
	require.ErrorIs(t, service.Settle(t.Context(), i), ErrConflict)
	require.Empty(t, f.book)
	legacy, _ := NewService(&legacyProjectionFixture{f}, f, time.Now)
	require.NoError(t, legacy.Settle(t.Context(), i))
	require.Len(t, f.book, 1)
}
func TestCompetingSamePriceRecurringLocatorCannotReplaceOriginalSignedBinding(t *testing.T) {
	c, p, scope, loc := audienceEnv(t)
	key := "same-key"
	q, err := c.Quote(t.Context(), scope, loc, "weekly", key)
	require.NoError(t, err)
	_, err = c.Confirm(t.Context(), scope, loc, "weekly", q.Revision, key, consented)
	require.NoError(t, err)
	p.evidence.ChannelID = "UCbbbbbbbbbbbbbbbbbbbbbb"
	other, err := c.Quote(t.Context(), scope, loc, "weekly", key)
	require.NoError(t, err)
	_, err = c.Confirm(t.Context(), scope, loc, "weekly", other.Revision, key, consented)
	require.ErrorIs(t, err, ErrConflict)
	require.Len(t, p.posted, 1)
	p.bindErr = errors.New("terms unavailable")
	_, err = c.Confirm(t.Context(), scope, loc, "weekly", q.Revision, key, consented)
	require.ErrorIs(t, err, p.bindErr)
	require.Len(t, p.posted, 1)
}
func TestExpiredAuthorizedReceiptDoesNotReportAConfirmedRenewal(t *testing.T) {
	now := time.Now().UTC()
	offer, _ := SelectOffer("weekly", "0")
	scope := Scope{"space", "payer"}
	p := Purchase{Settlement: Settlement{OrderID: "order", ID: "period", Scope: scope, Offer: offer, Start: now.Add(-time.Hour), End: now}, Renewing: true, RenewalReference: &RenewalReference{"youtube", "UCaaaaaaaaaaaaaaaaaaaaaa"}}
	p.NextRenewal = &NextRenewal{PeriodStart: p.End, Decision: RenewalAuthorized, QuotedRevision: renewalRevision(p, *p.RenewalReference, offer)}
	f := &checkoutFixture{book: Book{p}}
	service, _ := NewService(f, f, func() time.Time { return now })
	rows, err := service.BillingSubscriptions(t.Context(), scope)
	require.NoError(t, err)
	require.False(t, rows[0].Renewing)
	require.Equal(t, "payment_unconfirmed", rows[0].RenewalDecision)
	f.book[0].NextRenewal.QuotedRevision = "damaged"
	rows, err = service.BillingSubscriptions(t.Context(), scope)
	require.NoError(t, err)
	require.False(t, rows[0].Renewing)
	require.Equal(t, "review_unavailable", rows[0].RenewalDecision)
	f.book[0].StoppedAt = &now
	rows, err = service.BillingSubscriptions(t.Context(), scope)
	require.NoError(t, err)
	require.False(t, rows[0].Renewing)
	require.Equal(t, "stopped", rows[0].RenewalDecision)
}
