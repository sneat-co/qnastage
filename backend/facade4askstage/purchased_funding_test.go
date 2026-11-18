package facade4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
	"testing"
)

type fundingGuardStore struct {
	*reservationStore
	frozen showpurchase.Purchase
	err    error
}

func (s *fundingGuardStore) CheckShowFunding(_ context.Context, _ dal.ReadTransaction, p showpurchase.Purchase) error {
	s.frozen = p
	return s.err
}
func TestFundingFenceControlsReservationAndStartButAllowsCleanup(t *testing.T) {
	v := newPaidPlan(t)
	ctx := t.Context()
	guard := &fundingGuardStore{reservationStore: v.store, err: showpurchase.ErrConflict}
	r, err := NewShowReservations(v.db, guard)
	require.NoError(t, err)
	reserve := func() error {
		return v.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return r.Reserve(ctx, tx, v.show, organiser, &dbo4askstage.ShowDbo{}, v.clock.now(), v.clock.now())
		})
	}
	require.ErrorIs(t, reserve(), showpurchase.ErrConflict)
	require.Equal(t, "payment", guard.frozen.PaymentID)
	require.Equal(t, "purchase", guard.frozen.ID)
	require.Empty(t, v.booking().Book[0].Uses)
	guard.err = nil
	require.NoError(t, reserve())
	guard.err = showpurchase.ErrConflict
	require.NoError(t, v.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		require.ErrorIs(t, r.CheckReserved(ctx, tx, v.show, v.clock.now()), showpurchase.ErrConflict)
		return r.CheckForCleanup(ctx, tx, v.show)
	}))
}

type auditedPackFunding struct{ *reservationStore }

func (a auditedPackFunding) CheckShowFunding(_ context.Context, _ dal.ReadTransaction, p showpurchase.Purchase) error {
	if p.ID == "purchase" {
		return showpurchase.ErrFundingRestricted
	}
	return nil
}
func TestIndependentPackStillFundsBooking(t *testing.T) {
	v := newPaidPlan(t)
	b := v.booking()
	second := b.Book[0].Settlement
	second.ID, second.PaymentID, second.OrderID = "second", "secondpayment", "secondorder"
	require.NoError(t, b.Book.ApplySettlement(second))
	v.setRecord(reservationKey(v.show), b)
	r, err := NewShowReservations(v.db, auditedPackFunding{v.store})
	require.NoError(t, err)
	err = v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return r.Reserve(ctx, tx, v.show, organiser, &dbo4askstage.ShowDbo{}, v.clock.now(), v.clock.now())
	})
	require.NoError(t, err, "unbound show can use the independent funded pack")
	require.Equal(t, "second", v.booking().PurchaseID)
}
