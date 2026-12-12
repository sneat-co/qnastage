package purchase4qnastage

import (
	"context"
	"encoding/json"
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
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/wallets/walletdbo"
	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type testIdentity struct{}

func (testIdentity) Authorize(context.Context, dal.ReadTransaction, h.Scope, string, string) error {
	return nil
}
func (testIdentity) Customer(_ context.Context, _ dal.ReadTransaction, _ h.Scope, _, payer string) (string, error) {
	return "cus_" + payer, nil
}

type fakeTaskQueue struct {
	mu    sync.Mutex
	tasks []exactlyonce.Task
}

func (q *fakeTaskQueue) Create(_ context.Context, t exactlyonce.Task) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tasks = append(q.tasks, t)
	return nil
}
func (*fakeTaskQueue) Exists(context.Context, string) (bool, error) { return false, nil }

func (q *fakeTaskQueue) pop() (exactlyonce.Task, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tasks) == 0 {
		return exactlyonce.Task{}, false
	}
	t := q.tasks[0]
	q.tasks = q.tasks[1:]
	return t, true
}

type fakeStripe struct {
	mu       sync.Mutex
	payments map[string]moneymodule.Payment
	refunds  map[string][]moneymodule.Refund
	disputes map[string]moneymodule.DisputeFacts
	created  []moneymodule.NewRefund
	seq      int
}

func newFakeStripe() *fakeStripe {
	return &fakeStripe{
		payments: map[string]moneymodule.Payment{},
		refunds:  map[string][]moneymodule.Refund{},
		disputes: map[string]moneymodule.DisputeFacts{},
	}
}

func (f *fakeStripe) setPayment(p moneymodule.Payment) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.payments[p.ID] = p
}

func (f *fakeStripe) setRefunds(pi string, rs ...moneymodule.Refund) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refunds[pi] = append([]moneymodule.Refund(nil), rs...)
}

func (f *fakeStripe) setDispute(pi string, d moneymodule.DisputeFacts) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disputes[pi] = d
}

func (f *fakeStripe) ReadPayment(_ context.Context, _, pi string, _ bool) (moneymodule.Payment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.payments[pi]
	if !ok {
		return moneymodule.Payment{}, fmt.Errorf("payment %s not found", pi)
	}
	return p, nil
}

func (f *fakeStripe) ListRefunds(_ context.Context, _, pi string, _ bool) ([]moneymodule.Refund, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]moneymodule.Refund(nil), f.refunds[pi]...), nil
}

func (f *fakeStripe) ReadRefund(_ context.Context, _, re string, _ bool) (moneymodule.Refund, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, list := range f.refunds {
		for _, r := range list {
			if r.ID == re {
				return r, nil
			}
		}
	}
	return moneymodule.Refund{}, fmt.Errorf("refund %s not found", re)
}

func (f *fakeStripe) CreateRefund(_ context.Context, _ string, _ bool, r moneymodule.NewRefund, _ string) (moneymodule.Refund, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	f.created = append(f.created, r)
	created := moneymodule.Refund{
		ID:      fmt.Sprintf("re_sent_%d", f.seq),
		Status:  moneymodule.RefundSucceeded,
		Amount:  r.Amount,
		Request: r.Request,
		Reason:  r.Reason,
	}
	f.refunds[r.PaymentIntent] = append(f.refunds[r.PaymentIntent], created)
	return created, nil
}

func (f *fakeStripe) ReadDisputes(_ context.Context, _ string, pay moneymodule.Payment) (moneymodule.DisputeFacts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disputes[pay.ID], nil
}

type mapOffers map[string]s.Offer

func (m mapOffers) OriginalOffer(o cp.HostedOrder) (s.Offer, error) {
	offer, ok := m[o.SKU]
	if !ok {
		return s.Offer{}, s.ErrConflict
	}
	return offer, nil
}

type productRig struct {
	t           *testing.T
	db          dal.DB
	now         time.Time
	store       *Store
	hostedStore *hostedfundingdal.Store
	funding     *h.LiveFunding
	runner      *exactlyonce.Runner
	queue       *fakeTaskQueue
	stripe      *fakeStripe
	events      *stripeevents.Dispatcher
	product     *Product
	refs        *fakeReferrals
	spaces      *fakeSpaces
	offers      mapOffers
	evtSeq      int
}

func newProductRig(t *testing.T) *productRig {
	t.Helper()
	db := sneatcoretesting.NewInMemoryTestDB()
	now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
	r := &productRig{
		t:      t,
		db:     db,
		now:    now,
		queue:  &fakeTaskQueue{},
		stripe: newFakeStripe(),
		refs:   &fakeReferrals{rec: fixedReferrer(now.Add(-24 * time.Hour))},
		spaces: &fakeSpaces{spaces: map[string]string{"payer": "personalpayer", "partner": partnerSpace}},
		offers: mapOffers{
			"qnastage_pack5_2500":   {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 2500, SingleCents: 500},
			"qnastage_pack5_250000": {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 250000, SingleCents: 50000},
			"qnastage_pack5_0_v2":   {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900},
		},
	}
	clock := func() time.Time { return r.now }
	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_askstage"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, testIdentity{}, noLegacy, r.spaces)
	require.NoError(t, err)
	r.hostedStore = hostedStore
	hostedDB := hostedStore.Database()

	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: hostedDB, Tasks: r.queue, Now: clock})
	require.NoError(t, err)
	r.runner = runner

	granter, err := hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	r.funding = funding

	store, err := NewStore(hostedDB, &paymentPorts{at: now}, clock)
	require.NoError(t, err)
	r.store = store

	grantSrc := &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding}
	prod, err := NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       store,
		GrantSource: grantSrc,
		Offers:      r.offers,
		Stripe:      r.stripe,
		Disputes:    r.stripe,
		Referrals: &ReferralHoldConfig{
			Referrals:      testReferralConfig(r.refs),
			Spaces:         r.spaces,
			RateBP:         1000, // 10%
			HoldDays:       14,
			DurationMonths: 12,
		},
		Now: clock,
	})
	require.NoError(t, err)
	r.product = prod

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod.Capability))
	disp, err := stripeevents.New(stripeevents.Config{DB: hostedDB, Registry: reg, Scope: "testscope", Tasks: r.queue, Now: clock})
	require.NoError(t, err)
	r.events = disp
	return r
}

func (r *productRig) grantPack(spaceID, payer, orderID, invoiceID, pi, sku string, amount int64) {
	r.t.Helper()
	r.grantOrder(stripeplumbing.TestHostedOrder{
		ID: orderID, SpaceID: spaceID, PayerUserID: payer, SKU: sku, PriceID: "price_pack5", AmountMinor: amount, Currency: "EUR",
	}, invoiceID, pi)
}

