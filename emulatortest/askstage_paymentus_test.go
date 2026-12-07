//go:build emulator

package emulatortest

import (
	"bytes"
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
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p4q "github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type emuIdentity struct{}

func (emuIdentity) Authorize(context.Context, dal.ReadTransaction, h.Scope, string, string) error {
	return nil
}
func (emuIdentity) Customer(_ context.Context, _ dal.ReadTransaction, _ h.Scope, _, payer string) (string, error) {
	return "cus_" + payer, nil
}

type emuSpaces map[string]string

func (m emuSpaces) Resolve(_ context.Context, uid string) (string, error) {
	return m[uid], nil
}

type emuReferrals struct{ rec referral4invitus.Record }

func (r emuReferrals) ReadTx(context.Context, dal.ReadSession, string, string) (referral4invitus.Record, error) {
	return r.rec, nil
}
func (emuReferrals) WriteTx(context.Context, dal.ReadwriteTransaction, string, string, referral4invitus.Record) error {
	return nil
}

type emuTaskQueue struct {
	mu    sync.Mutex
	tasks []exactlyonce.Task
}

func (q *emuTaskQueue) Create(_ context.Context, t exactlyonce.Task) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tasks = append(q.tasks, t)
	return nil
}
func (*emuTaskQueue) Exists(context.Context, string) (bool, error) { return false, nil }
func (q *emuTaskQueue) pop() (exactlyonce.Task, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tasks) == 0 {
		return exactlyonce.Task{}, false
	}
	t := q.tasks[0]
	q.tasks = q.tasks[1:]
	return t, true
}

type emuStripe struct {
	mu       sync.Mutex
	payments map[string]moneymodule.Payment
	refunds  map[string][]moneymodule.Refund
	disputes map[string]moneymodule.DisputeFacts
	created  []moneymodule.NewRefund
	seq      int
}

func newEmuStripe() *emuStripe {
	return &emuStripe{
		payments: map[string]moneymodule.Payment{},
		refunds:  map[string][]moneymodule.Refund{},
		disputes: map[string]moneymodule.DisputeFacts{},
	}
}

