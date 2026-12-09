package purchase4qnastage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SubscriptionsConfig configures AskStage's bounded/recurring host
// subscriptions on Paymentus G7 (stripesubs) with K7b RenewalGate
// (plan generic-paymentus §3 G7, lane C-Q2).
type SubscriptionsConfig struct {
	// Stripe returns the G7 Stripe client (which also implements
	// stripesubs.GateStripe) for live or test mode.
	Stripe func(live bool) stripesubs.Stripe
	// Catalog optionally validates and resolves registered recurring Stripe
	// price IDs. Required whenever explicit PriceIDs are supplied.
	Catalog *s.SubscriptionCatalog
	// StripeProductID is the Stripe product ID used when inline price_data is
	// sent (optional when Catalog is used).
	StripeProductID string
	// ProductScopedCustomer isolates Stripe customer.balance per product.
	ProductScopedCustomer bool
	// TaxMode optionally resolves per-currency paid-credit tax mode
	// (defaults to stripesubs.TaxModeOff until written Irish VAT ruling).
	TaxMode func(currency string) string
	// AllowUSD allows USD recurring AskStage subscriptions when configured.
	AllowUSD bool
}

// SubscriptionCheckoutRequest opens a G7 setup-mode Checkout (SaveCard) for a
// bounded AskStage host subscription.
type SubscriptionCheckoutRequest struct {
	SpaceID     string
	PayerUserID string
	// Ref is AskStage's unique start reference (never reused; [A-Za-z0-9_]{1,120}).
	Ref        string
	RequestID  string
	Live       bool
	Offer      s.Offer
	Price      stripeplumbing.SubscriptionPrice
	Channel    s.RenewalReference
	StartLater bool
	SuccessURL string
	CancelURL  string
}

// ApproveRenewalRequest approves one exact upcoming billing period at an offer
// and price through K7b RenewalGate (also used for price changes with
// proration_behavior=none).
type ApproveRenewalRequest struct {
	ActionID    string
	SpaceID     string
	PayerUserID string
	Ref         string
	PeriodStart time.Time
	Offer       s.Offer
	Price       stripeplumbing.SubscriptionPrice
}

