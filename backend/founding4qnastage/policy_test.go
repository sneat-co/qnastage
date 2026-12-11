package founding4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func setupMoneyHarness(t *testing.T, svc *Service, db dal.DB, clk *fakeClock, stripe *fakeMoneyStripe, legs *fakeEntitleLegSource) (*moneymodule.Module[*PolicyApplyState], *exactlyonce.Runner, *memTaskQueue, func(evID, evType, objID, pi, space string)) {
	t.Helper()
	m, err := moneymodule.New(moneymodule.Config[*PolicyApplyState]{
		Product:  ProductID,
		Scope:    "test",
		Stripe:   stripe,
		Disputes: stripe,
		Legs:     legs,
		Policy: capabilities.HookFuncs(
			func(ctx context.Context, tx dal.ReadTransaction, st moneymodule.PaymentState) (*PolicyApplyState, error) {
				ent := EntitlementSpaceFromMetadata(st.Metadata, legs.byPI[st.PaymentID])
				out, _, err := svc.PolicyLoadTx(ctx, tx, ent, []moneymodule.PaymentState{st})
				return out, err
			},
			func(ctx context.Context, tx dal.ReadwriteTransaction, st *PolicyApplyState, _ *capabilities.Draft, fx capabilities.Effects) error {
				return svc.PolicyApplyTx(ctx, tx, st, fx)
			},
		),
		BatchPolicy: svc.BatchPolicyHook(),
		Now:         clk.Now,
	})
	require.NoError(t, err)

	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: clk.Now})
	require.NoError(t, err)

	prodSpec, err := capabilities.NewProduct(capabilities.Spec{
		ID:     ProductID,
		Events: []capabilities.Route{m.Route()},
		Tasks:  append(m.Tasks(), RefreshProgressTask(clk.Now)),
		Actions: []capabilities.ActionRoute{
			moneymodule.RequestAction(m, capabilities.HookFuncs(
				func(_ context.Context, _ dal.ReadTransaction, in moneymodule.RequestIn) (moneymodule.Quoted[struct{}], error) {
					return moneymodule.Quoted[struct{}]{
						Quote: moneymodule.Quote{Minor: in.Payment.Captured, Reason: in.Action.Refs["reason"]},
					}, nil
				},
				func(_ context.Context, _ dal.ReadwriteTransaction, _ moneymodule.Quoted[struct{}], _ *capabilities.Draft, _ capabilities.Effects) error {
					return nil
				},
			)),
			moneymodule.CashOutAction(m, db, svc.CashOutHook()),
			moneymodule.RecordOutOfBandRefundAction(m, svc.ApproveOutOfBandRefundHook()),
			moneymodule.ReverseOutOfBandRefundAction(m, svc.ReverseOutOfBandRefundHook()),
		},
	})
	require.NoError(t, err)
	reg, _ := testRegistry(t, clk.Now)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prodSpec))
	disp, err := stripeevents.New(stripeevents.Config{DB: db, Registry: reg, Scope: "test", Tasks: q, Now: clk.Now})
	require.NoError(t, err)

	emit := func(evID, evType, objID, pi, space string) {
		emitMoneyEvent(t, t.Context(), disp, runner, q, clk, evID, evType, objID, pi, space)
	}
	return m, runner, q, emit
}

func seedFoundingMembership(t *testing.T, svc *Service, owners *fakeOwners, legs *fakeEntitleLegSource, stripe *fakeMoneyStripe, uid, entitleSpace, payingSpace, pi, cur string, amount int64, tier string, dirOptIn bool, now time.Time) string {
	t.Helper()
	owners.grant(uid, entitleSpace)
	owners.grant(uid, payingSpace)
	res, err := svc.StartCheckout(t.Context(), StartCheckoutRequest{
		PayerUID: uid, SpaceID: entitleSpace, PayingSpaceID: payingSpace,
		CampaignID: DefaultCampaignID, Tier: tier,
		BillingCountry: map[string]string{"EUR": "IE", "USD": "US"}[cur],
		SuccessURL:     "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	settle, err := svc.SettleFoundingOrder(t.Context(), SettlementInput{
		SpaceID: entitleSpace, OrderID: res.Order.OrderID, PaymentID: pi,
		Currency: cur, AmountMinor: amount, PaidAt: now,
	})
	require.NoError(t, err)
	legs.byPI[pi] = entitleSpace
	stripe.payments[pi] = moneymodule.Payment{
		ID: pi, Captured: amount, Currency: cur, CreatedAt: now,
		Metadata: map[string]string{"entitlement_space": entitleSpace, "space": payingSpace},
	}
	if dirOptIn {
		require.NoError(t, svc.SetDirectoryOptIn(t.Context(), DirectoryOptInRequest{
			ActorUID: uid, SpaceID: entitleSpace, OptIn: true, DisplayName: "Creator " + uid,
		}))
	}
	return settle.MembershipID
}

