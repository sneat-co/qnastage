package api4qnastage

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	PathObservePurchaseCheckout  = "observe_purchase_checkout"
	PathQuotePurchaseCheckout    = "quote_purchase_checkout"
	PathPurchaseCheckout         = "purchase_checkout"
	PathShowBillingSubscriptions = "show_billing_subscriptions"
	PathShowPurchases            = "show_purchases"
	PathQuoteShowReturn          = "quote_show_return"
	PathReturnShowPurchase       = "return_show_purchase"
	PathStopShowRenewal          = "stop_show_renewal"
)

type purchaseCheckoutBody struct {
	SpaceID   coretypes.SpaceID           `json:"spaceID"`
	RequestID string                      `json:"requestID"`
	Channel   showpurchase.ChannelLocator `json:"channel"`
	Revision  string                      `json:"revision"`
	Plan      string                      `json:"plan"`
	// Consent is the payer's withdrawal-right line; a new checkout requires
	// it, observing an earlier one does not.
	Consent showpurchase.WithdrawalConsent `json:"consent,omitzero"`
}
type purchaseRef struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	PurchaseID string            `json:"purchaseID"`
}
type purchaseMutation struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	PurchaseID string            `json:"purchaseID"`
	RequestID  string            `json:"requestID"`
}
type confirmPurchaseReturn struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	PurchaseID string            `json:"purchaseID"`
	RequestID  string            `json:"requestID"`
	Revision   string            `json:"revision"`
}

var purchaseIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Payment providers can include request details in their errors. Only named
// business outcomes may cross this boundary into the shared HTTP logger.
func purchaseError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, showpurchase.ErrAdmissionStopped):
		return showpurchase.ErrAdmissionStopped
	case errors.Is(err, showpurchase.ErrCheckoutExpiredUnpaid):
		return showpurchase.ErrCheckoutExpiredUnpaid
	case errors.Is(err, showpurchase.ErrAudienceUnavailable):
		return showpurchase.ErrAudienceUnavailable
	case errors.Is(err, showpurchase.ErrAudienceUnverified):
		return showpurchase.ErrAudienceUnverified
	case errors.Is(err, showpurchase.ErrPurchaseQuoteChanged):
		return showpurchase.ErrPurchaseQuoteChanged
	case errors.Is(err, showpurchase.ErrInvalid):
		return showpurchase.ErrInvalid
	case errors.Is(err, showpurchase.ErrPrivatePackOfferUnavailable):
		return showpurchase.ErrPrivatePackOfferUnavailable
	case errors.Is(err, showpurchase.ErrConflict):
		return showpurchase.ErrConflict
	default:
		return errPurchasesUnavailable
	}
}

type purchaseAudienceBody struct {
	RequestID string                      `json:"requestID"`
	SpaceID   coretypes.SpaceID           `json:"spaceID"`
	Channel   showpurchase.ChannelLocator `json:"channel"`
	Plan      string                      `json:"plan"`
	// DiscountCodes are the first-purchase discount IDs presented; the quote
	// then carries the discount, signed into its revision.
	DiscountCodes []string `json:"discountCodes,omitempty"`
	PackOffer     string   `json:"packOffer,omitempty"`
}

// discountedQuotes is a checkout that quotes first-purchase discounts
// (*showpurchase.AudienceCheckout).
type discountedQuotes interface {
	QuoteDiscounted(ctx context.Context, scope showpurchase.Scope, locator showpurchase.ChannelLocator, plan, request string, codes []string) (showpurchase.AudienceQuote, error)
}

func (a *API) quotePurchaseCheckout(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b purchaseAudienceBody) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if err := f.CheckPurchaseCheckout(b.SpaceID); err != nil {
			return 0, nil, err
		}
		if err := a.options.PurchaseAdmission.Check(); err != nil {
			return 0, nil, err
		}
		if !b.Channel.Valid() || !showpurchase.ValidCheckoutRequestID(b.RequestID) {
			return 0, nil, facade4qnastage.ErrBadRequest
		}
		if a.options.PurchaseAudienceCheckout == nil || !a.options.RedemptionAudience.Ready() {
			return 0, nil, errPurchasesUnavailable
		}
		var q showpurchase.AudienceQuote
		if b.PackOffer != "" {
			checkout, ok := a.options.PurchaseAudienceCheckout.(*showpurchase.AudienceCheckout)
			if !ok || len(b.DiscountCodes) != 0 {
				return 0, nil, showpurchase.ErrPrivatePackOfferUnavailable
			}
			q, err = checkout.QuotePrivatePack(r.Context(), scope, b.Channel, b.Plan, b.RequestID, b.PackOffer)
		} else if discounted, ok := a.options.PurchaseAudienceCheckout.(discountedQuotes); ok && len(b.DiscountCodes) > 0 {
			q, err = discounted.QuoteDiscounted(r.Context(), scope, b.Channel, b.Plan, b.RequestID, b.DiscountCodes)
		} else {
			q, err = a.options.PurchaseAudienceCheckout.Quote(r.Context(), scope, b.Channel, b.Plan, b.RequestID)
		}
		return http.StatusOK, q, purchaseError(err)
	})
}

