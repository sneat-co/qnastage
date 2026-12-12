package purchase4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type errReadTx struct {
	dal.ReadTransaction
	failKey string
	err     error
}

func (t errReadTx) Get(ctx context.Context, r record.Record) error {
	if t.failKey == "" || (r.Key() != nil && r.Key().String() == t.failKey) {
		return t.err
	}
	return t.ReadTransaction.Get(ctx, r)
}

type errWriteTx struct {
	dal.ReadwriteTransaction
	getErr    error
	setErr    error
	insertErr error
	updateErr error
}

func (t errWriteTx) Get(ctx context.Context, r record.Record) error {
	if t.getErr != nil {
		return t.getErr
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}
func (t errWriteTx) Set(ctx context.Context, r record.Record) error {
	if t.setErr != nil {
		return t.setErr
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}
func (t errWriteTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	if t.insertErr != nil {
		return t.insertErr
	}
	return t.ReadwriteTransaction.Insert(ctx, r, opts...)
}
func (t errWriteTx) Update(ctx context.Context, key *record.Key, updates []update.Update, pre ...dal.Precondition) error {
	if t.updateErr != nil {
		return t.updateErr
	}
	return t.ReadwriteTransaction.Update(ctx, key, updates, pre...)
}

type errRunner struct {
	err error
}

func (e errRunner) RunAction(context.Context, exactlyonce.Action) (exactlyonce.Result, error) {
	return exactlyonce.Result{}, e.err
}

type noopEffects struct {
	capabilities.Effects
}

func (noopEffects) Enqueue(context.Context, string, time.Duration, map[string]string) error {
	return nil
}

func TestCommercePaymentsFullCoverage(t *testing.T) {
	ctx := t.Context()

	// Checkout: success, expired, and generic error.
	e := newPaymentSetup(t, "weekly")
	url, err := e.payments.Checkout(ctx, e.a.order)
	require.NoError(t, err)
	require.Equal(t, "test-checkout", url)
	e.a.openErr = cp.ErrTestHostedExpired
	_, err = e.payments.Checkout(ctx, e.a.order)
	require.ErrorIs(t, err, s.ErrCheckoutExpiredUnpaid)
	e.a.openErr = errRail
	_, err = e.payments.Checkout(ctx, e.a.order)
	require.ErrorIs(t, err, errRail)
	e.a.openErr = nil

	// Quote: readScoped error, restricted, CheckFunding error, S1 Load error, S1 TargetOut>0.
	_, err = e.payments.Quote(ctx, e.lot.Scope, "missing")
	require.ErrorIs(t, err, s.ErrConflict)
	e.lot.Restricted = true
	e.save(t)
	_, err = e.payments.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, s.ErrConflict)
	e.lot.Restricted = false
	e.save(t)
	e.a.check = func(context.Context) error { return errRail }
	_, err = e.payments.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, errRail)
	e.a.check = nil

	// S1 open on valid pi_ blocks Quote; corrupt S1 Load error propagates.
	e.lot.PaymentID = "pi_CommerceOpen00001"
	e.save(t)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		st, err := paymentreversal.Load(ctx, tx, e.lot.PaymentID)
		if err != nil {
			return err
		}
		require.NoError(t, st.Create(paymentreversal.Header{Product: ProductID, SpaceID: "personalpayer", Live: true}))
		// A request alone blocks a return before a processor refund exists.
		require.NoError(t, st.OpenRequest("rr_pending", paymentreversal.Request{Minor: 500, At: e.now()}, nil))
		require.Zero(t, st.Record().TargetOut)
		return st.Write(ctx, tx)
	}))
	_, err = e.payments.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, s.ErrConflict)

	// Once the request leaves the pending set, the observed refund alone
	// still blocks a return.
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		st, err := paymentreversal.Load(ctx, tx, e.lot.PaymentID)
		require.NoError(t, err)
		require.True(t, st.CloseRequest("rr_pending"))
		_, err = st.Observe(e.now(), 500)
		require.NoError(t, err)
		return st.Write(ctx, tx)
	}))
	_, err = e.payments.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, s.ErrConflict)

	badS1DB := &Store{db: closedInventoryReader{tx: corruptReadTx{err: errRail}}, funding: e.a, now: e.now}
	badPay := &commercePayments{Store: badS1DB, opener: e.a, runner: errRunner{err: errRail}}
	// Inject S1 read failure after purchase read succeeds.
	s1FailPay := &commercePayments{
		Store:  &Store{db: s1FailDB{DB: e.db, s1Key: paymentreversal.Key(e.lot.PaymentID).String(), err: errRail}, funding: e.a, now: e.now},
		opener: e.a, runner: errRunner{},
	}
	_, err = s1FailPay.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.ErrorIs(t, err, errRail)

	// Confirm: non-refused runner err, post-action readScoped err, default (neither closed nor pending) -> ErrConflict.
	_, err = badPay.Confirm(ctx, e.lot.Scope, e.lot.ID, "k", "1")
	require.ErrorIs(t, err, errRail)
	noopConfirm := &commercePayments{Store: e.Store, opener: e.a, runner: errRunner{err: nil}}
	_, err = noopConfirm.Confirm(ctx, e.lot.Scope, "missing", "k", "1")
	require.ErrorIs(t, err, s.ErrConflict)
	_, err = noopConfirm.Confirm(ctx, e.lot.Scope, e.lot.ID, "k", "1")
	require.ErrorIs(t, err, s.ErrConflict)

	// Stop (G7 stripesubs Cancel action): invalid args, missing sub, DB read error, wrong payer/no subID, refused action, runner error, success.
	require.ErrorIs(t, noopConfirm.Stop(ctx, s.Scope{}, e.lot.OrderID, "k"), s.ErrInvalid)
	require.ErrorIs(t, noopConfirm.Stop(ctx, e.lot.Scope, "bad-ref!", "k"), s.ErrInvalid)
	require.ErrorIs(t, noopConfirm.Stop(ctx, e.lot.Scope, e.lot.OrderID, ""), s.ErrInvalid)
	require.ErrorIs(t, noopConfirm.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"), s.ErrConflict)
	require.ErrorIs(t, badPay.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"), errRail)

	subKey := subscriptionKey(e.lot.Scope.SpaceID, e.lot.OrderID)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(subKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: e.lot.OrderID, SubscriberUserID: "other_payer", SubscriptionID: "sub_1",
		}))
	}))
	require.ErrorIs(t, noopConfirm.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"), s.ErrConflict)

	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(subKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: e.lot.OrderID, SubscriberUserID: e.lot.Scope.PayerUserID, SubscriptionID: "sub_1", Live: true,
		}))
	}))
	refusedStop := &commercePayments{Store: e.Store, opener: e.a, runner: errRunner{err: exactlyonce.ErrRefused}}
	require.ErrorIs(t, refusedStop.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"), s.ErrConflict)
	errStop := &commercePayments{Store: e.Store, opener: e.a, runner: errRunner{err: errRail}}
	require.ErrorIs(t, errStop.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"), errRail)
	require.NoError(t, noopConfirm.Stop(ctx, e.lot.Scope, e.lot.OrderID, "k"))
}

type s1FailDB struct {
	dal.DB
	s1Key string
	err   error
}

func (d s1FailDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, errReadTx{ReadTransaction: tx, failKey: d.s1Key, err: d.err})
	}, opts...)
}

