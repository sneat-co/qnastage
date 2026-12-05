package purchase4qnastage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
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
	verifyErr      error
	stopErr        error
	prepareStopErr error
	ackErr         error
	onVerify       func()
	check          func(context.Context) error
	verified       p.TestHostedPayment
	payerWallet    p.WalletRef
	payerWalletErr error
}

func (a *paymentPorts) Order(context.Context, string) (s.Order, error) { return a.order, a.orderErr }
func (a *paymentPorts) CheckFunding(ctx context.Context, _ dal.ReadTransaction, _ s.Scope, _, _, _ string) error {
	if a.check != nil {
		return a.check(ctx)
	}
	return nil
}
func (a *paymentPorts) PayerWallet(_ context.Context, _ dal.ReadTransaction, scope s.Scope, orderID string) (p.WalletRef, error) {
	if scope != a.order.Scope || orderID != a.order.ID {
		return p.WalletRef{}, s.ErrConflict
	}
	return a.payerWallet, a.payerWalletErr
}
func (a *paymentPorts) Open(context.Context, string) (string, error) {
	return "test-checkout", a.openErr
}
func (a *paymentPorts) VerifyReturnEligible(_ context.Context, paid p.TestHostedPayment) error {
	a.verified = paid
	if a.onVerify != nil {
		a.onVerify()
	}
	return a.verifyErr
}
func (a *paymentPorts) StopRenewal(context.Context, string) error { return a.stopErr }
func (a *paymentPorts) PrepareStop(context.Context, dal.ReadwriteTransaction, s.Scope, string) (time.Time, func() error, error) {
	return a.at, func() error { return a.ackErr }, a.prepareStopErr
}

// payerSpace is the payer's Personal Space, which the order froze; it is never
// the show space.
const payerSpace = "payerpersonal"

type paymentSetup struct {
	*payments
	db       dal.DB
	a        *paymentPorts
	lot      s.Purchase
	wallet   int64
	credited []string // the paying space of every return credit
}

func newPaymentSetup(t *testing.T, plan string) *paymentSetup {
	t.Helper()
	at := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	scope := s.Scope{SpaceID: "spaceabc", PayerUserID: "payer"}
	offer, err := s.SelectOffer(plan, "0")
	require.NoError(t, err)
	a := &paymentPorts{at: at, order: s.Order{ID: "order", Scope: scope, Offer: offer}, payerWallet: p.SpaceWalletRef(payerSpace)}
	db := sneatcoretesting.NewInMemoryTestDB()
	store, err := NewStore(db, a, func() time.Time { return at })
	require.NoError(t, err)
	r := &payments{Store: store, hosted: a, stop: a}
	end := at.AddDate(1, 0, 0)
	if plan == "weekly" {
		end = at.AddDate(0, 0, 28)
	}
	var book s.Book
	require.NoError(t, book.ApplySettlement(s.Settlement{OrderID: a.order.ID, ID: "in_1", PaymentID: "pi_1", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: end}))
	env := &paymentSetup{payments: r, db: db, a: a, lot: book[0]}
	r.returns, err = p.NewTransactionalPurchaseReturnService(db, r, func(_ context.Context, _ dal.ReadwriteTransaction, space string, q p.PurchaseReturnQuote, _ string) error {
		env.credited = append(env.credited, space)
		env.wallet += q.AmountMinor
		return nil
	})
	require.NoError(t, err)
	env.save(t)
	return env
}
func (e *paymentSetup) save(t *testing.T) {
	t.Helper()
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return writeOne(ctx, tx, e.lot) }))
}
func TestPurchaseCompositionAndWalletResponses(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	credit := func(context.Context, dal.ReadwriteTransaction, string, p.PurchaseReturnQuote, string) error {
		return nil
	}
	for _, tc := range []struct {
		name     string
		db       dal.DB
		stop     StopAuthority
		hosted   HostedRail
		evidence ShowEvidence
		credit   p.PurchaseReturnWalletCreditTx
	}{
		{"missing db", nil, e.a, e.a, e.a, credit}, {"missing stop", e.db, nil, e.a, e.a, credit}, {"missing credit", e.db, e.a, e.a, e.a, nil}, {"missing evidence", e.db, e.a, e.a, nil, credit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewServices(tc.db, e.a, tc.stop, tc.hosted, tc.evidence, tc.credit, e.now)
			require.Error(t, err)
		})
	}
	_, err := NewServices(e.db, e.a, e.a, e.a, e.a, credit, e.now)
	require.NoError(t, err)
	stopped, err := NewServices(e.db, e.a, e.a, e.a, e.a, credit, e.now, s.AdmissionPolicy{Stopped: true})
	require.NoError(t, err)
	_, err = stopped.Commerce.OpenCheckout(t.Context(), e.lot.Scope, "new", e.lot.Offer)
	require.ErrorIs(t, err, s.ErrAdmissionStopped)
	ctx, scope, id := t.Context(), e.lot.Scope, e.lot.ID
	url, err := e.Checkout(ctx, e.a.order)
	require.NoError(t, err)
	require.Equal(t, "test-checkout", url)
	e.a.openErr = p.ErrTestHostedExpired
	_, err = e.Checkout(ctx, e.a.order)
	require.ErrorIs(t, err, s.ErrCheckoutExpiredUnpaid)
	e.lot.Uses = []s.Use{{ShowID: "show", Delivered: true}}
	e.save(t)
	q, err := e.Quote(ctx, scope, id)
	require.NoError(t, err)
	require.EqualValues(t, 5600, q.RefundCents)
	for range 2 {
		receipt, err := e.Confirm(ctx, scope, id, "return", q.Revision)
		require.NoError(t, err)
		require.Equal(t, q, receipt)
	}
	closed, err := e.Quote(ctx, scope, id)
	require.NoError(t, err)
	require.Equal(t, q, closed)
	require.EqualValues(t, 5600, e.wallet)
	// A client retry against the wallet service also reads the atomic closure.
	require.NoError(t, e.SettleReturn(ctx, scope, id, q))
	require.EqualValues(t, 5600, e.wallet)
	require.Equal(t, []string{payerSpace}, e.credited)
}

