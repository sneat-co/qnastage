package api4qnastage

import (
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"net/http"
)

// The user wallet stays accessible independently of current Space membership.
func (a *API) customerCards(action string) func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade) {
	return func(w http.ResponseWriter, r *http.Request, _ *facade4qnastage.Facade) {
		r, c, err := caller(w, r)
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		if a.options.TestCustomerCards == nil {
			writeJSON(w, http.StatusOK, perUser, map[string]bool{"enabled": false})
			return
		}
		a.options.TestCustomerCards.ServeAuthenticatedCardWithdrawal(w, r, c.UserID, action)
	}
}
