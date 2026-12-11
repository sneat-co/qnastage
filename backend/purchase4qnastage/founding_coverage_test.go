package purchase4qnastage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type pcFaultDB struct {
	dal.DB
	getErrAt    int
	gets        int
	updateErrAt int
	updates     int
	queryErr    error
	getErr      error
	setErr      error
	updateErr   error
}

func (d *pcFaultDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, &pcFaultTx{ReadTransaction: tx, parent: d})
	}, opts...)
}

func (d *pcFaultDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, &pcFaultRWTx{ReadwriteTransaction: tx, parent: d})
	}, opts...)
}

type pcFaultTx struct {
	dal.ReadTransaction
	parent *pcFaultDB
}

func (t *pcFaultTx) Get(ctx context.Context, r record.Record) error {
	t.parent.gets++
	if t.parent.getErr != nil && (t.parent.getErrAt == 0 || t.parent.gets == t.parent.getErrAt) {
		return t.parent.getErr
	}
	return t.ReadTransaction.Get(ctx, r)
}
func (t *pcFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.parent.queryErr != nil {
		return nil, t.parent.queryErr
	}
	return t.ReadTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

type pcFaultRWTx struct {
	dal.ReadwriteTransaction
	parent *pcFaultDB
}

func (t *pcFaultRWTx) Get(ctx context.Context, r record.Record) error {
	t.parent.gets++
	if t.parent.getErr != nil && (t.parent.getErrAt == 0 || t.parent.gets == t.parent.getErrAt) {
		return t.parent.getErr
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}
func (t *pcFaultRWTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.parent.queryErr != nil {
		return nil, t.parent.queryErr
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
func (t *pcFaultRWTx) Set(ctx context.Context, r record.Record) error {
	if t.parent.setErr != nil {
		return t.parent.setErr
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}
func (t *pcFaultRWTx) Update(ctx context.Context, k *record.Key, ups []update.Update, pre ...dal.Precondition) error {
	t.parent.updates++
	if t.parent.updateErr != nil && (t.parent.updateErrAt == 0 || t.parent.updates == t.parent.updateErrAt) {
		return t.parent.updateErr
	}
	return t.ReadwriteTransaction.Update(ctx, k, ups, pre...)
}

type pcStubSessionReader struct {
	sess stripeplumbing.RetrievedSession
	err  error
}

func (r pcStubSessionReader) GetCheckoutSession(context.Context, string) (stripeplumbing.RetrievedSession, error) {
	return r.sess, r.err
}

type pcStubSessionHook struct {
	fetchVal any
	fetchErr error
	loadVal  any
	loadErr  error
	applyErr error
}

func (h pcStubSessionHook) FetchSession(context.Context, capabilities.Event, stripeplumbing.SetupSession) (any, error) {
	return h.fetchVal, h.fetchErr
}
func (h pcStubSessionHook) LoadWithFetched(context.Context, dal.ReadTransaction, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any) (any, error) {
	return h.loadVal, h.loadErr
}
func (h pcStubSessionHook) Load(context.Context, dal.ReadTransaction, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]) (any, error) {
	return h.loadVal, h.loadErr
}
func (h pcStubSessionHook) Apply(context.Context, dal.ReadwriteTransaction, any, *capabilities.Draft, capabilities.Effects) error {
	return h.applyErr
}

type pcResolveSpaces struct {
	spaces map[string]string
	err    error
}

func (s pcResolveSpaces) Resolve(_ context.Context, uid string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	sp, ok := s.spaces[uid]
	if !ok {
		return "", record.ErrRecordNotFound
	}
	return sp, nil
}

func TestProductFoundingCoverageBranches(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	now := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout: foundingCheckoutStub{},
		DB:       db,
		Scope:    "test",
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: now,
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(ctx, db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, now()))

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_cov"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"u1": "sp1"}})
	require.NoError(t, err)
	q := &fakeTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: now})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := NewStore(db, &paymentPorts{at: now()}, now)
	require.NoError(t, err)
	moneyStripe := newFakeStripe()

	// Exercise NewProduct with Subscriptions==nil, CheckoutVerifier!=nil, Founding!=nil, FoundingSessions!=nil -> onCombinedCheckoutSessionRoute!
	amtTotal := int64(25000)
	liveFalse := false
	sessReader := pcStubSessionReader{
		sess: stripeplumbing.RetrievedSession{
			ID: "cs_comb_1", Mode: "payment", PaymentStatus: "unpaid", PaymentIntent: "pi_comb_1",
			AmountTotal: &amtTotal, Currency: "eur", Livemode: &liveFalse,
		},
	}
	packVerifier := stubPackCheckoutVerifier{payFn: func(string, string) (stripeplumbing.TestHostedPayment, error) {
		return stripeplumbing.TestHostedPayment{}, nil
	}}
	// Empty GrantSource{Store: nil} with CheckoutVerifier returns error from hostedfundingdal.OtherSessionsHook (product.go:214).
	_, err = NewProduct(ProductConfig{
		Scope: "test", Store: store, Offers: mapOffers{}, Stripe: moneyStripe, Disputes: moneyStripe,
		GrantSource:      &hostedfundingdal.GrantSource{},
		CheckoutVerifier: packVerifier,
		Founding:         fmSvc,
		FoundingSessions: sessReader,
		Now:              now,
	})
	require.Error(t, err)

	// Invalid FoundingReferrals fails ReferralCommissionRoute (product.go:272).
	_, err = NewProduct(ProductConfig{
		Scope: "test", Store: store, Offers: mapOffers{}, Stripe: moneyStripe, Disputes: moneyStripe,
		Founding:          fmSvc,
		FoundingReferrals: &founding4qnastage.ReferralHoldConfig{},
		Now:               now,
	})
	require.Error(t, err)

	// Valid combined checkout session route + FoundingReferrals override!
	customRef := &founding4qnastage.ReferralHoldConfig{
		Referrals: referral4invitus.Config{Store: fakeReferrals{}},
		Spaces:    pcResolveSpaces{spaces: map[string]string{"ref1": "sp_ref"}},
	}
	require.Equal(t, customRef, foundingRefConfig(ProductConfig{FoundingReferrals: customRef}))
	require.Nil(t, foundingRefConfig(ProductConfig{}))

	prodComb, err := NewProduct(ProductConfig{
		Scope: "test", Store: store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:      mapOffers{}, Stripe: moneyStripe, Disputes: moneyStripe,
		CheckoutVerifier: packVerifier,
		Founding:         fmSvc, FoundingSessions: sessReader,
		FoundingReferrals: customRef,
		Runner:            runner, Now: now,
	})
	require.NoError(t, err)
	require.NotNil(t, prodComb)

	// Register prodComb and deliver a checkout.session.completed event to cover onCombinedCheckoutSessionRoute.
	regComb := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: regComb, Runner: runner}, prodComb.Capability))
	dispComb, err := stripeevents.New(stripeevents.Config{DB: db, Registry: regComb, Scope: "test", Tasks: q, Now: now})
	require.NoError(t, err)
	rawComb, _ := json.Marshal(map[string]any{
		"id": "cs_comb_1", "object": "checkout.session", "mode": "payment",
		"metadata": map[string]string{"product": ProductID, "scope": "test", "founding_order": "o1"},
	})
	_, err = dispComb.Dispatch(ctx, stripeevents.Event{
		ID: "evt_comb_route_1", Type: hostedfundingdal.CheckoutSessionEventTypes[0],
		Account: acct.ID, Object: rawComb, Created: now().Unix(),
	})
	require.NoError(t, err)

	// Cover compositeOtherSessionsHook directly (founding, pack, error branches, nil guards).
	packHook := pcStubSessionHook{fetchVal: "pf", fetchErr: nil, loadVal: "pl"}
	fHook := fmSvc.SettleCheckoutSessionHook(sessReader)
	combNilF := &compositeOtherSessionsHook{pack: packHook, founding: nil}
	_, err = combNilF.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{Metadata: map[string]string{"founding_order": "o1"}})
	require.Error(t, err)
	combNilAll := &compositeOtherSessionsHook{}
	_, err = combNilAll.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{})
	require.Error(t, err)

	comb := &compositeOtherSessionsHook{pack: packHook, founding: fHook}
	fv, err := comb.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{ID: "cs_comb_1", Mode: "payment", Metadata: map[string]string{"founding_order": "o1"}})
	require.NoError(t, err)
	pv, err := comb.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{})
	require.NoError(t, err)

	_, err = comb.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, "wrong-type")
	require.ErrorIs(t, err, s.ErrConflict)
	fl, err := comb.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, fv)
	require.NoError(t, err)
	pl, err := comb.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, pv)
	require.NoError(t, err)

	_, err = combNilAll.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, pv)
	require.ErrorIs(t, err, s.ErrConflict)

	// FetchSession & LoadWithFetched error propagation.
	combErr := &compositeOtherSessionsHook{
		pack:     pcStubSessionHook{fetchErr: errors.New("pf"), loadErr: errors.New("pl")},
		founding: fmSvc.SettleCheckoutSessionHook(pcStubSessionReader{err: errors.New("ff")}),
	}
	_, err = combErr.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{Mode: "payment", Metadata: map[string]string{"founding_order": "o1"}})
	require.Error(t, err)
	_, err = combErr.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{})
	require.Error(t, err)
	_, err = combErr.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, taggedSessionValue{founding: true, inner: "bad"})
	require.Error(t, err)
	_, err = combErr.LoadWithFetched(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, pv)
	require.Error(t, err)

	// Load & Apply paths.
	_, err = comb.Load(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{})
	require.NoError(t, err)
	_, err = combErr.Load(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{Fetched: stripeplumbing.SetupSession{Metadata: map[string]string{"founding_order": "o1"}}})
	require.Error(t, err)
	_, err = combErr.Load(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{})
	require.Error(t, err)
	_, err = combNilAll.Load(ctx, nil, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{})
	require.ErrorIs(t, err, s.ErrConflict)

	require.ErrorIs(t, comb.Apply(ctx, nil, "wrong", nil, capabilities.Effects(nil)), s.ErrConflict)
	require.NoError(t, comb.Apply(ctx, nil, fl, nil, capabilities.Effects(nil)))
	require.NoError(t, comb.Apply(ctx, nil, pl, nil, capabilities.Effects(nil)))
	require.ErrorIs(t, combNilAll.Apply(ctx, nil, pl, nil, capabilities.Effects(nil)), s.ErrConflict)

	// Cover compositeBatchPolicyHook & policyHook non-founding + error branches.
	resOrd, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "sp1",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "backer",
		BillingCountry: "IE", SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	_, err = fmSvc.SettleFoundingOrder(ctx, founding4qnastage.SettlementInput{
		SpaceID: "sp1", OrderID: resOrd.Order.OrderID, PaymentID: "pi_bpf10000001",
		Currency: "EUR", AmountMinor: 25000, PaidAt: now(),
	})
	require.NoError(t, err)

	// Seed a non-founding pack purchase for policyHook non-founding path in compositeBatchPolicyHook.
	fdb := &pcFaultDB{DB: db}
	storeNoGrant, err := NewStore(fdb, &paymentPorts{at: now()}, now)
	require.NoError(t, err)
	prodNoGrant, err := NewProduct(ProductConfig{
		Scope: "test", Store: storeNoGrant, Offers: mapOffers{}, Stripe: moneyStripe, Disputes: moneyStripe, Founding: fmSvc, Now: now,
	})
	require.NoError(t, err)

	// resolvePaymentTarget without GrantSource (line 905) and founding OriginLegs (line 1102).
	err = prodNoGrant.resolvePaymentTarget(ctx, moneymodule.Payment{ID: "pi_bpf10000001", Metadata: map[string]string{"space": "sp1"}}, false)
	require.NoError(t, err)
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, _, err := founding4qnastage.OriginLegs(ctx, tx, "sp1", moneymodule.Payment{ID: "pi_bpf10000001", Currency: "EUR", Captured: 25000, Metadata: map[string]string{"space": "sp1"}})
		return err
	}))
	// Test originLegs on prodNoGrant directly: error & found branches.
	fdb.getErr = errors.New("get fail")
	_, err = prodNoGrant.originLegs(ctx, &pcFaultTx{ReadTransaction: nil, parent: fdb}, moneymodule.Payment{ID: "pi_bpf10000001", Currency: "EUR", Captured: 25000, Metadata: map[string]string{"space": "sp1"}})
	require.Error(t, err)
	fdb.getErr = nil

	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		orig, err := prodNoGrant.originLegs(ctx, tx, moneymodule.Payment{ID: "pi_bpf10000001", Currency: "EUR", Captured: 25000, Metadata: map[string]string{"space": "sp1"}})
		require.NoError(t, err)
		require.Equal(t, "sp1", orig.Header.SpaceID)
		return nil
	}))

	// BatchPolicyHook Load/Apply with founding + non-founding + tx errors.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(purchaseKey("sp2", "inv_nf"), &dbo4qnastage.PurchaseDbo{
			OrderID: "ord_nf", PaymentID: "pi_nf", Currency: "EUR", Units: 1, PaidCents: 1000,
			PayerUserID: "u2", OfferVersion: s.OfferSoloV1, Plan: "single",
		}))
	}))
	bpHook := prodComb.compositeBatchPolicyHook(fmSvc)
	prodComb.targets.Store("pi_nf", hostedTarget{found: true, entitleSpace: "sp2", payingSpace: "sp2", purchaseID: "inv_nf"})
	states := []moneymodule.PaymentState{
		{SpaceID: "sp1", PaymentID: "pi_bpf10000001", Captured: 25000, OutsideOut: 25000, DisputeLost: true, Metadata: map[string]string{"space": "sp1"}},
		{SpaceID: "sp2", PaymentID: "pi_nf", Captured: 1000, TargetOut: 1000, Metadata: map[string]string{"space": "sp2", "purchase": "inv_nf"}},
	}
	var stAny any
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		stAny, err = bpHook.Load(ctx, tx, states)
		return err
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bpHook.Apply(ctx, tx, stAny, nil, capabilities.Effects(nil))
	}))

	// Error branches in compositeBatchPolicyHook Load & Apply (including 455, 465, 483).
	fdb.getErr = errors.New("tx get boom")
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := bpHook.Load(ctx, tx, states)
		return err
	}))
	// Fail PolicyLoadForSpaceTx (getErrAt=2: 1st get in ResolvePaymentMembershipTx, 2nd get inside PolicyLoadForSpaceTx).
	fdb.getErrAt = 2
	fdb.gets = 0
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := bpHook.Load(ctx, tx, states[:1])
		return err
	}))
	// Fail regHook.Load on nonFounding (getErrAt=2: sp2 SpaceDbo miss then purchaseKey read error).
	fdb.getErrAt = 2
	fdb.gets = 0
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := bpHook.Load(ctx, tx, states[1:])
		return err
	}))
	fdb.getErr = nil
	fdb.getErrAt = 0

	// Fail Apply on founding (setErr -> 477) and then on nonFounding (updateErr only -> 483).
	fdb.setErr = errors.New("tx set boom")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bpHook.Apply(ctx, tx, stAny, nil, capabilities.Effects(nil))
	}))
	fdb.setErr = nil
	fdb.updateErr = errors.New("tx update boom")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bpHook.Apply(ctx, tx, stAny, nil, capabilities.Effects(nil))
	}))
	fdb.updateErr = nil

	// Exercise single-payment policyHook inside NewProduct (product.go:151-165) via moneymodule charge.dispute.created event on regComb.
	moneyStripe.payments["pi_bpf10000001"] = moneymodule.Payment{
		ID: "pi_bpf10000001", Captured: 25000, Currency: "EUR", CreatedAt: now(),
		Metadata: map[string]string{"space": "sp1", "entitlement_space": "sp1"},
	}
	rawDispF, _ := json.Marshal(map[string]any{
		"id": "dp_f_1", "object": "dispute", "payment_intent": "pi_bpf10000001", "amount": 25000, "currency": "eur", "status": "needs_response",
		"metadata": map[string]string{"product": ProductID, "scope": "test"},
	})
	_, err = dispComb.Dispatch(ctx, stripeevents.Event{
		ID: "evt_disp_f1", Type: "charge.dispute.created", Account: acct.ID, Object: rawDispF, Created: now().Unix(),
	})
	require.NoError(t, err)

	moneyStripe.payments["pi_nf"] = moneymodule.Payment{
		ID: "pi_nf", Captured: 1000, Currency: "EUR", CreatedAt: now(),
		Metadata: map[string]string{"space": "sp2", "purchase": "inv_nf"},
	}
	prodComb.targets.Store("pi_nf", hostedTarget{found: true, entitleSpace: "sp2", payingSpace: "sp2", purchaseID: "inv_nf"})
	rawDispNF, _ := json.Marshal(map[string]any{
		"id": "dp_nf_1", "object": "dispute", "payment_intent": "pi_nf", "amount": 1000, "currency": "eur", "status": "needs_response",
		"metadata": map[string]string{"product": ProductID, "scope": "test"},
	})
	_, _ = dispComb.Dispatch(ctx, stripeevents.Event{
		ID: "evt_disp_nf1", Type: "charge.dispute.created", Account: acct.ID, Object: rawDispNF, Created: now().Unix(),
	})
	// Also test policyHook Load error when DB fails during single-payment Load (154) using fdb.
	for attempt := 1; attempt <= 5; attempt++ {
		rawDispErr, _ := json.Marshal(map[string]any{
			"id": fmt.Sprintf("dp_err_%d", attempt), "object": "dispute", "payment_intent": "pi_bpf10000001", "amount": 25000, "currency": "eur", "status": "lost",
			"metadata": map[string]string{"product": ProductID, "scope": "test"},
		})
		fdbDispErr := &pcFaultDB{DB: db, getErr: errors.New("disp load err"), getErrAt: attempt}
		storeDispErr, _ := NewStore(fdbDispErr, &paymentPorts{at: now()}, now)
		prodDispErr, _ := NewProduct(ProductConfig{
			Scope: "test", Store: storeDispErr, Offers: mapOffers{}, Stripe: moneyStripe, Disputes: moneyStripe, Founding: fmSvc, Now: now,
		})
		regDE := stripeevents.NewRegistry()
		runnerDE, _ := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: fdbDispErr, Tasks: q, Now: now})
		require.NoError(t, capabilities.Register(capabilities.Routes{Events: regDE, Runner: runnerDE}, prodDispErr.Capability))
		dispDE, _ := stripeevents.New(stripeevents.Config{DB: fdbDispErr, Registry: regDE, Scope: "test", Tasks: q, Now: now})
		_, _ = dispDE.Dispatch(ctx, stripeevents.Event{
			ID: fmt.Sprintf("evt_disp_err_%d", attempt), Type: "charge.dispute.created", Account: acct.ID, Object: rawDispErr, Created: now().Unix(),
		})
	}
}

