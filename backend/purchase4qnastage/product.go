package purchase4qnastage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

// ProductID is AskStage's Paymentus product identifier.
const ProductID = "qnastage"

// Action types registered by AskStage on the shared Paymentus engine.
const (
	ActionReturnRequest      = "return_request"
	ActionReferralCommission = "referral_commission"
)

// Outcomes recorded by AskStage's product actions.
const (
	OutcomeAlreadyClosed         = "already_closed"
	OutcomeReturnRequested       = "requested"
	OutcomeNoCommission          = "no_commission"
	OutcomeReferralHeld          = "referral_held"
	OutcomeReferralHeldReconcile = "referral_held_reconcile"
)

// User/policy refusals wrap exactlyonce.ErrRefused so RunAction answers 4xx
// and writes nothing.
var (
	ErrReturnRefused = fmt.Errorf("%w: return refused", exactlyonce.ErrRefused)
)

// OfferResolver maps a verified Paymentus hosted order back to AskStage's
// frozen commercial Offer (*showpurchase.PackCatalog implements this).
type OfferResolver interface {
	OriginalOffer(cp.HostedOrder) (s.Offer, error)
}

// ProductConfig configures AskStage's generic Paymentus capabilities product
// (plan generic-paymentus, lane C-Q1): G8 pack grants + K5b returns, G2
// refund/dispute money module + policy, G3 Sneat-started refunds, and G5
// referral commission holds.
type ProductConfig struct {
	// Scope is the deployment scope (e.g. "prod", "test") stamped on G3 refunds.
	Scope string
	// Store is AskStage's purchase store (same DB as GrantSource.Store).
	Store *Store
	// GrantSource is Paymentus's G8 hosted funding source for QnAStage.
	GrantSource *hostedfundingdal.GrantSource
	// CheckoutVerifier optionally verifies completed G8 one-off pack Checkout
	// Sessions against Stripe and the admitted order. When set, pack
	// checkout.session.completed and checkout.session.async_payment_succeeded
	// webhooks route directly through exactlyonce:
	//   - via stripesubs.Config.OtherSessions (hostedfundingdal.OtherSessionsHook)
	//     when Subscriptions is configured (dual G7+G8 product);
	//   - via hostedfundingdal.OnCheckoutSession when Subscriptions is nil.
	CheckoutVerifier hostedfundingdal.CheckoutSessionVerifier
	// Offers resolves a verified hosted order's commercial Offer (e.g. *showpurchase.PackCatalog).
	Offers OfferResolver
	// Stripe reads payments/refunds and sends G3 refunds.
	Stripe moneymodule.Stripe
	// Disputes reads dispute facts for G2.
	Disputes moneymodule.Disputes
	// Referrals optionally enables the G5 referral_commission action via
	// moneymodule.WithEarningHold.
	Referrals *ReferralHoldConfig
	// Subscriptions optionally enables G7 bounded host subscriptions with K7b
	// RenewalGate (plan generic-paymentus, lane C-Q2).
	Subscriptions *SubscriptionsConfig
	// Founding optionally enables AskStage Founding Membership policy,
	// cash-out protection, four-eyes OOB hooks, and campaign progress tasks.
	Founding *founding4qnastage.Service
	// FoundingSessions optionally verifies Founding Checkout Sessions on
	// checkout.session.completed / checkout.session.async_payment_succeeded webhooks.
	FoundingSessions founding4qnastage.SessionReader
	// FoundingReferrals optionally configures Founding G5 referral holds.
	FoundingReferrals *founding4qnastage.ReferralHoldConfig
	// Runner is optionally bound to dispatch follow-up actions (late-sold-out
	// refunds and Founding referral holds) from async capability tasks.
	Runner *exactlyonce.Runner
	// TopUps optionally links Paymentus G6 "wallet" top-up module for G9 cash-outs.
	TopUps *moneymodule.Module[struct{}]
	// Currencies optionally overrides supported product currencies (defaults to ["EUR"]).
	Currencies []string
	// Now is the clock (defaults to Store.now).
	Now func() time.Time
}

// Product is AskStage's validated Paymentus capability product, ready for
// capabilities.Register.
type Product struct {
	Capability *capabilities.Product
	money      *moneymodule.Module[policyState]
	subs       *stripesubs.Module
	cfg        ProductConfig
	targets    sync.Map // immutable pi -> hostedTarget resolved in Fetch
}

