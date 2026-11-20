package purchase4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/record"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

func TestRenewalWorkerRequiresCurrentPayerAcceptanceAndRecoversPartialInventory(t *testing.T) {
	ctx := t.Context()
	e := newPaymentSetup(t, "weekly")
	e.lot.RenewalReference = &s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
	e.save(t)
	now := e.lot.End.Add(-time.Minute)
	e.now = func() time.Time { return now }
	e.funding = &renewalFunding{}
	reader := &renewalReader{now: now, count: 1000}
	reviews, err := s.NewRenewals(e.Store, reader, e.now, 5*time.Minute)
	require.NoError(t, err)
	keys, err := s.NewQuoteKeys("k", map[string][]byte{"k": make([]byte, 32)})
	require.NoError(t, err)
	space := coretypes.SpaceID(e.lot.Scope.SpaceID)
	eligible := record.NewRecordWithData(purchaseKey(string(space), e.lot.ID), fromPurchase(e.lot))
	badKey := record.NewRecordWithData(purchaseKey("other", e.lot.ID), fromPurchase(e.lot))
	invalid := fromPurchase(e.lot)
	invalid.Units = -1
	badRow := record.NewRecordWithData(purchaseKey(string(space), e.lot.ID), invalid)
	inventory := &Store{db: closedInventoryReader{tx: corruptReadTx{rows: []record.Record{eligible, badKey, badRow}}}, now: e.now}
	type verifiedPayer struct{}
	bind := func(ctx context.Context, payer string) context.Context {
		return context.WithValue(ctx, verifiedPayer{}, payer)
	}
	var posted []s.RenewalSuccessor
	var failure error
	submit := func(ctx context.Context, next s.RenewalSuccessor) error {
		require.Equal(t, e.lot.Scope.PayerUserID, ctx.Value(verifiedPayer{}))
		posted = append(posted, next)
		return failure
	}
	makeWorker := func(spaces []coretypes.SpaceID) (*RenewalWorker, error) {
		return NewRenewalWorker(inventory, reviews, spaces, keys, "acct_test", 5*time.Minute, bind, submit)
	}
	_, err = makeWorker(nil)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = makeWorker([]coretypes.SpaceID{"bad/space"})
	require.ErrorIs(t, err, s.ErrInvalid)
	spaces := []coretypes.SpaceID{space, space}
	w, err := makeWorker(spaces)
	require.NoError(t, err)
	spaces[0] = "other"
	other := e.lot.Scope
	other.SpaceID = "other"
	_, err = w.Review(ctx, other, e.lot.ID)
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = w.Accept(ctx, other, e.lot.ID, "")
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	var notified []RenewalNotice
	deliveryErr := errors.New("inbox temporarily unavailable")
	w = w.WithPriceChangeNotice(func(ctx context.Context, scope s.Scope, quote s.RenewalQuote) error {
		require.Equal(t, scope.PayerUserID, ctx.Value(verifiedPayer{}))
		n, err := NewRenewalNotice(scope, quote)
		require.NoError(t, err)
		notified = append(notified, n)
		return deliveryErr
	})
	require.ErrorIs(t, w.Run(ctx), deliveryErr)
	deliveryErr = nil
	require.ErrorIs(t, w.Run(ctx), s.ErrInvalid)
	require.Len(t, notified, 2)
	require.Equal(t, notified[0], notified[1])
	require.Equal(t, e.lot.Scope.PayerUserID, notified[0].PayerID)
	require.Empty(t, posted)
	q, err := w.Review(ctx, e.lot.Scope, e.lot.ID)
	require.NoError(t, err)
	_, err = w.Accept(ctx, e.lot.Scope, e.lot.ID, q.Revision)
	require.NoError(t, err)
	failure = errors.New("financial service unavailable")
	err = w.Run(ctx)
	require.ErrorIs(t, err, failure)
	require.ErrorIs(t, err, s.ErrInvalid)
	require.Len(t, posted, 1)
	failure = nil
	require.ErrorIs(t, w.Run(ctx), s.ErrInvalid)
	require.Len(t, posted, 2)
	require.Equal(t, posted[0], posted[1])
	require.Len(t, notified, 2)
	_, err = keys.OpenRenewalReference("test", "acct_test", posted[1].Order, posted[1].Reference)
	require.NoError(t, err) // sealed for the TEST rail by default
	live := w.WithMode("live")
	require.ErrorIs(t, live.Run(ctx), s.ErrInvalid)
	require.Len(t, posted, 3)
	_, err = keys.OpenRenewalReference("live", "acct_test", posted[2].Order, posted[2].Reference)
	require.NoError(t, err) // a live rail's successor is sealed live
	_, err = keys.OpenRenewalReference("test", "acct_test", posted[2].Order, posted[2].Reference)
	require.Error(t, err)
	posted = posted[:2]
	// A fresh pending period at its original band follows the ordinary grant
	// path without asking the payer to approve the same price.
	e.save(t)
	reader.count = 20
	// The inventory window may be wider than the channel freshness required to
	// authorize a charge. An unchanged early review must stay quiet.
	now = e.lot.End.Add(-8 * time.Minute)
	reader.now = now
	w.window = 10 * time.Minute
	require.ErrorIs(t, w.Run(ctx), s.ErrInvalid)
	require.Len(t, posted, 2)
	require.Len(t, notified, 2)
	now = e.lot.End.Add(-time.Minute)
	reader.now = now
	require.ErrorIs(t, w.Run(ctx), s.ErrInvalid)
	require.Len(t, posted, 3)
	require.Len(t, notified, 2)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, w.Run(cancelled), context.Canceled)
	inventory.db = closedInventoryReader{tx: corruptReadTx{err: errRail}}
	require.ErrorIs(t, w.Run(ctx), errRail)
}
