package founding4qnastage

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ReferralHoldConfig configures Founding Membership 6% / 6m / 120d G5 referral holds.
type ReferralHoldConfig struct {
	Referrals      referral4invitus.Config
	Spaces         interface {
		Resolve(ctx context.Context, uid string) (string, error)
	}
	Account        string
	RateBP         int64
	HoldDays       int
	DurationMonths int
}

// ServiceConfig wires dependencies for Founding Membership domain operations.
type ServiceConfig struct {
	DB                dal.DB
	Scope             string
	Live              bool
	SpaceOwners       SpaceOwnerChecker
	PersonalSpaces    contract4paymentus.PersonalSpaces
	Checkout          CheckoutClient
	Scheduler         TaskScheduler
	StripeProducts    StripeProductCatalog
	Offer             s.FoundingOffer
	FingerprintSecret []byte
	Referrals         *ReferralHoldConfig
	ActiveShows       ActiveShowChecker
	SubWithdrawer     DiscountedSubWithdrawer
	Money             *moneymodule.Module[any]
	Account           string
	Now               func() time.Time
}

// Service exposes Founding Membership checkout, expiry, settlement, policy,
// directory, transfer, and price-resolution operations.
type Service struct {
	cfg ServiceConfig
}

// NewService validates cfg and returns a Service.
func NewService(cfg ServiceConfig) (*Service, error) {
	if cfg.DB == nil {
		return nil, ErrInvalid
	}
	if cfg.Offer.CampaignID == "" {
		cfg.Offer = s.DefaultFoundingOffer()
	}
	if cfg.StripeProducts.EURTaxBehavior == "" {
		cfg.StripeProducts.EURTaxBehavior = "inclusive"
	}
	if cfg.StripeProducts.USDTaxBehavior == "" {
		cfg.StripeProducts.USDTaxBehavior = "exclusive"
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{cfg: cfg}, nil
}

// StartCheckoutRequest describes a customer's Founding Membership or upgrade checkout request.
type StartCheckoutRequest struct {
	PayerUID        string
	SpaceID         string
	PayingSpaceID   string
	CampaignID      string
	Tier            string
	BillingCountry  string
	Currency        string // optional: if set, must match resolved billing-country currency lock
	Upgrade         bool
	SuccessURL      string
	CancelURL       string
	CardFingerprint string // optional caller-supplied fingerprint for pre-check
	CombinedPlan    *FoundingCombinedPlan
}

// FoundingCombinedPlan optionally selects an initial discounted hosting plan at Founding checkout.
type FoundingCombinedPlan struct {
	OfferVersion string `json:"offerVersion"`
	Plan         string `json:"plan"`
}

// StartCheckoutResult contains the created reservation order and Stripe Checkout URL.
type StartCheckoutResult struct {
	Order              FoundingOrderView
	CheckoutSessionID  string
	CheckoutURL        string
}

// FoundingOrderView mirrors FoundingOrderDbo for service callers.
type FoundingOrderView struct {
	OrderID            string    `json:"orderId"`
	SpaceID            string    `json:"spaceId"`
	PayingSpaceID      string    `json:"payingSpaceId"`
	CampaignID         string    `json:"campaignId"`
	Tier               string    `json:"tier"`
	UpgradeFromTier    string    `json:"upgradeFromTier,omitempty"`
	Status             string    `json:"status"`
	Currency           string    `json:"currency"`
	AmountMinor        int64     `json:"amountMinor"`
	EurEquivalentCents int64     `json:"eurEquivalentCents"`
	ExpiresAt          time.Time `json:"expiresAt"`
}

func validateReturnURL(rawURL string, live bool) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return ErrInvalid
	}
	host := strings.ToLower(u.Hostname())
	allowedHost := host == "askstage.tv" || strings.HasSuffix(host, ".askstage.tv") ||
		host == "qnastage.tv" || strings.HasSuffix(host, ".qnastage.tv")
	if !live && (host == "localhost" || host == "127.0.0.1") {
		allowedHost = true
	}
	if !allowedHost {
		return ErrInvalid
	}
	if u.Scheme == "https" {
		return nil
	}
	if !live && u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1") {
		return nil
	}
	return ErrInvalid
}

