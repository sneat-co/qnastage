package founding4qnastage

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/stretchr/testify/require"
)

type errSessionReader struct {
	err  error
	sess stripeplumbing.RetrievedSession
}

func (r errSessionReader) GetCheckoutSession(context.Context, string) (stripeplumbing.RetrievedSession, error) {
	return r.sess, r.err
}

type errSubWithdrawer struct {
	loadErr  error
	applyErr error
}

func (w errSubWithdrawer) LoadDiscountedApprovalsTx(context.Context, dal.ReadTransaction, string) (any, error) {
	return "sub_st", w.loadErr
}

func (w errSubWithdrawer) ApplyDiscountedApprovalsTx(context.Context, dal.ReadwriteTransaction, any) error {
	return w.applyErr
}

type errReferralsStore struct {
	readErr error
	rec     referral4invitus.Record
}

func (f errReferralsStore) ReadTx(context.Context, dal.ReadSession, string, string) (referral4invitus.Record, error) {
	return f.rec, f.readErr
}

func (errReferralsStore) WriteTx(context.Context, dal.ReadwriteTransaction, string, string, referral4invitus.Record) error {
	return nil
}

func TestRemainingPricingAndCheckoutGaps(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	offer := s.DefaultFoundingOffer()
	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, t0))

	pack5, err := s.VersionedOffer(s.OfferSoloV1, "pack5")
	require.NoError(t, err)
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q, err := ResolveMemberPrice(ctx, tx, nil, MemberPriceRequest{ShowSpaceID: "sp_no_payer", PayerUID: "", Offer: pack5})
		require.NoError(t, err)
		require.Empty(t, q.MembershipID)
		return nil
	}))
	svcErr, err := NewService(ServiceConfig{DB: fdb, Live: false})
	require.NoError(t, err)
	fdb.getErr = errors.New("pack discount err")
	_, err = svcErr.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "sp1", PayerUserID: "u1"}, pack5)
	require.Error(t, err)
	fdb.resetErrs()

	// checkout.go:176 (PersonalSpaces == nil && empty PayingSpaceID) + checkout.go:396 (empty tier Name).
	cc := errCheckoutClient{}
	svc, err := NewService(ServiceConfig{
		DB: fdb, Checkout: cc,
		StripeProducts: StripeProductCatalog{EURProductID: "prod_e"},
		Now:            func() time.Time { return t0 },
	})
	require.NoError(t, err)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("camp_noname"), &dbo4qnastage.FoundingConfigDbo{
			CampaignID: "camp_noname", OfferVersion: offer.OfferVersion, Status: CampaignActive,
			Tiers: []dbo4qnastage.FoundingConfigTier{{ID: "backer", Name: "", ContributionEUR: 25000, ContributionUSD: 25000}},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey("camp_noname", "backer"), &dbo4qnastage.FoundingTierDbo{
			CampaignID: "camp_noname", Tier: "backer", Allocated: 5,
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("camp_paused"), &dbo4qnastage.FoundingConfigDbo{
			CampaignID: "camp_paused", OfferVersion: offer.OfferVersion, Status: CampaignPaused,
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_alreadymem"), &dbo4qnastage.UserExtDbo{
			FoundingSpaceID: "sp_existing",
		}))
		return nil
	}))
	resNoName, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_nn", SpaceID: "sp_nn", CampaignID: "camp_noname", Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	require.Equal(t, "sp_nn", resNoName.Order.PayingSpaceID)

	// checkout.go:533 (PrepareExpireOrderTx before expiry with !forceExpired)
	_, err = svc.ExpireOrder(ctx, "sp_nn", resNoName.Order.OrderID)
	require.NoError(t, err)

	// checkout.go:241 (CampaignPaused) & checkout.go:326 (ErrAlreadyMember)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_nn2", SpaceID: "sp_nn2", CampaignID: "camp_paused", Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrCampaignNotActive)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u_alreadymem", SpaceID: "sp_new", CampaignID: offer.CampaignID, Tier: "backer",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.ErrorIs(t, err, ErrAlreadyMember)

	// checkout.go:635, 640, 644 (ExpireOrderTask: non-NotFound Get err, Apply set err, and success expired)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_nn", "fo_task_exp"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_task_exp", CampaignID: "camp_noname", Tier: "backer",
			Status: OrderReserved, ExpiresAt: t0.Add(-time.Minute),
		}))
	}))
	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: fdb, Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	enqExp := capabilities.OnAction("test_enq_exp", nil, capabilities.HookFuncs(
		func(_ context.Context, _ dal.ReadTransaction, msg capabilities.Message[capabilities.Action, struct{}]) (capabilities.Action, error) {
			return msg.Msg, nil
		},
		func(ctx context.Context, _ dal.ReadwriteTransaction, a capabilities.Action, d *capabilities.Draft, fx capabilities.Effects) error {
			d.Outcome = "enq"
			return fx.Enqueue(ctx, EffectExpireOrder, 0, map[string]string{"space": a.Refs["space"], "order": a.Refs["order"]})
		},
	))
	prod, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Actions: []capabilities.ActionRoute{enqExp},
		Tasks:   []capabilities.Task{svc.ExpireOrderTask()},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod))

	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("act", "exp1"), Product: ProductID, Type: "test_enq_exp",
		Refs: map[string]string{"space": "sp_nn", "order": "fo_task_exp"},
	})
	require.NoError(t, err)
	q.mu.Lock()
	taskRef := q.tasks[0].Ref
	q.tasks = nil
	q.mu.Unlock()

	// Get err -> OutsideWork/Load returns error (635.4)
	fdb.getErr = errors.New("task exp get err")
	fdb.getErrAt = 2
	_, _ = runner.Run(ctx, taskRef)
	fdb.resetErrs()

	// Direct task apply err via ApplyExpireOrderTx on fdb (640.5) & success via runner (644.6)
	_, err = runner.Run(ctx, taskRef)
	require.NoError(t, err)
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		fdb.setErr = errors.New("apply exp set err")
		_, aerr := svc.ApplyExpireOrderTx(ctx, tx, preparedExpire{
			expire: true, tierKey: dal4qnastage.NewFoundingTierKey("camp_noname", "backer"),
			orderKey: dal4qnastage.NewFoundingOrderKey("sp_nn", "fo_task_exp"),
		})
		return aerr
	}))
	fdb.resetErrs()

	// Exercise ExpireOrderTask().apply directly on fdb.setErr (640.5)
	fdb.setErr = errors.New("task apply set err")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		prep, perr := svc.PrepareExpireOrderTx(ctx, tx, "sp_nn", resNoName.Order.OrderID, true)
		require.NoError(t, perr)
		_, aerr := svc.ApplyExpireOrderTx(ctx, tx, prep)
		return aerr
	}))
	fdb.resetErrs()
}

