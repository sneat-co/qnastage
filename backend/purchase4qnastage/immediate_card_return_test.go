package purchase4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestImmediateReturnUsesOriginalPurchaseAndTransaction(t *testing.T) {
	for _, tc := range []struct {
		plan   string
		used   int
		amount int64
	}{{"pack5", 3, 1800}, {"weekly", 1, 1700}, {"monthly", 3, 3900}} {
		t.Run(tc.plan, func(t *testing.T) {
			e := newPaymentSetup(t, tc.plan)
			for i := range tc.used {
				e.lot.Uses = append(e.lot.Uses, s.Use{ShowID: []string{"one", "two", "three"}[i], Delivered: true})
			}
			e.save(t)
			ref := productRef(e.lot.Scope, e.lot.ID)
			load := func() (snap p.PurchaseReturnSnapshot, err error) {
				err = e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
					snap, err = e.LoadImmediateCardReturn(ctx, tx, ref)
					return err
				})
				return
			}
			if e.lot.Offer.Recurring() {
				require.ErrorIs(t, e.VerifyImmediateCardReturn(t.Context(), ref), s.ErrConflict)
				_, err := load()
				require.ErrorIs(t, err, s.ErrConflict)
				require.NoError(t, e.StopOrder(t.Context(), e.lot.Scope, e.lot.OrderID))
			}
			require.NoError(t, e.VerifyImmediateCardReturn(t.Context(), ref))
			require.Equal(t, e.lot.ID, e.a.verified.InvoiceID)
			snap, err := load()
			require.NoError(t, err)
			q, err := p.QuotePurchaseReturn(ref, snap.Terms)
			require.NoError(t, err)
			require.Equal(t, tc.amount, q.AmountMinor)
			require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				_, err := e.LoadImmediateCardReturn(ctx, tx, ref)
				if err != nil {
					return err
				}
				return e.ClosePurchaseReturn(ctx, tx, q)
			}))
			snap, err = load()
			require.NoError(t, err)
			require.Equal(t, &q, snap.ClosedBy)
			e.a.verifyErr = errRail
			require.NoError(t, e.VerifyImmediateCardReturn(t.Context(), ref)) // original receipt is available for idempotent recovery
		})
	}
}

func TestImmediateReturnRequiresPayerFundingAndNoPendingSeparateReturn(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	valid := productRef(e.lot.Scope, e.lot.ID)
	verify := func(ref p.PurchaseReturnRef, target error) {
		t.Helper()
		require.ErrorIs(t, e.VerifyImmediateCardReturn(t.Context(), ref), target)
		err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			_, err := e.LoadImmediateCardReturn(ctx, tx, ref)
			return err
		})
		require.ErrorIs(t, err, target)
	}
	ref := valid
	ref.ProductID = "different"
	verify(ref, s.ErrInvalid)
	ref = valid
	ref.PayerUserID = "different"
	verify(ref, s.ErrConflict)
	ref = valid
	ref.PurchaseID = "invalid/id"
	verify(ref, s.ErrInvalid)
	e.a.check = func(context.Context) error { return errRail }
	verify(valid, errRail)
	e.a.check = nil
	e.lot.Restricted = true
	e.save(t)
	verify(valid, s.ErrConflict)
	e.lot.Restricted = false
	e.save(t)
	e.a.verifyErr = errRail
	require.ErrorIs(t, e.VerifyImmediateCardReturn(t.Context(), valid), errRail)
	e.a.verifyErr = nil
	// Reserved shows have no immediately redeemable return quote.
	e.lot.Uses = []s.Use{{ShowID: "open"}}
	e.save(t)
	err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		snap, err := e.LoadImmediateCardReturn(ctx, tx, valid)
		if err != nil {
			return err
		}
		_, err = p.QuotePurchaseReturn(valid, snap.Terms)
		return err
	})
	require.ErrorIs(t, err, p.ErrPurchaseReturnReserved)
	e.lot.Uses = nil
	e.save(t)
	q, err := e.Quote(t.Context(), e.lot.Scope, e.lot.ID)
	require.NoError(t, err)
	_, err = e.Prepare(t.Context(), e.lot.Scope, e.lot.ID, q.Revision)
	require.NoError(t, err)
	verify(valid, s.ErrConflict)
	e.lot.Pending = nil
	e.save(t)
	e.now = func() time.Time { return e.lot.End }
	err = e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := e.LoadImmediateCardReturn(ctx, tx, valid)
		return err
	})
	require.ErrorIs(t, err, s.ErrConflict)
}