// StartCheckout validates eligibility, atomically reserves a tier place with a
// hold above Stripe's 30-minute floor, opens a payment-mode Stripe Checkout Session
// using AskStage's Personal Space customer, and schedules an expiry release task.
func (svc *Service) StartCheckout(ctx context.Context, req StartCheckoutRequest) (StartCheckoutResult, error) {
	if req.PayerUID == "" || req.CampaignID == "" || TierRank(req.Tier) == 0 ||
		validateReturnURL(req.SuccessURL, svc.cfg.Live) != nil ||
		validateReturnURL(req.CancelURL, svc.cfg.Live) != nil {
		return StartCheckoutResult{}, ErrInvalid
	}
	entitleSpace := coretypes.SpaceID(req.SpaceID)
	if coretypes.ValidateSpaceID(entitleSpace) != nil {
		return StartCheckoutResult{}, ErrInvalid
	}
	resolvedPaying := req.PayingSpaceID
	if svc.cfg.PersonalSpaces != nil {
		personalSpace, err := svc.cfg.PersonalSpaces.Resolve(ctx, req.PayerUID)
		if err != nil {
			return StartCheckoutResult{}, ErrUnauthorized
		}
		if resolvedPaying == "" {
			resolvedPaying = personalSpace
		} else if resolvedPaying != personalSpace {
			return StartCheckoutResult{}, ErrUnauthorized
		}
	} else if resolvedPaying == "" {
		resolvedPaying = string(entitleSpace)
	}
	payingSpace := coretypes.SpaceID(resolvedPaying)
	if coretypes.ValidateSpaceID(payingSpace) != nil {
		return StartCheckoutResult{}, ErrInvalid
	}
	currency := s.ResolveCurrencyForBillingCountry(req.BillingCountry)
	if req.Currency != "" && !strings.EqualFold(req.Currency, currency) {
		return StartCheckoutResult{}, ErrCurrencyMismatch
	}
	if currency == "USD" {
		if svc.cfg.Live && !svc.cfg.StripeProducts.AllowLiveUSD {
			return StartCheckoutResult{}, ErrLiveUSDDisabled
		}
		if svc.cfg.Checkout != nil && svc.cfg.StripeProducts.USDProductID == "" {
			return StartCheckoutResult{}, ErrLiveUSDDisabled
		}
	}
	if req.CombinedPlan != nil {
		offer, err := s.VersionedOfferInCurrency(req.CombinedPlan.OfferVersion, req.CombinedPlan.Plan, currency)
		if err != nil || !offer.DiscountEligible() {
			return StartCheckoutResult{}, ErrInvalid
		}
	}
	if svc.cfg.SpaceOwners != nil {
		ok, err := svc.cfg.SpaceOwners.IsOwner(ctx, req.PayerUID, entitleSpace)
		if err != nil {
			return StartCheckoutResult{}, err
		}
		if !ok {
			return StartCheckoutResult{}, ErrUnauthorized
		}
		if payingSpace != entitleSpace {
			okPay, err := svc.cfg.SpaceOwners.IsOwner(ctx, req.PayerUID, payingSpace)
			if err != nil {
				return StartCheckoutResult{}, err
			}
			if !okPay {
				return StartCheckoutResult{}, ErrUnauthorized
			}
		}
	}

	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	expiresAt := now.Add(ReservationTTL)
	orderID, err := GenerateID("fo")
	if err != nil {
		return StartCheckoutResult{}, err
	}

	hashedFP := HashPaymentFingerprint(svc.cfg.FingerprintSecret, req.CardFingerprint)

	var order dbo4qnastage.FoundingOrderDbo
	var tierName string
	err = svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		cfgKey := dal4qnastage.NewFoundingConfigKey(req.CampaignID)
		var cfg dbo4qnastage.FoundingConfigDbo
		err := tx.Get(ctx, record.NewRecordWithData(cfgKey, &cfg))
		if record.IsNotFound(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cfg.Status != CampaignActive {
			return ErrCampaignNotActive
		}
		if hashedFP != "" && cfg.BannedFingerprints[hashedFP] {
			return ErrRejoinBlocked
		}

		var targetSpec *dbo4qnastage.FoundingConfigTier
		for i := range cfg.Tiers {
			if cfg.Tiers[i].ID == req.Tier {
				targetSpec = &cfg.Tiers[i]
				break
			}
		}
		if targetSpec == nil {
			return ErrInvalid
		}
		tierName = targetSpec.Name

		contribMinor := int64(targetSpec.ContributionEUR)
		if currency == "USD" {
			contribMinor = int64(targetSpec.ContributionUSD)
		}
		eurEq := int64(targetSpec.ContributionEUR)
		if contribMinor <= 0 || eurEq <= 0 {
			return ErrInvalid
		}

		uKey := dal4qnastage.NewUserExtKey(req.PayerUID)
		var userExt dbo4qnastage.UserExtDbo
		err = tx.Get(ctx, record.NewRecordWithData(uKey, &userExt))
		if err != nil && !record.IsNotFound(err) {
			return err
		}
		cutoff := now.Add(-time.Hour)
		var recentTimes []time.Time
		for _, ts := range userExt.RecentOrderTimes {
			if !ts.Before(cutoff) {
				recentTimes = append(recentTimes, ts)
			}
		}
		if len(recentTimes) >= MaxActiveHoldsPerUserHour {
			return ErrVelocityLimit
		}
		recentTimes = append(recentTimes, now)
		userExt.RecentOrderTimes = recentTimes
		userExt.ActiveOrderID = orderID
		userExt.ActiveOrderExpiresAt = &expiresAt
		for _, term := range userExt.FoundingTerminated {
			if term.BlockRejoin {
				return ErrRejoinBlocked
			}
			if hashedFP != "" {
				for _, fp := range term.HashedPaymentFingerprints {
					if fp == hashedFP {
						return ErrRejoinBlocked
					}
				}
			}
		}

		var space dbo4qnastage.SpaceDbo
		err = tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(entitleSpace), &space))
		if err != nil && !record.IsNotFound(err) {
			return err
		}

		amountMinor := contribMinor
		eurDelta := eurEq
		upgradeFrom := ""

		if req.Upgrade {
			m := space.Founding
			if m == nil || m.Status != StatusActive || m.CampaignID != req.CampaignID ||
				m.OfferVersion != cfg.OfferVersion || m.Currency != currency ||
				TierRank(req.Tier) <= TierRank(m.Tier) {
				return ErrUpgradeInvalid
			}
			amountMinor = contribMinor - m.QualifyingContributionMinor
			eurDelta = eurEq - m.EurEquivalentCents
			if amountMinor <= 0 || eurDelta <= 0 {
				return ErrUpgradeInvalid
			}
			upgradeFrom = m.Tier
		} else {
			if userExt.FoundingSpaceID != "" || space.Founding != nil {
				return ErrAlreadyMember
			}
		}

		tierKey := dal4qnastage.NewFoundingTierKey(req.CampaignID, req.Tier)
		var tierDoc dbo4qnastage.FoundingTierDbo
		err = tx.Get(ctx, record.NewRecordWithData(tierKey, &tierDoc))
		if record.IsNotFound(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if tierDoc.Sold+tierDoc.Reserved >= tierDoc.Allocated {
			return ErrTierSoldOut
		}
		tierDoc.Reserved++
		tierDoc.UpdatedAt = now
		if err := tx.Set(ctx, record.NewRecordWithData(tierKey, &tierDoc)); err != nil {
			return err
		}
		if err := tx.Set(ctx, record.NewRecordWithData(uKey, &userExt)); err != nil {
			return err
		}

		var combined *dbo4qnastage.FoundingCombinedPlanDbo
		if req.CombinedPlan != nil {
			combined = &dbo4qnastage.FoundingCombinedPlanDbo{
				OfferVersion: req.CombinedPlan.OfferVersion,
				Plan:         req.CombinedPlan.Plan,
			}
		}

		order = dbo4qnastage.FoundingOrderDbo{
			OrderID:             orderID,
			CampaignID:          req.CampaignID,
			OfferVersion:        cfg.OfferVersion,
			Tier:                req.Tier,
			UpgradeFromTier:     upgradeFrom,
			Currency:            currency,
			AmountMinor:         amountMinor,
			EurEquivalentCents:  eurDelta,
			PayerUID:            req.PayerUID,
			PayingSpaceID:       resolvedPaying,
			CombinedHostingPlan: combined,
			Status:              OrderReserved,
			CreatedAt:           now,
			ExpiresAt:           expiresAt,
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey(entitleSpace, orderID), &order))
	})
	if err != nil {
		return StartCheckoutResult{}, err
	}

	var session stripeplumbing.CheckoutSession
	if svc.cfg.Checkout != nil {
		custID, err := svc.cfg.Checkout.EnsureProductPayerCustomer(ctx, svc.cfg.Scope, ProductID, resolvedPaying)
		if err != nil {
			_ = svc.cancelReservation(ctx, entitleSpace, req.CampaignID, req.Tier, orderID)
			return StartCheckoutResult{}, err
		}
		stripeProdID := svc.cfg.StripeProducts.EURProductID
		taxBehavior := svc.cfg.StripeProducts.EURTaxBehavior
		if currency == "USD" {
			stripeProdID = svc.cfg.StripeProducts.USDProductID
			taxBehavior = svc.cfg.StripeProducts.USDTaxBehavior
		}
		productName := tierName
		if productName == "" {
			productName = "AskStage Founding Membership (" + req.Tier + ")"
		}
		if order.UpgradeFromTier != "" {
			productName = productName + " (Upgrade)"
		}
		stripeExpiresAt := max(expiresAt.Unix(), svc.cfg.Now().UTC().Add(31*time.Minute).Unix())
		session, err = svc.cfg.Checkout.CreateCheckoutSession(ctx, stripeplumbing.CheckoutSessionRequest{
			CustomerID:         custID,
			ProviderProductID:  stripeProdID,
			TaxBehavior:        taxBehavior,
			AutomaticTax:       true,
			ExpiresAt:          stripeExpiresAt,
			AmountCents:        order.AmountMinor,
			Currency:           currency,
			ProductName:        productName,
			SuccessURL:         req.SuccessURL,
			CancelURL:          req.CancelURL,
			ClientReferenceID:  orderID,
			IdempotencyKey:     "founding:checkout:" + orderID,
			SetupFutureUsage:   "off_session",
			PaymentMethodTypes: []string{"card"},
			Owner: stripemeta.Owner{
				Product: ProductID,
				Scope:   svc.cfg.Scope,
				Space:   resolvedPaying,
				Ref:     orderID,
			},
			Metadata: map[string]string{
				"entitlement_space": req.SpaceID,
				"founding_order":    orderID,
				"payer_uid":         req.PayerUID,
				"campaign_id":       req.CampaignID,
				"tier":              req.Tier,
				"upgrade_from":      order.UpgradeFromTier,
			},
		})
		if err != nil {
			_ = svc.cancelReservation(ctx, entitleSpace, req.CampaignID, req.Tier, orderID)
			return StartCheckoutResult{}, err
		}
		if err := svc.attachCheckoutSession(ctx, entitleSpace, orderID, session.ID); err != nil {
			return StartCheckoutResult{}, err
		}
	}

	if svc.cfg.Scheduler != nil {
		if err := svc.cfg.Scheduler.ScheduleOrderExpiry(ctx, req.SpaceID, orderID, expiresAt); err != nil {
			return StartCheckoutResult{}, fmt.Errorf("schedule order expiry: %w", err)
		}
	}

	return StartCheckoutResult{
		Order: FoundingOrderView{
			OrderID:            order.OrderID,
			SpaceID:            req.SpaceID,
			PayingSpaceID:      order.PayingSpaceID,
			CampaignID:         order.CampaignID,
			Tier:               order.Tier,
			UpgradeFromTier:    order.UpgradeFromTier,
			Status:             order.Status,
			Currency:           order.Currency,
			AmountMinor:        order.AmountMinor,
			EurEquivalentCents: order.EurEquivalentCents,
			ExpiresAt:          order.ExpiresAt,
		},
		CheckoutSessionID: session.ID,
		CheckoutURL:       session.URL,
	}, nil
}