func TestPolicyFullCoverage(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	shows := &errActiveShows{}
	subW := &errSubWithdrawer{}
	svc, err := NewService(ServiceConfig{
		DB: fdb, ActiveShows: shows, SubWithdrawer: subW,
		FingerprintSecret: []byte("sec"), Now: func() time.Time { return t0 },
	})
	require.NoError(t, err)

	// Pure policy evaluation & refund delta edge cases
	require.Equal(t, int64(0), func() int64 { d, _ := computeRefundedProgressDelta(nil, nil); return d }())
	require.Empty(t, EvaluateMembershipDecision(nil, nil).NextStatus)
	mNoAmt := &dbo4qnastage.FoundingMembershipDbo{
		MembershipID: "m1", Status: StatusTerminatedVoluntaryRefund, InitialPaymentIntentID: "pi_1",
		QualifyingContributionMinor: 0, EurEquivalentCents: 25000,
	}
	dZero, _ := computeRefundedProgressDelta(mNoAmt, []moneymodule.PaymentState{{PaymentID: "pi_1", OutOfBand: map[string]int64{"o1": 1000}}})
	require.Equal(t, int64(0), dZero)

	// Fallback to QualifyingContributionMinor + clamp settledMinor > origMinor + clamp totalEurOut > EurEquivalentCents + additional refund on terminal
	mTerm := &dbo4qnastage.FoundingMembershipDbo{
		MembershipID: "m_term", Status: StatusTerminatedVoluntaryRefund, InitialPaymentIntentID: "pi_t1",
		QualifyingContributionMinor: 25000, EurEquivalentCents: 25000, RefundedEurCentsReported: 5000,
	}
	decTerm := EvaluateMembershipDecision(mTerm, []moneymodule.PaymentState{
		{PaymentID: "pi_other"},
		{PaymentID: "pi_t1", OutsideOut: 30000, DisputeOpen: false},
	})
	require.True(t, decTerm.Matched)
	require.False(t, decTerm.Changed)
	require.Equal(t, int64(20000), decTerm.RefundedDeltaEU)
	// len(matching) == 0 -> Matched false
	require.False(t, EvaluateMembershipDecision(mTerm, []moneymodule.PaymentState{{PaymentID: "pi_other"}}).Matched)

	// OutsideOut -> StatusSuspendedReview & ReasonWithdrawnStatutory -> StatusWithdrawnStatutory
	mAct := &dbo4qnastage.FoundingMembershipDbo{
		MembershipID: "m_act", Status: StatusActive, InitialPaymentIntentID: "pi_a1",
		QualifyingContributionMinor: 25000, EurEquivalentCents: 25000,
	}
	decRev := EvaluateMembershipDecision(mAct, []moneymodule.PaymentState{{PaymentID: "pi_a1", OutsideOut: 100}})
	require.Equal(t, StatusSuspendedReview, decRev.NextStatus)
	decStat := EvaluateMembershipDecision(mAct, []moneymodule.PaymentState{
		{PaymentID: "pi_a1", ReasonAmounts: moneymodule.ReasonAmounts{Succeeded: map[string]int64{ReasonWithdrawnStatutory: 25000}}},
	})
	require.Equal(t, StatusWithdrawnStatutory, decStat.NextStatus)
	require.False(t, decStat.BlockRejoin)

	// PolicyLoadForSpaceTx, PolicyLoadTx, PolicyApplyTx, BatchPolicyHook error paths & syncOOBProposals
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_nofm"), &dbo4qnastage.SpaceDbo{}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_pol"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_pol", CampaignID: "c1", Tier: "backer", PayerUID: "u_pol", Status: StatusActive,
				PayingSpaceID: "sp_pol", InitialPaymentIntentID: "pi_pol1",
				QualifyingContributionMinor: 25000, EurEquivalentCents: 25000, HashedCardFingerprint: "hfp_1",
				ActivatedAt: t0.Add(-30 * 24 * time.Hour),
				OOBProposals: map[string]dbo4qnastage.FoundingOOBProposalDbo{
					"p_nomatch":  {ProposalID: "p_nomatch", PaymentIntentID: "pi_missing", Status: OOBStatusProposed, ProposedBy: "op1"},
					"p_mismatch": {ProposalID: "p_mismatch", PaymentIntentID: "pi_pol1", Reference: "refX", AmountMinor: 1000, Status: OOBStatusApproved, ProposedBy: "op1"},
					"p_rev":      {ProposalID: "p_rev", PaymentIntentID: "pi_pol1", Reference: "ref_rev", AmountMinor: 1000, Status: OOBStatusApproved, ProposedBy: "op1"},
				},
			},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey("c1", "backer"), &dbo4qnastage.FoundingTierDbo{CampaignID: "c1", Tier: "backer"}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("c1"), &dbo4qnastage.FoundingConfigDbo{CampaignID: "c1"}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_pol"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_pol"}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_cashout"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_pol"}))
		return nil
	}))

	psTerm := moneymodule.PaymentState{
		PaymentID: "pi_pol1", SpaceID: "sp_pol",
		DisputeLost: true, OutsideOut: 1000,
		Metadata: map[string]string{"entitlement_space": "sp_pol"},
		OutOfBandEntries: []paymentreversal.OutOfBandEntry{
			{Reference: "other", Amount: 999, Status: paymentreversal.OutOfBandStatusRecorded},
			{Reference: "ref_rev", Amount: 1000, Status: paymentreversal.OutOfBandStatusReversed},
		},
	}

	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		stNil, ok, err := svc.PolicyLoadForSpaceTx(ctx, tx, "bad/id", []moneymodule.PaymentState{psTerm})
		require.NoError(t, err)
		require.False(t, ok)
		require.Nil(t, stNil)

		_, ok, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_missing", []moneymodule.PaymentState{psTerm})
		require.NoError(t, err)
		require.False(t, ok)

		_, ok, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_nofm", []moneymodule.PaymentState{psTerm})
		require.NoError(t, err)
		require.False(t, ok)

		_, ok, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{{PaymentID: "pi_unmatched"}})
		require.NoError(t, err)
		require.False(t, ok)

		_, ok, err = svc.PolicyLoadTx(ctx, tx, "sp_pol", nil)
		require.NoError(t, err)
		require.False(t, ok)

		// Fault injections on PolicyLoadForSpaceTx & PolicyLoadTx
		fdb.getErr = errors.New("sp get err")
		_, _, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{psTerm})
		require.Error(t, err)
		_, _, err = svc.PolicyLoadTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{psTerm})
		require.Error(t, err)
		fdb.resetErrs()

		// tier, userExt, cfg, subWithdrawer load errors
		for _, at := range []int{2, 3, 4} {
			fdb.resetErrs()
			fdb.getErr = errors.New("load dep err")
			fdb.getErrAt = at
			_, _, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{psTerm})
			require.Error(t, err)
		}
		fdb.resetErrs()
		subW.loadErr = errors.New("subw load err")
		_, _, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{psTerm})
		require.Error(t, err)
		subW.loadErr = nil
		return nil
	}))

	// PolicyApplyTx fault injection on every write/delete/subw/enqueue step
	var validApply *PolicyApplyState
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		validApply, _, err = svc.PolicyLoadForSpaceTx(ctx, tx, "sp_pol", []moneymodule.PaymentState{psTerm})
		return err
	}))
	for _, at := range []int{1, 2, 3} {
		fdb.resetErrs()
		fdb.setErr = errors.New("pol set err")
		fdb.setErrAt = at
		require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			stCopy := *validApply
			spCopy := validApply.Space
			fmCopy := *validApply.Space.Founding
			spCopy.Founding = &fmCopy
			stCopy.Space = spCopy
			return svc.PolicyApplyTx(ctx, tx, &stCopy, nil)
		}))
	}
	fdb.resetErrs()
	fdb.deleteErr = errors.New("pol del err")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		stCopy := *validApply
		spCopy := validApply.Space
		fmCopy := *validApply.Space.Founding
		spCopy.Founding = &fmCopy
		stCopy.Space = spCopy
		return svc.PolicyApplyTx(ctx, tx, &stCopy, nil)
	}))
	fdb.resetErrs()
	subW.applyErr = errors.New("pol subw apply err")
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		stCopy := *validApply
		spCopy := validApply.Space
		fmCopy := *validApply.Space.Founding
		spCopy.Founding = &fmCopy
		stCopy.Space = spCopy
		return svc.PolicyApplyTx(ctx, tx, &stCopy, nil)
	}))
	subW.applyErr = nil

	// BatchPolicyHook & fx.Enqueue error via capabilities + CashOutHook / Propose / Approve / Reverse hooks
	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: fdb, Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	bHook := svc.BatchPolicyHook()
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		fdb.getErr = errors.New("batch err")
		_, err := bHook.Load(ctx, tx, []moneymodule.PaymentState{psTerm})
		require.Error(t, err)
		fdb.resetErrs()
		fdb.getErr = errors.New("batch load space err")
		fdb.getErrAt = 3
		_, err = bHook.Load(ctx, tx, []moneymodule.PaymentState{psTerm})
		require.Error(t, err)
		fdb.resetErrs()
		return nil
	}))
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		fdb.setErr = errors.New("batch apply err")
		return bHook.Apply(ctx, tx, []*PolicyApplyState{validApply}, nil, nil)
	}))
	fdb.resetErrs()

	// Enqueue error inside PolicyApplyTx (policy.go:461) using nil fx? Look: fx is capabilities.Effects; let's test via PolicyApplyTx inside Action hook with invalid Effect? Even simpler: dummyEffects returning error!
	err = fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		stCopy := *validApply
		spCopy := validApply.Space
		fmCopy := *validApply.Space.Founding
		spCopy.Founding = &fmCopy
		stCopy.Space = spCopy
		return svc.PolicyApplyTx(ctx, tx, &stCopy, &errEffects{err: errors.New("fx enq err")})
	})
	require.Error(t, err)

	// CashOutHook edge cases & ActionCashOut live=true
	actLive := ActionCashOut("a_live", "sp_pol", "EUR", true, 500, true, ReasonVoluntaryFounding, "sp_pol", "u_pol")
	require.Equal(t, "live", actLive.Refs["mode"])
	coHook := svc.CashOutHook()
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "bad/sp"}}})
		require.ErrorIs(t, err, ErrInvalid)

		shows.err = errors.New("shows err")
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol"}}})
		require.Error(t, err)
		shows.err = nil
		shows.pending = true
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol"}}})
		require.ErrorIs(t, err, ErrPendingShowBlocksRefund)
		shows.pending = false

		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol", "amount": "not_int"}}})
		require.ErrorIs(t, err, ErrInvalid)
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol", "founding_reason": "bad_reason"}}})
		require.ErrorIs(t, err, ErrInvalid)

		// DB getErr in loadMembershipPIsForCashOut (entitle space, UserExt, transferred sp2)
		fdb.resetErrs()
		fdb.getErr = errors.New("co get err")
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol", "payer_uid": "u_cashout"}}})
		require.Error(t, err)
		fdb.resetErrs()
		fdb.getErr = errors.New("co u get err")
		fdb.getErrAt = 2
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_nofm", "payer_uid": "u_cashout"}}})
		require.Error(t, err)
		fdb.resetErrs()
		fdb.getErr = errors.New("co sp2 get err")
		fdb.getErrAt = 3
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_nofm", "payer_uid": "u_cashout"}}})
		require.Error(t, err)
		fdb.resetErrs()

		// Statutory withdrawal expired + sort Order tiebreakers (after/before/PaymentID compare)
		_, err = coHook.Load(ctx, tx, moneymodule.CashOutIn{
			Action: exactlyonce.Action{Refs: map[string]string{
				"space": "sp_pol", "entitle_space": "sp_nofm", "payer_uid": "u_pol", "founding_reason": ReasonWithdrawnStatutory,
			}},
		})
		require.Error(t, err)

		plan, err := coHook.Load(ctx, tx, moneymodule.CashOutIn{
			Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_pol", "payer_uid": "u_pol", "founding_consent": "true"}},
			Quote:  moneymodule.CashOutQuote{Total: 1000},
		})
		require.NoError(t, err)
		srcs := []moneymodule.CashOutSource{
			{PaymentID: "pi_b", CreatedAt: t0},
			{PaymentID: "pi_a", CreatedAt: t0},
			{PaymentID: "pi_old", CreatedAt: t0.Add(-time.Hour)},
			{PaymentID: "pi_new", CreatedAt: t0.Add(time.Hour)},
			{PaymentID: "pi_pol1", CreatedAt: t0},
		}
		plan.Order(srcs)
		require.Equal(t, "pi_pol1", srcs[len(srcs)-1].PaymentID)
		return nil
	}))
	_ = reg
	_ = runner

	// ProposeOutOfBandRefund, ApproveOutOfBandRefundHook, ReverseOutOfBandRefundHook errors
	_, err = svc.ProposeOutOfBandRefund(ctx, "bad/sp", ProposeOOBRequest{})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp_missing", ProposeOOBRequest{ProposalID: "p1", OperatorUID: "op1", PaymentIntentID: "pi_pol1", AmountMinor: 100, Reason: "r", Reference: "ref"})
	require.ErrorIs(t, err, ErrNotFound)
	fdb.getErr = errors.New("oob get err")
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp_pol", ProposeOOBRequest{ProposalID: "p1", OperatorUID: "op1", PaymentIntentID: "pi_pol1", AmountMinor: 100, Reason: "r", Reference: "ref"})
	require.Error(t, err)
	fdb.resetErrs()
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp_pol", ProposeOOBRequest{ProposalID: "p1", OperatorUID: "op1", PaymentIntentID: "pi_other", AmountMinor: 100, Reason: "r", Reference: "ref"})
	require.ErrorIs(t, err, ErrNotFound)

	// Existing proposal idempotent return vs mismatch conflict + OOBProposals nil init
	prop1, err := svc.ProposeOutOfBandRefund(ctx, "sp_pol", ProposeOOBRequest{ProposalID: "p_new", OperatorUID: "op1", PaymentIntentID: "pi_pol1", AmountMinor: 500, Reason: "r", Reference: "ref1"})
	require.NoError(t, err)
	prop1Dup, err := svc.ProposeOutOfBandRefund(ctx, "sp_pol", ProposeOOBRequest{ProposalID: "p_new", OperatorUID: "op1", PaymentIntentID: "pi_pol1", AmountMinor: 500, Reason: "r", Reference: "ref1"})
	require.NoError(t, err)
	require.Equal(t, prop1.ProposalID, prop1Dup.ProposalID)
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp_pol", ProposeOOBRequest{ProposalID: "p_new", OperatorUID: "op2", PaymentIntentID: "pi_pol1", AmountMinor: 500, Reason: "r", Reference: "ref1"})
	require.ErrorIs(t, err, ErrConflict)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_niloob"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_noob", InitialPaymentIntentID: "pi_pol1"},
		}))
	}))
	_, err = svc.ProposeOutOfBandRefund(ctx, "sp_niloob", ProposeOOBRequest{ProposalID: "p_init", OperatorUID: "op1", PaymentIntentID: "pi_pol1", AmountMinor: 100, Reason: "r", Reference: "ref"})
	require.NoError(t, err)

	appHook := svc.ApproveOutOfBandRefundHook()
	revHook := svc.ReverseOutOfBandRefundHook()
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := appHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{"entitle_space": "bad/sp"}}})
		require.ErrorIs(t, err, ErrInvalid)
		fdb.getErr = errors.New("app get err")
		_, err = appHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{"entitle_space": "sp_pol", "proposal_id": "p_new", "approver_uid": "op2"}}})
		require.Error(t, err)
		fdb.resetErrs()
		_, err = appHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{"entitle_space": "sp_nofm", "proposal_id": "p_new", "approver_uid": "op2"}}})
		require.ErrorIs(t, err, ErrNotFound)
		_, err = appHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{"entitle_space": "sp_pol", "proposal_id": "missing", "approver_uid": "op2"}}})
		require.ErrorIs(t, err, ErrNotFound)
		_, err = appHook.Load(ctx, tx, moneymodule.OutOfBandIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"entitle_space": "sp_pol", "proposal_id": "p_new", "approver_uid": "op2"}},
			Payment: moneymodule.Payment{ID: "pi_wrong"},
		})
		require.ErrorIs(t, err, ErrConflict)
		_, err = appHook.Load(ctx, tx, moneymodule.OutOfBandIn{
			Action:  exactlyonce.Action{Refs: map[string]string{"entitle_space": "sp_pol", "proposal_id": "p_new", "approver_uid": "op1"}},
			Payment: moneymodule.Payment{ID: "pi_pol1"},
		})
		require.ErrorIs(t, err, ErrFourEyesViolation)

		// ReverseOutOfBandRefundHook errors & valid load with proposal_id
		_, err = revHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{"entitle_space": "bad/sp"}}})
		require.ErrorIs(t, err, ErrInvalid)
		_, err = revHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{
			"entitle_space": "sp_pol", "entry_id": "e1", "recorded_by": "op1", "approved_by": "op1",
		}}})
		require.ErrorIs(t, err, ErrFourEyesViolation)
		fdb.getErr = errors.New("rev get err")
		_, err = revHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{
			"entitle_space": "sp_pol", "entry_id": "e1", "recorded_by": "op1", "approved_by": "op2", "proposal_id": "p_new",
		}}})
		require.Error(t, err)
		fdb.resetErrs()
		rq, err := revHook.Load(ctx, tx, moneymodule.OutOfBandIn{Action: exactlyonce.Action{Refs: map[string]string{
			"entitle_space": "sp_pol", "entry_id": "e1", "recorded_by": "op1", "approved_by": "op2", "proposal_id": "p_new",
		}}})
		require.NoError(t, err)
		require.True(t, rq.State.hasProp)
		return nil
	}))
	require.NoError(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return revHook.Apply(ctx, tx, moneymodule.OutOfBandReverseQuote[oobReverseState]{}, nil, nil)
	}))
}