func TestLateSoldOutReferralTasksAndRefunds(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	now := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
	store, err := NewStore(db, &paymentPorts{at: now()}, now)
	require.NoError(t, err)
	q := &fakeTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: now})
	require.NoError(t, err)
	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		DB: db, Scope: "test", SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) { return true, nil }), Now: now,
	})
	require.NoError(t, err)
	p := &Product{cfg: ProductConfig{Store: store, Founding: fmSvc, Now: now}}

	// Register ActionRefundRequest & ActionReferralCommission plus unwired/wired tasks on dedicated runners.
	var hookErr error
	spaces := &pcResolveSpaces{spaces: map[string]string{"ref_u": "sp_ben", "self_u": "sp1"}}
	cfgRef := &founding4qnastage.ReferralHoldConfig{Spaces: spaces}
	execTask := func(task capabilities.Task, effect, id string, refs map[string]string) (exactlyonce.Result, error) {
		tq := &fakeTaskQueue{}
		tr, rErr := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: tq, Now: now})
		require.NoError(t, rErr)
		pid := "t_" + id
		seedAct := capabilities.OnAction("seed_"+id, nil, capabilities.HookFuncs(
			func(context.Context, dal.ReadTransaction, capabilities.Message[exactlyonce.Action, any]) (any, error) {
				return nil, nil
			},
			func(ctx context.Context, _ dal.ReadwriteTransaction, _ any, _ *capabilities.Draft, fx capabilities.Effects) error {
				return fx.Enqueue(ctx, effect, 0, refs)
			},
		))
		capProd, pErr := capabilities.NewProduct(capabilities.Spec{
			ID:      pid,
			Actions: []capabilities.ActionRoute{seedAct},
			Tasks:   []capabilities.Task{task},
		})
		require.NoError(t, pErr)
		require.NoError(t, capabilities.Register(capabilities.Routes{Runner: tr}, capProd))
		_, sErr := tr.RunAction(ctx, exactlyonce.Action{ID: hashActionID("sd", id), Product: pid, Type: "seed_" + id})
		require.NoError(t, sErr)
		tsk, ok := tq.pop()
		require.True(t, ok)
		return tr.Run(ctx, tsk.Ref)
	}
	runTask := func(task capabilities.Task, id string, refs map[string]string) (exactlyonce.Result, error) {
		return execTask(task, founding4qnastage.EffectLateSoldOutRefund, id, refs)
	}
	runRefTask := func(task capabilities.Task, id string, refs map[string]string) (exactlyonce.Result, error) {
		return execTask(task, founding4qnastage.EffectFoundingReferral, id, refs)
	}

	resUnw, err := runTask(p.lateSoldOutRefundTask(nil), "lso_unw", nil)
	require.NoError(t, err)
	require.Equal(t, "unwired", resUnw.RecordOutcome)

	capAct, err := capabilities.NewProduct(capabilities.Spec{
		ID: ProductID,
		Actions: []capabilities.ActionRoute{
			capabilities.OnAction(moneymodule.ActionRefundRequest, nil, capabilities.HookFuncs(
				func(context.Context, dal.ReadTransaction, capabilities.Message[exactlyonce.Action, any]) (any, error) {
					return nil, hookErr
				},
				func(context.Context, dal.ReadwriteTransaction, any, *capabilities.Draft, capabilities.Effects) error {
					return nil
				},
			)),
			capabilities.OnAction(founding4qnastage.ActionReferralCommission, nil, capabilities.HookFuncs(
				func(context.Context, dal.ReadTransaction, capabilities.Message[exactlyonce.Action, any]) (any, error) {
					return nil, hookErr
				},
				func(context.Context, dal.ReadwriteTransaction, any, *capabilities.Draft, capabilities.Effects) error {
					return nil
				},
			)),
		},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Runner: runner}, capAct))

	hookErr = exactlyonce.ErrRefused
	resLSO, err := runTask(p.lateSoldOutRefundTask(runner), "lso_ref", map[string]string{"order": "o_r", "pi": "pi1", "mode": "test", "account": "acct_1", "space": "sp1"})
	require.NoError(t, err)
	require.Equal(t, "refused", resLSO.RecordOutcome)

	hookErr = errors.New("boom")
	resLSOErr, err := runTask(p.lateSoldOutRefundTask(runner), "lso_err", map[string]string{"order": "o_e", "pi": "pi1", "mode": "test", "account": "acct_1", "space": "sp1"})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeExecuting, resLSOErr.Outcome)

	hookErr = nil
	resLSO, err = runTask(p.lateSoldOutRefundTask(runner), "lso_ok", map[string]string{"order": "o_ok", "pi": "pi1", "mode": "test", "account": "acct_1", "space": "sp1"})
	require.NoError(t, err)
	require.Equal(t, string(exactlyonce.OutcomeProcessed), resLSO.RecordOutcome)

	resRefUnw, err := runRefTask(p.foundingReferralDispatchTask(nil, runner), "ref_unw", nil)
	require.NoError(t, err)
	require.Equal(t, "unwired", resRefUnw.RecordOutcome)

	refTask := p.foundingReferralDispatchTask(cfgRef, runner)
	for i, tc := range []struct {
		refs map[string]string
		want string
	}{
		{map[string]string{}, "invalid"},
		{map[string]string{"space": "sp1", "order": "o1", "referrer": "missing"}, "referrer_gone"},
		{map[string]string{"space": "sp1", "order": "o1", "referrer": "self_u"}, "no_commission"},
	} {
		v, callErr := runRefTask(refTask, fmt.Sprintf("ref_c_%d", i), tc.refs)
		require.NoError(t, callErr)
		require.Equal(t, tc.want, v.RecordOutcome)
	}
	spaces.err = errors.New("lookup fail")
	vLuErr, err := runRefTask(refTask, "ref_luerr", map[string]string{"space": "sp1", "order": "o1", "referrer": "ref_u"})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeExecuting, vLuErr.Outcome)
	spaces.err = nil

	hookErr = exactlyonce.ErrRefused
	v, err := runRefTask(refTask, "ref_ref", map[string]string{"space": "sp1", "order": "o1", "referrer": "ref_u"})
	require.NoError(t, err)
	require.Equal(t, "refused", v.RecordOutcome)

	hookErr = errors.New("ref fail")
	vFErr, err := runRefTask(refTask, "ref_ferr", map[string]string{"space": "sp1", "order": "o2", "referrer": "ref_u"})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeExecuting, vFErr.Outcome)

	hookErr = nil
	v, err = runRefTask(refTask, "ref_ok", map[string]string{"space": "sp1", "order": "o3", "referrer": "ref_u"})
	require.NoError(t, err)
	require.Equal(t, string(exactlyonce.OutcomeProcessed), v.RecordOutcome)

	// actionWork Load/Apply/Complete direct coverage.
	aw := actionWork{fn: func(context.Context, capabilities.TaskRef) (string, error) { return "ok", nil }}
	_, err = aw.Load(ctx, nil, capabilities.TaskRef{})
	require.NoError(t, err)
	require.NoError(t, aw.Apply(ctx, nil, capabilities.TaskRef{}, nil, nil, capabilities.Effects(nil)))
	d := &capabilities.Draft{}
	require.NoError(t, aw.Complete(ctx, nil, capabilities.TaskRef{}, "done", d, capabilities.Effects(nil)))
	require.Equal(t, "done", d.Outcome)

	// loadLateSoldOutRefund + loadPackRefund GrantSource==nil + refundRequestHook routing.
	fdb := &pcFaultDB{DB: db}
	rfHook := p.refundRequestHook()
	// Invalid refs.
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := rfHook.Load(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"kind": RefundKindLateSoldOut, "space": "sp1"}},
			Payment: moneymodule.Payment{ID: "pi1", Captured: 0, Metadata: map[string]string{"founding_order": ""}},
		})
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		// Not found order (using Metadata fallback for founding_order).
		_, err = rfHook.Load(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"kind": RefundKindLateSoldOut, "space": "sp1"}},
			Payment: moneymodule.Payment{ID: "pi1", Captured: 25000, Metadata: map[string]string{"founding_order": "ord_missing"}},
		})
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		return nil
	}))
	// DB read error on FoundingOrder.
	fdb.getErr = errors.New("tx get err")
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadLateSoldOutRefund(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"kind": RefundKindLateSoldOut, "space": "sp1", "order": "o1"}},
			Payment: moneymodule.Payment{ID: "pi1", Captured: 25000},
		})
		return err
	}))
	fdb.getErr = nil

	// Seed order wrong status -> error; then OrderLateSoldOut -> ok!
	oKey := dal4qnastage.NewFoundingOrderKey("sp1", "ord_lso")
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(oKey, &dbo4qnastage.FoundingOrderDbo{
			OrderID: "ord_lso", Status: founding4qnastage.OrderReserved, PaymentIntentID: "pi_lso",
		}))
	}))
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadLateSoldOutRefund(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"space": "sp1", "order": "ord_lso"}},
			Payment: moneymodule.Payment{ID: "pi_lso", Captured: 25000},
		})
		require.ErrorIs(t, err, ErrInvalidRefundTarget)
		return nil
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(oKey, &dbo4qnastage.FoundingOrderDbo{
			OrderID: "ord_lso", Status: founding4qnastage.OrderLateSoldOut, PaymentIntentID: "pi_lso",
		}))
	}))
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		qOut, err := p.loadLateSoldOutRefund(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"space": "sp1", "order": "ord_lso"}},
			Payment: moneymodule.Payment{ID: "pi_lso", Captured: 25000},
		})
		require.NoError(t, err)
		require.Equal(t, int64(25000), qOut.Quote.Minor)
		return nil
	}))

	// loadPackRefund with p.cfg.GrantSource == nil -> s.ErrInvalid (line 285).
	pack5, err := s.SelectOffer("pack5", "0")
	require.NoError(t, err)
	var bNilGS s.Book
	require.NoError(t, bNilGS.ApplySettlement(s.Settlement{
		OrderID: "ord_gs", ID: "inv_nilgs", PaymentID: "pi_gs",
		Scope: s.Scope{SpaceID: "sp1", PayerUserID: "u1"}, Offer: pack5,
		PaidAt: now(), Start: now(), End: now().AddDate(1, 0, 0),
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return writeOne(ctx, tx, bNilGS[0])
	}))
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadPackRefund(ctx, tx, moneymodule.RequestIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"space": "sp1", "payer": "u1", "purchase": "inv_nilgs"}},
			Payment: moneymodule.Payment{ID: "pi_gs", Captured: int64(pack5.PaidCents), Currency: "EUR"},
		})
		require.ErrorIs(t, err, s.ErrInvalid)
		return nil
	}))
}