func (svc *Service) cancelReservation(ctx context.Context, spaceID coretypes.SpaceID, campaignID, tier, orderID string) error {
	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	return svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		oKey := dal4qnastage.NewFoundingOrderKey(spaceID, orderID)
		var order dbo4qnastage.FoundingOrderDbo
		if err := tx.Get(ctx, record.NewRecordWithData(oKey, &order)); err != nil {
			if record.IsNotFound(err) {
				return nil
			}
			return err
		}
		if order.Status != OrderReserved {
			return nil
		}
		tKey := dal4qnastage.NewFoundingTierKey(campaignID, tier)
		var tierDoc dbo4qnastage.FoundingTierDbo
		if err := tx.Get(ctx, record.NewRecordWithData(tKey, &tierDoc)); err != nil {
			return err
		}
		if tierDoc.Reserved > 0 {
			tierDoc.Reserved--
		}
		tierDoc.UpdatedAt = now
		if err := tx.Set(ctx, record.NewRecordWithData(tKey, &tierDoc)); err != nil {
			return err
		}
		order.Status = OrderCanceled
		return tx.Set(ctx, record.NewRecordWithData(oKey, &order))
	})
}

func (svc *Service) attachCheckoutSession(ctx context.Context, spaceID coretypes.SpaceID, orderID, sessionID string) error {
	return svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		oKey := dal4qnastage.NewFoundingOrderKey(spaceID, orderID)
		var order dbo4qnastage.FoundingOrderDbo
		if err := tx.Get(ctx, record.NewRecordWithData(oKey, &order)); err != nil {
			return err
		}
		order.CheckoutSessionID = sessionID
		return tx.Set(ctx, record.NewRecordWithData(oKey, &order))
	})
}