// NewProduct validates cfg and builds AskStage's capabilities.Product:
//   - G8 pack grants (hostedfundingdal.OnGrant)
//   - G8 K5b unit returns (hostedfundingdal.OnReturn + ActionReturnRequest)
//   - G2 refund/dispute money module + AskStageRights policy
//   - G3 Sneat-started refunds (moneymodule.RequestAction) with 2/month cap
//   - G5 referral commission holds (moneymodule.WithEarningHold) when configured
func NewProduct(cfg ProductConfig) (*Product, error) {
	if cfg.Store == nil || (cfg.GrantSource == nil && cfg.Founding == nil) || cfg.Offers == nil {
		return nil, s.ErrInvalid
	}
	if cfg.Now == nil {
		cfg.Now = cfg.Store.now
	}
	p := &Product{cfg: cfg}
	var stripe moneymodule.Stripe
	if cfg.Stripe != nil {
		stripe = hostedStripe{inner: cfg.Stripe, p: p}
	}
	var batchPolicy capabilities.Hook[[]moneymodule.PaymentState, any]
	if cfg.Founding != nil {
		batchPolicy = p.compositeBatchPolicyHook(cfg.Founding)
	}
	policyHook := capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, ps moneymodule.PaymentState) (policyState, error) {
			if cfg.Founding != nil {
				ent := founding4qnastage.EntitlementSpaceFromMetadata(ps.Metadata, ps.SpaceID)
				fst, matched, err := cfg.Founding.PolicyLoadTx(ctx, tx, ent, []moneymodule.PaymentState{ps})
				if err != nil {
					return policyState{}, err
				}
				if matched {
					return policyState{isFounding: true, founding: fst}, nil
				}
			}
			return p.policyHook().Load(ctx, tx, AskStageRights(ps))
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st policyState, d *capabilities.Draft, fx capabilities.Effects) error {
			if st.isFounding && cfg.Founding != nil {
				return cfg.Founding.PolicyApplyTx(ctx, tx, st.founding, fx)
			}
			return p.policyHook().Apply(ctx, tx, st, d, fx)
		},
	)
	money, err := moneymodule.New(moneymodule.Config[policyState]{
		Product:     ProductID,
		Scope:       cfg.Scope,
		Stripe:      stripe,
		Disputes:    cfg.Disputes,
		Legs:        moneymodule.LegSourceFunc(p.originLegs),
		Policy:      policyHook,
		BatchPolicy: batchPolicy,
		TopUps:      cfg.TopUps,
		Now:         cfg.Now,
	})
	if err != nil {
		return nil, err
	}
	p.money = money

	grantHook := p.packGrantHook()
	var (
		grantAction capabilities.ActionRoute
		grantErr    error
		returnTask  capabilities.Task
		retErr      error
	)
	if cfg.GrantSource != nil {
		grantAction, grantErr = hostedfundingdal.OnGrant(cfg.GrantSource, grantHook)
		returnTask, retErr = hostedfundingdal.OnReturn(cfg.GrantSource, p.packReturnHook())
	}
	var (
		otherSessions capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any]
		checkoutRoute *capabilities.Route
		checkoutErr   error
	)
	if cfg.Subscriptions != nil {
		var packOther capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any]
		if cfg.CheckoutVerifier != nil {
			packOther, checkoutErr = hostedfundingdal.OtherSessionsHook(cfg.GrantSource, cfg.CheckoutVerifier, grantHook)
		}
		if checkoutErr == nil {
			otherSessions = combineOtherSessions(packOther, cfg.Founding, cfg.FoundingSessions)
		}
	} else {
		switch {
		case cfg.CheckoutVerifier != nil && cfg.Founding != nil && cfg.FoundingSessions != nil:
			packFetcher, err := hostedfundingdal.OtherSessionsHook(cfg.GrantSource, cfg.CheckoutVerifier, grantHook)
			if err != nil {
				checkoutErr = err
			} else {
				combined := combineOtherSessions(packFetcher, cfg.Founding, cfg.FoundingSessions)
				r := onCombinedCheckoutSessionRoute(combined)
				checkoutRoute = &r
			}
		case cfg.CheckoutVerifier != nil:
			var r capabilities.Route
			r, checkoutErr = hostedfundingdal.OnCheckoutSession(cfg.GrantSource, cfg.CheckoutVerifier, grantHook)
			checkoutRoute = &r
		case cfg.Founding != nil && cfg.FoundingSessions != nil:
			r := cfg.Founding.OnCheckoutSessionRoute(hostedfundingdal.CheckoutSessionEventTypes, cfg.FoundingSessions)
			checkoutRoute = &r
		}
	}
	if err := errors.Join(grantErr, retErr, checkoutErr); err != nil {
		return nil, err
	}
	actions := []capabilities.ActionRoute{
		p.returnRequestRoute(),
		moneymodule.RequestAction(money, p.refundRequestHook()),
	}
	if cfg.GrantSource != nil {
		actions = append([]capabilities.ActionRoute{grantAction}, actions...)
	}
	if cfg.Referrals != nil {
		refAction, err := p.referralCommissionRoute(*cfg.Referrals)
		if err != nil {
			return nil, err
		}
		actions = append(actions, refAction)
	}
	events := []capabilities.Route{money.Route()}
	if checkoutRoute != nil {
		events = append(events, *checkoutRoute)
	}
	tasks := money.Tasks()
	if cfg.GrantSource != nil {
		tasks = append(tasks, returnTask)
	}
	if cfg.Founding != nil {
		actions = append(actions,
			cfg.Founding.ScheduleExpiryRoute(),
			moneymodule.CashOutAction(money, cfg.Store.db, cfg.Founding.CashOutHook()),
			moneymodule.RecordOutOfBandRefundAction(money, cfg.Founding.ApproveOutOfBandRefundHook()),
			moneymodule.ReverseOutOfBandRefundAction(money, cfg.Founding.ReverseOutOfBandRefundHook()),
		)
		tasks = append(tasks,
			cfg.Founding.ExpireOrderTask(),
			founding4qnastage.RefreshProgressTask(cfg.Now),
			p.lateSoldOutRefundTask(cfg.Runner),
		)
		if cfg.Subscriptions != nil || checkoutRoute != nil {
			events = append(events, cfg.Founding.SessionExpiredRoute())
		}
		if refCfg := foundingRefConfig(cfg); refCfg != nil {
			frefAction, frefErr := founding4qnastage.ReferralCommissionRoute(*refCfg, cfg.Now)
			if frefErr != nil {
				return nil, frefErr
			}
			actions = append(actions, frefAction)
			tasks = append(tasks, p.foundingReferralDispatchTask(refCfg, cfg.Runner))
		}
	}
	if cfg.Subscriptions != nil {
		subs, err := p.newSubscriptionsModule(*cfg.Subscriptions, otherSessions)
		if err != nil {
			return nil, err
		}
		p.subs = subs
		events = append(events, subs.Events...)
		tasks = append(tasks, subs.Tasks...)
		actions = append(actions, subs.Actions...)
	}
	currencies := cfg.Currencies
	if len(currencies) == 0 {
		currencies = []string{"EUR"}
	}
	p.Capability, err = capabilities.NewProduct(capabilities.Spec{
		ID:           ProductID,
		Currencies:   currencies,
		TopUpAllowed: true,
		Events:       events,
		Tasks:        tasks,
		Actions:      actions,
	})
	return p, err
}

type taggedSessionValue struct {
	founding bool
	inner    any
}

type compositeOtherSessionsHook struct {
	pack     capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any]
	founding *founding4qnastage.CheckoutSessionHook
}

func combineOtherSessions(
	pack capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any],
	fm *founding4qnastage.Service,
	sessions founding4qnastage.SessionReader,
) capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any] {
	var fh *founding4qnastage.CheckoutSessionHook
	if fm != nil && sessions != nil {
		fh = fm.SettleCheckoutSessionHook(sessions)
	}
	if fh == nil {
		return pack
	}
	return &compositeOtherSessionsHook{pack: pack, founding: fh}
}