func TestStoreHasPendingShowsAndSubscriptionsCoverage(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	fdb := &pcFaultDB{DB: db}
	now := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
	probe := &firstPurchasesProbe{}
	store, err := NewStore(fdb, &paymentPorts{at: now()}, now)
	require.NoError(t, err)
	store.WithFirstPurchases(probe)

	// store.go HasPendingShows (invalid spaceID, query error, false, true).
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := store.HasPendingShows(ctx, tx, "bad/space")
		require.ErrorIs(t, err, s.ErrInvalid)
		fdb.queryErr = errors.New("q err")
		_, err = store.HasPendingShows(ctx, tx, "sp1")
		require.Error(t, err)
		fdb.queryErr = nil
		pending, err := store.HasPendingShows(ctx, tx, "sp1")
		require.NoError(t, err)
		require.False(t, pending)
		return nil
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(purchaseKey("sp1", "inv_p1"), &dbo4qnastage.PurchaseDbo{
			OrderID: "o1", PaymentID: "pi1", PayerUserID: "u1", OfferVersion: s.OfferSoloV1, Plan: "pack1", Units: 1, Reserved: 1,
		}))
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		pending, err := store.HasPendingShows(ctx, tx, "sp1")
		require.NoError(t, err)
		require.True(t, pending)
		return nil
	}))

	// store.go line 248: ApplyPaid with DiscountCode == DiscountCodeFounding clears firstDiscountCode.
	sc := newStoreCase(t)
	sc.WithFirstPurchases(probe)
	solo5, _ := s.VersionedOffer(s.OfferSoloV1, "pack5")
	sc.auth.original.Offer = solo5
	sc.auth.original.DiscountCents = 2700
	sc.auth.original.DiscountCode = s.DiscountCodeFounding
	sc.purchase.Offer = solo5
	sc.purchase.DiscountCents = 2700
	sc.purchase.DiscountCode = s.DiscountCodeFounding
	require.NoError(t, sc.ApplyPaid(ctx, sc.auth.original, sc.paid, func(b *s.Book) error {
		*b = append(*b, sc.purchase)
		return nil
	}))
	require.Contains(t, probe.calls, sc.auth.original.Scope.PayerUserID+"||"+sc.auth.original.ID)

	// subscriptions.go pure helpers.
	p := &Product{cfg: ProductConfig{Store: store, Now: now, Subscriptions: &SubscriptionsConfig{}}}
	keepPrice := stripeplumbing.SubscriptionPrice{Price: "price_existing"}
	require.Equal(t, keepPrice, p.discountedInlinePrice(solo5, keepPrice, "month", 1, 500))
	keys, ok := removePeriodKey([]string{"a", "b"}, "c")
	require.False(t, ok)
	require.Len(t, keys, 2)
	c, d, code := foundingChargeAndDiscount(solo5, 20000) // ResolvePrice error branch
	require.Equal(t, solo5.PaidCents, c)
	require.Zero(t, d)
	require.Empty(t, code)
	require.Equal(t, "ent1", subEntitlementSpace(stripesubs.Start{Space: "s1", EntitlementSpace: "ent1"}))

	// resolveMemberFoundingSpaceTx / loadDiscountKeyAddTx / loadDiscountKeyReleaseTx all branches.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_nofm"), &dbo4qnastage.SpaceDbo{})))
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_paused"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_p", Tier: "backer", Status: founding4qnastage.StatusTerminatedVoluntaryRefund,
				ActiveDiscountedPeriodKeys: []string{"sp1/r1", "sp1/r2"},
			},
		})))
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_capfull"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_cap", Tier: "backer", DiscountBP: 2000, Status: founding4qnastage.StatusActive,
				ActiveDiscountedPeriodKeys: []string{"sp_capfull/a", "sp_capfull/b"},
			},
		})))
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_same"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_nofm"}))
	}))

	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// resolveMemberFoundingSpaceTx: invalid space, sp.Founding==nil, empty subscriberUID, UserExt not found, UserExt.FoundingSpaceID==entitleSpace.
		_, _, ok, err := resolveMemberFoundingSpaceTx(ctx, tx, "bad/id", "")
		require.NoError(t, err)
		require.False(t, ok)
		_, _, ok, err = resolveMemberFoundingSpaceTx(ctx, tx, "sp_nofm", "missing_u")
		require.NoError(t, err)
		require.False(t, ok)
		_, _, ok, err = resolveMemberFoundingSpaceTx(ctx, tx, "sp_nofm", "u_same")
		require.NoError(t, err)
		require.False(t, ok)

		// get error on SpaceDbo & UserExtDbo.
		fdb.getErr = errors.New("db err")
		_, _, _, err = resolveMemberFoundingSpaceTx(ctx, tx, "sp_nofm", "u_same")
		require.Error(t, err)
		fdb.getErrAt = 2
		fdb.gets = 0
		_, _, _, err = resolveMemberFoundingSpaceTx(ctx, tx, "sp_nofm", "u_same")
		require.Error(t, err)
		fdb.getErr = nil
		fdb.getErrAt = 0

		// loadDiscountKeyAddTx: empty periodKey, !ok, non-active status, cap reached.
		k, fm, err := loadDiscountKeyAddTx(ctx, tx, "sp_nofm", "", "")
		require.NoError(t, err)
		require.Nil(t, k)
		require.Nil(t, fm)
		_, _, err = loadDiscountKeyAddTx(ctx, tx, "sp_nofm", "", "k1")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyAddTx(ctx, tx, "sp_paused", "", "k1")
		require.ErrorIs(t, err, s.ErrConflict)

		// Active cap reached (subscriptions.go:289).
		_, _, err = loadDiscountKeyAddTx(ctx, tx, "sp_capfull", "", "k3")
		require.ErrorIs(t, err, s.ErrConflict)

		// loadDiscountKeyReleaseTx: empty periodKey, bad space, get not-found, no founding, period absent, empty subscriber, user missing, user get err, user FoundingSpaceID == entitleSpace (340).
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_paused", "", "")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "bad/id", "", "k")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_missing_none", "", "k")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_nofm", "", "k")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_nofm", "u_same", "missing_k")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_paused", "u_missing", "missing_k")
		require.NoError(t, err)
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_paused", "u_same", "missing_k")
		require.NoError(t, err)

		fdb.getErr = errors.New("rel get err")
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_paused", "u_same", "missing_k")
		require.Error(t, err)
		fdb.getErrAt = 2
		fdb.gets = 0
		_, _, err = loadDiscountKeyReleaseTx(ctx, tx, "sp_paused", "u_same", "missing_k")
		require.Error(t, err)
		fdb.getErr = nil
		fdb.getErrAt = 0
		return nil
	}))

	// Put UserExt pointing to sp_paused and release via fallback + update DiscountedSubWithdrawer branches.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_fallback"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_paused"})))
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewPurchaseKey("sp_paused", "ord_pack_1"), &dbo4qnastage.PurchaseDbo{OrderID: "pack"})))
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(subscriptionKey("sp_other", "r1"), &dbo4qnastage.SubscriptionDbo{
			StartRef: "r1", Gate: &dbo4qnastage.SubscriptionGateDbo{Approved: true, FoundingDiscountBP: 2000},
		})))
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(subscriptionKey("sp_paused", "r1"), &dbo4qnastage.SubscriptionDbo{
			StartRef: "r1", Gate: &dbo4qnastage.SubscriptionGateDbo{Approved: true, FoundingDiscountBP: 2000},
		})))
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_paused"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_p", Tier: "backer", Status: founding4qnastage.StatusTerminatedVoluntaryRefund,
				ActiveDiscountedPeriodKeys: []string{"badkey", "sp_paused/r1", "sp_other/r1", "sp_other/r1", "sp_other/missing_sub"},
			},
		}))
	}))
	w := DiscountedSubWithdrawer{}
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		k, fm, err := loadDiscountKeyReleaseTx(ctx, tx, "sp_nofm", "u_fallback", "sp_paused/r1")
		require.NoError(t, err)
		require.NotNil(t, k)
		require.NotNil(t, fm)

		// DiscountedSubWithdrawer: bad space, queryErr, normal run with non-sub_, malformed key, missing sub, SpaceDbo getErr, other sub getErr.
		st, err := w.LoadDiscountedApprovalsTx(ctx, tx, "bad/id")
		require.NoError(t, err)
		require.Nil(t, st)

		fdb.queryErr = errors.New("q err")
		_, err = w.LoadDiscountedApprovalsTx(ctx, tx, "sp_paused")
		require.Error(t, err)
		fdb.queryErr = nil

		st, err = w.LoadDiscountedApprovalsTx(ctx, tx, "sp_paused")
		require.NoError(t, err)
		require.NotNil(t, st)

		// SpaceDbo tx.Get error in LoadDiscountedApprovalsTx.
		fdb.getErr = errors.New("sp get err")
		fdb.getErrAt = 1
		fdb.gets = 0
		_, err = w.LoadDiscountedApprovalsTx(ctx, tx, "sp_paused")
		require.Error(t, err)
		// otherSpace sub tx.Get error in LoadDiscountedApprovalsTx.
		fdb.getErrAt = 2
		fdb.gets = 0
		_, err = w.LoadDiscountedApprovalsTx(ctx, tx, "sp_paused")
		require.Error(t, err)
		fdb.getErr = nil
		fdb.getErrAt = 0
		return nil
	}))
	// Duplicate seenKey in ActiveDiscountedPeriodKeys via direct slice check + ApplyDiscountedApprovalsTx update error.
	fdb.updateErr = errors.New("upd err")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return w.ApplyDiscountedApprovalsTx(ctx, tx, []subGateWithdrawUpdate{{key: subscriptionKey("sp_paused", "r1"), gate: &dbo4qnastage.SubscriptionGateDbo{}}})
	}))
	fdb.updateErr = nil

	// Exercise loadSubReady / applySubReady / loadSubRefused / applySubRefused error paths + applySubFact PayingSpaceID + stopPurchaseKey error.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(subscriptionKey("sp_suberr", "ref1"), &dbo4qnastage.SubscriptionDbo{
			StartRef: "ref1", SubscriberUserID: "u_paused", SubscriptionID: "sub_e1",
			FoundingDiscountBP: 2000, PayingSpaceID: "sp_pay", LatestInvoiceID: "in_stop",
			Gate: &dbo4qnastage.SubscriptionGateDbo{FoundingDiscountBP: 2000},
		}))
	}))
	// Fail loadDiscountKeyAddTx inside loadSubReady (sp_paused status != active).
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_paused"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_paused"}))
		return nil
	}))
	require.ErrorIs(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadSubReady(ctx, tx, stripesubs.SavedCard{Start: stripesubs.Start{Space: "sp_suberr", Ref: "ref1"}})
		return err
	}), s.ErrConflict)

	// applySubReady tx.Update error.
	fdb.updateErr = errors.New("sub ready update err")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return p.applySubReady(ctx, tx, subReadyState{key: subscriptionKey("sp_suberr", "ref1")}, nil, capabilities.Effects(nil))
	}))
	// applySubRefused tx.Update errors (both st.key and st.releaseKey).
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return p.applySubRefused(ctx, tx, subRefusedState{key: subscriptionKey("sp_suberr", "ref1"), code: "c"}, nil, capabilities.Effects(nil))
	}))
	fdb.updateErrAt = 2
	fdb.updates = 0
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return p.applySubRefused(ctx, tx, subRefusedState{
			key: subscriptionKey("sp_suberr", "ref1"), code: "c",
			releaseKey: dal4qnastage.NewSpaceRecordKey("sp_paused"), releaseFounding: &dbo4qnastage.FoundingMembershipDbo{},
		}, nil, capabilities.Effects(nil))
	}))
	fdb.updateErrAt = 0

	// Happy path of loadSubRefused when loadDiscountKeyReleaseTx succeeds (915).
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_paused"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_p", Tier: "backer", Status: founding4qnastage.StatusTerminatedVoluntaryRefund,
				ActiveDiscountedPeriodKeys: []string{"sp_suberr/ref1", "sp_other/missing_sub"},
			},
		}))
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		st, rErr := p.loadSubRefused(ctx, tx, stripesubs.Refusal{Start: stripesubs.Start{Space: "sp_suberr", Ref: "ref1"}, Code: "bad"})
		require.NoError(t, rErr)
		require.NotNil(t, st.(subRefusedState).releaseKey)
		return nil
	}))

	// loadSubRefused tx errors.
	fdb.getErr = errors.New("sub read err")
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadSubRefused(ctx, tx, stripesubs.Refusal{Start: stripesubs.Start{Space: "sp_suberr", Ref: "ref1"}, Code: "bad"})
		return err
	}))
	fdb.getErrAt = 2
	fdb.gets = 0
	require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadSubRefused(ctx, tx, stripesubs.Refusal{Start: stripesubs.Start{Space: "sp_suberr", Ref: "ref1"}, Code: "bad"})
		return err
	}))
	fdb.getErr = nil
	fdb.getErrAt = 0

	// applySubFact stopPurchaseKey tx.Update error (line 1355).
	fdb.updates = 0
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return p.applySubFact(ctx, tx, subFactState{
			key: subscriptionKey("sp_suberr", "ref1"), sub: dbo4qnastage.SubscriptionDbo{StartRef: "ref1"},
			fact:            stripesubs.Fact{Kind: stripesubs.KindEnded, ObservedAt: now()},
			stopPurchaseKey: purchaseKey("sp_suberr", "in_stop"),
		}, nil, capabilities.Effects(nil))
	}))
	fdb.updateErr = nil

	// loadSubFact USD blocked (!AllowUSD), PayingSpaceID != "", loadDiscountKeyReleaseTx err.
	usdStd, err := s.VersionedOfferInCurrency(s.OfferStudioV1, "weekly", "USD")
	require.NoError(t, err)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(subscriptionKey("sp_usdblk", "ref_u"), &dbo4qnastage.SubscriptionDbo{
			StartRef: "ref_u", SubscriberUserID: "u_paused", Currency: "USD",
			Plan: usdStd.Plan, OfferVersion: usdStd.OfferVersion, Tier: usdStd.Tier,
			Units: usdStd.Units, PaidCents: usdStd.PaidCents, SingleCents: usdStd.SingleCents,
			Interval: "month", IntervalCount: 1, PayingSpaceID: "sp_payer_saved",
		}))
	}))
	require.ErrorIs(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := p.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp_usdblk", Ref: "ref_u"},
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_usdblk", Currency: "USD", AmountPaid: int64(usdStd.PaidCents), PeriodStart: now(), PeriodEnd: now().Add(24 * time.Hour)},
		})
		return err
	}), s.ErrInvalid)
	p.cfg.Subscriptions.AllowUSD = true
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		st, err := p.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, ObservedAt: now(), Start: stripesubs.Start{Space: "sp_usdblk", Ref: "ref_u"},
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_usdok", Currency: "USD", AmountPaid: int64(usdStd.PaidCents), PeriodStart: now(), PeriodEnd: now().Add(28 * 24 * time.Hour)},
		})
		require.NoError(t, err)
		require.Equal(t, "sp_payer_saved", st.purchase.PayingSpaceID)

		stDiff, err := p.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, ObservedAt: now(), Start: stripesubs.Start{Space: "sp_otherpay", EntitlementSpace: "sp_usdblk", Ref: "ref_u"},
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_usddiff", Currency: "USD", AmountPaid: int64(usdStd.PaidCents), PeriodStart: now(), PeriodEnd: now().Add(28 * 24 * time.Hour)},
		})
		require.NoError(t, err)
		require.Equal(t, "sp_otherpay", stDiff.purchase.PayingSpaceID)
		return nil
	}))
	for _, at := range []int{2, 3, 4, 5} {
		fdb.getErr = errors.New("rel err")
		fdb.getErrAt = at
		fdb.gets = 0
		require.Error(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			_, err := p.loadSubFact(ctx, tx, stripesubs.Fact{
				Kind: stripesubs.KindEnded, ObservedAt: now(), Start: stripesubs.Start{Space: "sp_suberr", Ref: "ref1"},
				Subscription: stripeplumbing.Subscription{ID: "sub_e1"},
			})
			return err
		}))
	}
	fdb.getErr = nil
	fdb.getErrAt = 0

	// ApproveSubscriptionRenewal ResolveMemberPrice err (593), loadDiscountKeyAddTx err (615), tx.Update err (639, 642), and default TaxMode (125).
	r := newSubRig(t, nil, "prod_arn")
	fmSvcArn, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		DB: r.db, Scope: "test", SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) { return true, nil }), Now: now,
	})
	require.NoError(t, err)
	r.product.cfg.Founding = fmSvcArn
	// Replace db on r with fdbArn for fault injection in ApproveSubscriptionRenewal!
	fdbArn := &pcFaultDB{DB: r.db}
	r.product.cfg.Store.db = fdbArn
	// Trigger nil TaxMode default (125) via Product with TaxMode==nil.
	_, tmErr := r.product.newSubscriptionsModule(SubscriptionsConfig{Stripe: func(bool) stripesubs.Stripe { return r.subStripe }}, nil)
	require.NoError(t, tmErr)

	weekly, err := s.VersionedOffer(s.OfferSoloV1, "weekly")
	require.NoError(t, err)
	chArn := s.RenewalReference{Platform: "youtube", ChannelID: "UCeeeeeeeeeeeeeeeeeeeeee"}
	pNilTax, err := NewProduct(ProductConfig{
		Scope: "test", Store: r.store, Offers: mapOffers{}, Stripe: newFakeStripe(), Disputes: newFakeStripe(),
		Founding: fmSvcArn, Subscriptions: &SubscriptionsConfig{Stripe: func(bool) stripesubs.Stripe { return r.subStripe }, StripeProductID: "prod_niltax"}, Now: now,
	})
	require.NoError(t, err)
	_, err = pNilTax.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "sp_arn_tm2", PayerUserID: "u_arn", Ref: "sub_tm2", RequestID: "req_tm2",
		Offer: weekly, Channel: chArn, SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)

	// 1) Active membership & cap reached / errors in ApproveSubscriptionRenewal.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(subscriptionKey("sp_arn", "sub_arn"), &dbo4qnastage.SubscriptionDbo{
			StartRef: "sub_arn", SubscriberUserID: "u_arn", SubscriptionID: "sub_s_arn",
			Plan: weekly.Plan, OfferVersion: weekly.OfferVersion, Tier: weekly.Tier,
			Units: weekly.Units, PaidCents: weekly.PaidCents, SingleCents: weekly.SingleCents,
		}))
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_arn"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_arn", Tier: "backer", DiscountBP: 2000, Status: founding4qnastage.StatusActive,
				ActiveDiscountedPeriodKeys: []string{"sp_arn/other1", "sp_arn/other2"},
			},
		}))
	}))
	// Cap reached in ActiveDiscountedPeriodKeys -> ResolveMemberPrice passes (uses other1, other2), then loadDiscountKeyAddTx hits cap (615)!
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "act_arn_cap", SpaceID: "sp_arn", PayerUserID: "u_arn", Ref: "sub_arn", PeriodStart: now(), Offer: weekly,
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// 2) fdbArn getErr on ResolveMemberPrice -> 593.
	fdbArn.getErr = errors.New("arn get err")
	fdbArn.getErrAt = 2
	fdbArn.gets = 0
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "act_arn_qerr", SpaceID: "sp_arn", PayerUserID: "u_arn", Ref: "sub_arn", PeriodStart: now(), Offer: weekly,
	})
	require.Error(t, err)
	fdbArn.getErr = nil
	fdbArn.getErrAt = 0

	// 3) Free slot -> gate Update err (639) then founding Update err (642).
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_arn"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_arn", Tier: "backer", DiscountBP: 2000, Status: founding4qnastage.StatusActive,
			},
		}))
	}))
	fdbArn.updateErr = errors.New("upd gate err")
	fdbArn.updateErrAt = 1
	fdbArn.updates = 0
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "act_arn_u1", SpaceID: "sp_arn", PayerUserID: "u_arn", Ref: "sub_arn", PeriodStart: now(), Offer: weekly,
	})
	require.Error(t, err)
	fdbArn.updateErrAt = 2
	fdbArn.updates = 0
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "act_arn_u2", SpaceID: "sp_arn", PayerUserID: "u_arn", Ref: "sub_arn", PeriodStart: now(), Offer: weekly,
	})
	require.Error(t, err)
	fdbArn.updateErr = nil
	fdbArn.updateErrAt = 0

	// Fail loadDiscountKeyAddTx inside ApproveSubscriptionRenewal (subscriptions.go:611).
	fdbArn.getErr = errors.New("add key get err")
	fdbArn.getErrAt = 3
	fdbArn.gets = 0
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "act_arn_addkey_err", SpaceID: "sp_arn", PayerUserID: "u_arn", Ref: "sub_arn", PeriodStart: now(), Offer: weekly,
	})
	require.Error(t, err)
	fdbArn.getErr = nil
	fdbArn.getErrAt = 0
}