type preparedExpire struct {
	expire   bool
	orderKey *record.Key
	order    dbo4qnastage.FoundingOrderDbo
	tierKey  *record.Key
	tierDoc  dbo4qnastage.FoundingTierDbo
}

// PrepareExpireOrderTx reads order and tier state to release an unpaid reservation
// when forceExpired is true or now >= order.ExpiresAt.
func (svc *Service) PrepareExpireOrderTx(ctx context.Context, tx dal.ReadTransaction, spaceID, orderID string, forceExpired bool) (preparedExpire, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil || orderID == "" {
		return preparedExpire{}, ErrInvalid
	}
	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	oKey := dal4qnastage.NewFoundingOrderKey(coretypes.SpaceID(spaceID), orderID)
	var order dbo4qnastage.FoundingOrderDbo
	if err := tx.Get(ctx, record.NewRecordWithData(oKey, &order)); err != nil {
		if record.IsNotFound(err) {
			return preparedExpire{}, ErrNotFound
		}
		return preparedExpire{}, err
	}
	if order.Status != OrderReserved || (!forceExpired && now.Before(order.ExpiresAt)) {
		return preparedExpire{}, nil
	}
	tKey := dal4qnastage.NewFoundingTierKey(order.CampaignID, order.Tier)
	var tierDoc dbo4qnastage.FoundingTierDbo
	if err := tx.Get(ctx, record.NewRecordWithData(tKey, &tierDoc)); err != nil {
		return preparedExpire{}, err
	}
	if tierDoc.Reserved > 0 {
		tierDoc.Reserved--
	}
	tierDoc.UpdatedAt = now
	order.Status = OrderExpired
	return preparedExpire{
		expire:   true,
		orderKey: oKey,
		order:    order,
		tierKey:  tKey,
		tierDoc:  tierDoc,
	}, nil
}