type rwFailDB struct {
	dal.DB
	queryErr error
	setErr   error
}

func (d rwFailDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, rwFailTx{ReadwriteTransaction: tx, queryErr: d.queryErr, setErr: d.setErr})
	}, opts...)
}

type rwFailTx struct {
	dal.ReadwriteTransaction
	queryErr error
	setErr   error
}

func (t rwFailTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.queryErr != nil {
		return nil, t.queryErr
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
func (t rwFailTx) Set(ctx context.Context, r record.Record) error {
	if t.setErr != nil {
		return t.setErr
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}

func TestProductHooksAndGuardsFullCoverage(t *testing.T) {
	r := newProductRig(t)
	ctx := t.Context()

	// NewProduct validation: empty Scope -> moneymodule.New error; bad GrantSource -> OnGrant/OnReturn error.
	badScope := r.product.cfg
	badScope.Scope = ""
	_, err := NewProduct(badScope)
	require.Error(t, err)
	badGrant := r.product.cfg
	badGrant.GrantSource = &hostedfundingdal.GrantSource{}
	_, err = NewProduct(badGrant)
	require.Error(t, err)

	// packGrantHook Load & Apply guard coverage.
	grantHook := r.product.packGrantHook()
	r.offers["qnastage_weekly"] = s.Offer{Plan: "weekly", Tier: "0", Units: 4, PaidCents: 6000, SingleCents: 1900}
	r.offers["qnastage_bad_offer"] = s.Offer{Plan: "pack5", Tier: "0", Units: 0, PaidCents: 2500, SingleCents: 500}
	basePaid := hostedfundingdal.Paid{
		Order:   cp.HostedOrder{ID: "ord_g", SpaceID: "spaceg", PayerUserID: "payer", SKU: "qnastage_pack5_2500", AmountMinor: 2500},
		Payment: stripeplumbing.TestHostedPayment{OrderID: "ord_g", InvoiceID: "in_g", PaymentID: "pi_PackGrantGuard01", Currency: "EUR", AmountMinor: 2500, PaidAt: r.now},
	}
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// Non-EUR currency
		bad := basePaid
		bad.Payment.Currency = "USD"
		_, err := grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrInvalid)
		// Unknown SKU
		bad = basePaid
		bad.Order.SKU = "unknown"
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// Recurring offer refused on pack grant
		bad = basePaid
		bad.Order.SKU = "qnastage_weekly"
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// Invalid scope / invoiceID
		bad = basePaid
		bad.Payment.InvoiceID = "bad/id"
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrInvalid)
		// Invalid discount
		bad = basePaid
		bad.Order.Discount = cp.HostedDiscount{ListMinor: 2500, AmountOffMinor: 0, CodeID: "x"}
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// A matching amount does not authorize an unknown discount or a
		// founding discount that carries a first-purchase code.
		for _, kind := range []string{"unknown", cp.HostedFoundingDiscount} {
			bad = basePaid
			bad.Order.Discount = cp.HostedDiscount{Kind: kind, CodeID: "discount_1", ListMinor: 2500, AmountOffMinor: 500}
			bad.Payment.AmountMinor = 2000
			_, err = grantHook.Load(ctx, tx, bad)
			require.ErrorIs(t, err, s.ErrConflict)
		}
		// Paid amount mismatch
		bad = basePaid
		bad.Payment.AmountMinor = 2499
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// ApplySettlement error (invalid offer Units=0)
		bad = basePaid
		bad.Order.SKU = "qnastage_bad_offer"
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrInvalid)
		// tx.Get DB error
		_, err = grantHook.Load(ctx, errReadTx{ReadTransaction: tx, err: errRail}, basePaid)
		require.ErrorIs(t, err, errRail)
		// Invalid private pack offer redemption
		bad = basePaid
		bad.Order.SKU = "qnastage_pack5_0_v2"
		bad.Order.AmountMinor = 7500
		bad.Order.Discount = cp.HostedDiscount{Kind: cp.HostedPrivateDiscount, CodeID: "not-a-uuid", ListMinor: 7500, AmountOffMinor: 5000}
		_, err = grantHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// Even a valid UUID must name an offer assigned to this payer.
		bad.Order.Discount.CodeID = "11111111-1111-4111-8111-111111111111"
		_, err = grantHook.Load(ctx, tx, bad)
		require.True(t, record.IsNotFound(err))
		return nil
	}))
	// Existing purchase replay (matching & conflicting) and Apply Insert error.
	r.grantPack("spaceg", "payer", "ord_g", "in_g", "pi_PackGrantGuard01", "qnastage_pack5_2500", 2500)
	basePaid.Payment.PaidAt = r.now
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		dec, err := grantHook.Load(ctx, tx, basePaid)
		require.NoError(t, err)
		require.True(t, dec.State.alreadyExists)
		require.NoError(t, grantHook.Apply(ctx, tx, dec, &capabilities.Draft{}, noopEffects{}))

		mismatch := basePaid
		mismatch.Order.ID = "ord_other"
		_, err = grantHook.Load(ctx, tx, mismatch)
		require.ErrorIs(t, err, s.ErrConflict)

		err = grantHook.Apply(ctx, errWriteTx{ReadwriteTransaction: tx, insertErr: errRail}, hostedfundingdal.Decision[packGrantState]{
			State: packGrantState{purchase: dec.State.purchase},
		}, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)
		return nil
	}))

	// returnRequestRoute guards: invalid refs, missing purchase, DB err, closed wrong rev, S1 err, S1 open, stale quote, PrepareReturn conflict, Apply write err.
	retScope := s.Scope{SpaceID: "spaceg", PayerUserID: "payer"}
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-bad-ref", s.Scope{SpaceID: "space_too_long_for_coretypes_limit1", PayerUserID: "payer"}, "in_g", "1"))
	require.ErrorIs(t, err, ErrReturnRefused)
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-missing", retScope, "absent", "1"))
	require.ErrorIs(t, err, ErrReturnRefused)

	// DB read error on purchase & S1, plus S1 open + PrepareReturn conflict + writeOne error via direct hook call.
	r.grantPack("spaceg", "payer", "ord_ret2", "in_ret2", "pi_PackReturnGuard02", "qnastage_pack5_2500", 2500)
	// Test closed with wrong revision.
	r.deliverShows("spaceg", "in_g", "gs1", "gs2")
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-ok-1", retScope, "in_g", "3"))
	require.NoError(t, err)
	r.drainTasks()
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-closed-bad-rev", retScope, "in_g", "999"))
	require.ErrorIs(t, err, ErrReturnRefused)
	// Stale quote on open lot.
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-stale", retScope, "in_ret2", "999"))
	require.ErrorIs(t, err, ErrReturnRefused)
	// Open S1 blocks return_request (even when Restricted is false).
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		st, err := paymentreversal.Load(ctx, tx, "pi_PackReturnGuard02")
		require.NoError(t, err)
		require.NoError(t, st.Create(paymentreversal.Header{Product: ProductID, SpaceID: "personalpayer", Live: true}))
		_, err = st.Observe(r.now, 500)
		require.NoError(t, err)
		return st.Write(ctx, tx)
	}))
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-s1-open", retScope, "in_ret2", "1"))
	require.ErrorIs(t, err, ErrReturnRefused)

	// Pending quote mismatch -> PrepareReturn error in returnRequestRoute, and ApplyReturn error in packReturnHook.
	r.grantPack("spaceg", "payer", "ord_ret3", "in_ret3", "pi_PackReturnGuard03", "qnastage_pack5_2500", 2500)
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spaceg", "in_ret3")
		require.NoError(t, err)
		lot.Pending = &s.Quote{Revision: "1", RefundCents: 1, Remaining: 1}
		return writeOne(ctx, tx, lot)
	}))
	_, err = r.runner.RunAction(ctx, ReturnRequestAction("rr-pending-mismatch", retScope, "in_ret3", "1"))
	require.ErrorIs(t, err, ErrReturnRefused)

	// packReturnHook direct branches: readScoped err, order/pi mismatch, closed/restricted, quote 0/err, ApplyReturn mismatch.
	retHook := r.product.packReturnHook()
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		paid3 := hostedfundingdal.Paid{
			Order:   cp.HostedOrder{ID: "ord_ret3", SpaceID: "spaceg", PayerUserID: "payer"},
			Payment: stripeplumbing.TestHostedPayment{OrderID: "ord_ret3", InvoiceID: "in_ret3", PaymentID: "pi_PackReturnGuard03"},
		}
		// readScoped error (missing)
		bad := paid3
		bad.Payment.InvoiceID = "absent"
		_, err := retHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// order mismatch
		bad = paid3
		bad.Order.ID = "wrong"
		_, err = retHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, s.ErrConflict)
		// already closed -> AmountMinor 0
		closedPaid := hostedfundingdal.Paid{
			Order:   cp.HostedOrder{ID: "ord_g", SpaceID: "spaceg", PayerUserID: "payer"},
			Payment: stripeplumbing.TestHostedPayment{OrderID: "ord_g", InvoiceID: "in_g", PaymentID: "pi_PackGrantGuard01"},
		}
		q, err := retHook.Load(ctx, tx, closedPaid)
		require.NoError(t, err)
		require.Zero(t, q.AmountMinor)
		// ApplyReturn conflict (Pending mismatch on in_ret3)
		_, err = retHook.Load(ctx, tx, paid3)
		require.ErrorIs(t, err, s.ErrConflict)
		return nil
	}))
	// QuoteReturn returns 0 / err (all 5 shows delivered) -> AmountMinor 0.
	r.grantPack("spaceg", "payer", "ord_ret4", "in_ret4", "pi_PackReturnGuard04", "qnastage_pack5_2500", 2500)
	r.deliverShows("spaceg", "in_ret4", "a1", "a2", "a3", "a4", "a5")
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q, err := retHook.Load(ctx, tx, hostedfundingdal.Paid{
			Order:   cp.HostedOrder{ID: "ord_ret4", SpaceID: "spaceg", PayerUserID: "payer"},
			Payment: stripeplumbing.TestHostedPayment{OrderID: "ord_ret4", InvoiceID: "in_ret4", PaymentID: "pi_PackReturnGuard04"},
		})
		require.NoError(t, err)
		require.Zero(t, q.AmountMinor)
		return nil
	}))

	// returnRequestRoute DB errors (readScoped DB err, S1 Load DB err, Apply write err).
	retReqHook := r.product.returnRequestHook()
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		msg := capabilities.Message[capabilities.Action, struct{}]{
			Msg: capabilities.Action{Refs: map[string]string{"space": "spaceg", "payer": "payer", "purchase": "in_ret2", "rev": "1"}},
		}
		_, err := retReqHook.Load(ctx, errReadTx{ReadTransaction: tx, err: errRail}, msg)
		require.ErrorIs(t, err, errRail)
		_, err = retReqHook.Load(ctx, errReadTx{ReadTransaction: tx, failKey: paymentreversal.Key("pi_PackReturnGuard02").String(), err: errRail}, msg)
		require.ErrorIs(t, err, errRail)
		// Apply writeOne error
		lot, err := readOne(ctx, tx, "spaceg", "in_ret2")
		require.NoError(t, err)
		err = retReqHook.Apply(ctx, errWriteTx{ReadwriteTransaction: tx, setErr: errRail}, returnRequestState{lot: lot}, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)
		return nil
	}))

	// hostedStripe: ReadPayment inner error, resolveHostedTarget error, ReadRefund forwarding.
	hs := hostedStripe{inner: r.stripe, p: r.product}
	_, err = hs.ReadPayment(ctx, "", "pi_Nonexistent00001", true)
	require.Error(t, err)
	_, err = hs.ReadRefund(ctx, "", "re_missing", true)
	require.Error(t, err)
	// readHostedTargetTx: FundingTransaction error (non-borrowed tx), wrong product claim, missing order.
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := r.product.readHostedTargetTx(ctx, tx, "pi_PackGrantGuard01")
		require.Error(t, err)
		return nil
	}))
	// Test resolveHostedTarget when DB returns an error (wrong product claim).
	otherAcct := r.hostedStore.Binding().Account
	otherDB := sneatcoretesting.NewInMemoryTestDB()
	otherNoLeg := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	otherStore, err := hostedfundingdal.New(otherDB, h.StoreBinding{Account: otherAcct, StoreID: otherDB.ID()}, testIdentity{}, otherNoLeg, r.spaces)
	require.NoError(t, err)
	otherHostedDB := otherStore.Database()
	otherRunner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: otherHostedDB, Tasks: &fakeTaskQueue{}, Now: func() time.Time { return r.now }})
	require.NoError(t, err)
	otherGranter, err := hostedfundingdal.NewPackGranter(otherRunner, "otherprod")
	require.NoError(t, err)
	otherFunding, err := h.NewLivePackFunding(h.Scope{Account: otherAcct, ProductID: "otherprod"}, otherStore, otherGranter)
	require.NoError(t, err)
	otherGrantAction, err := hostedfundingdal.OnGrant(&hostedfundingdal.GrantSource{Store: otherStore, Authority: otherFunding}, capabilities.HookFuncs(
		func(context.Context, dal.ReadTransaction, hostedfundingdal.Paid) (hostedfundingdal.Decision[struct{}], error) {
			return hostedfundingdal.Decision[struct{}]{}, nil
		},
		func(context.Context, dal.ReadwriteTransaction, hostedfundingdal.Decision[struct{}], *capabilities.Draft, capabilities.Effects) error {
			return nil
		},
	))
	require.NoError(t, err)
	otherCap, err := capabilities.NewProduct(capabilities.Spec{ID: "otherprod", Currencies: []string{"EUR"}, Actions: []capabilities.ActionRoute{otherGrantAction}})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: stripeevents.NewRegistry(), Runner: otherRunner}, otherCap))
	adm, err := otherFunding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
		ID: "ord_other1", SpaceID: "spaceo", PayerUserID: "payer", SKU: "sku", PriceID: "price_o", AmountMinor: 1000, Currency: "EUR",
	}, "cus_payer")
	require.NoError(t, err)
	require.NoError(t, otherFunding.BeginHostedDispatch(ctx, adm))
	require.NoError(t, otherFunding.BindHostedSession(ctx, adm, "cs_live_ord_other1"))
	require.NoError(t, otherFunding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
		OrderID: "ord_other1", InvoiceID: "in_other1", PaymentID: "pi_OtherProduct0001", Currency: "EUR", AmountMinor: 1000, PaidAt: adm.CreatedAt.Add(time.Second),
	}))
	pOther := &Product{cfg: ProductConfig{GrantSource: &hostedfundingdal.GrantSource{Store: otherStore}}}
	r.stripe.setPayment(moneymodule.Payment{ID: "pi_OtherProduct0001", Captured: 1000, Currency: "EUR", Live: true})
	_, err = (hostedStripe{inner: r.stripe, p: pOther}).ReadPayment(ctx, "", "pi_OtherProduct0001", true)
	require.ErrorIs(t, err, moneymodule.ErrInvalidSnapshot)
	// Also test ftx.Order missing/error in readHostedTargetTx via failCollectionTx on "orders".
	require.NoError(t, r.hostedStore.Database().RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// Delete order doc for in_g in a copy or wrap the underlying DB to fail on orders collection:
		return nil
	}))
	failOrderDB := failCollectionDB{DB: r.db, substr: "orders", err: errRail}
	failOrderStore, err := hostedfundingdal.New(failOrderDB, h.StoreBinding{Account: otherAcct, StoreID: failOrderDB.ID()}, testIdentity{}, hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}, r.spaces)
	require.NoError(t, err)
	pFailOrder := &Product{cfg: ProductConfig{GrantSource: &hostedfundingdal.GrantSource{Store: failOrderStore}}}
	require.ErrorIs(t, pFailOrder.resolvePaymentTarget(ctx, moneymodule.Payment{ID: "pi_PackGrantGuard01"}, false), errRail)
	// Test originLegs + policyHook direct error branches.
	r.product.targets.Store("pi_SynthTarget00001", hostedTarget{found: true, entitleSpace: "spaceg", payingSpace: "personalpayer", purchaseID: "missing_inv"})
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		pay := moneymodule.Payment{ID: "pi_SynthTarget00001", Captured: 2500, Currency: "EUR", Live: true}
		// PaidLegs error (wrong live flag)
		badLive := pay
		badLive.Live = false
		_, err := r.product.originLegs(ctx, tx, badLive)
		require.Error(t, err)
		// Purchase missing -> ErrFundingNotBooked
		_, err = r.product.originLegs(ctx, tx, pay)
		require.ErrorIs(t, err, moneymodule.ErrFundingNotBooked)
		// Purchase DB read error
		_, err = r.product.originLegs(ctx, errReadTx{ReadTransaction: tx, failKey: purchaseKey("spaceg", "missing_inv").String(), err: errRail}, pay)
		require.ErrorIs(t, err, errRail)
		// Single show DB read error
		showPay := moneymodule.Payment{ID: "pi_SingleShowErr001", Captured: 1900, Currency: "EUR", Live: true,
			Metadata: map[string]string{stripemeta.KeySpace: "spaceg", stripemeta.KeyRef: "show:s1"}}
		_, err = r.product.originLegs(ctx, errReadTx{ReadTransaction: tx, err: errRail}, showPay)
		require.ErrorIs(t, err, errRail)
		return nil
	}))
	// Payment mismatch + bad ReferralHold key + ReceiptLegs DB error in originLegs & policyHook.
	r.product.targets.Store("pi_MismatchTarget01", hostedTarget{found: true, entitleSpace: "spaceg", payingSpace: "personalpayer", purchaseID: "in_g"})
	pol := r.product.policyHook()
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		pay := moneymodule.Payment{ID: "pi_MismatchTarget01", Captured: 2500, Currency: "EUR", Live: true}
		_, err := r.product.originLegs(ctx, tx, pay)
		require.ErrorIs(t, err, moneymodule.ErrInvalidSnapshot)
		_, err = pol.Load(ctx, tx, moneymodule.Rights{State: moneymodule.PaymentState{PaymentID: "pi_MismatchTarget01"}})
		require.ErrorIs(t, err, moneymodule.ErrInvalidSnapshot)
		_, err = pol.Load(ctx, tx, moneymodule.Rights{State: moneymodule.PaymentState{PaymentID: "pi_SynthTarget00001"}})
		require.ErrorIs(t, err, moneymodule.ErrFundingNotBooked)
		_, err = pol.Load(ctx, errReadTx{ReadTransaction: tx, err: errRail}, moneymodule.Rights{State: moneymodule.PaymentState{PaymentID: "pi_SynthTarget00001"}})
		require.ErrorIs(t, err, errRail)
		return nil
	}))
	// ReferralHolds with invalid EarningID (HoldKey err) and ReceiptLegs DB err.
	r.grantPack("spaceg", "payer", "ord_rh", "in_rh", "pi_BadRefHold000001", "qnastage_pack5_2500", 2500)
	r.product.targets.Store("pi_BadRefHold000001", hostedTarget{found: true, entitleSpace: "spaceg", payingSpace: "personalpayer", purchaseID: "in_rh"})
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, purchaseKey("spaceg", "in_rh"), []update.Update{
			update.ByFieldName("referralHolds", []dbo4qnastage.PurchaseReferralHold{{EarningID: "", BeneficiarySpaceID: partnerSpace, ShowID: "s"}}),
		})
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := r.product.originLegs(ctx, tx, moneymodule.Payment{ID: "pi_BadRefHold000001", Captured: 2500, Currency: "EUR", Live: true})
		require.Error(t, err)
		return nil
	}))
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, purchaseKey("spaceg", "in_rh"), []update.Update{
			update.ByFieldName("referralHolds", []dbo4qnastage.PurchaseReferralHold{{EarningID: "ref_valid1", BeneficiarySpaceID: partnerSpace, ShowID: "s"}}),
		})
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// Fail ONLY on the referral hold receipt in partnerSpace, letting PaidLegs return-key lookup succeed.
		_, err := r.product.originLegs(ctx, failCollectionTx{ReadTransaction: tx, substr: partnerSpace, err: errRail},
			moneymodule.Payment{ID: "pi_BadRefHold000001", Captured: 2500, Currency: "EUR", Live: true})
		require.ErrorIs(t, err, errRail)
		return nil
	}))
	// packGrantHook Apply redeemPrivate error branch.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spaceg", "in_rh")
		require.NoError(t, err)
		lot.ID = "in_rh_priv_err"
		err = grantHook.Apply(ctx, tx, hostedfundingdal.Decision[packGrantState]{
			State: packGrantState{
				purchase:      lot,
				redeemPrivate: func(dal.ReadwriteTransaction) error { return errRail },
			},
		}, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)
		return nil
	}))
}

