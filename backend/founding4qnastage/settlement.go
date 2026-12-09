package founding4qnastage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/paymentus/backend/wallets/walletdbo"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	SettleActivated      = "activated"
	SettleUpgraded       = "upgraded"
	SettleAlreadySettled = "already_settled"
	SettleLateSoldOut    = "late_sold_out"
)

// SettlementInput describes a verified paid Founding Checkout payment ready to settle.
type SettlementInput struct {
	SpaceID         string
	OrderID         string
	PaymentID       string
	Currency        string
	BillingCountry  string
	AmountMinor     int64
	PaidAt          time.Time
	Live            bool
	Account         string
	ReferrerUID     string
	CardFingerprint string
}

// SettlementResult is the transactional outcome of SettleFoundingOrderTx.
type SettlementResult struct {
	Outcome             string
	MembershipID        string
	Order               dbo4qnastage.FoundingOrderDbo
	LateRefundRequest   *exactlyonce.Action
	CombinedHostingPlan *dbo4qnastage.FoundingCombinedPlanDbo
}

// SettleFoundingOrder runs transactional Founding order settlement and
// refreshes aggregate campaign milestone progress asynchronously.
func (svc *Service) SettleFoundingOrder(ctx context.Context, input SettlementInput) (SettlementResult, error) {
	var res SettlementResult
	err := svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		var err error
		res, err = svc.SettleFoundingOrderTx(ctx, tx, input, nil)
		return err
	})
	if err != nil {
		return SettlementResult{}, err
	}
	if res.Outcome == SettleActivated || res.Outcome == SettleUpgraded {
		_, _ = RecomputeProgress(ctx, svc.cfg.DB, res.Order.CampaignID, nil, svc.cfg.Now())
	}
	return res, nil
}

// PreparedSettlement holds the read-only verification and mutation plan built by
// PrepareSettleFoundingOrderTx for write-only execution in ApplySettleFoundingOrderTx.
type PreparedSettlement struct {
	noOp           bool
	lateSoldOut    bool
	hasLateTier    bool
	lateTierKey    *record.Key
	lateTierDoc    dbo4qnastage.FoundingTierDbo
	hasFromTier    bool
	fromTierKey    *record.Key
	fromTierDoc    dbo4qnastage.FoundingTierDbo
	res            SettlementResult
	orderKey       *record.Key
	order          dbo4qnastage.FoundingOrderDbo
	tierKey        *record.Key
	tierDoc        dbo4qnastage.FoundingTierDbo
	spaceKey       *record.Key
	space          dbo4qnastage.SpaceDbo
	userKey        *record.Key
	userExt        dbo4qnastage.UserExtDbo
	walletPlan     *wallets.Plan
	enqueueRefresh bool
	lateRefundRefs map[string]string
	referralRefs   map[string]string
}

// SettleFoundingOrderTx settles a reserved Founding order inside an existing
// ReadwriteTransaction (with Paymentus txscope active, e.g. from exactlyonce).
func (svc *Service) SettleFoundingOrderTx(ctx context.Context, tx dal.ReadwriteTransaction, input SettlementInput, fx capabilities.Effects) (SettlementResult, error) {
	prep, err := svc.PrepareSettleFoundingOrderTx(ctx, tx, input)
	if err != nil {
		return SettlementResult{}, err
	}
	return svc.ApplySettleFoundingOrderTx(ctx, tx, prep, fx)
}