func (r *productRig) grantOrder(order stripeplumbing.TestHostedOrder, invoiceID, pi string) stripeplumbing.TestHostedPayment {
	r.t.Helper()
	ctx := r.t.Context()
	admitted, err := r.funding.AdmitVerifiedPack(ctx, order, "cus_"+order.PayerUserID)
	require.NoError(r.t, err)
	require.NoError(r.t, r.funding.BeginHostedDispatch(ctx, admitted))
	require.NoError(r.t, r.funding.BindHostedSession(ctx, admitted, "cs_live_"+order.ID))
	if r.now.Before(admitted.CreatedAt.Add(time.Second)) {
		r.now = admitted.CreatedAt.Add(time.Second)
	}
	pay := stripeplumbing.TestHostedPayment{
		OrderID: order.ID, InvoiceID: invoiceID, PaymentID: pi, Currency: "EUR", AmountMinor: order.PaidMinor(), PaidAt: r.now,
	}
	require.NoError(r.t, r.funding.ApplyHostedPayment(ctx, pay))
	r.stripe.setPayment(moneymodule.Payment{
		ID: pi, Captured: pay.AmountMinor, Currency: "EUR", Live: true,
		Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "testscope", stripemeta.KeySpace: order.SpaceID},
	})
	return pay
}

func (r *productRig) drainTasks() {
	r.t.Helper()
	for {
		task, ok := r.queue.pop()
		if !ok {
			return
		}
		if task.Ref.Effect == moneymodule.EffectRefundCheck {
			continue // 24h05m check task; exercised separately
		}
		res, err := r.runner.Run(r.t.Context(), task.Ref)
		require.NoError(r.t, err, "task %s/%s failed", task.Ref.Product, task.Ref.Effect)
		require.NotEmpty(r.t, res.Outcome)
	}
}

func (r *productRig) dispatchEvent(typ string, obj map[string]any) (exactlyonce.Result, error) {
	r.t.Helper()
	r.evtSeq++
	r.now = r.now.Add(time.Second)
	raw, err := json.Marshal(obj)
	require.NoError(r.t, err)
	return r.events.Dispatch(r.t.Context(), stripeevents.Event{
		ID:     fmt.Sprintf("evt_ask_%d", r.evtSeq),
		Type:   typ,
		Live:   true,
		Object: raw,
	})
}

func (r *productRig) readPurchase(spaceID, invoiceID string) dbo4qnastage.PurchaseDbo {
	r.t.Helper()
	var row dbo4qnastage.PurchaseDbo
	require.NoError(r.t, r.db.Get(r.t.Context(), record.NewRecordWithData(purchaseKey(spaceID, invoiceID), &row)))
	return row
}

func (r *productRig) walletCard(spaceID string) cp.WalletBalanceCard {
	r.t.Helper()
	var card cp.WalletBalanceCard
	require.NoError(r.t, r.db.RunReadonlyTransaction(r.t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		card, err = cp.WalletBalanceTx(ctx, tx, spaceID, ProductID, "EUR")
		return err
	}))
	return card
}

func (r *productRig) deliverShows(spaceID, invoiceID string, showIDs ...string) {
	r.t.Helper()
	require.NoError(r.t, r.db.RunReadwriteTransaction(r.t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, spaceID, invoiceID)
		if err != nil {
			return err
		}
		for _, id := range showIDs {
			lot.Uses = append(lot.Uses, s.Use{ShowID: id, Delivered: true})
			lot.Revision++
			end := r.now
			show := dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, PurchaseID: invoiceID, EndedAt: &end}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(spaceID), ShowID: id}), &show)); err != nil {
				return err
			}
		}
		return writeOne(ctx, tx, lot)
	}))
}