// subRefPattern satisfies both stripesubs.idPattern ([A-Za-z0-9_.:]{1,128})
// and Firestore purchase document ID rules when prefixed with "sub_".
var subRefPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,120}$`)

// SubscriptionDocID returns the document ID inside spaces/{space}/ext/qnastage/purchases
// that stores the G7 bounded subscription record for startRef.
func SubscriptionDocID(ref string) string { return "sub_" + ref }

func validSubRef(ref string) bool { return subRefPattern.MatchString(ref) }

func subscriptionKey(spaceID, ref string) *record.Key {
	return purchaseKey(spaceID, SubscriptionDocID(ref))
}

// CancelSubscriptionAction builds the G7 stripesubs subscription_cancel action.
func CancelSubscriptionAction(requestID string, c stripesubs.Command, atPeriodEnd bool) exactlyonce.Action {
	mode := "test"
	if c.Live {
		mode = "live"
	}
	how := "now"
	if atPeriodEnd {
		how = "period_end"
	}
	return exactlyonce.Action{
		ID:      hashActionID("subc", c.Space, c.Ref, requestID),
		Product: ProductID,
		Type:    stripesubs.ActionCancel,
		Refs: map[string]string{
			"mode":   mode,
			"space":  c.Space,
			"ref":    c.Ref,
			"sub":    c.Subscription,
			"cancel": how,
		},
	}
}

func (p *Product) newSubscriptionsModule(cfg SubscriptionsConfig, otherSessions capabilities.Hook[capabilities.Message[capabilities.Event, stripeplumbing.SetupSession], any]) (*stripesubs.Module, error) {
	if cfg.Stripe == nil {
		return nil, s.ErrInvalid
	}
	return stripesubs.New(stripesubs.Config[subReadyState, subFactState]{
		Product:               ProductID,
		Scope:                 p.cfg.Scope,
		Stripe:                cfg.Stripe,
		Now:                   p.cfg.Now,
		WalletFunding:         false, // AskStage has no trial: charged at once, granted on invoice.paid.
		ProductScopedCustomer: cfg.ProductScopedCustomer,
		TaxMode:               cfg.TaxMode,
		CardOptional:          false,
		Ready:                 capabilities.HookFuncs(p.loadSubReady, p.applySubReady),
		Terms:                 p.loadSubTerms,
		Facts:                 capabilities.HookFuncs(p.loadSubFact, p.applySubFact),
		Refused:               capabilities.HookFuncs(p.loadSubRefused, p.applySubRefused),
		RenewalGate:           capabilities.HookFuncs(p.loadRenewalGate, p.applyRenewalGate),
		RenewalRefused:        capabilities.HookFuncs(p.loadRenewalRefused, p.applyRenewalRefused),
		OtherSessions:         otherSessions,
	})
}

// Subs returns AskStage's G7 stripesubs.Module (nil when Subscriptions was not configured).
func (p *Product) Subs() *stripesubs.Module { return p.subs }

func (p *Product) resolveSubPrice(offer s.Offer, explicit stripeplumbing.SubscriptionPrice) (stripeplumbing.SubscriptionPrice, string, int, error) {
	if _, err := offer.SubscriptionUnitCentsV1(); err != nil {
		return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrInvalid
	}
	interval, count := "year", 1
	if offer.OfferVersion != "" {
		if offer.Plan == "solo-monthly" || offer.Plan == "studio-monthly" {
			interval, count = "month", 1
		} else {
			interval, count = "week", 4
		}
	} else if offer.Plan == "weekly" {
		interval, count = "week", 4
	}
	cfg := p.cfg.Subscriptions
	if explicit.Price != "" {
		if cfg.Catalog == nil {
			return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrInvalid
		}
		hp, _, err := cfg.Catalog.Price(offer)
		if err != nil || hp.ID != explicit.Price {
			return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrConflict
		}
		return stripeplumbing.SubscriptionPrice{Price: explicit.Price}, interval, count, nil
	}
	if explicit != (stripeplumbing.SubscriptionPrice{}) {
		if !strings.EqualFold(explicit.Currency, "EUR") || explicit.ProductID == "" ||
			explicit.UnitAmount != int64(offer.PaidCents) || explicit.Interval != interval ||
			max(explicit.IntervalCount, 1) != count {
			return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrInvalid
		}
		return stripeplumbing.SubscriptionPrice{
			Currency: "EUR", ProductID: explicit.ProductID,
			UnitAmount: explicit.UnitAmount, Interval: interval, IntervalCount: count,
		}, interval, count, nil
	}
	if cfg.Catalog != nil {
		hp, _, err := cfg.Catalog.Price(offer)
		if err != nil {
			return stripeplumbing.SubscriptionPrice{}, "", 0, err
		}
		return stripeplumbing.SubscriptionPrice{Price: hp.ID}, interval, count, nil
	}
	if cfg.StripeProductID != "" {
		return stripeplumbing.SubscriptionPrice{
			Currency: "EUR", ProductID: cfg.StripeProductID,
			UnitAmount: int64(offer.PaidCents), Interval: interval, IntervalCount: count,
		}, interval, count, nil
	}
	return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrInvalid
}

func (p *Product) discountedInlinePrice(offer s.Offer, price stripeplumbing.SubscriptionPrice, interval string, count, finalCents int) stripeplumbing.SubscriptionPrice {
	prodID := price.ProductID
	if p.cfg.Subscriptions != nil && p.cfg.Subscriptions.StripeProductID != "" {
		prodID = p.cfg.Subscriptions.StripeProductID
	}
	if prodID == "" && p.cfg.Subscriptions != nil && p.cfg.Subscriptions.Catalog != nil {
		if hp, _, err := p.cfg.Subscriptions.Catalog.Price(offer); err == nil && hp.ProductID != "" {
			prodID = hp.ProductID
		}
	}
	if price.Price == "" || prodID != "" {
		return stripeplumbing.SubscriptionPrice{
			Currency:      subCurrency(offer.Currency),
			ProductID:     prodID,
			UnitAmount:    int64(finalCents),
			Interval:      interval,
			IntervalCount: count,
		}
	}
	return price
}

func removePeriodKey(keys []string, target string) ([]string, bool) {
	for i, k := range keys {
		if k == target {
			out := make([]string, 0, len(keys)-1)
			out = append(out, keys[:i]...)
			out = append(out, keys[i+1:]...)
			return out, true
		}
	}
	return keys, false
}

func resolveMemberFoundingSpaceTx(ctx context.Context, tx dal.ReadTransaction, entitleSpace, subscriberUID string) (string, dbo4qnastage.SpaceDbo, bool, error) {
	trySpace := func(spaceID string) (dbo4qnastage.SpaceDbo, bool, error) {
		if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
			return dbo4qnastage.SpaceDbo{}, false, nil
		}
		var sp dbo4qnastage.SpaceDbo
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), &sp)); err != nil {
			if record.IsNotFound(err) {
				return dbo4qnastage.SpaceDbo{}, false, nil
			}
			return dbo4qnastage.SpaceDbo{}, false, err
		}
		if sp.Founding == nil {
			return dbo4qnastage.SpaceDbo{}, false, nil
		}
		return sp, true, nil
	}
	if sp, ok, err := trySpace(entitleSpace); err != nil || ok {
		return entitleSpace, sp, ok, err
	}
	if subscriberUID == "" {
		return "", dbo4qnastage.SpaceDbo{}, false, nil
	}
	var u dbo4qnastage.UserExtDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(subscriberUID), &u)); err != nil {
		if record.IsNotFound(err) {
			return "", dbo4qnastage.SpaceDbo{}, false, nil
		}
		return "", dbo4qnastage.SpaceDbo{}, false, err
	}
	if u.FoundingSpaceID != "" && u.FoundingSpaceID != entitleSpace {
		sp, ok, err := trySpace(u.FoundingSpaceID)
		return u.FoundingSpaceID, sp, ok, err
	}
	return "", dbo4qnastage.SpaceDbo{}, false, nil
}

func loadDiscountKeyAddTx(ctx context.Context, tx dal.ReadTransaction, entitleSpace, subscriberUID, periodKey string) (*record.Key, *dbo4qnastage.FoundingMembershipDbo, error) {
	if periodKey == "" {
		return nil, nil, nil
	}
	spaceID, sp, ok, err := resolveMemberFoundingSpaceTx(ctx, tx, entitleSpace, subscriberUID)
	if err != nil || !ok {
		return nil, nil, err
	}
	if sp.Founding.Status != founding4qnastage.StatusActive {
		return nil, nil, s.ErrConflict
	}
	for _, k := range sp.Founding.ActiveDiscountedPeriodKeys {
		if k == periodKey {
			return nil, nil, nil
		}
	}
	if len(sp.Founding.ActiveDiscountedPeriodKeys) >= founding4qnastage.MaxConcurrentDiscountedPeriods {
		return nil, nil, mapActionErr(founding4qnastage.ErrConcurrentPeriodCap)
	}
	fm := *sp.Founding
	fm.ActiveDiscountedPeriodKeys = append(append([]string(nil), sp.Founding.ActiveDiscountedPeriodKeys...), periodKey)
	return dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), &fm, nil
}

func readSpaceFoundingForReleaseTx(ctx context.Context, tx dal.ReadTransaction, spaceID, periodKey string) (*dbo4qnastage.FoundingMembershipDbo, bool, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return nil, false, nil
	}
	var sp dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), &sp)); err != nil {
		if record.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if sp.Founding == nil {
		return nil, false, nil
	}
	next, removed := removePeriodKey(sp.Founding.ActiveDiscountedPeriodKeys, periodKey)
	if !removed {
		return nil, false, nil
	}
	fm := *sp.Founding
	fm.ActiveDiscountedPeriodKeys = next
	return &fm, true, nil
}

func loadDiscountKeyReleaseTx(ctx context.Context, tx dal.ReadTransaction, entitleSpace, subscriberUID, periodKey string) (*record.Key, *dbo4qnastage.FoundingMembershipDbo, error) {
	if periodKey == "" {
		return nil, nil, nil
	}
	spaceID := entitleSpace
	fm, ok, err := readSpaceFoundingForReleaseTx(ctx, tx, spaceID, periodKey)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		if subscriberUID == "" {
			return nil, nil, nil
		}
		var u dbo4qnastage.UserExtDbo
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(subscriberUID), &u)); err != nil {
			if record.IsNotFound(err) {
				return nil, nil, nil
			}
			return nil, nil, err
		}
		if u.FoundingSpaceID == "" || u.FoundingSpaceID == entitleSpace {
			return nil, nil, nil
		}
		spaceID = u.FoundingSpaceID
		fm, ok, err = readSpaceFoundingForReleaseTx(ctx, tx, spaceID, periodKey)
		if err != nil || !ok {
			return nil, nil, err
		}
	}
	return dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), fm, nil
}

func subCurrency(cur string) string {
	if cur == "" {
		return "EUR"
	}
	return cur
}

func foundingChargeAndDiscount(offer s.Offer, foundingDiscountBP int) (chargeCents, discountCents int, discountCode string) {
	if foundingDiscountBP <= 0 || !offer.DiscountEligible() {
		return offer.PaidCents, 0, ""
	}
	q, err := s.ResolvePrice(offer, foundingDiscountBP, 0)
	if err != nil || q.AppliedDiscountSource != s.DiscountSourceFounding || q.FinalCents <= 0 || q.FinalCents >= offer.PaidCents {
		return offer.PaidCents, 0, ""
	}
	return q.FinalCents, offer.PaidCents - q.FinalCents, s.DiscountCodeFounding
}

func subPrice(sub dbo4qnastage.SubscriptionDbo) stripeplumbing.SubscriptionPrice {
	if sub.PriceID != "" {
		return stripeplumbing.SubscriptionPrice{Price: sub.PriceID}
	}
	chargeCents, _, _ := foundingChargeAndDiscount(subOffer(sub), sub.FoundingDiscountBP)
	return stripeplumbing.SubscriptionPrice{
		Currency: subCurrency(sub.Currency), ProductID: sub.StripeProductID,
		UnitAmount: int64(chargeCents), Interval: sub.Interval, IntervalCount: sub.IntervalCount,
	}
}

func gatePrice(g *dbo4qnastage.SubscriptionGateDbo) stripeplumbing.SubscriptionPrice {
	if g.PriceID != "" {
		return stripeplumbing.SubscriptionPrice{Price: g.PriceID}
	}
	chargeCents, _, _ := foundingChargeAndDiscount(gateOffer(g), g.FoundingDiscountBP)
	return stripeplumbing.SubscriptionPrice{
		Currency: subCurrency(g.Currency), ProductID: g.StripeProductID,
		UnitAmount: int64(chargeCents), Interval: g.Interval, IntervalCount: g.IntervalCount,
	}
}

func subOffer(sub dbo4qnastage.SubscriptionDbo) s.Offer {
	return s.Offer{
		Plan: sub.Plan, OfferVersion: sub.OfferVersion, Tier: sub.Tier, Currency: sub.Currency,
		Units: sub.Units, PaidCents: sub.PaidCents, SingleCents: sub.SingleCents,
	}
}

func gateOffer(g *dbo4qnastage.SubscriptionGateDbo) s.Offer {
	return s.Offer{
		Plan: g.Plan, OfferVersion: g.OfferVersion, Tier: g.Tier, Currency: g.Currency,
		Units: g.Units, PaidCents: g.PaidCents, SingleCents: g.SingleCents,
	}
}

// checkPurchaseFunding verifies funding for a purchase period inside a read
// transaction. Free-show grants need no payment check. G7 bounded subscription
// periods (backed by SubscriptionDbo) verify subscription ownership plus
// PurchaseDbo/S1 reversal state rather than G8 hosted pack claims.
func (store *Store) checkPurchaseFunding(ctx context.Context, tx dal.ReadTransaction, p s.Purchase) error {
	if IsGrantID(p.ID) {
		return nil
	}
	if p.Offer.Recurring() && validSubRef(p.OrderID) {
		var sub dbo4qnastage.SubscriptionDbo
		err := tx.Get(ctx, record.NewRecordWithData(subscriptionKey(p.Scope.SpaceID, p.OrderID), &sub))
		if err == nil {
			if sub.SubscriberUserID != p.Scope.PayerUserID {
				return s.ErrConflict
			}
			if p.Restricted || p.DisputeOpen || p.DisputeLost {
				return s.ErrFundingRestricted
			}
			if paymentreversal.ValidPaymentID(p.PaymentID) {
				s1, err := paymentreversal.Load(ctx, tx, p.PaymentID)
				if err != nil {
					return err
				}
				if rec := s1.Record(); s1.Exists() && (rec.TargetOut > 0 || len(rec.Requests) > 0) {
					return s.ErrFundingRestricted
				}
			}
			return nil
		}
		if !record.IsNotFound(err) {
			return err
		}
	}
	return store.funding.CheckFunding(ctx, tx, p.Scope, p.OrderID, p.ID, p.PaymentID)
}

// StartSubscriptionCheckout records AskStage's bounded subscription start and
// opens a G7 setup-mode Checkout session via stripesubs.SaveCard.
func (p *Product) StartSubscriptionCheckout(ctx context.Context, req SubscriptionCheckoutRequest) (stripeplumbing.SetupCheckout, error) {
	if p.subs == nil {
		return stripeplumbing.SetupCheckout{}, s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: req.SpaceID, PayerUserID: req.PayerUserID}
	if !validScope(scope) || !validSubRef(req.Ref) || req.RequestID == "" || !req.Channel.Valid() || req.SuccessURL == "" || req.CancelURL == "" {
		return stripeplumbing.SetupCheckout{}, s.ErrInvalid
	}
	price, interval, count, err := p.resolveSubPrice(req.Offer, req.Price)
	if err != nil {
		return stripeplumbing.SetupCheckout{}, err
	}
	foundingDiscountBP := 0
	periodKey := req.SpaceID + "/" + req.Ref
	if p.cfg.Founding != nil && req.Offer.DiscountEligible() {
		var quote founding4qnastage.MemberPriceQuote
		if rerr := p.cfg.Store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			var qerr error
			quote, qerr = founding4qnastage.ResolveMemberPrice(ctx, tx, p.cfg.Founding.SpaceOwners(), founding4qnastage.MemberPriceRequest{
				ShowSpaceID:        req.SpaceID,
				PayerUID:           req.PayerUserID,
				Offer:              req.Offer,
				RecurringPeriodKey: periodKey,
			})
			return qerr
		}); rerr != nil {
			return stripeplumbing.SetupCheckout{}, mapActionErr(rerr)
		}
		if quote.AppliedDiscountSource == s.DiscountSourceFounding && quote.FinalCents > 0 {
			foundingDiscountBP = quote.MemberDiscountBP
			price = p.discountedInlinePrice(req.Offer, price, interval, count, quote.FinalCents)
		}
	}
	want := dbo4qnastage.SubscriptionDbo{
		StartRef:           req.Ref,
		SubscriberUserID:   req.PayerUserID,
		Live:               req.Live,
		Plan:               req.Offer.Plan,
		OfferVersion:       req.Offer.OfferVersion,
		Tier:               req.Offer.Tier,
		Currency:           req.Offer.Currency,
		FoundingDiscountBP: foundingDiscountBP,
		Units:              req.Offer.Units,
		PaidCents:          req.Offer.PaidCents,
		SingleCents:        req.Offer.SingleCents,
		PriceID:            price.Price,
		StripeProductID:    price.ProductID,
		Interval:           interval,
		IntervalCount:      count,
		RenewalChannel:     &dbo4qnastage.PurchaseRenewalReference{Platform: req.Channel.Platform, ChannelID: req.Channel.ChannelID},
		StartLater:         req.StartLater,
	}
	key := subscriptionKey(req.SpaceID, req.Ref)
	if err := p.cfg.Store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var existing dbo4qnastage.SubscriptionDbo
		err := tx.Get(ctx, record.NewRecordWithData(key, &existing))
		if err == nil {
			if existing.StartRef != want.StartRef || existing.SubscriberUserID != want.SubscriberUserID ||
				existing.Live != want.Live || existing.Plan != want.Plan || existing.Tier != want.Tier ||
				existing.FoundingDiscountBP != want.FoundingDiscountBP ||
				existing.Units != want.Units || existing.PaidCents != want.PaidCents ||
				existing.SingleCents != want.SingleCents || existing.PriceID != want.PriceID ||
				existing.StripeProductID != want.StripeProductID || existing.Interval != want.Interval ||
				existing.IntervalCount != want.IntervalCount || existing.StartLater != want.StartLater ||
				existing.RenewalChannel == nil || *existing.RenewalChannel != *want.RenewalChannel {
				return s.ErrConflict
			}
			return nil
		}
		if !record.IsNotFound(err) {
			return err
		}
		return tx.Insert(ctx, record.NewRecordWithData(key, &want))
	}); err != nil {
		return stripeplumbing.SetupCheckout{}, err
	}
	return p.subs.SaveCard(ctx, stripesubs.SaveCardRequest{
		Space:      req.SpaceID,
		Ref:        req.Ref,
		Live:       req.Live,
		Currency:   subCurrency(req.Offer.Currency),
		SuccessURL: req.SuccessURL,
		CancelURL:  req.CancelURL,
		RequestID:  req.RequestID,
	})
}

// StartSubscription starts a StartLater bounded subscription after its setup
// Checkout session saved the payer's card.
func (p *Product) StartSubscription(ctx context.Context, runner *exactlyonce.Runner, actionID, spaceID, payerUserID, ref string) (exactlyonce.Result, error) {
	if p.subs == nil {
		return exactlyonce.Result{}, s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: spaceID, PayerUserID: payerUserID}
	if !validScope(scope) || !validSubRef(ref) || runner == nil || actionID == "" {
		return exactlyonce.Result{}, s.ErrInvalid
	}
	sub, err := p.readSubscription(ctx, spaceID, ref)
	if err != nil {
		return exactlyonce.Result{}, err
	}
	if sub.SubscriberUserID != payerUserID || sub.SetupSessionID == "" || sub.Ended || sub.GateCanceled {
		return exactlyonce.Result{}, s.ErrConflict
	}
	return p.subs.Start(ctx, runner, hashActionID("subs", spaceID, ref, actionID), stripesubs.Start{
		Space:   spaceID,
		Ref:     ref,
		Live:    sub.Live,
		Session: sub.SetupSessionID,
	})
}

// ApproveSubscriptionRenewal commits AskStage's one-period approval (or price
// change) onto SubscriptionDbo.Gate and runs stripesubs.ApproveRenewal so K7b
// RenewalGate previews and extends Stripe for that exact period with
// proration_behavior=none.
func (p *Product) ApproveSubscriptionRenewal(ctx context.Context, runner *exactlyonce.Runner, req ApproveRenewalRequest) (exactlyonce.Result, error) {
	if p.subs == nil {
		return exactlyonce.Result{}, s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: req.SpaceID, PayerUserID: req.PayerUserID}
	if !validScope(scope) || !validSubRef(req.Ref) || runner == nil || req.ActionID == "" || req.PeriodStart.IsZero() {
		return exactlyonce.Result{}, s.ErrInvalid
	}
	price, interval, count, err := p.resolveSubPrice(req.Offer, req.Price)
	if err != nil {
		return exactlyonce.Result{}, err
	}
	periodStart := req.PeriodStart.UTC().Truncate(time.Microsecond)
	now := p.cfg.Now().UTC().Truncate(time.Microsecond)
	key := subscriptionKey(req.SpaceID, req.Ref)
	var sub dbo4qnastage.SubscriptionDbo
	if err := p.cfg.Store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		sub = dbo4qnastage.SubscriptionDbo{}
		if err := tx.Get(ctx, record.NewRecordWithData(key, &sub)); err != nil {
			if record.IsNotFound(err) {
				return s.ErrConflict
			}
			return err
		}
		if sub.SubscriberUserID != req.PayerUserID || sub.SubscriptionID == "" || sub.Ended || sub.GateCanceled {
			return s.ErrConflict
		}
		if sub.CurrentPeriodEnd != nil && !periodStart.Equal(sub.CurrentPeriodEnd.UTC().Truncate(time.Microsecond)) {
			return s.ErrConflict
		}
		if sub.Interval != "" && (sub.Interval != interval || max(sub.IntervalCount, 1) != count) {
			return s.ErrConflict
		}
		foundingDiscountBP := 0
		if p.cfg.Founding != nil && req.Offer.DiscountEligible() {
			quote, qerr := founding4qnastage.ResolveMemberPrice(ctx, tx, p.cfg.Founding.SpaceOwners(), founding4qnastage.MemberPriceRequest{
				ShowSpaceID:        req.SpaceID,
				PayerUID:           req.PayerUserID,
				Offer:              req.Offer,
				RecurringPeriodKey: req.SpaceID + "/" + req.Ref,
			})
			if qerr != nil {
				return mapActionErr(qerr)
			}
			if quote.AppliedDiscountSource == s.DiscountSourceFounding && quote.FinalCents > 0 {
				foundingDiscountBP = quote.MemberDiscountBP
				price = p.discountedInlinePrice(req.Offer, price, interval, count, quote.FinalCents)
			}
		}
		var rev int64
		if sub.Gate != nil {
			rev = sub.Gate.RevisionSeq
			if sub.Gate.Approved && !sub.Gate.Consumed && sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(periodStart) &&
				sub.Gate.FoundingDiscountBP == foundingDiscountBP &&
				gateOffer(sub.Gate) == req.Offer && gatePrice(sub.Gate) == price {
				return nil
			}
		}
		var addFMKey *record.Key
		var addFM *dbo4qnastage.FoundingMembershipDbo
		if foundingDiscountBP > 0 {
			var aerr error
			addFMKey, addFM, aerr = loadDiscountKeyAddTx(ctx, tx, req.SpaceID, req.PayerUserID, req.SpaceID+"/"+req.Ref)
			if aerr != nil {
				return aerr
			}
		}
		rev++
		gate := &dbo4qnastage.SubscriptionGateDbo{
			PeriodStart:        periodStart,
			RevisionSeq:        rev,
			Approved:           true,
			Plan:               req.Offer.Plan,
			OfferVersion:       req.Offer.OfferVersion,
			Tier:               req.Offer.Tier,
			Currency:           req.Offer.Currency,
			FoundingDiscountBP: foundingDiscountBP,
			Units:              req.Offer.Units,
			PaidCents:          req.Offer.PaidCents,
			SingleCents:        req.Offer.SingleCents,
			PriceID:            price.Price,
			StripeProductID:    price.ProductID,
			Interval:           interval,
			IntervalCount:      count,
			ApprovedBy:         req.PayerUserID,
			ApprovedAt:         &now,
		}
		if err := tx.Update(ctx, key, []update.Update{update.ByFieldName("gate", gate)}); err != nil {
			return err
		}
		if addFMKey != nil && addFM != nil {
			return tx.Update(ctx, addFMKey, []update.Update{update.ByFieldName("founding", addFM)})
		}
		return nil
	}); err != nil {
		return exactlyonce.Result{}, err
	}
	return p.subs.ApproveRenewal(ctx, runner, hashActionID("ren", req.SpaceID, req.Ref, req.ActionID), stripesubs.Renewal{
		Start:        stripesubs.Start{Space: req.SpaceID, Ref: req.Ref, Live: sub.Live},
		Subscription: sub.SubscriptionID,
		PeriodStart:  periodStart,
	})
}

// ChangeSubscriptionPrice changes a bounded subscription's price for the next
// period through K7b RenewalGate (proration_behavior=none). Direct
// stripesubs.ChangePrice is refused with stripesubs.ErrGatedPrice.
func (p *Product) ChangeSubscriptionPrice(ctx context.Context, runner *exactlyonce.Runner, req ApproveRenewalRequest) (exactlyonce.Result, error) {
	return p.ApproveSubscriptionRenewal(ctx, runner, req)
}

// ApproveReviewedSuccessor bridges a RenewalWorker successor directly into K7b
// RenewalGate.
func (p *Product) ApproveReviewedSuccessor(ctx context.Context, runner *exactlyonce.Runner, next s.RenewalSuccessor) (exactlyonce.Result, error) {
	return p.ApproveSubscriptionRenewal(ctx, runner, ApproveRenewalRequest{
		ActionID:    hashActionID("ren", next.Order.Scope.SpaceID, next.PreviousOrderID, next.Revision),
		SpaceID:     next.Order.Scope.SpaceID,
		PayerUserID: next.Order.Scope.PayerUserID,
		Ref:         next.PreviousOrderID,
		PeriodStart: next.StartsAt,
		Offer:       next.Order.Offer,
	})
}

func stampedGateEnd(stamp string) time.Time {
	until, _, _ := strings.Cut(stamp, ":")
	sec, err := strconv.ParseInt(until, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// WithdrawSubscriptionRenewal withdraws a pending RenewalGate approval for
// periodStart, bumping RevisionSeq so any in-flight renewal_extend task leaves
// Stripe ending at periodStart. If Stripe has already been extended past
// periodStart (after OutcomeExtended), it routes through G7 Cancel(atPeriodEnd=true)
// so Stripe stops at periodStart and never charges the withdrawn renewal.
func (p *Product) WithdrawSubscriptionRenewal(ctx context.Context, runner *exactlyonce.Runner, actionID, spaceID, payerUserID, ref string, periodStart time.Time) error {
	if p.subs == nil {
		return s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: spaceID, PayerUserID: payerUserID}
	if !validScope(scope) || !validSubRef(ref) || periodStart.IsZero() {
		return s.ErrInvalid
	}
	wantStart := periodStart.UTC().Truncate(time.Microsecond)
	key := subscriptionKey(spaceID, ref)
	var sub dbo4qnastage.SubscriptionDbo
	if err := p.cfg.Store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		sub = dbo4qnastage.SubscriptionDbo{}
		if err := tx.Get(ctx, record.NewRecordWithData(key, &sub)); err != nil {
			if record.IsNotFound(err) {
				return s.ErrConflict
			}
			return err
		}
		if sub.SubscriberUserID != payerUserID || sub.Gate == nil || sub.Gate.Consumed || !sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(wantStart) {
			return s.ErrConflict
		}
		if !sub.Gate.Approved {
			return nil
		}
		sub.Gate.Approved = false
		sub.Gate.RevisionSeq++
		return tx.Update(ctx, key, []update.Update{update.ByFieldName("gate", sub.Gate)})
	}); err != nil {
		return err
	}
	extended := (sub.CancelAt != nil && sub.CancelAt.After(wantStart)) || stampedGateEnd(sub.GateStamp).After(wantStart)
	if !extended && sub.SubscriptionID != "" {
		if client, ok := p.cfg.Subscriptions.Stripe(sub.Live).(stripesubs.GateStripe); ok {
			g, err := client.GetGatedSubscription(ctx, sub.SubscriptionID)
			if err != nil {
				return err
			}
			extended = g.End().After(wantStart) && g.Metadata[stripesubs.MetadataGateCanceled] == ""
		}
	}
	if !extended {
		return nil
	}
	if runner == nil || actionID == "" || sub.SubscriptionID == "" {
		return s.ErrConflict
	}
	_, err := p.subs.Cancel(ctx, runner, hashActionID("subc", spaceID, ref, actionID), stripesubs.Command{
		Space: spaceID, Ref: ref, Live: sub.Live, Subscription: sub.SubscriptionID,
	}, true)
	return mapActionErr(err)
}

// CancelSubscription cancels a bounded subscription through G7 stripesubs.Cancel,
// stamping MetadataGateCanceled so RenewalGate refuses every subsequent approval.
func (p *Product) CancelSubscription(ctx context.Context, runner *exactlyonce.Runner, actionID, spaceID, payerUserID, ref string, atPeriodEnd bool) (exactlyonce.Result, error) {
	cmd, err := p.subscriptionCommand(ctx, spaceID, payerUserID, ref)
	if err != nil {
		return exactlyonce.Result{}, err
	}
	if runner == nil || actionID == "" {
		return exactlyonce.Result{}, s.ErrInvalid
	}
	return p.subs.Cancel(ctx, runner, hashActionID("subc", spaceID, ref, actionID), cmd, atPeriodEnd)
}

// UpdateSubscriptionCard opens a G7 setup-mode Checkout session that replaces
// the subscription's default card.
func (p *Product) UpdateSubscriptionCard(ctx context.Context, spaceID, payerUserID, ref, requestID, successURL, cancelURL string) (stripeplumbing.SetupCheckout, error) {
	cmd, cur, err := p.subscriptionCommandWithCurrency(ctx, spaceID, payerUserID, ref)
	if err != nil {
		return stripeplumbing.SetupCheckout{}, err
	}
	if requestID == "" || successURL == "" || cancelURL == "" {
		return stripeplumbing.SetupCheckout{}, s.ErrInvalid
	}
	return p.subs.UpdateCard(ctx, stripesubs.UpdateCardRequest{
		Command:    cmd,
		Currency:   subCurrency(cur),
		SuccessURL: successURL,
		CancelURL:  cancelURL,
		RequestID:  requestID,
	})
}

// SubscriptionHostedInvoiceURL returns Stripe's hosted payment page URL for an
// open invoice after an action_required fact.
func (p *Product) SubscriptionHostedInvoiceURL(ctx context.Context, spaceID, payerUserID, ref, invoiceID string) (string, error) {
	cmd, err := p.subscriptionCommand(ctx, spaceID, payerUserID, ref)
	if err != nil {
		return "", err
	}
	return p.subs.HostedInvoiceURL(ctx, cmd, invoiceID)
}

func (p *Product) subscriptionCommand(ctx context.Context, spaceID, payerUserID, ref string) (stripesubs.Command, error) {
	cmd, _, err := p.subscriptionCommandWithCurrency(ctx, spaceID, payerUserID, ref)
	return cmd, err
}

func (p *Product) subscriptionCommandWithCurrency(ctx context.Context, spaceID, payerUserID, ref string) (stripesubs.Command, string, error) {
	if p.subs == nil {
		return stripesubs.Command{}, "", s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: spaceID, PayerUserID: payerUserID}
	if !validScope(scope) || !validSubRef(ref) {
		return stripesubs.Command{}, "", s.ErrInvalid
	}
	sub, err := p.readSubscription(ctx, spaceID, ref)
	if err != nil {
		return stripesubs.Command{}, "", err
	}
	if sub.SubscriberUserID != payerUserID || sub.SubscriptionID == "" {
		return stripesubs.Command{}, "", s.ErrConflict
	}
	return stripesubs.Command{Space: spaceID, Ref: ref, Live: sub.Live, Subscription: sub.SubscriptionID}, sub.Currency, nil
}

func (p *Product) readSubscription(ctx context.Context, spaceID, ref string) (dbo4qnastage.SubscriptionDbo, error) {
	var sub dbo4qnastage.SubscriptionDbo
	err := p.cfg.Store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(subscriptionKey(spaceID, ref), &sub))
	})
	if record.IsNotFound(err) {
		return dbo4qnastage.SubscriptionDbo{}, s.ErrConflict
	}
	return sub, err
}

func readSubscriptionTx(ctx context.Context, tx dal.ReadTransaction, spaceID, ref string) (*record.Key, dbo4qnastage.SubscriptionDbo, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil || !validSubRef(ref) {
		return nil, dbo4qnastage.SubscriptionDbo{}, s.ErrInvalid
	}
	key := subscriptionKey(spaceID, ref)
	var sub dbo4qnastage.SubscriptionDbo
	if err := tx.Get(ctx, record.NewRecordWithData(key, &sub)); err != nil {
		return nil, dbo4qnastage.SubscriptionDbo{}, err
	}
	return key, sub, nil
}

// --- G7 Ready / Terms / Refused hooks ---

type subReadyState struct {
	key         *record.Key
	sub         dbo4qnastage.SubscriptionDbo
	card        stripesubs.SavedCard
	addKey      *record.Key
	addFounding *dbo4qnastage.FoundingMembershipDbo
}

func (st subReadyState) Now() bool {
	return !st.sub.StartLater && st.sub.RefusalCode == "" && !st.sub.GateCanceled && !st.sub.Ended
}

func subEntitlementSpace(start stripesubs.Start) string {
	if start.EntitlementSpace != "" {
		return start.EntitlementSpace
	}
	return start.Space
}

func (p *Product) loadSubReady(ctx context.Context, tx dal.ReadTransaction, card stripesubs.SavedCard) (subReadyState, error) {
	entSpace := subEntitlementSpace(card.Start)
	key, sub, err := readSubscriptionTx(ctx, tx, entSpace, card.Ref)
	if err != nil {
		return subReadyState{}, err
	}
	if sub.Live != card.Live {
		return subReadyState{}, s.ErrConflict
	}
	st := subReadyState{key: key, sub: sub, card: card}
	if sub.FoundingDiscountBP > 0 {
		ak, fm, err := loadDiscountKeyAddTx(ctx, tx, entSpace, sub.SubscriberUserID, entSpace+"/"+card.Ref)
		if err != nil {
			return subReadyState{}, err
		}
		st.addKey, st.addFounding = ak, fm
	}
	return st, nil
}

func (p *Product) applySubReady(ctx context.Context, tx dal.ReadwriteTransaction, st subReadyState, _ *capabilities.Draft, _ capabilities.Effects) error {
	if err := tx.Update(ctx, st.key, []update.Update{
		update.ByFieldName("setupSessionID", st.card.Session),
		update.ByFieldName("customerID", st.card.Customer),
	}); err != nil {
		return err
	}
	if st.addKey != nil && st.addFounding != nil {
		return tx.Update(ctx, st.addKey, []update.Update{update.ByFieldName("founding", st.addFounding)})
	}
	return nil
}

func (p *Product) loadSubTerms(ctx context.Context, tx dal.ReadTransaction, start stripesubs.Start) (stripesubs.Terms, error) {
	_, sub, err := readSubscriptionTx(ctx, tx, subEntitlementSpace(start), start.Ref)
	if err != nil {
		return stripesubs.Terms{}, err
	}
	if sub.Live != start.Live {
		return stripesubs.Terms{}, s.ErrConflict
	}
	// AskStage has no trial: ChargeAt is zero so Stripe charges period 1 at once.
	return stripesubs.Terms{Price: subPrice(sub)}, nil
}

type subRefusedState struct {
	key             *record.Key
	code            string
	releaseKey      *record.Key
	releaseFounding *dbo4qnastage.FoundingMembershipDbo
}

func (p *Product) loadSubRefused(ctx context.Context, tx dal.ReadTransaction, r stripesubs.Refusal) (any, error) {
	entitleSpace := subEntitlementSpace(r.Start)
	key, sub, err := readSubscriptionTx(ctx, tx, entitleSpace, r.Ref)
	if err != nil {
		return nil, err
	}
	st := subRefusedState{key: key, code: r.Code}
	if sub.FoundingDiscountBP > 0 {
		rk, fm, err := loadDiscountKeyReleaseTx(ctx, tx, entitleSpace, sub.SubscriberUserID, entitleSpace+"/"+r.Ref)
		if err != nil {
			return nil, err
		}
		st.releaseKey, st.releaseFounding = rk, fm
	}
	return st, nil
}

func (p *Product) applySubRefused(ctx context.Context, tx dal.ReadwriteTransaction, raw any, _ *capabilities.Draft, _ capabilities.Effects) error {
	st := raw.(subRefusedState)
	if err := tx.Update(ctx, st.key, []update.Update{update.ByFieldName("refusalCode", st.code)}); err != nil {
		return err
	}
	if st.releaseKey != nil && st.releaseFounding != nil {
		return tx.Update(ctx, st.releaseKey, []update.Update{update.ByFieldName("founding", st.releaseFounding)})
	}
	return nil
}

// --- K7b RenewalGate / RenewalRefused hooks ---

type subApproval struct {
	price stripeplumbing.SubscriptionPrice
	ok    bool
	rev   string
}

func (a subApproval) Approved() (stripeplumbing.SubscriptionPrice, bool) { return a.price, a.ok }
func (a subApproval) Revision() string                                   { return a.rev }

func (p *Product) loadRenewalGate(ctx context.Context, tx dal.ReadTransaction, r stripesubs.Renewal) (stripesubs.Approval, error) {
	_, sub, err := readSubscriptionTx(ctx, tx, subEntitlementSpace(r.Start), r.Ref)
	if err != nil {
		return nil, err
	}
	if sub.Live != r.Live || (sub.SubscriptionID != "" && sub.SubscriptionID != r.Subscription) {
		return nil, s.ErrConflict
	}
	if sub.Gate == nil {
		return subApproval{ok: false, rev: "0"}, nil
	}
	rev := strconv.FormatInt(sub.Gate.RevisionSeq, 10)
	if !sub.Gate.Approved || sub.Gate.Consumed || sub.GateCanceled || sub.Ended ||
		!sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(r.PeriodStart.UTC().Truncate(time.Microsecond)) {
		return subApproval{ok: false, rev: rev}, nil
	}
	return subApproval{price: gatePrice(sub.Gate), ok: true, rev: rev}, nil
}

func (p *Product) applyRenewalGate(context.Context, dal.ReadwriteTransaction, stripesubs.Approval, *capabilities.Draft, capabilities.Effects) error {
	return nil
}

type renewalRefusedState struct {
	key    *record.Key
	gate   *dbo4qnastage.SubscriptionGateDbo
	period time.Time
	code   string
}

func (p *Product) loadRenewalRefused(ctx context.Context, tx dal.ReadTransaction, r stripesubs.RenewalRefusal) (any, error) {
	key, sub, err := readSubscriptionTx(ctx, tx, subEntitlementSpace(r.Start), r.Ref)
	if err != nil {
		return nil, err
	}
	return renewalRefusedState{key: key, gate: sub.Gate, period: r.PeriodStart.UTC().Truncate(time.Microsecond), code: r.Code}, nil
}

func (p *Product) applyRenewalRefused(ctx context.Context, tx dal.ReadwriteTransaction, raw any, _ *capabilities.Draft, _ capabilities.Effects) error {
	st := raw.(renewalRefusedState)
	gate := &dbo4qnastage.SubscriptionGateDbo{}
	if st.gate != nil {
		*gate = *st.gate
	}
	period := st.period
	gate.Approved = false
	gate.LastRefusalCode = st.code
	gate.LastRefusalPeriod = &period
	updates := []update.Update{update.ByFieldName("gate", gate)}
	if st.code == stripesubs.CodeCanceled {
		updates = append(updates, update.ByFieldName("gateCanceled", true))
	}
	if st.code == stripesubs.CodeEnded {
		updates = append(updates, update.ByFieldName("ended", true))
	}
	return tx.Update(ctx, st.key, updates)
}

// --- G7 Facts hook with stripeObservedAt ordering guard ---

type subFactState struct {
	key             *record.Key
	sub             dbo4qnastage.SubscriptionDbo
	fact            stripesubs.Fact
	subStateStale   bool
	insertPurchase  bool
	purchase        s.Purchase
	paidOffer       s.Offer
	paidPrice       stripeplumbing.SubscriptionPrice
	paidInterval    string
	paidCount       int
	paidEnd         time.Time
	first           *f.FirstPurchaseStep
	stopPurchaseKey *record.Key
	releaseKey      *record.Key
	releaseFounding *dbo4qnastage.FoundingMembershipDbo
}

// ObservedAt returns zero when an unbooked invoice.paid must still insert its
// PurchaseDbo even if a concurrent customer.subscription.updated committed
// with a slightly newer ObservedAt; applySubFact keeps SubscriptionDbo's newer
// snapshot fields intact whenever subStateStale is true.
func (st subFactState) ObservedAt() time.Time {
	if st.insertPurchase {
		return time.Time{}
	}
	return st.sub.StripeObservedAt
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC().Truncate(time.Microsecond)
	return &u
}

func factStopped(fact stripesubs.Fact) bool {
	return fact.Kind == stripesubs.KindEnded ||
		fact.Subscription.Metadata[stripesubs.MetadataGateCanceled] != "" ||
		fact.Subscription.Status == "canceled" ||
		fact.Subscription.Status == "incomplete_expired"
}

func factStopTime(fact stripesubs.Fact) time.Time {
	switch {
	case !fact.Subscription.CanceledAt.IsZero():
		return fact.Subscription.CanceledAt.UTC().Truncate(time.Microsecond)
	case !fact.Subscription.EndedAt.IsZero():
		return fact.Subscription.EndedAt.UTC().Truncate(time.Microsecond)
	default:
		return fact.ObservedAt.UTC().Truncate(time.Microsecond)
	}
}

func (p *Product) loadSubFact(ctx context.Context, tx dal.ReadTransaction, fact stripesubs.Fact) (subFactState, error) {
	entitleSpace := subEntitlementSpace(fact.Start)
	key, sub, err := readSubscriptionTx(ctx, tx, entitleSpace, fact.Start.Ref)
	if err != nil {
		return subFactState{}, err
	}
	if sub.Live != fact.Start.Live || (sub.SubscriptionID != "" && sub.SubscriptionID != fact.Subscription.ID) {
		return subFactState{}, s.ErrConflict
	}
	stale := paymentreversal.Guard(sub.StripeObservedAt, fact.ObservedAt) == paymentreversal.Stale
	st := subFactState{key: key, sub: sub, fact: fact, subStateStale: stale}
	if stale && fact.Kind != stripesubs.KindPaid {
		return st, nil
	}
	stopped := factStopped(fact)
	expectedCur := subCurrency(sub.Currency)
	if fact.Kind == stripesubs.KindPaid {
		inv := fact.Invoice
		if inv == nil || !validID(inv.ID) || !strings.EqualFold(inv.Currency, expectedCur) || inv.PeriodStart.IsZero() || !inv.PeriodEnd.After(inv.PeriodStart) {
			return subFactState{}, s.ErrInvalid
		}
		if strings.EqualFold(expectedCur, "USD") && (p.cfg.Subscriptions == nil || !p.cfg.Subscriptions.AllowUSD) {
			return subFactState{}, s.ErrInvalid
		}
		paymentID := inv.PaymentIntent
		if paymentID == "" {
			paymentID = inv.ID
		}
		scope := s.Scope{SpaceID: entitleSpace, PayerUserID: sub.SubscriberUserID}
		invStart := inv.PeriodStart.UTC().Truncate(time.Microsecond)
		invEnd := inv.PeriodEnd.UTC().Truncate(time.Microsecond)

		// Check existing PurchaseDbo FIRST so replays (including Period 1 after
		// a Period 2 price change) stay idempotent without consulting sub.Gate.
		var existing dbo4qnastage.PurchaseDbo
		err = tx.Get(ctx, record.NewRecordWithData(purchaseKey(scope.SpaceID, inv.ID), &existing))
		if err == nil {
			got, convErr := toPurchase(scope.SpaceID, inv.ID, &existing)
			if convErr != nil || got.OrderID != sub.StartRef || got.Scope != scope || got.ID != inv.ID ||
				got.PaymentID != paymentID || !got.Start.Equal(invStart) || !got.End.Equal(invEnd) ||
				int64(got.AmountPaidCents()) != inv.AmountPaid {
				return subFactState{}, s.ErrConflict
			}
			return st, nil
		}
		if !record.IsNotFound(err) {
			return subFactState{}, err
		}

		// Reject duplicate or overlapping periods (two distinct invoice IDs
		// covering the same or earlier period).
		if sub.LastPaidPeriodEnd != nil && invStart.Before(sub.LastPaidPeriodEnd.UTC().Truncate(time.Microsecond)) {
			return subFactState{}, fmt.Errorf("%w: overlapping period %s before %s", s.ErrConflict, invStart.Format(time.RFC3339), sub.LastPaidPeriodEnd.Format(time.RFC3339))
		}

		var offer s.Offer
		var price stripeplumbing.SubscriptionPrice
		var interval string
		var count int
		var foundingDiscountBP int
		if sub.PaidPeriods == 0 {
			offer, price, interval, count = subOffer(sub), subPrice(sub), sub.Interval, sub.IntervalCount
			foundingDiscountBP = sub.FoundingDiscountBP
		} else {
			if sub.Gate == nil || !sub.Gate.Approved || sub.Gate.Consumed || sub.GateCanceled ||
				!sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(invStart) {
				return subFactState{}, fmt.Errorf("%w: renewal period %s not approved", s.ErrConflict, invStart.Format(time.RFC3339))
			}
			offer, price, interval, count = gateOffer(sub.Gate), gatePrice(sub.Gate), sub.Gate.Interval, sub.Gate.IntervalCount
			foundingDiscountBP = sub.Gate.FoundingDiscountBP
		}
		expectedPaidCents, discountCents, discountCode := foundingChargeAndDiscount(offer, foundingDiscountBP)
		if inv.AmountPaid != int64(expectedPaidCents) {
			return subFactState{}, fmt.Errorf("%w: invoice %s amount %d != offer %d", s.ErrConflict, inv.ID, inv.AmountPaid, expectedPaidCents)
		}
		settle := s.Settlement{
			OrderID:       sub.StartRef,
			ID:            inv.ID,
			PaymentID:     paymentID,
			Scope:         scope,
			Offer:         offer,
			PaidAt:        fact.ObservedAt.UTC(),
			Start:         inv.PeriodStart.UTC(),
			End:           inv.PeriodEnd.UTC(),
			DiscountCents: discountCents,
			DiscountCode:  discountCode,
		}
		var b s.Book
		if err := b.ApplySettlement(settle); err != nil {
			return subFactState{}, err
		}
		if fact.Start.Space != "" && fact.Start.Space != entitleSpace {
			b[0].PayingSpaceID = fact.Start.Space
		} else if sub.PayingSpaceID != "" {
			b[0].PayingSpaceID = sub.PayingSpaceID
		}
		if sub.RenewalChannel != nil {
			ch := s.RenewalReference(*sub.RenewalChannel)
			b[0].RenewalReference = &ch
		}
		if stopped {
			t := factStopTime(fact)
			b[0].StoppedAt = &t
			b[0].Renewing = false
		} else if sub.StoppedAt != nil {
			t := sub.StoppedAt.UTC().Truncate(time.Microsecond)
			b[0].StoppedAt = &t
			b[0].Renewing = false
		}
		st.insertPurchase = true
		st.purchase = b[0]
		st.paidOffer, st.paidPrice, st.paidInterval, st.paidCount, st.paidEnd = offer, price, interval, count, invEnd
		if p.cfg.Store.first != nil && sub.PaidPeriods == 0 {
			if st.first, err = p.cfg.Store.first.PrepareFirstPurchaseTx(ctx, firstPurchaseReadTx{r: tx}, scope.PayerUserID, "", sub.StartRef, settle.PaidAt); err != nil {
				return subFactState{}, err
			}
		}
		return st, nil
	}
	if stopped && sub.LatestInvoiceID != "" {
		pKey := purchaseKey(entitleSpace, sub.LatestInvoiceID)
		var row dbo4qnastage.PurchaseDbo
		err := tx.Get(ctx, record.NewRecordWithData(pKey, &row))
		if err != nil && !record.IsNotFound(err) {
			return subFactState{}, err
		}
		if err == nil && row.StoppedAt == nil {
			st.stopPurchaseKey = pKey
		}
	}
	if (fact.Kind == stripesubs.KindEnded || fact.Subscription.Status == "canceled" || fact.Subscription.Status == "incomplete_expired") &&
		(sub.FoundingDiscountBP > 0 || (sub.Gate != nil && sub.Gate.FoundingDiscountBP > 0)) {
		rk, fm, err := loadDiscountKeyReleaseTx(ctx, tx, entitleSpace, sub.SubscriberUserID, entitleSpace+"/"+sub.StartRef)
		if err != nil {
			return subFactState{}, err
		}
		st.releaseKey, st.releaseFounding = rk, fm
	}
	return st, nil
}

// DiscountedSubWithdrawer implements founding4qnastage.DiscountedSubWithdrawer
// to withdraw unconsumed Founding-discounted RenewalGate approvals upon terminal
// membership revocation (B.4-11), keeping all reads in Load and writes in Apply.
type DiscountedSubWithdrawer struct{}

var _ founding4qnastage.DiscountedSubWithdrawer = DiscountedSubWithdrawer{}

type subGateWithdrawUpdate struct {
	key  *record.Key
	gate *dbo4qnastage.SubscriptionGateDbo
}

// LoadDiscountedApprovalsTx collects unconsumed Founding-discounted RenewalGate
// approvals on subscriptions owned by spaceID (and any cross-space subscriptions
// recorded on ActiveDiscountedPeriodKeys) during the read transaction phase.
func (DiscountedSubWithdrawer) LoadDiscountedApprovalsTx(ctx context.Context, tx dal.ReadTransaction, spaceID string) (any, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return nil, nil
	}
	ref := dal.NewCollectionRef("purchases", "", dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)))
	q := dal.From(ref).NewQuery().SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey("purchases", reflect.String, new(dbo4qnastage.SubscriptionDbo))
	})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return nil, err
	}
	var updates []subGateWithdrawUpdate
	seen := map[string]bool{}
	addUpdate := func(subSpace, subDocID string, sub *dbo4qnastage.SubscriptionDbo) {
		if sub != nil && sub.Gate != nil && sub.Gate.Approved && !sub.Gate.Consumed && sub.Gate.FoundingDiscountBP > 0 {
			seenKey := subSpace + "/" + subDocID
			if seen[seenKey] {
				return
			}
			seen[seenKey] = true
			nextGate := *sub.Gate
			nextGate.Approved = false
			nextGate.RevisionSeq++
			updates = append(updates, subGateWithdrawUpdate{
				key:  purchaseKey(subSpace, subDocID),
				gate: &nextGate,
			})
		}
	}
	for _, r := range rows {
		id := fmt.Sprint(r.Key().ID)
		if !strings.HasPrefix(id, "sub_") {
			continue
		}
		addUpdate(spaceID, id, r.Data().(*dbo4qnastage.SubscriptionDbo))
	}
	var sp dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), &sp)); err != nil && !record.IsNotFound(err) {
		return nil, err
	}
	if sp.Founding != nil {
		for _, pk := range sp.Founding.ActiveDiscountedPeriodKeys {
			otherSpace, subRef, ok := strings.Cut(pk, "/")
			if !ok || otherSpace == "" || subRef == "" || otherSpace == spaceID || coretypes.ValidateSpaceID(coretypes.SpaceID(otherSpace)) != nil || !validSubRef(subRef) {
				continue
			}
			var sub dbo4qnastage.SubscriptionDbo
			if err := tx.Get(ctx, record.NewRecordWithData(subscriptionKey(otherSpace, subRef), &sub)); err != nil {
				if record.IsNotFound(err) {
					continue
				}
				return nil, err
			}
			addUpdate(otherSpace, SubscriptionDocID(subRef), &sub)
		}
	}
	return updates, nil
}

// ApplyDiscountedApprovalsTx writes withdrawn RenewalGate approvals prepared by LoadDiscountedApprovalsTx.
func (DiscountedSubWithdrawer) ApplyDiscountedApprovalsTx(ctx context.Context, tx dal.ReadwriteTransaction, state any) error {
	updates, _ := state.([]subGateWithdrawUpdate)
	for _, u := range updates {
		if err := tx.Update(ctx, u.key, []update.Update{update.ByFieldName("gate", u.gate)}); err != nil {
			return err
		}
	}
	return nil
}

func (p *Product) applySubFact(ctx context.Context, tx dal.ReadwriteTransaction, st subFactState, _ *capabilities.Draft, _ capabilities.Effects) error {
	fSub := st.fact.Subscription
	sub := st.sub
	if !st.subStateStale {
		sub.SubscriptionID = fSub.ID
		sub.Status = fSub.Status
		sub.CancelAtPeriodEnd = fSub.CancelAtPeriodEnd
		sub.CancelAt = optTime(fSub.CancelAt)
		sub.CanceledAt = optTime(fSub.CanceledAt)
		sub.EndedAt = optTime(fSub.EndedAt)
		sub.CurrentPeriodStart = optTime(fSub.CurrentPeriodStart)
		sub.CurrentPeriodEnd = optTime(fSub.CurrentPeriodEnd)
		sub.GateStamp = fSub.Metadata[stripesubs.MetadataGate]
		if fSub.Metadata[stripesubs.MetadataGateCanceled] != "" {
			sub.GateCanceled = true
		}
		sub.StripeObservedAt = st.fact.ObservedAt.UTC().Truncate(time.Microsecond)

		switch st.fact.Kind {
		case stripesubs.KindStarted:
			sub.PaymentFailed, sub.ActionRequired, sub.ActionInvoiceID = false, false, ""
		case stripesubs.KindPaid:
			sub.PaymentFailed, sub.ActionRequired, sub.ActionInvoiceID = false, false, ""
		case stripesubs.KindPaymentFailed:
			sub.PaymentFailed = true
			if st.fact.Invoice != nil {
				sub.ActionInvoiceID = st.fact.Invoice.ID
			}
		case stripesubs.KindActionRequired:
			sub.ActionRequired = true
			if st.fact.Invoice != nil {
				sub.ActionInvoiceID = st.fact.Invoice.ID
			}
		case stripesubs.KindUpdated:
			if fSub.Status == "active" {
				sub.PaymentFailed, sub.ActionRequired, sub.ActionInvoiceID = false, false, ""
			}
		case stripesubs.KindEnded:
			sub.Ended = true
		}
		if factStopped(st.fact) && sub.StoppedAt == nil {
			t := factStopTime(st.fact)
			sub.StoppedAt = &t
		}
	}
	if st.insertPurchase {
		sub.PaidPeriods++
		paidEnd := st.paidEnd
		sub.LastPaidPeriodEnd = &paidEnd
		sub.LatestInvoiceID = st.purchase.ID
		sub.Plan, sub.OfferVersion, sub.Tier = st.paidOffer.Plan, st.paidOffer.OfferVersion, st.paidOffer.Tier
		sub.Units, sub.PaidCents, sub.SingleCents = st.paidOffer.Units, st.paidOffer.PaidCents, st.paidOffer.SingleCents
		sub.PriceID, sub.StripeProductID = st.paidPrice.Price, st.paidPrice.ProductID
		sub.Interval, sub.IntervalCount = st.paidInterval, st.paidCount
		if sub.Gate != nil && sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(st.purchase.Start.UTC().Truncate(time.Microsecond)) {
			sub.Gate.Approved = false
			sub.Gate.Consumed = true
		}
	}
	if err := tx.Set(ctx, record.NewRecordWithData(st.key, &sub)); err != nil {
		return err
	}
	if st.insertPurchase {
		if err := tx.Insert(ctx, record.NewRecordWithData(purchaseKey(st.purchase.Scope.SpaceID, st.purchase.ID), fromPurchase(st.purchase))); err != nil {
			return err
		}
		return st.first.Write(ctx, tx)
	}
	if st.stopPurchaseKey != nil {
		t := factStopTime(st.fact)
		if err := tx.Update(ctx, st.stopPurchaseKey, []update.Update{update.ByFieldName("stoppedAt", &t)}); err != nil {
			return err
		}
	}
	if st.releaseKey != nil && st.releaseFounding != nil {
		return tx.Update(ctx, st.releaseKey, []update.Update{update.ByFieldName("founding", st.releaseFounding)})
	}
	return nil
}

// mapActionErr maps exactlyonce.ErrRefused from a G7 action into s.ErrConflict.
func mapActionErr(err error) error {
	if errors.Is(err, exactlyonce.ErrRefused) {
		return s.ErrConflict
	}
	return err
}
