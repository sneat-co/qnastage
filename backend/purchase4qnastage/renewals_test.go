package purchase4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type renewalFunding struct {
	FundingAuthority
	orders map[string]s.Order
	fence  error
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

func TestRenewalStoreReviewAcceptAndAuthorizeProductState(t *testing.T) {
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
			scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
			offer, _ := s.SelectOffer("weekly", tc.original)
			ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
			var b s.Book
			require.NoError(t, b.ApplySettlement(s.Settlement{
				OrderID: "original", ID: "in_first", PaymentID: "pi_first", Scope: scope,
				Offer: offer, PaidAt: start, Start: start, End: end,
			}))
			b[0].RenewalReference = &ch
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return writeOne(ctx, tx, b[0])
			}))

			r := &renewalReader{now: now, count: tc.count}
			authority, err := s.NewRenewals(store, r, func() time.Time { return now }, 10*time.Minute)
			require.NoError(t, err)
			preview, err := authority.Review(ctx, scope, "in_first")
			require.NoError(t, err)
			require.Equal(t, tc.current, preview.Tier)
			require.Equal(t, end, preview.PeriodStart)
			next, _ := s.SelectOffer("weekly", tc.current)
			require.Equal(t, next.PaidCents, preview.AmountMinor)
			if tc.change {
				require.Equal(t, s.RenewalAwaiting, preview.Decision)
				_, err = authority.Authorize(ctx, scope, "in_first")
				require.ErrorIs(t, err, s.ErrRenewalNeedsAcceptance)
				_, err = authority.Accept(ctx, scope, "in_first", "forged")
				require.ErrorIs(t, err, s.ErrPurchaseQuoteChanged)
				_, err = authority.Accept(ctx, s.Scope{SpaceID: scope.SpaceID, PayerUserID: "other"}, "in_first", preview.Revision)
				require.ErrorIs(t, err, s.ErrConflict)
				approved, err := authority.Accept(ctx, scope, "in_first", preview.Revision)
				require.NoError(t, err)
				require.Equal(t, s.RenewalAccepted, approved.Decision)
			} else {
				require.Equal(t, s.RenewalUnchanged, preview.Decision)
			}

			// Funding and fresh audience checks stay enforced.
			r.swapped = true
			_, err = authority.Authorize(ctx, scope, "in_first")
			require.ErrorIs(t, err, s.ErrAudienceUnverified)
			r.swapped = false
			r.err = errors.New("provider unavailable")
			_, err = authority.Authorize(ctx, scope, "in_first")
			require.ErrorIs(t, err, r.err)
			r.err = nil
			funding.fence = s.ErrFundingRestricted
			_, err = authority.Authorize(ctx, scope, "in_first")
			require.ErrorIs(t, err, s.ErrFundingRestricted)
			funding.fence = nil

			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, "in_first", nil), s.ErrInvalid)
			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, "in_first", func(p *s.Purchase) error { p.NextRenewal = nil; return nil }), s.ErrConflict)
			require.ErrorIs(t, store.UpdateRenewal(ctx, scope, "in_missing", func(*s.Purchase) error { t.Fatal("unexpected edit"); return nil }), s.ErrConflict)

			permit, err := authority.Authorize(ctx, scope, "in_first")
			require.NoError(t, err)
			require.Equal(t, s.RenewalAuthorized, permit.Decision)
			replayed, err := authority.Authorize(ctx, scope, "in_first")
			require.NoError(t, err)
			require.True(t, permit.FirstSend)
			require.False(t, replayed.FirstSend)
			require.Equal(t, permit.RenewalQuote, replayed.RenewalQuote)

			// ApplyPaid rejects recurring orders cleanly (G7 stripesubs owns recurring periods).
			orig := s.Order{ID: "original", Scope: scope, Offer: offer}
			inv := s.Invoice{ID: "in_rec", OrderID: orig.ID, PaymentID: "pi_rec", Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: start, Start: start, End: end}
			require.ErrorIs(t, store.ApplyPaid(ctx, orig, inv, nil), s.ErrConflict)
		})
	}
}

func TestMalformedRenewalTermsPreservePaidPack(t *testing.T) {
	c := newStoreCase(t)
	row := fromPurchase(c.purchase)
	row.RenewalReference = (*dbo4qnastage.PurchaseRenewalReference)(&s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"})
	paid, err := toPurchase(c.purchase.Scope.SpaceID, c.purchase.ID, row)
	require.NoError(t, err)
	require.False(t, paid.ValidRenewalState())
	require.Equal(t, c.purchase.Offer, paid.Offer)
}

func TestPerOrderReadKeepsIndependentPacksAndRecurringOrdersInOneSpace(t *testing.T) {
	ctx := t.Context()
	at := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC)
	scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payer"}
	funding := &renewalFunding{orders: map[string]s.Order{}}
	db := sneatcoretesting.NewInMemoryTestDB()
	store, err := NewStore(db, funding, func() time.Time { return at })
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
			end := at.AddDate(0, 0, 28)
			channel := "UCaaaaaaaaaaaaaaaaaaaaaa"
			if plan == "monthly" {
				end = at.AddDate(1, 0, 0)
				channel = "UCbbbbbbbbbbbbbbbbbbbbbb"
			}
			var b s.Book
			require.NoError(t, b.ApplySettlement(s.Settlement{
				OrderID: o.ID, ID: inv.ID, PaymentID: inv.PaymentID, Scope: scope,
				Offer: offer, PaidAt: at, Start: at, End: end,
			}))
			b[0].RenewalReference = &s.RenewalReference{Platform: "youtube", ChannelID: channel}
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return writeOne(ctx, tx, b[0])
			}))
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
