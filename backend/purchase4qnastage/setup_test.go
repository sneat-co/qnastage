package purchase4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

var errRail = errors.New("test authority unavailable")

type paymentPorts struct {
	FundingAuthority
	ShowEvidence
	order          s.Order
	at             time.Time
	orderErr       error
	openErr        error
	stopErr        error
	prepareStopErr error
	ackErr         error
	check          func(context.Context) error
}

func (a *paymentPorts) Order(context.Context, string) (s.Order, error) { return a.order, a.orderErr }
func (a *paymentPorts) CheckFunding(ctx context.Context, _ dal.ReadTransaction, _ s.Scope, _, _, _ string) error {
	if a.check != nil {
		return a.check(ctx)
	}
	return nil
}
func (a *paymentPorts) Open(context.Context, string) (string, error) {
	return "test-checkout", a.openErr
}
func (a *paymentPorts) StopRenewal(context.Context, string) error { return a.stopErr }
func (a *paymentPorts) PrepareStop(context.Context, dal.ReadwriteTransaction, s.Scope, string) (time.Time, func() error, error) {
	return a.at, func() error { return a.ackErr }, a.prepareStopErr
}

type paymentSetup struct {
	*Store
	payments *commercePayments
	db       dal.DB
	a        *paymentPorts
	lot      s.Purchase
	wallet   int64
}

type closedInventoryReader struct {
	dal.DB
	tx corruptReadTx
}

func (db closedInventoryReader) RunReadonlyTransaction(ctx context.Context, read dal.ROTxWorker, _ ...dal.TransactionOption) error {
	return read(ctx, db.tx)
}

type stubReturnRunner struct {
	env *paymentSetup
}

func (r stubReturnRunner) RunAction(ctx context.Context, a exactlyonce.Action) (exactlyonce.Result, error) {
	scope := s.Scope{SpaceID: a.Refs["space"], PayerUserID: a.Refs["payer"]}
	id, rev := a.Refs["purchase"], a.Refs["rev"]
	err := r.env.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readScoped(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		if lot.Closed {
			if lot.Receipt == nil || lot.Receipt.Revision != rev {
				return exactlyonce.ErrRefused
			}
			return nil
		}
		q, err := lot.QuoteReturn(r.env.now())
		if err != nil {
			return exactlyonce.ErrRefused
		}
		if q.Revision != rev {
			return exactlyonce.ErrRefused
		}
		if err := lot.ApplyReturn(q, r.env.now()); err != nil {
			return exactlyonce.ErrRefused
		}
		if err := writeOne(ctx, tx, lot); err != nil {
			return err
		}
		r.env.wallet += q.RefundCents
		return nil
	})
	if err != nil {
		return exactlyonce.Result{}, err
	}
	return exactlyonce.Result{Outcome: exactlyonce.OutcomeProcessed}, nil
}

func (e *paymentSetup) Quote(ctx context.Context, scope s.Scope, id string) (s.Quote, error) {
	return e.payments.Quote(ctx, scope, id)
}

func (e *paymentSetup) Confirm(ctx context.Context, scope s.Scope, id, key, rev string) (s.Quote, error) {
	return e.payments.Confirm(ctx, scope, id, key, rev)
}

func newPaymentSetup(t *testing.T, plan string) *paymentSetup {
	t.Helper()
	at := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	scope := s.Scope{SpaceID: "spaceabc", PayerUserID: "payer"}
	offer, err := s.SelectOffer(plan, "0")
	require.NoError(t, err)
	a := &paymentPorts{at: at, order: s.Order{ID: "order", Scope: scope, Offer: offer}}
	db := sneatcoretesting.NewInMemoryTestDB()
	store, err := NewStore(db, a, func() time.Time { return at })
	require.NoError(t, err)
	end := at.AddDate(1, 0, 0)
	if plan == "weekly" {
		end = at.AddDate(0, 0, 28)
	}
	var book s.Book
	require.NoError(t, book.ApplySettlement(s.Settlement{
		OrderID: a.order.ID, ID: "in_1", PaymentID: "pi_1", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: end,
	}))
	env := &paymentSetup{Store: store, db: db, a: a, lot: book[0]}
	env.payments = &commercePayments{Store: store, hosted: a, stop: a, runner: stubReturnRunner{env: env}}
	env.save(t)
	return env
}

func (e *paymentSetup) save(t *testing.T) {
	t.Helper()
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return writeOne(ctx, tx, e.lot)
	}))
}
