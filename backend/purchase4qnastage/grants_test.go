package purchase4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

var errGrantBoom = errors.New("boom")

func testGrant(code string, at time.Time, target dbo4qnastage.FreeShowTarget) *dbo4qnastage.FreeShowGrantDbo {
	return &dbo4qnastage.FreeShowGrantDbo{
		CodeID: code, GrantedByUserID: "u-admin", ClaimantUserID: "payerA", Target: target, Units: 2, Band: "2",
		Uses: []dbo4qnastage.PurchaseUse{}, Revision: 1, ClaimedAt: at, PeriodEnd: at.Add(dbo4qnastage.FreeShowGrantPeriod),
	}
}

var (
	emailTarget = dbo4qnastage.FreeShowTarget{Kind: "email", Email: "payer@example.com"}
	bobChannel  = dbo4qnastage.FreeShowTarget{Kind: "youtube", Platform: "youtube", ChannelID: "UCbob"}
)

func TestGrantsFundShowsLikeAPack(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	scope := c.purchase.Scope
	b := &bookings{c.Store, bookingEvidence{}}
	show := dal4qnastage.ShowRef{SpaceID: "spacealpha", ShowID: "showA"}
	caller := f.Caller{UserID: scope.PayerUserID}
	stored := &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStatePlanning}
	other := testGrant("FREECODE22", c.now(), bobChannel) // a channel grant for another channel
	other.ClaimantUserID = "payerA"
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), stored)); e != nil {
			return e
		}
		if e := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewFreeShowGrantKey("spacealpha", "FREECODE33"), testGrant("FREECODE33", c.now(), emailTarget))); e != nil {
			return e
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewFreeShowGrantKey("spacealpha", "FREECODE22"), other))
	}))
	// The show has no channel: only the email grant can fund it.
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadForPublish(ctx, tx, show, caller, stored)
		require.NoError(t, e)
		require.Len(t, book.Book, 1)
		require.Equal(t, "fsg_FREECODE33", book.Book[0].ID)
		require.Equal(t, s.Offer{Plan: GrantPlan, Tier: "2", Units: 2}, book.Book[0].Offer)
		book.PurchaseID, e = book.Book.Reserve(scope, show.ShowID, "0", c.now(), c.now())
		require.NoError(t, e)
		require.NoError(t, b.CheckShowFunding(ctx, tx, book.Book[0]), "a grant has no payment to check")
		return b.SaveBooking(ctx, tx, show, book)
	}))
	var g dbo4qnastage.FreeShowGrantDbo
	require.NoError(t, c.db.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFreeShowGrantKey("spacealpha", "FREECODE33"), &g)))
	require.Equal(t, []dbo4qnastage.PurchaseUse{{ShowID: "showA"}}, g.Uses)
	require.Equal(t, int64(2), g.Revision)
	require.Equal(t, "u-admin", g.GrantedByUserID, "a field update keeps the rest")

	// Released like a pack.
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadBooking(ctx, tx, show)
		require.NoError(t, e)
		require.Equal(t, "fsg_FREECODE33", book.PurchaseID)
		require.NoError(t, book.Book.Finish(scope, book.PurchaseID, show.ShowID, false))
		return b.SaveBooking(ctx, tx, show, book)
	}))

	// A show on the grant's channel can draw on the channel grant too.
	stored.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: "UCbob"}
	stored.PurchaseID = ""
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadForPublish(ctx, tx, show, caller, stored)
		require.NoError(t, e)
		require.Len(t, book.Book, 2)
		return nil
	}))
	// Another channel: no.
	stored.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: "UCother"}
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		book, e := b.ReadForPublish(ctx, tx, show, caller, stored)
		require.NoError(t, e)
		require.Len(t, book.Book, 1)
		return nil
	}))
}

type grantFaultTx struct {
	dal.ReadwriteTransaction
	getErr, queryErr error
}