// ApplyExpireOrderTx persists a reservation release prepared by PrepareExpireOrderTx.
func (svc *Service) ApplyExpireOrderTx(ctx context.Context, tx dal.ReadwriteTransaction, prep preparedExpire) (bool, error) {
	if !prep.expire {
		return false, nil
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.tierKey, &prep.tierDoc)); err != nil {
		return false, err
	}
	if err := tx.Set(ctx, record.NewRecordWithData(prep.orderKey, &prep.order)); err != nil {
		return false, err
	}
	return true, nil
}

// ExpireOrder atomically releases an unpaid reservation whose ExpiresAt <= now.
// Idempotent when already settled, expired, or canceled.
func (svc *Service) ExpireOrder(ctx context.Context, spaceID, orderID string) (bool, error) {
	expired := false
	err := svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		prep, err := svc.PrepareExpireOrderTx(ctx, tx, spaceID, orderID, false)
		if err != nil {
			return err
		}
		expired, err = svc.ApplyExpireOrderTx(ctx, tx, prep)
		return err
	})
	return expired, err
}

// ScheduleExpiryAction builds an idempotent exactlyonce action that enqueues
// EffectExpireOrder to release an unpaid reservation at expiresAt.
func ScheduleExpiryAction(spaceID, orderID string, expiresAt time.Time) exactlyonce.Action {
	return exactlyonce.Action{
		ID:      HashActionID("fexp", spaceID, orderID),
		Product: ProductID,
		Type:    ActionScheduleExpiry,
		Refs: map[string]string{
			"space":      spaceID,
			"order":      orderID,
			"expires_at": strconv.FormatInt(expiresAt.UTC().Unix(), 10),
		},
	}
}