// PrepareSettleFoundingOrderTx performs all reads required to settle a Founding
// order (including wallets.PlanMoves) strictly inside a read-only transaction.
func (svc *Service) PrepareSettleFoundingOrderTx(ctx context.Context, tx dal.ReadTransaction, input SettlementInput) (*PreparedSettlement, error) {
	entitleSpace := coretypes.SpaceID(input.SpaceID)
	if coretypes.ValidateSpaceID(entitleSpace) != nil || input.OrderID == "" || !paymentreversal.ValidPaymentID(input.PaymentID) || input.AmountMinor <= 0 {
		return nil, ErrInvalid
	}
	paidAt := input.PaidAt
	if paidAt.IsZero() {
		paidAt = svc.cfg.Now()
	}
	paidAt = paidAt.UTC().Truncate(time.Microsecond)

	oKey := dal4qnastage.NewFoundingOrderKey(entitleSpace, input.OrderID)
	var order dbo4qnastage.FoundingOrderDbo
	if err := tx.Get(ctx, record.NewRecordWithData(oKey, &order)); err != nil {
		if record.IsNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if order.Status == OrderSettled {
		return &PreparedSettlement{noOp: true, res: SettlementResult{Outcome: SettleAlreadySettled, Order: order}}, nil
	}
	if order.Status == OrderLateSoldOut {
		return &PreparedSettlement{noOp: true, res: SettlementResult{Outcome: SettleLateSoldOut, Order: order}}, nil
	}
	if !strings.EqualFold(order.Currency, input.Currency) || order.AmountMinor != input.AmountMinor {
		return nil, ErrConflict
	}

	var cfg dbo4qnastage.FoundingConfigDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(order.CampaignID), &cfg)); err != nil {
		return nil, err
	}
	var tierSpec *dbo4qnastage.FoundingConfigTier
	for i := range cfg.Tiers {
		if cfg.Tiers[i].ID == order.Tier {
			tierSpec = &cfg.Tiers[i]
			break
		}
	}
	if tierSpec == nil {
		return nil, ErrConflict
	}

	tKey := dal4qnastage.NewFoundingTierKey(order.CampaignID, order.Tier)
	var tierDoc dbo4qnastage.FoundingTierDbo
	if err := tx.Get(ctx, record.NewRecordWithData(tKey, &tierDoc)); err != nil {
		return nil, err
	}

	lateSoldOutPlan := func(releaseReserved bool) *PreparedSettlement {
		order.Status = OrderLateSoldOut
		order.PaymentIntentID = input.PaymentID
		order.SettledAt = &paidAt
		mode := "test"
		if input.Live {
			mode = "live"
		}
		req := &exactlyonce.Action{
			ID:      HashActionID("rr", order.OrderID, input.PaymentID),
			Product: ProductID,
			Type:    moneymodule.ActionRefundRequest,
			Refs: map[string]string{
				"pi":      input.PaymentID,
				"mode":    mode,
				"account": input.Account,
				"space":   order.PayingSpaceID,
				"order":   order.OrderID,
				"reason":  ReasonLateSoldOut,
			},
		}
		return &PreparedSettlement{
			lateSoldOut:    true,
			hasLateTier:    releaseReserved,
			lateTierKey:    tKey,
			lateTierDoc:    tierDoc,
			orderKey:       oKey,
			order:          order,
			enqueueRefresh: true,
			lateRefundRefs: req.Refs,
			res: SettlementResult{
				Outcome:           SettleLateSoldOut,
				Order:             order,
				LateRefundRequest: req,
			},
		}
	}

	// Late settlement guard: reservation expired before card payment completed.
	if order.Status == OrderExpired {
		if tierDoc.Sold+tierDoc.Reserved >= tierDoc.Allocated {
			return lateSoldOutPlan(false), nil
		}
	} else if order.Status != OrderReserved {
		return nil, ErrConflict
	}

	// Verify Stripe-collected billing country against order currency lock (FM-G3-NEW-07).
	if input.BillingCountry != "" && s.ResolveCurrencyForBillingCountry(input.BillingCountry) != order.Currency {
		releaseReserved := false
		if order.Status == OrderReserved && tierDoc.Reserved > 0 {
			tierDoc.Reserved--
			tierDoc.UpdatedAt = paidAt
			releaseReserved = true
		}
		return lateSoldOutPlan(releaseReserved), nil
	}

	uKey := dal4qnastage.NewUserExtKey(order.PayerUID)
	var userExt dbo4qnastage.UserExtDbo
	if err := tx.Get(ctx, record.NewRecordWithData(uKey, &userExt)); err != nil && !record.IsNotFound(err) {
		return nil, err
	}
	hashedFP := HashPaymentFingerprint(svc.cfg.FingerprintSecret, input.CardFingerprint)
	if hashedFP != "" && cfg.BannedFingerprints[hashedFP] {
		releaseReserved := false
		if order.Status == OrderReserved && tierDoc.Reserved > 0 {
			tierDoc.Reserved--
			tierDoc.UpdatedAt = paidAt
			releaseReserved = true
		}
		return lateSoldOutPlan(releaseReserved), nil
	}
	for _, term := range userExt.FoundingTerminated {
		if term.BlockRejoin {
			return nil, ErrRejoinBlocked
		}
		if hashedFP != "" {
			for _, fp := range term.HashedPaymentFingerprints {
				if fp == hashedFP {
					return nil, ErrRejoinBlocked
				}
			}
		}
	}

	sKey := dal4qnastage.NewSpaceRecordKey(entitleSpace)
	var space dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil && !record.IsNotFound(err) {
		return nil, err
	}

	// Plan Paymentus wallet credit in the member's verified PayingSpaceID (reads only).
	plan, err := wallets.PlanMoves(ctx, tx, []wallets.SpaceWalletMove{{
		SpaceID: order.PayingSpaceID,
		Actor:   wallets.System("qnastage_founding"),
		Legs: []wallets.Leg{{
			Kind:           wallets.MoveCredit,
			Product:        ProductID,
			Currency:       order.Currency,
			Amount:         order.AmountMinor,
			Operation:      "founding_credit",
			IdempotencyKey: GrantReceiptKey(input.PaymentID, order.Currency),
		}},
	}})
	if err != nil {
		return nil, err
	}

	if order.Status == OrderReserved && tierDoc.Reserved > 0 {
		tierDoc.Reserved--
	}
	tierDoc.Sold++
	tierDoc.CollectedEurCents += order.EurEquivalentCents
	tierDoc.UpdatedAt = paidAt

	var hasFromTier bool
	var fromTierKey *record.Key
	var fromTierDoc dbo4qnastage.FoundingTierDbo

	outcome := SettleActivated
	if order.UpgradeFromTier == "" {
		if userExt.FoundingSpaceID != "" || space.Founding != nil {
			return nil, ErrAlreadyMember
		}
		memID, err := GenerateID("fm")
		if err != nil {
			return nil, err
		}
		space.Founding = &dbo4qnastage.FoundingMembershipDbo{
			MembershipID:                memID,
			CampaignID:                  order.CampaignID,
			OfferVersion:                order.OfferVersion,
			Tier:                        order.Tier,
			DiscountBP:                  tierSpec.DiscountBP,
			Status:                      StatusActive,
			Currency:                    order.Currency,
			PayingSpaceID:               order.PayingSpaceID,
			QualifyingContributionMinor: order.AmountMinor,
			InitialPaymentIntentID:      input.PaymentID,
			PaymentAmounts: map[string]dbo4qnastage.FoundingPIAmount{
				input.PaymentID: {
					AmountMinor:        order.AmountMinor,
					EurEquivalentCents: order.EurEquivalentCents,
					Currency:           order.Currency,
				},
			},
			HashedCardFingerprint: hashedFP,
			EurEquivalentCents:    order.EurEquivalentCents,
			PayerUID:              order.PayerUID,
			ReferrerUID:           input.ReferrerUID,
			ActivatedAt:           paidAt,
			History: []dbo4qnastage.FoundingHistoryEntry{{
				At:         paidAt,
				Event:      "activated",
				Tier:       order.Tier,
				DeltaMinor: order.AmountMinor,
			}},
		}
		userExt.FoundingSpaceID = input.SpaceID
	} else {
		m := space.Founding
		if m == nil || m.Status != StatusActive || m.Tier != order.UpgradeFromTier {
			return nil, ErrUpgradeInvalid
		}
		fromTierKey = dal4qnastage.NewFoundingTierKey(order.CampaignID, order.UpgradeFromTier)
		if err := tx.Get(ctx, record.NewRecordWithData(fromTierKey, &fromTierDoc)); err != nil {
			return nil, err
		}
		if fromTierDoc.Sold > 0 {
			fromTierDoc.Sold--
		}
		priorEur := m.EurEquivalentCents
		if priorEur > fromTierDoc.CollectedEurCents {
			priorEur = fromTierDoc.CollectedEurCents
		}
		fromTierDoc.CollectedEurCents -= priorEur
		priorRefunded := min(m.RefundedEurCentsReported, fromTierDoc.RefundedEurCents)
		fromTierDoc.RefundedEurCents -= priorRefunded
		fromTierDoc.UpdatedAt = paidAt
		tierDoc.CollectedEurCents += priorEur
		tierDoc.RefundedEurCents += priorRefunded
		hasFromTier = true

		m.Tier = order.Tier
		m.DiscountBP = tierSpec.DiscountBP
		m.QualifyingContributionMinor += order.AmountMinor
		m.EurEquivalentCents += order.EurEquivalentCents
		if m.PaymentAmounts == nil {
			m.PaymentAmounts = map[string]dbo4qnastage.FoundingPIAmount{}
		}
		m.PaymentAmounts[input.PaymentID] = dbo4qnastage.FoundingPIAmount{
			AmountMinor:        order.AmountMinor,
			EurEquivalentCents: order.EurEquivalentCents,
			Currency:           order.Currency,
		}
		if m.HashedCardFingerprint == "" && hashedFP != "" {
			m.HashedCardFingerprint = hashedFP
		}
		m.UpgradePaymentIntentIDs = append(m.UpgradePaymentIntentIDs, input.PaymentID)
		m.History = append(m.History, dbo4qnastage.FoundingHistoryEntry{
			At:         paidAt,
			Event:      "upgraded",
			Tier:       order.Tier,
			DeltaMinor: order.AmountMinor,
			Note:       "from:" + order.UpgradeFromTier,
		})
		outcome = SettleUpgraded
	}
	if userExt.ActiveOrderID == order.OrderID {
		userExt.ActiveOrderID = ""
		userExt.ActiveOrderExpiresAt = nil
	}

	order.Status = OrderSettled
	order.PaymentIntentID = input.PaymentID
	order.SettledAt = &paidAt

	var referralRefs map[string]string
	if svc.cfg.Referrals != nil && svc.cfg.Referrals.Referrals.Store != nil {
		code, _, rerr := svc.cfg.Referrals.Referrals.FixedCodeRecording(ctx, tx, ProductID, order.PayerUID)
		if rerr != nil {
			return nil, rerr
		}
		if code.ReferrerID != "" && code.ReferrerID != order.PayerUID {
			if space.Founding != nil && space.Founding.ReferrerUID == "" {
				space.Founding.ReferrerUID = code.ReferrerID
			}
			referralRefs = map[string]string{
				"space":    input.SpaceID,
				"order":    order.OrderID,
				"referrer": code.ReferrerID,
			}
		}
	}

	return &PreparedSettlement{
		hasFromTier:    hasFromTier,
		fromTierKey:    fromTierKey,
		fromTierDoc:    fromTierDoc,
		orderKey:       oKey,
		order:          order,
		tierKey:        tKey,
		tierDoc:        tierDoc,
		spaceKey:       sKey,
		space:          space,
		userKey:        uKey,
		userExt:        userExt,
		walletPlan:     plan,
		enqueueRefresh: true,
		referralRefs:   referralRefs,
		res: SettlementResult{
			Outcome:             outcome,
			MembershipID:        space.Founding.MembershipID,
			Order:               order,
			CombinedHostingPlan: order.CombinedHostingPlan,
		},
	}, nil
}

