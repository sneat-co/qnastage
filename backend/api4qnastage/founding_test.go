package api4qnastage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	"github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type apiFakeCheckout struct{}

func (apiFakeCheckout) EnsureProductPayerCustomer(_ context.Context, scope, product, space string) (string, error) {
	return "cus_" + scope + "_" + product + "_" + space, nil
}
func (apiFakeCheckout) CreateCheckoutSession(_ context.Context, _ stripeplumbing.CheckoutSessionRequest) (stripeplumbing.CheckoutSession, error) {
	return stripeplumbing.CheckoutSession{ID: "cs_api_1", URL: "https://checkout.stripe.com/pay/cs_api_1"}, nil
}

type apiFakeMoneyStripe struct {
	payments map[string]moneymodule.Payment
}

func (f *apiFakeMoneyStripe) ReadPayment(_ context.Context, _, pi string, _ bool) (moneymodule.Payment, error) {
	return f.payments[pi], nil
}
func (*apiFakeMoneyStripe) ListRefunds(context.Context, string, string, bool) ([]moneymodule.Refund, error) {
	return nil, nil
}
func (*apiFakeMoneyStripe) ReadRefund(context.Context, string, string, bool) (moneymodule.Refund, error) {
	return moneymodule.Refund{}, nil
}
func (*apiFakeMoneyStripe) CreateRefund(_ context.Context, _ string, _ bool, r moneymodule.NewRefund, _ string) (moneymodule.Refund, error) {
	return moneymodule.Refund{ID: "re_api_1", Status: moneymodule.RefundPending, Amount: r.Amount, Request: r.Request, Reason: r.Reason}, nil
}
func (*apiFakeMoneyStripe) ReadDisputes(context.Context, string, moneymodule.Payment) (moneymodule.DisputeFacts, error) {
	return moneymodule.DisputeFacts{}, nil
}

type apiFakeTasks struct{}

func (apiFakeTasks) Create(context.Context, exactlyonce.Task) error { return nil }
func (apiFakeTasks) Exists(context.Context, string) (bool, error)   { return false, nil }

type apiSpaceOwners struct {
	owners map[string]bool
}

func (a apiSpaceOwners) IsOwner(_ context.Context, uid string, spaceID coretypes.SpaceID) (bool, error) {
	return a.owners[uid+"/"+string(spaceID)], nil
}

type apiTestIdentity struct{}

func (apiTestIdentity) Authorize(context.Context, dal.ReadTransaction, h.Scope, string, string) error {
	return nil
}
func (apiTestIdentity) Customer(_ context.Context, _ dal.ReadTransaction, _ h.Scope, _, payer string) (string, error) {
	return "cus_" + payer, nil
}

type apiPersonalSpaces struct{}

func (apiPersonalSpaces) Resolve(_ context.Context, uid string) (string, error) {
	return "personal_" + uid, nil
}

type apiPaymentPorts struct{ at time.Time }

func (apiPaymentPorts) OpenOrder(context.Context, s.Scope, string, s.Offer) (s.Order, error) {
	return s.Order{}, nil
}
func (apiPaymentPorts) Order(context.Context, string) (s.Order, error) { return s.Order{}, nil }
func (apiPaymentPorts) PrepareGrant(context.Context, dal.ReadwriteTransaction, s.Order, s.Invoice) (func() error, error) {
	return nil, nil
}
func (apiPaymentPorts) CheckFunding(context.Context, dal.ReadTransaction, s.Scope, string, string, string) error {
	return nil
}

type apiSpaceRoles struct {
	owners map[string]bool
}

func (a apiSpaceRoles) SpaceRoles(_ context.Context, uid string, spaceID coretypes.SpaceID) ([]string, error) {
	if a.owners[uid+"/"+string(spaceID)] {
		return []string{facade4qnastage.SpaceRoleOwner}, nil
	}
	return nil, nil
}

