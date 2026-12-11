package purchase4qnastage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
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
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type fakeSubStripe struct {
	mu              sync.Mutex
	now             func() time.Time
	seq             int
	sessions        map[string]stripeplumbing.SetupSession
	subs            map[string]stripeplumbing.GatedSubscription
	invoices        map[string]stripeplumbing.SubscriptionInvoice
	hostedInvoices  map[string]stripeplumbing.HostedInvoice
	priceDetails    map[string]stripeplumbing.PriceDetails
	setupReqs       []stripeplumbing.SetupCheckoutRequest
	createdReqs     []stripeplumbing.NewSubscription
	extensions      []stripeplumbing.Extension
	updates         []stripeplumbing.SubscriptionUpdate
	paidInvoices    []string
	createErr       error
	getGatedErr     error
	previewAmountFn func(stripeplumbing.SubscriptionPrice) int64
	listInvErr      error
	listInvMore     bool
	listInvOverride map[string][]string
	readInvErr      error
	readInvNoMeta   bool
	readSubMetaErr  error
	readSubMetaMap  map[string]map[string]string
}

var _ stripesubs.Stripe = (*fakeSubStripe)(nil)
var _ stripesubs.GateStripe = (*fakeSubStripe)(nil)

func newFakeSubStripe(now func() time.Time) *fakeSubStripe {
	return &fakeSubStripe{
		now:            now,
		sessions:       map[string]stripeplumbing.SetupSession{},
		subs:           map[string]stripeplumbing.GatedSubscription{},
		invoices:       map[string]stripeplumbing.SubscriptionInvoice{},
		hostedInvoices: map[string]stripeplumbing.HostedInvoice{},
		priceDetails:   map[string]stripeplumbing.PriceDetails{},
	}
}

func (f *fakeSubStripe) EnsurePayerCustomer(_ context.Context, _, space string) (string, error) {
	return "cus_" + space, nil
}

func (f *fakeSubStripe) EnsureProductPayerCustomer(_ context.Context, _, product, space string) (string, error) {
	return "cus_" + product + "_" + space, nil
}

func (f *fakeSubStripe) GetCustomerTaxStatus(_ context.Context, _ string) (string, error) {
	return "supported", nil
}

func (f *fakeSubStripe) RemoveInvoiceCredit(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeSubStripe) CreateSetupCheckout(_ context.Context, req stripeplumbing.SetupCheckoutRequest) (stripeplumbing.SetupCheckout, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	id := fmt.Sprintf("cs_setup_%d", f.seq)
	f.setupReqs = append(f.setupReqs, req)
	md := map[string]string{
		stripemeta.KeyProduct: req.Owner.Product,
		stripemeta.KeyScope:   req.Owner.Scope,
		stripemeta.KeySpace:   req.Owner.Space,
		stripemeta.KeyRef:     req.Owner.Ref,
	}
	for k, v := range req.Metadata {
		md[k] = v
	}
	f.sessions[id] = stripeplumbing.SetupSession{
		ID: id, Mode: "setup", Status: "complete", Live: false,
		Customer: req.Customer, PaymentMethod: fmt.Sprintf("pm_card_%d", f.seq), Metadata: md,
	}
	return stripeplumbing.SetupCheckout{ID: id, URL: "https://checkout.stripe.com/c/setup/" + id}, nil
}

func (f *fakeSubStripe) GetSetupSession(_ context.Context, id string) (stripeplumbing.SetupSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sess, ok := f.sessions[id]
	if !ok {
		return stripeplumbing.SetupSession{}, fmt.Errorf("session %s not found", id)
	}
	return sess, nil
}

func (f *fakeSubStripe) FindSubscription(_ context.Context, customer, product, scope, ref string) (stripeplumbing.Subscription, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, g := range f.subs {
		if g.Customer == customer && g.Metadata[stripemeta.KeyProduct] == product &&
			g.Metadata[stripemeta.KeyScope] == scope && g.Metadata[stripemeta.KeyRef] == ref {
			return g.Subscription, true, nil
		}
	}
	return stripeplumbing.Subscription{}, false, nil
}

func (f *fakeSubStripe) CreateSubscription(_ context.Context, req stripeplumbing.NewSubscription, _ string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createdReqs = append(f.createdReqs, req)
	if f.createErr != nil {
		return stripeplumbing.Subscription{}, f.createErr
	}
	f.seq++
	id := fmt.Sprintf("sub_g7_%d", f.seq)
	start := f.now().UTC().Truncate(time.Second)
	end := start.AddDate(0, 0, 28)
	if req.Price.Interval == "year" {
		end = start.AddDate(1, 0, 0)
	}
	md := map[string]string{
		stripemeta.KeyProduct: req.Owner.Product,
		stripemeta.KeyScope:   req.Owner.Scope,
		stripemeta.KeySpace:   req.Owner.Space,
		stripemeta.KeyRef:     req.Owner.Ref,
	}
	unitAmt := req.Price.UnitAmount
	priceID := req.Price.Price
	if priceID != "" {
		if d, ok := f.priceDetails[priceID]; ok && d.Interval == "year" {
			end = start.AddDate(1, 0, 0)
		}
	} else {
		priceID = fmt.Sprintf("price_inline_%d", f.seq)
	}
	g := stripeplumbing.GatedSubscription{
		Subscription: stripeplumbing.Subscription{
			ID:                   id,
			Customer:             req.Customer,
			Status:               "active",
			Live:                 false,
			CancelAtPeriodEnd:    req.Gated,
			CurrentPeriodStart:   start,
			CurrentPeriodEnd:     end,
			Metadata:             md,
			DefaultPaymentMethod: req.PaymentMethod,
			Item:                 stripeplumbing.SubscriptionItem{ID: "si_" + id, Price: req.Price},
		},
		Item:       "si_" + id,
		PriceID:    priceID,
		UnitAmount: unitAmt,
		Currency:   "EUR",
		Items:      1,
	}
	f.subs[id] = g
	return g.Subscription, nil
}

func (f *fakeSubStripe) GetSubscription(_ context.Context, id string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.subs[id]
	if !ok {
		return stripeplumbing.Subscription{}, fmt.Errorf("subscription %s not found", id)
	}
	return g.Subscription, nil
}

func (f *fakeSubStripe) GetGatedSubscription(_ context.Context, id string) (stripeplumbing.GatedSubscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getGatedErr != nil {
		return stripeplumbing.GatedSubscription{}, f.getGatedErr
	}
	g, ok := f.subs[id]
	if !ok {
		return stripeplumbing.GatedSubscription{}, fmt.Errorf("subscription %s not found", id)
	}
	return g, nil
}

func (f *fakeSubStripe) GetInvoice(_ context.Context, id string) (stripeplumbing.SubscriptionInvoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	inv, ok := f.invoices[id]
	if !ok {
		return stripeplumbing.SubscriptionInvoice{}, fmt.Errorf("invoice %s not found", id)
	}
	return inv, nil
}

func (f *fakeSubStripe) PreviewRenewal(_ context.Context, subID, _ string, price stripeplumbing.SubscriptionPrice) (stripeplumbing.RenewalPreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.subs[subID]
	if !ok {
		return stripeplumbing.RenewalPreview{}, fmt.Errorf("subscription %s not found", subID)
	}
	start := g.CurrentPeriodEnd
	end := start.AddDate(0, 0, 28)
	if price.Interval == "year" {
		end = start.AddDate(1, 0, 0)
	}
	if price.Price != "" {
		if d, ok := f.priceDetails[price.Price]; ok && d.Interval == "year" {
			end = start.AddDate(1, 0, 0)
		}
	}
	amt := price.UnitAmount
	if f.previewAmountFn != nil {
		amt = f.previewAmountFn(price)
	}
	return stripeplumbing.RenewalPreview{PeriodStart: start, PeriodEnd: end, Amount: amt, Currency: "EUR"}, nil
}

func (f *fakeSubStripe) ExtendSubscription(_ context.Context, x stripeplumbing.Extension, _ string) (stripeplumbing.GatedSubscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.extensions = append(f.extensions, x)
	g, ok := f.subs[x.Subscription]
	if !ok {
		return stripeplumbing.GatedSubscription{}, fmt.Errorf("subscription %s not found", x.Subscription)
	}
	if x.StopAtPeriodEnd {
		g.CancelAtPeriodEnd = true
		g.CancelAt = time.Time{}
	} else {
		g.CancelAtPeriodEnd = false
		g.CancelAt = x.Until
	}
	if x.Price != (stripeplumbing.SubscriptionPrice{}) {
		g.Subscription.Item.Price = x.Price
		if x.Price.Price != "" {
			g.PriceID = x.Price.Price
		} else {
			g.PriceID = "price_inline_ext"
			g.UnitAmount = x.Price.UnitAmount
			g.Currency = x.Price.Currency
		}
	}
	for k, v := range x.Metadata {
		g.Metadata[k] = v
	}
	f.subs[x.Subscription] = g
	return g, nil
}

func (f *fakeSubStripe) UpdateSubscription(_ context.Context, id string, u stripeplumbing.SubscriptionUpdate, _ string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, u)
	g, ok := f.subs[id]
	if !ok {
		return stripeplumbing.Subscription{}, fmt.Errorf("subscription %s not found", id)
	}
	if u.CancelAtPeriodEnd {
		g.CancelAtPeriodEnd = true
	}
	if u.PaymentMethod != "" {
		g.DefaultPaymentMethod = u.PaymentMethod
	}
	for k, v := range u.Metadata {
		g.Metadata[k] = v
	}
	f.subs[id] = g
	return g.Subscription, nil
}

func (f *fakeSubStripe) CancelSubscriptionNow(_ context.Context, id string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.subs[id]
	if !ok {
		return stripeplumbing.Subscription{}, fmt.Errorf("subscription %s not found", id)
	}
	g.Status = "canceled"
	g.EndedAt = f.now().UTC()
	g.CanceledAt = f.now().UTC()
	f.subs[id] = g
	return g.Subscription, nil
}

func (f *fakeSubStripe) ListSubscriptionInvoices(_ context.Context, subID string) ([]stripeplumbing.InvoiceRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []stripeplumbing.InvoiceRef
	for _, inv := range f.invoices {
		if inv.Subscription == subID {
			out = append(out, stripeplumbing.InvoiceRef{ID: inv.ID, Status: inv.Status, Currency: inv.Currency})
		}
	}
	return out, nil
}

