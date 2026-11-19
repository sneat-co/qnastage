package api4askstage

import (
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	PathReviewShowRenewal = "review_show_renewal"
	PathAcceptShowRenewal = "accept_show_renewal"
)

func (a *API) reviewShowRenewal(w http.ResponseWriter, r *http.Request, _ *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b purchaseRef) (int, any, error) {
		scope, err := facade4askstage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) {
			return 0, nil, facade4askstage.ErrBadRequest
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

func (a *API) acceptShowRenewal(w http.ResponseWriter, r *http.Request, _ *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b renewalAcceptance) (int, any, error) {
		scope, err := facade4askstage.PayerScope(c, b.SpaceID)
		if err != nil {
			return 0, nil, err
		}
		if !purchaseIDPattern.MatchString(b.PurchaseID) || len(b.Revision) != 64 {
			return 0, nil, facade4askstage.ErrBadRequest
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