// Concrete journey: 5 shows EUR 2500 -> 2 used -> return 3 for EUR 1500 ->
// partial refund (EUR 500) -> full refund (EUR 2500, cap-first takes remaining
// EUR 1000) -> refund failed restores EUR 1500.
func TestAskStagePackGrantReturnAndRefundLifecycle(t *testing.T) {
	r := newProductRig(t)
	const (
		showSpace   = "spacehost1"
		payer       = "payer"
		payingSpace = "personalpayer" // resolved from r.spaces
		orderID     = "ord_pack5_2500"
		invoiceID   = "in_pack5_2500"
		pi          = "pi_AskStagePack000001"
	)

	// 1. G8 OnGrant: buy 5 shows for EUR 2500 (500/show).
	r.grantPack(showSpace, payer, orderID, invoiceID, pi, "qnastage_pack5_2500", 2500)
	// Redelivered grant is a no-op duplicate (idempotent).
	require.NoError(t, r.funding.ApplyHostedPayment(t.Context(), stripeplumbing.TestHostedPayment{
		OrderID: orderID, InvoiceID: invoiceID, PaymentID: pi, Currency: "EUR", AmountMinor: 2500, PaidAt: r.now,
	}))
	row := r.readPurchase(showSpace, invoiceID)
	require.Equal(t, 5, row.Units)
	require.Equal(t, 2500, row.PaidCents)
	require.Equal(t, 500, row.SingleCents)
	require.False(t, row.Closed)

	// 2. Deliver 2 shows -> 3 unused remain (worth EUR 1500).
	r.deliverShows(showSpace, invoiceID, "show1", "show2")
	row = r.readPurchase(showSpace, invoiceID)
	require.Equal(t, 2, row.Delivered)
	require.Equal(t, int64(3), row.Revision)

	// 3. K5b OnReturn via ActionReturnRequest: returns 3 unused shows for EUR 1500.
	scope := s.Scope{SpaceID: showSpace, PayerUserID: payer}
	res, err := r.runner.RunAction(t.Context(), ReturnRequestAction("req-return-1", scope, invoiceID, "3"))
	require.NoError(t, err)
	require.Equal(t, OutcomeReturnRequested, res.RecordOutcome)
	r.drainTasks()

	row = r.readPurchase(showSpace, invoiceID)
	require.True(t, row.Closed)
	require.Nil(t, row.PendingReturn)
	require.NotNil(t, row.ReturnReceipt)
	require.Equal(t, int64(1500), row.ReturnReceipt.RefundCents)
	require.Equal(t, int64(3), row.ReturnReceipt.Remaining)
	require.Equal(t, int64(1500), r.walletCard(payingSpace).Balance)
	require.Zero(t, r.walletCard(showSpace).Balance)

	// Replay return_request with matching revision after closure returns OutcomeAlreadyClosed.
	res, err = r.runner.RunAction(t.Context(), ReturnRequestAction("req-return-replay", scope, invoiceID, "3"))
	require.NoError(t, err)
	require.Equal(t, OutcomeAlreadyClosed, res.RecordOutcome)
	require.Equal(t, int64(1500), r.walletCard(payingSpace).Balance)

	// 4. Partial G2 refund (EUR 500 of 2500): cap-first takes EUR 500 from the EUR 1500 return credit -> 1000 left.
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_p1", Status: moneymodule.RefundSucceeded, Amount: 500})
	res, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_p1", "object": "refund", "payment_intent": pi, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	require.Equal(t, int64(1000), r.walletCard(payingSpace).Balance)
	require.True(t, r.readPurchase(showSpace, invoiceID).Restricted)

	// 5. Full G2 refund (EUR 2500 total): cap-first takes remaining EUR 1000 -> Balance 0 (consumed EUR 1000 never over-debited).
	r.stripe.setRefunds(pi,
		moneymodule.Refund{ID: "re_p1", Status: moneymodule.RefundSucceeded, Amount: 500},
		moneymodule.Refund{ID: "re_p2", Status: moneymodule.RefundSucceeded, Amount: 2000},
	)
	res, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_p2", "object": "refund", "payment_intent": pi, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	require.Equal(t, int64(0), r.walletCard(payingSpace).Balance)

	// 6. Both refunds fail -> Back restores full EUR 1500 to payingSpace and unfreezes Restricted.
	r.stripe.setRefunds(pi,
		moneymodule.Refund{ID: "re_p1", Status: moneymodule.RefundFailed, Amount: 500},
		moneymodule.Refund{ID: "re_p2", Status: moneymodule.RefundFailed, Amount: 2000},
	)
	res, err = r.dispatchEvent("refund.failed", map[string]any{
		"id": "re_p2", "object": "refund", "payment_intent": pi, "status": "failed",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	require.Equal(t, int64(1500), r.walletCard(payingSpace).Balance)
	require.False(t, r.readPurchase(showSpace, invoiceID).Restricted)
}

// Founder batch 1 item 3: dispute open freezes unused rights -> dispute won
// unfreezes -> dispute lost stays frozen and records loss. Delivered shows untouched.
func TestAskStageDisputePolicyFreezeUnfreezeAndLost(t *testing.T) {
	r := newProductRig(t)
	const (
		showSpace = "spacedisp1"
		payer     = "payer"
		orderID   = "ord_disp_1"
		invoiceID = "in_disp_1"
		pi        = "pi_AskStageDisp000001"
	)
	r.grantPack(showSpace, payer, orderID, invoiceID, pi, "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, invoiceID, "show1", "show2")

	// Blocker 6 + Tip 2: ReturnRequestAction pins PendingReturn (and duplicate retry
	// short-circuits without enqueueing a second hosted_return). If a dispute opens
	// before hosted_return runs, policyHook freezes AND clears PendingReturn so a
	// won dispute cleanly restores all 3 unused shows instead of deadlocking them!
	scope := s.Scope{SpaceID: showSpace, PayerUserID: payer}
	res, err := r.runner.RunAction(t.Context(), ReturnRequestAction("req-pending-1", scope, invoiceID, "3"))
	require.NoError(t, err)
	require.Equal(t, OutcomeReturnRequested, res.RecordOutcome)
	require.Len(t, r.queue.tasks, 1)
	res, err = r.runner.RunAction(t.Context(), ReturnRequestAction("req-pending-dup", scope, invoiceID, "3"))
	require.NoError(t, err)
	require.Equal(t, OutcomeReturnRequested, res.RecordOutcome)
	require.Len(t, r.queue.tasks, 1) // short-circuited without duplicate enqueue
	require.NotNil(t, r.readPurchase(showSpace, invoiceID).PendingReturn)

	// Dispute opens -> unused 3 shows frozen, PendingReturn cleared, 2 delivered untouched.
	r.stripe.setDispute(pi, moneymodule.DisputeFacts{Open: true, Out: 2500})
	_, err = r.dispatchEvent("charge.dispute.created", map[string]any{
		"id": "dp_1", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	row := r.readPurchase(showSpace, invoiceID)
	require.True(t, row.Restricted)
	require.True(t, row.DisputeOpen)
	require.False(t, row.DisputeLost)
	require.Nil(t, row.PendingReturn)
	require.Equal(t, 2, row.Delivered)
	lot, err := toPurchase(showSpace, invoiceID, &row)
	require.NoError(t, err)
	require.Equal(t, 0, lot.Summary(r.now).Available)

	// The queued hosted_return task runs during open dispute -> OutcomeRefundOpen (0 credit).
	r.drainTasks()
	require.Zero(t, r.walletCard("personalpayer").Balance)
	require.False(t, r.readPurchase(showSpace, invoiceID).Closed)

	// Return request refused while dispute is open.
	_, err = r.runner.RunAction(t.Context(), ReturnRequestAction("req-disp-ret", scope, invoiceID, "3"))
	require.ErrorIs(t, err, exactlyonce.ErrRefused)

	// Dispute won -> rights unfrozen AND PendingReturn stays nil (3 unused shows usable & returnable!).
	r.stripe.setDispute(pi, moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0})
	_, err = r.dispatchEvent("charge.dispute.closed", map[string]any{
		"id": "dp_1", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	row = r.readPurchase(showSpace, invoiceID)
	require.False(t, row.Restricted)
	require.False(t, row.DisputeOpen)
	require.False(t, row.DisputeLost)
	require.Nil(t, row.PendingReturn)
	lot, err = toPurchase(showSpace, invoiceID, &row)
	require.NoError(t, err)
	require.Equal(t, 3, lot.Summary(r.now).Available)
	q, err := lot.QuoteReturn(r.now)
	require.NoError(t, err)
	require.Equal(t, int64(1500), q.RefundCents)

	// Duplicate unchanged state writes nothing (no-op policy path).
	_, err = r.dispatchEvent("charge.dispute.updated", map[string]any{
		"id": "dp_1", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)

	// Second dispute opens then lost -> stays frozen and records DisputeLost.
	r.stripe.setDispute(pi, moneymodule.DisputeFacts{Open: false, Lost: true, Out: 2500})
	_, err = r.dispatchEvent("charge.dispute.closed", map[string]any{
		"id": "dp_2", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	row = r.readPurchase(showSpace, invoiceID)
	require.True(t, row.Restricted)
	require.False(t, row.DisputeOpen)
	require.True(t, row.DisputeLost)
	require.Equal(t, 2, row.Delivered)
}

// G3 RequestAction: undelivered single show enforces SpaceDbo.AutoRefunds max
// 2/UTC month (3rd refused in same month, next UTC month resets & prunes old);
// pack card refund subtracts consumed shows + ReturnKey returned value.
func TestAskStageG3UndeliveredShowAndPackRefundRequest(t *testing.T) {
	r := newProductRig(t)
	const spaceID = coretypes.SpaceID("spaceg3")

	seedUndeliveredShow := func(showID, pi string, price int64) {
		end := r.now.Add(-time.Minute)
		show := dbo4qnastage.ShowDbo{
			Kind:    dbo4qnastage.ShowKind,
			State:   dbo4qnastage.ShowStateEnded,
			EndedAt: &end,
			Level:   &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: price, Currency: "EUR"},
			Stream:  &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeNone},
			Charge:  &dbo4qnastage.ShowCharge{ID: "dc_" + showID, State: "paid"},
		}
		require.NoError(t, r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: showID}), &show))
		}))
		r.stripe.setPayment(moneymodule.Payment{
			ID: pi, Captured: price, Currency: "EUR", Live: true,
			Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "testscope", stripemeta.KeySpace: string(spaceID), stripemeta.KeyRef: "show:" + showID},
		})
	}

	// 1st undelivered show in 2026-12: creates SpaceDbo with AutoRefunds["2026-12"]=1 and sends Stripe refund.
	seedUndeliveredShow("u1", "pi_UndelivShow000001", 1900)
	res, err := r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("undeliv-1", "pi_UndelivShow000001", true, "acct_askstage", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u1"}))
	require.NoError(t, err)
	require.Equal(t, moneymodule.OutcomeRequested, res.RecordOutcome)
	r.drainTasks()
	require.Len(t, r.stripe.created, 1)
	require.Equal(t, int64(1900), r.stripe.created[0].Amount)
	require.Equal(t, "not_delivered", r.stripe.created[0].Reason)

	var space dbo4qnastage.SpaceDbo
	require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), &space)))
	require.Equal(t, map[string]int{"2026-12": 1}, space.AutoRefunds)

	var show1 dbo4qnastage.ShowDbo
	require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u1"}), &show1)))
	require.NotNil(t, show1.Refund)
	require.Equal(t, "declared", show1.Refund.State)

	// 2nd undelivered show in 2026-12: succeeds, AutoRefunds["2026-12"]=2.
	seedUndeliveredShow("u2", "pi_UndelivShow000002", 1900)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("undeliv-2", "pi_UndelivShow000002", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u2"}))
	require.NoError(t, err)
	r.drainTasks()
	require.Len(t, r.stripe.created, 2)

	// 3rd undelivered show in 2026-12: REFUSED by 2/month cap!
	seedUndeliveredShow("u3", "pi_UndelivShow000003", 1900)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("undeliv-3", "pi_UndelivShow000003", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u3"}))
	require.ErrorIs(t, err, ErrAutoRefundLimitReached)
	require.ErrorIs(t, err, exactlyonce.ErrRefused)
	require.Len(t, r.stripe.created, 2)

	// Next UTC month (2027-01): succeeds and prunes entries older than 12 months.
	require.NoError(t, r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), &dbo4qnastage.SpaceDbo{
			AutoRefunds: map[string]int{"2025-11": 1, "2026-12": 2},
		}))
	}))
	r.now = time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("undeliv-3-jan", "pi_UndelivShow000003", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u3"}))
	require.NoError(t, err)
	r.drainTasks()
	require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), &space)))
	require.Equal(t, map[string]int{"2026-12": 2, "2027-01": 1}, space.AutoRefunds)

	// Blocker 4 checks:
	// (a) Delivered single show (>= 10m live, Refund==nil) is REFUSED.
	liveStart := r.now.Add(-20 * time.Minute)
	liveEnd := r.now.Add(-5 * time.Minute)
	require.NoError(t, r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "delivered1"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, LiveAt: &liveStart, EndedAt: &liveEnd,
			Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 1900, Currency: "EUR"},
			Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeNone},
			Charge: &dbo4qnastage.ShowCharge{ID: "dc_deliv1", State: "paid"},
		}))
	}))
	r.stripe.setPayment(moneymodule.Payment{
		ID: "pi_DelivShow0000001", Captured: 1900, Currency: "EUR", Live: true,
		Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "testscope", stripemeta.KeySpace: string(spaceID), stripemeta.KeyRef: "show:delivered1"},
	})
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("deliv-refuse", "pi_DelivShow0000001", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "delivered1"}))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)

	// (b) Already-allocated toDeclare refund transitions to declared WITHOUT double-counting AutoRefunds!
	seedUndeliveredShow("u_todeclare", "pi_UndelivToDecl001", 1900)
	require.NoError(t, r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u_todeclare"}), &dbo4qnastage.ShowDbo{
			Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, EndedAt: &liveEnd,
			Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 1900, Currency: "EUR"},
			Charge: &dbo4qnastage.ShowCharge{ID: "dc_todecl", State: "paid"},
			Refund: &dbo4qnastage.ShowRefund{Reason: "not_delivered", State: "toDeclare", At: liveEnd},
		}))
	}))
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("todecl-1", "pi_UndelivToDecl001", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u_todeclare"}))
	require.NoError(t, err)
	r.drainTasks()
	require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), &space)))
	require.Equal(t, map[string]int{"2026-12": 2, "2027-01": 1}, space.AutoRefunds) // unchanged!

	// Pack card refund via G3: 5 shows EUR 2500 -> 2 used -> EUR 1500 refunded to card (consumed EUR 1000 subtracted).
	const (
		packSpace = "spacepackg3"
		payer     = "payer"
	)
	r.grantPack(packSpace, payer, "ord_g3_1", "in_g3_1", "pi_PackG3Refund00001", "qnastage_pack5_2500", 2500)
	r.deliverShows(packSpace, "in_g3_1", "ps1", "ps2")

	// Blocker 4 (c): UndeliveredShowRefundAction with a hosted pack's PaymentIntent on a fresh
	// undelivered show is REFUSED (never refunds or freezes the pack!).
	seedUndeliveredShow("u_cross", "pi_UndelivCross0001", 1900)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("cross-pi-pack", "pi_PackG3Refund00001", true, "", dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: "u_cross"}))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	require.False(t, r.readPurchase(packSpace, "in_g3_1").Restricted)

	// Blocker 3: PackRefundAction sets Restricted=true via policyHook (NOT Closed=true).
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("pack-g3-1", "pi_PackG3Refund00001", true, "acct_askstage", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_1"))
	require.NoError(t, err)
	r.drainTasks()
	last := r.stripe.created[len(r.stripe.created)-1]
	require.Equal(t, int64(1500), last.Amount)
	require.Equal(t, "pack_refund", last.Reason)
	g3Row := r.readPurchase(packSpace, "in_g3_1")
	require.True(t, g3Row.Restricted)
	require.False(t, g3Row.Closed)

	// If Stripe refund later fails -> policyHook unfreezes Restricted=false, 3 unused shows are usable again!
	sentRef := r.stripe.refunds["pi_PackG3Refund00001"][0]
	sentRef.Status = moneymodule.RefundFailed
	r.stripe.setRefunds("pi_PackG3Refund00001", sentRef)
	_, err = r.dispatchEvent("refund.failed", map[string]any{
		"id": sentRef.ID, "object": "refund", "payment_intent": "pi_PackG3Refund00001", "status": "failed",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	g3Row = r.readPurchase(packSpace, "in_g3_1")
	require.False(t, g3Row.Restricted)
	require.False(t, g3Row.Closed)
	g3Lot, err := toPurchase(packSpace, "in_g3_1", &g3Row)
	require.NoError(t, err)
	require.Equal(t, 3, g3Lot.Summary(r.now).Available)

	// Blocker 3: PackRefundAction refuses a pack with an in-flight PendingReturn.
	_, err = r.runner.RunAction(t.Context(), ReturnRequestAction("ret-inflight-g3", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_1", "3"))
	require.NoError(t, err)
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("pack-g3-pending", "pi_PackG3Refund00001", true, "", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_1"))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	r.drainTasks()

	// Pack ALREADY returned to wallet via OnReturn (ReturnKey = EUR 1500): G3 card refund
	// subtracts consumed (1000) + ReturnKey (1500) = 0 -> REFUSED!
	r.grantPack(packSpace, payer, "ord_g3_2", "in_g3_2", "pi_PackG3Refund00002", "qnastage_pack5_2500", 2500)
	r.deliverShows(packSpace, "in_g3_2", "ps3", "ps4")
	_, err = r.runner.RunAction(t.Context(), ReturnRequestAction("ret-before-g3", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_2", "3"))
	require.NoError(t, err)
	r.drainTasks()
	require.Equal(t, int64(3000), r.walletCard("personalpayer").Balance)
	// Refused because closed.
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("pack-g3-2-closed", "pi_PackG3Refund00002", true, "", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_2"))
	require.ErrorIs(t, err, ErrNothingToRefund)
	// Even if Closed were falsely cleared, ReturnKey subtraction still yields 2500 - 1000 - 1500 = 0 -> REFUSED!
	require.NoError(t, r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readOne(ctx, tx, packSpace, "in_g3_2")
		if err != nil {
			return err
		}
		lot.Closed = false
		lot.Receipt = nil
		return writeOne(ctx, tx, lot)
	}))
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("pack-g3-2-retkey", "pi_PackG3Refund00002", true, "", s.Scope{SpaceID: packSpace, PayerUserID: payer}, "in_g3_2"))
	require.ErrorIs(t, err, ErrNothingToRefund)
}

// G5 referral earning hold via moneymodule.WithEarningHold + G2 proportional
// clawback, full clawback, restore on failed refund, and late-hold reconcile.
func TestAskStageG5ReferralHoldAndG2Clawback(t *testing.T) {
	r := newProductRig(t)
	const (
		showSpace = "spaceref1"
		payer     = "payer"
		orderID   = "ord_ref_1"
		invoiceID = "in_ref_1"
		pi        = "pi_AskStageRef000001"
	)
	r.grantPack(showSpace, payer, orderID, invoiceID, pi, "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, invoiceID, "rshow1")

	rep, err := NewReferralReporter(r.store, *r.product.cfg.Referrals, r.runner)
	require.NoError(t, err)
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "rshow1"}))

	// Base = 2500 / 5 = 500; RateBP = 1000 (10%) -> 50 held in partnerSpace.
	require.Equal(t, int64(50), r.walletCard(partnerSpace).Held)
	require.Zero(t, r.walletCard(partnerSpace).Balance)
	row := r.readPurchase(showSpace, invoiceID)
	require.Len(t, row.ReferralHolds, 1)
	require.Equal(t, partnerSpace, row.ReferralHolds[0].BeneficiarySpaceID)

	// Partial G2 refund (40% = EUR 1000 of 2500) -> claws back 40% of 50 = 20 -> Held drops 50 -> 30.
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_r1", Status: moneymodule.RefundSucceeded, Amount: 1000})
	_, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_r1", "object": "refund", "payment_intent": pi, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(30), r.walletCard(partnerSpace).Held)

	// Full G2 refund (100% = EUR 2500) -> claws back remaining 30 -> Held drops 30 -> 0.
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_r1", Status: moneymodule.RefundSucceeded, Amount: 2500})
	_, err = r.dispatchEvent("refund.updated", map[string]any{
		"id": "re_r1", "object": "refund", "payment_intent": pi, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), r.walletCard(partnerSpace).Held)

	// Refund fails -> restores full hold (Held 0 -> 50).
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_r1", Status: moneymodule.RefundFailed, Amount: 2500})
	_, err = r.dispatchEvent("refund.failed", map[string]any{
		"id": "re_r1", "object": "refund", "payment_intent": pi, "status": "failed",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(50), r.walletCard(partnerSpace).Held)

	// Blocker 2 (won dispute): Dispute opens BEFORE commission posts -> ReportDelivered posts
	// hold (reconcile claws back 100%) -> dispute WON -> G2 restores full 50 hold!
	const piDispWon = "pi_AskStageRefDisp1"
	r.grantPack(showSpace, payer, "ord_ref_disp", "in_ref_disp", piDispWon, "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, "in_ref_disp", "disp1")
	r.stripe.setDispute(piDispWon, moneymodule.DisputeFacts{Open: true, Out: 2500})
	_, err = r.dispatchEvent("charge.dispute.created", map[string]any{
		"id": "dp_ref1", "object": "dispute", "payment_intent": piDispWon,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.True(t, r.readPurchase(showSpace, "in_ref_disp").Restricted)
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "disp1"}))
	r.drainTasks()
	require.Equal(t, int64(50), r.walletCard(partnerSpace).Held) // 100% clawed back while dispute open
	r.stripe.setDispute(piDispWon, moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0})
	_, err = r.dispatchEvent("charge.dispute.closed", map[string]any{
		"id": "dp_ref1", "object": "dispute", "payment_intent": piDispWon,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(100), r.walletCard(partnerSpace).Held) // 50 + 50 restored on won dispute!

	// Lost dispute IS permanently refused.
	const piDispLost = "pi_AskStageRefLost1"
	r.grantPack(showSpace, payer, "ord_ref_lost", "in_ref_lost", piDispLost, "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, "in_ref_lost", "lost1")
	r.stripe.setDispute(piDispLost, moneymodule.DisputeFacts{Open: false, Lost: true, Out: 2500})
	_, err = r.dispatchEvent("charge.dispute.closed", map[string]any{
		"id": "dp_ref_lost", "object": "dispute", "payment_intent": piDispLost,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	_, err = r.runner.RunAction(t.Context(), ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "lost1"}, partnerSpace))
	require.ErrorIs(t, err, ErrReferralRefused)

	// Blocker 2: Late referral hold on a RESTRICTED pack (partial refund arrived BEFORE
	// commission posted, creating S1 TargetOut=1250 = 50% and Restricted=true) must NOT be
	// refused — it naturally runs OutcomeReferralHeldReconcile and claws back 50% (Held += 25).
	const piLate = "pi_AskStageRefLate01"
	r.grantPack(showSpace, payer, "ord_ref_late", "in_ref_late", piLate, "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, "in_ref_late", "late1")
	r.stripe.setRefunds(piLate, moneymodule.Refund{ID: "re_late", Status: moneymodule.RefundSucceeded, Amount: 1250})
	_, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_late", "object": "refund", "payment_intent": piLate, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.True(t, r.readPurchase(showSpace, "in_ref_late").Restricted)
	// Advance clock past earnedAt + HoldDays to also exercise the ReleaseAt > now + MinTaskDelay clamp!
	r.now = r.now.Add(20 * 24 * time.Hour)
	res, err := r.runner.RunAction(t.Context(), ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "late1"}, partnerSpace))
	require.NoError(t, err)
	require.Equal(t, OutcomeReferralHeldReconcile, res.RecordOutcome)
	var earning walletdbo.EarningDbo
	earningKey := record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(coretypes.NewSpaceKey(partnerSpace), "ext", "paymentus"), "earnings", ReferralEarningID(showSpace, "late1"))
	require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(earningKey, &earning)))
	require.True(t, earning.ReleaseAt.After(r.now.Add(exactlyonce.MinTaskDelay)), "ReleaseAt=%v must be > now+MinTaskDelay (%v)", earning.ReleaseAt, r.now.Add(exactlyonce.MinTaskDelay))
	r.drainTasks()
	// 50% of 50 = 25 clawed back on reconcile -> 100 (pi1 + piDispWon) + 25 (piLate) = 125!
	require.Equal(t, int64(125), r.walletCard(partnerSpace).Held)
}

// Blocker 1: EUR 2,500 pack5 under referrer Alice (10%) -> Show #1 delivered (EUR 50 = 5000) ->
// Show #2 delivered (second EUR 50 = 5000 on the SAME pi_ in Alice's space, EUR 100 = 10000 total) ->
// 40% refund (EUR 1,000) claws back EUR 20 (2000) from EACH hold -> open dispute claws back all ->
// won dispute + failed refund restores BOTH holds back to EUR 50 each (EUR 100 total) ->
// Show #3 delivered after S1 exists attaches a 3rd EUR 50 hold (EUR 150 total).
func TestAskStageG5MultiShowPackSameReferrerHolds(t *testing.T) {
	r := newProductRig(t)
	const (
		showSpace = "spacemulti1"
		payer     = "payer"
		orderID   = "ord_multi_1"
		invoiceID = "in_multi_1"
		pi        = "pi_AskStageMulti0001"
	)
	r.grantPack(showSpace, payer, orderID, invoiceID, pi, "qnastage_pack5_250000", 250000)
	r.deliverShows(showSpace, invoiceID, "mshow1", "mshow2")

	rep, err := NewReferralReporter(r.store, *r.product.cfg.Referrals, r.runner)
	require.NoError(t, err)

	readEarning := func(showID string) walletdbo.EarningDbo {
		t.Helper()
		var e walletdbo.EarningDbo
		key := record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(coretypes.NewSpaceKey(partnerSpace), "ext", "paymentus"), "earnings", ReferralEarningID(showSpace, showID))
		require.NoError(t, r.db.Get(t.Context(), record.NewRecordWithData(key, &e)))
		return e
	}

	// Show #1 delivered -> EUR 50 (5000) held in Alice's space.
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "mshow1"}))
	require.Equal(t, int64(5000), r.walletCard(partnerSpace).Held)
	require.Len(t, r.readPurchase(showSpace, invoiceID).ReferralHolds, 1)

	// Show #2 delivered -> second EUR 50 (5000) held on SAME pi_ in Alice's space (EUR 100 total).
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "mshow2"}))
	require.Equal(t, int64(10000), r.walletCard(partnerSpace).Held)
	row := r.readPurchase(showSpace, invoiceID)
	require.Len(t, row.ReferralHolds, 2)
	require.Equal(t, "mshow1", row.ReferralHolds[0].ShowID)
	require.Equal(t, "mshow2", row.ReferralHolds[1].ShowID)

	// 40% refund (EUR 1,000 of EUR 2,500) -> claws back EUR 20 (2000) from EACH hold (Held: 10000 -> 6000).
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_m40", Status: moneymodule.RefundSucceeded, Amount: 100000})
	_, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_m40", "object": "refund", "payment_intent": pi, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(6000), r.walletCard(partnerSpace).Held)
	require.Equal(t, int64(2000), readEarning("mshow1").ReversedMinor)
	require.Equal(t, int64(2000), readEarning("mshow2").ReversedMinor)

	// Dispute opens (EUR 2,500) -> claws back remaining EUR 30 from EACH hold (Held: 6000 -> 0).
	r.stripe.setDispute(pi, moneymodule.DisputeFacts{Open: true, Out: 250000})
	_, err = r.dispatchEvent("charge.dispute.created", map[string]any{
		"id": "dp_m1", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), r.walletCard(partnerSpace).Held)
	require.Equal(t, int64(5000), readEarning("mshow1").ReversedMinor)
	require.Equal(t, int64(5000), readEarning("mshow2").ReversedMinor)

	// Dispute won + refund failed (0 out) -> restores BOTH holds to EUR 50 each (Held: 0 -> 10000).
	r.stripe.setDispute(pi, moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0})
	r.stripe.setRefunds(pi, moneymodule.Refund{ID: "re_m40", Status: moneymodule.RefundFailed, Amount: 100000})
	_, err = r.dispatchEvent("charge.dispute.closed", map[string]any{
		"id": "dp_m1", "object": "dispute", "payment_intent": pi,
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.NoError(t, err)
	require.Equal(t, int64(10000), r.walletCard(partnerSpace).Held)
	require.Zero(t, readEarning("mshow1").ReversedMinor)
	require.Zero(t, readEarning("mshow2").ReversedMinor)

	// Show #3 delivered AFTER S1 already exists -> appends a 3rd hold leg on the same S1 (Held: 10000 -> 15000).
	r.deliverShows(showSpace, invoiceID, "mshow3")
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "mshow3"}))
	require.Equal(t, int64(15000), r.walletCard(partnerSpace).Held)
	require.Len(t, r.readPurchase(showSpace, invoiceID).ReferralHolds, 3)
}