func (t grantFaultTx) Get(ctx context.Context, r record.Record) error {
	if t.getErr != nil {
		return t.getErr
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}

func (t grantFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.queryErr != nil {
		return nil, t.queryErr
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

func TestGrantBodyMustMatchItsKey(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	g := testGrant("FREECODE55", c.now(), emailTarget) // stored under another code
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFreeShowGrantKey("spacealpha", "FREECODE66"), g))
	}))
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := readGrant(ctx, tx, "spacealpha", "fsg_FREECODE66")
		require.ErrorIs(t, e, s.ErrInvalid)
		_, e = readGrants(ctx, tx, s.Scope{SpaceID: "spacealpha", PayerUserID: "payerA"}, nil)
		require.ErrorIs(t, e, s.ErrInvalid)
		return nil
	}))
}

func TestGrantReadsAndWritesRefuse(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	require.True(t, IsGrantID("fsg_X"))
	require.False(t, IsGrantID("in_x"))
	// Stored invalid (units 0); a map skips the write-time Validate.
	bad := map[string]any{"codeID": "FREECODE44", "grantedByUserID": "u-admin", "claimantUserID": "payerA",
		"target": map[string]any{"kind": "email", "email": "payer@example.com"}, "units": 0, "band": "2",
		"uses": []any{}, "revision": 1, "claimedAt": c.now(), "periodEnd": c.now().Add(time.Hour)}
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFreeShowGrantKey("spacealpha", "FREECODE44"), bad))
	}))
	scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payerA"}
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := readGrant(ctx, tx, "spacealpha", "fsg_bad id")
		require.ErrorIs(t, e, s.ErrInvalid)
		_, e = readGrant(ctx, tx, "Not A Space", "fsg_X")
		require.ErrorIs(t, e, s.ErrInvalid)
		_, e = readGrant(ctx, tx, "spacealpha", "fsg_MISSING")
		require.ErrorIs(t, e, s.ErrConflict)
		_, e = readGrant(ctx, grantFaultTx{ReadwriteTransaction: tx, getErr: errGrantBoom}, "spacealpha", "fsg_X")
		require.ErrorIs(t, e, errGrantBoom)
		_, e = readGrant(ctx, tx, "spacealpha", "fsg_FREECODE44")
		require.ErrorIs(t, e, s.ErrInvalid, "an invalid stored grant")
		_, e = readGrants(ctx, tx, scope, nil)
		require.ErrorIs(t, e, s.ErrInvalid)
		_, e = readGrants(ctx, grantFaultTx{ReadwriteTransaction: tx, queryErr: errGrantBoom}, scope, nil)
		require.ErrorIs(t, e, errGrantBoom)
		p := s.Purchase{Settlement: s.Settlement{ID: "fsg_FREECODE44", Scope: scope, Offer: s.Offer{Units: 1}}, Revision: 1,
			Uses: []s.Use{{ShowID: "a"}, {ShowID: "b"}}}
		require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, "more uses than units")
		p.Uses, p.Revision = nil, 0
		require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, "no revision")
		p.Revision, p.Offer.Units = 1, 2
		for name, uses := range map[string][]s.Use{"empty show": {{}}, "twice": {{ShowID: "a"}, {ShowID: "a"}}} {
			p.Uses = uses
			require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, name)
		}
		p.Uses = nil
		for _, id := range []string{"in_x", "fsg_bad id"} {
			p.ID = id
			require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, id)
		}
		p.ID, p.Scope.SpaceID = "fsg_FREECODE44", "Not A Space"
		require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, "bad Space")
		p.Scope.SpaceID = "spacealpha"
		for _, units := range []int{0, 6} {
			p.Offer.Units = units
			require.ErrorIs(t, writeGrant(ctx, tx, p), s.ErrInvalid, units)
		}
		return nil
	}))
	// The publish read fails on the grants.
	b := &bookings{c.Store, bookingEvidence{}}
	show := dal4qnastage.ShowRef{SpaceID: "spacealpha", ShowID: "showB"}
	err := c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := b.ReadForPublish(ctx, tx, show, f.Caller{UserID: "payerA"}, &dbo4qnastage.ShowDbo{})
		return e
	})
	require.ErrorIs(t, err, s.ErrInvalid)
	err = c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := b.ReadForPublish(ctx, grantFaultTx{ReadwriteTransaction: tx, queryErr: errGrantBoom}, show, f.Caller{UserID: "payerA"}, &dbo4qnastage.ShowDbo{})
		return e
	})
	require.ErrorIs(t, err, errGrantBoom, "the purchases read fails first")
}