func (f *fakeSubStripe) DeleteDraftInvoice(context.Context, string) error { return nil }
func (f *fakeSubStripe) InvoiceHasWalletCredit(context.Context, string) (bool, error) {
	return false, nil
}
func (f *fakeSubStripe) VoidInvoice(context.Context, string, string) error { return nil }
func (f *fakeSubStripe) PayInvoice(_ context.Context, id, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paidInvoices = append(f.paidInvoices, id)
	if inv, ok := f.invoices[id]; ok {
		inv.Status = "paid"
		f.invoices[id] = inv
	}
	return nil
}

func (f *fakeSubStripe) ListInvoicePayments(_ context.Context, pi string, _ bool) ([]string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listInvErr != nil {
		return nil, false, f.listInvErr
	}
	if f.listInvMore {
		return []string{"in_more_1", "in_more_2", "in_more_3"}, true, nil
	}
	if ov, ok := f.listInvOverride[pi]; ok {
		return append([]string(nil), ov...), false, nil
	}
	var out []string
	for _, inv := range f.invoices {
		if inv.PaymentIntent == pi {
			out = append(out, inv.ID)
		}
	}
	return out, false, nil
}

func (f *fakeSubStripe) ReadInvoiceSubscription(_ context.Context, invoice string, _ bool) (string, map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readInvErr != nil {
		return "", nil, f.readInvErr
	}
	inv, ok := f.invoices[invoice]
	if !ok {
		return "", nil, nil
	}
	if f.readInvNoMeta {
		return inv.Subscription, nil, nil
	}
	g, ok := f.subs[inv.Subscription]
	if !ok {
		return inv.Subscription, nil, nil
	}
	return inv.Subscription, g.Metadata, nil
}

func (f *fakeSubStripe) ReadSubscriptionMetadata(_ context.Context, id string, _ bool) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readSubMetaErr != nil {
		return nil, f.readSubMetaErr
	}
	if md, ok := f.readSubMetaMap[id]; ok {
		return md, nil
	}
	g, ok := f.subs[id]
	if !ok {
		return nil, nil
	}
	return g.Metadata, nil
}
func (f *fakeSubStripe) GetHostedInvoice(_ context.Context, id string) (stripeplumbing.HostedInvoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	inv, ok := f.hostedInvoices[id]
	if !ok {
		return stripeplumbing.HostedInvoice{}, fmt.Errorf("hosted invoice %s not found", id)
	}
	return inv, nil
}
func (f *fakeSubStripe) GetPriceDetails(_ context.Context, id string) (stripeplumbing.PriceDetails, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.priceDetails[id], nil
}
func (f *fakeSubStripe) InvoiceWalletCredits(context.Context, string) ([]stripeplumbing.InvoiceWalletCredit, error) {
	return nil, nil
}
func (f *fakeSubStripe) AddInvoiceCredit(context.Context, stripeplumbing.NewInvoiceCredit, string) (stripeplumbing.InvoiceCreditResult, error) {
	return stripeplumbing.InvoiceCreditResult{}, nil
}

type subRig struct {
	t           *testing.T
	db          dal.DB
	store       *Store
	product     *Product
	runner      *exactlyonce.Runner
	disp        *stripeevents.Dispatcher
	queue       *fakeTaskQueue
	moneyStripe *fakeStripe
	subStripe   *fakeSubStripe
	first       *firstPurchasesProbe
	now         time.Time
	evtSeq      int
}

func newSubRig(t *testing.T, catalog *s.SubscriptionCatalog, stripeProdID string) *subRig {
	t.Helper()
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	r := &subRig{t: t, db: sneatcoretesting.NewInMemoryTestDB(), queue: &fakeTaskQueue{}, first: &firstPurchasesProbe{}, now: now}
	clock := func() time.Time { return r.now }
	r.subStripe = newFakeSubStripe(clock)

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_qsub"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(r.db, h.StoreBinding{Account: acct, StoreID: r.db.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"host1": "personalhost1"}})
	require.NoError(t, err)
	hostedDB := hostedStore.Database()
	r.db = hostedDB

	r.runner, err = exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: hostedDB, Tasks: r.queue, Now: clock})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(r.runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	r.store, err = NewStore(hostedDB, &paymentPorts{at: now}, clock)
	require.NoError(t, err)
	r.store.WithFirstPurchases(r.first)

	r.moneyStripe = newFakeStripe()
	r.product, err = NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       r.store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:      mapOffers{},
		Stripe:      r.moneyStripe,
		Disputes:    r.moneyStripe,
		Subscriptions: &SubscriptionsConfig{
			Stripe:          func(bool) stripesubs.Stripe { return r.subStripe },
			Catalog:         catalog,
			StripeProductID: stripeProdID,
		},
		Now: clock,
	})
	require.NoError(t, err)

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: r.runner}, r.product.Capability))
	r.disp, err = stripeevents.New(stripeevents.Config{DB: hostedDB, Registry: reg, Scope: "testscope", Tasks: r.queue, Now: clock})
	require.NoError(t, err)
	return r
}

func (r *subRig) dispatchErr(typ string, obj map[string]any) (exactlyonce.Result, error) {
	r.t.Helper()
	r.evtSeq++
	raw, err := json.Marshal(obj)
	require.NoError(r.t, err)
	return r.disp.Dispatch(r.t.Context(), stripeevents.Event{
		ID: fmt.Sprintf("evt_sub_%d", r.evtSeq), Type: typ, Live: false, Created: r.now.Unix(), Object: raw,
	})
}

func (r *subRig) dispatch(typ string, obj map[string]any) exactlyonce.Result {
	r.t.Helper()
	res, err := r.dispatchErr(typ, obj)
	require.NoError(r.t, err)
	return res
}

func (r *subRig) drain() []exactlyonce.Result {
	r.t.Helper()
	var out []exactlyonce.Result
	for {
		task, ok := r.queue.pop()
		if !ok {
			return out
		}
		res, err := r.runner.Run(r.t.Context(), task.Ref)
		require.NoError(r.t, err)
		out = append(out, res)
	}
}

func (r *subRig) readSub(space, ref string) dbo4qnastage.SubscriptionDbo {
	r.t.Helper()
	var sub dbo4qnastage.SubscriptionDbo
	require.NoError(r.t, r.db.RunReadonlyTransaction(r.t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(subscriptionKey(space, ref), &sub))
	}))
	return sub
}

func (r *subRig) readPurchase(space, id string) dbo4qnastage.PurchaseDbo {
	r.t.Helper()
	var row dbo4qnastage.PurchaseDbo
	require.NoError(r.t, r.db.RunReadonlyTransaction(r.t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(purchaseKey(space, id), &row))
	}))
	return row
}

