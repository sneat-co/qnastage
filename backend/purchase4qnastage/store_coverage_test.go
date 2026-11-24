package purchase4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

var errFundingUnavailable = errors.New("funding authority unavailable")

type storeAuthority struct {
	FundingAuthority
	original              s.Order
	key                   string
	prepareErr, commitErr error
	stageGrant            func(context.Context, dal.ReadwriteTransaction) error
	noCommit              bool
	commits               int
}

func (a *storeAuthority) OpenOrder(_ context.Context, scope s.Scope, key string, offer s.Offer) (s.Order, error) {
	if scope != a.original.Scope || offer != a.original.Offer {
		return s.Order{}, s.ErrConflict
	}
	a.key = key
	return a.original, nil
}
func (a *storeAuthority) Order(_ context.Context, id string) (s.Order, error) {
	if id != a.original.ID {
		return s.Order{}, s.ErrConflict
	}
	return a.original, nil
}
func (a *storeAuthority) PrepareGrant(ctx context.Context, tx dal.ReadwriteTransaction, o s.Order, i s.Invoice) (func() error, error) {
	if a.prepareErr != nil || a.noCommit {
		return nil, a.prepareErr
	}
	if o != a.original || i.OrderID != o.ID {
		return nil, s.ErrInvalid
	}
	return func() error {
		a.commits++
		if a.stageGrant != nil {
			return a.stageGrant(ctx, tx)
		}
		return a.commitErr
	}, nil
}

type storeCase struct {
	*Store
	auth     *storeAuthority
	paid     s.Invoice
	purchase s.Purchase
}

func TestOpenOrderRejectsInvalidScopeBeforeFunding(t *testing.T) {
	for name, scope := range map[string]s.Scope{
		"noncanonical space": {SpaceID: "space-alpha", PayerUserID: "payerA"},
		"missing payer":      {SpaceID: "spacealpha"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newStoreCase(t)
			c.auth.original.Scope = scope
			order, err := c.OpenOrder(t.Context(), scope, "retry-A", c.auth.original.Offer)
			require.Empty(t, c.auth.key, "invalid checkout reached the funding authority")
			require.ErrorIs(t, err, s.ErrInvalid)
			require.Equal(t, s.Order{}, order)
		})
	}
}

func newStoreCase(t *testing.T) *storeCase {
	t.Helper()
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	scope := s.Scope{SpaceID: "spacealpha", PayerUserID: "payerA"}
	offer, err := s.SelectOffer("pack5", "0")
	require.NoError(t, err)
	a := &storeAuthority{original: s.Order{ID: "orderA", Scope: scope, Offer: offer}}
	store, err := NewStore(sneatcoretesting.NewInMemoryTestDB(), a, func() time.Time { return at })
	require.NoError(t, err)
	paid := s.Invoice{ID: "in_first", PaymentID: "pi_first", OrderID: a.original.ID, Currency: "EUR", AmountCents: offer.PaidCents, PaidAt: at}
	var b s.Book
	require.NoError(t, b.ApplySettlement(s.Settlement{ID: paid.ID, OrderID: paid.OrderID, PaymentID: paid.PaymentID, Offer: offer, Scope: scope, PaidAt: at, Start: at, End: at.AddDate(1, 0, 0)}))
	return &storeCase{store, a, paid, b[0]}
}
func TestStoreSettlementDelegationReplayAndScope(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	o := c.auth.original
	_, err := NewStore(c.db, nil, c.now)
	require.ErrorIs(t, err, s.ErrInvalid)
	got, err := c.OpenOrder(ctx, o.Scope, "retry-A", o.Offer)
	require.NoError(t, err)
	require.Equal(t, o, got)
	require.Equal(t, "retry-A", c.auth.key)
	got, err = c.Order(ctx, o.ID)
	require.NoError(t, err)
	require.Equal(t, o, got)
	_, err = c.Order(ctx, "missing")
	require.ErrorIs(t, err, s.ErrConflict)
	require.NoError(t, c.ApplyPaid(ctx, o, c.paid, func(b *s.Book) error { require.Empty(t, *b); *b = append(*b, c.purchase); return nil }))
	require.NoError(t, c.ApplyPaid(ctx, o, c.paid, func(b *s.Book) error { require.Len(t, *b, 1); return nil }))
	book, err := c.Read(ctx, o.Scope)
	require.NoError(t, err)
	require.Len(t, book, 1)
	require.Equal(t, c.purchase.ID, book[0].ID)
	require.Equal(t, 2, c.auth.commits)
	for _, scope := range []s.Scope{{SpaceID: o.Scope.SpaceID, PayerUserID: "other"}, {SpaceID: "spacebeta", PayerUserID: o.Scope.PayerUserID}} {
		b, e := c.Read(ctx, scope)
		require.NoError(t, e)
		require.Empty(t, b)
	}
	err = c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		for _, tc := range []struct {
			scope s.Scope
			id    string
			want  error
		}{{o.Scope, "missing", s.ErrConflict}, {o.Scope, "__reserved__", s.ErrInvalid}, {s.Scope{}, "in_first", s.ErrInvalid}, {s.Scope{SpaceID: o.Scope.SpaceID, PayerUserID: "other"}, c.paid.ID, s.ErrConflict}} {
			_, e := readScoped(ctx, tx, tc.scope, tc.id)
			require.ErrorIs(t, e, tc.want)
		}
		p, e := readScoped(ctx, tx, o.Scope, c.paid.ID)
		require.NoError(t, e)
		require.Equal(t, c.purchase.ID, p.ID)
		return nil
	})
	require.NoError(t, err)
}
func TestStoreRejectedOrFailedSettlementLeavesBookUntouched(t *testing.T) {
	for _, step := range []string{"weak scope", "preflight", "missing commit", "domain error", "two grants", "wrong binding", "commit error", "malformed original"} {
		t.Run(step, func(t *testing.T) {
			c := newStoreCase(t)
			o := c.auth.original
			want := s.ErrConflict
			callback := func(b *s.Book) error { *b = append(*b, c.purchase); return nil }
			switch step {
			case "weak scope":
				o.Scope.PayerUserID = ""
				want = s.ErrInvalid
			case "preflight":
				c.auth.prepareErr = errFundingUnavailable
				want = errFundingUnavailable
			case "missing commit":
				c.auth.noCommit = true
			case "domain error":
				callback = func(*s.Book) error { return errFundingUnavailable }
				want = errFundingUnavailable
			case "two grants":
				callback = func(b *s.Book) error { *b = append(*b, c.purchase, c.purchase); return nil }
			case "wrong binding":
				c.purchase.PaymentID = "pi_other"
			case "commit error":
				c.auth.commitErr = errFundingUnavailable
				want = errFundingUnavailable
			case "malformed original":
				r := fromPurchase(c.purchase)
				r.Revision = 0
				require.NoError(t, c.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Set(ctx, record.NewRecordWithData(purchaseKey(o.Scope.SpaceID, "in_prior"), r))
				}))
				want = s.ErrInvalid
			}
			err := c.ApplyPaid(t.Context(), o, c.paid, callback)
			require.ErrorIs(t, err, want)
			var row dbo4qnastage.PurchaseDbo
			require.True(t, record.IsNotFound(c.db.Get(t.Context(), record.NewRecordWithData(purchaseKey(c.auth.original.Scope.SpaceID, c.paid.ID), &row))))
		})
	}
}

