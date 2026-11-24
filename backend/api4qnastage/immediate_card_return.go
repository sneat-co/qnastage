package api4qnastage

import (
	"errors"
	"net/http"

	"github.com/sneat-co/sneat-go-core/coretypes"

	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

const (
	PathQuotePurchaseCardReturn   = "quote_purchase_card_return"
	PathConfirmPurchaseCardReturn = "confirm_purchase_card_return"
)

type cardReturnPreview struct {
	SpaceID    coretypes.SpaceID `json:"spaceID"`
	PurchaseID string            `json:"purchaseID"`
	SourceID   string            `json:"sourceID"`
}
type cardReturnConfirm struct {
	SpaceID      coretypes.SpaceID `json:"spaceID"`
	PurchaseID   string            `json:"purchaseID"`
	Confirmation string            `json:"confirmation"`
}

func immediateRef(r *http.Request, facade *f.Facade, c f.Caller, req purchaseRef) (p.PurchaseReturnRef, error) {
	scope, err := facade.PurchaseScope(r.Context(), c, req.SpaceID)
	if err != nil {
		return p.PurchaseReturnRef{}, err
	}
	if !purchaseIDPattern.MatchString(req.PurchaseID) {
		return p.PurchaseReturnRef{}, f.ErrBadRequest
	}
	return p.PurchaseReturnRef{ProductID: "qnastage", SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID, PurchaseID: req.PurchaseID}, nil
}
func immediateError(err error) error {
	switch {
	case errors.Is(err, p.ErrCardQuoteChanged), errors.Is(err, p.ErrCardOperationMissing):
		return s.ErrConflict
	case errors.Is(err, p.ErrCardRequestInvalid):
		return f.ErrBadRequest
	default:
		return purchaseError(err)
	}
}
func (a *API) quotePurchaseCardReturn(w http.ResponseWriter, r *http.Request, facade *f.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c f.Caller, b cardReturnPreview) (int, any, error) {
		ref, err := immediateRef(r, facade, c, purchaseRef{SpaceID: b.SpaceID, PurchaseID: b.PurchaseID})
		if err != nil {
			return 0, nil, err
		}
		q, err := a.options.ImmediateCardReturns.Preview(r.Context(), ref, b.SourceID)
		return http.StatusOK, q, immediateError(err)
	})
}
func (a *API) confirmPurchaseCardReturn(w http.ResponseWriter, r *http.Request, facade *f.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c f.Caller, b cardReturnConfirm) (int, any, error) {
		ref, err := immediateRef(r, facade, c, purchaseRef{SpaceID: b.SpaceID, PurchaseID: b.PurchaseID})
		if err != nil {
			return 0, nil, err
		}
		if b.Confirmation == "" {
			return 0, nil, f.ErrBadRequest
		}
		op, err := a.options.ImmediateCardReturns.Confirm(r.Context(), ref, b.Confirmation)
		return http.StatusOK, op, immediateError(err)
	})
}
