package purchase4amastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type renewalFunding struct {
	FundingAuthority
	orders    map[string]s.Order
	stopFence error
	fence     error
}

func (r *renewalFunding) Order(_ context.Context, id string) (s.Order, error) {
	o, ok := r.orders[id]
	if !ok {
		return o, s.ErrConflict
	}
	return o, nil
}
func (r *renewalFunding) PrepareGrant(context.Context, dal.ReadwriteTransaction, s.Order, s.Invoice) (func() error, error) {
	return func() error { return nil }, nil
}
func (r *renewalFunding) CheckFunding(context.Context, dal.ReadTransaction, s.Scope, string, string, string) error {
	return r.fence
}

func (r *renewalFunding) CheckRenewalDispatch(context.Context, dal.ReadTransaction, s.Purchase) error {
	return r.stopFence
}

type renewalReader struct {
	now     time.Time
	count   int64
	err     error
	swapped bool
}

func (r *renewalReader) ResolvePurchaseAudience(_ context.Context, _ s.Scope, locator s.ChannelLocator) (s.VerifiedAudience, error) {
	id := locator.Handle
	if r.swapped {
		id = "UCbbbbbbbbbbbbbbbbbbbbbb"
	}
	return s.VerifiedAudience{Platform: locator.Platform, ChannelID: id, Handle: "@creator", MeasuredAt: r.now, Source: "read", Subscribers: r.count}, r.err
}

type inertPayments struct{ s.Payments }