func TestSettlementInsertCollisionRollsBackFunding(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	original := c.purchase
	original.OrderID = "orderOther"
	original.PaymentID = "pi_other"
	original.Scope.PayerUserID = "payerOther"
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return writeOne(ctx, tx, original)
	}))

	fundingKey := record.NewKeyWithID("testFunding", c.paid.PaymentID)
	c.auth.stageGrant = func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		err := tx.Set(ctx, record.NewRecordWithData(fundingKey, &testFundingState{}))
		require.NoError(t, err)
		return err
	}
	err := c.ApplyPaid(ctx, c.auth.original, c.paid, func(book *s.Book) error {
		require.Empty(t, *book)
		*book = append(*book, c.purchase)
		return nil
	})
	require.Error(t, err)
	require.Equal(t, 1, c.auth.commits)
	require.True(t, record.IsNotFound(c.db.Get(ctx, record.NewRecordWithData(fundingKey, &testFundingState{}))))
	require.NoError(t, c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		survivor, err := readScoped(ctx, tx, original.Scope, original.ID)
		require.NoError(t, err)
		require.Equal(t, original, survivor)
		return nil
	}))
}

type corruptReadTx struct {
	dal.ReadwriteTransaction
	rows []record.Record
	err  error
}

func (tx corruptReadTx) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	if tx.err != nil {
		return nil, tx.err
	}
	return dal.NewRecordsReader(tx.rows), nil
}
func (tx corruptReadTx) Get(context.Context, record.Record) error { return tx.err }
func (tx corruptReadTx) Set(context.Context, record.Record) error { return tx.err }

func TestStoreRejectsInvalidQueryResults(t *testing.T) {
	c := newStoreCase(t)
	scope := c.auth.original.Scope
	r := fromPurchase(c.purchase)
	foreign := *r
	foreign.PayerUserID = "payerB"
	for _, tc := range []struct {
		name  string
		scope s.Scope
		tx    corruptReadTx
		want  error
	}{
		{"invalid scope", s.Scope{}, corruptReadTx{}, s.ErrInvalid},
		{"query unavailable", scope, corruptReadTx{err: errFundingUnavailable}, errFundingUnavailable},
		{"numeric key", scope, corruptReadTx{rows: []record.Record{record.NewRecordWithData(record.NewKeyWithID("purchases", int64(42)), r)}}, s.ErrInvalid},
		{"invalid record", scope, corruptReadTx{rows: []record.Record{record.NewRecordWithData(purchaseKey(scope.SpaceID, "in_bad"), &dbo4qnastage.PurchaseDbo{})}}, s.ErrInvalid},
		{"foreign payer", scope, corruptReadTx{rows: []record.Record{record.NewRecordWithData(purchaseKey(scope.SpaceID, c.purchase.ID), &foreign)}}, s.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, e := readList(t.Context(), tc.tx, tc.scope, "payerUserID", tc.scope.PayerUserID)
			require.ErrorIs(t, e, tc.want)
			require.Empty(t, b)
		})
	}
	_, err := readOne(t.Context(), corruptReadTx{err: errFundingUnavailable}, scope.SpaceID, c.paid.ID)
	require.ErrorIs(t, err, errFundingUnavailable)
}