func TestBoundedSubscriptionFullLifecycleWithRenewalGate(t *testing.T) {
	ctx := t.Context()
	r := newSubRig(t, nil, "prod_qnastage_sub")
	require.NotNil(t, r.product.Subs())

	const (
		space = "hostsub1"
		payer = "host1"
		ref   = "substart1"
	)
	weeklyT0, err := s.SelectOffer("weekly", "0") // 4 shows, EUR 36.00 (3600 cents)
	require.NoError(t, err)
	weeklyT1, err := s.SelectOffer("weekly", "1") // 4 shows, EUR 56.00 (5600 cents)
	require.NoError(t, err)
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	// 1. SaveCard -> idempotent replay -> conflict on changed terms.
	checkoutReq := SubscriptionCheckoutRequest{
		SpaceID: space, PayerUserID: payer, Ref: ref, RequestID: "req_sub_1", Live: false,
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	}
	sess, err := r.product.StartSubscriptionCheckout(ctx, checkoutReq)
	require.NoError(t, err)
	require.Contains(t, sess.URL, "https://checkout.stripe.com/c/setup/")
	_, err = r.product.StartSubscriptionCheckout(ctx, checkoutReq)
	require.NoError(t, err)
	changedReq := checkoutReq
	changedReq.Offer = weeklyT1
	_, err = r.product.StartSubscriptionCheckout(ctx, changedReq)
	require.ErrorIs(t, err, s.ErrConflict)

	// 2. checkout.session.completed (setup mode) -> Ready.Now()=true -> subscription_create (NO trial, Gated=true).
	res := r.dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": space, "ref": ref},
	})
	require.Equal(t, stripesubs.OutcomeStartQueued, res.RecordOutcome)
	taskResults := r.drain()
	require.Len(t, taskResults, 1)
	require.Equal(t, stripesubs.OutcomeCreated, taskResults[0].RecordOutcome)
	require.Len(t, r.subStripe.createdReqs, 1)
	createdReq := r.subStripe.createdReqs[0]
	require.True(t, createdReq.TrialEnd.IsZero(), "AskStage subscriptions must have NO trial")
	require.True(t, createdReq.Gated, "AskStage subscriptions must be created under RenewalGate (cancel_at_period_end)")
	require.Equal(t, int64(3600), createdReq.Price.UnitAmount)
	require.Equal(t, "week", createdReq.Price.Interval)
	require.Equal(t, 4, createdReq.Price.IntervalCount)

	subID := "sub_g7_3"
	subObj, ok := r.subStripe.subs[subID]
	require.True(t, ok)
	p1Start := subObj.CurrentPeriodStart
	p1End := subObj.CurrentPeriodEnd // +28 days
	require.Equal(t, p1Start.AddDate(0, 0, 28), p1End)

	// 3. customer.subscription.created (started) + invoice.paid Period 1 (EUR 36.00 = 3600 cents).
	r.now = p1Start.Add(time.Second)
	res = r.dispatch("customer.subscription.created", map[string]any{
		"id": subID, "object": "subscription",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": space, "ref": ref},
	})
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	storedSub := r.readSub(space, ref)
	require.Equal(t, subID, storedSub.SubscriptionID)
	require.Equal(t, "active", storedSub.Status)
	require.True(t, storedSub.CancelAtPeriodEnd)
	require.Equal(t, r.now, storedSub.StripeObservedAt)

	r.now = p1Start.Add(2 * time.Second)
	r.subStripe.invoices["in_p1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_p1", Customer: subObj.Customer, Subscription: subID, Status: "paid",
		BillingReason: "subscription_create", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_p1",
		PeriodStart: p1Start, PeriodEnd: p1End,
	}
	res = r.dispatch("invoice.paid", map[string]any{
		"id": "in_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": subObj.Metadata}},
	})
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	lot1 := r.readPurchase(space, "in_p1")
	require.Equal(t, 3600, lot1.PaidCents)
	require.Equal(t, 4, lot1.Units)
	require.Equal(t, "weekly", lot1.Plan)
	require.Equal(t, "0", lot1.Tier)
	require.Equal(t, ref, lot1.OrderID)
	require.Equal(t, "pi_p1", lot1.PaymentID)
	require.Equal(t, &dbo4qnastage.PurchaseRenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}, lot1.RenewalReference)
	require.Equal(t, []string{"host1||" + ref}, r.first.calls)

	// SubscriptionDbo does not leak into Store.Read (PurchaseDbo query by payerUserID).
	book, err := r.store.Read(ctx, s.Scope{SpaceID: space, PayerUserID: payer})
	require.NoError(t, err)
	require.Len(t, book, 1)
	require.Equal(t, "in_p1", book[0].ID)

	// Replay invoice.paid Period 1 is idempotent (same settlement, PaidPeriods stays 1).
	r.now = p1Start.Add(3 * time.Second)
	res = r.dispatch("invoice.paid", map[string]any{
		"id": "in_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": subObj.Metadata}},
	})
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	require.Equal(t, 1, r.readSub(space, ref).PaidPeriods)

	// 4. Approve Period 2 at same price (EUR 36.00) through K7b RenewalGate.
	r.now = p1End.Add(-24 * time.Hour)
	approveRes, err := r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_p2_t0_0001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeRenewalQueued, approveRes.RecordOutcome)
	extResults := r.drain()
	require.Len(t, extResults, 1)
	require.Equal(t, stripesubs.OutcomeExtended, extResults[0].RecordOutcome)
	p2End := p1End.AddDate(0, 0, 28)
	require.Equal(t, p2End, r.subStripe.subs[subID].CancelAt)
	require.Equal(t, fmt.Sprintf("%d:1", p2End.Unix()), r.subStripe.subs[subID].Metadata[stripesubs.MetadataGate])

	// Idempotent re-approval of same offer/period does not bump RevisionSeq.
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_p2_t0_0001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), r.readSub(space, ref).Gate.RevisionSeq)

	// 5. Price change: direct ChangePrice is refused (ErrGatedPrice); ChangeSubscriptionPrice passes RenewalGate (proration_behavior=none).
	_, err = r.product.Subs().ChangePrice(ctx, r.runner, "ren_reprice_direct_00001", stripesubs.Command{
		Space: space, Ref: ref, Live: false, Subscription: subID,
	})
	require.ErrorIs(t, err, stripesubs.ErrGatedPrice)

	r.now = p1End.Add(-12 * time.Hour)
	repriceRes, err := r.product.ChangeSubscriptionPrice(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_p2_t1_0002", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT1,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeRenewalQueued, repriceRes.RecordOutcome)
	extResults = r.drain()
	require.Len(t, extResults, 1)
	require.Equal(t, stripesubs.OutcomeExtended, extResults[0].RecordOutcome)
	require.Equal(t, int64(2), r.readSub(space, ref).Gate.RevisionSeq)
	require.Equal(t, int64(5600), r.subStripe.subs[subID].UnitAmount)
	require.Equal(t, fmt.Sprintf("%d:2", p2End.Unix()), r.subStripe.subs[subID].Metadata[stripesubs.MetadataGate])

	// 6. Period 2 invoice.paid at new price EUR 56.00 (5600 cents).
	r.now = p1End.Add(time.Minute)
	gSub := r.subStripe.subs[subID]
	gSub.CurrentPeriodStart, gSub.CurrentPeriodEnd = p1End, p2End
	r.subStripe.subs[subID] = gSub
	r.subStripe.invoices["in_p2"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_p2", Customer: gSub.Customer, Subscription: subID, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 5600, PaymentIntent: "pi_p2",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	res = r.dispatch("invoice.paid", map[string]any{
		"id": "in_p2", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": gSub.Metadata}},
	})
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	lot2 := r.readPurchase(space, "in_p2")
	require.Equal(t, 5600, lot2.PaidCents)
	require.Equal(t, "1", lot2.Tier)
	require.Equal(t, 2, r.readSub(space, ref).PaidPeriods)
	require.Len(t, r.first.calls, 1, "renewal must not re-consume first purchase")

	// 7. Stale stripeObservedAt ordering guard skips older snapshot with zero writes!
	latestObserved := r.readSub(space, ref).StripeObservedAt
	r.now = latestObserved.Add(-5 * time.Second)
	gSub = r.subStripe.subs[subID]
	gSub.Status = "past_due"
	r.subStripe.subs[subID] = gSub
	staleRes := r.dispatch("customer.subscription.updated", map[string]any{
		"id": subID, "object": "subscription",
		"metadata": gSub.Metadata,
	})
	require.Equal(t, stripesubs.OutcomeStale, staleRes.RecordOutcome)
	require.Equal(t, "active", r.readSub(space, ref).Status)
	require.Equal(t, latestObserved, r.readSub(space, ref).StripeObservedAt)

	// 8. payment_failed -> action_required -> HostedInvoiceURL -> UpdateCard -> active recovery.
	r.now = latestObserved.Add(10 * time.Second)
	r.subStripe.invoices["in_p2_open"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_p2_open", Customer: gSub.Customer, Subscription: subID, Status: "open",
		Currency: "EUR", AmountDue: 5600, PeriodStart: p1End, PeriodEnd: p2End,
	}
	r.subStripe.hostedInvoices["in_p2_open"] = stripeplumbing.HostedInvoice{
		ID: "in_p2_open", Status: "open", Live: false, URL: "https://invoice.stripe.com/i/in_p2_open",
		Subscription: subID, Owner: gSub.Metadata,
	}
	r.dispatch("invoice.payment_failed", map[string]any{
		"id": "in_p2_open", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": gSub.Metadata}},
	})
	require.True(t, r.readSub(space, ref).PaymentFailed)
	require.Equal(t, "in_p2_open", r.readSub(space, ref).ActionInvoiceID)

	r.now = r.now.Add(time.Second)
	r.dispatch("invoice.payment_action_required", map[string]any{
		"id": "in_p2_open", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": gSub.Metadata}},
	})
	require.True(t, r.readSub(space, ref).ActionRequired)

	hostedURL, err := r.product.SubscriptionHostedInvoiceURL(ctx, space, payer, ref, "in_p2_open")
	require.NoError(t, err)
	require.Equal(t, "https://invoice.stripe.com/i/in_p2_open", hostedURL)

	cardCheckout, err := r.product.UpdateSubscriptionCard(ctx, space, payer, ref, "req_card_1", "https://qnastage.tv/ok", "https://qnastage.tv/cancel")
	require.NoError(t, err)
	r.now = r.now.Add(time.Second)
	cardSess := r.subStripe.sessions[cardCheckout.ID]
	r.dispatch("checkout.session.completed", map[string]any{
		"id": cardCheckout.ID, "object": "checkout.session", "mode": "setup", "metadata": cardSess.Metadata,
	})
	r.drain()
	require.Contains(t, r.subStripe.paidInvoices, "in_p2_open")

	r.now = r.now.Add(time.Second)
	gSub = r.subStripe.subs[subID]
	gSub.Status = "active"
	r.subStripe.subs[subID] = gSub
	r.dispatch("customer.subscription.updated", map[string]any{
		"id": subID, "object": "subscription", "metadata": gSub.Metadata,
	})
	recovered := r.readSub(space, ref)
	require.False(t, recovered.PaymentFailed)
	require.False(t, recovered.ActionRequired)
	require.Empty(t, recovered.ActionInvoiceID)

	// 9. Unapproved Period 3: RenewalGate refuses with CodeNotApproved; subscription ends at p2End with zero Period 3 charge!
	_, err = r.product.Subs().ApproveRenewal(ctx, r.runner, "ren_unapproved_p3_00001", stripesubs.Renewal{
		Start: stripesubs.Start{Space: space, Ref: ref, Live: false}, Subscription: subID, PeriodStart: p2End,
	})
	require.ErrorIs(t, err, exactlyonce.ErrRefused)

	r.now = p2End.Add(time.Second)
	gSub = r.subStripe.subs[subID]
	gSub.Status = "canceled"
	gSub.EndedAt = p2End
	r.subStripe.subs[subID] = gSub
	r.dispatch("customer.subscription.deleted", map[string]any{
		"id": subID, "object": "subscription", "metadata": gSub.Metadata,
	})
	endedSub := r.readSub(space, ref)
	require.True(t, endedSub.Ended)
	require.NotNil(t, endedSub.StoppedAt)
	require.Equal(t, p2End, *endedSub.StoppedAt)
	require.NotNil(t, r.readPurchase(space, "in_p2").StoppedAt)
}