func TestBoundedRenewalRechecksAndAcceptsOnlyOneChangedPricePeriod(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name, original, current string
		count                   int64
		change                  bool
	}{{"increase", "0", "1", 1000, true}, {"decrease", "1", "0", 250, true}, {"unchanged", "0", "0", 999, false}} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 0, 28)
			now := end.Add(-5 * time.Minute)
			funding := &renewalFunding{orders: map[string]s.Order{}}
			db := sneatcoretesting.NewInMemoryTestDB()
			store, err := NewStore(db, funding, func() time.Time { return now })
			require.NoError(t, err)
			first := &firstPurchasesProbe{}
			store.WithFirstPurchases(first)
			scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
			offer, _ := s.SelectOffer("weekly", tc.original)
			orig := s.Order{ID: "original", Scope: scope, Offer: offer}
			funding.orders[orig.ID] = orig
			current := s.Invoice{ID: "in_first", PaymentID: "pi_first", OrderID: orig.ID, Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: start, Start: start, End: end}
			ref := s.ProviderRenewalReference{Channel: s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}}
			service, err := s.NewService(store, inertPayments{}, func() time.Time { return now })
			require.NoError(t, err)
			require.NoError(t, service.SettleReviewed(ctx, current, ref))
			require.NoError(t, service.SettleReviewed(ctx, current, ref))
			r := &renewalReader{now: now, count: tc.count}
			authority, err := s.NewRenewals(store, r, func() time.Time { return now }, 10*time.Minute)
			require.NoError(t, err)
			preview, err := authority.Review(ctx, scope, current.ID)
			require.NoError(t, err)
			require.Equal(t, tc.current, preview.Tier)
			require.Equal(t, end, preview.PeriodStart)
			next, _ := s.SelectOffer("weekly", tc.current)
			require.Equal(t, next.PaidCents, preview.AmountMinor)
			if tc.change {
				require.Equal(t, s.RenewalAwaiting, preview.Decision)
				_, err = authority.Authorize(ctx, scope, current.ID)
				require.ErrorIs(t, err, s.ErrRenewalNeedsAcceptance)
				_, err = authority.Accept(ctx, scope, current.ID, "forged")
				require.ErrorIs(t, err, s.ErrPurchaseQuoteChanged)
				_, err = authority.Accept(ctx, s.Scope{SpaceID: scope.SpaceID, PayerUserID: "other"}, current.ID, preview.Revision)
				require.ErrorIs(t, err, s.ErrConflict)
				approved, err := authority.Accept(ctx, scope, current.ID, preview.Revision)
				require.NoError(t, err)
				require.Equal(t, s.RenewalAccepted, approved.Decision)
			} else {
				require.Equal(t, s.RenewalUnchanged, preview.Decision)
			}
			// Polling/approval alone never authorizes funds. Funding and a fresh stable reference must still pass.
			r.swapped = true
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, s.ErrAudienceUnverified)
			r.swapped = false
			r.err = errors.New("provider unavailable")
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, r.err)
			r.err = nil
			funding.fence = s.ErrFundingRestricted
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, s.ErrFundingRestricted)
			funding.fence = nil
			old, err := store.ReadRenewal(ctx, scope, current.ID)
			require.NoError(t, err)
			child := s.Order{ID: s.NextRenewalOrderID(old), Scope: scope, Offer: next}
			funding.orders[child.ID] = child
			paid := s.Invoice{ID: "in_second", PaymentID: "pi_second", OrderID: child.ID, Currency: "EUR", AmountCents: next.PaidCents, PaidAt: end, Start: end, End: end.AddDate(0, 0, 28)}
			successor := s.ProviderRenewalReference{Channel: ref.Channel, PreviousInvoice: current.ID}
			prove := func(o s.Order, previous string, start time.Time) error {
				return db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
					return store.ProveRenewalConsent(txCtx, tx, o, previous, start, successor)
				})
			}
			require.ErrorIs(t, prove(child, current.ID, end), s.ErrConflict)
			require.ErrorIs(t, prove(child, "in_missing", end), s.ErrConflict)
			require.ErrorIs(t, service.SettleReviewed(ctx, paid, successor), s.ErrConflict)
			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, current.ID, nil), s.ErrInvalid)
			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, current.ID, func(p *s.Purchase) error { p.NextRenewal = nil; return nil }), s.ErrConflict)
			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, "in_missing", func(*s.Purchase) error { t.Fatal("unexpected edit"); return nil }), s.ErrConflict)
			require.ErrorIs(t, store.ApplyReviewedPayment(ctx, orig, current, s.ProviderRenewalReference{}, nil), s.ErrInvalid)
			missing := successor
			missing.PreviousInvoice = "in_missing"
			require.ErrorIs(t, service.SettleReviewed(ctx, paid, missing), s.ErrConflict)
			funding.stopFence = errors.New("stop is pending")
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, funding.stopFence)
			funding.stopFence = nil
			store.funding = struct{ FundingAuthority }{funding}
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, s.ErrRenewalUnavailable)
			store.funding = funding
			permit, err := authority.Authorize(ctx, scope, current.ID)
			require.NoError(t, err)
			require.Equal(t, s.RenewalAuthorized, permit.Decision)
			replayed, err := authority.Authorize(ctx, scope, current.ID)
			require.NoError(t, err)
			require.True(t, permit.FirstSend)
			require.False(t, replayed.FirstSend)
			require.Equal(t, permit.RenewalQuote, replayed.RenewalQuote)
			require.ErrorIs(t, service.Settle(ctx, paid), s.ErrConflict)
			require.NoError(t, prove(child, current.ID, end))
			require.NoError(t, prove(child, current.ID, end.Add(789*time.Nanosecond)))
			require.ErrorIs(t, prove(child, current.ID, end.Add(time.Microsecond)), s.ErrConflict)
			require.ErrorIs(t, prove(child, current.ID, end.Add(time.Minute)), s.ErrConflict)
			spliced := child
			spliced.Scope.PayerUserID = "another"
			require.ErrorIs(t, prove(spliced, current.ID, end), s.ErrConflict)
			require.NoError(t, service.SettleReviewed(ctx, paid, successor))
			require.NoError(t, service.SettleReviewed(ctx, paid, successor))
			// The subscription's first period used up the first purchase; its
			// renewal records nothing.
			require.Equal(t, []string{"payer||original"}, first.calls)
			now = end.Add(time.Hour)
			_, err = authority.Authorize(ctx, scope, current.ID)
			require.ErrorIs(t, err, s.ErrConflict)
			lots, err := store.Read(ctx, scope)
			require.NoError(t, err)
			require.Len(t, lots, 2)
			one, err := lots.Find(scope, current.ID)
			require.NoError(t, err)
			two, err := lots.Find(scope, paid.ID)
			require.NoError(t, err)
			require.Equal(t, offer, one.Offer)
			require.Equal(t, next, two.Offer)
			require.Equal(t, ref.Channel, *two.RenewalReference)
			require.Nil(t, two.NextRenewal)
			reserved, e := lots.ReservePurchase(scope, "portable-second-period-show", "0", now, now)
			require.NoError(t, e)
			require.Equal(t, paid.ID, reserved.ID)
			require.NoError(t, lots.Finish(scope, paid.ID, "portable-second-period-show", true))
			require.Equal(t, 1, reserved.Summary(now).Delivered)
			subscriptions, err := service.BillingSubscriptions(ctx, scope)
			require.NoError(t, err)
			require.Len(t, subscriptions, 1)
			require.Equal(t, paid.ID, subscriptions[0].PurchaseID)
		})
	}
}

