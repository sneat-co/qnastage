package api4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
)

type cardHandler func(http.ResponseWriter, *http.Request, string, string)

func (f cardHandler) ServeAuthenticatedCardWithdrawal(w http.ResponseWriter, r *http.Request, uid, action string) {
	f(w, r, uid, action)
}
func TestCustomerCardRoutesVerifyPayerAndRemainOffByDefault(t *testing.T) {
	e, o := purchaseEnv(t)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	require.JSONEq(t, `{"enabled":false}`, e.must(http.MethodGet, "card_withdrawals", uidOwner, "").Body.String())
	require.Equal(t, 404, e.do(http.MethodPost, "confirm_card_withdrawal", uidOwner, "{}").Code)
	received := ""
	o.TestCustomerCards = cardHandler(func(w http.ResponseWriter, _ *http.Request, uid, action string) {
		require.Equal(t, uidOwner, uid)
		received = action
		w.WriteHeader(http.StatusOK)
	})
	e.api = New(db, o)
	for _, a := range []struct{ method, name string }{{"GET", "card_withdrawals"}, {"GET", "card_withdrawal_status"}, {"POST", "cancel_card_withdrawal"}, {"POST", "quote_card_withdrawal"}, {"POST", "confirm_card_withdrawal"}} {
		received = ""
		denied := e.do(a.method, a.name, "", "{}")
		require.GreaterOrEqual(t, denied.Code, 400)
		require.Empty(t, received)
		e.must(a.method, a.name, uidOwner, "{}")
		require.Equal(t, a.name, received)
	}
}