func TestBoundedSubscriptionCatalogCancelWithdrawAndRefusals(t *testing.T) {
	ctx := t.Context()
	cat, err := s.NewSubscriptionCatalog(map[string]cp.HostedPrice{
		"qnastage_weekly_0_v1": {
			ID: "price_wk0", ProductID: "prod_wk", LookupKey: "qnastage_weekly_0_v1",
			ProductMarker: "qnastage", Interval: "week", Count: 4, AmountMinor: 3600,
		},
		"qnastage_monthly_0_v1": {
			ID: "price_mo0", ProductID: "prod_mo", LookupKey: "qnastage_monthly_0_v1",
			ProductMarker: "qnastage", Interval: "year", Count: 1, AmountMinor: 9600,
		},
	})
	require.NoError(t, err)
	r := newSubRig(t, cat, "")
	r.subStripe.priceDetails["price_wk0"] = stripeplumbing.PriceDetails{Interval: "week", IntervalCount: 4}
	r.subStripe.priceDetails["price_mo0"] = stripeplumbing.PriceDetails{Interval: "year", IntervalCount: 1}
	r.subStripe.previewAmountFn = func(p stripeplumbing.SubscriptionPrice) int64 {
		if p.Price == "price_mo0" {
			return 9600
		}
		return 3600
	}

	const (
		space = "hostsub2"
		payer = "host1"
		ref   = "subcat1"
	)
	weeklyT0, _ := s.SelectOffer("weekly", "0")
	monthlyT0, _ := s.SelectOffer("monthly", "0")
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	// Start using catalog-resolved PriceID.
	sess, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: space, PayerUserID: payer, Ref: ref, RequestID: "req_cat_1",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": space, "ref": ref},
	})
	r.drain()
	subID := "sub_g7_2"
	gSub := r.subStripe.subs[subID]
	p1Start, p1End := gSub.CurrentPeriodStart, gSub.CurrentPeriodEnd

	// Pay Period 1 (testing invoice without PaymentIntent falling back to inv.ID).
	r.now = p1Start.Add(time.Second)
	r.subStripe.invoices["in_cat1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_cat1", Customer: gSub.Customer, Subscription: subID, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PeriodStart: p1Start, PeriodEnd: p1End,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_cat1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": gSub.Metadata}},
	})
	require.Equal(t, "in_cat1", r.readPurchase(space, "in_cat1").PaymentID)

	// Interval change weekly -> monthly is refused.
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "bad_interval_00001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: monthlyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// Blocker 4: mismatched PeriodStart against known CurrentPeriodEnd is refused BEFORE touching Gate.
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "bad_period_00001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End.Add(time.Hour), Offer: weeklyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)
	require.Nil(t, r.readSub(space, ref).Gate)

	// Approve valid Period 2, then Withdraw BEFORE task runs -> OutcomeWithdrawn!
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "ok_then_wd_00001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.NoError(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "wd_before_1", space, payer, ref, p1End))
	require.NoError(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "wd_before_1", space, payer, ref, p1End)) // idempotent
	resList := r.drain()
	require.Equal(t, stripesubs.OutcomeWithdrawn, resList[0].RecordOutcome)

	// Simulate Stripe period race (Stripe CurrentPeriodEnd moved ahead of Firestore) -> RenewalRefused(period_mismatch) clears Gate.Approved=false!
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "race_period_00001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	gMoved := r.subStripe.subs[subID]
	gMoved.CurrentPeriodEnd = p1End.Add(time.Hour)
	r.subStripe.subs[subID] = gMoved
	resList = r.drain()
	require.Equal(t, stripesubs.OutcomeRenewalRefused, resList[0].RecordOutcome)
	require.Equal(t, stripesubs.CodePeriodMismatch, r.readSub(space, ref).Gate.LastRefusalCode)
	require.False(t, r.readSub(space, ref).Gate.Approved)
	gMoved.CurrentPeriodEnd = p1End
	r.subStripe.subs[subID] = gMoved

	// Re-approve Period 2 -> extends Stripe; then Cancel via commercePayments.Stop (ShowPurchases.StopRenewal)!
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "reapprove_p2_0001", SpaceID: space, PayerUserID: payer, Ref: ref, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	resList = r.drain()
	require.Equal(t, stripesubs.OutcomeExtended, resList[0].RecordOutcome)

	svcs, err := NewServices(r.db, &paymentPorts{at: r.now}, &paymentPorts{at: r.now}, &paymentPorts{at: r.now}, r.runner, func() time.Time { return r.now })
	require.NoError(t, err)
	require.NoError(t, svcs.Commerce.StopRenewal(ctx, s.Scope{SpaceID: space, PayerUserID: payer}, "in_cat1", "stop_req_1"))
	cancelRes := r.drain()
	require.Equal(t, stripesubs.OutcomeUpdated, cancelRes[0].RecordOutcome)
	require.NotEmpty(t, r.subStripe.subs[subID].Metadata[stripesubs.MetadataGateCanceled])

	// Post-cancel renewal attempt (direct ApproveRenewal while Stripe holds MetadataGateCanceled) -> CodeCanceled + GateCanceled=true!
	_, err = r.product.Subs().ApproveRenewal(ctx, r.runner, "ren_after_cancel_00001", stripesubs.Renewal{
		Start: stripesubs.Start{Space: space, Ref: ref, Live: false}, Subscription: subID, PeriodStart: p1End,
	})
	require.NoError(t, err)
	refusedRes := r.drain()
	require.Equal(t, stripesubs.OutcomeRenewalRefused, refusedRes[0].RecordOutcome)
	require.Equal(t, stripesubs.CodeCanceled, r.readSub(space, ref).Gate.LastRefusalCode)
	require.True(t, r.readSub(space, ref).GateCanceled)

	// customer.subscription.updated with MetadataGateCanceled propagates StoppedAt to PurchaseDbo!
	r.now = r.now.Add(time.Minute)
	r.dispatch("customer.subscription.updated", map[string]any{
		"id": subID, "object": "subscription", "metadata": r.subStripe.subs[subID].Metadata,
	})
	require.NotNil(t, r.readSub(space, ref).StoppedAt)
	require.NotNil(t, r.readPurchase(space, "in_cat1").StoppedAt)

	// CancelSubscription direct wrapper (immediate cancel) on a fresh subscription.
	_, err = r.product.CancelSubscription(ctx, r.runner, "cancel_now_0001", space, payer, ref, false)
	require.NoError(t, err)
	r.drain()
	require.Equal(t, "canceled", r.subStripe.subs[subID].Status)
}

func TestBoundedSubscriptionStartLaterRefusalAndRenewalWorkerBridge(t *testing.T) {
	ctx := t.Context()
	r := newSubRig(t, nil, "prod_qnastage_sub")
	weeklyT0, _ := s.SelectOffer("weekly", "0")
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	// 1. StartLater -> setup session records SetupSessionID (OutcomeLater) -> StartSubscription -> Stripe 402 refusal -> Refused hook writes RefusalCode.
	sess, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "hostlater1", PayerUserID: "host1", Ref: "laterref1", RequestID: "req_later_1",
		Offer: weeklyT0, Channel: ch, StartLater: true,
		SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	res := r.dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostlater1", "ref": "laterref1"},
	})
	require.Equal(t, stripesubs.OutcomeLater, res.RecordOutcome)
	require.Equal(t, sess.ID, r.readSub("hostlater1", "laterref1").SetupSessionID)

	r.subStripe.createErr = &stripeplumbing.APIError{Method: "POST", Path: "/v1/subscriptions", StatusCode: 402, Body: `{"error":{"type":"card_error","code":"card_declined"}}`}
	startRes, err := r.product.StartSubscription(ctx, r.runner, "start_later_0001", "hostlater1", "host1", "laterref1")
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeStartQueued, startRes.RecordOutcome)
	drainRes := r.drain()
	require.Equal(t, stripesubs.OutcomeRefused, drainRes[0].RecordOutcome)
	require.Equal(t, "card_declined", r.readSub("hostlater1", "laterref1").RefusalCode)
	r.subStripe.createErr = nil

	// 2. RenewalWorker -> ApproveReviewedSuccessor bridge into K7b RenewalGate!
	sess2, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "hostwk1", PayerUserID: "host1", Ref: "wkref1", RequestID: "req_wk_1",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess2.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostwk1", "ref": "wkref1"},
	})
	r.drain()
	var wkSubID string
	for id, g := range r.subStripe.subs {
		if g.Metadata[stripemeta.KeyRef] == "wkref1" {
			wkSubID = id
		}
	}
	require.NotEmpty(t, wkSubID)
	gSub := r.subStripe.subs[wkSubID]
	r.now = gSub.CurrentPeriodStart.Add(time.Second)
	r.subStripe.invoices["in_wk1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_wk1", Customer: gSub.Customer, Subscription: wkSubID, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_wk1",
		PeriodStart: gSub.CurrentPeriodStart, PeriodEnd: gSub.CurrentPeriodEnd,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_wk1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": wkSubID, "metadata": gSub.Metadata}},
	})

	r.now = gSub.CurrentPeriodEnd.Add(-2 * time.Minute)
	reviews, err := s.NewRenewals(r.store, &renewalReader{now: r.now, count: 500}, func() time.Time { return r.now }, 5*time.Minute)
	require.NoError(t, err)
	keys, err := s.NewQuoteKeys("k", map[string][]byte{"k": bytes.Repeat([]byte{9}, 32)})
	require.NoError(t, err)
	worker, err := NewRenewalWorker(r.store, reviews, []coretypes.SpaceID{"hostwk1"}, keys, "acct_qsub", 5*time.Minute,
		func(ctx context.Context, _ string) context.Context { return ctx },
		func(ctx context.Context, next s.RenewalSuccessor) error {
			_, err := r.product.ApproveReviewedSuccessor(ctx, r.runner, next)
			return err
		},
	)
	require.NoError(t, err)
	require.NoError(t, worker.Run(ctx))
	wkRes := r.drain()
	require.Len(t, wkRes, 1)
	require.Equal(t, stripesubs.OutcomeExtended, wkRes[0].RecordOutcome)
}

