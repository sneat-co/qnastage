package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestPublicAdmissionStopPreservesPurchaseServicingAndReopens(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	o.PurchaseAudienceCheckout = newTestAudienceCheckout(t, o.ShowPurchases)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	checkout := confirmedPurchaseBody(t, e, "weekly", "request")
	backend := new(backedReview)
	o.PurchaseRenewals = backend
	o.PurchaseAdmission = s.AdmissionPolicy{Stopped: true}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	renewal := fmt.Sprintf(`{"spaceID":%q,"purchaseID":"paid","revision":%q}`, spaceID, strings.Repeat("a", 64))
	quote := fmt.Sprintf(`{"spaceID":%q,"channel":{"platform":"youtube","handle":"@creator"},"plan":"weekly","requestID":"request"}`, spaceID)
	for _, tc := range []struct{ path, body string }{{PathQuotePurchaseCheckout, quote}, {PathPurchaseCheckout, checkout}, {PathAcceptShowRenewal, renewal}} {
		response := e.do(http.MethodPost, tc.path, uidOwner, tc.body)
		require.Equal(t, 503, response.Code, tc.path)
		require.Contains(t, response.Body.String(), "purchase_admission_stopped")
	}
	require.Empty(t, backend.revision)
	require.Equal(t, http.StatusOK, e.do(http.MethodPost, PathReviewShowRenewal, uidOwner, fmt.Sprintf(`{"spaceID":%q,"purchaseID":"paid"}`, spaceID)).Code)
	for _, path := range []string{PathShowPurchases, PathShowBillingSubscriptions} {
		require.Equal(t, http.StatusOK, e.do(http.MethodGet, path+"?spaceID="+string(spaceID), uidOwner, "").Code)
	}
	o.PurchaseAdmission = s.AdmissionPolicy{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	require.Equal(t, http.StatusOK, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, checkout).Code)
	require.Equal(t, http.StatusOK, e.do(http.MethodPost, PathAcceptShowRenewal, uidOwner, renewal).Code)
	require.NotEmpty(t, backend.revision)
	require.ErrorIs(t, purchaseError(fmt.Errorf("wrapped: %w", s.ErrAdmissionStopped)), s.ErrAdmissionStopped)
}
