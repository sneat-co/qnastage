//go:build emulator

package emulatortest

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p4q "github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type emuSubStripe struct {
	mu             sync.Mutex
	now            func() time.Time
	seq            int
	sessions       map[string]stripeplumbing.SetupSession
	subs           map[string]stripeplumbing.GatedSubscription
	invoices       map[string]stripeplumbing.SubscriptionInvoice
	hostedInvoices map[string]stripeplumbing.HostedInvoice
	created        []stripeplumbing.NewSubscription
	extensions     []stripeplumbing.Extension
}

var _ stripesubs.Stripe = (*emuSubStripe)(nil)
var _ stripesubs.GateStripe = (*emuSubStripe)(nil)

func newEmuSubStripe(now func() time.Time) *emuSubStripe {
	return &emuSubStripe{
		now:            now,
		sessions:       map[string]stripeplumbing.SetupSession{},
		subs:           map[string]stripeplumbing.GatedSubscription{},
		invoices:       map[string]stripeplumbing.SubscriptionInvoice{},
		hostedInvoices: map[string]stripeplumbing.HostedInvoice{},
	}
}

func (f *emuSubStripe) EnsurePayerCustomer(_ context.Context, _, space string) (string, error) {
	return "cus_" + space, nil
}
func (f *emuSubStripe) EnsureProductPayerCustomer(_ context.Context, _, product, space string) (string, error) {
	return "cus_" + product + "_" + space, nil
}
func (f *emuSubStripe) GetCustomerTaxStatus(_ context.Context, _ string) (string, error) {
	return "supported", nil
}
func (f *emuSubStripe) RemoveInvoiceCredit(_ context.Context, _, _ string) error {
	return nil
}
func (f *emuSubStripe) CreateSetupCheckout(_ context.Context, req stripeplumbing.SetupCheckoutRequest) (stripeplumbing.SetupCheckout, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	id := fmt.Sprintf("cs_emu_setup_%d", f.seq)
	md := map[string]string{
		stripemeta.KeyProduct: req.Owner.Product, stripemeta.KeyScope: req.Owner.Scope,
		stripemeta.KeySpace: req.Owner.Space, stripemeta.KeyRef: req.Owner.Ref,
	}
	for k, v := range req.Metadata {
		md[k] = v
	}
	f.sessions[id] = stripeplumbing.SetupSession{
		ID: id, Mode: "setup", Status: "complete", Live: false,
		Customer: req.Customer, PaymentMethod: fmt.Sprintf("pm_emu_%d", f.seq), Metadata: md,
	}
	return stripeplumbing.SetupCheckout{ID: id, URL: "https://checkout.stripe.com/c/setup/" + id}, nil
}
func (f *emuSubStripe) GetSetupSession(_ context.Context, id string) (stripeplumbing.SetupSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sess, ok := f.sessions[id]
	if !ok {
		return stripeplumbing.SetupSession{}, fmt.Errorf("session %s not found", id)
	}
	return sess, nil
}
func (f *emuSubStripe) FindSubscription(_ context.Context, customer, product, scope, ref string) (stripeplumbing.Subscription, bool, error) {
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
func (f *emuSubStripe) CreateSubscription(_ context.Context, req stripeplumbing.NewSubscription, _ string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, req)
	f.seq++
	id := fmt.Sprintf("sub_emu_%d", f.seq)
	start := f.now().UTC().Truncate(time.Second)
	end := start.AddDate(0, 0, 28)
	md := map[string]string{
		stripemeta.KeyProduct: req.Owner.Product, stripemeta.KeyScope: req.Owner.Scope,
		stripemeta.KeySpace: req.Owner.Space, stripemeta.KeyRef: req.Owner.Ref,
	}
	g := stripeplumbing.GatedSubscription{
		Subscription: stripeplumbing.Subscription{
			ID: id, Customer: req.Customer, Status: "active", Live: false,
			CancelAtPeriodEnd: req.Gated, CurrentPeriodStart: start, CurrentPeriodEnd: end,
			Metadata: md, DefaultPaymentMethod: req.PaymentMethod,
			Item: stripeplumbing.SubscriptionItem{ID: "si_" + id, Price: req.Price},
		},
		Item: "si_" + id, PriceID: fmt.Sprintf("price_emu_%d", f.seq),
		UnitAmount: req.Price.UnitAmount, Currency: "EUR", Items: 1,
	}
	f.subs[id] = g
	return g.Subscription, nil
}
func (f *emuSubStripe) GetSubscription(_ context.Context, id string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subs[id].Subscription, nil
}
func (f *emuSubStripe) GetGatedSubscription(_ context.Context, id string) (stripeplumbing.GatedSubscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.subs[id], nil
}
func (f *emuSubStripe) GetInvoice(_ context.Context, id string) (stripeplumbing.SubscriptionInvoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.invoices[id], nil
}
func (f *emuSubStripe) PreviewRenewal(_ context.Context, subID, _ string, price stripeplumbing.SubscriptionPrice) (stripeplumbing.RenewalPreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.subs[subID]
	return stripeplumbing.RenewalPreview{
		PeriodStart: g.CurrentPeriodEnd, PeriodEnd: g.CurrentPeriodEnd.AddDate(0, 0, 28),
		Amount: price.UnitAmount, Currency: "EUR",
	}, nil
}
func (f *emuSubStripe) ExtendSubscription(_ context.Context, x stripeplumbing.Extension, _ string) (stripeplumbing.GatedSubscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.extensions = append(f.extensions, x)
	g := f.subs[x.Subscription]
	if x.StopAtPeriodEnd {
		g.CancelAtPeriodEnd = true
		g.CancelAt = time.Time{}
	} else {
		g.CancelAtPeriodEnd = false
		g.CancelAt = x.Until
	}
	if x.Price != (stripeplumbing.SubscriptionPrice{}) {
		g.Subscription.Item.Price = x.Price
		g.UnitAmount = x.Price.UnitAmount
		g.Currency = x.Price.Currency
	}
	for k, v := range x.Metadata {
		g.Metadata[k] = v
	}
	f.subs[x.Subscription] = g
	return g, nil
}
func (f *emuSubStripe) UpdateSubscription(_ context.Context, id string, u stripeplumbing.SubscriptionUpdate, _ string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.subs[id]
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
func (f *emuSubStripe) CancelSubscriptionNow(_ context.Context, id string) (stripeplumbing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.subs[id]
	g.Status = "canceled"
	g.EndedAt = f.now().UTC()
	f.subs[id] = g
	return g.Subscription, nil
}
func (f *emuSubStripe) ListSubscriptionInvoices(context.Context, string) ([]stripeplumbing.InvoiceRef, error) {
	return nil, nil
}
func (f *emuSubStripe) DeleteDraftInvoice(context.Context, string) error { return nil }
func (f *emuSubStripe) InvoiceHasWalletCredit(context.Context, string) (bool, error) {
	return false, nil
}
func (f *emuSubStripe) VoidInvoice(context.Context, string, string) error { return nil }
func (f *emuSubStripe) PayInvoice(context.Context, string, string) error  { return nil }
func (f *emuSubStripe) GetHostedInvoice(_ context.Context, id string) (stripeplumbing.HostedInvoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hostedInvoices[id], nil
}
func (f *emuSubStripe) GetPriceDetails(context.Context, string) (stripeplumbing.PriceDetails, error) {
	return stripeplumbing.PriceDetails{}, nil
}
func (f *emuSubStripe) InvoiceWalletCredits(context.Context, string) ([]stripeplumbing.InvoiceWalletCredit, error) {
	return nil, nil
}
func (f *emuSubStripe) AddInvoiceCredit(context.Context, stripeplumbing.NewInvoiceCredit, string) (stripeplumbing.InvoiceCreditResult, error) {
	return stripeplumbing.InvoiceCreditResult{}, nil
}
func (f *emuSubStripe) ListInvoicePayments(_ context.Context, pi string, _ bool) ([]string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, inv := range f.invoices {
		if inv.PaymentIntent == pi {
			out = append(out, inv.ID)
		}
	}
	return out, false, nil
}
func (f *emuSubStripe) ReadInvoiceSubscription(_ context.Context, invoice string, _ bool) (string, map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	inv, ok := f.invoices[invoice]
	if !ok {
		return "", nil, nil
	}
	g, ok := f.subs[inv.Subscription]
	if !ok {
		return inv.Subscription, nil, nil
	}
	return inv.Subscription, g.Metadata, nil
}
func (f *emuSubStripe) ReadSubscriptionMetadata(_ context.Context, id string, _ bool) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g, ok := f.subs[id]
	if !ok {
		return nil, nil
	}
	return g.Metadata, nil
}

