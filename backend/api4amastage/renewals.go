package api4amastage

import (
	"net/http"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	PathReviewShowRenewal = "review_show_renewal"
	PathAcceptShowRenewal = "accept_show_renewal"
)

func (a *API) reviewShowRenewal(w http.ResponseWriter, r *http.Request, _ *facade4amastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4amastage.Caller, b purchaseRef) (int, any, error) {
		scope, err := facade4amastage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) {
			return 0, nil, facade4amastage.ErrBadRequest
		}
		if a.options.PurchaseRenewals == nil {
			return 0, nil, errPurchasesUnavailable
		}
		q, err := a.options.PurchaseRenewals.Review(r.Context(), scope, b.PurchaseID)
		return http.StatusOK, q, purchaseError(err)
	})
}

type renewalAcceptance struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	PurchaseID string            `json:"purchaseID"`
	Revision   string            `json:"revision"`
}

func (a *API) acceptShowRenewal(w http.ResponseWriter, r *http.Request, _ *facade4amastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4amastage.Caller, b renewalAcceptance) (int, any, error) {
		scope, err := facade4amastage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || len(b.Revision) != 64 {
			return 0, nil, facade4amastage.ErrBadRequest
		}
		if err := a.options.PurchaseAdmission.Check(); err != nil {
			return 0, nil, err
		}
		if a.options.PurchaseRenewals == nil {
			return 0, nil, errPurchasesUnavailable
		}
		q, err := a.options.PurchaseRenewals.Accept(r.Context(), scope, b.PurchaseID, b.Revision)
		return http.StatusOK, q, purchaseError(err)
	})
}