// TestReturnCreditsTheOrdersFrozenPayerWallet: a return credits the paying
// wallet the original order froze (the payer's Personal Space), never the
// show space; the snapshot carries it while open and once closed.
func TestReturnCreditsTheOrdersFrozenPayerWallet(t *testing.T) {
	snapshot := func(t *testing.T, e *paymentSetup) (snap p.PurchaseReturnSnapshot, err error) {
		err = e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			snap, err = e.LoadPurchaseReturn(ctx, tx, productRef(e.lot.Scope, e.lot.ID))
			return err
		})
		return
	}
	pending := func(t *testing.T, e *paymentSetup) s.Quote {
		q, err := quoteFor(e.lot, e.a.at)
		require.NoError(t, err)
		e.lot.Pending = &q
		e.save(t)
		return q
	}
	t.Run("frozen wallet", func(t *testing.T) {
		e := newPaymentSetup(t, "pack5")
		q := pending(t, e)
		snap, err := snapshot(t, e)
		require.NoError(t, err)
		require.Equal(t, new(p.SpaceWalletRef(payerSpace)), snap.PayerWallet)
		require.NotEqual(t, e.lot.Scope.SpaceID, snap.PayerWallet.OwnerID)
		require.NoError(t, e.SettleReturn(t.Context(), e.lot.Scope, e.lot.ID, q))
		require.Equal(t, []string{payerSpace}, e.credited)
		closed, err := snapshot(t, e)
		require.NoError(t, err)
		require.NotNil(t, closed.ClosedBy)
		require.Equal(t, snap.PayerWallet, closed.PayerWallet)
	})
	for name, set := range map[string]func(*paymentPorts){
		"unreadable": func(a *paymentPorts) { a.payerWalletErr = errRail },
		"legacy":     func(a *paymentPorts) { a.payerWallet = p.WalletRef{Kind: "user", OwnerID: "payer"} },
		"malformed":  func(a *paymentPorts) { a.payerWallet = p.WalletRef{Kind: p.WalletRefKindSpace} },
	} {
		t.Run(name, func(t *testing.T) {
			e := newPaymentSetup(t, "pack5")
			q := pending(t, e)
			set(e.a)
			require.Error(t, e.SettleReturn(t.Context(), e.lot.Scope, e.lot.ID, q))
			require.Empty(t, e.credited)
			lot, err := e.Read(t.Context(), e.lot.Scope)
			require.NoError(t, err)
			require.False(t, lot[0].Closed)
		})
	}
}