func TestBoundedSubscriptionValidationAndErrorBranches(t *testing.T) {
	ctx := t.Context()
	weeklyT0, _ := s.SelectOffer("weekly", "0")
	weeklyT1, _ := s.SelectOffer("weekly", "1")
	monthlyT0, _ := s.SelectOffer("monthly", "0")
	pack5, _ := s.SelectOffer("pack5", "0")
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	// Product without Subscriptions configured returns ErrRenewalUnavailable on all subscription methods.
	rNoSub := newProductRig(t)
	require.Nil(t, rNoSub.product.Subs())
	_, err := rNoSub.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{})
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = rNoSub.product.StartSubscription(ctx, rNoSub.runner, "a", "sp1", "p1", "ref1")
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = rNoSub.product.ApproveSubscriptionRenewal(ctx, rNoSub.runner, ApproveRenewalRequest{})
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	err = rNoSub.product.WithdrawSubscriptionRenewal(ctx, rNoSub.runner, "wd1", "sp1", "p1", "ref1", time.Now())
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = rNoSub.product.CancelSubscription(ctx, rNoSub.runner, "a", "sp1", "p1", "ref1", true)
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = rNoSub.product.UpdateSubscriptionCard(ctx, "sp1", "p1", "ref1", "req", "https://a", "https://b")
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)
	_, err = rNoSub.product.SubscriptionHostedInvoiceURL(ctx, "sp1", "p1", "ref1", "in_1")
	require.ErrorIs(t, err, s.ErrRenewalUnavailable)

	// NewProduct with nil Subscriptions.Stripe returns ErrInvalid.
	_, err = NewProduct(ProductConfig{
		Scope: "testscope", Store: rNoSub.store,
		GrantSource: rNoSub.product.cfg.GrantSource, Offers: mapOffers{},
		Stripe: rNoSub.stripe, Disputes: rNoSub.stripe,
		Subscriptions: &SubscriptionsConfig{},
	})
	require.ErrorIs(t, err, s.ErrInvalid)

	// resolveSubPrice branches: versioned, non-recurring, explicit priceID with/without catalog, explicit inline valid/invalid, catalog miss, neither catalog nor productID.
	cat, err := s.NewSubscriptionCatalog(map[string]cp.HostedPrice{
		"qnastage_weekly_0_v1": {
			ID: "price_wk0", ProductID: "prod_wk", LookupKey: "qnastage_weekly_0_v1",
			ProductMarker: "qnastage", Interval: "week", Count: 4, AmountMinor: 3600,
		},
	})
	require.NoError(t, err)
	rCat := newSubRig(t, cat, "")
	_, _, _, err = rCat.product.resolveSubPrice(s.Offer{Plan: "solo", OfferVersion: s.OfferSoloV1}, stripeplumbing.SubscriptionPrice{})
	require.ErrorIs(t, err, s.ErrInvalid)
	studioMonthly, err := s.VersionedOffer(s.OfferStudioV1, "monthly")
	require.NoError(t, err)
	pr, iv, cnt, err := rCat.product.resolveSubPrice(studioMonthly, stripeplumbing.SubscriptionPrice{Currency: "EUR", ProductID: "prod_studio", UnitAmount: 21000, Interval: "year", IntervalCount: 1})
	require.NoError(t, err)
	require.Equal(t, "year", iv)
	require.Equal(t, 1, cnt)
	require.Equal(t, "prod_studio", pr.ProductID)
	_, _, _, err = rCat.product.resolveSubPrice(pack5, stripeplumbing.SubscriptionPrice{})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, _, _, err = rCat.product.resolveSubPrice(weeklyT0, stripeplumbing.SubscriptionPrice{Price: "price_wrong"})
	require.ErrorIs(t, err, s.ErrConflict)
	pr, iv, cnt, err = rCat.product.resolveSubPrice(weeklyT0, stripeplumbing.SubscriptionPrice{Price: "price_wk0"})
	require.NoError(t, err)
	require.Equal(t, "price_wk0", pr.Price)
	require.Equal(t, "week", iv)
	require.Equal(t, 4, cnt)
	_, _, _, err = rCat.product.resolveSubPrice(weeklyT1, stripeplumbing.SubscriptionPrice{})
	require.ErrorIs(t, err, s.ErrCheckoutPlanUnavailable)
	_, _, _, err = rCat.product.resolveSubPrice(weeklyT0, stripeplumbing.SubscriptionPrice{Currency: "USD", ProductID: "prod_1", UnitAmount: 3600, Interval: "week", IntervalCount: 4})
	require.ErrorIs(t, err, s.ErrInvalid)
	pr, _, _, err = rCat.product.resolveSubPrice(weeklyT0, stripeplumbing.SubscriptionPrice{Currency: "EUR", ProductID: "prod_1", UnitAmount: 3600, Interval: "week", IntervalCount: 4})
	require.NoError(t, err)
	require.Equal(t, "prod_1", pr.ProductID)
	rEmpty := newSubRig(t, nil, "")
	_, _, _, err = rEmpty.product.resolveSubPrice(weeklyT0, stripeplumbing.SubscriptionPrice{Price: "price_uncataloged"})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, _, _, err = rEmpty.product.resolveSubPrice(monthlyT0, stripeplumbing.SubscriptionPrice{})
	require.ErrorIs(t, err, s.ErrInvalid)

	// StartSubscriptionCheckout, StartSubscription, ApproveSubscriptionRenewal, WithdrawSubscriptionRenewal, Cancel/UpdateCard/HostedInvoiceURL validation & conflict branches.
	r := newSubRig(t, nil, "prod_qnastage_sub")
	_, err = r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{SpaceID: "bad/space"})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "sp1", PayerUserID: "host1", Ref: "ref1", RequestID: "req1",
		Offer: pack5, Channel: ch, SuccessURL: "https://a", CancelURL: "https://b",
	})
	require.ErrorIs(t, err, s.ErrInvalid)

	_, err = r.product.StartSubscription(ctx, nil, "a", "sp1", "host1", "ref1")
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.StartSubscription(ctx, r.runner, "a", "sp1", "host1", "missingref")
	require.ErrorIs(t, err, s.ErrConflict)

	_, err = r.product.ApproveSubscriptionRenewal(ctx, nil, ApproveRenewalRequest{SpaceID: "sp1", PayerUserID: "host1", Ref: "ref1"})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "a", SpaceID: "sp1", PayerUserID: "host1", Ref: "ref1", PeriodStart: r.now, Offer: pack5,
	})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "a", SpaceID: "sp1", PayerUserID: "host1", Ref: "missingref", PeriodStart: r.now, Offer: weeklyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)

	require.ErrorIs(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "wd1", "sp1", "host1", "bad-ref!", r.now), s.ErrInvalid)
	require.ErrorIs(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "wd1", "sp1", "host1", "missingref", r.now), s.ErrConflict)

	_, err = r.product.CancelSubscription(ctx, r.runner, "", "sp1", "host1", "missingref", true)
	require.ErrorIs(t, err, s.ErrConflict)
	_, err = r.product.UpdateSubscriptionCard(ctx, "bad/sp", "host1", "ref1", "req", "https://a", "https://b")
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.SubscriptionHostedInvoiceURL(ctx, "sp1", "host1", "missingref", "in_1")
	require.ErrorIs(t, err, s.ErrConflict)

	// Seed a subscription to test conflict / validation branches on Start, Approve, Withdraw, Cancel, UpdateCard.
	seedKey := subscriptionKey("sp1", "seed1")
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(seedKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: "seed1", SubscriberUserID: "host1", SubscriptionID: "sub_seed1",
			Plan: "weekly", Tier: "0", Units: 4, PaidCents: 3600, SingleCents: 1900,
			StripeProductID: "prod_qnastage_sub", Interval: "week", IntervalCount: 4,
		}))
	}))
	_, err = r.product.StartSubscription(ctx, r.runner, "a", "sp1", "other", "seed1")
	require.ErrorIs(t, err, s.ErrConflict)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "a", SpaceID: "sp1", PayerUserID: "other", Ref: "seed1", PeriodStart: r.now, Offer: weeklyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)
	require.ErrorIs(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "wd1", "sp1", "other", "seed1", r.now), s.ErrConflict)
	_, err = r.product.CancelSubscription(ctx, r.runner, "", "sp1", "host1", "seed1", true)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.CancelSubscription(ctx, r.runner, "a", "sp1", "other", "seed1", true)
	require.ErrorIs(t, err, s.ErrConflict)
	_, err = r.product.UpdateSubscriptionCard(ctx, "sp1", "host1", "seed1", "", "https://a", "https://b")
	require.ErrorIs(t, err, s.ErrInvalid)

	// Direct hook error branches (bad keys, not found, mode mismatch, invoice validation, amount mismatch, settlement conflict, existing purchase conflict, DB errors, first-purchase err, apply write err, renewalRefused on nil Gate, factStopTime branches).
	badTx := errReadTx{ReadTransaction: corruptReadTx{err: errRail}, err: errRail}
	_, err = r.product.loadSubReady(ctx, badTx, stripesubs.SavedCard{Start: stripesubs.Start{Space: "bad/sp", Ref: "seed1"}})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = r.product.loadSubReady(ctx, badTx, stripesubs.SavedCard{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}})
	require.ErrorIs(t, err, errRail)
	_, err = r.product.loadSubTerms(ctx, badTx, stripesubs.Start{Space: "sp1", Ref: "seed1"})
	require.ErrorIs(t, err, errRail)
	_, err = r.product.loadSubRefused(ctx, badTx, stripesubs.Refusal{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}})
	require.ErrorIs(t, err, errRail)
	_, err = r.product.loadRenewalGate(ctx, badTx, stripesubs.Renewal{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}})
	require.ErrorIs(t, err, errRail)
	_, err = r.product.loadRenewalRefused(ctx, badTx, stripesubs.RenewalRefusal{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}})
	require.ErrorIs(t, err, errRail)
	_, err = r.product.loadSubFact(ctx, badTx, stripesubs.Fact{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}})
	require.ErrorIs(t, err, errRail)

	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// Live mode mismatch in Ready, Terms, RenewalGate, Facts.
		_, err = r.product.loadSubReady(ctx, tx, stripesubs.SavedCard{Start: stripesubs.Start{Space: "sp1", Ref: "seed1", Live: true}})
		require.ErrorIs(t, err, s.ErrConflict)
		_, err = r.product.loadSubTerms(ctx, tx, stripesubs.Start{Space: "sp1", Ref: "seed1", Live: true})
		require.ErrorIs(t, err, s.ErrConflict)
		_, err = r.product.loadRenewalGate(ctx, tx, stripesubs.Renewal{Start: stripesubs.Start{Space: "sp1", Ref: "seed1", Live: true}, Subscription: "sub_seed1"})
		require.ErrorIs(t, err, s.ErrConflict)
		a, err := r.product.loadRenewalGate(ctx, tx, stripesubs.Renewal{Start: stripesubs.Start{Space: "sp1", Ref: "seed1"}, Subscription: "sub_seed1", PeriodStart: r.now})
		require.NoError(t, err)
		_, ok := a.Approved()
		require.False(t, ok)

		// Fact mismatches and invalid paid invoice.
		_, err = r.product.loadSubFact(ctx, tx, stripesubs.Fact{Start: stripesubs.Start{Space: "sp1", Ref: "seed1", Live: true}, Subscription: stripeplumbing.Subscription{ID: "sub_seed1"}})
		require.ErrorIs(t, err, s.ErrConflict)
		_, err = r.product.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_seed1"}, ObservedAt: r.now,
		})
		require.ErrorIs(t, err, s.ErrInvalid)
		// Amount mismatch on paid invoice.
		_, err = r.product.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_seed1"}, ObservedAt: r.now,
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_badamt", Currency: "EUR", AmountPaid: 100, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28)},
		})
		require.ErrorIs(t, err, s.ErrConflict)
		// Invalid period duration rejected by Book.ApplySettlement.
		_, err = r.product.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_seed1"}, ObservedAt: r.now,
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_badper", Currency: "EUR", AmountPaid: 3600, PeriodStart: r.now, PeriodEnd: r.now.Add(time.Hour)},
		})
		require.ErrorIs(t, err, s.ErrInvalid)
		// Paid fact when already stopped marks StoppedAt on the new purchase.
		stStopped, err := r.product.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_seed1", Status: "canceled", CanceledAt: r.now}, ObservedAt: r.now,
			Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_stopped_p", Currency: "EUR", AmountPaid: 3600, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28)},
		})
		require.NoError(t, err)
		require.NotNil(t, stStopped.purchase.StoppedAt)
		require.Equal(t, r.now.UTC(), factStopTime(stripesubs.Fact{Subscription: stripeplumbing.Subscription{CanceledAt: r.now}}))
		return nil
	}))

	// Existing purchase conflict on KindPaid + DB read error on purchase lookup + FirstPurchase error.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(purchaseKey("sp1", "in_conflict"), &dbo4qnastage.PurchaseDbo{
			PayerUserID: "host1", OrderID: "other_order", PaymentID: "pi_other", Plan: "weekly", Tier: "0", Units: 4, PaidCents: 3600, SingleCents: 1900,
			PaidAt: r.now, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28), Revision: 1,
		}))
	}))
	paidFact := stripesubs.Fact{
		Kind: stripesubs.KindPaid, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
		Subscription: stripeplumbing.Subscription{ID: "sub_seed1"}, ObservedAt: r.now,
		Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_conflict", Currency: "EUR", AmountPaid: 3600, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28)},
	}
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err = r.product.loadSubFact(ctx, tx, paidFact)
		require.ErrorIs(t, err, s.ErrConflict)

		// Purchase get error (not NotFound).
		paidFact2 := paidFact
		paidFact2.Invoice = &stripeplumbing.SubscriptionInvoice{ID: "in_readerr", Currency: "EUR", AmountPaid: 3600, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28)}
		_, err = r.product.loadSubFact(ctx, errReadTx{ReadTransaction: tx, failKey: purchaseKey("sp1", "in_readerr").String(), err: errRail}, paidFact2)
		require.ErrorIs(t, err, errRail)

		// FirstPurchase prepare error.
		r.first.err = errors.New("first err")
		_, err = r.product.loadSubFact(ctx, tx, paidFact2)
		require.Error(t, err)
		r.first.err = nil
		return nil
	}))

	// Stop-purchase read error on KindEnded when LatestInvoiceID is set.
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(seedKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: "seed1", SubscriberUserID: "host1", SubscriptionID: "sub_seed1", LatestInvoiceID: "in_latest",
		}))
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err = r.product.loadSubFact(ctx, errReadTx{ReadTransaction: tx, failKey: purchaseKey("sp1", "in_latest").String(), err: errRail}, stripesubs.Fact{
			Kind: stripesubs.KindEnded, Start: stripesubs.Start{Space: "sp1", Ref: "seed1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_seed1", Status: "canceled"}, ObservedAt: r.now,
		})
		require.ErrorIs(t, err, errRail)
		return nil
	}))

	// applyRenewalRefused allocates Gate when nil & sets Ended on CodeEnded; applySubFact write error branches (Insert, Set).
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		err := r.product.applyRenewalRefused(ctx, tx, renewalRefusedState{
			key: seedKey, period: r.now, code: stripesubs.CodeEnded,
		}, &capabilities.Draft{}, noopEffects{})
		require.NoError(t, err)

		var b s.Book
		require.NoError(t, b.ApplySettlement(s.Settlement{
			OrderID: "seed1", ID: "in_wr", PaymentID: "pi_wr", Scope: s.Scope{SpaceID: "sp1", PayerUserID: "host1"},
			Offer: weeklyT0, PaidAt: r.now, Start: r.now, End: r.now.AddDate(0, 0, 28),
		}))
		st := subFactState{
			key: seedKey, sub: dbo4qnastage.SubscriptionDbo{StartRef: "seed1"},
			fact:           stripesubs.Fact{Kind: stripesubs.KindPaid, Invoice: &stripeplumbing.SubscriptionInvoice{ID: "in_wr"}, ObservedAt: r.now},
			insertPurchase: true, purchase: b[0], paidOffer: weeklyT0,
		}
		err = r.product.applySubFact(ctx, errWriteTx{ReadwriteTransaction: tx, insertErr: errRail}, st, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)

		st.insertPurchase = false
		err = r.product.applySubFact(ctx, errWriteTx{ReadwriteTransaction: tx, setErr: errRail}, st, &capabilities.Draft{}, noopEffects{})
		require.ErrorIs(t, err, errRail)
		return nil
	}))

	// DB transaction errors on StartSubscriptionCheckout, ApproveSubscriptionRenewal, WithdrawSubscriptionRenewal, readSubscription.
	rFail := newSubRig(t, nil, "prod_qnastage_sub")
	rFail.product.cfg.Store.db = closedInventoryReader{tx: corruptReadTx{err: errRail}}
	_, err = rFail.product.StartSubscription(ctx, rFail.runner, "a", "sp1", "host1", "ref1")
	require.ErrorIs(t, err, errRail)
	rFail.product.cfg.Store.db = rwFailDB{DB: r.db, queryErr: errRail}
	// Trigger non-NotFound Get error in RW transactions via errWriteTx DB wrapper.
	rFail.product.cfg.Store.db = getErrRWDB{DB: r.db, err: errRail}
	_, err = rFail.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "sp1", PayerUserID: "host1", Ref: "ref1", RequestID: "req1",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://a", CancelURL: "https://b",
	})
	require.ErrorIs(t, err, errRail)
	_, err = rFail.product.ApproveSubscriptionRenewal(ctx, rFail.runner, ApproveRenewalRequest{
		ActionID: "a", SpaceID: "sp1", PayerUserID: "host1", Ref: "ref1", PeriodStart: r.now, Offer: weeklyT0,
	})
	require.ErrorIs(t, err, errRail)
	err = rFail.product.WithdrawSubscriptionRenewal(ctx, rFail.runner, "wd1", "sp1", "host1", "ref1", r.now)
	require.ErrorIs(t, err, errRail)
}

