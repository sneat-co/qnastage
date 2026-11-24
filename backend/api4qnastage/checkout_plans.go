package api4qnastage

import (
	"net/http"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
)

// PathCheckoutPlans is GET checkout_plans (public): the plans whose
// new-buyer checkout this deployment offers. The app opens a plan's checkout
// only when this answer (or its own local TEST build) names it; every quote
// and confirmation is still checked on its own.
const PathCheckoutPlans = "checkout_plans"

type checkoutPlansAnswer struct {
	Open []string `json:"open"`
}

// openCheckoutPlans names the packs only when a verified pack checkout, its
// audience check, the purchased-show binding and the video delivery ports
// are all wired and admission is open. Plans and single shows are never
// opened here: they have no LIVE rail.
func (a *API) openCheckoutPlans() []string {
	o := a.options
	if o.ShowPurchases == nil || o.PurchaseAudienceCheckout == nil || !o.RedemptionAudience.Ready() || o.PurchasedShows == nil ||
		o.ShowRoom == nil || o.TerminalRoom == nil || o.Streamer == nil || o.PurchaseAdmission.Check() != nil {
		return []string{}
	}
	return []string{"pack1", "pack5", "pack10"}
}

func (a *API) checkoutPlans(w http.ResponseWriter, _ *http.Request, _ *facade4qnastage.Facade) {
	writeJSON(w, http.StatusOK, publicNoStore, checkoutPlansAnswer{Open: a.openCheckoutPlans()})
}