func TestAskStageBoundedSubscriptionsOnFirestoreEmulator(t *testing.T) {
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: p4q.ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	db := emulatorDB(t)
	ctx := t.Context()

	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	subStripe := newEmuSubStripe(clock)

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_asksubemu"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, emuIdentity{}, noLegacy, emuSpaces{"host1": "personalhost1"})
	require.NoError(t, err)
	hostedDB := hostedStore.Database()

	queue := &emuTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: hostedDB, Tasks: queue, Now: clock})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, p4q.ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: p4q.ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := p4q.NewStore(hostedDB, emuFundingNoop{}, clock)
	require.NoError(t, err)

	moneyStripe := newEmuStripe()
	prod, err := p4q.NewProduct(p4q.ProductConfig{
		Scope:       "emulators",
		Store:       store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:      emuOffers{},
		Stripe:      moneyStripe,
		Disputes:    moneyStripe,
		Subscriptions: &p4q.SubscriptionsConfig{
			Stripe:          func(bool) stripesubs.Stripe { return subStripe },
			StripeProductID: "prod_emu_sub",
		},
		Now: clock,
	})
	require.NoError(t, err)

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod.Capability))
	disp, err := stripeevents.New(stripeevents.Config{DB: hostedDB, Registry: reg, Scope: "emulators", Tasks: queue, Now: clock})
	require.NoError(t, err)

	evtSeq := 0
	dispatchErr := func(typ string, obj map[string]any) (exactlyonce.Result, error) {
		t.Helper()
		evtSeq++
		raw, err := json.Marshal(obj)
		require.NoError(t, err)
		return disp.Dispatch(ctx, stripeevents.Event{ID: fmt.Sprintf("evt_emug7_%d", evtSeq), Type: typ, Live: false, Created: now.Unix(), Object: raw})
	}
	dispatch := func(typ string, obj map[string]any) exactlyonce.Result {
		t.Helper()
		res, err := dispatchErr(typ, obj)
		require.NoError(t, err)
		return res
	}
	drain := func() []exactlyonce.Result {
		t.Helper()
		var out []exactlyonce.Result
		for {
			task, ok := queue.pop()
			if !ok {
				return out
			}
			res, err := runner.Run(ctx, task.Ref)
			require.NoError(t, err)
			out = append(out, res)
		}
	}

	weeklyT0, err := s.SelectOffer("weekly", "0") // 4 shows, EUR 36.00 (3600 cents)
	require.NoError(t, err)
	weeklyT1, err := s.SelectOffer("weekly", "1") // 4 shows, EUR 56.00 (5600 cents)
	require.NoError(t, err)
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}

	// 1. Bounded start (no trial, gated) -> Period 1 paid (EUR 36.00) -> Period 2 approved -> Price change through gate (EUR 56.00) -> Period 2 paid -> Stale skipped -> Unapproved Period 3 refused & ended.
	const (
		space1 = "emusubhost1"
		payer  = "host1"
		ref1   = "emusubref1"
	)
	sess, err := prod.StartSubscriptionCheckout(ctx, p4q.SubscriptionCheckoutRequest{
		SpaceID: space1, PayerUserID: payer, Ref: ref1, RequestID: "emu_req_sub1",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators", "space": space1, "ref": ref1},
	})
	drain()
	require.Len(t, subStripe.created, 1)
	require.True(t, subStripe.created[0].TrialEnd.IsZero())
	require.True(t, subStripe.created[0].Gated)

	subID1 := "sub_emu_2"
	g1 := subStripe.subs[subID1]
	p1Start, p1End := g1.CurrentPeriodStart, g1.CurrentPeriodEnd
	now = p1Start.Add(time.Second)
	dispatch("customer.subscription.created", map[string]any{"id": subID1, "object": "subscription", "metadata": g1.Metadata})

	now = p1Start.Add(2 * time.Second)
	subStripe.invoices["in_emup1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emup1", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_create", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_EmuSubBlk000001",
		PeriodStart: p1Start, PeriodEnd: p1End,
	}
	dispatch("invoice.paid", map[string]any{
		"id": "in_emup1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	// Store.Read returns ONLY the PurchaseDbo (SubscriptionDbo does not match payerUserID query).
	book, err := store.Read(ctx, s.Scope{SpaceID: space1, PayerUserID: payer})
	require.NoError(t, err)
	require.Len(t, book, 1)
	require.Equal(t, 3600, book[0].Offer.PaidCents)

	// Blocker 1: Unapproved Period 2 invoice.paid is rejected on real Firestore!
	p2End := p1End.AddDate(0, 0, 28)
	subStripe.invoices["in_emu_unapp"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emu_unapp", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_EmuSubUnapp001",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	_, err = dispatchErr("invoice.paid", map[string]any{
		"id": "in_emu_unapp", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// Approve Period 2 at EUR 36.00 -> then ChangePrice through RenewalGate to EUR 56.00 (direct ChangePrice returns ErrGatedPrice).
	now = p1End.Add(-24 * time.Hour)
	_, err = prod.ApproveSubscriptionRenewal(ctx, runner, p4q.ApproveRenewalRequest{
		ActionID: "emu-p2-t0", SpaceID: space1, PayerUserID: payer, Ref: ref1, PeriodStart: p1End, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeExtended, drain()[0].RecordOutcome)

	_, err = prod.Subs().ChangePrice(ctx, runner, "ren_emu_direct_price_01", stripesubs.Command{Space: space1, Ref: ref1, Subscription: subID1})
	require.ErrorIs(t, err, stripesubs.ErrGatedPrice)

	now = p1End.Add(-12 * time.Hour)
	_, err = prod.ChangeSubscriptionPrice(ctx, runner, p4q.ApproveRenewalRequest{
		ActionID: "emu-p2-t1", SpaceID: space1, PayerUserID: payer, Ref: ref1, PeriodStart: p1End, Offer: weeklyT1,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeExtended, drain()[0].RecordOutcome)
	require.Equal(t, int64(5600), subStripe.subs[subID1].UnitAmount)

	// Blocker 4: Mismatched PeriodStart rejected without clobbering active Period 2 gate!
	_, err = prod.ApproveSubscriptionRenewal(ctx, runner, p4q.ApproveRenewalRequest{
		ActionID: "emu-p2-bad", SpaceID: space1, PayerUserID: payer, Ref: ref1, PeriodStart: p1End.Add(time.Hour), Offer: weeklyT0,
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// Period 2 paid at EUR 56.00 (5600 cents).
	now = p1End.Add(time.Minute)
	g1 = subStripe.subs[subID1]
	g1.CurrentPeriodStart, g1.CurrentPeriodEnd = p1End, p2End
	subStripe.subs[subID1] = g1
	subStripe.invoices["in_emup2"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emup2", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 5600, PaymentIntent: "pi_EmuSubBlk000002",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	dispatch("invoice.paid", map[string]any{
		"id": "in_emup2", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	lot2 := read[dbo4qnastage.PurchaseDbo](t, hostedDB, dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space1), "in_emup2"))
	require.Equal(t, 5600, lot2.PaidCents)
	require.Equal(t, "1", lot2.Tier)

	// Blocker 1: Period 1 replay after Period 2 price change succeeds idempotently; duplicate Period 2 invoice is rejected!
	now = p1End.Add(2 * time.Minute)
	dispatch("invoice.paid", map[string]any{
		"id": "in_emup1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	subStripe.invoices["in_emup2_dup"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emup2_dup", Customer: g1.Customer, Subscription: subID1, Status: "paid",
		BillingReason: "subscription_cycle", Currency: "EUR", AmountPaid: 5600, PaymentIntent: "pi_EmuSubDup000002",
		PeriodStart: p1End, PeriodEnd: p2End,
	}
	_, err = dispatchErr("invoice.paid", map[string]any{
		"id": "in_emup2_dup", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID1, "metadata": g1.Metadata}},
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// Blocker B on real Firestore: withdrawing an already-consumed (paid) period returns ErrConflict and never cancels Stripe!
	err = prod.WithdrawSubscriptionRenewal(ctx, runner, "emu-wd-consumed", space1, payer, ref1, p1End)
	require.ErrorIs(t, err, s.ErrConflict)
	require.Empty(t, drain())
	require.Empty(t, subStripe.subs[subID1].Metadata[stripesubs.MetadataGateCanceled])

	// Stale stripeObservedAt snapshot is skipped with zero writes on real Firestore!
	subKey1 := dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space1), p4q.SubscriptionDocID(ref1))
	obsBefore := read[dbo4qnastage.SubscriptionDbo](t, hostedDB, subKey1).StripeObservedAt
	now = obsBefore.Add(-10 * time.Second)
	g1.Status = "past_due"
	subStripe.subs[subID1] = g1
	staleRes := dispatch("customer.subscription.updated", map[string]any{"id": subID1, "object": "subscription", "metadata": g1.Metadata})
	require.Equal(t, stripesubs.OutcomeStale, staleRes.RecordOutcome)
	require.Equal(t, "active", read[dbo4qnastage.SubscriptionDbo](t, hostedDB, subKey1).Status)

	// Unapproved Period 3 refused (CodeNotApproved) -> subscription ends at p2End!
	_, err = prod.Subs().ApproveRenewal(ctx, runner, "ren_emu_unapproved_p3_01", stripesubs.Renewal{
		Start: stripesubs.Start{Space: space1, Ref: ref1}, Subscription: subID1, PeriodStart: p2End,
	})
	require.ErrorIs(t, err, exactlyonce.ErrRefused)

	now = p2End.Add(time.Second)
	g1.Status = "canceled"
	g1.EndedAt = p2End
	subStripe.subs[subID1] = g1
	dispatch("customer.subscription.deleted", map[string]any{"id": subID1, "object": "subscription", "metadata": g1.Metadata})
	require.True(t, read[dbo4qnastage.SubscriptionDbo](t, hostedDB, subKey1).Ended)
	require.NotNil(t, read[dbo4qnastage.PurchaseDbo](t, hostedDB, dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space1), "in_emup2")).StoppedAt)

	// 2. Second bounded subscription: Cancel stamps MetadataGateCanceled -> post-cancel renewal refused with CodeCanceled!
	const (
		space2 = "emusubhost2"
		ref2   = "emusubref2"
	)
	sess2, err := prod.StartSubscriptionCheckout(ctx, p4q.SubscriptionCheckoutRequest{
		SpaceID: space2, PayerUserID: payer, Ref: ref2, RequestID: "emu_req_sub2",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	dispatch("checkout.session.completed", map[string]any{
		"id": sess2.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators", "space": space2, "ref": ref2},
	})
	drain()
	subID2 := "sub_emu_4"
	g2 := subStripe.subs[subID2]
	now = g2.CurrentPeriodStart.Add(time.Second)
	subStripe.invoices["in_emuc1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emuc1", Customer: g2.Customer, Subscription: subID2, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: "pi_emuc1",
		PeriodStart: g2.CurrentPeriodStart, PeriodEnd: g2.CurrentPeriodEnd,
	}
	dispatch("invoice.paid", map[string]any{
		"id": "in_emuc1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID2, "metadata": g2.Metadata}},
	})
	_, err = prod.CancelSubscription(ctx, runner, "emu-cancel-2", space2, payer, ref2, true)
	require.NoError(t, err)
	drain()
	require.NotEmpty(t, subStripe.subs[subID2].Metadata[stripesubs.MetadataGateCanceled])

	// Attempt approval after cancel -> refused by gate with CodeCanceled!
	_, err = prod.ApproveSubscriptionRenewal(ctx, runner, p4q.ApproveRenewalRequest{
		ActionID: "emu-post-cancel", SpaceID: space2, PayerUserID: payer, Ref: ref2, PeriodStart: g2.CurrentPeriodEnd, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeRenewalRefused, drain()[0].RecordOutcome)
	subKey2 := dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space2), p4q.SubscriptionDocID(ref2))
	sub2 := read[dbo4qnastage.SubscriptionDbo](t, hostedDB, subKey2)
	require.True(t, sub2.GateCanceled)
	require.Equal(t, stripesubs.CodeCanceled, sub2.Gate.LastRefusalCode)

	now = now.Add(time.Minute)
	dispatch("customer.subscription.updated", map[string]any{"id": subID2, "object": "subscription", "metadata": subStripe.subs[subID2].Metadata})
	require.NotNil(t, read[dbo4qnastage.PurchaseDbo](t, hostedDB, dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space2), "in_emuc1")).StoppedAt)

	// 3. Blocker 2 + Blocker 3 on real Firestore: Withdraw after OutcomeExtended cancels at Stripe; G2 dispute open/won/lost freezes, unfreezes, and fences SubscriptionDbo!
	const (
		space3 = "emusubhost3"
		ref3   = "emusubref3"
		pi3    = "pi_EmuSubG20000003"
	)
	sess3, err := prod.StartSubscriptionCheckout(ctx, p4q.SubscriptionCheckoutRequest{
		SpaceID: space3, PayerUserID: payer, Ref: ref3, RequestID: "emu_req_sub3",
		Offer: weeklyT0, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	dispatch("checkout.session.completed", map[string]any{
		"id": sess3.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators", "space": space3, "ref": ref3},
	})
	drain()
	subID3 := "sub_emu_6"
	g3 := subStripe.subs[subID3]
	now = g3.CurrentPeriodStart.Add(time.Second)
	subStripe.invoices["in_emug2p1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_emug2p1", Customer: g3.Customer, Subscription: subID3, Status: "paid",
		Currency: "EUR", AmountPaid: 3600, PaymentIntent: pi3,
		PeriodStart: g3.CurrentPeriodStart, PeriodEnd: g3.CurrentPeriodEnd,
	}
	dispatch("invoice.paid", map[string]any{
		"id": "in_emug2p1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID3, "metadata": g3.Metadata}},
	})
	// Approve Period 2 -> OutcomeExtended -> WithdrawSubscriptionRenewal cancels at Stripe!
	now = g3.CurrentPeriodEnd.Add(-4 * time.Hour)
	_, err = prod.ApproveSubscriptionRenewal(ctx, runner, p4q.ApproveRenewalRequest{
		ActionID: "emu-wd3-p2", SpaceID: space3, PayerUserID: payer, Ref: ref3, PeriodStart: g3.CurrentPeriodEnd, Offer: weeklyT0,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeExtended, drain()[0].RecordOutcome)
	require.NoError(t, prod.WithdrawSubscriptionRenewal(ctx, runner, "emu-wd3-after", space3, payer, ref3, g3.CurrentPeriodEnd))
	require.Equal(t, stripesubs.OutcomeUpdated, drain()[0].RecordOutcome)
	require.NotEmpty(t, subStripe.subs[subID3].Metadata[stripesubs.MetadataGateCanceled])

	// G2 dispute open -> freezes bounded subscription PurchaseDbo -> won unfreezes -> lost stays frozen & fences SubscriptionDbo!
	// Blocker A: Metadata is nil on real Stripe subscription invoice PaymentIntents!
	moneyStripe.payments[pi3] = moneymodule.Payment{
		ID: pi3, Captured: 3600, Currency: "EUR", Live: false,
	}
	now = now.Add(time.Second)
	moneyStripe.disputes[pi3] = moneymodule.DisputeFacts{Open: true, Out: 3600}
	dispatch("charge.dispute.created", map[string]any{
		"id": "dp_emusub1", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"},
	})
	p3Key := dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space3), "in_emug2p1")
	p3Row := read[dbo4qnastage.PurchaseDbo](t, hostedDB, p3Key)
	require.True(t, p3Row.Restricted && p3Row.DisputeOpen && !p3Row.DisputeLost)

	now = now.Add(time.Second)
	moneyStripe.disputes[pi3] = moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0}
	dispatch("charge.dispute.closed", map[string]any{
		"id": "dp_emusub1", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"},
	})
	p3Row = read[dbo4qnastage.PurchaseDbo](t, hostedDB, p3Key)
	require.False(t, p3Row.Restricted || p3Row.DisputeOpen || p3Row.DisputeLost)

	now = now.Add(time.Second)
	moneyStripe.disputes[pi3] = moneymodule.DisputeFacts{Open: false, Lost: true, Out: 3600}
	dispatch("charge.dispute.closed", map[string]any{
		"id": "dp_emusub2", "object": "dispute", "payment_intent": pi3,
		"metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"},
	})
	p3Row = read[dbo4qnastage.PurchaseDbo](t, hostedDB, p3Key)
	require.True(t, p3Row.Restricted && !p3Row.DisputeOpen && p3Row.DisputeLost && p3Row.StoppedAt != nil)
	sub3Row := read[dbo4qnastage.SubscriptionDbo](t, hostedDB, dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space3), p4q.SubscriptionDocID(ref3)))
	require.True(t, sub3Row.GateCanceled && sub3Row.StoppedAt != nil)
}