// ApplySettleFoundingOrderTx executes the write-only mutation plan computed by
// PrepareSettleFoundingOrderTx.
func (svc *Service) ApplySettleFoundingOrderTx(ctx context.Context, tx dal.ReadwriteTransaction, prep *PreparedSettlement, fx capabilities.Effects) (SettlementResult, error) {
	if prep == nil || prep.noOp {
		if prep != nil {
			return prep.res, nil
		}
		return SettlementResult{}, nil
	}
	if prep.lateSoldOut {
		if prep.hasLateTier {
			if err := tx.Set(ctx, record.NewRecordWithData(prep.lateTierKey, &prep.lateTierDoc)); err != nil {
				return SettlementResult{}, err
			}
		}
		if err := tx.Set(ctx, record.NewRecordWithData(prep.orderKey, &prep.order)); err != nil {
			return SettlementResult{}, err
		}
		if fx != nil && prep.enqueueRefresh {
			_ = fx.Enqueue(ctx, EffectRefreshProgress, exactlyonce.MinTaskDelay, map[string]string{"campaign": prep.order.CampaignID})
		}
		if fx != nil && len(prep.lateRefundRefs) > 0 {
			if err := fx.Enqueue(ctx, EffectLateSoldOutRefund, exactlyonce.MinTaskDelay, prep.lateRefundRefs); err != nil {
				return SettlementResult{}, err
			}
		}
		return prep.res, nil
	}
	if err := wallets.WritePlan(ctx, tx, prep.walletPlan); err != nil {
		return SettlementResult{}, err
	}
	if prep.hasFromTier {
		if err := tx.Set(ctx, record.NewRecordWithData(prep.fromTierKey, &prep.fromTierDoc)); err != nil {
			return SettlementResult{}, err
		}
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.tierKey, &prep.tierDoc)); err != nil {
		return SettlementResult{}, err
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.spaceKey, &prep.space)); err != nil {
		return SettlementResult{}, err
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.userKey, &prep.userExt)); err != nil {
		return SettlementResult{}, err
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.orderKey, &prep.order)); err != nil {
		return SettlementResult{}, err
	}
	if fx != nil && prep.enqueueRefresh {
		if err := fx.Enqueue(ctx, EffectRefreshProgress, exactlyonce.MinTaskDelay, map[string]string{"campaign": prep.order.CampaignID}); err != nil {
			return SettlementResult{}, err
		}
	}
	if fx != nil && len(prep.referralRefs) > 0 {
		if err := fx.Enqueue(ctx, EffectFoundingReferral, exactlyonce.MinTaskDelay, prep.referralRefs); err != nil {
			return SettlementResult{}, err
		}
	}
	return prep.res, nil
}