func TestFoundingPolicyPendingRefundFailedThenSettledTerminationAndSubWithdraw(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	activeShows := &fakeActiveShows{pending: map[string]bool{}}
	subW := &fakeSubWithdrawer{}

	svc, err := NewService(ServiceConfig{
		DB: db, Scope: "test", SpaceOwners: owners, Checkout: &fakeCheckoutClient{}, ActiveShows: activeShows, SubWithdrawer: subW, Now: clk.Now,
	})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	stripe := newFakeMoneyStripe()
	legs := &fakeEntitleLegSource{svc: svc, byPI: map[string]string{}, topUps: map[string]moneymodule.Origin{}}
	_, runner, q, emit := setupMoneyHarness(t, svc, db, clk, stripe, legs)

	memID := seedFoundingMembership(t, svc, owners, legs, stripe, "u1", "sp1", "personal1", "pi_fm1", "EUR", 25000, "backer", true, clk.Now())

	// Add an ordinary top-up PI outside Founding to verify G9 cash-out prefers ordinary first and keeps membership active.
	topKey := "wallet:topup:pi_top1:EUR"
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := wallets.PlanMoves(wallets.WithTxScope(ctx), tx, []wallets.SpaceWalletMove{{
			SpaceID: "personal1", Actor: wallets.System("test"),
			Legs: []wallets.Leg{{Kind: wallets.MoveTopUp, Product: ProductID, Currency: "EUR", Amount: 10000, Operation: "topup", IdempotencyKey: topKey}},
		}})
		if err != nil {
			return err
		}
		return wallets.WritePlan(ctx, tx, plan)
	}))
	stripe.payments["pi_top1"] = moneymodule.Payment{ID: "pi_top1", Captured: 10000, Currency: "EUR", CreatedAt: clk.Now().Add(-time.Hour)}
	legs.topUps["pi_top1"] = moneymodule.Origin{
		Header: paymentreversal.Header{Product: ProductID, SpaceID: "personal1"},
		Legs:   []paymentreversal.Leg{{Key: topKey, Direction: paymentreversal.Credit, Kinds: []paymentreversal.KindAmount{{Kind: paymentreversal.KindCash, Minor: 10000}}}},
	}

	// 1. Pending show blocks refund.
	activeShows.pending["personal1"] = true
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "blocked"), "personal1", "EUR", false, 5000, false, "", "sp1", "u1"))
	require.ErrorIs(t, err, ErrPendingShowBlocksRefund)
	activeShows.pending["personal1"] = false

	// 2. Request €150 cash-out WITHOUT consent -> only €100 ordinary top-up is eligible -> ErrConsentRequired!
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "noconsent"), "personal1", "EUR", false, 15000, false, "", "sp1", "u1"))
	require.ErrorIs(t, err, ErrConsentRequired)

	// 3. Cash-out €100 WITHOUT consent draws exclusively from pi_top1 (Founding membership stays ACTIVE!).
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "toponly"), "personal1", "EUR", false, 10000, false, "", "sp1", "u1"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	// Mark pi_top1 refund succeeded at Stripe and emit refund.updated.
	stripe.mu.Lock()
	stripe.refunds["pi_top1"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_top_succ", "refund.updated", stripe.refunds["pi_top1"][0].ID, "pi_top1", "personal1")

	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var sp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &sp)))
		require.Equal(t, StatusActive, sp.Founding.Status)
		return nil
	})
	require.NoError(t, err)

	// 4. Cash-out €50 WITH consent hits Founding PI -> opens voluntary_founding_refund (pending) -> suspended_pending_refund!
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "fm_pend"), "personal1", "EUR", false, 5000, true, ReasonVoluntaryFounding, "sp1", "u1"))
	require.NoError(t, err)
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var sp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &sp)))
		require.Equal(t, StatusSuspendedPendingRefund, sp.Founding.Status)
		return nil
	})
	require.NoError(t, err)

	// 5. Stripe fails refund (refund.failed) -> drain task reconciles and restores StatusActive (never prematurely terminated!).
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_fm1"][0].Status = moneymodule.RefundFailed
	stripe.mu.Unlock()
	emit("ev_fm_fail", "refund.failed", stripe.refunds["pi_fm1"][0].ID, "pi_fm1", "personal1")

	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var sp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &sp)))
		require.Equal(t, StatusActive, sp.Founding.Status)
		// Directory still live!
		var dir dbo4qnastage.FoundingDirectoryDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingDirectoryKey(memID), &dir)))
		return nil
	})
	require.NoError(t, err)

	// 6. New cash-out succeeds at Stripe -> StatusTerminatedVoluntaryRefund, directory deleted, sub withdrawal triggered, seat NOT recycled, rejoin blocked!
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "fm_succ"), "personal1", "EUR", false, 5000, true, ReasonVoluntaryFounding, "sp1", "u1"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	lastIdx := len(stripe.refunds["pi_fm1"]) - 1
	stripe.refunds["pi_fm1"][lastIdx].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_fm_succ", "refund.updated", stripe.refunds["pi_fm1"][lastIdx].ID, "pi_fm1", "personal1")

	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var sp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &sp)))
		require.Equal(t, StatusTerminatedVoluntaryRefund, sp.Founding.Status)

		var u dbo4qnastage.UserExtDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u1"), &u)))
		require.Empty(t, u.FoundingSpaceID)
		require.True(t, u.FoundingTerminated[memID].BlockRejoin)

		// Directory deleted!
		var dir dbo4qnastage.FoundingDirectoryDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingDirectoryKey(memID), &dir))
		require.True(t, record.IsNotFound(err))

		// Seat NEVER recycled: Sold still = 1!
		var td dbo4qnastage.FoundingTierDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(DefaultCampaignID, "backer"), &td)))
		require.Equal(t, 1, td.Sold)
		require.Equal(t, int64(5000), td.RefundedEurCents)
		return nil
	})
	require.NoError(t, err)
	require.Contains(t, subW.withdrawn, "sp1")

	// Rejoin is blocked across ANY Space!
	owners.grant("u1", "spnew")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "spnew", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "believer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrRejoinBlocked)
}