func (c *compositeOtherSessionsHook) FetchSession(ctx context.Context, ev capabilities.Event, sess stripeplumbing.SetupSession) (any, error) {
	if sess.Metadata["founding_order"] != "" {
		if c.founding == nil {
			return nil, fmt.Errorf("%w: founding session handler unbound", exactlyonce.ErrRefused)
		}
		v, err := c.founding.FetchSession(ctx, ev, sess)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: true, inner: v}, nil
	}
	if pf, ok := c.pack.(stripesubs.OtherSessionFetcher); ok {
		v, err := pf.FetchSession(ctx, ev, sess)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: false, inner: v}, nil
	}
	return nil, fmt.Errorf("%w: non-founding payment checkout session unsupported", exactlyonce.ErrRefused)
}

func (c *compositeOtherSessionsHook) LoadWithFetched(ctx context.Context, tx dal.ReadTransaction, msg capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], fetched any) (any, error) {
	tv, ok := fetched.(taggedSessionValue)
	if !ok {
		return nil, s.ErrConflict
	}
	if tv.founding {
		st, err := c.founding.LoadWithFetched(ctx, tx, msg, tv.inner)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: true, inner: st}, nil
	}
	if pf, ok := c.pack.(stripesubs.OtherSessionFetcher); ok {
		st, err := pf.LoadWithFetched(ctx, tx, msg, tv.inner)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: false, inner: st}, nil
	}
	return nil, s.ErrConflict
}

func (c *compositeOtherSessionsHook) Load(ctx context.Context, tx dal.ReadTransaction, msg capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]) (any, error) {
	if msg.Fetched.Metadata["founding_order"] != "" && c.founding != nil {
		st, err := c.founding.Load(ctx, tx, msg)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: true, inner: st}, nil
	}
	if c.pack != nil {
		st, err := c.pack.Load(ctx, tx, msg)
		if err != nil {
			return nil, err
		}
		return taggedSessionValue{founding: false, inner: st}, nil
	}
	return nil, s.ErrConflict
}

func (c *compositeOtherSessionsHook) Apply(ctx context.Context, tx dal.ReadwriteTransaction, st any, d *capabilities.Draft, fx capabilities.Effects) error {
	tv, ok := st.(taggedSessionValue)
	if !ok {
		return s.ErrConflict
	}
	if tv.founding {
		return c.founding.Apply(ctx, tx, tv.inner, d, fx)
	}
	if c.pack != nil {
		return c.pack.Apply(ctx, tx, tv.inner, d, fx)
	}
	return s.ErrConflict
}

func onCombinedCheckoutSessionRoute(hook capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any]) capabilities.Route {
	fetcher := hook.(stripesubs.OtherSessionFetcher)
	return capabilities.OnEvents(hostedfundingdal.CheckoutSessionEventTypes, func(ctx context.Context, ev capabilities.Event) (any, error) {
		var sess stripeplumbing.SetupSession
		_ = json.Unmarshal(ev.Object, &sess)
		sess.Live = ev.Live
		return fetcher.FetchSession(ctx, ev, sess)
	}, capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, m capabilities.Message[capabilities.Event, any]) (any, error) {
			return fetcher.LoadWithFetched(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{Msg: m.Msg}, m.Fetched)
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st any, d *capabilities.Draft, fx capabilities.Effects) error {
			return hook.Apply(ctx, tx, st, d, fx)
		},
	))
}

func foundingRefConfig(cfg ProductConfig) *founding4qnastage.ReferralHoldConfig {
	if cfg.FoundingReferrals != nil {
		return cfg.FoundingReferrals
	}
	if cfg.Founding != nil {
		return cfg.Founding.Referrals()
	}
	return nil
}

type compositeBatchPolicyState struct {
	founding   []*founding4qnastage.PolicyApplyState
	nonFounding []policyState
}

func (p *Product) compositeBatchPolicyHook(fm *founding4qnastage.Service) capabilities.Hook[[]moneymodule.PaymentState, any] {
	return moneymodule.BatchPolicyHook(capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, states []moneymodule.PaymentState) (any, error) {
			bySpace := map[string][]moneymodule.PaymentState{}
			var nonFounding []moneymodule.PaymentState
			for _, ps := range states {
				resolvedSpace, matched, err := fm.ResolvePaymentMembershipTx(ctx, tx, ps)
				if err != nil {
					return nil, err
				}
				if matched {
					bySpace[resolvedSpace] = append(bySpace[resolvedSpace], ps)
				} else {
					nonFounding = append(nonFounding, ps)
				}
			}
			var out compositeBatchPolicyState
			for sp, list := range bySpace {
				st, _, err := fm.PolicyLoadForSpaceTx(ctx, tx, sp, list)
				if err != nil {
					return nil, err
				}
				if st != nil {
					out.founding = append(out.founding, st)
				}
			}
			regHook := p.policyHook()
			for _, ps := range nonFounding {
				pst, err := regHook.Load(ctx, tx, AskStageRights(ps))
				if err != nil {
					return nil, err
				}
				if pst.writePurchase || pst.fenceSub {
					out.nonFounding = append(out.nonFounding, pst)
				}
			}
			return out, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, raw any, d *capabilities.Draft, fx capabilities.Effects) error {
			out, _ := raw.(compositeBatchPolicyState)
			for _, st := range out.founding {
				if err := fm.PolicyApplyTx(ctx, tx, st, fx); err != nil {
					return err
				}
			}
			regHook := p.policyHook()
			for _, pst := range out.nonFounding {
				if err := regHook.Apply(ctx, tx, pst, d, fx); err != nil {
					return err
				}
			}
			return nil
		},
	))
}

func (p *Product) lateSoldOutRefundTask(runner *exactlyonce.Runner) capabilities.Task {
	return capabilities.OnWork(founding4qnastage.EffectLateSoldOutRefund, actionWork{
		fn: func(ctx context.Context, ref capabilities.TaskRef) (string, error) {
			if runner == nil {
				return "unwired", nil
			}
			action := exactlyonce.Action{
				ID:      founding4qnastage.HashActionID("rr", ref.Refs["order"], ref.Refs["pi"]),
				Product: ProductID,
				Type:    moneymodule.ActionRefundRequest,
				Refs: map[string]string{
					"pi":      ref.Refs["pi"],
					"mode":    ref.Refs["mode"],
					"account": ref.Refs["account"],
					"space":   ref.Refs["space"],
					"order":   ref.Refs["order"],
					"reason":  founding4qnastage.ReasonLateSoldOut,
					"kind":    RefundKindLateSoldOut,
				},
			}
			res, err := runner.RunAction(ctx, action)
			if err != nil {
				if errors.Is(err, exactlyonce.ErrRefused) {
					return "refused", nil
				}
				return "", err
			}
			return string(res.Outcome), nil
		},
	})
}