func (a *API) purchaseCheckout(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b purchaseCheckoutBody) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if err := f.CheckPurchaseCheckout(b.SpaceID); err != nil {
			return 0, nil, err
		}
		if err := a.options.PurchaseAdmission.Check(); err != nil {
			return 0, nil, err
		}
		if !b.Channel.Valid() || b.Revision == "" || !b.Consent.Valid() || !showpurchase.ValidCheckoutRequestID(b.RequestID) {
			return 0, nil, facade4qnastage.ErrBadRequest
		}
		if a.options.PurchaseAudienceCheckout == nil || !a.options.RedemptionAudience.Ready() {
			return 0, nil, errPurchasesUnavailable
		}
		raw, err := a.options.PurchaseAudienceCheckout.Confirm(r.Context(), scope, b.Channel, b.Plan, b.Revision, b.RequestID, b.Consent)
		if err != nil {
			return 0, nil, purchaseError(err)
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "checkout.stripe.com" || u.User != nil || u.Path == "" {
			return 0, nil, errDatabaseUnavailable
		}
		return http.StatusOK, map[string]string{"checkoutURL": raw}, nil
	})
}
func (a *API) observePurchaseCheckout(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b purchaseCheckoutBody) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		state, err := a.options.PurchaseCheckoutObserver.Observe(r.Context(), scope, b.Channel, b.Plan, b.Revision, b.RequestID)
		return http.StatusOK, map[string]string{"state": state}, purchaseError(err)
	})
}

func (a *API) showPurchases(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (any, error) {
		ids := r.URL.Query()["spaceID"]
		if len(ids) != 1 {
			return nil, facade4qnastage.ErrBadRequest
		}
		scope, err := f.PurchaseScope(r.Context(), c, coretypes.SpaceID(ids[0]))
		if err != nil {
			return nil, err
		}
		purchases, err := a.options.ShowPurchases.Purchases(r.Context(), scope)
		if purchases == nil {
			purchases = []showpurchase.Summary{}
		}
		return struct {
			Purchases            []showpurchase.Summary `json:"purchases"`
			ImmediateCardReturns bool                   `json:"immediateCardReturns,omitempty"`
			CheckoutObservation  bool                   `json:"checkoutObservation,omitempty"`
		}{purchases, a.options.ImmediateCardReturns != nil && a.options.TestCustomerCards != nil, a.options.PurchaseCheckoutObserver != nil}, purchaseError(err)
	})
}
func (a *API) quoteShowReturn(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b purchaseRef) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) {
			return 0, nil, facade4qnastage.ErrBadRequest
		}
		q, err := a.options.ShowPurchases.QuoteReturn(r.Context(), scope, b.PurchaseID)
		return http.StatusOK, q, purchaseError(err)
	})
}
func (a *API) returnShowPurchase(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b confirmPurchaseReturn) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || !purchaseIDPattern.MatchString(b.RequestID) || b.Revision == "" || len(b.Revision) > 256 {
			return 0, nil, facade4qnastage.ErrBadRequest
		}
		q, err := a.options.ShowPurchases.ConfirmReturn(r.Context(), scope, b.PurchaseID, b.RequestID, b.Revision)
		return http.StatusOK, q, purchaseError(err)
	})
}
func (a *API) stopShowRenewal(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b purchaseMutation) (int, any, error) {
		scope, err := facade4qnastage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || !purchaseIDPattern.MatchString(b.RequestID) {
			return 0, nil, facade4qnastage.ErrBadRequest
		}
		err = a.options.ShowPurchases.StopRenewal(r.Context(), scope, b.PurchaseID, b.RequestID)
		return http.StatusOK, map[string]bool{"renewing": false}, purchaseError(err)
	})
}

// Payer-only billing management remains available after membership ends.
// No show activity, team data, or purchases belonging to another payer are returned.
func (a *API) showBillingSubscriptions(w http.ResponseWriter, r *http.Request, _ *facade4qnastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (any, error) {
		ids := r.URL.Query()["spaceID"]
		if len(ids) != 1 {
			return nil, facade4qnastage.ErrBadRequest
		}
		scope, err := facade4qnastage.PayerScope(c, coretypes.SpaceID(ids[0]))
		if err != nil {
			return nil, err
		}
		items, err := a.options.ShowPurchases.BillingSubscriptions(r.Context(), scope)
		if err != nil {
			return nil, purchaseError(err)
		}
		renewals := a.options.PurchaseRenewals
		scoped, limited := renewals.(interface{ CanReview(string) bool })
		if renewals == nil || limited && !scoped.CanReview(scope.SpaceID) {
			for i := range items {
				if items[i].Renewing && items[i].RenewalDecision != "" {
					items[i].RenewalDecision = "review_unavailable"
				}
			}
		}
		if items == nil {
			items = []showpurchase.BillingSubscription{}
		}
		return struct {
			Subscriptions []showpurchase.BillingSubscription `json:"subscriptions"`
		}{items}, nil
	})
}