func TestBoundedSubscriptionReviewBlockers1To4(t *testing.T) {
	ctx := t.Context()
	r := newSubRig(t, nil, "prod_qnastage_sub")
	weeklyT0, _ := s.SelectOffer("weekly", "0") // EUR 36.00 (3600)
	weeklyT1, _ := s.SelectOffer("weekly", "1") // EUR 56.00 (5600)
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	startSub := func(space, ref, reqID string) (string, stripeplumbing.GatedSubscription) {
		t.Helper()
		sess, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
			SpaceID: space, PayerUserID: "host1", Ref: ref, RequestID: reqID,
			Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
		})
		require.NoError(t, err)
		r.dispatch("checkout.session.completed", map[string]any{
			"id": sess.ID, "object": "checkout.session", "mode": "setup",
			"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": space, "ref": ref},
		})
		r.drain()
		for id, g := range r.subStripe.subs {
			if g.Metadata[stripemeta.KeyRef] == ref {
				return id, g
			}
		}
		t.Fatalf("subscription for %s not created", ref)
		return "", stripeplumbing.GatedSubscription{}
	}

	// --- Blocker 1 + Blocker 4 + Note 1 ---
	const (
		sp1  = "hostblk1"
		ref1 = "subblk1"
	)
	subID1, g1 := startSub(sp1, ref1, "req_blk1")
	p1Start, p1End := g1.CurrentPeriodStart, g1.CurrentPeriodEnd
	p2End := p1End.AddDate(0, 0, 28)

	// Note 1: Concurrent customer.subscription.updated (t2) commits BEFORE invoice.paid Period 1 (t1 < t2):
	// Period 1 PurchaseDbo is STILL inserted while preserving newer StripeObservedAt (t2)!
	r.now = p1Start.Add(10 * time.Second) // t2
	r.dispatch("customer.subscription.updated", map[string]any{"id": subID1, "object": "subscription", "metadata": g1.Metadata})
	t2 := r.readSub(sp1, ref1).StripeObservedAt
	r.now = p1Start.Add(2 * time.Second) // t1 < t2
	r.subStripe.invoices["in_b1_p1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b1_p1", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_create", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_AskSubBlk100001",
		PeriodStart: p1Start, PeriodEnd: p1End,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_b1_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.Equal(t, 3600, r.readPurchase(sp1, "in_b1_p1").PaidCents)
	require.Equal(t, 1, r.readSub(sp1, ref1).PaidPeriods)
	require.Equal(t, t2, r.readSub(sp1, ref1).StripeObservedAt, "newer SubscriptionDbo snapshot must not regress")

	// Blocker 1a: Unapproved Period 2 invoice.paid (even matching Period 1 price 3600!) is REJECTED.
	r.now = p1End.Add(time.Second)
	r.subStripe.invoices["in_b1_unapproved"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b1_unapproved", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_AskSubUnapp0001",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	_, err := r.dispatchErr("invoice.paid", map[string]any{
		"id": "in_b1_unapproved", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.ErrorIs(t, err, s.ErrConflict)
	require.Equal(t, 1, r.readSub(sp1, ref1).PaidPeriods)

	// Blocker 1b + Blocker 4: Approve Period 2 at Tier 1 (5600), verify mismatched PeriodStart does NOT clobber active Gate.
	r.now = p1End.Add(-2 * time.Hour)
	_, err = r.product.ChangeSubscriptionPrice(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "blk1-p2-t1", SpaceID: sp1, PayerUserID: "host1", Ref: ref1, PeriodStart: p1End, Offer: weeklyT1,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeExtended, r.drain()[0].RecordOutcome)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "blk4-mismatch", SpaceID: sp1, PayerUserID: "host1", Ref: ref1, PeriodStart: p1End.Add(time.Hour), Offer: weeklyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)
	require.Equal(t, 5600, r.readSub(sp1, ref1).Gate.PaidCents, "mismatched approval must never clobber active Period 2 gate")
	require.True(t, r.readSub(sp1, ref1).Gate.Approved)

	// Pay Period 2 at 5600 -> Gate consumed (Approved=false, Consumed=true), LastPaidPeriodEnd=p2End.
	r.now = p1End.Add(time.Minute)
	g1 = r.subStripe.subs[subID1]
	g1.CurrentPeriodStart, g1.CurrentPeriodEnd = p1End, p2End
	r.subStripe.subs[subID1] = g1
	r.subStripe.invoices["in_b1_p2"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b1_p2", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 5600, PaymentIntent: "pi_AskSubBlk100002",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_b1_p2", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.Equal(t, 5600, r.readPurchase(sp1, "in_b1_p2").PaidCents)
	require.True(t, r.readSub(sp1, ref1).Gate.Consumed)
	require.False(t, r.readSub(sp1, ref1).Gate.Approved)

	// Blocker B: Withdrawing an already-consumed (paid) period gate MUST return ErrConflict and NEVER cancel the active subscription!
	err = r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "blkB-consumed", sp1, "host1", ref1, p1End)
	require.ErrorIs(t, err, s.ErrConflict)
	require.Empty(t, r.drain(), "withdrawing a consumed period must not enqueue cancel")
	require.Empty(t, r.subStripe.subs[subID1].Metadata[stripesubs.MetadataGateCanceled], "active paid subscription must not be canceled")

	// Blocker 1c: Duplicate invoice ID for the SAME Period 2 is REJECTED (no double grant).
	r.now = p1End.Add(2 * time.Minute)
	r.subStripe.invoices["in_b1_p2_dup"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b1_p2_dup", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 5600, PaymentIntent: "pi_AskSubBlk100003",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	_, err = r.dispatchErr("invoice.paid", map[string]any{
		"id": "in_b1_p2_dup", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.ErrorIs(t, err, s.ErrConflict)
	require.ErrorContains(t, err, "overlapping period")
	require.Equal(t, 2, r.readSub(sp1, ref1).PaidPeriods)

	// Blocker 1d: Redelivered Period 1 invoice.paid AFTER Period 2 price change (3600 -> 5600) replays idempotently!
	r.now = p1End.Add(3 * time.Minute)
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_b1_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.Equal(t, 2, r.readSub(sp1, ref1).PaidPeriods)

	// --- Blocker 2: WithdrawSubscriptionRenewal AFTER OutcomeExtended cancels at Stripe! ---
	const (
		sp2  = "hostblk2"
		ref2 = "subblk2"
	)
	subID2, g2 := startSub(sp2, ref2, "req_blk2")
	r.now = g2.CurrentPeriodStart.Add(time.Second)
	r.subStripe.invoices["in_b2_p1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b2_p1", Customer: g2.Customer, Subscription: subID2, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_AskSubBlk200001",
		PeriodStart: g2.CurrentPeriodStart, PeriodEnd: g2.CurrentPeriodEnd,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_b2_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID2, "metadata": g2.Metadata}},
	})
	r.now = g2.CurrentPeriodEnd.Add(-2 * time.Hour)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "blk2-p2", SpaceID: sp2, PayerUserID: "host1", Ref: ref2, PeriodStart: g2.CurrentPeriodEnd, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeExtended, r.drain()[0].RecordOutcome)
	// Stripe error during GetGatedSubscription propagates.
	r.subStripe.getGatedErr = errRail
	require.ErrorIs(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "blk2-wd-err", sp2, "host1", ref2, g2.CurrentPeriodEnd), errRail)
	r.subStripe.getGatedErr = nil
	// Re-approve (or withdraw with nil runner while already extended on Stripe -> refuses with ErrConflict, never silent nil!).
	require.ErrorIs(t, r.product.WithdrawSubscriptionRenewal(ctx, nil, "", sp2, "host1", ref2, g2.CurrentPeriodEnd), s.ErrConflict)
	// Withdraw AFTER OutcomeExtended with runner + actionID -> enqueues Cancel(atPeriodEnd=true) -> MetadataGateCanceled stamped!
	require.NoError(t, r.product.WithdrawSubscriptionRenewal(ctx, r.runner, "blk2-wd-after", sp2, "host1", ref2, g2.CurrentPeriodEnd))
	require.Equal(t, stripesubs.OutcomeUpdated, r.drain()[0].RecordOutcome)
	require.NotEmpty(t, r.subStripe.subs[subID2].Metadata[stripesubs.MetadataGateCanceled])
	require.True(t, r.subStripe.subs[subID2].CancelAtPeriodEnd)
	// Withdrawn Period 2 invoice.paid is rejected too.
	r.subStripe.invoices["in_b2_p2_wd"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b2_p2_wd", Customer: g2.Customer, Subscription: subID2, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_AskSubBlk200002",
		PeriodStart: g2.CurrentPeriodEnd, PeriodEnd: g2.CurrentPeriodEnd.AddDate(0, 0, 28),
	}
	_, err = r.dispatchErr("invoice.paid", map[string]any{
		"id": "in_b2_p2_wd", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID2, "metadata": g2.Metadata}},
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// --- Blocker 3: G2 moneymodule (dispute open -> won -> refund -> failed -> dispute lost) + CheckFunding on G7 subscription period! ---
	const (
		sp3  = "hostblk3"
		ref3 = "subblk3"
		pi3  = "pi_AskSubG2000001"
	)
	subID3, g3 := startSub(sp3, ref3, "req_blk3")
	r.now = g3.CurrentPeriodStart.Add(time.Second)
	r.subStripe.invoices["in_b3_p1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_b3_p1", Customer: g3.Customer, Subscription: subID3, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: pi3,
		PeriodStart: g3.CurrentPeriodStart, PeriodEnd: g3.CurrentPeriodEnd,
	}
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_b3_p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID3, "metadata": g3.Metadata}},
	})
	// Approve Period 2 so we verify dispute_lost ALSO clears Gate.Approved and cancels Stripe!
	r.now = g3.CurrentPeriodEnd.Add(-2 * time.Hour)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "blk3-p2", SpaceID: sp3, PayerUserID: "host1", Ref: ref3, PeriodStart: g3.CurrentPeriodEnd, Offer: weeklyT0,
	})
	require.NoError(t, err)
	r.drain()

	// Strict G8 FundingAuthority that rejects every non-G8 order: G7 CheckFunding MUST pass via SubscriptionDbo + S1!
	strictStore, err := NewStore(r.db, &paymentPorts{at: r.now, check: func(context.Context) error { return s.ErrConflict }}, func() time.Time { return r.now })
	require.NoError(t, err)
	scope3 := s.Scope{SpaceID: sp3, PayerUserID: "host1"}
	avail, err := strictStore.ReadAvailability(ctx, scope3, r.now)
	require.NoError(t, err)
	require.Len(t, avail, 1)
	require.False(t, avail[0].Restricted)
	_, err = strictStore.ReadRenewal(ctx, scope3, "in_b3_p1")
	require.NoError(t, err)

	// Blocker A: Real Stripe subscription invoice PaymentIntents carry empty Metadata!
	// G2 must resolve the target via ListInvoicePayments -> ReadInvoiceSubscription.
	r.moneyStripe.setPayment(moneymodule.Payment{
		ID: pi3, Captured: 3600, Currency: "EUR", Live: false,
	})
	// Dispute open freezes PurchaseDbo & ReadAvailability reports Restricted!
	r.now = r.now.Add(time.Second)
	r.moneyStripe.setDispute(pi3, moneymodule.DisputeFacts{Open: true, Out: 3600})
	r.dispatch("charge.dispute.created", map[string]any{
		"id": "dp_sub_1", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	row3 := r.readPurchase(sp3, "in_b3_p1")
	require.True(t, row3.Restricted && row3.DisputeOpen && !row3.DisputeLost)
	_, err = strictStore.ReadRenewal(ctx, scope3, "in_b3_p1")
	require.ErrorIs(t, err, s.ErrFundingRestricted)

	// Dispute won unfreezes PurchaseDbo!
	r.now = r.now.Add(time.Second)
	r.moneyStripe.setDispute(pi3, moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0})
	r.dispatch("charge.dispute.closed", map[string]any{
		"id": "dp_sub_1", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	row3 = r.readPurchase(sp3, "in_b3_p1")
	require.False(t, row3.Restricted || row3.DisputeOpen || row3.DisputeLost)
	_, err = strictStore.ReadRenewal(ctx, scope3, "in_b3_p1")
	require.NoError(t, err)

	// Refund created freezes -> refund failed unfreezes!
	r.now = r.now.Add(time.Second)
	r.moneyStripe.setRefunds(pi3, moneymodule.Refund{ID: "re_sub_1", Status: moneymodule.RefundSucceeded, Amount: 1000})
	r.dispatch("refund.created", map[string]any{
		"id": "re_sub_1", "object": "refund", "payment_intent": pi3, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.True(t, r.readPurchase(sp3, "in_b3_p1").Restricted)
	r.now = r.now.Add(time.Second)
	r.moneyStripe.setRefunds(pi3, moneymodule.Refund{ID: "re_sub_1", Status: moneymodule.RefundFailed, Amount: 1000})
	r.dispatch("refund.failed", map[string]any{
		"id": "re_sub_1", "object": "refund", "payment_intent": pi3, "status": "failed",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.False(t, r.readPurchase(sp3, "in_b3_p1").Restricted)

	// Dispute lost stays frozen, fences SubscriptionDbo (GateCanceled=true, Gate.Approved=false, StoppedAt!=nil), sets PurchaseDbo.StoppedAt, and enqueues Stripe Cancel!
	r.now = r.now.Add(time.Second)
	r.moneyStripe.setDispute(pi3, moneymodule.DisputeFacts{Open: false, Lost: true, Out: 3600})
	r.dispatch("charge.dispute.closed", map[string]any{
		"id": "dp_sub_2", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	row3 = r.readPurchase(sp3, "in_b3_p1")
	require.True(t, row3.Restricted && !row3.DisputeOpen && row3.DisputeLost && row3.StoppedAt != nil)
	sub3 := r.readSub(sp3, ref3)
	require.True(t, sub3.GateCanceled && sub3.StoppedAt != nil && !sub3.Gate.Approved)
	r.drain()
	require.NotEmpty(t, r.subStripe.subs[subID3].Metadata[stripesubs.MetadataGateCanceled])

	// checkPurchaseFunding edge branches: wrong payer on SubscriptionDbo, S1 open while PurchaseDbo not yet restricted, S1 read error, SubscriptionDbo read error, stampedGateEnd invalid.
	require.True(t, stampedGateEnd("notanumber").IsZero())
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		lot3, err := readOne(ctx, tx, sp3, "in_b3_p1")
		require.NoError(t, err)
		wrongPayer := lot3
		wrongPayer.Scope.PayerUserID = "other"
		require.ErrorIs(t, strictStore.checkPurchaseFunding(ctx, tx, wrongPayer), s.ErrConflict)

		unrestrictedWithS1 := lot3
		unrestrictedWithS1.Restricted, unrestrictedWithS1.DisputeOpen, unrestrictedWithS1.DisputeLost = false, false, false
		require.ErrorIs(t, strictStore.checkPurchaseFunding(ctx, tx, unrestrictedWithS1), s.ErrFundingRestricted)
		require.ErrorIs(t, strictStore.checkPurchaseFunding(ctx, errReadTx{ReadTransaction: tx, failKey: paymentreversal.Key(pi3).String(), err: errRail}, unrestrictedWithS1), errRail)
		require.ErrorIs(t, strictStore.checkPurchaseFunding(ctx, errReadTx{ReadTransaction: tx, failKey: subscriptionKey(sp3, ref3).String(), err: errRail}, lot3), errRail)

		// readSubscriptionTargetTx mismatch/non-match branches.
		got, err := r.product.readSubscriptionTargetTx(ctx, tx, pi3, sp3, "wrongref")
		require.NoError(t, err)
		require.False(t, got.found)
		got, err = r.product.readSubscriptionTargetTx(ctx, tx, pi3, "bad space!", ref3)
		require.NoError(t, err)
		require.False(t, got.found)
		return nil
	}))

	// policyHook error branches on subscription disputeLost: SubscriptionDbo get err, live mode cancelRefs, purchase/sub tx.Update errors.
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		hook := r.product.policyHook()
		_, err := hook.Load(ctx, errReadTx{ReadTransaction: tx, failKey: subscriptionKey(sp3, ref3).String(), err: errRail}, moneymodule.Rights{
			State: moneymodule.PaymentState{PaymentID: pi3, DisputeLost: true, TargetOut: 3600}, Frozen: true, Ended: true,
		})
		require.ErrorIs(t, err, errRail)
		return nil
	}))
	// Test live=true mode branch in policyHook + update errors on PurchaseDbo and SubscriptionDbo.
	liveSubKey := subscriptionKey(sp3, "sublive1")
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, record.NewRecordWithData(liveSubKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: "sublive1", SubscriberUserID: "host1", Live: true, SubscriptionID: "sub_live1",
		})); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(purchaseKey(sp3, "in_live1"), &dbo4qnastage.PurchaseDbo{
			PayerUserID: "host1", OrderID: "sublive1", PaymentID: "pi_AskSubLive00001", Plan: "weekly", Tier: "0",
			Units: 4, PaidCents: 3600, SingleCents: 1900, PaidAt: r.now, PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28), Revision: 1,
		}))
	}))
	r.product.targets.Store("pi_AskSubLive00001", hostedTarget{
		found: true, subscription: true, entitleSpace: sp3, payingSpace: sp3, purchaseID: "in_live1", subRef: "sublive1",
	})
	hook := r.product.policyHook()
	var liveSt policyState
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		liveSt, err = hook.Load(ctx, tx, moneymodule.Rights{
			State: moneymodule.PaymentState{PaymentID: "pi_AskSubLive00001", DisputeLost: true, TargetOut: 3600}, Frozen: true, Ended: true,
		})
		return err
	}))
	require.Equal(t, "live", liveSt.cancelRefs["mode"])
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		require.ErrorIs(t, hook.Apply(ctx, errWriteTx{ReadwriteTransaction: tx, updateErr: errRail}, liveSt, &capabilities.Draft{}, noopEffects{}), errRail)
		subOnly := liveSt
		subOnly.writePurchase = false
		require.ErrorIs(t, hook.Apply(ctx, errWriteTx{ReadwriteTransaction: tx, updateErr: errRail}, subOnly, &capabilities.Draft{}, noopEffects{}), errRail)
		return nil
	}))
	// Cover valid stampedGateEnd timestamp, missing subscription target lookup,
	// Blocker A resolveSubscriptionOwner/resolvePaymentTarget branches, and late KindPaid after sub.StoppedAt.
	require.Equal(t, time.Unix(1798761600, 0).UTC(), stampedGateEnd("1798761600:1"))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		got, err := r.product.readSubscriptionTargetTx(ctx, tx, "pi_missing_sub_001", sp3, "")
		require.NoError(t, err)
		require.False(t, got.found)
		return nil
	}))
	// Direct metadata path on resolvePaymentTarget (non-empty pay.Metadata[KeySpace]).
	require.NoError(t, r.product.resolvePaymentTarget(ctx, moneymodule.Payment{
		ID:       "pi_meta_direct_001",
		Metadata: map[string]string{stripemeta.KeySpace: sp3},
	}, false))
	// Fallback to ReadSubscriptionMetadata when invoice metadata omits space.
	r.subStripe.readInvNoMeta = true
	spResolved, refResolved, err := r.product.resolveSubscriptionOwner(ctx, pi3, false)
	require.NoError(t, err)
	require.Equal(t, sp3, spResolved)
	require.Equal(t, ref3, refResolved)
	// ReadSubscriptionMetadata error propagates.
	r.subStripe.readSubMetaErr = errRail
	_, _, err = r.product.resolveSubscriptionOwner(ctx, pi3, false)
	require.ErrorIs(t, err, errRail)
	r.subStripe.readSubMetaErr = nil
	r.subStripe.readInvNoMeta = false
	// ListInvoicePayments error and more=true.
	r.subStripe.listInvErr = errRail
	require.ErrorIs(t, r.product.resolvePaymentTarget(ctx, moneymodule.Payment{ID: "pi_err_list_001"}, false), errRail)
	r.subStripe.listInvErr = nil
	r.subStripe.listInvMore = true
	_, _, err = r.product.resolveSubscriptionOwner(ctx, "pi_more_001", false)
	require.ErrorIs(t, err, s.ErrConflict)
	r.subStripe.listInvMore = false
	// ReadInvoiceSubscription error propagates.
	r.subStripe.readInvErr = errRail
	_, _, err = r.product.resolveSubscriptionOwner(ctx, pi3, false)
	require.ErrorIs(t, err, errRail)
	r.subStripe.readInvErr = nil
	// Other-product invoice, empty-space invoice, and conflicting owners across two invoices.
	r.subStripe.invoices["in_other_prod"] = stripeplumbing.SubscriptionInvoice{ID: "in_other_prod", Subscription: "sub_other_prod"}
	r.subStripe.invoices["in_no_space"] = stripeplumbing.SubscriptionInvoice{ID: "in_no_space", Subscription: "sub_no_space"}
	r.subStripe.readSubMetaMap = map[string]map[string]string{
		"sub_other_prod": {stripemeta.KeyProduct: "otherprod", stripemeta.KeySpace: "sp_other"},
		"sub_no_space":   {stripemeta.KeyProduct: ProductID},
	}
	r.subStripe.readInvNoMeta = true
	r.subStripe.listInvOverride = map[string][]string{
		"pi_mixed_001":    {"in_other_prod", "in_no_space", "in_b3_p1"},
		"pi_conflict_001": {"in_b3_p1", "in_b1_p1"},
	}
	spMixed, refMixed, err := r.product.resolveSubscriptionOwner(ctx, "pi_mixed_001", false)
	require.NoError(t, err)
	require.Equal(t, sp3, spMixed)
	require.Equal(t, ref3, refMixed)
	_, _, err = r.product.resolveSubscriptionOwner(ctx, "pi_conflict_001", false)
	require.ErrorIs(t, err, s.ErrConflict)
	r.subStripe.readInvNoMeta = false
	r.subStripe.listInvOverride = nil
	r.subStripe.readSubMetaMap = nil
	// No Subscriptions config or Stripe not implementing subscriptionInvoiceReader returns empty cleanly.
	noSubProd := &Product{cfg: ProductConfig{}}
	spNone, refNone, err := noSubProd.resolveSubscriptionOwner(ctx, pi3, false)
	require.NoError(t, err)
	require.Empty(t, spNone)
	require.Empty(t, refNone)
	nonReaderProd := &Product{cfg: ProductConfig{
		Subscriptions: &SubscriptionsConfig{Stripe: func(bool) stripesubs.Stripe { return struct{ stripesubs.Stripe }{} }},
	}}
	spNone, refNone, err = nonReaderProd.resolveSubscriptionOwner(ctx, pi3, false)
	require.NoError(t, err)
	require.Empty(t, spNone)
	require.Empty(t, refNone)
	// Second read-only tx error in resolvePaymentTarget after resolving subscription owner.
	rFail2 := newSubRig(t, nil, "prod_qnastage_sub")
	rFail2.subStripe.subs[subID3] = r.subStripe.subs[subID3]
	rFail2.subStripe.invoices["in_b3_p1"] = r.subStripe.invoices["in_b3_p1"]
	failSecondStore, err := hostedfundingdal.New(
		&secondROFailDB{DB: rFail2.db, err: errRail},
		rFail2.product.cfg.GrantSource.Store.Binding(),
		testIdentity{},
		hostedfundingdal.LegacyGuards{
			Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
			Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
				return nil
			},
		},
		&fakeSpaces{spaces: map[string]string{"host1": "personalhost1"}},
	)
	require.NoError(t, err)
	rFail2.product.cfg.GrantSource = &hostedfundingdal.GrantSource{Store: failSecondStore}
	require.ErrorIs(t, rFail2.product.resolvePaymentTarget(ctx, moneymodule.Payment{ID: pi3}, false), errRail)

	// Minor note: late KindPaid arriving after a newer cancel/delete already set sub.StoppedAt
	// copies sub.StoppedAt onto the newly inserted PurchaseDbo.
	stoppedKey := subscriptionKey(sp3, "sublate1")
	stoppedAt := r.now.Add(time.Hour).UTC().Truncate(time.Microsecond)
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(stoppedKey, &dbo4qnastage.SubscriptionDbo{
			StartRef: "sublate1", SubscriberUserID: "host1", SubscriptionID: "sub_late1",
			Plan: "weekly", Tier: "0", Units: 4, PaidCents: 3600, SingleCents: 1900,
			Interval: "week", IntervalCount: 4,
			StripeObservedAt: stoppedAt, StoppedAt: &stoppedAt, Ended: true,
		}))
	}))
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		stLate, err := r.product.loadSubFact(ctx, tx, stripesubs.Fact{
			Kind:         stripesubs.KindPaid,
			Start:        stripesubs.Start{Space: sp3, Ref: "sublate1"},
			Subscription: stripeplumbing.Subscription{ID: "sub_late1", Status: "active"},
			ObservedAt:   r.now,
			Invoice: &stripeplumbing.SubscriptionInvoice{
				ID: "in_late_paid1", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_AskSubLate00001",
				PeriodStart: r.now, PeriodEnd: r.now.AddDate(0, 0, 28),
			},
		})
		require.NoError(t, err)
		require.True(t, stLate.subStateStale)
		require.NotNil(t, stLate.purchase.StoppedAt)
		require.Equal(t, stoppedAt, *stLate.purchase.StoppedAt)
		require.False(t, stLate.purchase.Renewing)
		return nil
	}))
}

type secondROFailDB struct {
	dal.DB
	calls int
	err   error
}

func (d *secondROFailDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	d.calls++
	if d.calls >= 2 {
		return d.err
	}
	return d.DB.RunReadonlyTransaction(ctx, f, opts...)
}

type getErrRWDB struct {
	dal.DB
	err error
}

func (d getErrRWDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, errWriteTx{ReadwriteTransaction: tx, getErr: d.err})
	}, opts...)
}