// ScheduleExpiryRoute schedules delayed EffectExpireOrder tasks inside exactlyonce.
func (svc *Service) ScheduleExpiryRoute() capabilities.ActionRoute {
	return capabilities.OnAction(ActionScheduleExpiry, nil, capabilities.HookFuncs(
		func(_ context.Context, _ dal.ReadTransaction, msg capabilities.Message[capabilities.Action, struct{}]) (capabilities.Action, error) {
			refs := msg.Msg.Refs
			if coretypes.ValidateSpaceID(coretypes.SpaceID(refs["space"])) != nil || refs["order"] == "" {
				return capabilities.Action{}, ErrInvalid
			}
			return msg.Msg, nil
		},
		func(ctx context.Context, _ dal.ReadwriteTransaction, a capabilities.Action, d *capabilities.Draft, fx capabilities.Effects) error {
			delay := ReservationTTL
			if raw := a.Refs["expires_at"]; raw != "" {
				if unix, err := strconv.ParseInt(raw, 10, 64); err == nil {
					delay = time.Unix(unix, 0).UTC().Sub(svc.cfg.Now().UTC())
				}
			}
			if delay < exactlyonce.MinTaskDelay {
				delay = exactlyonce.MinTaskDelay
			}
			d.Outcome = "scheduled"
			return fx.Enqueue(ctx, EffectExpireOrder, delay, map[string]string{
				"space": a.Refs["space"],
				"order": a.Refs["order"],
			})
		},
	))
}

// ExpireOrderTask releases expired unpaid reservations when EffectExpireOrder fires.
func (svc *Service) ExpireOrderTask() capabilities.Task {
	return capabilities.OnTask(EffectExpireOrder, capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, ref capabilities.TaskRef) (preparedExpire, error) {
			prep, err := svc.PrepareExpireOrderTx(ctx, tx, ref.Refs["space"], ref.Refs["order"], false)
			if err == ErrNotFound {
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
					d.Outcome = "expired"
				} else {
					d.Outcome = "noop"
				}
			}
			return nil
		},
	))
}