func TestAskStageProductGuardsAndCommerceServices(t *testing.T) {
	r := newProductRig(t)

	// NewProduct config validation.
	_, err := NewProduct(ProductConfig{})
	require.ErrorIs(t, err, s.ErrInvalid)
	badRef := r.product.cfg
	badRef.Now = nil
	badRef.Referrals = &ReferralHoldConfig{RateBP: 0}
	_, err = NewProduct(badRef)
	require.ErrorIs(t, err, s.ErrInvalid)

	// Refund arriving before grant commits returns ErrFundingNotBooked (retryable 5xx).
	const piMissing = "pi_MissingGrant00001"
	r.stripe.setPayment(moneymodule.Payment{
		ID: piMissing, Captured: 2500, Currency: "EUR", Live: true,
		Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "testscope"},
	})
	r.stripe.setRefunds(piMissing, moneymodule.Refund{ID: "re_miss", Status: moneymodule.RefundSucceeded, Amount: 2500})
	_, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_miss", "object": "refund", "payment_intent": piMissing, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.ErrorIs(t, err, moneymodule.ErrFundingNotBooked)

	// Single-show metadata pointing to missing show returns ErrFundingNotBooked.
	const piMissingShow = "pi_MissingShow000001"
	r.stripe.setPayment(moneymodule.Payment{
		ID: piMissingShow, Captured: 1900, Currency: "EUR", Live: true,
		Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "testscope", stripemeta.KeySpace: "spaceg3", stripemeta.KeyRef: "show:absent"},
	})
	r.stripe.setRefunds(piMissingShow, moneymodule.Refund{ID: "re_mshow", Status: moneymodule.RefundSucceeded, Amount: 1900})
	_, err = r.dispatchEvent("refund.created", map[string]any{
		"id": "re_mshow", "object": "refund", "payment_intent": piMissingShow, "status": "succeeded",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope"},
	})
	require.ErrorIs(t, err, moneymodule.ErrFundingNotBooked)

	// Commerce NewServices wiring on K5b ActionRunner + G7 Cancel.
	e := newPaymentSetup(t, "pack5")
	_, err = NewServices(nil, e.a, e.a, e.a, r.runner, e.now)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = NewServices(e.db, e.a, nil, e.a, r.runner, e.now)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = NewServices(e.db, e.a, e.a, nil, r.runner, e.now)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = NewServices(e.db, e.a, e.a, e.a, nil, e.now)
	require.ErrorIs(t, err, s.ErrInvalid)

	svcs, err := NewServices(r.db, &paymentPorts{at: r.now}, &paymentPorts{at: r.now}, &paymentPorts{at: r.now}, r.runner, func() time.Time { return r.now })
	require.NoError(t, err)
	const (
		showSpace = "spacecomm1"
		payer     = "payer"
	)
	r.grantPack(showSpace, payer, "ord_comm_1", "in_comm_1", "pi_AskStageComm00001", "qnastage_pack5_2500", 2500)
	r.deliverShows(showSpace, "in_comm_1", "cshow1", "cshow2")
	scope := s.Scope{SpaceID: showSpace, PayerUserID: payer}
	q, err := svcs.Commerce.QuoteReturn(t.Context(), scope, "in_comm_1")
	require.NoError(t, err)
	require.Equal(t, int64(1500), q.RefundCents)
	confirmed, err := svcs.Commerce.ConfirmReturn(t.Context(), scope, "in_comm_1", "comm-ret-1", q.Revision)
	require.NoError(t, err)
	require.Equal(t, q, confirmed)
	r.drainTasks()
	require.True(t, r.readPurchase(showSpace, "in_comm_1").Closed)
	// Quote after closed returns saved receipt.
	replayed, err := svcs.Commerce.QuoteReturn(t.Context(), scope, "in_comm_1")
	require.NoError(t, err)
	require.Equal(t, q, replayed)
	// Confirm replay after closed succeeds.
	replayed, err = svcs.Commerce.ConfirmReturn(t.Context(), scope, "in_comm_1", "comm-ret-2", q.Revision)
	require.NoError(t, err)
	require.Equal(t, q, replayed)
	// Confirm with bad revision fails with ErrConflict.
	_, err = svcs.Commerce.ConfirmReturn(t.Context(), scope, "in_comm_1", "comm-ret-bad", "stale")
	require.ErrorIs(t, err, s.ErrConflict)

	// Self-referral space collision refused.
	_, err = r.runner.RunAction(t.Context(), ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "cshow1"}, "personalpayer"))
	require.ErrorIs(t, err, ErrReferralSelf)
	const invalidSpace = "space_too_long_for_coretypes_limit1"
	_, err = r.runner.RunAction(t.Context(), ReferralCommissionAction(dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "cshow1"}, invalidSpace))
	require.ErrorIs(t, err, ErrReferralRefused)

	// Invalid refund_request kinds/currencies/targets refused.
	_, err = r.runner.RunAction(t.Context(), exactlyonce.Action{
		ID: hashActionID("rr", "bad-kind"), Product: ProductID, Type: moneymodule.ActionRefundRequest,
		Refs: map[string]string{"pi": "pi_AskStageComm00001", "mode": "live", "kind": "unknown"},
	})
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("bad-show", "pi_AskStageComm00001", true, "", dal4qnastage.ShowRef{SpaceID: invalidSpace, ShowID: "s"}))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	_, err = r.runner.RunAction(t.Context(), UndeliveredShowRefundAction("missing-show", "pi_AskStageComm00001", true, "", dal4qnastage.ShowRef{SpaceID: showSpace, ShowID: "absent"}))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("bad-pack-ref", "pi_AskStageComm00001", true, "", s.Scope{SpaceID: invalidSpace, PayerUserID: payer}, "in_comm_1"))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("missing-pack", "pi_AskStageComm00001", true, "", scope, "absent"))
	require.ErrorIs(t, err, ErrInvalidRefundTarget)
}