type fetchedFoundingSession struct {
	unpaid bool
	input  SettlementInput
}

// CheckoutSessionHook settles completed Founding Checkout Sessions received via
// Stripe webhooks (compatible with stripesubs.OtherSessionFetcher and
// capabilities.OnEvents).
type CheckoutSessionHook struct {
	svc      *Service
	sessions SessionReader
}

// SettleCheckoutSessionHook returns the Stripe webhook settlement hook for
// completed Founding Membership Checkout Sessions.
func (svc *Service) SettleCheckoutSessionHook(sessions SessionReader) *CheckoutSessionHook {
	return &CheckoutSessionHook{svc: svc, sessions: sessions}
}

// FetchSession verifies the Checkout Session with Stripe before opening a transaction.
func (h *CheckoutSessionHook) FetchSession(ctx context.Context, ev capabilities.Event, sess stripeplumbing.SetupSession) (any, error) {
	if h == nil || h.svc == nil || h.sessions == nil {
		return nil, ErrInvalid
	}
	if sess.Mode != "payment" || sess.Metadata["founding_order"] == "" || sess.Live != h.svc.cfg.Live || ev.Live != h.svc.cfg.Live {
		return nil, fmt.Errorf("%w: invalid founding checkout session %q", ErrConflict, sess.ID)
	}
	retrieved, err := h.sessions.GetCheckoutSession(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	if retrieved.Livemode == nil || *retrieved.Livemode != h.svc.cfg.Live {
		return nil, fmt.Errorf("%w: checkout session livemode mismatch", ErrConflict)
	}
	if retrieved.PaymentStatus != "paid" {
		return fetchedFoundingSession{unpaid: true}, nil
	}
	if retrieved.PaymentIntent == "" || retrieved.AmountTotal == nil || *retrieved.AmountTotal <= 0 {
		return nil, fmt.Errorf("%w: missing payment intent or total on paid session %q", ErrConflict, sess.ID)
	}
	orderID := sess.Metadata["founding_order"]
	if v := retrieved.Metadata["founding_order"]; v != "" {
		orderID = v
	}
	spaceID := EntitlementSpaceFromMetadata(retrieved.Metadata, EntitlementSpaceFromMetadata(sess.Metadata, ""))
	var paidAt time.Time
	if ev.Created > 0 {
		paidAt = time.Unix(ev.Created, 0).UTC()
	}
	return fetchedFoundingSession{
		input: SettlementInput{
			SpaceID:         spaceID,
			OrderID:         orderID,
			PaymentID:       retrieved.PaymentIntent,
			Currency:        strings.ToUpper(retrieved.Currency),
			BillingCountry:  strings.ToUpper(strings.TrimSpace(retrieved.CustomerDetails.Address.Country)),
			AmountMinor:     *retrieved.AmountTotal,
			PaidAt:          paidAt,
			Live:            h.svc.cfg.Live,
			Account:         ev.Account,
			CardFingerprint: strings.TrimSpace(retrieved.CardFingerprint),
		},
	}, nil
}

// LoadWithFetched prepares the read-only Founding settlement plan from FetchSession output.
func (h *CheckoutSessionHook) LoadWithFetched(ctx context.Context, tx dal.ReadTransaction, _ capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], fetched any) (any, error) {
	f, ok := fetched.(fetchedFoundingSession)
	if !ok {
		return nil, ErrConflict
	}
	if f.unpaid {
		return &PreparedSettlement{noOp: true}, nil
	}
	return h.svc.PrepareSettleFoundingOrderTx(ctx, tx, f.input)
}