func (f *emuStripe) ReadPayment(_ context.Context, _, pi string, _ bool) (moneymodule.Payment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.payments[pi]
	if !ok {
		return moneymodule.Payment{}, fmt.Errorf("payment %s not found", pi)
	}
	return p, nil
}
func (f *emuStripe) ListRefunds(_ context.Context, _, pi string, _ bool) ([]moneymodule.Refund, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]moneymodule.Refund(nil), f.refunds[pi]...), nil
}
func (f *emuStripe) ReadRefund(_ context.Context, _, re string, _ bool) (moneymodule.Refund, error) {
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
func (f *emuStripe) CreateRefund(_ context.Context, _ string, _ bool, r moneymodule.NewRefund, _ string) (moneymodule.Refund, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	f.created = append(f.created, r)
	created := moneymodule.Refund{
		ID: fmt.Sprintf("re_emu_%d", f.seq), Status: moneymodule.RefundSucceeded,
		Amount: r.Amount, Request: r.Request, Reason: r.Reason,
	}
	f.refunds[r.PaymentIntent] = append(f.refunds[r.PaymentIntent], created)
	return created, nil
}
func (f *emuStripe) ReadDisputes(_ context.Context, _ string, pay moneymodule.Payment) (moneymodule.DisputeFacts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disputes[pay.ID], nil
}

type emuOffers map[string]s.Offer

func (m emuOffers) OriginalOffer(o cp.HostedOrder) (s.Offer, error) {
	offer, ok := m[o.SKU]
	if !ok {
		return s.Offer{}, s.ErrConflict
	}
	return offer, nil
}

type emuFundingNoop struct {
	p4q.FundingAuthority
}

func (emuFundingNoop) Order(context.Context, string) (s.Order, error) { return s.Order{}, nil }
func (emuFundingNoop) CheckFunding(context.Context, dal.ReadTransaction, s.Scope, string, string, string) error {
	return nil
}

func TestAskStageGenericPaymentusOnFirestoreEmulator(t *testing.T) {
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: p4q.ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	db := emulatorDB(t)
	ctx := t.Context()

	now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
	clock := func() time.Time { return now }
	const (
		payer        = "payer"
		payingSpace  = "personalpayer"
		partnerSpace = "personalpartner"
	)
	spaces := emuSpaces{payer: payingSpace, "partner": partnerSpace}
	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_askemu"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, emuIdentity{}, noLegacy, spaces)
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

	stripe := newEmuStripe()
	idKey := bytes.Repeat([]byte{7}, referral4invitus.MinIDKeyLength)
	claimedAt := now.Add(-24 * time.Hour)
	cand := referral4invitus.Candidate{
		Kind: referral4invitus.CandidateReferral, Code: referral4invitus.InviteID(idKey, p4q.ReferralProductID, "partner"),
		ReferrerID: "partner", At: claimedAt, RecordedAt: &claimedAt,
	}
	refCfg := p4q.ReferralHoldConfig{
		Referrals: referral4invitus.Config{
			IDKey:    idKey,
			Products: []string{p4q.ReferralProductID},
			Store:    emuReferrals{rec: referral4invitus.Record{FixedAt: claimedAt.Add(time.Minute), Fixed: &cand, Candidates: []referral4invitus.Candidate{cand}}},
		},
		Spaces: spaces, RateBP: 1000, HoldDays: 14, DurationMonths: 12,
	}
	prod, err := p4q.NewProduct(p4q.ProductConfig{
		Scope:       "emulators",
		Store:       store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers: emuOffers{
			"qnastage_pack5_2500":   {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 2500, SingleCents: 500},
			"qnastage_pack5_250000": {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 250000, SingleCents: 50000},
		},
		Stripe:    stripe,
		Disputes:  stripe,
		Referrals: &refCfg,
		Now:       clock,
	})
	require.NoError(t, err)

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod.Capability))
	disp, err := stripeevents.New(stripeevents.Config{DB: hostedDB, Registry: reg, Scope: "emulators", Tasks: queue, Now: clock})
	require.NoError(t, err)

	evtSeq := 0
	dispatch := func(typ string, obj map[string]any) {
		t.Helper()
		evtSeq++
		now = now.Add(time.Second)
		raw, err := json.Marshal(obj)
		require.NoError(t, err)
		res, err := disp.Dispatch(ctx, stripeevents.Event{ID: fmt.Sprintf("evt_emu_%d", evtSeq), Type: typ, Live: true, Object: raw})
		require.NoError(t, err)
		require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)
	}
	drain := func() {
		t.Helper()
		for {
			task, ok := queue.pop()
			if !ok {
				return
			}
			if task.Ref.Effect == moneymodule.EffectRefundCheck {
				continue
			}
			res, err := runner.Run(ctx, task.Ref)
			require.NoError(t, err)
			require.NotEmpty(t, res.Outcome)
		}
	}
	walletCard := func(space string) cp.WalletBalanceCard {
		t.Helper()
		var card cp.WalletBalanceCard
		require.NoError(t, hostedDB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			card, err = cp.WalletBalanceTx(ctx, tx, space, p4q.ProductID, "EUR")
			return err
		}))
		return card
	}
	grantPack := func(showSpace, orderID, invoiceID, pi string) {
		t.Helper()
		admitted, err := funding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
			ID: orderID, SpaceID: showSpace, PayerUserID: payer, SKU: "qnastage_pack5_2500", PriceID: "price_pack5", AmountMinor: 2500, Currency: "EUR",
		}, "cus_"+payer)
		require.NoError(t, err)
		require.NoError(t, funding.BeginHostedDispatch(ctx, admitted))
		require.NoError(t, funding.BindHostedSession(ctx, admitted, "cs_live_"+orderID))
		if now.Before(admitted.CreatedAt.Add(time.Second)) {
			now = admitted.CreatedAt.Add(time.Second)
		}
		require.NoError(t, funding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
			OrderID: orderID, InvoiceID: invoiceID, PaymentID: pi, Currency: "EUR", AmountMinor: 2500, PaidAt: now,
		}))
		stripe.payments[pi] = moneymodule.Payment{
			ID: pi, Captured: 2500, Currency: "EUR", Live: true,
			Metadata: map[string]string{stripemeta.KeyProduct: p4q.ProductID, stripemeta.KeyScope: "emulators", stripemeta.KeySpace: showSpace},
		}
	}
	deliver := func(showSpace, invoiceID string, showIDs ...string) {
		t.Helper()
		require.NoError(t, hostedDB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			key := dal4qnastage.NewPurchaseKey(coretypes.SpaceID(showSpace), invoiceID)
			var row dbo4qnastage.PurchaseDbo
			if err := tx.Get(ctx, record.NewRecordWithData(key, &row)); err != nil {
				return err
			}
			for _, id := range showIDs {
				row.Uses = append(row.Uses, dbo4qnastage.PurchaseUse{ShowID: id, Delivered: true})
				row.Delivered++
				row.Revision++
				end := now
				show := dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, PurchaseID: invoiceID, EndedAt: &end}
				if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(showSpace), ShowID: id}), &show)); err != nil {
					return err
				}
			}
			return tx.Set(ctx, record.NewRecordWithData(key, &row))
		}))
	}

	// 1. G8 grant (5 shows EUR 2500) -> 2 used -> K5b OnReturn (3 for EUR 1500) -> partial/full G2 refund -> restore.
	const (
		showSpace = "emuhost1"
		pi1       = "pi_EmuAskPack000001"
	)
	grantPack(showSpace, "ord_emu_1", "in_emu_1", pi1)
	deliver(showSpace, "in_emu_1", "s1", "s2")
	_, err = runner.RunAction(ctx, p4q.ReturnRequestAction("emu-ret-1", s.Scope{SpaceID: showSpace, PayerUserID: payer}, "in_emu_1", "3"))
	require.NoError(t, err)
	drain()
	require.Equal(t, int64(1500), walletCard(payingSpace).Balance)
	stripe.refunds[pi1] = []moneymodule.Refund{{ID: "re_e1", Status: moneymodule.RefundSucceeded, Amount: 500}}
	dispatch("refund.created", map[string]any{"id": "re_e1", "object": "refund", "payment_intent": pi1, "status": "succeeded", "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(1000), walletCard(payingSpace).Balance)
	stripe.refunds[pi1] = []moneymodule.Refund{{ID: "re_e1", Status: moneymodule.RefundSucceeded, Amount: 2500}}
	dispatch("refund.updated", map[string]any{"id": "re_e1", "object": "refund", "payment_intent": pi1, "status": "succeeded", "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(0), walletCard(payingSpace).Balance)
	stripe.refunds[pi1] = []moneymodule.Refund{{ID: "re_e1", Status: moneymodule.RefundFailed, Amount: 2500}}
	dispatch("refund.failed", map[string]any{"id": "re_e1", "object": "refund", "payment_intent": pi1, "status": "failed", "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(1500), walletCard(payingSpace).Balance)

	// 2. Dispute open freezes AND clears PendingReturn (Blocker 6) -> won unfreezes -> lost stays frozen.
	const pi2 = "pi_EmuAskDisp000002"
	grantPack("emudisp1", "ord_emu_2", "in_emu_2", pi2)
	deliver("emudisp1", "in_emu_2", "ds1")
	_, err = runner.RunAction(ctx, p4q.ReturnRequestAction("emu-disp-pend", s.Scope{SpaceID: "emudisp1", PayerUserID: payer}, "in_emu_2", "2"))
	require.NoError(t, err)
	require.NotNil(t, read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emudisp1", "in_emu_2")).PendingReturn)
	stripe.disputes[pi2] = moneymodule.DisputeFacts{Open: true, Out: 2500}
	dispatch("charge.dispute.created", map[string]any{"id": "dp_e1", "object": "dispute", "payment_intent": pi2, "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	row := read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emudisp1", "in_emu_2"))
	require.True(t, row.Restricted && row.DisputeOpen && !row.DisputeLost && row.PendingReturn == nil)
	drain() // hosted_return exits OutcomeRefundOpen
	stripe.disputes[pi2] = moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0}
	dispatch("charge.dispute.closed", map[string]any{"id": "dp_e1", "object": "dispute", "payment_intent": pi2, "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	row = read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emudisp1", "in_emu_2"))
	require.False(t, row.Restricted || row.DisputeOpen || row.DisputeLost)
	require.Nil(t, row.PendingReturn)

	// 2b. Blocker 3: G3 PackRefundAction on real Firestore (single PurchaseDbo write via policyHook,
	// Restricted=true & Closed=false) + refund.failed recovery unfreezes unused shows cleanly!
	const piPackG3 = "pi_EmuPackG3Ref001"
	grantPack("emug3pack", "ord_emu_g3p", "in_emu_g3p", piPackG3)
	deliver("emug3pack", "in_emu_g3p", "gp1", "gp2")
	_, err = runner.RunAction(ctx, p4q.PackRefundAction("emu-pack-g3", piPackG3, true, "acct_askemu", s.Scope{SpaceID: "emug3pack", PayerUserID: payer}, "in_emu_g3p"))
	require.NoError(t, err)
	drain()
	row = read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emug3pack", "in_emu_g3p"))
	require.True(t, row.Restricted)
	require.False(t, row.Closed)
	sent := stripe.refunds[piPackG3][0]
	sent.Status = moneymodule.RefundFailed
	stripe.refunds[piPackG3] = []moneymodule.Refund{sent}
	dispatch("refund.failed", map[string]any{"id": sent.ID, "object": "refund", "payment_intent": piPackG3, "status": "failed", "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	row = read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emug3pack", "in_emu_g3p"))
	require.False(t, row.Restricted)
	require.False(t, row.Closed)
	stripe.disputes[pi2] = moneymodule.DisputeFacts{Open: false, Lost: true, Out: 2500}
	dispatch("charge.dispute.closed", map[string]any{"id": "dp_e2", "object": "dispute", "payment_intent": pi2, "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	row = read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey("emudisp1", "in_emu_2"))
	require.True(t, row.Restricted && !row.DisputeOpen && row.DisputeLost)

	// 3. Undelivered show G3 request + 2/UTC month cap.
	const g3Space = coretypes.SpaceID("emug3sp")
	for i, id := range []string{"u1", "u2", "u3"} {
		pi := fmt.Sprintf("pi_EmuUndeliv00000%d", i+1)
		end := now.Add(-time.Minute)
		require.NoError(t, hostedDB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: g3Space, ShowID: id}), &dbo4qnastage.ShowDbo{
				Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, EndedAt: &end,
				Level:  &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 1900, Currency: "EUR"},
				Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeNone},
				Charge: &dbo4qnastage.ShowCharge{ID: "dc_" + id, State: "paid"},
			}))
		}))
		stripe.payments[pi] = moneymodule.Payment{
			ID: pi, Captured: 1900, Currency: "EUR", Live: true,
			Metadata: map[string]string{stripemeta.KeyProduct: p4q.ProductID, stripemeta.KeyScope: "emulators", stripemeta.KeySpace: string(g3Space), stripemeta.KeyRef: "show:" + id},
		}
		_, err := runner.RunAction(ctx, p4q.UndeliveredShowRefundAction("emu-u-"+id, pi, true, "acct_askemu", dal4qnastage.ShowRef{SpaceID: g3Space, ShowID: id}))
		if i < 2 {
			require.NoError(t, err)
			drain()
		} else {
			require.ErrorIs(t, err, p4q.ErrAutoRefundLimitReached)
		}
	}

	// 4. Blocker 1 on real Firestore: EUR 2,500 pack5 under referrer Alice (10%) -> Show #1 (EUR 50) +
	// Show #2 (EUR 50 on SAME pi_ in Alice's space = EUR 100) -> 40% refund claws back EUR 20 from EACH ->
	// dispute open claws back remaining -> won dispute + failed refund restores BOTH holds to EUR 50 each!
	const piRef = "pi_EmuAskRef0000003"
	admRef, err := funding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
		ID: "ord_emu_3", SpaceID: "emuref1", PayerUserID: payer, SKU: "qnastage_pack5_250000", PriceID: "price_pack5", AmountMinor: 250000, Currency: "EUR",
	}, "cus_"+payer)
	require.NoError(t, err)
	require.NoError(t, funding.BeginHostedDispatch(ctx, admRef))
	require.NoError(t, funding.BindHostedSession(ctx, admRef, "cs_live_ord_emu_3"))
	if now.Before(admRef.CreatedAt.Add(time.Second)) {
		now = admRef.CreatedAt.Add(time.Second)
	}
	require.NoError(t, funding.ApplyHostedPayment(ctx, stripeplumbing.TestHostedPayment{
		OrderID: "ord_emu_3", InvoiceID: "in_emu_3", PaymentID: piRef, Currency: "EUR", AmountMinor: 250000, PaidAt: now,
	}))
	stripe.payments[piRef] = moneymodule.Payment{
		ID: piRef, Captured: 250000, Currency: "EUR", Live: true,
		Metadata: map[string]string{stripemeta.KeyProduct: p4q.ProductID, stripemeta.KeyScope: "emulators", stripemeta.KeySpace: "emuref1"},
	}
	deliver("emuref1", "in_emu_3", "rs1", "rs2")
	rep, err := p4q.NewReferralReporter(store, refCfg, runner)
	require.NoError(t, err)
	require.NoError(t, rep.ReportDelivered(ctx, dal4qnastage.ShowRef{SpaceID: "emuref1", ShowID: "rs1"}))
	require.Equal(t, int64(5000), walletCard(partnerSpace).Held)
	require.NoError(t, rep.ReportDelivered(ctx, dal4qnastage.ShowRef{SpaceID: "emuref1", ShowID: "rs2"}))
	require.Equal(t, int64(10000), walletCard(partnerSpace).Held)
	readEarning := func(showID string) *walletdbo.EarningDbo {
		return read[walletdbo.EarningDbo](t, db, record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(coretypes.NewSpaceKey(partnerSpace), "ext", "paymentus"), "earnings", p4q.ReferralEarningID("emuref1", showID)))
	}
	// 40% refund (EUR 1,000) -> claws back EUR 20 (2000) from EACH hold (Held: 10000 -> 6000).
	stripe.refunds[piRef] = []moneymodule.Refund{{ID: "re_er1", Status: moneymodule.RefundSucceeded, Amount: 100000}}
	dispatch("refund.created", map[string]any{"id": "re_er1", "object": "refund", "payment_intent": piRef, "status": "succeeded", "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(6000), walletCard(partnerSpace).Held)
	require.Equal(t, int64(2000), readEarning("rs1").ReversedMinor)
	require.Equal(t, int64(2000), readEarning("rs2").ReversedMinor)
	// Dispute opens (EUR 2,500) -> claws back remaining EUR 30 from EACH hold (Held: 6000 -> 0).
	stripe.disputes[piRef] = moneymodule.DisputeFacts{Open: true, Out: 250000}
	dispatch("charge.dispute.created", map[string]any{"id": "dp_er1", "object": "dispute", "payment_intent": piRef, "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(0), walletCard(partnerSpace).Held)
	// Won dispute + failed refund -> restores BOTH holds to EUR 50 each (Held: 0 -> 10000).
	stripe.disputes[piRef] = moneymodule.DisputeFacts{Open: false, Lost: false, Out: 0}
	stripe.refunds[piRef] = []moneymodule.Refund{{ID: "re_er1", Status: moneymodule.RefundFailed, Amount: 100000}}
	dispatch("charge.dispute.closed", map[string]any{"id": "dp_er1", "object": "dispute", "payment_intent": piRef, "metadata": map[string]string{"product": p4q.ProductID, "scope": "emulators"}})
	require.Equal(t, int64(10000), walletCard(partnerSpace).Held)
	require.Zero(t, readEarning("rs1").ReversedMinor)
	require.Zero(t, readEarning("rs2").ReversedMinor)
}