// Verify G8 pack grant + private pack offer redemption + Store.first (Blocker 5) commit atomically.
func TestAskStageG8PrivatePackOfferAndFirstPurchaseGrant(t *testing.T) {
	r := newProductRig(t)
	firstKey := record.NewKeyWithID("testFirstPurchases", "payer")
	type firstRecord struct {
		Code      string `firestore:"code"`
		ChargeRef string `firestore:"chargeRef"`
		Count     int    `firestore:"count"`
	}
	var firstCalls []string
	var firstErr error
	r.store.WithFirstPurchases(&g8FirstPurchasesSpy{
		prepare: func(ctx context.Context, tx dal.ReadwriteTransaction, payer, code, chargeRef string, at time.Time) (*f.FirstPurchaseStep, error) {
			if firstErr != nil {
				return nil, firstErr
			}
			var existing firstRecord
			err := tx.Get(ctx, record.NewRecordWithData(firstKey, &existing))
			if err != nil && !record.IsNotFound(err) {
				return nil, err
			}
			firstCalls = append(firstCalls, payer+":"+code+":"+chargeRef)
			return f.NewFirstPurchaseMarker(&g8FirstRecorder{
				read: func(context.Context, dal.ReadwriteTransaction, string, string, string) error { return nil },
				write: func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					existing.Code = code
					existing.ChargeRef = chargeRef
					existing.Count++
					return tx.Set(ctx, record.NewRecordWithData(firstKey, &existing))
				},
			}).PrepareFirstPurchaseTx(ctx, tx, payer, "", chargeRef, at)
		},
	})
	// 1. First-purchase discount pack: Store.first receives discount code and writes atomically!
	ctx := t.Context()
	admFirst, err := r.funding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
		ID: "ord_first_1", SpaceID: "spacepriv1", PayerUserID: "payer", SKU: "qnastage_pack5_2500", PriceID: "price_pack5",
		AmountMinor: 2500, Currency: "EUR",
		Discount: cp.HostedDiscount{Kind: string(cp.FirstDiscountCode), CodeID: "disc_v1", ListMinor: 2500, AmountOffMinor: 500},
	}, "cus_payer")
	require.NoError(t, err)
	require.NoError(t, r.funding.BeginHostedDispatch(ctx, admFirst))
	require.NoError(t, r.funding.BindHostedSession(ctx, admFirst, "cs_live_ord_first_1"))
	paidAt := admFirst.CreatedAt.Add(time.Second)
	if r.now.After(paidAt) {
		paidAt = r.now
	}
	// Error in PrepareFirstPurchaseTx aborts grant without inserting PurchaseDbo.
	firstErr = errRail
	require.ErrorIs(t, r.funding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
		OrderID: "ord_first_1", InvoiceID: "in_first_1", PaymentID: "pi_AskStageFirst001", Currency: "EUR", AmountMinor: 2000, PaidAt: paidAt,
	}), errRail)
	firstErr = nil
	require.NoError(t, r.funding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
		OrderID: "ord_first_1", InvoiceID: "in_first_1", PaymentID: "pi_AskStageFirst001", Currency: "EUR", AmountMinor: 2000, PaidAt: paidAt,
	}))
	require.Equal(t, []string{"payer:disc_v1:ord_first_1"}, firstCalls)
	var savedFirst firstRecord
	require.NoError(t, r.db.Get(ctx, record.NewRecordWithData(firstKey, &savedFirst)))
	require.Equal(t, firstRecord{Code: "disc_v1", ChargeRef: "ord_first_1", Count: 1}, savedFirst)

	// 2. Private pack offer: passes empty firstDiscountCode while still marking firstPurchaseAt and redeeming offer.
	offers := NewPrivatePackOffers(r.db)
	const (
		showSpace = "spacepriv1"
		payer     = "payer"
		offerID   = "11111111-1111-4111-8111-111111111111"
		orderID   = "ord_priv_1"
		invoiceID = "in_priv_1"
		pi        = "pi_AskStagePriv00001"
	)
	_, err = offers.Assign(t.Context(), payer, "admin1", admin4qnastage.AssignedPrivatePackOffer{
		ID: offerID, Plan: "pack5", PaidMinor: 2500,
	}, r.now)
	require.NoError(t, err)
	require.NoError(t, offers.Bind(t.Context(), payer, s.PrivatePackOffer{ID: offerID, Plan: "pack5", PaidMinor: 2500}, s.PrivatePackAttempt{
		SpaceID: showSpace, RequestID: "req_priv_1", OrderID: orderID,
	}))
	admitted, err := r.funding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
		ID: orderID, SpaceID: showSpace, PayerUserID: payer, SKU: "qnastage_pack5_0_v2", PriceID: "price_pack5",
		AmountMinor: 7500, Currency: "EUR",
		Discount: cp.HostedDiscount{Kind: cp.HostedPrivateDiscount, CodeID: offerID, ListMinor: 7500, AmountOffMinor: 5000},
	}, "cus_"+payer)
	require.NoError(t, err)
	require.NoError(t, r.funding.BeginHostedDispatch(ctx, admitted))
	require.NoError(t, r.funding.BindHostedSession(ctx, admitted, "cs_live_"+orderID))
	paidAt = admitted.CreatedAt.Add(time.Second)
	if r.now.After(paidAt) {
		paidAt = r.now
	}
	require.NoError(t, r.funding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
		OrderID: orderID, InvoiceID: invoiceID, PaymentID: pi, Currency: "EUR", AmountMinor: 2500, PaidAt: paidAt,
	}))
	row := r.readPurchase(showSpace, invoiceID)
	require.Equal(t, 2500, row.PaidCents)
	// Private offer is now marked redeemed with invoiceID, and Store.first saw empty firstDiscountCode.
	_, _, err = offers.Read(ctx, payer, offerID)
	require.ErrorIs(t, err, s.ErrPrivatePackOfferUnavailable)
	require.Equal(t, []string{"payer:disc_v1:ord_first_1", "payer::ord_priv_1"}, firstCalls)
}

