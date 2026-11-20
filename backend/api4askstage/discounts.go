package api4askstage

import (
	"net/http"

	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/apicore"
)

// First-purchase discount routes for Studio (signed-in creator only): the
// €15 voucher of this month, and €10 give-away codes. Mounted only when the
// host binds both discount ports.
const (
	PathCreateVoucher      = "create_voucher"
	PathListDiscounts      = "list_discounts"
	PathCreateDiscountCode = "create_discount_code"
	PathRevokeDiscount     = "revoke_discount"
)

type createDiscountCodeBody struct {
	Source string `json:"source"`
}

type revokeDiscountBody struct {
	ID string `json:"id"`
}

type revokedDiscount struct {
	ID      string `json:"id"`
	Revoked bool   `json:"revoked"`
}

type emptyBody struct{}

func (a *API) discountRoutes(get, post func(string, func(http.ResponseWriter, *http.Request, *f.Facade))) {
	if a.options.FirstDiscounts == nil || a.options.ChannelDiscounts == nil {
		return
	}
	get(PathListDiscounts, func(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
		signedInGet(w, r, func(r *http.Request, c f.Caller) (discount4invitus.AskStageDiscounts, error) {
			return fac.ListDiscounts(r.Context(), c)
		})
	})
	post(PathCreateVoucher, func(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
		signedInPost(w, r, func(r *http.Request, c f.Caller, _ emptyBody) (discount4invitus.VoucherSummary, error) {
			return fac.CreateVoucher(r.Context(), c, apicore.GetRemoteClientInfo(r))
		})
	})
	post(PathCreateDiscountCode, func(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
		signedInPost(w, r, func(r *http.Request, c f.Caller, b createDiscountCodeBody) (discount4invitus.DiscountCodeSummary, error) {
			return fac.CreateDiscountCode(r.Context(), c, b.Source, apicore.GetRemoteClientInfo(r))
		})
	})
	post(PathRevokeDiscount, func(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
		signedInPost(w, r, func(r *http.Request, c f.Caller, b revokeDiscountBody) (revokedDiscount, error) {
			if err := fac.RevokeDiscount(r.Context(), c, b.ID); err != nil {
				return revokedDiscount{}, err
			}
			return revokedDiscount{ID: b.ID, Revoked: true}, nil
		})
	})
}
