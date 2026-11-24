package purchase4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	d "github.com/sneat-co/qnastage/backend/dal4qnastage"
	b "github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDeliveredShowMatchesOriginal(t *testing.T) {
	for _, tc := range []struct {
		plan        string
		unit        int
		unusedTotal int64
	}{
		{"pack5", 1500, 5600}, {"pack10", 1100, 9100}, {"weekly", 900, 1700}, {"monthly", 800, 7700},
	} {
		t.Run(tc.plan, func(t *testing.T) { checkDeliveredShow(t, tc.plan, tc.unit, tc.unusedTotal) })
	}
}

func checkDeliveredShow(t *testing.T, plan string, unit int, unusedTotal int64) {
	t.Helper()
	e := newPaymentSetup(t, plan)
	reader := e.ReadDeliveredPackShow
	wrongReader := e.ReadDeliveredSubscriptionShow
	if e.lot.Offer.Recurring() {
		reader, wrongReader = wrongReader, reader
	}
	ref := d.ShowRef{SpaceID: coretypes.SpaceID(e.lot.Scope.SpaceID), ShowID: "unit"}
	original := e.a.order
	end := e.lot.PaidAt.Add(time.Hour)
	row := b.ShowDbo{Kind: b.ShowKind, State: b.ShowStateEnded, PurchaseID: e.lot.ID, CreatedBy: "draft-planner", EndedAt: &end, Level: &b.ShowLevel{Kind: b.LevelVideo}}
	saveShow := func() {
		require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(d.NewShowKey(ref), &row))
		}))
	}
	read := func(order s.Order) (got DeliveredPackShow, err error) {
		err = e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			var er error
			got, er = reader(ctx, tx, ref, order)
			return er
		})
		return
	}
	_, err := read(original)
	require.Error(t, err)
	row.State = b.ShowStateLive
	saveShow()
	_, err = read(original)
	require.ErrorIs(t, err, s.ErrConflict)
	row.State = b.ShowStateEnded
	row.PurchaseID = "missing"
	saveShow()
	_, err = read(original)
	require.Error(t, err)
	row.PurchaseID = e.lot.ID
	saveShow()
	_, err = read(original)
	require.Error(t, err)
	e.lot.Uses = []s.Use{{ShowID: "unit", Delivered: false}}
	e.save(t)
	_, err = read(original)
	require.Error(t, err)
	e.lot.Uses[0].Delivered = true
	e.save(t)
	got, err := read(original)
	require.NoError(t, err)
	require.Equal(t, unit, got.UnitCents)
	if !e.lot.Offer.Recurring() {
		// A discounted pack's delivered unit is what was paid per show.
		e.lot.DiscountCents, e.lot.DiscountCode = 1000, "ABCDEFGH"
		e.save(t)
		discounted, err := read(original)
		require.NoError(t, err)
		require.Equal(t, (e.lot.Offer.PaidCents-1000)/e.lot.Offer.Units, discounted.UnitCents)
		e.lot.DiscountCents, e.lot.DiscountCode = 0, ""
		e.save(t)
	}
	require.ErrorIs(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := wrongReader(ctx, tx, ref, original)
		return err
	}), s.ErrConflict)
	require.Equal(t, end, got.CompletedAt)
	require.Equal(t, e.lot.Settlement, got.Settlement)
	require.Equal(t, ref, got.Show)
	facts, err := e.lot.ReturnFacts(end)
	require.NoError(t, err)
	// The Paymentus return quote deducts one original single-show price for the delivered show.
	unused := s.Quote{Revision: facts.Revision, RefundCents: unusedTotal, Remaining: int64(original.Offer.Units - 1)}
	require.NoError(t, e.lot.PrepareReturn(unused, end))
	require.NoError(t, e.lot.ApplyReturn(unused, end))
	e.save(t)
	replay, err := read(original)
	require.NoError(t, err)
	require.Equal(t, got, replay)
	for _, change := range []func(*s.Order){
		func(o *s.Order) { o.ID = "other" },
		func(o *s.Order) { o.Scope.PayerUserID = "different" },
		func(o *s.Order) { o.Scope.SpaceID = "different" },
		func(o *s.Order) { o.Offer.PaidCents++ },
	} {
		q := original
		change(&q)
		_, err = read(q)
		require.Error(t, err)
	}
	drafter := original
	drafter.Scope.PayerUserID = row.CreatedBy
	_, err = read(drafter)
	require.Error(t, err)
	e.lot.Restricted = true
	e.save(t)
	_, err = read(original)
	require.Error(t, err)
	e.lot.Restricted = false
	e.lot.Offer.PaidCents++
	e.save(t)
	changed := original
	changed.Offer = e.lot.Offer
	_, err = read(changed)
	require.Error(t, err)
	e.lot.Offer = original.Offer
	e.save(t)
	e.funding = availabilityFunding{e.a, func(scope s.Scope, order, inv, pi string) error {
		require.Equal(t, original.Scope, scope)
		require.Equal(t, original.ID, order)
		require.Equal(t, e.lot.ID, inv)
		require.Equal(t, e.lot.PaymentID, pi)
		return s.ErrFundingRestricted
	}}
	_, err = read(original)
	require.ErrorIs(t, err, s.ErrFundingRestricted)
}

func TestSubscriptionShowBookedBeforeExpiryCanFinishAfterIt(t *testing.T) {
	e := newPaymentSetup(t, "weekly")
	scope := e.lot.Scope
	book := s.Book{e.lot}
	booking := e.lot.End.Add(-time.Minute)
	_, err := book.Reserve(scope, "too-late", "0", booking, e.lot.End)
	require.ErrorIs(t, err, s.ErrConflict)
	purchaseID, err := book.Reserve(scope, "last-show", "0", booking, booking)
	require.NoError(t, err)
	require.NoError(t, book.Finish(scope, purchaseID, "last-show", true))
	e.lot = book[0]
	e.save(t)
	show := d.ShowRef{SpaceID: coretypes.SpaceID(scope.SpaceID), ShowID: "last-show"}
	ended := e.lot.End.Add(12 * time.Minute)
	row := b.ShowDbo{Kind: b.ShowKind, State: b.ShowStateEnded, PurchaseID: purchaseID, EndedAt: &ended, Level: &b.ShowLevel{Kind: b.LevelVideo}}
	ctx := t.Context()
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(d.NewShowKey(show), &row))
	}))
	require.NoError(t, e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		got, err := e.ReadDeliveredSubscriptionShow(ctx, tx, show, e.a.order)
		require.NoError(t, err)
		require.Equal(t, 900, got.UnitCents)
		require.Equal(t, ended, got.CompletedAt)
		return nil
	}))
}