func TestDisputeWonLostStatutoryWithdrawalOutsideReviewAndFourEyesOOB(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	svc, err := NewService(ServiceConfig{DB: db, Scope: "test", SpaceOwners: owners, Checkout: &fakeCheckoutClient{}, Now: clk.Now})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	stripe := newFakeMoneyStripe()
	legs := &fakeEntitleLegSource{svc: svc, byPI: map[string]string{}, topUps: map[string]moneymodule.Origin{}}
	_, runner, q, emit := setupMoneyHarness(t, svc, db, clk, stripe, legs)

	// A. Dispute opened -> suspended_investigation -> dispute won -> active; dispute lost -> terminated_dispute_lost.
	seedFoundingMembership(t, svc, owners, legs, stripe, "u2", "sp2", "personal2", "pi_disp2", "EUR", 50000, "believer", false, clk.Now())
	stripe.disputes["pi_disp2"] = moneymodule.DisputeFacts{Open: true, Out: 50000}
	emit("ev_d_open", "charge.dispute.created", "dp_1", "pi_disp2", "personal2")

	var sp2 dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp2"), &sp2))
	}))
	require.Equal(t, StatusSuspendedInvestigation, sp2.Founding.Status)

	// Dispute won restores StatusActive.
	stripe.disputes["pi_disp2"] = moneymodule.DisputeFacts{Open: false, Out: 0}
	emit("ev_d_won", "charge.dispute.closed", "dp_1", "pi_disp2", "personal2")
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp2"), &sp2))
	}))
	require.Equal(t, StatusActive, sp2.Founding.Status)

	// Dispute lost terminates permanently.
	stripe.disputes["pi_disp2"] = moneymodule.DisputeFacts{Lost: true, Out: 50000}
	emit("ev_d_lost", "charge.dispute.closed", "dp_1", "pi_disp2", "personal2")
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp2"), &sp2))
	}))
	require.Equal(t, StatusTerminatedDisputeLost, sp2.Founding.Status)

	// B. Statutory withdrawal -> withdrawn_statutory (rejoin ALLOWED!).
	seedFoundingMembership(t, svc, owners, legs, stripe, "u3", "sp3", "personal3", "pi_stat3", "EUR", 25000, "backer", false, clk.Now())
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "stat3"), "personal3", "EUR", false, 25000, true, ReasonWithdrawnStatutory, "sp3", "u3"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_stat3"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_stat_succ", "refund.updated", stripe.refunds["pi_stat3"][0].ID, "pi_stat3", "personal3")

	var sp3 dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp3"), &sp3))
	}))
	require.Equal(t, StatusWithdrawnStatutory, sp3.Founding.Status)

	// Statutory withdrawal allows rejoin in a fresh Space!
	owners.grant("u3", "sp3new")
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u3", SpaceID: "sp3new", PayingSpaceID: "personal3",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)

	// C. Authenticated four-eyes OOB refund (A.2-7) & service_correction stays active.
	seedFoundingMembership(t, svc, owners, legs, stripe, "u4", "sp4", "personal4", "pi_oob4", "EUR", 25000, "backer", false, clk.Now())
	// Non-terminating service_correction refund keeps StatusActive.
	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("rr", "svc"), Product: ProductID, Type: moneymodule.ActionRefundRequest,
		Refs: map[string]string{"pi": "pi_oob4", "mode": "test", "reason": ReasonServiceCorrection},
	})
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_oob4"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_svc_succ", "refund.updated", stripe.refunds["pi_oob4"][0].ID, "pi_oob4", "personal4")

	var sp4 dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp4"), &sp4))
	}))
	require.Equal(t, StatusActive, sp4.Founding.Status)

	// Advance clock past 180d Stripe refund window and test OOB proposal + four-eyes approval on u5.
	seedFoundingMembership(t, svc, owners, legs, stripe, "u5", "sp5", "personal5", "pi_oob5", "EUR", 25000, "backer", false, clk.Now())
	clk.Advance(181 * 24 * time.Hour)
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp5", ProposeOOBRequest{
		ProposalID: "prop_1", OperatorUID: "adminA", PaymentIntentID: "pi_oob5",
		AmountMinor: 10000, Currency: "EUR", Reason: ReasonVoluntaryFounding, Reference: "SEPA-REF-99",
	})
	require.NoError(t, err)

	// Same operator adminA cannot self-approve (ErrFourEyesViolation -> ErrRefused).
	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("oob", "same"), Product: ProductID, Type: moneymodule.ActionOutOfBandRefund,
		Refs: map[string]string{"pi": "pi_oob5", "mode": "test", "entitle_space": "sp5", "proposal_id": "prop_1", "approver_uid": "adminA"},
	})
	require.ErrorIs(t, err, ErrFourEyesViolation)

	// Distinct operator adminB approves cleanly!
	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("oob", "distinct"), Product: ProductID, Type: moneymodule.ActionOutOfBandRefund,
		Refs: map[string]string{"pi": "pi_oob5", "mode": "test", "entitle_space": "sp5", "proposal_id": "prop_1", "approver_uid": "adminB"},
	})
	require.NoError(t, err)

	var sp5 dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp5"), &sp5))
	}))
	require.Equal(t, StatusTerminatedVoluntaryRefund, sp5.Founding.Status)
	require.Equal(t, OOBStatusApproved, sp5.Founding.OOBProposals["prop_1"].Status)
	require.Equal(t, "adminB", sp5.Founding.OOBProposals["prop_1"].ApprovedBy)

	// G3-06: OOB service_correction approval updates OOBProposals[id].Status inside PolicyApplyTx single write while keeping StatusActive.
	seedFoundingMembership(t, svc, owners, legs, stripe, "u6", "sp6", "personal6", "pi_oob6", "EUR", 25000, "backer", false, clk.Now())
	clk.Advance(181 * 24 * time.Hour)
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp6", ProposeOOBRequest{
		ProposalID: "prop_svc_6", OperatorUID: "adminA", PaymentIntentID: "pi_oob6",
		AmountMinor: 5000, Currency: "EUR", Reason: ReasonServiceCorrection, Reference: "SEPA-SVC-6",
	})
	require.NoError(t, err)
	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("oob", "svc_6"), Product: ProductID, Type: moneymodule.ActionOutOfBandRefund,
		Refs: map[string]string{"pi": "pi_oob6", "mode": "test", "entitle_space": "sp6", "proposal_id": "prop_svc_6", "approver_uid": "adminB"},
	})
	require.NoError(t, err)

	var sp6 dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp6"), &sp6))
	}))
	require.Equal(t, StatusActive, sp6.Founding.Status)
	require.Equal(t, OOBStatusApproved, sp6.Founding.OOBProposals["prop_svc_6"].Status)
	require.Equal(t, "adminB", sp6.Founding.OOBProposals["prop_svc_6"].ApprovedBy)

	// G3-08: Cash-out action claiming foreign entitle_space ("sp5") from u6's payingSpace ("personal6")
	// cannot bypass u6's own Founding consent check.
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "spoof_entitle"), "personal6", "EUR", false, 5000, false, ReasonVoluntaryFounding, "sp5", "u6"))
	require.ErrorIs(t, err, ErrConsentRequired)
}