type failCollectionDB struct {
	dal.DB
	substr string
	err    error
}

func (d failCollectionDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, failCollectionTx{ReadTransaction: tx, substr: d.substr, err: d.err})
	}, opts...)
}

type failCollectionTx struct {
	dal.ReadTransaction
	substr string
	err    error
}

func (t failCollectionTx) Get(ctx context.Context, r record.Record) error {
	if r.Key() != nil && containsSubstr(r.Key().String(), t.substr) {
		return t.err
	}
	return t.ReadTransaction.Get(ctx, r)
}

func (t failCollectionTx) GetMulti(ctx context.Context, recs []record.Record) error {
	for _, r := range recs {
		if r.Key() != nil && containsSubstr(r.Key().String(), t.substr) {
			return t.err
		}
	}
	return t.ReadTransaction.GetMulti(ctx, recs)
}

func containsSubstr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestRefundRequestAndReferralFullCoverage(t *testing.T) {
	r := newProductRig(t)
	ctx := t.Context()

	// refundRequestHook direct branches.
	reqHook := r.product.refundRequestHook()
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		// Non-EUR currency
		_, err := reqHook.Load(ctx, tx, moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindUndeliveredShow}},
			Payment: moneymodule.Payment{ID: "pi_Cur0000000000001", Currency: "USD", Captured: 1000, Live: true},
		})
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		// planAutoRefundQuota DB Get error
		_, err = planAutoRefundQuota(ctx, errReadTx{ReadTransaction: tx, err: errRail}, "spaceq", r.now)
		require.ErrorIs(t, err, errRail)
		// Apply writeAutoRefundQuota error
		err = reqHook.Apply(ctx, errWriteTx{ReadwriteTransaction: tx, setErr: errRail}, moneymodule.Quoted[refundRequestState]{
			State: refundRequestState{writeQuota: true, quota: autoRefundQuota{spaceKey: dal4qnastage.NewSpaceRecordKey("spaceq"), createSpace: true}},
		}, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)
		return nil
	}))

	// Invalid SpaceDbo.AutoRefunds entry -> ErrInvalidRefundTarget.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("spacebadq"), &dbo4qnastage.SpaceDbo{
			AutoRefunds: map[string]int{"not-a-month": 1},
		}))
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := planAutoRefundQuota(ctx, tx, "spacebadq", r.now)
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		return nil
	}))

	// loadUndeliveredShowRefund branches: DB err, ineligible show, already declared, captured==0.
	const spU = coretypes.SpaceID("spaceu")
	end := r.now.Add(-time.Minute)
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		// Ineligible show (wrong state)
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spU, ShowID: "inelig"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStatePlanning,
		})); err != nil {
			return err
		}
		// Already declared refund
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spU, ShowID: "declared"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, EndedAt: &end,
			Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 1900, Currency: "EUR"},
			Charge: &dbo4qnastage.ShowCharge{ID: "dc_d", State: "paid"},
			Refund: &dbo4qnastage.ShowRefund{Reason: "not_delivered", State: "declared"},
		})); err != nil {
			return err
		}
		// Valid undelivered show for Captured == 0 check
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spU, ShowID: "zero"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, EndedAt: &end,
			Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 1900, Currency: "EUR"},
			Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeNone},
			Charge: &dbo4qnastage.ShowCharge{ID: "dc_z", State: "paid"},
		}))
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		baseIn := func(showID string, captured int64) moneymodule.RequestIn {
			return moneymodule.RequestIn{
				Action: capabilities.Action{Refs: map[string]string{"kind": RefundKindUndeliveredShow, "space": string(spU), "show": showID}},
				Payment: moneymodule.Payment{
					ID: "pi_UndelivCov000001", Currency: "EUR", Captured: captured, Live: true,
					Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeySpace: string(spU), stripemeta.KeyRef: "show:" + showID},
				},
			}
		}
		_, err := reqHook.Load(ctx, errReadTx{ReadTransaction: tx, err: errRail}, baseIn("zero", 1900))
		require.ErrorIs(t, err, errRail)
		_, err = reqHook.Load(ctx, tx, baseIn("inelig", 1900))
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		_, err = reqHook.Load(ctx, tx, baseIn("declared", 1900))
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		_, err = reqHook.Load(ctx, tx, baseIn("zero", 0))
		require.ErrorIs(t, err, ErrNothingToRefund)
		// Missing show with valid payment metadata -> ErrInvalidRefundTarget.
		_, err = reqHook.Load(ctx, tx, baseIn("absent", 1900))
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		// isProvablyUndelivered branches: demo (claimed vs unclaimed), streaming (complete <10m).
		require.True(t, isProvablyUndelivered(&dbo4qnastage.ShowDbo{Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}}))
		require.False(t, isProvablyUndelivered(&dbo4qnastage.ShowDbo{Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}, DemoClaimID: "c1"}))
		live := end.Add(-5 * time.Minute)
		require.True(t, isProvablyUndelivered(&dbo4qnastage.ShowDbo{
			State: dbo4qnastage.ShowStateEnded, LiveAt: &live, EndedAt: &end,
			Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo},
			Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeRTMP, Measurement: "complete", Intervals: []dbo4qnastage.StreamInterval{{Start: live, Stop: &end}}},
		}))
		return nil
	}))

	// loadPackRefund branches: DB err, ineligible (pi mismatch), QuoteReturn err (expired), PayingSpaceID=="" fallback (cached & scope.SpaceID), PaidLegs err, quota limit err, ApplyReturn err.
	r.grantPack("spacep", "payer", "ord_p1", "in_p1", "pi_PackReqCov000001", "qnastage_pack5_2500", 2500)
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		in := moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindPack, "space": "spacep", "payer": "payer", "purchase": "in_p1"}},
			Payment: moneymodule.Payment{ID: "pi_PackReqCov000001", Currency: "EUR", Captured: 2500, Live: true},
		}
		// readScoped DB err
		_, err := reqHook.Load(ctx, errReadTx{ReadTransaction: tx, err: errRail}, in)
		require.ErrorIs(t, err, errRail)
		// PaymentID mismatch
		bad := in
		bad.Payment.ID = "pi_OtherPack0000001"
		_, err = reqHook.Load(ctx, tx, bad)
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		// PaidLegs error (wrong live flag)
		badLive := in
		badLive.Payment.Live = false
		_, err = reqHook.Load(ctx, tx, badLive)
		require.Error(t, err)
		return nil
	}))
	// PayingSpaceID == "" fallback to cached target, then fallback to scope.SpaceID, plus quota limit + ApplyReturn conflict + QuoteReturn err.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spacep", "in_p1")
		require.NoError(t, err)
		lot.PayingSpaceID = ""
		return writeOne(ctx, tx, lot)
	}))
	r.product.targets.Store("pi_PackReqCov000001", hostedTarget{found: true, entitleSpace: "spacep", payingSpace: "personalpayer", purchaseID: "in_p1"})
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		in := moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindPack, "space": "spacep", "payer": "payer", "purchase": "in_p1"}},
			Payment: moneymodule.Payment{ID: "pi_PackReqCov000001", Currency: "EUR", Captured: 2500, Live: true},
		}
		q, err := reqHook.Load(ctx, tx, in)
		require.NoError(t, err)
		require.Equal(t, int64(2500), q.Quote.Minor)
		// Delete cached target -> falls back to scope.SpaceID.
		r.product.targets.Delete("pi_PackReqCov000001")
		q, err = reqHook.Load(ctx, tx, in)
		require.NoError(t, err)
		require.Equal(t, int64(2500), q.Quote.Minor)
		return nil
	}))
	// Quota reached on pack refund.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("spacep"), &dbo4qnastage.SpaceDbo{
			AutoRefunds: map[string]int{r.now.UTC().Format("2006-01"): MaxAutoRefundsPerMonth},
		}))
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		in := moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindPack, "space": "spacep", "payer": "payer", "purchase": "in_p1"}},
			Payment: moneymodule.Payment{ID: "pi_PackReqCov000001", Currency: "EUR", Captured: 2500, Live: true},
		}
		_, err := reqHook.Load(ctx, tx, in)
		require.ErrorIs(t, err, ErrAutoRefundLimitReached)
		return nil
	}))
	// Clear quota, add mismatched Pending -> ApplyReturn error, then add reserved show -> QuoteReturn error.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spacep", "in_p1")
		require.NoError(t, err)
		if err := tx.Delete(ctx, dal4qnastage.NewSpaceRecordKey("spacep")); err != nil {
			return err
		}
		lot.Pending = &s.Quote{Revision: "1", RefundCents: 1, Remaining: 1}
		return writeOne(ctx, tx, lot)
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		in := moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindPack, "space": "spacep", "payer": "payer", "purchase": "in_p1"}},
			Payment: moneymodule.Payment{ID: "pi_PackReqCov000001", Currency: "EUR", Captured: 2500, Live: true},
		}
		_, err := reqHook.Load(ctx, tx, in)
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		return nil
	}))
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spacep", "in_p1")
		require.NoError(t, err)
		lot.Pending = nil
		lot.Uses = append(lot.Uses, s.Use{ShowID: "reserved1", Delivered: false})
		return writeOne(ctx, tx, lot)
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		in := moneymodule.RequestIn{
			Action:  capabilities.Action{Refs: map[string]string{"kind": RefundKindPack, "space": "spacep", "payer": "payer", "purchase": "in_p1"}},
			Payment: moneymodule.Payment{ID: "pi_PackReqCov000001", Currency: "EUR", Captured: 2500, Live: true},
		}
		_, err := reqHook.Load(ctx, tx, in)
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		return nil
	}))

	// Referral coverage: self-referral by UID, free show -> OutcomeNoCommission, tiny amount -> OutcomeNoCommission, needRecord==false replay.
	// 1. Free show grant -> OutcomeNoCommission via ActionReferralCommission.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: "spacep", ShowID: "freeshow"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, EndedAt: &end, PurchaseID: GrantIDPrefix + "grant1",
		}))
	}))
	res, err := r.runner.RunAction(ctx, ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: "spacep", ShowID: "freeshow"}, partnerSpace))
	require.NoError(t, err)
	require.Equal(t, OutcomeNoCommission, res.RecordOutcome)

	// 2. Self-referral by UID (referrer == payer) is filtered by FixedCodeRecording -> ErrNoReferrer.
	cSelf := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: referrerCode("payer"), ReferrerID: "payer", At: r.now.Add(-time.Hour)}
	r.refs.rec = referral4invitus.Record{FixedAt: r.now, Fixed: &cSelf, Candidates: []referral4invitus.Candidate{cSelf}}
	r.grantPack("spacep", "payer", "ord_self", "in_self", "pi_SelfRef000000001", "qnastage_pack5_2500", 2500)
	r.deliverShows("spacep", "in_self", "selfshow")
	_, err = r.runner.RunAction(ctx, ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: "spacep", ShowID: "selfshow"}, partnerSpace))
	require.ErrorIs(t, err, ErrNoReferrer)

	// Restore partner referrer, test amount==0 (RateBP too low for tiny base -> OutcomeNoCommission) and needRecord==false.
	r.refs.rec = fixedReferrer(r.now.Add(-time.Hour))
	tinyProd, err := NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       r.store,
		GrantSource: r.product.cfg.GrantSource,
		Offers:      r.offers,
		Stripe:      r.stripe,
		Disputes:    r.stripe,
		Referrals: &ReferralHoldConfig{
			Referrals:      testReferralConfig(r.refs),
			Spaces:         r.spaces,
			RateBP:         1, // 0.01% of 5 = 0
			HoldDays:       14,
			DurationMonths: 12,
		},
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	// Seed a tiny paid pack (5 cents / 5 units = 1 cent/unit * 1bp = 0).
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, "spacep", "in_self")
		require.NoError(t, err)
		lot.Offer.PaidCents = 5
		lot.Offer.SingleCents = 1
		return writeOne(ctx, tx, lot)
	}))
	tinyRunner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: r.hostedStore.Database(), Tasks: &fakeTaskQueue{}, Now: func() time.Time { return r.now }})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: stripeevents.NewRegistry(), Runner: tinyRunner}, tinyProd.Capability))
	res, err = tinyRunner.RunAction(ctx, ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: "spacep", ShowID: "selfshow"}, partnerSpace))
	require.NoError(t, err)
	require.Equal(t, OutcomeNoCommission, res.RecordOutcome)
	// Test needRecord == false (ReferralHolds already contains same showID, plus another showID for loop coverage).
	r.grantPack("spacep", "payer", "ord_same", "in_same", "pi_SameRefShow00001", "qnastage_pack5_2500", 2500)
	r.deliverShows("spacep", "in_same", "sameshow")
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, purchaseKey("spacep", "in_same"), []update.Update{
			update.ByFieldName("referralHolds", []dbo4qnastage.PurchaseReferralHold{
				{EarningID: ReferralEarningID("spacep", "othershow"), BeneficiarySpaceID: partnerSpace, ShowID: "othershow"},
				{EarningID: ReferralEarningID("spacep", "sameshow"), BeneficiarySpaceID: partnerSpace, ShowID: "sameshow"},
			}),
		})
	}))
	res, err = r.runner.RunAction(ctx, ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: "spacep", ShowID: "sameshow"}, partnerSpace))
	require.NoError(t, err)
	require.Equal(t, OutcomeReferralHeld, res.RecordOutcome)
}