func TestPrepareRechecksCurrentFundingAndQuote(t *testing.T) {
	for _, name := range []string{"not found", "restricted", "reversal before confirmation", "disappeared after current provider proof", "reservation", "stale revision", "fence during confirmation", "zero amount"} {
		t.Run(name, func(t *testing.T) {
			e := newPaymentSetup(t, "pack5")
			ctx, scope, id, rev := t.Context(), e.lot.Scope, e.lot.ID, "1"
			switch name {
			case "not found":
				id = "other"
			case "restricted":
				e.lot.Restricted = true
				e.save(t)
			case "reversal before confirmation":
				e.a.verifyErr = errRail
			case "disappeared after current provider proof":
				e.a.onVerify = func() {
					require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
						return tx.Delete(ctx, purchaseKey(scope.SpaceID, id))
					}))
				}
			case "reservation":
				e.lot.Uses = []s.Use{{ShowID: "show"}}
				e.save(t)
			case "stale revision":
				rev = "old"
			case "fence during confirmation":
				n := 0
				e.a.check = func(context.Context) error {
					n++
					if n > 1 {
						return errRail
					}
					return nil
				}
			case "zero amount":
				for _, key := range []string{"a", "b", "c", "d"} {
					e.lot.Uses = append(e.lot.Uses, s.Use{ShowID: key, Delivered: true})
				}
				e.save(t)
			}
			_, err := e.Prepare(ctx, scope, id, rev)
			require.Error(t, err)
			require.Zero(t, e.wallet)
		})
	}
	e := newPaymentSetup(t, "pack5")
	e.a.verifyErr = errRail
	_, err := e.Quote(t.Context(), e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, errRail)
	require.ErrorIs(t, e.SettleReturn(t.Context(), e.lot.Scope, e.lot.ID, s.Quote{}), errRail)
}

type paymentWriteFault struct{ dal.DB }

func (d paymentWriteFault) RunReadwriteTransaction(ctx context.Context, worker dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return worker(ctx, paymentBadSet{tx}) }, opts...)
}

type paymentBadSet struct{ dal.ReadwriteTransaction }

func (paymentBadSet) Set(context.Context, record.Record) error { return errRail }