func TestFoundingPolicyPartialRefundPostUpgradeAndFingerprintBan(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	legs := &fakeEntitleLegSource{byPI: map[string]string{}}
	stripe := newFakeMoneyStripe()
	subW := &fakeSubWithdrawer{}

	svc, err := NewService(ServiceConfig{
		DB:                db,
		Scope:             "test",
		SpaceOwners:       owners,
		PersonalSpaces:    fakeSpacesResolver{"u1": "personal1", "u2": "personal2", "u3": "personal3"},
		Checkout:          &fakeCheckoutClient{},
		Scheduler:         &fakeScheduler{},
		FingerprintSecret: []byte("secret-key-32-bytes-minimum-test"),
		SubWithdrawer:     subW,
		Now:               clk.Now,
	})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))
	legs.svc = svc
	_, runner, q, emit := setupMoneyHarness(t, svc, db, clk, stripe, legs)

	// 1. Activate Backer (€250) -> upgrade to Believer (+€250) on sp1 with card fingerprint "fp_ban_1".
	owners.grant("u1", "sp1")
	owners.grant("u1", "personal1")
	r1, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: r1.Order.OrderID, PaymentID: "pi_upa1",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
		CardFingerprint: "fp_ban_1",
	})
	require.NoError(t, err)
	legs.byPI["pi_upa1"] = "sp1"
	stripe.mu.Lock()
	stripe.payments["pi_upa1"] = moneymodule.Payment{
		ID: "pi_upa1", Captured: 25000, Currency: "EUR", CreatedAt: clk.Now(),
		Metadata: map[string]string{"entitlement_space": "sp1", "space": "personal1"},
	}
	stripe.mu.Unlock()

	r2, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "believer", BillingCountry: "IE", Upgrade: true,
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: r2.Order.OrderID, PaymentID: "pi_upb1",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
		CardFingerprint: "fp_ban_1",
	})
	require.NoError(t, err)
	legs.byPI["pi_upb1"] = "sp1"
	stripe.mu.Lock()
	stripe.payments["pi_upb1"] = moneymodule.Payment{
		ID: "pi_upb1", Captured: 25000, Currency: "EUR", CreatedAt: clk.Now(),
		Metadata: map[string]string{"entitlement_space": "sp1", "space": "personal1"},
	}
	stripe.mu.Unlock()

	// FM-G3-NEW-04: First partial voluntary refund (€50 on pi_upb1) terminates membership & deducts only €50 (5000).
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "part1"), "personal1", "EUR", false, 5000, true, ReasonVoluntaryFounding, "sp1", "u1"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_upb1"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_part1", "refund.updated", stripe.refunds["pi_upb1"][0].ID, "pi_upb1", "personal1")

	st1, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, int64(45000), st1.NetProgressEurCents)

	// FM-G3-NEW-10: Voluntary refund added card fingerprint to BannedFingerprints; second UID cannot settle with same card!
	owners.grant("u2", "sp2")
	owners.grant("u2", "personal2")
	rB, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u2", SpaceID: "sp2", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	setB, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp2", OrderID: rB.Order.OrderID, PaymentID: "pi_banu2",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
		CardFingerprint: "fp_ban_1",
	})
	require.NoError(t, err)
	require.Equal(t, SettleLateSoldOut, setB.Outcome)

	// FM-G3-NEW-04 + FM-G3-NEW-03: Remaining €450 refunded across already-terminated membership brings progress cleanly to 0!
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "part2"), "personal1", "EUR", false, 45000, true, ReasonVoluntaryFounding, "sp1", "u1"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	for i := range stripe.refunds["pi_upa1"] {
		stripe.refunds["pi_upa1"][i].Status = moneymodule.RefundSucceeded
	}
	for i := range stripe.refunds["pi_upb1"] {
		stripe.refunds["pi_upb1"][i].Status = moneymodule.RefundSucceeded
	}
	rA := stripe.refunds["pi_upa1"][len(stripe.refunds["pi_upa1"])-1]
	rB2 := stripe.refunds["pi_upb1"][len(stripe.refunds["pi_upb1"])-1]
	stripe.mu.Unlock()
	emit("ev_part2_b", "refund.updated", rB2.ID, "pi_upb1", "personal1")
	emit("ev_part2_a", "refund.updated", rA.ID, "pi_upa1", "personal1")

	st2, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, int64(0), st2.NetProgressEurCents)

	// Statutory withdrawal by u3 must NOT ban their card fingerprint.
	owners.grant("u3", "sp3")
	owners.grant("u3", "personal3")
	rStat, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u3", SpaceID: "sp3", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp3", OrderID: rStat.Order.OrderID, PaymentID: "pi_stat3",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
		CardFingerprint: "fp_stat_3",
	})
	require.NoError(t, err)
	legs.byPI["pi_stat3"] = "sp3"
	stripe.mu.Lock()
	stripe.payments["pi_stat3"] = moneymodule.Payment{
		ID: "pi_stat3", Captured: 25000, Currency: "EUR", CreatedAt: clk.Now(),
		Metadata: map[string]string{"entitlement_space": "sp3", "space": "personal3"},
	}
	stripe.mu.Unlock()
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "stat3"), "personal3", "EUR", false, 25000, true, ReasonWithdrawnStatutory, "sp3", "u3"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_stat3"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_stat3", "refund.updated", stripe.refunds["pi_stat3"][0].ID, "pi_stat3", "personal3")

	owners.grant("u4", "sp4")
	owners.grant("u4", "personal4")
	svc.cfg.PersonalSpaces.(fakeSpacesResolver)["u4"] = "personal4"
	r4, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u4", SpaceID: "sp4", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	set4, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp4", OrderID: r4.Order.OrderID, PaymentID: "pi_stat4",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
		CardFingerprint: "fp_stat_3",
	})
	require.NoError(t, err)
	require.Equal(t, SettleActivated, set4.Outcome)
}