func (p *Product) foundingReferralDispatchTask(cfg *founding4qnastage.ReferralHoldConfig, runner *exactlyonce.Runner) capabilities.Task {
	return capabilities.OnWork(founding4qnastage.EffectFoundingReferral, actionWork{
		fn: func(ctx context.Context, ref capabilities.TaskRef) (string, error) {
			if runner == nil || cfg == nil || cfg.Spaces == nil {
				return "unwired", nil
			}
			spaceID, orderID, referrer := ref.Refs["space"], ref.Refs["order"], ref.Refs["referrer"]
			if spaceID == "" || orderID == "" || referrer == "" {
				return "invalid", nil
			}
			beneficiarySpace, err := cfg.Spaces.Resolve(ctx, referrer)
			if err != nil {
				if record.IsNotFound(err) {
					return "referrer_gone", nil
				}
				return "", err
			}
			if beneficiarySpace == "" || beneficiarySpace == spaceID {
				return "no_commission", nil
			}
			res, err := runner.RunAction(ctx, founding4qnastage.FoundingReferralAction(spaceID, orderID, beneficiarySpace))
			if err != nil {
				if errors.Is(err, exactlyonce.ErrRefused) {
					return "refused", nil
				}
				return "", err
			}
			return string(res.Outcome), nil
		},
	})
}

type actionWork struct {
	fn func(context.Context, capabilities.TaskRef) (string, error)
}

func (w actionWork) Load(context.Context, dal.ReadTransaction, capabilities.TaskRef) (any, error) {
	return nil, nil
}
func (w actionWork) Apply(context.Context, dal.ReadwriteTransaction, capabilities.TaskRef, any, *capabilities.Draft, capabilities.Effects) error {
	return nil
}
func (w actionWork) Call(ctx context.Context, ref capabilities.TaskRef, _ any) (any, error) {
	return w.fn(ctx, ref)
}
func (w actionWork) Complete(_ context.Context, _ dal.ReadwriteTransaction, _ capabilities.TaskRef, result any, d *capabilities.Draft, _ capabilities.Effects) error {
	if s, ok := result.(string); ok && d != nil && s != "" {
		d.Outcome = s
	}
	return nil
}

// hashActionID formats a valid exactlyonce action ID "{prefix}_{32 hex chars}"
// from deterministic parts (letters, digits and "_" only, length 16..128).
func hashActionID(prefix string, parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(part))
	}
	return prefix + "_" + hex.EncodeToString(h.Sum(nil)[:16])
}

// ReturnRequestAction builds the ActionReturnRequest action for a pack return.
func ReturnRequestAction(requestID string, scope s.Scope, purchaseID, revision string) exactlyonce.Action {
	return exactlyonce.Action{
		ID:      hashActionID("ret", scope.SpaceID, purchaseID, requestID),
		Product: ProductID,
		Type:    ActionReturnRequest,
		Refs: map[string]string{
			"space":    scope.SpaceID,
			"payer":    scope.PayerUserID,
			"purchase": purchaseID,
			"rev":      revision,
		},
	}
}

// AskStageRights implements AskStage's refund and dispute rights policy
// (plan generic-paymentus §0 batch 1 item 3):
//   - Dispute open: unused show rights frozen.
//   - Dispute lost: stay frozen and record the loss (Ended = true).
//   - Dispute won / refund failed: unfrozen once TargetOut == 0 && !DisputeOpen && !DisputeLost.
//   - Any refund or open refund request (TargetOut > 0): unused show rights frozen.
//
// Shows already delivered are never taken back.
func AskStageRights(st moneymodule.PaymentState) moneymodule.Rights {
	return moneymodule.Rights{
		State:  st,
		Frozen: st.TargetOut > 0 || st.DisputeOpen || st.DisputeLost,
		Ended:  st.DisputeLost,
	}
}

// firstPurchaseReadTx adapts a read-only engine transaction to the
// dal.ReadwriteTransaction signature of FirstPurchases.PrepareFirstPurchaseTx,
// which only calls Get in its read phase (all writes happen later via
// FirstPurchaseStep.Write in Apply).
type firstPurchaseReadTx struct {
	dal.ReadwriteTransaction
	r dal.ReadTransaction
}

func (t firstPurchaseReadTx) Get(ctx context.Context, r record.Record) error {
	return t.r.Get(ctx, r)
}

type packGrantState struct {
	alreadyExists bool
	purchase      s.Purchase
	redeemPrivate func(dal.ReadwriteTransaction) error
	first         *f.FirstPurchaseStep
}

