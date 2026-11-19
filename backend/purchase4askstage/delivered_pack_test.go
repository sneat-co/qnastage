package purchase4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	d "github.com/sneat-co/askstage/backend/dal4askstage"
	b "github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDeliveredPackShowMatchesOriginal(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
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
			got, er = e.Store.ReadDeliveredPackShow(ctx, tx, ref, order)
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
	require.Equal(t, 1500, got.UnitCents)
	require.Equal(t, end, got.CompletedAt)
	require.Equal(t, e.lot.Settlement, got.Settlement)
	require.Equal(t, ref, got.Show)
	facts, err := e.lot.ReturnFacts(end)
	require.NoError(t, err)
	unused := s.Quote{Revision: facts.Revision, RefundCents: 5600, Remaining: 4}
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
	e.Store.funding = availabilityFunding{e.a, func(scope s.Scope, order, inv, pi string) error {
		require.Equal(t, original.Scope, scope)
		require.Equal(t, original.ID, order)
		require.Equal(t, e.lot.ID, inv)
		require.Equal(t, e.lot.PaymentID, pi)
		return s.ErrFundingRestricted
	}}
	_, err = read(original)
	require.ErrorIs(t, err, s.ErrFundingRestricted)
}
