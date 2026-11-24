package purchase4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
	"testing"
)

type bookingEvidence struct{ err error }

func (e bookingEvidence) AudienceTier(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) (string, error) {
	return "0", e.err
}
func (e bookingEvidence) Delivered(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (bool, error) {
	return true, e.err
}
func TestBookingAdapterBindsAndReleasesStoredPurchase(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	scope := c.purchase.Scope
	b := &bookings{c.Store, bookingEvidence{}}
	show := dal4qnastage.ShowRef{SpaceID: "spacealpha", ShowID: "showA"}
	caller := f.Caller{UserID: scope.PayerUserID}
	stored := &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStatePlanning}
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), stored)); e != nil {
			return e
		}
		return writeOne(ctx, tx, c.purchase)
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadForPublish(ctx, tx, show, caller, stored)
		if e != nil {
			return e
		}
		require.Equal(t, scope, book.Scope)
		require.Equal(t, "0", book.Tier)
		book.PurchaseID, e = book.Book.Reserve(scope, show.ShowID, "0", c.now(), c.now())
		if e != nil {
			return e
		}
		return b.SaveBooking(ctx, tx, show, book)
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadBooking(ctx, tx, show)
		if e != nil {
			return e
		}
		require.Equal(t, c.paid.ID, book.PurchaseID)
		require.Equal(t, []s.Use{{ShowID: show.ShowID}}, book.Book[0].Uses)
		if e = book.Book.Finish(scope, book.PurchaseID, show.ShowID, false); e != nil {
			return e
		}
		return b.SaveBooking(ctx, tx, show, book)
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadBooking(ctx, tx, show)
		if e != nil {
			return e
		}
		require.False(t, book.Released, "a planning show with missing use cannot claim terminal release")
		stored.PurchaseID = c.paid.ID
		stored.State = dbo4qnastage.ShowStateCancelled
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), stored))
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadBooking(ctx, tx, show)
		require.NoError(t, e)
		require.True(t, book.Released)
		require.Empty(t, book.Book[0].Uses)
		return nil
	}))
}
func TestBookingAndAdversePaymentBoundaries(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	scope := c.purchase.Scope
	b := &bookings{c.Store, bookingEvidence{}}
	show := dal4qnastage.ShowRef{SpaceID: "spacealpha", ShowID: "showA"}
	caller := f.Caller{UserID: scope.PayerUserID}
	stored := &dbo4qnastage.ShowDbo{}
	var absent *RecordedShowEvidence
	for _, source := range []ShowEvidence{nil, absent, RecordedShowEvidence{}, &RecordedShowEvidence{}} {
		_, err := c.ShowReservations(source)
		require.ErrorIs(t, err, s.ErrInvalid)
	}
	verified := RecordedShowEvidence{VerifyFinalMeasurement: func(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) error {
		return nil
	}}
	for _, source := range []ShowEvidence{verified, &verified} {
		_, err := c.ShowReservations(source)
		require.NoError(t, err)
	}
	_, err := b.ReadForPublish(ctx, nil, show, f.Caller{}, stored)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = b.ReadForPublish(ctx, nil, show, caller, &dbo4qnastage.ShowDbo{PurchaseID: "in_existing"})
	require.ErrorIs(t, err, s.ErrConflict)
	b.ShowEvidence = bookingEvidence{errFundingUnavailable}
	_, err = b.ReadForPublish(ctx, nil, show, caller, stored)
	require.ErrorIs(t, err, errFundingUnavailable)
	_, err = b.ReadBooking(ctx, nil, dal4qnastage.ShowRef{})
	require.ErrorIs(t, err, s.ErrInvalid)
	fault := corruptReadTx{err: errFundingUnavailable}
	_, err = b.ReadBooking(ctx, fault, show)
	require.ErrorIs(t, err, errFundingUnavailable)
	require.ErrorIs(t, b.SaveBooking(ctx, nil, show, f.Booking{}), s.ErrInvalid)
	wrong := f.Booking{PurchaseID: "in_wrong", Scope: scope, Book: s.Book{c.purchase}}
	require.ErrorIs(t, b.SaveBooking(ctx, nil, show, wrong), s.ErrConflict)
	wrong.PurchaseID = c.paid.ID
	require.ErrorIs(t, b.SaveBooking(ctx, fault, show, wrong), errFundingUnavailable)
	require.ErrorIs(t, c.RestrictTx(ctx, nil, s.Scope{}, "order", c.paid.ID, c.paid.PaymentID), s.ErrInvalid)
	require.ErrorIs(t, c.RestrictTx(ctx, fault, scope, c.paid.OrderID, c.paid.ID, c.paid.PaymentID), errFundingUnavailable)
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		// An adverse observation before settlement creates no entitlement here.
		if e := c.RestrictTx(ctx, tx, scope, c.paid.OrderID, c.paid.ID, c.paid.PaymentID); e != nil {
			return e
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), &dbo4qnastage.ShowDbo{PurchaseID: "in_missing"}))
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := b.ReadBooking(ctx, tx, show)
		require.ErrorIs(t, e, s.ErrConflict)
		return writeOne(ctx, tx, c.purchase)
	}))
	for _, tc := range []struct {
		scope          s.Scope
		order, payment string
	}{{s.Scope{SpaceID: scope.SpaceID, PayerUserID: "other"}, c.paid.OrderID, c.paid.PaymentID}, {scope, "different", c.paid.PaymentID}, {scope, c.paid.OrderID, "different"}} {
		e := c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return c.RestrictTx(ctx, tx, tc.scope, tc.order, c.paid.ID, tc.payment)
		})
		require.ErrorIs(t, e, s.ErrConflict)
	}
	before, e := c.Read(ctx, scope)
	require.NoError(t, e)
	require.False(t, before[0].Restricted)
	for range 2 {
		require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return c.RestrictTx(ctx, tx, scope, c.paid.OrderID, c.paid.ID, c.paid.PaymentID)
		}))
	}
	after, e := c.Read(ctx, scope)
	require.NoError(t, e)
	require.True(t, after[0].Restricted)
	require.Equal(t, before[0].PaymentID, after[0].PaymentID)
}