func TestFoundingHTTPStatusDirectoryCheckoutRefundTransferAndAdminFourEyes(t *testing.T) {
	useFakeVerifier(t)
	_ = cp.RegisterWalletProducts(cp.WalletProductSpec{Product: purchase4qnastage.ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true})

	db := sneatcoretesting.NewInMemoryTestDB()
	nowTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return nowTime }

	owners := map[string]bool{
		uidOwner + "/personal1": true,
		uidOwner + "/biz1":      true,
	}
	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		DB:            db,
		Scope:         "test",
		SpaceOwners:   apiSpaceOwners{owners: owners},
		Checkout:      apiFakeCheckout{},
		SubWithdrawer: purchase4qnastage.DiscountedSubWithdrawer{},
		Now:           now,
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(t.Context(), db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, now()))

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_api_fm"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim:      func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error { return nil },
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, apiTestIdentity{}, noLegacy, apiPersonalSpaces{})
	require.NoError(t, err)
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: apiFakeTasks{}, Now: now})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, purchase4qnastage.ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: purchase4qnastage.ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := purchase4qnastage.NewStore(db, apiPaymentPorts{at: now()}, now)
	require.NoError(t, err)

	ms := &apiFakeMoneyStripe{payments: map[string]moneymodule.Payment{}}
	cat, err := s.NewPackCatalog(nil)
	require.NoError(t, err)
	prod, err := purchase4qnastage.NewProduct(purchase4qnastage.ProductConfig{
		Scope:       "test",
		Store:       store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:      cat,
		Stripe:      ms,
		Disputes:    ms,
		Founding:    fmSvc,
		Now:         now,
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: stripeevents.NewRegistry(), Runner: runner}, prod.Capability))

	adminUID := uidHost
	opts := facade4qnastage.Options{
		Now:                  now,
		SpaceRoles:           apiSpaceRoles{owners: owners},
		Founding:             fmSvc,
		FoundingRunner:       runner,
		FoundingExpireSecret: "task-secret",
		PlatformAdmin: func(r *http.Request) error {
			// Accept pidHost or uidOwner/uidModerator for two-admin OOB test
			if r.Header.Get("X-Admin-Allow") == "1" {
				return nil
			}
			return facade4qnastage.ErrNotPlatformAdmin
		},
	}
	api := New(func(context.Context) (dal.DB, error) { return db, nil }, opts)

	// 1. Public founding/status carries edge cache headers and matching fields.
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingStatus, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "public, max-age=15, stale-while-revalidate=30", rec.Header().Get("Cache-Control"))
	require.Equal(t, "public, max-age=15", rec.Header().Get("CDN-Cache-Control"))
	var statusBody map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &statusBody))
	require.Equal(t, float64(350), statusBody["totalCapacity"])
	require.Equal(t, "active", statusBody["status"])

	// 2. Authenticated POST founding/checkout -> reserved; GET founding/me -> empty until settled.
	coReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingCheckout, httpBody(`{
		"spaceId":"personal1","payingSpaceId":"personal1","campaignId":"founding-v1",
		"tier":"backer","billingCountry":"IE","successUrl":"https://askstage.tv/ok","cancelUrl":"https://askstage.tv/c"
	}`))
	coReq.Header.Set("Content-Type", "application/json")
	coReq.Header.Set("Origin", allowedOrigin)
	coReq.Header.Set("Authorization", "Bearer "+token(uidOwner))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, coReq)
	require.Equal(t, http.StatusOK, rec.Code)
	// G3-09: Assert POST founding/checkout returns camelCase JSON keys nested under "order".
	var coRaw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &coRaw))
	orderRaw, ok := coRaw["order"].(map[string]any)
	require.True(t, ok)
	require.NotEmpty(t, orderRaw["orderId"])
	require.Equal(t, "reserved", orderRaw["status"])
	require.Equal(t, float64(25000), orderRaw["amountMinor"])
	require.Equal(t, "EUR", orderRaw["currency"])
	var coResp foundingCheckoutAnswer
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &coResp))
	require.Equal(t, "cs_api_1", coResp.CheckoutSessionID)

	// Settle payment so membership activates.
	_, err = fmSvc.SettleFoundingOrder(t.Context(), founding4qnastage.SettlementInput{
		SpaceID: "personal1", OrderID: coResp.Order.OrderID, PaymentID: "pi_apifm1",
		Currency: "EUR", AmountMinor: 25000, PaidAt: now(),
	})
	require.NoError(t, err)
	ms.payments["pi_apifm1"] = moneymodule.Payment{
		ID: "pi_apifm1", Captured: 25000, Currency: "EUR", CreatedAt: now(),
		Metadata: map[string]string{"entitlement_space": "personal1", "space": "personal1", "founding_order": coResp.Order.OrderID},
	}

	// 3. Directory opt-in -> GET founding/directory returns member with edge cache!
	optReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingDirectoryOptIn, httpBody(`{
		"spaceId":"personal1","optIn":true,"displayName":"Owner One","channelHandle":"@owner1"
	}`))
	optReq.Header.Set("Content-Type", "application/json")
	optReq.Header.Set("Origin", allowedOrigin)
	optReq.Header.Set("Authorization", "Bearer "+token(uidOwner))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, optReq)
	require.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingDirectory, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "public, max-age=15, stale-while-revalidate=30", rec.Header().Get("Cache-Control"))
	require.Contains(t, rec.Body.String(), `"Owner One"`)

	// 4. Personal -> Business transfer + founding/me sanitization check (FM-G3-NEW-09).
	trReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingTransfer, httpBody(`{"fromSpaceId":"personal1","toSpaceId":"biz1"}`))
	trReq.Header.Set("Content-Type", "application/json")
	trReq.Header.Set("Origin", allowedOrigin)
	trReq.Header.Set("Authorization", "Bearer "+token(uidOwner))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, trReq)
	require.Equal(t, http.StatusOK, rec.Code)

	meReq := httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingMe, nil)
	meReq.Header.Set("Origin", allowedOrigin)
	meReq.Header.Set("Authorization", "Bearer "+token(uidOwner))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, meReq)
	require.Equal(t, http.StatusOK, rec.Code)
	var meResp foundingMeAnswer
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meResp))
	require.Equal(t, "biz1", meResp.FoundingSpaceID)
	require.Equal(t, int64(25000), meResp.BalanceMinor)
	require.Equal(t, "personal1", meResp.Membership.PayingSpaceID)
	require.NotContains(t, rec.Body.String(), "referrerUid")
	require.NotContains(t, rec.Body.String(), "referralHolds")
	require.NotContains(t, rec.Body.String(), "oobProposals")

	// FM-G3-NEW-09: Co-owner of biz1 (not payer uidOwner) must NOT see payer's Personal Space balance or PI IDs.
	owners[uidModerator+"/"+ "biz1"] = true
	meCoReq := httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingMe+"?space=biz1", nil)
	meCoReq.Header.Set("Origin", allowedOrigin)
	meCoReq.Header.Set("Authorization", "Bearer "+token(uidModerator))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, meCoReq)
	require.Equal(t, http.StatusOK, rec.Code)
	var meCoResp foundingMeAnswer
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meCoResp))
	require.NotNil(t, meCoResp.Membership)
	require.Equal(t, "backer", meCoResp.Membership.Tier)
	require.Equal(t, int64(0), meCoResp.BalanceMinor)
	require.Empty(t, meCoResp.Membership.PayingSpaceID)
	require.Empty(t, meCoResp.Membership.InitialPaymentIntentID)
	require.NotContains(t, rec.Body.String(), "referrerUid")
	require.NotContains(t, rec.Body.String(), "oobProposals")

	// 5. Refund without consent -> 400 founding_consent_required.
	refReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingRefund, httpBody(`{
		"payingSpaceId":"personal1","entitleSpaceId":"biz1","currency":"EUR","amountMinor":5000,"foundingConsent":false,"requestId":"r1"
	}`))
	refReq.Header.Set("Content-Type", "application/json")
	refReq.Header.Set("Origin", allowedOrigin)
	refReq.Header.Set("Authorization", "Bearer "+token(uidOwner))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, refReq)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "founding_consent_required")

	// 6. Admin release_allocation & four-eyes OOB propose/approve (same admin refused 403, second admin 200!).
	relReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathAdminFoundingRelease, httpBody(`{"campaignId":"founding-v1","tier":"champion","additionalPlaces":10}`))
	relReq.Header.Set("Content-Type", "application/json")
	relReq.Header.Set("Origin", allowedOrigin)
	relReq.Header.Set("Authorization", "Bearer "+token(adminUID))
	relReq.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, relReq)
	require.Equal(t, http.StatusOK, rec.Code)

	nowTime = nowTime.Add(181 * 24 * time.Hour)
	propReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathAdminFoundingOOBPropose, httpBody(`{
		"entitleSpaceId":"biz1","proposalId":"p1","paymentIntentId":"pi_apifm1",
		"amountMinor":5000,"currency":"EUR","reason":"voluntary_founding_refund","reference":"SEPA-1"
	}`))
	propReq.Header.Set("Content-Type", "application/json")
	propReq.Header.Set("Origin", allowedOrigin)
	propReq.Header.Set("Authorization", "Bearer "+token(adminUID))
	propReq.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, propReq)
	require.Equal(t, http.StatusOK, rec.Code)

	// Same admin tries to approve -> 403 four_eyes_violation!
	appReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathAdminFoundingOOBApprove, httpBody(`{
		"entitleSpaceId":"biz1","paymentIntentId":"pi_apifm1","proposalId":"p1","requestId":"req1"
	}`))
	appReq.Header.Set("Content-Type", "application/json")
	appReq.Header.Set("Origin", allowedOrigin)
	appReq.Header.Set("Authorization", "Bearer "+token(adminUID))
	appReq.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, appReq)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Contains(t, rec.Body.String(), "four_eyes_violation")

	// Second distinct admin (uidModerator) approves -> 200 OK!
	appReq2 := httptest.NewRequest(http.MethodPost, RoutePrefix+PathAdminFoundingOOBApprove, httpBody(`{
		"entitleSpaceId":"biz1","paymentIntentId":"pi_apifm1","proposalId":"p1","requestId":"req1"
	}`))
	appReq2.Header.Set("Content-Type", "application/json")
	appReq2.Header.Set("Origin", allowedOrigin)
	appReq2.Header.Set("Authorization", "Bearer "+token(uidModerator))
	appReq2.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, appReq2)
	require.Equal(t, http.StatusOK, rec.Code)

	// 7. G3-08: Spoofing another owner's entitleSpaceId on POST founding/refund is refused.
	spoofReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingRefund, httpBody(`{
		"payingSpaceId":"personal2","entitleSpaceId":"biz1","currency":"EUR","amountMinor":5000,"foundingConsent":true,"requestId":"spoof1"
	}`))
	spoofReq.Header.Set("Content-Type", "application/json")
	spoofReq.Header.Set("Origin", allowedOrigin)
	spoofReq.Header.Set("Authorization", "Bearer "+token(uidModerator))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, spoofReq)
	require.Equal(t, http.StatusForbidden, rec.Code)

	// 8. G3-10: POST founding/expire_order fails closed when FoundingExpireSecret is empty.
	optsNoSecret := opts
	optsNoSecret.FoundingExpireSecret = ""
	apiNoSecret := New(func(context.Context) (dal.DB, error) { return db, nil }, optsNoSecret)
	expReq := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingExpireOrder, httpBody(`{"orderId":"any","checkoutSessionId":"cs_any"}`))
	expReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	apiNoSecret.ServeHTTP(rec, expReq)
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func httpBody(s string) *strings.Reader { return strings.NewReader(s) }