type fakeSessionReader map[string]stripeplumbing.RetrievedSession

func (m fakeSessionReader) GetCheckoutSession(_ context.Context, sessionID string) (stripeplumbing.RetrievedSession, error) {
	s, ok := m[sessionID]
	if !ok {
		return stripeplumbing.RetrievedSession{}, ErrNotFound
	}
	return s, nil
}

func TestFoundingWebhookFetchSessionCardFingerprintCrossAccountBan(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	stripe := newFakeMoneyStripe()
	legs := &fakeEntitleLegSource{byPI: map[string]string{}}

	svc, err := NewService(ServiceConfig{
		DB:                db,
		Scope:             "test",
		SpaceOwners:       owners,
		PersonalSpaces:    fakeSpacesResolver{"u1": "personal1", "u2": "personal2"},
		Checkout:          &fakeCheckoutClient{},
		Scheduler:         &fakeScheduler{},
		FingerprintSecret: []byte("secret-key-32-bytes-minimum-test"),
		StripeProducts:    StripeProductCatalog{EURProductID: "prod_fm_eur"},
		Now:               clk.Now,
	})
	require.NoError(t, err)
	legs.svc = svc
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))
	_, runner, q, emit := setupMoneyHarness(t, svc, db, clk, stripe, legs)

	owners.grant("u1", "sp1")
	owners.grant("u1", "personal1")
	r1, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)

	livemode := false
	total := int64(25000)
	sessions := fakeSessionReader{
		r1.CheckoutSessionID: {
			ID:              r1.CheckoutSessionID,
			PaymentStatus:   "paid",
			Currency:        "eur",
			AmountTotal:     &total,
			Livemode:        &livemode,
			PaymentIntent:   "pi_whfp1",
			CardFingerprint: "fp_wh_1",
			CustomerDetails: stripeplumbing.SessionCustomer{Address: stripeplumbing.SessionAddress{Country: "IE"}},
			Metadata:        map[string]string{"entitlement_space": "sp1", "founding_order": r1.Order.OrderID},
		},
	}
	hook := svc.SettleCheckoutSessionHook(sessions)
	fetched1, err := hook.FetchSession(ctx, capabilities.Event{Created: clk.Now().Unix(), Live: false}, stripeplumbing.SetupSession{
		ID:       r1.CheckoutSessionID,
		Mode:     "payment",
		Live:     false,
		Metadata: map[string]string{"entitlement_space": "sp1", "founding_order": r1.Order.OrderID},
	})
	require.NoError(t, err)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		prep, err := hook.LoadWithFetched(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, fetched1)
		if err != nil {
			return err
		}
		return hook.Apply(ctx, tx, prep, &capabilities.Draft{}, nil)
	}))
	legs.byPI["pi_whfp1"] = "sp1"
	stripe.mu.Lock()
	stripe.payments["pi_whfp1"] = moneymodule.Payment{
		ID: "pi_whfp1", Captured: 25000, Currency: "EUR", CreatedAt: clk.Now(),
		Metadata: map[string]string{"entitlement_space": "sp1", "space": "personal1"},
	}
	stripe.mu.Unlock()

	// Voluntary refund bans HashedCardFingerprint populated from webhook FetchSession.
	_, err = runner.RunAction(ctx, ActionCashOut(HashActionID("co", "whfp1"), "personal1", "EUR", false, 5000, true, ReasonVoluntaryFounding, "sp1", "u1"))
	require.NoError(t, err)
	drainTasks(t, ctx, runner, q, 20)
	stripe.mu.Lock()
	stripe.refunds["pi_whfp1"][0].Status = moneymodule.RefundSucceeded
	stripe.mu.Unlock()
	emit("ev_whfp1", "refund.updated", stripe.refunds["pi_whfp1"][0].ID, "pi_whfp1", "personal1")

	// Second unrelated account settling via webhook FetchSession with the same card fingerprint is refused (SettleLateSoldOut).
	owners.grant("u2", "sp2")
	owners.grant("u2", "personal2")
	r2, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u2", SpaceID: "sp2", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	sessions[r2.CheckoutSessionID] = stripeplumbing.RetrievedSession{
		ID:              r2.CheckoutSessionID,
		PaymentStatus:   "paid",
		Currency:        "eur",
		AmountTotal:     &total,
		Livemode:        &livemode,
		PaymentIntent:   "pi_whfp2",
		CardFingerprint: "fp_wh_1",
		CustomerDetails: stripeplumbing.SessionCustomer{Address: stripeplumbing.SessionAddress{Country: "IE"}},
		Metadata:        map[string]string{"entitlement_space": "sp2", "founding_order": r2.Order.OrderID},
	}
	fetched2, err := hook.FetchSession(ctx, capabilities.Event{Created: clk.Now().Unix(), Live: false}, stripeplumbing.SetupSession{
		ID:       r2.CheckoutSessionID,
		Mode:     "payment",
		Live:     false,
		Metadata: map[string]string{"entitlement_space": "sp2", "founding_order": r2.Order.OrderID},
	})
	require.NoError(t, err)
	var draft capabilities.Draft
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		prep, err := hook.LoadWithFetched(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, fetched2)
		if err != nil {
			return err
		}
		return hook.Apply(ctx, tx, prep, &draft, nil)
	}))
	require.Equal(t, "founding_"+SettleLateSoldOut, draft.Outcome)
}
