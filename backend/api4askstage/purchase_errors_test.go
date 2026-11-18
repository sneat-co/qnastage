package api4askstage

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type refusedPurchase struct {
	contractPurchases
	checkoutURL string
	err         error
}

func (c *refusedPurchase) OpenCheckout(context.Context, s.Scope, string, s.Offer) (string, error) {
	return c.checkoutURL, c.err
}
func (c *refusedPurchase) Purchases(context.Context, s.Scope) ([]s.Summary, error) { return nil, c.err }
func (c *refusedPurchase) BillingSubscriptions(context.Context, s.Scope) ([]s.BillingSubscription, error) {
	return nil, c.err
}

func TestOrganizerPurchaseRefusals(t *testing.T) {
	e, o := purchaseEnv(t)
	commerce := &refusedPurchase{}
	o.ShowPurchases = commerce
	o.PurchaseAudienceCheckout = newTestAudienceCheckout(t, commerce)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	order := confirmedPurchaseBody(t, e, "weekly", "checkout")
	for _, route := range []string{PathQuoteShowReturn, PathReturnShowPurchase, PathStopShowRenewal, PathPurchaseCheckout} {
		require.Equal(t, 400, e.do(http.MethodPost, route, uidOwner, `{"spaceID":"!"}`).Code, route)
		require.Equal(t, 400, e.do(http.MethodPost, route, uidOwner, `{"spaceID":"spacezulu7q"}`).Code, route)
	}
	for _, route := range []string{PathShowPurchases, PathShowBillingSubscriptions} {
		require.Equal(t, 400, e.do(http.MethodGet, route, uidOwner, "").Code)
		require.Equal(t, 400, e.do(http.MethodGet, route+"?spaceID=!", uidOwner, "").Code)
		require.Contains(t, e.must(http.MethodGet, route+"?spaceID=spacezulu7q", uidOwner, "").Body.String(), "[]")
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{s.ErrCheckoutExpiredUnpaid, 409, "checkout_expired_unpaid"},
		{s.ErrConflict, 409, "purchase_conflict"},
		{s.ErrInvalid, 400, "bad_request"},
	} {
		commerce.err = tc.err
		w := e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, order)
		require.Equal(t, tc.status, w.Code)
		require.Contains(t, w.Body.String(), tc.code)
	}
	commerce.err = errors.New("private-provider-details")
	failed := e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, order)
	require.GreaterOrEqual(t, failed.Code, 500)
	require.NotContains(t, failed.Body.String(), commerce.err.Error())
	require.GreaterOrEqual(t, e.do(http.MethodGet, PathShowBillingSubscriptions+"?spaceID=spacezulu7q", uidOwner, "").Code, 500)
	commerce.err = nil
	commerce.checkoutURL = "https://example.invalid/foreign"
	require.GreaterOrEqual(t, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, order).Code, 500)
	o.PurchasedShows = nil
	e.api = New(db, o)
	w := e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, order)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "video_not_available")
	require.Equal(t, 400, e.do(http.MethodGet, PathMyBroadcastConsent+"?unexpected=yes", uidOwner, "").Code)
}

func TestFacadeRejectsMissingDatabase(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 1)
	for _, provider := range []func(context.Context) (dal.DB, error){nil, func(context.Context) (dal.DB, error) { return nil, nil }} {
		_, err := New(provider, o).Facade(t.Context())
		require.ErrorIs(t, err, errDatabaseUnavailable)
	}
}
