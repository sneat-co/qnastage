package api4qnastage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
	"time"
)

type testAudienceOrders struct {
	orders     map[string]s.Order
	commerce   s.Commerce
	historical []*syntheticHost
}

func newTestAudienceCheckout(t *testing.T, commerce s.Commerce, historical ...*syntheticHost) *s.AudienceCheckout {
	t.Helper()
	backend := &testAudienceOrders{map[string]s.Order{}, commerce, historical}
	keys, err := s.NewQuoteKeys("test", map[string][]byte{"test": []byte(strings.Repeat("q", 32))})
	require.NoError(t, err)
	x, err := s.NewAudienceCheckout(backend, backend, backend, func() time.Time { return start }, 10*time.Minute, keys)
	require.NoError(t, err)
	return x
}
func (a *testAudienceOrders) ResolvePurchaseAudience(context.Context, s.Scope, s.ChannelLocator) (s.VerifiedAudience, error) {
	return s.VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: "@test", Subscribers: 900, MeasuredAt: start, Source: "read"}, nil
}
func (a *testAudienceOrders) OriginalAudienceOrder(_ context.Context, scope s.Scope, key string) (s.Order, bool, error) {
	o, found := a.orders[scope.SpaceID+"/"+scope.PayerUserID+"/"+key]
	return o, found, nil
}
func (a *testAudienceOrders) AdmitAudienceOrder(_ context.Context, scope s.Scope, key string, want s.AudienceOrder) (s.Order, error) {
	want.ID = key
	a.orders[scope.SpaceID+"/"+scope.PayerUserID+"/"+key] = want.Order
	return want.Order, nil
}
func (a *testAudienceOrders) Checkout(ctx context.Context, o s.Order) (string, error) {
	return a.commerce.OpenCheckout(ctx, o.Scope, o.ID, o.Offer)
}
func (a *testAudienceOrders) BindRenewalReference(_ context.Context, _ s.Order, proposed s.RenewalReference) (s.RenewalReference, error) {
	return proposed, nil
}
func (a *testAudienceOrders) CheckoutReviewedSubscription(ctx context.Context, o s.Order, _ s.RenewalReference) (string, error) {
	if len(a.historical) > 0 {
		h := a.historical[0]
		original, err := h.OpenOrder(ctx, o.Scope, o.ID, o.Offer)
		if err != nil {
			return "", err
		}
		return h.Checkout(ctx, original)
	}
	return a.Checkout(ctx, o)
}

// withdrawalConsentJSON is the ticked withdrawal-right line a new checkout requires.
var withdrawalConsentJSON = fmt.Sprintf(`"consent":{"accepted":true,"version":%q}`, s.WithdrawalConsentVersion)

func confirmedPurchaseBody(t *testing.T, e *env, plan, request string) string {
	t.Helper()
	const channel = `"channel":{"platform":"youtube","handle":"@test"}`
	preview := e.must(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, fmt.Sprintf(`{"spaceID":%q,%s,"plan":%q,"requestID":%q}`, spaceID, channel, plan, request))
	var q s.AudienceQuote
	require.NoError(t, json.Unmarshal(preview.Body.Bytes(), &q))
	require.NotEmpty(t, q.Revision)
	return fmt.Sprintf(`{"spaceID":%q,%s,"plan":%q,"revision":%q,"requestID":%q,%s}`, spaceID, channel, plan, q.Revision, request, withdrawalConsentJSON)
}

func TestCheckoutRequiresServerAudienceEvidence(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	e.api = New(db, o)
	const valid = `{"spaceID":"spacezulu7q","channel":{"platform":"youtube","handle":"@test"},"plan":"pack5","requestID":"attempt"}`
	confirm := `{"spaceID":"spacezulu7q","channel":{"platform":"youtube","handle":"@test"},"plan":"pack5","requestID":"attempt","revision":"anything",` + withdrawalConsentJSON + `}`
	require.Equal(t, 404, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOutsider, valid).Code)
	require.Equal(t, 400, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, `{"spaceID":"spacezulu7q","plan":"pack5"}`).Code)
	require.Equal(t, 503, e.do(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, valid).Code)
	require.Equal(t, 503, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, confirm).Code)
	require.Equal(t, 400, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, `{"spaceID":"spacezulu7q","requestID":"attempt","tier":"0","plan":"pack5"}`).Code)
	require.ErrorIs(t, purchaseError(s.ErrQuoteKeyUnavailable), errPurchasesUnavailable)
	for _, evidence := range []error{s.ErrAudienceUnverified, s.ErrPurchaseQuoteChanged} {
		require.ErrorIs(t, purchaseError(evidence), evidence)
	}
}

type refusingAudienceQuote struct {
	s.VerifiedCheckout
	calls int
	err   error
}

func (r *refusingAudienceQuote) Quote(context.Context, s.Scope, s.ChannelLocator, string, string) (s.AudienceQuote, error) {
	r.calls++
	return s.AudienceQuote{}, r.err
}
func TestAudienceVerificationEndpointGatesQuotaAndReportsManualOption(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	reader := &refusingAudienceQuote{err: s.ErrAudienceUnavailable}
	o.PurchaseAudienceCheckout = reader
	body := fmt.Sprintf(`{"spaceID":%q,"channel":{"platform":"youtube","handle":"@test"},"plan":"pack5","requestID":"attempt"}`, spaceID)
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