func (p *Product) packGrantHook() capabilities.Hook[hostedfundingdal.Paid, hostedfundingdal.Decision[packGrantState]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, paid hostedfundingdal.Paid) (hostedfundingdal.Decision[packGrantState], error) {
			if paid.Payment.Currency != "EUR" || paid.Payment.PaidAt.IsZero() {
				return hostedfundingdal.Decision[packGrantState]{}, s.ErrInvalid
			}
			offer, err := p.cfg.Offers.OriginalOffer(paid.Order)
			if err != nil {
				return hostedfundingdal.Decision[packGrantState]{}, err
			}
			if offer.Recurring() {
				return hostedfundingdal.Decision[packGrantState]{}, s.ErrConflict
			}
			scope := s.Scope{SpaceID: paid.Order.SpaceID, PayerUserID: paid.Order.PayerUserID}
			if !validScope(scope) || !validID(paid.Payment.InvoiceID) {
				return hostedfundingdal.Decision[packGrantState]{}, s.ErrInvalid
			}
			var discountCents int
			var discountCode string
			var privateOffer bool
			if d := paid.Order.Discount; d != (cp.HostedDiscount{}) {
				if d.ListMinor != paid.Order.AmountMinor || d.AmountOffMinor <= 0 || d.AmountOffMinor >= d.ListMinor || d.CodeID == "" {
					return hostedfundingdal.Decision[packGrantState]{}, s.ErrConflict
				}
				discountCents = int(d.AmountOffMinor)
				discountCode = d.CodeID
				privateOffer = d.Kind == cp.HostedPrivateDiscount
			}
			if paid.Payment.AmountMinor != int64(offer.PaidCents-discountCents) {
				return hostedfundingdal.Decision[packGrantState]{}, s.ErrConflict
			}
			start := paid.Payment.PaidAt.UTC()
			end := s.PackPeriodEnd(start)
			st := s.Settlement{
				OrderID:       paid.Order.ID,
				ID:            paid.Payment.InvoiceID,
				PaymentID:     paid.Payment.PaymentID,
				Scope:         scope,
				Offer:         offer,
				PaidAt:        paid.Payment.PaidAt,
				Start:         start,
				End:           end,
				DiscountCents: discountCents,
				DiscountCode:  discountCode,
			}
			var b s.Book
			if err := b.ApplySettlement(st); err != nil {
				return hostedfundingdal.Decision[packGrantState]{}, err
			}
			b[0].PayingSpaceID = paid.PayingSpaceID
			// Check whether the purchase document already exists (idempotent replay).
			var existing dbo4qnastage.PurchaseDbo
			err = tx.Get(ctx, record.NewRecordWithData(purchaseKey(scope.SpaceID, paid.Payment.InvoiceID), &existing))
			if err == nil {
				got, err := toPurchase(scope.SpaceID, paid.Payment.InvoiceID, &existing)
				if err != nil || got.Settlement != b[0].Settlement {
					return hostedfundingdal.Decision[packGrantState]{}, s.ErrConflict
				}
				return hostedfundingdal.Decision[packGrantState]{State: packGrantState{alreadyExists: true, purchase: got}}, nil
			}
			if !record.IsNotFound(err) {
				return hostedfundingdal.Decision[packGrantState]{}, err
			}
			var redeemPrivate func(dal.ReadwriteTransaction) error
			if privateOffer {
				order := s.Order{ID: paid.Order.ID, Scope: scope, Offer: offer, DiscountCents: discountCents, DiscountCode: discountCode, PrivatePackOffer: true}
				inv := s.Invoice{ID: paid.Payment.InvoiceID, PaymentID: paid.Payment.PaymentID, OrderID: paid.Order.ID, Currency: paid.Payment.Currency, AmountCents: int(paid.Payment.AmountMinor), PaidAt: paid.Payment.PaidAt}
				if redeemPrivate, err = preparePrivatePackRedemptionRead(ctx, tx, order, inv); err != nil {
					return hostedfundingdal.Decision[packGrantState]{}, err
				}
			}
			var first *f.FirstPurchaseStep
			if p.cfg.Store.first != nil {
				firstDiscountCode := discountCode
				if privateOffer {
					firstDiscountCode = ""
				}
				if first, err = p.cfg.Store.first.PrepareFirstPurchaseTx(ctx, firstPurchaseReadTx{r: tx}, scope.PayerUserID, firstDiscountCode, paid.Order.ID, st.PaidAt); err != nil {
					return hostedfundingdal.Decision[packGrantState]{}, err
				}
			}
			return hostedfundingdal.Decision[packGrantState]{State: packGrantState{purchase: b[0], redeemPrivate: redeemPrivate, first: first}}, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, dec hostedfundingdal.Decision[packGrantState], _ *capabilities.Draft, _ capabilities.Effects) error {
			if dec.State.alreadyExists {
				return nil
			}
			if err := tx.Insert(ctx, record.NewRecordWithData(purchaseKey(dec.State.purchase.Scope.SpaceID, dec.State.purchase.ID), fromPurchase(dec.State.purchase))); err != nil {
				return err
			}
			if dec.State.redeemPrivate != nil {
				if err := dec.State.redeemPrivate(tx); err != nil {
					return err
				}
			}
			return dec.State.first.Write(ctx, tx)
		})
}

type returnRequestState struct {
	alreadyClosed  bool
	alreadyPending bool
	lot            s.Purchase
}

func (p *Product) returnRequestRoute() capabilities.ActionRoute {
	return capabilities.OnAction[struct{}](ActionReturnRequest, nil, p.returnRequestHook())
}

func (p *Product) returnRequestHook() capabilities.Hook[capabilities.Message[capabilities.Action, struct{}], returnRequestState] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, in capabilities.Message[capabilities.Action, struct{}]) (returnRequestState, error) {
			refs := in.Msg.Refs
			scope := s.Scope{SpaceID: refs["space"], PayerUserID: refs["payer"]}
			purchaseID, rev := refs["purchase"], refs["rev"]
			if !validScope(scope) || !validID(purchaseID) || rev == "" {
				return returnRequestState{}, fmt.Errorf("%w: invalid return refs", ErrReturnRefused)
			}
			lot, err := readScoped(ctx, tx, scope, purchaseID)
			if errors.Is(err, s.ErrConflict) || errors.Is(err, s.ErrInvalid) {
				return returnRequestState{}, fmt.Errorf("%w: %v", ErrReturnRefused, err)
			}
			if err != nil {
				return returnRequestState{}, err
			}
			if lot.Offer.Recurring() || lot.Restricted {
				return returnRequestState{}, fmt.Errorf("%w: purchase not returnable", ErrReturnRefused)
			}
			if lot.Closed {
				if lot.Receipt != nil && lot.Receipt.Revision == rev {
					return returnRequestState{alreadyClosed: true, lot: lot}, nil
				}
				return returnRequestState{}, fmt.Errorf("%w: purchase already closed", ErrReturnRefused)
			}
			s1, err := paymentreversal.Load(ctx, tx, lot.PaymentID)
			if err != nil {
				return returnRequestState{}, err
			}
			if rec := s1.Record(); s1.Exists() && (rec.TargetOut > 0 || len(rec.Requests) > 0) {
				return returnRequestState{}, fmt.Errorf("%w: refund or dispute open", ErrReturnRefused)
			}
			now := p.cfg.Now()
			q, err := lot.QuoteReturn(now)
			if err != nil || q.Revision != rev || q.RefundCents <= 0 || q.Remaining <= 0 {
				return returnRequestState{}, fmt.Errorf("%w: stale or zero return quote", ErrReturnRefused)
			}
			if lot.Pending != nil && *lot.Pending == q {
				return returnRequestState{alreadyPending: true, lot: lot}, nil
			}
			if err := lot.PrepareReturn(q, now); err != nil {
				return returnRequestState{}, fmt.Errorf("%w: %v", ErrReturnRefused, err)
			}
			return returnRequestState{lot: lot}, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st returnRequestState, d *capabilities.Draft, fx capabilities.Effects) error {
			if st.alreadyClosed {
				d.Outcome = OutcomeAlreadyClosed
				return nil
			}
			if st.alreadyPending {
				d.Outcome = OutcomeReturnRequested
				return nil
			}
			if err := writeOne(ctx, tx, st.lot); err != nil {
				return err
			}
			d.Outcome = OutcomeReturnRequested
			return fx.Enqueue(ctx, hostedfundingdal.ReturnEffect, exactlyonce.MinTaskDelay, hostedfundingdal.ReturnRefs(st.lot.OrderID, st.lot.PaymentID))
		})
}