// Load fails closed (Stripe session reads must happen in FetchSession).
func (h *CheckoutSessionHook) Load(context.Context, dal.ReadTransaction, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]) (any, error) {
	return nil, ErrConflict
}

// Apply writes the prepared Founding settlement plan and records the outcome.
func (h *CheckoutSessionHook) Apply(ctx context.Context, tx dal.ReadwriteTransaction, st any, d *capabilities.Draft, fx capabilities.Effects) error {
	prep, ok := st.(*PreparedSettlement)
	if !ok {
		return ErrConflict
	}
	res, err := h.svc.ApplySettleFoundingOrderTx(ctx, tx, prep, fx)
	if err != nil {
		return err
	}
	if d != nil && res.Outcome != "" {
		d.Outcome = "founding_" + res.Outcome
	}
	return nil
}

// OnCheckoutSessionRoute returns a standalone capability route for products
// running Founding Checkout without stripesubs subscriptions configured.
func (svc *Service) OnCheckoutSessionRoute(eventTypes []string, sessions SessionReader) capabilities.Route {
	hook := svc.SettleCheckoutSessionHook(sessions)
	return capabilities.OnEvents(eventTypes, func(ctx context.Context, ev capabilities.Event) (any, error) {
		var sess stripeplumbing.SetupSession
		_ = json.Unmarshal(ev.Object, &sess)
		sess.Live = ev.Live
		return hook.FetchSession(ctx, ev, sess)
	}, capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, m capabilities.Message[capabilities.Event, any]) (any, error) {
			return hook.LoadWithFetched(ctx, tx, capabilities.Message[capabilities.Event, stripeplumbing.SetupSession]{Msg: m.Msg}, m.Fetched)
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st any, d *capabilities.Draft, fx capabilities.Effects) error {
			return hook.Apply(ctx, tx, st, d, fx)
		},
	))
}