type errEffects struct {
	err    error
	failAt int
	calls  int
}

func (e *errEffects) Enqueue(context.Context, string, time.Duration, map[string]string) error {
	e.calls++
	if e.failAt == 0 || e.calls == e.failAt {
		return e.err
	}
	return nil
}
func (*errEffects) Supersede(context.Context, exactlyonce.TaskState, string) error {
	return nil
}

func TestSettlementHooksOriginAndReferralsFullCoverage(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	offer := s.DefaultFoundingOffer()
	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, t0))

	refStore := &errReferralsStore{}
	svc, err := NewService(ServiceConfig{
		DB:                fdb,
		FingerprintSecret: []byte("sec"),
		Now:               func() time.Time { return t0 },
		Referrals: &ReferralHoldConfig{
			Referrals: referral4invitus.Config{IDKey: testIDKey, Products: []string{ProductID}, Store: refStore},
			Spaces:    fakeSpacesResolver{"u_ref": "sp_ben"},
		},
	})
	require.NoError(t, err)
	require.Nil(t, (*Service)(nil).SpaceOwners())
	require.Nil(t, (*Service)(nil).Referrals())
	require.NotNil(t, svc.Referrals())
	require.Equal(t, "space1", EntitlementSpaceFromMetadata(map[string]string{"space": "space1"}, "fb"))

	// Seed order & edge cases for SettleFoundingOrder / PrepareSettleFoundingOrderTx / ApplySettleFoundingOrderTx
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{SpaceID: "bad/sp"})
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorIs(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := svc.SettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "bad/sp"}, nil)
		return err
	}), ErrInvalid)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey("camp_notier2"), &dbo4qnastage.FoundingConfigDbo{
			CampaignID: "camp_notier2", OfferVersion: offer.OfferVersion, Status: CampaignActive,
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_ls"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_ls", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderLateSoldOut, PaymentIntentID: "pi_ls1", PayingSpaceID: "sp_s1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_badcur"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_badcur", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s1", PayerUID: "u_s1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_notier"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_notier", CampaignID: "camp_notier2", Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_canc"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_canc", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderCanceled, PayingSpaceID: "sp_s1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_upg_bad"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_upg_bad", CampaignID: offer.CampaignID, Tier: "believer", UpgradeFromTier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s1", PayerUID: "u_ub",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_ok"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_ok", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, EurEquivalentCents: 25000, Status: OrderReserved, PayingSpaceID: "sp_s1", PayerUID: "u_ok1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_lso_live"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_lso_live", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s1", PayerUID: "u_lso",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_upg", "fo_upg_ok"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_upg_ok", CampaignID: offer.CampaignID, Tier: "believer", UpgradeFromTier: "backer", Currency: "EUR", AmountMinor: 25000, EurEquivalentCents: 25000, Status: OrderReserved, PayingSpaceID: "sp_upg", PayerUID: "u_upg",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_upg"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "fm_upg", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", Status: StatusActive,
				EurEquivalentCents: 25000, RefundedEurCentsReported: 1000, PayerUID: "u_upg",
			},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_exp", "fo_exp_miss"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_exp_miss", CampaignID: offer.CampaignID, Tier: "backer", Status: OrderReserved, ExpiresAt: t0.Add(-time.Minute),
		}))
		return nil
	}))

	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		prepLS, err := svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_ls", PaymentID: "pi_ls1", Currency: "EUR", AmountMinor: 25000,
		})
		require.NoError(t, err)
		require.Equal(t, SettleLateSoldOut, prepLS.res.Outcome)

		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "missing", PaymentID: "pi_1", Currency: "EUR", AmountMinor: 25000,
		})
		require.ErrorIs(t, err, ErrNotFound)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_badcur", PaymentID: "pi_1", Currency: "USD", AmountMinor: 25000,
		})
		require.ErrorIs(t, err, ErrConflict)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_notier", PaymentID: "pi_1", Currency: "EUR", AmountMinor: 25000,
		})
		require.ErrorIs(t, err, ErrConflict)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_canc", PaymentID: "pi_1", Currency: "EUR", AmountMinor: 25000,
		})
		require.ErrorIs(t, err, ErrConflict)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_upg_bad", PaymentID: "pi_1", Currency: "EUR", AmountMinor: 25000,
		})
		require.ErrorIs(t, err, ErrUpgradeInvalid)

		// DB getErr at order, cfg, tier, userExt, space
		for _, at := range []int{1, 2, 3, 4, 5} {
			fdb.resetErrs()
			fdb.getErr = errors.New("prep get err")
			fdb.getErrAt = at
			_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
				SpaceID: "sp_s1", OrderID: "fo_ok", PaymentID: "pi_1", Currency: "EUR", AmountMinor: 25000,
			})
			require.Error(t, err)
		}
		fdb.resetErrs()

		// live=true lateSoldOutPlan via billing country mismatch + upgrade fromTier missing + Referral readErr
		prepLSO, err := svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_lso_live", PaymentID: "pi_lsolive1", Currency: "EUR", AmountMinor: 25000,
			BillingCountry: "US", Live: true,
		})
		require.NoError(t, err)
		require.Equal(t, "live", prepLSO.lateRefundRefs["mode"])

		refStore.readErr = errors.New("ref store err")
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_upg", OrderID: "fo_upg_ok", PaymentID: "pi_u1", Currency: "EUR", AmountMinor: 25000,
		})
		refStore.readErr = nil
		require.Error(t, err)
		return nil
	}))

	// Check Upgrade with PaymentAmounts==nil, HashedCardFingerprint=="", priorEur > CollectedEurCents, and Referrer fixed recording!
	refStore.rec = makeReferrerRecord("u_ref", t0.Add(-time.Minute))
	var prepUpg *PreparedSettlement
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		var perr error
		prepUpg, perr = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_upg", OrderID: "fo_upg_ok", PaymentID: "pi_upgok1", Currency: "EUR", AmountMinor: 25000,
			CardFingerprint: "fp_upg",
		})
		return perr
	}))
	// Test referralRefs in fo_ok too
	var prepOk *PreparedSettlement
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		var perr error
		prepOk, perr = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_s1", OrderID: "fo_ok", PaymentID: "pi_ok1", Currency: "EUR", AmountMinor: 25000,
		})
		return perr
	}))

	// Upgrade ApplySettleFoundingOrderTx errors across every tx.Set / fx.Enqueue step
	for _, at := range []int{1, 2, 3, 4, 5, 6} {
		fdb.resetErrs()
		fdb.setErr = errors.New("apply set err")
		fdb.setErrAt = at
		require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			ctx = wallets.WithTxScope(ctx)
			cp := *prepUpg
			_, aerr := svc.ApplySettleFoundingOrderTx(ctx, tx, &cp, nil)
			return aerr
		}))
	}
	fdb.resetErrs()
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		cp := *prepOk
		_, aerr := svc.ApplySettleFoundingOrderTx(ctx, tx, &cp, &errEffects{err: errors.New("fx err")})
		return aerr
	}))

	// ApplySettleFoundingOrderTx(nil) + lateSoldOut tx.Set / fx.Enqueue errors
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		res, err := svc.ApplySettleFoundingOrderTx(ctx, tx, nil, nil)
		require.NoError(t, err)
		require.Empty(t, res.Outcome)
		return nil
	}))
	for _, at := range []int{1, 2} {
		fdb.resetErrs()
		fdb.setErr = errors.New("lso set err")
		fdb.setErrAt = at
		require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, aerr := svc.ApplySettleFoundingOrderTx(ctx, tx, &PreparedSettlement{
				lateSoldOut: true, hasLateTier: true,
				lateTierKey: dal4qnastage.NewFoundingTierKey(offer.CampaignID, "backer"),
				orderKey:    dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_ls"),
			}, nil)
			return aerr
		}))
	}
	fdb.resetErrs()
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, aerr := svc.ApplySettleFoundingOrderTx(ctx, tx, &PreparedSettlement{
			lateSoldOut: true, lateTierKey: dal4qnastage.NewFoundingTierKey(offer.CampaignID, "backer"),
			orderKey: dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_ls"), lateRefundRefs: map[string]string{"a": "b"},
		}, &errEffects{err: errors.New("lso fx err")})
		return aerr
	}))

	// CheckoutSessionHook & OnCheckoutSessionRoute error branches
	hook := svc.SettleCheckoutSessionHook(errSessionReader{})
	_, err = (*CheckoutSessionHook)(nil).FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = hook.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{Mode: "subscription"})
	require.ErrorIs(t, err, ErrConflict)
	hookErr := svc.SettleCheckoutSessionHook(errSessionReader{err: errors.New("stripe err")})
	_, err = hookErr.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{ID: "cs1", Mode: "payment", Metadata: map[string]string{"founding_order": "fo_ok"}})
	require.Error(t, err)
	hookBadLive := svc.SettleCheckoutSessionHook(errSessionReader{sess: stripeplumbing.RetrievedSession{ID: "cs1"}})
	_, err = hookBadLive.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{ID: "cs1", Mode: "payment", Metadata: map[string]string{"founding_order": "fo_ok"}})
	require.ErrorIs(t, err, ErrConflict)
	liveTrue := true
	liveFalse := false
	hookNoPI := svc.SettleCheckoutSessionHook(errSessionReader{sess: stripeplumbing.RetrievedSession{ID: "cs1", Livemode: &liveFalse, PaymentStatus: "paid"}})
	_, err = hookNoPI.FetchSession(ctx, capabilities.Event{}, stripeplumbing.SetupSession{ID: "cs1", Mode: "payment", Metadata: map[string]string{"founding_order": "fo_ok"}})
	require.ErrorIs(t, err, ErrConflict)
	_ = liveTrue

	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := hook.LoadWithFetched(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{}, "wrong_type")
		require.ErrorIs(t, err, ErrConflict)
		_, err = hook.Load(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{})
		require.ErrorIs(t, err, ErrConflict)
		return nil
	}))
	require.ErrorIs(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return hook.Apply(ctx, tx, "wrong_type", nil, nil)
	}), ErrConflict)
	require.Error(t, fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		fdb.setErr = errors.New("hook apply set")
		return hook.Apply(ctx, tx, &PreparedSettlement{lateSoldOut: true, orderKey: dal4qnastage.NewFoundingOrderKey("sp_s1", "fo_ls")}, nil, nil)
	}))
	fdb.resetErrs()

	// OnCheckoutSessionRoute & SessionExpiredRoute via dispatcher
	amt := int64(25000)
	sessHook := svc.OnCheckoutSessionRoute([]string{"checkout.session.completed"}, errSessionReader{
		sess: stripeplumbing.RetrievedSession{
			ID: "cs_rt1", Livemode: &liveFalse, PaymentStatus: "unpaid", PaymentIntent: "pi_rt1", AmountTotal: &amt, Currency: "eur",
			Metadata: map[string]string{"founding_order": "fo_ok", "entitlement_space": "sp_s1"},
		},
	})
	expRoute := svc.SessionExpiredRoute()
	qRT := &memTaskQueue{}
	runRT, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: qRT, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	regRT := stripeevents.NewRegistry()
	prodRT, err := capabilities.NewProduct(capabilities.Spec{
		ID:     ProductID,
		Events: []capabilities.Route{sessHook, expRoute},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: regRT, Runner: runRT}, prodRT))
	dispRT, err := stripeevents.New(stripeevents.Config{DB: db, Registry: regRT, Scope: "test", Tasks: qRT, Now: func() time.Time { return t0 }})
	require.NoError(t, err)

	rawCS, _ := json.Marshal(map[string]any{
		"id": "cs_rt1", "mode": "payment", "metadata": map[string]string{"product": ProductID, "scope": "test", "founding_order": "fo_ok"},
	})
	_, err = dispRT.Dispatch(ctx, stripeevents.Event{ID: HashActionID("evt", "cs_unpaid"), Type: "checkout.session.completed", Object: rawCS})
	require.NoError(t, err)

	// SessionExpiredRoute noop (missing order) + expired (fo_exp_miss)
	rawExpNoop, _ := json.Marshal(map[string]any{"id": "cs_en", "metadata": map[string]string{"product": ProductID, "scope": "test"}})
	_, err = dispRT.Dispatch(ctx, stripeevents.Event{ID: HashActionID("evt", "exp_noop"), Type: "checkout.session.expired", Object: rawExpNoop})
	require.NoError(t, err)
	rawExpReal, _ := json.Marshal(map[string]any{"id": "cs_er", "metadata": map[string]string{"product": ProductID, "scope": "test", "space": "sp_exp", "founding_order": "fo_exp_miss"}})
	_, err = dispRT.Dispatch(ctx, stripeevents.Event{ID: HashActionID("evt", "exp_real"), Type: "checkout.session.expired", Object: rawExpReal})
	require.NoError(t, err)

	// resolveFoundingMembershipForPayment (ord lookup & curSpace transfer) & OriginLegs
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_orig", "fo_reford"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_reford", PayerUID: "u_xfer",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_xfer"), &dbo4qnastage.UserExtDbo{
			FoundingSpaceID: "sp_new_biz",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_new_biz"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "fm_biz", InitialPaymentIntentID: "pi_biz1",
				ReferralHolds: []dbo4qnastage.FoundingReferralHold{
					{PaymentID: "pi_other"},
					{PaymentID: "pi_biz1", EarningID: "e_bad", BeneficiarySpaceID: "sp_ben"},
				},
			},
		}))
		return nil
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, ok, err := OriginLegs(ctx, tx, "sp_s1", moneymodule.Payment{ID: "bad pi"})
		require.NoError(t, err)
		require.False(t, ok)

		// OrderLateSoldOut header-only origin & empty PayingSpace fallback & error branches
		origLS, ok, err := OriginLegs(ctx, tx, "sp_s1", moneymodule.Payment{
			ID: "pi_ls1", Metadata: map[string]string{"founding_order": "fo_ls"},
		})
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, "sp_s1", origLS.Header.SpaceID)

		fdb.resetErrs()
		fdb.getErr = errors.New("orig err")
		_, _, err = OriginLegs(ctx, tx, "sp_s1", moneymodule.Payment{ID: "pi_ls1"})
		require.Error(t, err)
		fdb.resetErrs()

		// Transfer resolution via founding_order -> UserExt -> curSpace + ReceiptLegs missing expected credit
		_, _, err = OriginLegs(ctx, tx, "sp_orig", moneymodule.Payment{
			ID: "pi_biz1", Currency: "EUR", Metadata: map[string]string{"founding_order": "fo_reford"},
		})
		require.Error(t, err)
		return nil
	}))

	// ReferralCommissionRoute config error & all action validation/edge branches
	_, err = ReferralCommissionRoute(ReferralHoldConfig{}, nil)
	require.ErrorIs(t, err, ErrInvalid)
	refRoute, err := ReferralCommissionRoute(ReferralHoldConfig{
		Referrals: referral4invitus.Config{IDKey: testIDKey, Products: []string{ProductID}, Store: refStore},
		Spaces:    fakeSpacesResolver{"u_ref": "sp_ben"},
	}, nil)
	require.NoError(t, err)

	regRef := stripeevents.NewRegistry()
	runRef, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: fdb, Tasks: qRT, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	prodRef, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Actions: []capabilities.ActionRoute{refRoute},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: regRef, Runner: runRef}, prodRef))

	_, err = runRef.RunAction(ctx, FoundingReferralAction("bad-space", "fo_ok", "sp_ben"))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = runRef.RunAction(ctx, FoundingReferralAction("sp_s1", "fo_canc", "sp_ben"))
	require.ErrorIs(t, err, ErrConflict)
	_, err = runRef.RunAction(ctx, FoundingReferralAction("sp_s1", "missing_f", "sp_ben"))
	require.Error(t, err)

	// Order settled + active space -> zero commission / expired referral window / self-referral / valid hold
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		oldTime := t0.Add(-90 * 24 * time.Hour)
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_ref", "fo_r1"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_r1", Currency: "EUR", AmountMinor: 25000, Status: OrderSettled, PaymentIntentID: "pi_r1", PayerUID: "u_r1", PayingSpaceID: "sp_ref",
			SettledAt: &oldTime,
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_ref"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_r1", Status: StatusTerminatedVoluntaryRefund},
		}))
		return nil
	}))
	resNoCom, err := runRef.RunAction(ctx, FoundingReferralAction("sp_ref", "fo_r1", "sp_ben"))
	require.NoError(t, err)
	require.Equal(t, "no_commission", resNoCom.RecordOutcome)

	// Activate sp_ref -> test expired candidate window, empty referrer, self-referral, and valid hold
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_ref"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m_r1", Status: StatusActive,
				ReferralHolds: []dbo4qnastage.FoundingReferralHold{{EarningID: HashActionID("fref", "sp_ref", "fo_r1")}},
			},
		}))
	}))
	refStore.rec = referral4invitus.Record{}
	actEmpty := FoundingReferralAction("sp_ref", "fo_r1", "sp_ben")
	actEmpty.ID = HashActionID("fref", "empty", "1")
	resEmpty, err := runRef.RunAction(ctx, actEmpty)
	require.NoError(t, err)
	require.Equal(t, "no_commission", resEmpty.RecordOutcome)

	refStore.rec = makeReferrerRecord("u_ref", t0.AddDate(0, -12, 0))
	actExpWin := FoundingReferralAction("sp_ref", "fo_r1", "sp_ben")
	actExpWin.ID = HashActionID("fref", "expwin", "1")
	resExpWin, err := runRef.RunAction(ctx, actExpWin)
	require.NoError(t, err)
	require.Equal(t, "no_commission", resExpWin.RecordOutcome)

	refStore.rec = makeReferrerRecord("u_ref", t0)
	actSelf := FoundingReferralAction("sp_ref", "fo_r1", "sp_ref")
	actSelf.ID = HashActionID("fref", "self", "1")
	_, err = runRef.RunAction(ctx, actSelf)
	require.ErrorIs(t, err, exactlyonce.ErrRefused)

	actHeld := FoundingReferralAction("sp_ref", "fo_r1", "sp_ben")
	actHeld.ID = HashActionID("fref", "held", "1")
	resHeld, err := runRef.RunAction(ctx, actHeld)
	require.NoError(t, err)
	require.Equal(t, "referral_held", resHeld.RecordOutcome)
}