func (p *Product) packReturnHook() capabilities.Hook[hostedfundingdal.Paid, hostedfundingdal.ReturnQuote[s.Purchase]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, paid hostedfundingdal.Paid) (hostedfundingdal.ReturnQuote[s.Purchase], error) {
			scope := s.Scope{SpaceID: paid.Order.SpaceID, PayerUserID: paid.Order.PayerUserID}
			lot, err := readScoped(ctx, tx, scope, paid.Payment.InvoiceID)
			if err != nil {
				return hostedfundingdal.ReturnQuote[s.Purchase]{}, err
			}
			if lot.OrderID != paid.Order.ID || lot.PaymentID != paid.Payment.PaymentID {
				return hostedfundingdal.ReturnQuote[s.Purchase]{}, s.ErrConflict
			}
			if lot.Closed || lot.Restricted {
				return hostedfundingdal.ReturnQuote[s.Purchase]{AmountMinor: 0}, nil
			}
			now := p.cfg.Now()
			q, err := lot.QuoteReturn(now)
			if err != nil || q.RefundCents <= 0 || q.Remaining <= 0 {
				return hostedfundingdal.ReturnQuote[s.Purchase]{AmountMinor: 0}, nil
			}
			if err := lot.ApplyReturn(q, now); err != nil {
				return hostedfundingdal.ReturnQuote[s.Purchase]{}, err
			}
			return hostedfundingdal.ReturnQuote[s.Purchase]{State: lot, AmountMinor: q.RefundCents}, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, quote hostedfundingdal.ReturnQuote[s.Purchase], _ *capabilities.Draft, _ capabilities.Effects) error {
			return writeOne(ctx, tx, quote.State)
		})
}

type hostedTarget struct {
	found        bool
	subscription bool
	entitleSpace string
	payingSpace  string
	purchaseID   string
	subRef       string
}

// subscriptionInvoiceReader is the subset of stripeevents.Parents implemented
// by *stripeplumbing.Client used to resolve the owning subscription metadata
// of a subscription invoice PaymentIntent (whose own Metadata is empty on real
// Stripe).
type subscriptionInvoiceReader interface {
	ListInvoicePayments(ctx context.Context, pi string, live bool) (invoices []string, more bool, err error)
	ReadInvoiceSubscription(ctx context.Context, invoice string, live bool) (subscription string, metadata map[string]string, err error)
	ReadSubscriptionMetadata(ctx context.Context, id string, live bool) (map[string]string, error)
}

var _ subscriptionInvoiceReader = (*stripeplumbing.Client)(nil)

type hostedStripe struct {
	inner moneymodule.Stripe
	p     *Product
}

func (h hostedStripe) ReadPayment(ctx context.Context, account, pi string, live bool) (moneymodule.Payment, error) {
	pay, err := h.inner.ReadPayment(ctx, account, pi, live)
	if err != nil {
		return moneymodule.Payment{}, err
	}
	if err := h.p.resolvePaymentTarget(ctx, pay, live); err != nil {
		return moneymodule.Payment{}, err
	}
	return pay, nil
}

func (h hostedStripe) ListRefunds(ctx context.Context, account, pi string, live bool) ([]moneymodule.Refund, error) {
	return h.inner.ListRefunds(ctx, account, pi, live)
}

func (h hostedStripe) ReadRefund(ctx context.Context, account, id string, live bool) (moneymodule.Refund, error) {
	return h.inner.ReadRefund(ctx, account, id, live)
}

func (h hostedStripe) CreateRefund(ctx context.Context, account string, live bool, r moneymodule.NewRefund, idem string) (moneymodule.Refund, error) {
	return h.inner.CreateRefund(ctx, account, live, r, idem)
}

// resolvePaymentTarget reads the immutable G8 hosted claim + order (or, for G7
// bounded subscription payments, the paid period PurchaseDbo) in a standalone
// read-only transaction during moneymodule's Fetch phase (before exactlyonce
// wraps the engine transaction in its read-only adapter). For real Stripe G7
// subscription invoice PaymentIntents (which carry empty Metadata), it first
// resolves the owning subscription metadata via ListInvoicePayments ->
// ReadInvoiceSubscription (-> ReadSubscriptionMetadata) outside the Firestore
// transaction.
func (p *Product) resolvePaymentTarget(ctx context.Context, pay moneymodule.Payment, live bool) error {
	if _, ok := p.targets.Load(pay.ID); ok {
		return nil
	}
	space := pay.Metadata[stripemeta.KeySpace]
	ref := pay.Metadata[stripemeta.KeyRef]
	var db dal.DB
	if p.cfg.GrantSource != nil && p.cfg.GrantSource.Store != nil {
		db = p.cfg.GrantSource.Store.Database()
	} else if p.cfg.Store != nil {
		db = p.cfg.Store.db
	}
	var target hostedTarget
	err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		target, err = p.readHostedTargetTx(ctx, tx, pay.ID)
		if err != nil || target.found || space == "" {
			return err
		}
		target, err = p.readSubscriptionTargetTx(ctx, tx, pay.ID, space, ref)
		return err
	})
	if err != nil {
		return err
	}
	if !target.found && space == "" {
		space, ref, err = p.resolveSubscriptionOwner(ctx, pay.ID, live)
		if err != nil {
			return err
		}
		if space != "" {
			err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
				target, err = p.readSubscriptionTargetTx(ctx, tx, pay.ID, space, ref)
				return err
			})
			if err != nil {
				return err
			}
		}
	}
	if target.found {
		p.targets.Store(pay.ID, target)
	}
	return nil
}

