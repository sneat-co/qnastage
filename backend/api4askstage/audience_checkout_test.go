package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

type testAudienceOrders struct {
	orders   map[string]s.AudienceOrder
	commerce s.Commerce
}

func newTestAudienceCheckout(t *testing.T, commerce s.Commerce) *s.AudienceCheckout {
	t.Helper()
	backend := &testAudienceOrders{map[string]s.AudienceOrder{}, commerce}
	x, err := s.NewAudienceCheckout(backend, backend, backend, time.Now)
	require.NoError(t, err)
	return x
}
func (a *testAudienceOrders) ResolvePurchaseAudience(context.Context, s.Scope, s.ChannelLocator) (s.VerifiedAudience, error) {
	return s.VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: "@test", Subscribers: 900, MeasuredAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Source: "read"}, nil
}
func (a *testAudienceOrders) OriginalAudienceOrder(_ context.Context, scope s.Scope, key string) (s.AudienceOrder, bool, error) {
	o, found := a.orders[scope.SpaceID+"/"+scope.PayerUserID+"/"+key]
	return o, found, nil
}
func (a *testAudienceOrders) AdmitAudienceOrder(_ context.Context, scope s.Scope, key string, want s.AudienceOrder) (s.AudienceOrder, error) {
	want.ID = key
	a.orders[scope.SpaceID+"/"+scope.PayerUserID+"/"+key] = want
	return want, nil
}
func (a *testAudienceOrders) Checkout(ctx context.Context, o s.Order) (string, error) {
	return a.commerce.OpenCheckout(ctx, o.Scope, o.ID, o.Offer)
}
func confirmedPurchaseBody(t *testing.T, e *env, plan, request string) string {
	t.Helper()
	const channel = `"channel":{"platform":"youtube","handle":"@test"}`
	preview := e.must(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, fmt.Sprintf(`{"spaceID":%q,%s,"plan":%q}`, spaceID, channel, plan))
	var q s.AudienceQuote
	require.NoError(t, json.Unmarshal(preview.Body.Bytes(), &q))
	require.NotEmpty(t, q.Revision)
	return fmt.Sprintf(`{"spaceID":%q,%s,"plan":%q,"revision":%q,"requestID":%q}`, spaceID, channel, plan, q.Revision, request)
}

func TestCheckoutRequiresServerAudienceEvidence(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	const valid = `{"spaceID":"spacezulu7q","channel":{"platform":"youtube","handle":"@test"},"plan":"pack5"}`
	const confirm = `{"spaceID":"spacezulu7q","channel":{"platform":"youtube","handle":"@test"},"plan":"pack5","requestID":"attempt","revision":"anything"}`
	require.Equal(t, 404, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOutsider, valid).Code)
	require.Equal(t, 400, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, `{"spaceID":"spacezulu7q","plan":"pack5"}`).Code)
	require.Equal(t, 503, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, valid).Code)
	require.Equal(t, 503, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, confirm).Code)
	require.Equal(t, 400, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, `{"spaceID":"spacezulu7q","requestID":"attempt","tier":"0","plan":"pack5"}`).Code)
	for _, evidence := range []error{s.ErrAudienceUnverified, s.ErrPurchaseQuoteChanged} {
		require.ErrorIs(t, purchaseError(evidence), evidence)
	}
}
