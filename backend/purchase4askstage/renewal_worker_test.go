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
	reviews, err := s.NewRenewals(e.Store, &renewalReader{now: now, count: 1000}, e.now, 5*time.Minute)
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
	require.ErrorIs(t, w.Run(ctx), s.ErrInvalid)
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
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, w.Run(cancelled), context.Canceled)
	inventory.db = closedInventoryReader{tx: corruptReadTx{err: errRail}}
	require.ErrorIs(t, w.Run(ctx), errRail)
}