func (p *Product) resolveSubscriptionOwner(ctx context.Context, pi string, live bool) (space, ref string, err error) {
	if p.cfg.Subscriptions == nil || p.cfg.Subscriptions.Stripe == nil {
		return "", "", nil
	}
	reader, ok := p.cfg.Subscriptions.Stripe(live).(subscriptionInvoiceReader)
	if !ok {
		return "", "", nil
	}
	invoices, more, err := reader.ListInvoicePayments(ctx, pi, live)
	if err != nil {
		return "", "", err
	}
	if more {
		return "", "", fmt.Errorf("%w: payment %s attached to more than %d invoice payments", s.ErrConflict, pi, len(invoices))
	}
	for _, inv := range invoices {
		subID, md, err := reader.ReadInvoiceSubscription(ctx, inv, live)
		if err != nil {
			return "", "", err
		}
		if md[stripemeta.KeySpace] == "" && subID != "" {
			md, err = reader.ReadSubscriptionMetadata(ctx, subID, live)
			if err != nil {
				return "", "", err
			}
		}
		if md[stripemeta.KeyProduct] != "" && md[stripemeta.KeyProduct] != ProductID {
			continue
		}
		sp := md[stripemeta.KeySpace]
		if sp == "" {
			continue
		}
		rf := md[stripemeta.KeyRef]
		if space != "" && (space != sp || ref != rf) {
			return "", "", fmt.Errorf("%w: payment %s has conflicting invoice owners", s.ErrConflict, pi)
		}
		space, ref = sp, rf
	}
	return space, ref, nil
}

func (p *Product) readSubscriptionTargetTx(ctx context.Context, tx dal.ReadTransaction, pi, space, ref string) (hostedTarget, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(space)) != nil || strings.HasPrefix(ref, "show:") {
		return hostedTarget{}, nil
	}
	rows, err := purchaseRows(ctx, tx, space, "paymentID", pi)
	if err != nil || len(rows) != 1 {
		return hostedTarget{}, err
	}
	id, ok := rows[0].Key().ID.(string)
	row := rows[0].Data().(*dbo4qnastage.PurchaseDbo)
	if !ok || !validID(id) || row.PaymentID != pi || !validSubRef(row.OrderID) || (ref != "" && row.OrderID != ref) {
		return hostedTarget{}, nil
	}
	return hostedTarget{
		found:        true,
		subscription: true,
		entitleSpace: space,
		payingSpace:  space,
		purchaseID:   id,
		subRef:       row.OrderID,
	}, nil
}

func (p *Product) readHostedTargetTx(ctx context.Context, tx dal.ReadTransaction, pi string) (hostedTarget, error) {
	if p.cfg.GrantSource == nil {
		return hostedTarget{}, nil
	}
	store := p.cfg.GrantSource.Store
	ftx, err := store.FundingTransaction(ctx, tx)
	if err != nil {
		return hostedTarget{}, err
	}
	claim, found, err := ftx.Claim(ctx, store.Binding().Account, pi)
	if err != nil || !found || claim.Fenced || claim.InvoiceID == "" {
		return hostedTarget{}, err
	}
	if claim.Owner.ProductID != ProductID {
		return hostedTarget{}, fmt.Errorf("%w: payment %s belongs to %s", moneymodule.ErrInvalidSnapshot, pi, claim.Owner.ProductID)
	}
	order, ok, err := ftx.Order(ctx, claim.Owner)
	if err != nil || !ok {
		return hostedTarget{}, err
	}
	payingSpace := order.SpaceID
	if order.Wallet != nil && order.Wallet.Classify() == wallets.RefSpace {
		payingSpace = order.Wallet.OwnerID
	}
	return hostedTarget{
		found:        true,
		entitleSpace: order.SpaceID,
		payingSpace:  payingSpace,
		purchaseID:   claim.InvoiceID,
	}, nil
}

func (p *Product) cachedHostedTarget(pi string) (hostedTarget, bool) {
	v, ok := p.targets.Load(pi)
	if !ok {
		return hostedTarget{}, false
	}
	return v.(hostedTarget), true
}

func (p *Product) originLegs(ctx context.Context, tx dal.ReadTransaction, pay moneymodule.Payment) (moneymodule.Origin, error) {
	if target, ok := p.cachedHostedTarget(pay.ID); ok {
		hd := paymentreversal.Header{Product: ProductID, SpaceID: target.payingSpace, Live: pay.Live}
		var legs []paymentreversal.Leg
		if !target.subscription {
			var err error
			legs, err = p.cfg.GrantSource.PaidLegs(ctx, tx, hd, pay)
			if err != nil {
				return moneymodule.Origin{}, err
			}
		}
		var row dbo4qnastage.PurchaseDbo
		err := tx.Get(ctx, record.NewRecordWithData(purchaseKey(target.entitleSpace, target.purchaseID), &row))
		if record.IsNotFound(err) {
			return moneymodule.Origin{}, fmt.Errorf("%w: purchase %s/%s not booked", moneymodule.ErrFundingNotBooked, target.entitleSpace, target.purchaseID)
		}
		if err != nil {
			return moneymodule.Origin{}, err
		}
		if row.PaymentID != pay.ID {
			return moneymodule.Origin{}, fmt.Errorf("%w: purchase %s/%s payment mismatch", moneymodule.ErrInvalidSnapshot, target.entitleSpace, target.purchaseID)
		}
		for _, rh := range row.ReferralHolds {
			hk, err := wallets.HoldKey(ProductID, rh.EarningID, pay.Currency)
			if err != nil {
				return moneymodule.Origin{}, err
			}
			holdLegs, err := moneymodule.ReceiptLegs(ctx, tx, moneymodule.Candidate{
				Key:       hk,
				Space:     rh.BeneficiarySpaceID,
				Direction: paymentreversal.Hold,
				Kind:      paymentreversal.KindHold,
			})
			if err != nil {
				return moneymodule.Origin{}, err
			}
			legs = append(legs, holdLegs...)
		}
		return moneymodule.Origin{Header: hd, Legs: legs}, nil
	}
	// Direct-charge single show (metadata carries space + ref="show:<showID>").
	space := pay.Metadata[stripemeta.KeySpace]
	ref := pay.Metadata[stripemeta.KeyRef]
	if showID, ok := strings.CutPrefix(ref, "show:"); ok && coretypes.ValidateSpaceID(coretypes.SpaceID(space)) == nil && validID(showID) {
		var show dbo4qnastage.ShowDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(space), ShowID: showID}), &show))
		if record.IsNotFound(err) {
			return moneymodule.Origin{}, fmt.Errorf("%w: show %s/%s not found", moneymodule.ErrFundingNotBooked, space, showID)
		}
		if err != nil {
			return moneymodule.Origin{}, err
		}
		return moneymodule.Origin{Header: paymentreversal.Header{Product: ProductID, SpaceID: space, Live: pay.Live}}, nil
	}
	if p.cfg.Founding != nil {
		entitleSpace := founding4qnastage.EntitlementSpaceFromMetadata(pay.Metadata, space)
		if origin, found, err := founding4qnastage.OriginLegs(ctx, tx, entitleSpace, pay); err != nil {
			return moneymodule.Origin{}, err
		} else if found {
			return origin, nil
		}
	}
	return moneymodule.Origin{}, fmt.Errorf("%w: payment %s has no askstage record", moneymodule.ErrFundingNotBooked, pay.ID)
}

