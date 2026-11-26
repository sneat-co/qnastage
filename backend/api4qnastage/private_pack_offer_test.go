package api4qnastage

import (
	"context"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestPrivatePackOfferRoutesRejectUnauthorizedOrUnavailableOffers(t *testing.T) {
	e, o := purchaseEnv(t)
	o.PlatformAdmin = adminCheck
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	require.Equal(t, 401, e.do(http.MethodPost, PathAdminAssignPackOffer, "", "").Code)
	require.Equal(t, 403, e.do(http.MethodPost, PathAdminAssignPackOffer, uidOwner, "").Code)
	require.Equal(t, 400, e.do(http.MethodPost, PathAdminAssignPackOffer, uidPlatformAdmin, "not json").Code)
	require.Equal(t, 503, e.do(http.MethodPost, PathAdminAssignPackOffer, uidPlatformAdmin, "{}").Code)
	o.PlatformAdmin = func(*http.Request) error { return nil }
	e.api = New(db, o)
	require.Equal(t, 401, e.do(http.MethodPost, PathAdminAssignPackOffer, "", "{}").Code)

	const body = `{"spaceID":"spacezulu7q","channel":{"platform":"youtube","handle":"@test"},"plan":"pack5","requestID":"attempt","packOffer":"9a557ce7-641a-446e-9968-f9d593a75853"}`
	o.ShowPurchases = contractPurchases{}
	for _, checkout := range []s.VerifiedCheckout{&refusingAudienceQuote{}, newTestAudienceCheckout(t, contractPurchases{})} {
		o.PurchaseAudienceCheckout = checkout
		e.api = New(db, o)
		answer := e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, body)
		require.Equal(t, 409, answer.Code, answer.Body.String())
		require.Contains(t, answer.Body.String(), "pack_offer_unavailable")
	}
}
