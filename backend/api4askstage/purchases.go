package api4askstage

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	PathPurchaseCheckout         = "purchase_checkout"
	PathShowBillingSubscriptions = "show_billing_subscriptions"
	PathShowPurchases            = "show_purchases"
	PathQuoteShowReturn          = "quote_show_return"
	PathReturnShowPurchase       = "return_show_purchase"
	PathStopShowRenewal          = "stop_show_renewal"
)

type purchaseCheckoutBody struct {
	SpaceID   coretypes.SpaceID `json:"spaceID"`
	RequestID string            `json:"requestID"`
	Tier      string            `json:"tier"`
	Plan      string            `json:"plan"`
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
	case errors.Is(err, showpurchase.ErrCheckoutExpiredUnpaid):
		return showpurchase.ErrCheckoutExpiredUnpaid
	case errors.Is(err, showpurchase.ErrInvalid):
		return showpurchase.ErrInvalid
	case errors.Is(err, showpurchase.ErrConflict):
		return showpurchase.ErrConflict
	default:
		return errPurchasesUnavailable
	}
}

func (a *API) purchaseCheckout(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b purchaseCheckoutBody) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if err := f.CheckPurchaseCheckout(b.SpaceID); err != nil {
			return 0, nil, err
		}
		offer, err := showpurchase.SelectOffer(b.Plan, b.Tier)
		if err != nil || !purchaseIDPattern.MatchString(b.RequestID) {
			return 0, nil, facade4askstage.ErrBadRequest
		}
		raw, err := a.options.ShowPurchases.OpenCheckout(r.Context(), scope, b.RequestID, offer)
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
func (a *API) showPurchases(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4askstage.Caller) (any, error) {
		ids := r.URL.Query()["spaceID"]
		if len(ids) != 1 {
			return nil, facade4askstage.ErrBadRequest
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
			Purchases []showpurchase.Summary `json:"purchases"`
		}{purchases}, purchaseError(err)
	})
}
func (a *API) quoteShowReturn(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b purchaseRef) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) {
			return 0, nil, facade4askstage.ErrBadRequest
		}
		q, err := a.options.ShowPurchases.QuoteReturn(r.Context(), scope, b.PurchaseID)
		return http.StatusOK, q, purchaseError(err)
	})
}
func (a *API) returnShowPurchase(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b confirmPurchaseReturn) (int, any, error) {
		scope, err := f.PurchaseScope(r.Context(), c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || !purchaseIDPattern.MatchString(b.RequestID) || b.Revision == "" || len(b.Revision) > 256 {
			return 0, nil, facade4askstage.ErrBadRequest
		}
		q, err := a.options.ShowPurchases.ConfirmReturn(r.Context(), scope, b.PurchaseID, b.RequestID, b.Revision)
		return http.StatusOK, q, purchaseError(err)
	})
}
func (a *API) stopShowRenewal(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b purchaseMutation) (int, any, error) {
		scope, err := facade4askstage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || !purchaseIDPattern.MatchString(b.RequestID) {
			return 0, nil, facade4askstage.ErrBadRequest
		}
		err = a.options.ShowPurchases.StopRenewal(r.Context(), scope, b.PurchaseID, b.RequestID)
		return http.StatusOK, map[string]bool{"renewing": false}, purchaseError(err)
	})
}

// Payer-only billing management remains available after membership ends.
// No show activity, team data, or purchases belonging to another payer are returned.
func (a *API) showBillingSubscriptions(w http.ResponseWriter, r *http.Request, _ *facade4askstage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4askstage.Caller) (any, error) {
		ids := r.URL.Query()["spaceID"]
		if len(ids) != 1 {
			return nil, facade4askstage.ErrBadRequest
		}
		scope, err := facade4askstage.PayerScope(c, coretypes.SpaceID(ids[0]))
		if err != nil {
			return nil, err
		}
		purchases, err := a.options.ShowPurchases.Purchases(r.Context(), scope)
		if err != nil {
			return nil, purchaseError(err)
		}
		type billingSubscription struct {
			PurchaseID string    `json:"purchaseID"`
			Plan       string    `json:"plan"`
			Renewing   bool      `json:"renewing"`
			PeriodEnd  time.Time `json:"periodEnd"`
		}
		items := []billingSubscription{}
		for _, p := range purchases {
			if p.Plan == "weekly" || p.Plan == "monthly" {
				items = append(items, billingSubscription{p.PurchaseID, p.Plan, p.Renewing, p.PeriodEnd})
			}
		}
		return struct {
			Subscriptions []billingSubscription `json:"subscriptions"`
		}{items}, nil
	})
}