// resolveFoundingMembershipForPayment finds the current SpaceDbo holding the
// Founding Membership for a PaymentIntent, automatically following Personal ->
// Business transfers (AC-14) via payer_uid or founding_order -> userExt.FoundingSpaceID.
func resolveFoundingMembershipForPayment(ctx context.Context, tx dal.ReadTransaction, entitleSpace string, md map[string]string, pi string) (string, *dbo4qnastage.FoundingMembershipDbo, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) == nil {
		var space dbo4qnastage.SpaceDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(entitleSpace)), &space))
		if err != nil && !record.IsNotFound(err) {
			return "", nil, err
		}
		if space.Founding != nil && space.Founding.HasPaymentIntent(pi) {
			return entitleSpace, space.Founding, nil
		}
	}
	payerUID := ""
	if md != nil {
		payerUID = md["payer_uid"]
		if payerUID == "" && md["founding_order"] != "" && coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) == nil {
			var ord dbo4qnastage.FoundingOrderDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey(coretypes.SpaceID(entitleSpace), md["founding_order"]), &ord))
			if err != nil && !record.IsNotFound(err) {
				return "", nil, err
			}
			payerUID = ord.PayerUID
		}
	}
	if payerUID != "" {
		var u dbo4qnastage.UserExtDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(payerUID), &u))
		if err != nil && !record.IsNotFound(err) {
			return "", nil, err
		}
		if u.FoundingSpaceID != "" && u.FoundingSpaceID != entitleSpace && coretypes.ValidateSpaceID(coretypes.SpaceID(u.FoundingSpaceID)) == nil {
			var curSpace dbo4qnastage.SpaceDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(u.FoundingSpaceID)), &curSpace))
			if err != nil && !record.IsNotFound(err) {
				return "", nil, err
			}
			if curSpace.Founding != nil && curSpace.Founding.HasPaymentIntent(pi) {
				return u.FoundingSpaceID, curSpace.Founding, nil
			}
		}
	}
	return "", nil, nil
}

// SessionExpiredRoute releases Founding Checkout reservations immediately when
// Stripe emits checkout.session.expired for a Founding order (G3-02).
func (svc *Service) SessionExpiredRoute() capabilities.Route {
	return capabilities.OnEvents([]string{"checkout.session.expired"}, nil, capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, msg capabilities.Message[capabilities.Event, struct{}]) (preparedExpire, error) {
			var sess stripeplumbing.SetupSession
			_ = json.Unmarshal(msg.Msg.Object, &sess)
			orderID := sess.Metadata["founding_order"]
			if orderID == "" || msg.Msg.Live != svc.cfg.Live {
				return preparedExpire{}, nil
			}
			spaceID := EntitlementSpaceFromMetadata(sess.Metadata, "")
			prep, err := svc.PrepareExpireOrderTx(ctx, tx, spaceID, orderID, true)
			if err == ErrNotFound || err == ErrInvalid {
				return preparedExpire{}, nil
			}
			return prep, err
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, prep preparedExpire, d *capabilities.Draft, _ capabilities.Effects) error {
			expired, err := svc.ApplyExpireOrderTx(ctx, tx, prep)
			if err != nil {
				return err
			}
			if d != nil {
				if expired {
					d.Outcome = "founding_session_expired"
				} else {
					d.Outcome = "noop"
				}
			}
			return nil
		},
	))
}

