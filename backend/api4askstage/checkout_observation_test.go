package api4askstage

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type observationPackRail struct {
	s.BoundedOrderRail
	row   s.Order
	opens int
}

func (r *observationPackRail) ReadBoundedOrder(_ context.Context, scope s.Scope, id string) (s.Order, bool, error) {
	if r.row.ID == id && r.row.Scope == scope {
		return r.row, true, nil
	}
	return s.Order{}, false, nil
}
func (r *observationPackRail) AdmitPackOrder(_ context.Context, o s.Order) (s.Order, error) {
	r.row = o
	return o, nil
}
func (r *observationPackRail) OpenPackCheckout(_ context.Context, id string) (string, error) {
	r.opens++
	return "https://checkout.stripe.com/c/pay/cs_test_original", nil
}

func checkoutObservationScenario(t *testing.T) []recorded {
	e, o := purchaseEnv(t)
	keys, err := s.NewQuoteKeys("local", map[string][]byte{"local": []byte(strings.Repeat("k", 32))})
	require.NoError(t, err)
	rail := &observationPackRail{}
	orders, err := s.NewBoundedOrders(rail, keys, "test", "acct_demo", e.clock.now)
	require.NoError(t, err)
	o.ShowPurchases = contractPurchases{}
	o.PurchaseAudienceCheckout, err = s.NewAudienceCheckout(&testAudienceOrders{}, orders, orders, e.clock.now, time.Hour, keys)
	require.NoError(t, err)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	body := confirmedPurchaseBody(t, e, "pack5", "original")
	// No checkout starts until the payer ticks the current withdrawal-right line.
	for _, consent := range []string{"", `,"consent":{"accepted":false,"version":"` + s.WithdrawalConsentVersion + `"}`, `,"consent":{"accepted":true,"version":"askstage-withdrawal-older"}`} {
		unticked := strings.Replace(body, ","+withdrawalConsentJSON, consent, 1)
		require.NotEqual(t, body, unticked)
		require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, unticked).Code)
	}
	require.Zero(t, rail.opens)
	e.must(http.MethodPost, PathPurchaseCheckout, uidOwner, body)
	require.Equal(t, 1, rail.opens)
	o.PurchaseAdmission.Stopped = true
	reads := 0
	o.PurchaseCheckoutObserver, err = s.NewCheckoutObserver(keys, orders, func(_ context.Context, order s.Order, ref *s.RenewalReference) (string, error) {
		require.Equal(t, rail.row, order)
		require.Nil(t, ref)
		reads++
		return "open", nil
	})
	require.NoError(t, err)
	e.api = New(db, o)
	stopped := e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, body)
	require.Contains(t, stopped.Body.String(), "purchase_admission_stopped")
	for _, user := range []string{"", uidViewerA, uidAdmin} {
		require.GreaterOrEqual(t, e.do(http.MethodPost, PathObservePurchaseCheckout, user, body).Code, 400)
	}
	require.Zero(t, reads)
	r := e.must(http.MethodPost, PathObservePurchaseCheckout, uidOwner, body)
	e.must(http.MethodPost, PathObservePurchaseCheckout, uidOwner, body)
	require.Equal(t, 2, reads)
	require.Equal(t, 1, rail.opens)
	return []recorded{{PathObservePurchaseCheckout, r}}
}