func TestClosedCardReturnsUsesSingleSpaceAndOriginalPayerReceipt(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	scope := e.lot.Scope
	got, err := e.ClosedCardReturns(t.Context(), "bad/space")
	require.ErrorIs(t, err, s.ErrInvalid)
	require.Empty(t, got)
	got, err = e.ClosedCardReturns(t.Context(), scope.SpaceID)
	require.NoError(t, err)
	require.Empty(t, got)
	q, err := e.Quote(t.Context(), scope, e.lot.ID)
	require.NoError(t, err)
	_, err = e.Confirm(t.Context(), scope, e.lot.ID, "separate-wallet-return", q.Revision)
	require.NoError(t, err)
	e.lot.ID = "still_open"
	e.save(t)
	got, err = e.ClosedCardReturns(t.Context(), scope.SpaceID)
	require.NoError(t, err)
	require.Equal(t, []p.PurchaseReturnQuote{paymentQuote(productRef(scope, "in_1"), q)}, got)
	got, err = e.ClosedCardReturns(t.Context(), "otherspace")
	require.NoError(t, err)
	require.Empty(t, got)
	e.lot.Closed = true
	e.lot.Receipt = &s.Quote{Revision: "1", RefundCents: 0, Remaining: 5}
	e.save(t)
	got, err = e.ClosedCardReturns(t.Context(), scope.SpaceID)
	require.ErrorIs(t, err, s.ErrInvalid)
	require.Equal(t, []p.PurchaseReturnQuote{paymentQuote(productRef(scope, "in_1"), q)}, got)
}

type closedInventoryReader struct {
	dal.DB
	tx corruptReadTx
}

func (db closedInventoryReader) RunReadonlyTransaction(ctx context.Context, read dal.ROTxWorker, _ ...dal.TransactionOption) error {
	return read(ctx, db.tx)
}

func TestClosedReceiptInventoryValidatesStoredEvidence(t *testing.T) {
	e := newPaymentSetup(t, "weekly")
	lot := e.lot
	q, err := e.Quote(t.Context(), lot.Scope, lot.ID)
	require.NoError(t, err)
	lot.StoppedAt = &lot.Start
	lot.Closed = true
	lot.Receipt = &q
	lot.Revision++
	rec := func(space string, r *dbo4qnastage.PurchaseDbo) record.Record {
		return record.NewRecordWithData(purchaseKey(space, lot.ID), r)
	}
	valid := fromPurchase(lot)
	open := fromPurchase(e.lot)
	bad := fromPurchase(lot)
	bad.Units = -1
	badReceipt := fromPurchase(lot)
	badReceipt.ReturnReceipt.RefundCents++
	for _, rows := range [][]record.Record{{rec(lot.Scope.SpaceID, badReceipt), rec(lot.Scope.SpaceID, valid)}, {rec(lot.Scope.SpaceID, valid), rec(lot.Scope.SpaceID, badReceipt)}} {
		store := Store{db: closedInventoryReader{tx: corruptReadTx{rows: rows}}}
		qs, e := store.ClosedCardReturns(t.Context(), lot.Scope.SpaceID)
		require.ErrorIs(t, e, s.ErrInvalid)
		require.Equal(t, []p.PurchaseReturnQuote{paymentQuote(productRef(lot.Scope, lot.ID), q)}, qs)
	}
	for _, tc := range []struct {
		name          string
		rows          []record.Record
		failure, want error
	}{
		{"read unavailable", nil, errRail, errRail},
		{"different Space", []record.Record{rec("otherspace", valid)}, nil, s.ErrInvalid},
		{"corrupted counts", []record.Record{rec(lot.Scope.SpaceID, bad)}, nil, s.ErrInvalid},
		{"open row returned", []record.Record{rec(lot.Scope.SpaceID, open)}, nil, s.ErrInvalid},
		{"wrong money", []record.Record{rec(lot.Scope.SpaceID, badReceipt)}, nil, s.ErrInvalid},
		{"actual stopped paid period", []record.Record{rec(lot.Scope.SpaceID, valid)}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := Store{db: closedInventoryReader{tx: corruptReadTx{err: tc.failure, rows: tc.rows}}}
			receipts, err := store.ClosedCardReturns(t.Context(), lot.Scope.SpaceID)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				require.Empty(t, receipts)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []p.PurchaseReturnQuote{paymentQuote(productRef(lot.Scope, lot.ID), q)}, receipts)
		})
	}
}

// TestImmediateCardReturnFreezesPayerSpaceWallet: an immediate card return
// snapshot carries the paying wallet the original order froze (the payer's
// Personal Space), read in the same transaction, while open and once closed.
// Paymentus refuses an immediate return whose snapshot has no space wallet.
func TestImmediateCardReturnFreezesPayerSpaceWallet(t *testing.T) {
	load := func(t *testing.T, e *paymentSetup) (snap p.PurchaseReturnSnapshot, err error) {
		err = e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			snap, err = e.LoadImmediateCardReturn(ctx, tx, productRef(e.lot.Scope, e.lot.ID))
			return err
		})
		return
	}
	e := newPaymentSetup(t, "pack5")
	snap, err := load(t, e)
	require.NoError(t, err)
	require.Equal(t, new(p.SpaceWalletRef(payerSpace)), snap.PayerWallet, "immediate return must freeze the payer's space wallet")
	require.NotEqual(t, e.lot.Scope.SpaceID, snap.PayerWallet.OwnerID)
	q, err := p.QuotePurchaseReturn(snap.Ref, snap.Terms)
	require.NoError(t, err)
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return e.ClosePurchaseReturn(ctx, tx, q)
	}))
	closed, err := load(t, e)
	require.NoError(t, err)
	require.NotNil(t, closed.ClosedBy)
	require.Equal(t, snap.PayerWallet, closed.PayerWallet)
	e.a.payerWalletErr = errRail
	_, err = load(t, e)
	require.ErrorIs(t, err, errRail)
}