// OriginLegs returns the Paymentus G2 Origin (Credit leg + any G5 referral Hold
// legs) for a settled Founding PaymentIntent, or a header-only Origin for an
// unsettled OrderLateSoldOut PI awaiting automatic refund (G3-05).
func OriginLegs(ctx context.Context, tx dal.ReadTransaction, entitleSpace string, pay moneymodule.Payment) (moneymodule.Origin, bool, error) {
	if !paymentreversal.ValidPaymentID(pay.ID) {
		return moneymodule.Origin{}, false, nil
	}
	resolvedSpace, m, err := resolveFoundingMembershipForPayment(ctx, tx, entitleSpace, pay.Metadata, pay.ID)
	if err != nil {
		return moneymodule.Origin{}, false, err
	}
	if m == nil {
		if orderID := pay.Metadata["founding_order"]; orderID != "" && coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) == nil {
			var ord dbo4qnastage.FoundingOrderDbo
			if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey(coretypes.SpaceID(entitleSpace), orderID), &ord)); err != nil {
				if !record.IsNotFound(err) {
					return moneymodule.Origin{}, false, err
				}
			} else if ord.Status == OrderLateSoldOut && ord.PaymentIntentID == pay.ID {
				return moneymodule.Origin{
					Header: paymentreversal.Header{Product: ProductID, SpaceID: ord.PayingSpaceID, Live: pay.Live},
				}, true, nil
			}
		}
		return moneymodule.Origin{}, false, nil
	}
	payingSpace := m.PayingSpaceID
	if payingSpace == "" {
		payingSpace = resolvedSpace
	}
	hd := paymentreversal.Header{Product: ProductID, SpaceID: payingSpace, Live: pay.Live}
	creditLegs, err := moneymodule.ReceiptLegs(ctx, tx, moneymodule.Candidate{
		Key:       GrantReceiptKey(pay.ID, pay.Currency),
		Space:     payingSpace,
		Direction: paymentreversal.Credit,
		Kind:      paymentreversal.KindService,
		Expected:  true,
	})
	if err != nil {
		return moneymodule.Origin{}, false, err
	}
	legs := append([]paymentreversal.Leg(nil), creditLegs...)
	for _, rh := range m.ReferralHolds {
		if rh.PaymentID != pay.ID {
			continue
		}
		hk, err := wallets.HoldKey(ProductID, rh.EarningID, pay.Currency)
		if err != nil {
			return moneymodule.Origin{}, false, err
		}
		holdLegs, err := moneymodule.ReceiptLegs(ctx, tx, moneymodule.Candidate{
			Key:       hk,
			Space:     rh.BeneficiarySpaceID,
			Direction: paymentreversal.Hold,
			Kind:      paymentreversal.KindHold,
		})
		if err != nil {
			return moneymodule.Origin{}, false, err
		}
		legs = append(legs, holdLegs...)
	}
	return moneymodule.Origin{Header: hd, Legs: legs}, true, nil
}

// SpaceOwners returns the configured Space owner checker.
func (svc *Service) SpaceOwners() SpaceOwnerChecker {
	if svc == nil {
		return nil
	}
	return svc.cfg.SpaceOwners
}

// Referrals returns the configured Founding referral hold config (or nil).
func (svc *Service) Referrals() *ReferralHoldConfig {
	if svc == nil {
		return nil
	}
	return svc.cfg.Referrals
}

// FoundingReferralAction builds the G5 earning-hold action for a settled Founding order.
func FoundingReferralAction(spaceID, orderID, beneficiarySpaceID string) exactlyonce.Action {
	return exactlyonce.Action{
		ID:      HashActionID("fref", spaceID, orderID),
		Product: ProductID,
		Type:    ActionReferralCommission,
		Refs: map[string]string{
			"space":            spaceID,
			"order":            orderID,
			"beneficiarySpace": beneficiarySpaceID,
		},
	}
}

type referralHoldApplyState struct {
	hasHold  bool
	spaceKey *record.Key
	space    dbo4qnastage.SpaceDbo
}