func TestSubscriptionStopRequiresAckAndDurablePeriods(t *testing.T) {
	for _, name := range []string{"order lookup", "wrong payer", "provider refusal", "invalid acknowledgement", "missing cutoff", "foreign purchase", "missing purchase", "failed acknowledgement write", "failed product write", "confirmed retry"} {
		t.Run(name, func(t *testing.T) {
			e := newPaymentSetup(t, "weekly")
			ctx, scope, order := t.Context(), e.lot.Scope, e.a.order.ID
			switch name {
			case "order lookup":
				e.a.orderErr = errRail
			case "wrong payer":
				scope.PayerUserID = "other"
			case "provider refusal":
				e.a.stopErr = errRail
			case "invalid acknowledgement":
				e.a.prepareStopErr = errRail
			case "missing cutoff":
				e.a.at = time.Time{}
			case "foreign purchase":
				e.lot.Scope.PayerUserID = "different"
				e.save(t)
			case "missing purchase":
				e.a.order.ID = "other"
				order = e.a.order.ID
			case "failed acknowledgement write":
				e.a.ackErr = errRail
			case "failed product write":
				e.Store.db = paymentWriteFault{e.db}
			}
			err := e.Stop(ctx, scope, order, "stop")
			if name == "confirmed retry" {
				require.NoError(t, err)
				require.NoError(t, e.Stop(ctx, scope, order, "retry"))
				book, err := e.Read(ctx, scope)
				require.NoError(t, err)
				require.Len(t, book, 1)
				require.Equal(t, e.a.at, *book[0].StoppedAt)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestWalletClosureRejectsChangedAuthorization(t *testing.T) {
	for _, name := range []string{"other product", "other payer", "no pending", "renewal still active", "funding fenced", "restricted", "reserved", "stale pending"} {
		t.Run(name, func(t *testing.T) {
			e := newPaymentSetup(t, "weekly")
			r := productRef(e.lot.Scope, e.lot.ID)
			q, err := quoteFor(e.lot, e.a.at)
			require.NoError(t, err)
			e.lot.Pending = &q
			e.lot.StoppedAt = &e.a.at
			switch name {
			case "other product":
				r.ProductID = "other"
			case "other payer":
				r.PayerUserID = "other"
			case "no pending":
				e.lot.Pending = nil
			case "renewal still active":
				e.lot.StoppedAt = nil
			case "funding fenced":
				e.a.check = func(context.Context) error { return errRail }
			case "restricted":
				e.lot.Restricted = true
			case "reserved":
				e.lot.Uses = []s.Use{{ShowID: "reserved"}}
			case "stale pending":
				e.lot.Pending.RefundCents++
			}
			e.save(t)
			require.Error(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
				_, err := e.LoadPurchaseReturn(ctx, tx, r)
				return err
			}))
		})
	}
	e := newPaymentSetup(t, "pack5")
	require.ErrorIs(t, e.ClosePurchaseReturn(t.Context(), nil, p.PurchaseReturnQuote{Revision: "stale"}), s.ErrInvalid)
}

func TestOriginalInvoicePeriodAndExpiry(t *testing.T) {
	e := newPaymentSetup(t, "weekly")
	q, err := e.Quote(t.Context(), e.lot.Scope, e.lot.ID)
	require.NoError(t, err)
	require.EqualValues(t, 3600, q.RefundCents)
	require.Equal(t, e.lot.Start, e.a.verified.Start)
	require.Equal(t, e.lot.End, e.a.verified.End)
	e.now = func() time.Time { return e.lot.End }
	_, err = e.Quote(t.Context(), e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, s.ErrConflict)
}

func TestConcurrentBookingAndReturnCannotBothConsumePurchase(t *testing.T) {
	for _, winner := range []string{"booking", "return"} {
		t.Run(winner, func(t *testing.T) {
			e := newPaymentSetup(t, "pack5")
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			scope := e.lot.Scope
			show := dal4qnastage.ShowRef{SpaceID: "spaceabc", ShowID: "scheduled"}
			key := dal4qnastage.NewShowKey(show)
			require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Insert(ctx, record.NewRecordWithData(key, &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStatePlanning}))
			}))
			booking, err := e.ShowReservations(&contentionAuthority{})
			require.NoError(t, err)
			book := func(ctx context.Context) error {
				return e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					var stored dbo4qnastage.ShowDbo
					if err := tx.Get(ctx, record.NewRecordWithData(key, &stored)); err != nil {
						return err
					}
					return booking.Reserve(ctx, tx, show, f.Caller{UserID: scope.PayerUserID}, &stored, e.a.at, e.a.at)
				})
			}
			confirm := func(ctx context.Context) error {
				_, err := e.Confirm(ctx, scope, e.lot.ID, "return", "1")
				return err
			}
			pauseAt := int32(1)
			slow, fast := book, confirm
			if winner == "booking" {
				slow, fast = confirm, book
				// Confirmation checks funding once before contacting the provider,
				// and again in its transaction before it prepares the return.
				pauseAt = 2
			}
			var calls atomic.Int32
			paused, resume := make(chan struct{}), make(chan struct{})
			e.a.check = func(ctx context.Context) error {
				if ctx.Value(caseKey{}) == true && calls.Add(1) == pauseAt {
					close(paused)
					select {
					case <-resume:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				return nil
			}
			finished := make(chan error, 1)
			go func() { finished <- slow(context.WithValue(ctx, caseKey{}, true)) }()
			select {
			case <-paused:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			err = fast(ctx)
			close(resume)
			require.NoError(t, err)
			select {
			case err = <-finished:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			require.ErrorIs(t, err, s.ErrConflict)
			lots, err := e.Read(ctx, scope)
			require.NoError(t, err)
			require.Len(t, lots, 1)
			var stored dbo4qnastage.ShowDbo
			require.NoError(t, e.db.Get(ctx, record.NewRecordWithData(key, &stored)))
			if winner == "booking" {
				require.Equal(t, e.lot.ID, stored.PurchaseID)
				require.Len(t, lots[0].Uses, 1)
				require.False(t, lots[0].Closed)
				require.Zero(t, e.wallet)
			} else {
				require.Empty(t, stored.PurchaseID)
				require.Empty(t, lots[0].Uses)
				require.True(t, lots[0].Closed)
				require.EqualValues(t, 7500, e.wallet)
			}
		})
	}
}
