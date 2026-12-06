package purchase4qnastage

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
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
		Product:        ProductID,
		Scope:          p.cfg.Scope,
		Stripe:         cfg.Stripe,
		Now:            p.cfg.Now,
		WalletFunding:  false, // AskStage has no trial: charged at once, granted on invoice.paid.
		CardOptional:   false,
		Ready:          capabilities.HookFuncs(p.loadSubReady, p.applySubReady),
		Terms:          p.loadSubTerms,
		Facts:          capabilities.HookFuncs(p.loadSubFact, p.applySubFact),
		Refused:        capabilities.HookFuncs(p.loadSubRefused, p.applySubRefused),
		RenewalGate:    capabilities.HookFuncs(p.loadRenewalGate, p.applyRenewalGate),
		RenewalRefused: capabilities.HookFuncs(p.loadRenewalRefused, p.applyRenewalRefused),
		OtherSessions:  otherSessions,
	})
}

// Subs returns AskStage's G7 stripesubs.Module (nil when Subscriptions was not configured).
func (p *Product) Subs() *stripesubs.Module { return p.subs }

func (p *Product) resolveSubPrice(offer s.Offer, explicit stripeplumbing.SubscriptionPrice) (stripeplumbing.SubscriptionPrice, string, int, error) {
	if offer.OfferVersion != "" {
		return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrCheckoutPlanUnavailable
	}
	if _, err := offer.SubscriptionUnitCentsV1(); err != nil {
		return stripeplumbing.SubscriptionPrice{}, "", 0, s.ErrInvalid
	}
	interval, count := "year", 1
	if offer.Plan == "weekly" {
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

func subPrice(sub dbo4qnastage.SubscriptionDbo) stripeplumbing.SubscriptionPrice {
	if sub.PriceID != "" {
		return stripeplumbing.SubscriptionPrice{Price: sub.PriceID}
	}
	return stripeplumbing.SubscriptionPrice{
		Currency: "EUR", ProductID: sub.StripeProductID,
		UnitAmount: int64(sub.PaidCents), Interval: sub.Interval, IntervalCount: sub.IntervalCount,
	}
}

func gatePrice(g *dbo4qnastage.SubscriptionGateDbo) stripeplumbing.SubscriptionPrice {
	if g.PriceID != "" {
		return stripeplumbing.SubscriptionPrice{Price: g.PriceID}
	}
	return stripeplumbing.SubscriptionPrice{
		Currency: "EUR", ProductID: g.StripeProductID,
		UnitAmount: int64(g.PaidCents), Interval: g.Interval, IntervalCount: g.IntervalCount,
	}
}

func subOffer(sub dbo4qnastage.SubscriptionDbo) s.Offer {
	return s.Offer{
		Plan: sub.Plan, OfferVersion: sub.OfferVersion, Tier: sub.Tier,
		Units: sub.Units, PaidCents: sub.PaidCents, SingleCents: sub.SingleCents,
	}
}

func gateOffer(g *dbo4qnastage.SubscriptionGateDbo) s.Offer {
	return s.Offer{
		Plan: g.Plan, OfferVersion: g.OfferVersion, Tier: g.Tier,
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
	want := dbo4qnastage.SubscriptionDbo{
		StartRef:         req.Ref,
		SubscriberUserID: req.PayerUserID,
		Live:             req.Live,
		Plan:             req.Offer.Plan,
		OfferVersion:     req.Offer.OfferVersion,
		Tier:             req.Offer.Tier,
		Units:            req.Offer.Units,
		PaidCents:        req.Offer.PaidCents,
		SingleCents:      req.Offer.SingleCents,
		PriceID:          price.Price,
		StripeProductID:  price.ProductID,
		Interval:         interval,
		IntervalCount:    count,
		RenewalChannel:   &dbo4qnastage.PurchaseRenewalReference{Platform: req.Channel.Platform, ChannelID: req.Channel.ChannelID},
		StartLater:       req.StartLater,
	}
	key := subscriptionKey(req.SpaceID, req.Ref)
	if err := p.cfg.Store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var existing dbo4qnastage.SubscriptionDbo
		err := tx.Get(ctx, record.NewRecordWithData(key, &existing))
		if err == nil {
			if existing.StartRef != want.StartRef || existing.SubscriberUserID != want.SubscriberUserID ||
				existing.Live != want.Live || existing.Plan != want.Plan || existing.Tier != want.Tier ||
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
		Currency:   "EUR",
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
		var rev int64
		if sub.Gate != nil {
			rev = sub.Gate.RevisionSeq
			if sub.Gate.Approved && !sub.Gate.Consumed && sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(periodStart) &&
				gateOffer(sub.Gate) == req.Offer && gatePrice(sub.Gate) == price {
				return nil
			}
		}
		rev++
		gate := &dbo4qnastage.SubscriptionGateDbo{
			PeriodStart:     periodStart,
			RevisionSeq:     rev,
			Approved:        true,
			Plan:            req.Offer.Plan,
			OfferVersion:    req.Offer.OfferVersion,
			Tier:            req.Offer.Tier,
			Units:           req.Offer.Units,
			PaidCents:       req.Offer.PaidCents,
			SingleCents:     req.Offer.SingleCents,
			PriceID:         price.Price,
			StripeProductID: price.ProductID,
			Interval:        interval,
			IntervalCount:   count,
			ApprovedBy:      req.PayerUserID,
			ApprovedAt:      &now,
		}
		return tx.Update(ctx, key, []update.Update{update.ByFieldName("gate", gate)})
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
	cmd, err := p.subscriptionCommand(ctx, spaceID, payerUserID, ref)
	if err != nil {
		return stripeplumbing.SetupCheckout{}, err
	}
	if requestID == "" || successURL == "" || cancelURL == "" {
		return stripeplumbing.SetupCheckout{}, s.ErrInvalid
	}
	return p.subs.UpdateCard(ctx, stripesubs.UpdateCardRequest{
		Command:    cmd,
		Currency:   "EUR",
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
	if p.subs == nil {
		return stripesubs.Command{}, s.ErrRenewalUnavailable
	}
	scope := s.Scope{SpaceID: spaceID, PayerUserID: payerUserID}
	if !validScope(scope) || !validSubRef(ref) {
		return stripesubs.Command{}, s.ErrInvalid
	}
	sub, err := p.readSubscription(ctx, spaceID, ref)
	if err != nil {
		return stripesubs.Command{}, err
	}
	if sub.SubscriberUserID != payerUserID || sub.SubscriptionID == "" {
		return stripesubs.Command{}, s.ErrConflict
	}
	return stripesubs.Command{Space: spaceID, Ref: ref, Live: sub.Live, Subscription: sub.SubscriptionID}, nil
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
	key  *record.Key
	sub  dbo4qnastage.SubscriptionDbo
	card stripesubs.SavedCard
}

func (st subReadyState) Now() bool {
	return !st.sub.StartLater && st.sub.RefusalCode == "" && !st.sub.GateCanceled && !st.sub.Ended
}

func (p *Product) loadSubReady(ctx context.Context, tx dal.ReadTransaction, card stripesubs.SavedCard) (subReadyState, error) {
	key, sub, err := readSubscriptionTx(ctx, tx, card.Space, card.Ref)
	if err != nil {
		return subReadyState{}, err
	}
	if sub.Live != card.Live {
		return subReadyState{}, s.ErrConflict
	}
	return subReadyState{key: key, sub: sub, card: card}, nil
}

func (p *Product) applySubReady(ctx context.Context, tx dal.ReadwriteTransaction, st subReadyState, _ *capabilities.Draft, _ capabilities.Effects) error {
	return tx.Update(ctx, st.key, []update.Update{
		update.ByFieldName("setupSessionID", st.card.Session),
		update.ByFieldName("customerID", st.card.Customer),
	})
}

func (p *Product) loadSubTerms(ctx context.Context, tx dal.ReadTransaction, start stripesubs.Start) (stripesubs.Terms, error) {
	_, sub, err := readSubscriptionTx(ctx, tx, start.Space, start.Ref)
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
	key  *record.Key
	code string
}

func (p *Product) loadSubRefused(ctx context.Context, tx dal.ReadTransaction, r stripesubs.Refusal) (any, error) {
	key, _, err := readSubscriptionTx(ctx, tx, r.Space, r.Ref)
	if err != nil {
		return nil, err
	}
	return subRefusedState{key: key, code: r.Code}, nil
}

func (p *Product) applySubRefused(ctx context.Context, tx dal.ReadwriteTransaction, raw any, _ *capabilities.Draft, _ capabilities.Effects) error {
	st := raw.(subRefusedState)
	return tx.Update(ctx, st.key, []update.Update{update.ByFieldName("refusalCode", st.code)})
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
	_, sub, err := readSubscriptionTx(ctx, tx, r.Space, r.Ref)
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
	key, sub, err := readSubscriptionTx(ctx, tx, r.Space, r.Ref)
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
	key, sub, err := readSubscriptionTx(ctx, tx, fact.Start.Space, fact.Start.Ref)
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
	if fact.Kind == stripesubs.KindPaid {
		inv := fact.Invoice
		if inv == nil || !validID(inv.ID) || !strings.EqualFold(inv.Currency, "EUR") || inv.PeriodStart.IsZero() || !inv.PeriodEnd.After(inv.PeriodStart) {
			return subFactState{}, s.ErrInvalid
		}
		paymentID := inv.PaymentIntent
		if paymentID == "" {
			paymentID = inv.ID
		}
		scope := s.Scope{SpaceID: fact.Start.Space, PayerUserID: sub.SubscriberUserID}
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
		if sub.PaidPeriods == 0 {
			offer, price, interval, count = subOffer(sub), subPrice(sub), sub.Interval, sub.IntervalCount
		} else {
			if sub.Gate == nil || !sub.Gate.Approved || sub.Gate.Consumed || sub.GateCanceled ||
				!sub.Gate.PeriodStart.UTC().Truncate(time.Microsecond).Equal(invStart) {
				return subFactState{}, fmt.Errorf("%w: renewal period %s not approved", s.ErrConflict, invStart.Format(time.RFC3339))
			}
			offer, price, interval, count = gateOffer(sub.Gate), gatePrice(sub.Gate), sub.Gate.Interval, sub.Gate.IntervalCount
		}
		if inv.AmountPaid != int64(offer.PaidCents) {
			return subFactState{}, fmt.Errorf("%w: invoice %s amount %d != offer %d", s.ErrConflict, inv.ID, inv.AmountPaid, offer.PaidCents)
		}
		settle := s.Settlement{
			OrderID:   sub.StartRef,
			ID:        inv.ID,
			PaymentID: paymentID,
			Scope:     scope,
			Offer:     offer,
			PaidAt:    fact.ObservedAt.UTC(),
			Start:     inv.PeriodStart.UTC(),
			End:       inv.PeriodEnd.UTC(),
		}
		var b s.Book
		if err := b.ApplySettlement(settle); err != nil {
			return subFactState{}, err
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
		pKey := purchaseKey(fact.Start.Space, sub.LatestInvoiceID)
		var row dbo4qnastage.PurchaseDbo
		err := tx.Get(ctx, record.NewRecordWithData(pKey, &row))
		if err != nil && !record.IsNotFound(err) {
			return subFactState{}, err
		}
		if err == nil && row.StoppedAt == nil {
			st.stopPurchaseKey = pKey
		}
	}
	return st, nil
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
		return tx.Update(ctx, st.stopPurchaseKey, []update.Update{update.ByFieldName("stoppedAt", &t)})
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