func TestMalformedRenewalTermsPreservePaidPack(t *testing.T) {
	c := newStoreCase(t)
	row := fromPurchase(c.purchase)
	row.RenewalReference = (*dbo4amastage.PurchaseRenewalReference)(&s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"})
	paid, err := toPurchase(c.purchase.Scope.SpaceID, c.purchase.ID, row)
	require.NoError(t, err)
	require.False(t, paid.ValidRenewalState())
	require.Equal(t, c.purchase.Offer, paid.Offer)
}

type priorRecurringRail struct {
	*renewalFunding
	allow bool
}

func (r priorRecurringRail) VerifyLegacyRecurringPayment(_ context.Context, _ dal.ReadTransaction, o s.Order, i s.Invoice) error {
	if !r.allow || r.orders[o.ID] != o || i.OrderID != o.ID {
		return s.ErrConflict
	}
	return nil
}
func TestLegacyRecurringPaymentMustBeProvenInsideOriginalTransaction(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	at := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC)
	scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
	offer, _ := s.SelectOffer("weekly", "0")
	order := s.Order{ID: "order", Scope: scope, Offer: offer}
	inv := s.Invoice{ID: "invoice", OrderID: order.ID, PaymentID: "payment", Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: at, Start: at, End: at.AddDate(0, 0, 28)}
	funding := &renewalFunding{orders: map[string]s.Order{"order": order}}
	store, err := NewStore(db, funding, time.Now)
	require.NoError(t, err)
	service, _ := s.NewService(store, inertPayments{}, time.Now)
	require.ErrorIs(t, store.ApplyPaid(ctx, order, inv, nil), s.ErrConflict)
	require.ErrorIs(t, service.Settle(ctx, inv), s.ErrConflict)
	store.funding = priorRecurringRail{funding, false}
	require.ErrorIs(t, service.Settle(ctx, inv), s.ErrConflict)
	rows, err := store.Read(ctx, scope)
	require.NoError(t, err)
	require.Empty(t, rows)
	store.funding = priorRecurringRail{funding, true}
	require.NoError(t, service.Settle(ctx, inv))
	require.NoError(t, service.Settle(ctx, inv))
	changed := inv
	changed.PaidAt = inv.PaidAt.Add(100 * time.Nanosecond)
	require.NoError(t, service.Settle(ctx, changed))
	changed.PaidAt = inv.PaidAt.Add(time.Microsecond)
	require.ErrorIs(t, service.Settle(ctx, changed), s.ErrConflict)
	rows, err = store.Read(ctx, scope)
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestPerOrderReadKeepsIndependentPacksAndRecurringOrdersInOneSpace(t *testing.T) {
	ctx := t.Context()
	at := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC)
	scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
	funding := &renewalFunding{orders: map[string]s.Order{}}
	store, err := NewStore(sneatcoretesting.NewInMemoryTestDB(), funding, func() time.Time { return at })
	require.NoError(t, err)
	svc, err := s.NewService(store, inertPayments{}, func() time.Time { return at })
	require.NoError(t, err)
	for _, plan := range []string{"weekly", "pack5", "monthly"} {
		offer, err := s.SelectOffer(plan, "0")
		require.NoError(t, err)
		o := s.Order{ID: "order_" + plan, Scope: scope, Offer: offer}
		funding.orders[o.ID] = o
		inv := s.Invoice{ID: "in_" + plan, PaymentID: "pi_" + plan, OrderID: o.ID, AmountCents: offer.PaidCents, Currency: "EUR", PaidAt: at}
		if offer.Recurring() {
			inv.Start = at
			inv.End = at.AddDate(0, 0, 28)
			channel := "UCaaaaaaaaaaaaaaaaaaaaaa"
			if plan == "monthly" {
				inv.End = at.AddDate(1, 0, 0)
				channel = "UCbbbbbbbbbbbbbbbbbbbbbb"
			}
			ref := s.ProviderRenewalReference{Channel: s.RenewalReference{Platform: "youtube", ChannelID: channel}}
			require.NoError(t, svc.SettleReviewed(ctx, inv, ref))
			require.NoError(t, svc.SettleReviewed(ctx, inv, ref))
		} else {
			require.NoError(t, svc.Settle(ctx, inv))
			require.NoError(t, svc.Settle(ctx, inv))
		}
	}
	book, err := store.Read(ctx, scope)
	require.NoError(t, err)
	require.Len(t, book, 3)
	for _, v := range book {
		require.Equal(t, "order_"+v.Offer.Plan, v.OrderID)
		require.Equal(t, v.Offer.Recurring(), v.RenewalReference != nil)
	}
	rows, err := svc.BillingSubscriptions(ctx, scope)
	require.NoError(t, err)
	require.Len(t, rows, 2)
}