type g8FirstPurchasesSpy struct {
	prepare func(ctx context.Context, tx dal.ReadwriteTransaction, payer, code, chargeRef string, at time.Time) (*f.FirstPurchaseStep, error)
}

func (g *g8FirstPurchasesSpy) PrepareFirstPurchaseTx(ctx context.Context, tx dal.ReadwriteTransaction, payer, code, chargeRef string, at time.Time) (*f.FirstPurchaseStep, error) {
	return g.prepare(ctx, tx, payer, code, chargeRef, at)
}

type g8FirstRecorder struct {
	read  func(context.Context, dal.ReadwriteTransaction, string, string, string) error
	write func(context.Context, dal.ReadwriteTransaction) error
}

func (r *g8FirstRecorder) ReadFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, p, u, c string) (*discount4invitus.FirstDiscountState, error) {
	return &discount4invitus.FirstDiscountState{}, r.read(ctx, tx, p, u, c)
}
func (r *g8FirstRecorder) MarkFirstPurchase(ctx context.Context, tx dal.ReadwriteTransaction, _ *discount4invitus.FirstDiscountState, _ time.Time) error {
	return r.write(ctx, tx)
}

func TestFoundingPackMarksPurchaseWithoutConsumingFirstDiscount(t *testing.T) {
	r := newProductRig(t)
	probe := new(firstPurchasesProbe)
	r.store.WithFirstPurchases(probe)
	const sku = "qnastage_solo_pack5_v1"
	offer, err := s.VersionedOffer(s.OfferSoloV1, "pack5")
	require.NoError(t, err)
	r.offers[sku] = offer
	scope := s.Scope{SpaceID: "spacehost1", PayerUserID: "payer"}
	payment := r.grantOrder(stripeplumbing.TestHostedOrder{
		ID: "ord_member", SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID, SKU: sku, PriceID: "price_pack5", AmountMinor: 5700, Currency: "EUR",
		Discount: cp.HostedDiscount{Kind: cp.HostedFoundingDiscount, CodeID: s.DiscountCodeFounding, ListMinor: 5700, AmountOffMinor: 1140},
	}, "in_member", "pi_AskStageMember01")
	require.NoError(t, r.funding.ApplyHostedPayment(t.Context(), payment))
	require.Equal(t, []string{"payer||ord_member"}, probe.calls)
	row := r.readPurchase(scope.SpaceID, payment.InvoiceID)
	require.Equal(t, s.DiscountCodeFounding, row.DiscountCode)
	require.Equal(t, 4560, row.PaidCents)

	// One delivered Solo show consumes the frozen EUR 12 single-show price.
	r.deliverShows(scope.SpaceID, payment.InvoiceID, "member-show")
	_, err = r.runner.RunAction(t.Context(), PackRefundAction("member-refund", payment.PaymentID, true, "", scope, payment.InvoiceID))
	require.NoError(t, err)
	r.drainTasks()
	require.Len(t, r.stripe.created, 1)
	require.Equal(t, int64(3360), r.stripe.created[0].Amount)
}