// ReferralCommissionRoute returns AskStage's Founding Membership G5 referral hold
// action (6% / 6 months / 120-day hold; EUR & USD parity; zero duplicate commission
// when credits are spent).
func ReferralCommissionRoute(cfg ReferralHoldConfig, nowFn func() time.Time) (capabilities.ActionRoute, error) {
	if cfg.Referrals.Store == nil || cfg.Spaces == nil {
		return capabilities.ActionRoute{}, ErrInvalid
	}
	if cfg.RateBP <= 0 {
		cfg.RateBP = ReferralRateBP
	}
	if cfg.HoldDays <= 0 {
		cfg.HoldDays = ReferralHoldDays
	}
	if cfg.DurationMonths <= 0 {
		cfg.DurationMonths = ReferralDurationMonths
	}
	if nowFn == nil {
		nowFn = time.Now
	}

	hook := moneymodule.WithEarningHold(
		func(ctx context.Context, tx dal.ReadTransaction, in capabilities.Message[capabilities.Action, struct{}]) (referralHoldApplyState, moneymodule.EarningHoldSpec, error) {
			refs := in.Msg.Refs
			spaceID, orderID, beneficiarySpace := refs["space"], refs["order"], refs["beneficiarySpace"]
			if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil || orderID == "" || coretypes.ValidateSpaceID(coretypes.SpaceID(beneficiarySpace)) != nil {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, fmt.Errorf("%w: invalid founding referral refs", ErrInvalid)
			}
			var order dbo4qnastage.FoundingOrderDbo
			if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey(coretypes.SpaceID(spaceID), orderID), &order)); err != nil {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, err
			}
			if order.Status != OrderSettled || !paymentreversal.ValidPaymentID(order.PaymentIntentID) {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, fmt.Errorf("%w: founding order not settled", ErrConflict)
			}
			sKey := dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID))
			var space dbo4qnastage.SpaceDbo
			if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, err
			}
			if space.Founding == nil || space.Founding.Status != StatusActive {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, nil
			}
			code, _, err := cfg.Referrals.FixedCodeRecording(ctx, tx, ProductID, order.PayerUID)
			if err != nil {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, err
			}
			if code.ReferrerID == "" {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, nil
			}
			earnedAt := nowFn().UTC().Truncate(time.Microsecond)
			if order.SettledAt != nil && !order.SettledAt.IsZero() {
				earnedAt = order.SettledAt.UTC().Truncate(time.Microsecond)
			}
			if code.RecordedAt != nil && !earnedAt.Before(code.RecordedAt.UTC().AddDate(0, cfg.DurationMonths, 0)) {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, nil
			}
			// Strict self-referral barrier across payer UID, entitlement Space, and PayingSpaceID.
			if beneficiarySpace == spaceID || beneficiarySpace == order.PayingSpaceID || code.ReferrerID == order.PayerUID {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, fmt.Errorf("%w: self-referral refused", exactlyonce.ErrRefused)
			}
			amount := walletdbo.CommissionAmount(order.AmountMinor, cfg.RateBP)
			if amount <= 0 {
				return referralHoldApplyState{}, moneymodule.EarningHoldSpec{}, nil
			}
			earningID := HashActionID("fref", spaceID, orderID)
			holdDur := time.Duration(cfg.HoldDays) * 24 * time.Hour
			now := nowFn().UTC().Truncate(time.Microsecond)
			releaseAt := earnedAt.Add(holdDur)
			if !releaseAt.After(now.Add(exactlyonce.MinTaskDelay)) {
				releaseAt = now.Add(holdDur)
			}
			alreadyRecorded := false
			for _, rh := range space.Founding.ReferralHolds {
				if rh.EarningID == earningID {
					alreadyRecorded = true
					break
				}
			}
			if !alreadyRecorded {
				space.Founding.ReferralHolds = append(space.Founding.ReferralHolds, dbo4qnastage.FoundingReferralHold{
					EarningID:          earningID,
					BeneficiarySpaceID: beneficiarySpace,
					OrderID:            orderID,
					PaymentID:          order.PaymentIntentID,
				})
			}
			spec := moneymodule.EarningHoldSpec{
				BeneficiarySpaceID: beneficiarySpace,
				Actor:              wallets.System("qnastage_founding_referral"),
				Product:            ProductID,
				Currency:           order.Currency,
				AmountMinor:        amount,
				Operation:          "founding_referral",
				Account:            cfg.Account,
				Hold: wallets.HoldLeg{
					EarningID:      earningID,
					BeneficiaryUID: code.ReferrerID,
					Kind:           wallets.EarningKindReferralCommission,
					ProductRef:     spaceID + "/" + orderID,
					BaseMinor:      order.AmountMinor,
					BaseKind:       string(walletdbo.EarningBaseKindGrossPaid),
					RateBP:         cfg.RateBP,
					EarnedAt:       earnedAt,
					ReleaseAt:      releaseAt,
					PaymentID:      order.PaymentIntentID,
				},
			}
			return referralHoldApplyState{hasHold: true, spaceKey: sKey, space: space}, spec, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st referralHoldApplyState, out moneymodule.HoldOutcome, d *capabilities.Draft, _ capabilities.Effects) error {
			if !st.hasHold {
				d.Outcome = "no_commission"
				return nil
			}
			if out.Reconcile {
				d.Outcome = "referral_held_reconcile"
			} else {
				d.Outcome = "referral_held"
			}
			return tx.Set(ctx, record.NewRecordWithData(st.spaceKey, &st.space))
		},
	)
	return capabilities.OnAction[struct{}](ActionReferralCommission, nil, hook), nil
}

// EntitlementSpaceFromMetadata reads the Founding entitlement space stamped by
// Founding Checkout (or defaults to payingSpace).
func EntitlementSpaceFromMetadata(md map[string]string, fallbackSpace string) string {
	if md != nil {
		if sp := md["entitlement_space"]; sp != "" {
			return sp
		}
		if sp := md[stripemeta.KeySpace]; sp != "" {
			return sp
		}
	}
	return fallbackSpace
}