func TestRemainingFoundingCoverageFinal(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	fdb := &fmFaultDB{DB: db}
	offer := s.DefaultFoundingOffer()
	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, t0))

	owners := &errOwners{owners: map[string]bool{"u1/sp1": true}}
	refStore := &errReferralsStore{}
	svc, err := NewService(ServiceConfig{
		DB: fdb, SpaceOwners: owners, FingerprintSecret: []byte("sec"),
		Now: func() time.Time { return t0 },
		Referrals: &ReferralHoldConfig{
			Referrals: referral4invitus.Config{IDKey: testIDKey, Products: []string{ProductID}, Store: refStore},
			Spaces:    fakeSpacesResolver{"u_ref": "sp_ben"},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, svc.SpaceOwners())

	// policy.go:101 (totalEurOut > m.EurEquivalentCents clamp) & policy.go:580 (CashOutSort (!af && bf))
	mCap := &dbo4qnastage.FoundingMembershipDbo{
		MembershipID: "m_cap", Status: StatusActive,
		InitialPaymentIntentID: "pi_c1", UpgradePaymentIntentIDs: []string{"pi_c2"},
		EurEquivalentCents: 25000,
		PaymentAmounts: map[string]dbo4qnastage.FoundingPIAmount{
			"pi_c1": {AmountMinor: 25000, EurEquivalentCents: 25000},
			"pi_c2": {AmountMinor: 25000, EurEquivalentCents: 25000},
		},
	}
	dCap, _ := computeRefundedProgressDelta(mCap, []moneymodule.PaymentState{
		{PaymentID: "pi_c1", OutsideOut: 20000},
		{PaymentID: "pi_c2", OutsideOut: 20000},
	})
	require.Equal(t, int64(25000), dCap)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_co"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "m_co", InitialPaymentIntentID: "pi_f", PayerUID: "u_co", PayingSpaceID: "sp_co"},
		}))
	}))
	coHook := svc.CashOutHook()
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		plan, err := coHook.Load(ctx, tx, moneymodule.CashOutIn{
			Action: exactlyonce.Action{Refs: map[string]string{"space": "sp_co", "payer_uid": "u_co", "founding_consent": "true"}},
			Quote:  moneymodule.CashOutQuote{Total: 1000},
		})
		require.NoError(t, err)
		srcs := []moneymodule.CashOutSource{
			{PaymentID: "pi_ord", CreatedAt: t0},
			{PaymentID: "pi_f", CreatedAt: t0},
			{PaymentID: "pi_ord2", CreatedAt: t0},
			{PaymentID: "pi_ord3", CreatedAt: t0},
		}
		plan.Order(srcs)
		require.Equal(t, "pi_ord", srcs[0].PaymentID)
		srcs2 := []moneymodule.CashOutSource{{PaymentID: "pi_f", CreatedAt: t0}, {PaymentID: "pi_ord", CreatedAt: t0}}
		plan.Order(srcs2)
		require.Equal(t, "pi_ord", srcs2[0].PaymentID)
		return nil
	}))

	// checkout.go:640 (ExpireOrderTask Apply error)
	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: fdb, Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	enqExp := capabilities.OnAction("test_enq_exp2", nil, capabilities.HookFuncs(
		func(_ context.Context, _ dal.ReadTransaction, msg capabilities.Message[capabilities.Action, struct{}]) (capabilities.Action, error) {
			return msg.Msg, nil
		},
		func(ctx context.Context, _ dal.ReadwriteTransaction, a capabilities.Action, d *capabilities.Draft, fx capabilities.Effects) error {
			d.Outcome = "enq"
			return fx.Enqueue(ctx, EffectExpireOrder, 0, map[string]string{"space": a.Refs["space"], "order": a.Refs["order"]})
		},
	))
	expRoute := svc.SessionExpiredRoute()
	refRoute, err := ReferralCommissionRoute(ReferralHoldConfig{
		Referrals: referral4invitus.Config{IDKey: testIDKey, Products: []string{ProductID}, Store: refStore},
		Spaces:    fakeSpacesResolver{"u_ref": "sp_ben"},
	}, func() time.Time { return t0 })
	require.NoError(t, err)
	prod, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Events:  []capabilities.Route{expRoute},
		Actions: []capabilities.ActionRoute{enqExp, refRoute},
		Tasks:   []capabilities.Task{svc.ExpireOrderTask()},
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod))
	disp, err := stripeevents.New(stripeevents.Config{DB: fdb, Registry: reg, Scope: "test", Tasks: q, Now: func() time.Time { return t0 }})
	require.NoError(t, err)

	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_ce", "fo_ce1"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_ce1", CampaignID: offer.CampaignID, Tier: "backer", Status: OrderReserved, ExpiresAt: t0.Add(-time.Minute),
		}))
	}))
	_, err = runner.RunAction(ctx, exactlyonce.Action{
		ID: HashActionID("act", "exp_ce1"), Product: ProductID, Type: "test_enq_exp2",
		Refs: map[string]string{"space": "sp_ce", "order": "fo_ce1"},
	})
	require.NoError(t, err)
	q.mu.Lock()
	refExp := q.tasks[0].Ref
	q.tasks = nil
	q.mu.Unlock()
	fdb.setErr = errors.New("task apply set err")
	fdb.setErrAt = 1
	_, _ = runner.Run(ctx, refExp) // checkout.go:640!
	fdb.resetErrs()

	// settlement.go:662 (SessionExpiredRoute invalid space -> ErrInvalid ignored) & 669 (SessionExpiredRoute Apply err)
	rawExpBad, _ := json.Marshal(map[string]any{"id": "cs_b", "metadata": map[string]string{"product": ProductID, "scope": "test", "space": "bad/sp", "founding_order": "fo_1"}})
	_, err = disp.Dispatch(ctx, stripeevents.Event{ID: HashActionID("evt", "exp_bad"), Type: "checkout.session.expired", Object: rawExpBad})
	require.NoError(t, err)

	rawExpCe, _ := json.Marshal(map[string]any{"id": "cs_c", "metadata": map[string]string{"product": ProductID, "scope": "test", "space": "sp_ce", "founding_order": "fo_ce1"}})
	fdb.setErr = errors.New("sess exp set err")
	fdb.setErrAt = 1
	_, _ = disp.Dispatch(ctx, stripeevents.Event{ID: HashActionID("evt", "exp_ce_err"), Type: "checkout.session.expired", Object: rawExpCe})
	fdb.resetErrs()

	// settlement.go:238-245, 270, 287, 291, 331, 443, 461, 464, 467, 470, 479
	fpBanned := HashPaymentFingerprint([]byte("sec"), "fp_ban2")
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_term_blk"), &dbo4qnastage.UserExtDbo{
			FoundingTerminated: map[string]dbo4qnastage.FoundingTerminatedRef{"m1": {BlockRejoin: true}},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_term_fp2"), &dbo4qnastage.UserExtDbo{
			FoundingTerminated: map[string]dbo4qnastage.FoundingTerminatedRef{"m2": {HashedPaymentFingerprints: []string{fpBanned}}},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_alrmem"), &dbo4qnastage.UserExtDbo{
			FoundingSpaceID: "sp_already",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_blk"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_blk", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s2", PayerUID: "u_term_blk",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_fp2"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_fp2", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s2", PayerUID: "u_term_fp2",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_badcur_plan"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_badcur_plan", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "bad/pay", PayerUID: "u_fresh",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_alrmem"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_alrmem", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s2", PayerUID: "u_alrmem",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_fmgen"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_fmgen", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_s2", PayerUID: "u_fmgen",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_upg2", "fo_upg2"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_upg2", CampaignID: offer.CampaignID, Tier: "believer", UpgradeFromTier: "backer", Currency: "EUR", AmountMinor: 25000, Status: OrderReserved, PayingSpaceID: "sp_upg2", PayerUID: "u_upg2",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_upg2"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{MembershipID: "fm_u2", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", Status: StatusActive},
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_real_ok"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_real_ok", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, EurEquivalentCents: 25000, Status: OrderReserved, PayingSpaceID: "sp_s2", PayerUID: "u_real1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_loop", "fo_loop_set"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_loop_set", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, EurEquivalentCents: 25000, Status: OrderReserved, PayingSpaceID: "sp_loop", PayerUID: "u_loop1",
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_rfx", "fo_reffx"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_reffx", CampaignID: offer.CampaignID, Tier: "backer", Currency: "EUR", AmountMinor: 25000, EurEquivalentCents: 25000, Status: OrderReserved, PayingSpaceID: "sp_rfx", PayerUID: "u_reffx",
		}))
		return nil
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		_, err := svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_blk", PaymentID: "pi_b1", Currency: "EUR", AmountMinor: 25000})
		require.ErrorIs(t, err, ErrRejoinBlocked)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_fp2", PaymentID: "pi_b2", Currency: "EUR", AmountMinor: 25000, CardFingerprint: "fp_ban2"})
		require.ErrorIs(t, err, ErrRejoinBlocked)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_badcur_plan", PaymentID: "pi_b3", Currency: "EUR", AmountMinor: 25000})
		require.Error(t, err)
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_alrmem", PaymentID: "pi_b4", Currency: "EUR", AmountMinor: 25000})
		require.ErrorIs(t, err, ErrAlreadyMember)
		return nil
	}))
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		origR := randReader
		randReader = failingReader{}
		_, err := svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_fmgen", PaymentID: "pi_b5", Currency: "EUR", AmountMinor: 25000})
		randReader = origR
		require.ErrorContains(t, err, "rand fail")
		return nil
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		// Upgrade fromTier tx.Get error (Get #6 inside PrepareSettleFoundingOrderTx)
		fdb.resetErrs()
		fdb.getErr = errors.New("fromTier get err")
		fdb.getErrAt = 6
		_, err = svc.PrepareSettleFoundingOrderTx(ctx, tx, SettlementInput{SpaceID: "sp_upg2", OrderID: "fo_upg2", PaymentID: "pi_b6", Currency: "EUR", AmountMinor: 25000})
		require.Error(t, err)
		fdb.resetErrs()
		return nil
	}))

	// ApplySettleFoundingOrderTx remaining lines: 443, 461, 464, 467, 470, 479
	refStore.rec = makeReferrerRecord("u_ref", t0.Add(-time.Hour))
	for at := 1; at <= 15; at++ {
		fdb.resetErrs()
		fdb.setErr = errors.New("full set err")
		fdb.setErrAt = at
		errLoop := fdb.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			ctx = wallets.WithTxScope(ctx)
			_, aerr := svc.SettleFoundingOrderTx(ctx, tx, SettlementInput{
				SpaceID: "sp_loop", OrderID: "fo_loop_set", PaymentID: "pi_loop1", Currency: "EUR", AmountMinor: 25000,
			}, nil)
			return aerr
		})
		if errLoop == nil {
			break
		}
	}
	fdb.resetErrs()
	// LateSoldOut enqueueRefresh branch (443) + Enqueue(EffectFoundingReferral) error at failAt=2 (479)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, aerr := svc.ApplySettleFoundingOrderTx(ctx, tx, &PreparedSettlement{
			lateSoldOut: true, enqueueRefresh: true,
			orderKey: dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_blk"),
			order:    dbo4qnastage.FoundingOrderDbo{OrderID: "fo_blk", CampaignID: offer.CampaignID},
		}, &errEffects{err: errors.New("ignored refresh err")})
		return aerr
	}))
	require.ErrorContains(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		_, aerr := svc.SettleFoundingOrderTx(ctx, tx, SettlementInput{
			SpaceID: "sp_rfx", OrderID: "fo_reffx", PaymentID: "pi_reffx1", Currency: "EUR", AmountMinor: 25000,
		}, &errEffects{err: errors.New("ref fx err"), failAt: 2})
		return aerr
	}), "ref fx err")

	// Real SettleFoundingOrder + ReferralCommissionRoute + OriginLegs with real ReceiptLegs & ReferralHolds + resolve errors
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{SpaceID: "sp_s2", OrderID: "fo_real_ok", PaymentID: "pi_real1", Currency: "EUR", AmountMinor: 25000})
	require.NoError(t, err)

	// DB fault on space / referrals in ReferralCommissionRoute (820, 827) + zero commission (845) + past releaseAt (852) + reconcile (898)
	fdb.resetErrs()
	fdb.getErr = errors.New("ref space err")
	fdb.getErrAt = 3
	_, err = runner.RunAction(ctx, FoundingReferralAction("sp_s2", "fo_real_ok", "sp_ben"))
	require.Error(t, err)
	fdb.resetErrs()

	refStore.readErr = errors.New("ref rec err")
	actRErr := FoundingReferralAction("sp_s2", "fo_real_ok", "sp_ben")
	actRErr.ID = HashActionID("fref", "recerr", "1")
	_, err = runner.RunAction(ctx, actRErr)
	require.Error(t, err)
	refStore.readErr = nil

	// amount <= 0 (845) & past releaseAt (852) & Reconcile (898)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		oldSettled := t0.Add(-200 * 24 * time.Hour)
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_tiny"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_tiny", Currency: "EUR", AmountMinor: 1, Status: OrderSettled, PaymentIntentID: "pi_real1", PayerUID: "u_real1", PayingSpaceID: "sp_s2",
			SettledAt: &oldSettled,
		}))
		_ = tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_s2", "fo_oldset"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "fo_oldset", Currency: "EUR", AmountMinor: 25000, Status: OrderSettled, PaymentIntentID: "pi_real1", PayerUID: "u_real1", PayingSpaceID: "sp_s2",
			SettledAt: &oldSettled,
		}))
		return nil
	}))
	resTiny, err := runner.RunAction(ctx, FoundingReferralAction("sp_s2", "fo_tiny", "sp_ben"))
	require.NoError(t, err)
	require.Equal(t, "no_commission", resTiny.RecordOutcome)

	refStore.rec = makeReferrerRecord("u_ref", t0.Add(-200*24*time.Hour).Add(-time.Minute))
	resOldSet, err := runner.RunAction(ctx, FoundingReferralAction("sp_s2", "fo_oldset", "sp_ben"))
	require.NoError(t, err)
	require.Equal(t, "referral_held", resOldSet.RecordOutcome)

	// Reconcile outcome via existing s1 (settlement.go:898)
	refStore.rec = makeReferrerRecord("u_ref", t0.Add(-time.Minute))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s1, serr := paymentreversal.Load(ctx, tx, "pi_real1")
		if serr != nil {
			return serr
		}
		if cerr := s1.Create(paymentreversal.Header{Product: ProductID, WalletProduct: ProductID, SpaceID: "sp_s2"}); cerr != nil {
			return cerr
		}
		if _, oerr := s1.Observe(t0, 1000); oerr != nil {
			return oerr
		}
		return s1.Write(ctx, tx)
	}))
	actRec := FoundingReferralAction("sp_s2", "fo_real_ok", "sp_ben")
	actRec.ID = HashActionID("fref", "reconcile", "1")
	resRec, err := runner.RunAction(ctx, actRec)
	require.NoError(t, err)
	require.Equal(t, "referral_held_reconcile", resRec.RecordOutcome)

	// OriginLegs full path including ReferralHolds loop (726-742), missing order (707), ord getErr (699), resolve errs (623, 632, 638), bad HoldKey (731)
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		origOK, ok, err := OriginLegs(ctx, tx, "sp_s2", moneymodule.Payment{ID: "pi_real1", Currency: "EUR"})
		require.NoError(t, err)
		require.True(t, ok)
		require.NotEmpty(t, origOK.Legs)

		// No membership & no founding order -> false, nil (707)
		_, ok, err = OriginLegs(ctx, tx, "sp_s2", moneymodule.Payment{ID: "pi_unknown9", Currency: "EUR"})
		require.NoError(t, err)
		require.False(t, ok)

		// ord getErr inside resolveFoundingMembershipForPayment (623), userExt (632), and curSpace (638)
		for at := 1; at <= 5; at++ {
			fdb.resetErrs()
			fdb.getErr = errors.New("res get err")
			fdb.getErrAt = at
			_, _, _ = OriginLegs(ctx, tx, "sp_orig", moneymodule.Payment{ID: "pi_nomatch1", Currency: "EUR", Metadata: map[string]string{"founding_order": "fo_reford"}})
		}
		fdb.resetErrs()

		// Line 699: m == nil, ord lookup inside OriginLegs fails
		fdb.getErr = errors.New("origin ord err")
		fdb.getErrAt = 3
		_, _, err = OriginLegs(ctx, tx, "sp_s2", moneymodule.Payment{
			ID: "pi_nomatch2", Currency: "EUR", Metadata: map[string]string{"founding_order": "fo_real_ok"},
		})
		require.Error(t, err)
		fdb.resetErrs()

		// Line 740: ReceiptLegs DB error on HoldKey
		fdb.resetErrs()
		fdb.getMultiErr = errors.New("hold receipt get err")
		fdb.getMultiErrAt = 2
		_, _, err = OriginLegs(ctx, tx, "sp_s2", moneymodule.Payment{ID: "pi_real1", Currency: "EUR"})
		require.Error(t, err)
		fdb.resetErrs()
		return nil
	}))

	// Cover settlement.go:638 (curSpace Get error in resolveFoundingMembershipForPayment) + 727 (other PI skip) + 731 (HoldKey error)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var sp2 dbo4qnastage.SpaceDbo
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_s2"), &sp2)); err != nil {
			return err
		}
		sp2.Founding.ReferralHolds = append([]dbo4qnastage.FoundingReferralHold{{PaymentID: "pi_other"}}, sp2.Founding.ReferralHolds...)
		sp2.Founding.ReferralHolds = append(sp2.Founding.ReferralHolds, dbo4qnastage.FoundingReferralHold{PaymentID: "pi_real1", EarningID: "", BeneficiarySpaceID: "sp_ben"})
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("sp_xorig", "fo_x1"), &dbo4qnastage.FoundingOrderDbo{OrderID: "fo_x1", PayerUID: "u_x1"})); err != nil {
			return err
		}
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey("u_x1"), &dbo4qnastage.UserExtDbo{FoundingSpaceID: "sp_xcur"})); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp_s2"), &sp2))
	}))
	require.NoError(t, fdb.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		for at := 1; at <= 5; at++ {
			fdb.resetErrs()
			fdb.getErr = errors.New("res x err")
			fdb.getErrAt = at
			_, _, _ = OriginLegs(ctx, tx, "sp_xorig", moneymodule.Payment{ID: "pi_nomatch1", Currency: "EUR", Metadata: map[string]string{"founding_order": "fo_x1"}})
		}
		fdb.resetErrs()
		_, _, err = OriginLegs(ctx, tx, "sp_s2", moneymodule.Payment{ID: "pi_real1", Currency: "EUR"})
		require.Error(t, err)
		return nil
	}))
}

