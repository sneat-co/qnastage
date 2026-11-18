package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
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
	x, err := s.NewAudienceCheckout(backend, backend, backend, time.Now, 10*time.Minute)
	require.NoError(t, err)
	return x
}
func (a *testAudienceOrders) ResolvePurchaseAudience(context.Context, s.Scope, s.ChannelLocator) (s.VerifiedAudience, error) {
	return s.VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: "@test", Subscribers: 900, MeasuredAt: time.Now().UTC(), Source: "read"}, nil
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

type refusingAudienceQuote struct {
	s.VerifiedCheckout
	calls int
	err   error
}

func (r *refusingAudienceQuote) Quote(context.Context, s.Scope, s.ChannelLocator, string) (s.AudienceQuote, error) {
	r.calls++
	return s.AudienceQuote{}, r.err
}
func TestAudienceVerificationEndpointGatesQuotaAndReportsManualOption(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	reader := &refusingAudienceQuote{err: s.ErrAudienceUnavailable}
	o.PurchaseAudienceCheckout = reader
	body := fmt.Sprintf(`{"spaceID":%q,"channel":{"platform":"youtube","handle":"@test"},"plan":"pack5"}`, spaceID)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	blocked := o
	blocked.UnpaidVideoSpaces = append(blocked.UnpaidVideoSpaces, spaceID)
	e.api = New(db, blocked)
	require.Equal(t, 409, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, body).Code)
	require.Zero(t, reader.calls)
	unwired := o
	unwired.RedemptionAudience = nil
	e.api = New(db, unwired)
	require.Equal(t, 503, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, body).Code)
	require.Zero(t, reader.calls)
	e.api = New(db, o)
	r := e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, body)
	require.Equal(t, 503, r.Code)
	require.Contains(t, r.Body.String(), "purchase_audience_unavailable")
	require.Contains(t, r.Body.String(), "manual")
	reader.err = s.ErrAudienceUnverified
	r = e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, body)
	require.Equal(t, 409, r.Code)
	require.Contains(t, r.Body.String(), "purchase_audience_unverified")
}

type testRedemptionReader struct {
	now    func() time.Time
	manual bool
}

func (r testRedemptionReader) ResolvePurchaseAudience(_ context.Context, _ s.Scope, locator s.ChannelLocator) (s.VerifiedAudience, error) {
	if r.manual {
		return s.VerifiedAudience{}, s.ErrAudienceUnverified
	}
	return s.VerifiedAudience{Platform: locator.Platform, Handle: locator.Handle, ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Subscribers: 900, MeasuredAt: r.now(), Source: "read"}, nil
}
func testRedemption(now func() time.Time, manual bool) *f.RedemptionAudience {
	return &f.RedemptionAudience{Resolver: testRedemptionReader{now, manual}, MaxAge: time.Hour}
}