type policyState struct {
	isFounding    bool
	founding      *founding4qnastage.PolicyApplyState
	writePurchase bool
	key           *record.Key
	restricted    bool
	disputeOpen   bool
	disputeLost   bool
	clearPending  bool
	stopPurchase  bool
	fenceSub      bool
	subKey        *record.Key
	subGate       *dbo4qnastage.SubscriptionGateDbo
	cancelRefs    map[string]string
	stoppedAt     time.Time
	paymentID     string
	purchaseID    string
}

func (p *Product) policyHook() capabilities.Hook[moneymodule.Rights, policyState] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, rights moneymodule.Rights) (policyState, error) {
			target, ok := p.cachedHostedTarget(rights.State.PaymentID)
			if !ok {
				return policyState{}, nil
			}
			key := purchaseKey(target.entitleSpace, target.purchaseID)
			var row dbo4qnastage.PurchaseDbo
			if err := tx.Get(ctx, record.NewRecordWithData(key, &row)); err != nil {
				if record.IsNotFound(err) {
					return policyState{}, fmt.Errorf("%w: purchase %s/%s missing", moneymodule.ErrFundingNotBooked, target.entitleSpace, target.purchaseID)
				}
				return policyState{}, err
			}
			if row.PaymentID != rights.State.PaymentID {
				return policyState{}, fmt.Errorf("%w: purchase %s/%s payment mismatch", moneymodule.ErrInvalidSnapshot, target.entitleSpace, target.purchaseID)
			}
			clearPending := rights.Frozen && !row.Closed && row.PendingReturn != nil
			stopPurchase := target.subscription && rights.Ended && row.StoppedAt == nil
			writePurchase := row.Restricted != rights.Frozen || row.DisputeOpen != rights.State.DisputeOpen ||
				row.DisputeLost != rights.State.DisputeLost || clearPending || stopPurchase
			st := policyState{
				writePurchase: writePurchase,
				key:           key,
				restricted:    rights.Frozen,
				disputeOpen:   rights.State.DisputeOpen,
				disputeLost:   rights.State.DisputeLost,
				clearPending:  clearPending,
				stopPurchase:  stopPurchase,
				stoppedAt:     p.cfg.Now().UTC().Truncate(time.Microsecond),
				paymentID:     rights.State.PaymentID,
				purchaseID:    target.purchaseID,
			}
			if target.subscription && rights.Ended {
				subKey := subscriptionKey(target.entitleSpace, target.subRef)
				var sub dbo4qnastage.SubscriptionDbo
				err := tx.Get(ctx, record.NewRecordWithData(subKey, &sub))
				if err != nil && !record.IsNotFound(err) {
					return policyState{}, err
				}
				if err == nil && (!sub.GateCanceled || sub.StoppedAt == nil || (sub.Gate != nil && sub.Gate.Approved)) {
					st.fenceSub = true
					st.subKey = subKey
					if sub.Gate != nil {
						g := *sub.Gate
						g.Approved = false
						st.subGate = &g
					}
					if p.subs != nil && sub.SubscriptionID != "" && !sub.GateCanceled {
						mode := "test"
						if sub.Live {
							mode = "live"
						}
						st.cancelRefs = map[string]string{
							"mode":   mode,
							"space":  target.entitleSpace,
							"ref":    target.subRef,
							"sub":    sub.SubscriptionID,
							"cancel": "period_end",
							"cmd":    hashActionID("disp", target.entitleSpace, target.subRef, rights.State.PaymentID),
						}
					}
				}
			}
			if !st.writePurchase && !st.fenceSub {
				return policyState{}, nil
			}
			return st, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st policyState, _ *capabilities.Draft, fx capabilities.Effects) error {
			if st.writePurchase {
				if st.disputeLost {
					logus.Warningf(ctx, "alert=dispute_lost product=%s pi=%s purchase=%s", ProductID, st.paymentID, st.purchaseID)
				}
				updates := []update.Update{
					update.ByFieldName("restricted", st.restricted),
					update.ByFieldName("disputeOpen", st.disputeOpen),
					update.ByFieldName("disputeLost", st.disputeLost),
				}
				if st.clearPending {
					updates = append(updates, update.ByFieldName("pendingReturn", nil))
				}
				if st.stopPurchase {
					t := st.stoppedAt
					updates = append(updates, update.ByFieldName("stoppedAt", &t))
				}
				if err := tx.Update(ctx, st.key, updates); err != nil {
					return err
				}
			}
			if st.fenceSub {
				t := st.stoppedAt
				subUpdates := []update.Update{
					update.ByFieldName("gateCanceled", true),
					update.ByFieldName("stoppedAt", &t),
				}
				if st.subGate != nil {
					subUpdates = append(subUpdates, update.ByFieldName("gate", st.subGate))
				}
				if err := tx.Update(ctx, st.subKey, subUpdates); err != nil {
					return err
				}
				if len(st.cancelRefs) > 0 {
					return fx.Enqueue(ctx, stripesubs.EffectCancel, exactlyonce.DefaultTaskDelay, st.cancelRefs)
				}
			}
			return nil
		})
}