func TestG8VoucherClaimsFirstDiscount(t *testing.T) {
	r := newProductRig(t)
	probe := new(firstPurchasesProbe)
	r.store.WithFirstPurchases(probe)
	r.grantOrder(stripeplumbing.TestHostedOrder{
		ID: "ord_voucher", SpaceID: "spacehost1", PayerUserID: "payer", SKU: "qnastage_pack5_2500", PriceID: "price_pack5", AmountMinor: 2500, Currency: "EUR",
		Discount: cp.HostedDiscount{Kind: string(cp.FirstDiscountVoucher), CodeID: "voucher_1", ListMinor: 2500, AmountOffMinor: 500},
	}, "in_voucher", "pi_AskStageVoucher01")
	require.Equal(t, []string{"payer|voucher_1|ord_voucher"}, probe.calls)
}

func TestVersionedPackGrantBookingAndReturn(t *testing.T) {
	for _, tc := range []struct {
		version, sku    string
		price, afterOne int64
	}{
		{s.OfferSoloV1, "qnastage_solo_pack5_v1", 5700, 4500},
		{s.OfferStudioV1, "qnastage_studio_pack5_v1", 9025, 7125},
	} {
		t.Run(tc.version, func(t *testing.T) {
			r := newProductRig(t)
			offer, err := s.VersionedOffer(tc.version, "pack5")
			require.NoError(t, err)
			r.offers[tc.sku] = offer
			const invoice = "in_versioned"
			scope := s.Scope{SpaceID: "spacehost1", PayerUserID: "payer"}
			r.grantPack(scope.SpaceID, scope.PayerUserID, "ord_versioned", invoice, "pi_AskStagePack000001", tc.sku, tc.price)
			row := r.readPurchase(scope.SpaceID, invoice)
			require.Equal(t, tc.version, row.OfferVersion)
			require.Equal(t, offer.Plan, row.Plan)
			require.Empty(t, row.Tier)
			require.Equal(t, 5, row.Units)
			require.Equal(t, tc.price, int64(row.PaidCents))

			ref := dal4qnastage.ShowRef{SpaceID: "spacehost1", ShowID: "show1"}
			show := &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStatePlanning}
			ctx := t.Context()
			reservations, err := r.store.ShowReservations(bookingEvidence{})
			require.NoError(t, err)
			require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(ref), show))
			}))
			require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return reservations.Reserve(ctx, tx, ref, f.Caller{UserID: scope.PayerUserID}, show, r.now, r.now)
			}))
			require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if err := reservations.CheckReserved(ctx, tx, ref, r.now); err != nil {
					return err
				}
				release, err := reservations.PrepareRelease(ctx, tx, ref)
				if err != nil {
					return err
				}
				return release.Apply(ctx)
			}))
			r.deliverShows(scope.SpaceID, invoice, "show2")
			row = r.readPurchase(scope.SpaceID, invoice)
			require.Equal(t, 1, row.Delivered)
			res, err := r.runner.RunAction(ctx, ReturnRequestAction("req-versioned", scope, invoice, fmt.Sprint(row.Revision)))
			require.NoError(t, err)
			require.Equal(t, OutcomeReturnRequested, res.RecordOutcome)
			r.drainTasks()
			row = r.readPurchase(scope.SpaceID, invoice)
			require.NotNil(t, row.ReturnReceipt)
			require.Equal(t, int64(4), row.ReturnReceipt.Remaining)
			require.Equal(t, tc.afterOne, row.ReturnReceipt.RefundCents)
			require.Equal(t, tc.afterOne, r.walletCard("personalpayer").Balance)
		})
	}
}
