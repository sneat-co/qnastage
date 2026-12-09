package api4qnastage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	"github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type errFoundingDB struct {
	dal.DB
	queryErr error
	txErr    error
	getAt    int
	gets     int
}

func (d *errFoundingDB) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return d.DB.ExecuteQueryToRecordsReader(ctx, query)
}

func (d *errFoundingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, &errFoundingTx{ReadTransaction: tx, parent: d})
	}, opts...)
}

type errFoundingTx struct {
	dal.ReadTransaction
	parent *errFoundingDB
}

func (t *errFoundingTx) Get(ctx context.Context, rec record.Record) error {
	t.parent.gets++
	if t.parent.txErr != nil && t.parent.gets == t.parent.getAt {
		return t.parent.txErr
	}
	return t.ReadTransaction.Get(ctx, rec)
}

type errSpaceRoles struct {
	roles map[string][]string
	err   error
}

func (r errSpaceRoles) SpaceRoles(_ context.Context, uid string, spaceID coretypes.SpaceID) ([]string, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.roles[uid+"/"+string(spaceID)], nil
}

type stubFoundingRunner struct {
	res exactlyonce.Result
	err error
	got exactlyonce.Action
}

func (r *stubFoundingRunner) RunAction(_ context.Context, action exactlyonce.Action) (exactlyonce.Result, error) {
	r.got = action
	return r.res, r.err
}

func TestFoundingAPICoverageAllBranches(t *testing.T) {
	useFakeVerifier(t)
	_ = cp.RegisterWalletProducts(cp.WalletProductSpec{Product: purchase4qnastage.ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true})

	require.Nil(t, sanitizeMembershipForCaller(nil, uidOwner))

	db := sneatcoretesting.NewInMemoryTestDB()
	nowTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return nowTime }
	owners := map[string]bool{uidOwner + "/personal1": true, uidOwner + "/biz1": true}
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

	runner := &stubFoundingRunner{res: exactlyonce.Result{Outcome: exactlyonce.OutcomeProcessed}}
	roles := &errSpaceRoles{roles: map[string][]string{
		uidOwner + "/personal1": {facade4qnastage.SpaceRoleOwner},
		uidOwner + "/biz1":      {facade4qnastage.SpaceRoleOwner},
	}}

	// Exercise API with Now == nil for a.now() fallback and PlatformAdmin == nil.
	apiNoAdmin := New(func(context.Context) (dal.DB, error) { return db, nil }, facade4qnastage.Options{
		Founding: fmSvc,
	})
	require.False(t, apiNoAdmin.now().IsZero())

	dbFail := errors.New("db down")
	var failOpenDB bool
	wrapDB := &errFoundingDB{DB: db}
	dbProvider := func(context.Context) (dal.DB, error) {
		if failOpenDB {
			return nil, dbFail
		}
		return wrapDB, nil
	}

	opts := facade4qnastage.Options{
		Now:                  now,
		SpaceRoles:           roles,
		Founding:             fmSvc,
		FoundingRunner:       runner,
		FoundingExpireSecret: "task-secret",
		FoundingLive:         true,
		PlatformAdmin: func(r *http.Request) error {
			if r.Header.Get("X-Admin-Allow") == "1" {
				return nil
			}
			return facade4qnastage.ErrNotPlatformAdmin
		},
	}
	api := New(dbProvider, opts)

	reqWith := func(method, path, body, uid string) *http.Request {
		r := httptest.NewRequest(method, RoutePrefix+path, httpBody(body))
		r.Header.Set("Origin", allowedOrigin)
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if uid != "" {
			r.Header.Set("Authorization", "Bearer "+token(uid))
		}
		return r
	}

	// 1. ExpireOrder: GET (405), bad JSON (400), ExpireOrder valid (200), ExpireOrder error (500/400).
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingExpireOrder, nil))
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	badExp := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingExpireOrder, httpBody("{bad"))
	badExp.Header.Set("Content-Type", "application/json")
	badExp.Header.Set("X-Qnastage-Task-Secret", "task-secret")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badExp)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Reserve a fresh order on a second space to test ExpireOrder 200 OK (and 404 on missing).
	owners[uidModerator+"/personal2"] = true
	resOrder, resErr := fmSvc.StartCheckout(t.Context(), founding4qnastage.StartCheckoutRequest{
		PayerUID: uidModerator, SpaceID: "personal2", PayingSpaceID: "personal2",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "backer",
		BillingCountry: "IE", SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, resErr)

	nowTime = resOrder.Order.ExpiresAt.Add(time.Second)
	goodExp := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingExpireOrder, httpBody(`{"spaceId":"personal2","orderId":"`+resOrder.Order.OrderID+`"}`))
	goodExp.Header.Set("Content-Type", "application/json")
	goodExp.Header.Set("X-Qnastage-Task-Secret", "task-secret")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, goodExp)
	require.Equal(t, http.StatusOK, rec.Code)

	missExp := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingExpireOrder, httpBody(`{"spaceId":"personal1","orderId":"missing"}`))
	missExp.Header.Set("Content-Type", "application/json")
	missExp.Header.Set("X-Qnastage-Task-Secret", "task-secret")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, missExp)
	require.Equal(t, http.StatusNotFound, rec.Code)

	errExp := httptest.NewRequest(http.MethodPost, RoutePrefix+PathFoundingExpireOrder, httpBody(`{"spaceId":"personal1","orderId":""}`))
	errExp.Header.Set("Content-Type", "application/json")
	errExp.Header.Set("X-Qnastage-Task-Secret", "task-secret")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, errExp)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 2. adminFounding guards: foreign origin, wrong method, non-admin, unauth, dbOrNil fail, empty campaignId.
	badOrig := reqWith(http.MethodGet, PathAdminFounding, "", uidOwner)
	badOrig.Header.Set("Origin", "https://evil.invalid")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badOrig)
	require.Equal(t, http.StatusForbidden, rec.Code)

	wrongMeth := reqWith(http.MethodPost, PathAdminFounding, "{}", uidOwner)
	wrongMeth.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, wrongMeth)
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathAdminFounding, "", uidOwner))
	require.Equal(t, http.StatusForbidden, rec.Code)

	unauthAdm := reqWith(http.MethodGet, PathAdminFounding, "", "")
	unauthAdm.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, unauthAdm)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	admGet := func() *http.Request {
		r := reqWith(http.MethodGet, PathAdminFounding, "", uidHost)
		r.Header.Set("X-Admin-Allow", "1")
		return r
	}
	failOpenDB = true
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admGet())
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	// Public status & directory DB open failure.
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingStatus, nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingDirectory, nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe, "", uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	admRel := func() *http.Request {
		r := reqWith(http.MethodPost, PathAdminFoundingRelease, `{"tier":"backer","additionalPlaces":1}`, uidHost)
		r.Header.Set("X-Admin-Allow", "1")
		return r
	}
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admRel())
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	admSt := func(status string) *http.Request {
		r := reqWith(http.MethodPost, PathAdminFoundingSetStatus, `{"status":"`+status+`"}`, uidHost)
		r.Header.Set("X-Admin-Allow", "1")
		return r
	}
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admSt("paused"))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	failOpenDB = false

	// Successful GET admin/founding, Release (bad JSON, default campaignID), SetStatus (bad JSON, invalid status, valid).
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admGet())
	require.Equal(t, http.StatusOK, rec.Code)

	badAdmRel := reqWith(http.MethodPost, PathAdminFoundingRelease, "{bad", uidHost)
	badAdmRel.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badAdmRel)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admRel())
	require.Equal(t, http.StatusOK, rec.Code)

	badAdmSt := reqWith(http.MethodPost, PathAdminFoundingSetStatus, "{bad", uidHost)
	badAdmSt.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badAdmSt)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admSt("bogus"))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admSt("paused"))
	require.Equal(t, http.StatusOK, rec.Code)
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, admSt("active"))
	require.Equal(t, http.StatusOK, rec.Code)

	// Admin OOB propose bad JSON & OOB approve (FoundingRunner == nil, bad JSON, runner error, live mode).
	badOOBProp := reqWith(http.MethodPost, PathAdminFoundingOOBPropose, "{bad", uidHost)
	badOOBProp.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badOOBProp)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	badOOBApp := reqWith(http.MethodPost, PathAdminFoundingOOBApprove, "{bad", uidHost)
	badOOBApp.Header.Set("X-Admin-Allow", "1")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, badOOBApp)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	liveOOBApp := func() *http.Request {
		r := reqWith(http.MethodPost, PathAdminFoundingOOBApprove, `{"entitleSpaceId":"biz1","paymentIntentId":"pi_1","proposalId":"p1","requestId":"r1"}`, uidHost)
		r.Header.Set("X-Admin-Allow", "1")
		return r
	}
	runner.err = errors.New("runner failed")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, liveOOBApp())
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "live", runner.got.Refs["mode"])
	runner.err = nil

	noRunnerOpts := opts
	noRunnerOpts.FoundingRunner = nil
	apiNoRunner := New(dbProvider, noRunnerOpts)
	rec = httptest.NewRecorder()
	apiNoRunner.ServeHTTP(rec, liveOOBApp())
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	// Public status & directory DB open failure (calling handlers directly covers inner dbOrNil guard).
	failOpenDB = true
	rec = httptest.NewRecorder()
	api.foundingStatus(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingStatus, nil), nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	rec = httptest.NewRecorder()
	api.foundingDirectory(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingDirectory, nil), nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	rec = httptest.NewRecorder()
	api.foundingMe(rec, reqWith(http.MethodGet, PathFoundingMe, "", uidOwner), nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	failOpenDB = false

	// 3. Public status & directory read errors + non-empty summary error.
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingStatus+"?campaignId=missing-c", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)

	wrapDB.queryErr = errors.New("query fail")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RoutePrefix+PathFoundingDirectory, nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	wrapDB.queryErr = nil

	// 4. foundingMe unauthenticated, invalid requested space, SpaceRoles error, non-owner, DB tx/get errors, PayingSpaceID == "".
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe, "", ""))
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe+"?space=bad/id", "", uidOwner))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	roles.err = errors.New("roles down")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe+"?space=personal1", "", uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	roles.err = nil

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe+"?space=personal1", "", uidModerator))
	require.Equal(t, http.StatusForbidden, rec.Code)

	wrapDB.txErr = errors.New("tx get fail")
	wrapDB.getAt = 1
	wrapDB.gets = 0
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe, "", uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	wrapDB.getAt = 2
	wrapDB.gets = 0
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe+"?space=personal1", "", uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	wrapDB.txErr = nil

	// Seed a space with PayingSpaceID == "" to exercise lookupSpace fallback in foundingMe.
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("personal1"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "m1", CampaignID: "founding-v1", Tier: "backer", Currency: "EUR",
				PayerUID: uidOwner, ActivatedAt: now(),
			},
		}))
	}))
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodGet, PathFoundingMe+"?space=personal1", "", uidOwner))
	require.Equal(t, http.StatusOK, rec.Code)
	var meAns foundingMeAnswer
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meAns))
	require.NotNil(t, meAns.Membership)

	// 5. checkout / transfer / optIn unauthenticated, bad JSON, service error branches.
	for _, path := range []string{PathFoundingCheckout, PathFoundingTransfer, PathFoundingDirectoryOptIn, PathFoundingRefund} {
		rec = httptest.NewRecorder()
		api.ServeHTTP(rec, reqWith(http.MethodPost, path, `{}`, ""))
		require.Equal(t, http.StatusUnauthorized, rec.Code)

		rec = httptest.NewRecorder()
		api.ServeHTTP(rec, reqWith(http.MethodPost, path, "{bad", uidOwner))
		require.Equal(t, http.StatusBadRequest, rec.Code)
	}

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingCheckout, `{"spaceId":"personal1","tier":"invalid"}`, uidOwner))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingTransfer, `{"fromSpaceId":"personal1","toSpaceId":"personal1"}`, uidOwner))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingDirectoryOptIn, `{"spaceId":"missing","optIn":true,"displayName":"X"}`, uidOwner))
	require.Equal(t, http.StatusForbidden, rec.Code)

	// 6. foundingRefund error branches: runner nil, bad IDs, invalid entitleSpaceId, SpaceRoles err, empty currency default EUR, RunAction err, and success.
	rec = httptest.NewRecorder()
	apiNoRunner.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"personal1","requestId":"r1"}`, uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"bad/id","requestId":"r1"}`, uidOwner))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"personal1","entitleSpaceId":"bad/id","requestId":"r1"}`, uidOwner))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	roles.err = errors.New("roles down")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"personal1","requestId":"r1"}`, uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	roles.err = nil

	runner.err = errors.New("cashout error")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"personal1","entitleSpaceId":"biz1","amountMinor":100,"foundingConsent":true,"requestId":"r2"}`, uidOwner))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	runner.err = nil

	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, reqWith(http.MethodPost, PathFoundingRefund, `{"payingSpaceId":"personal1","entitleSpaceId":"biz1","amountMinor":100,"foundingConsent":true,"requestId":"r3"}`, uidOwner))
	require.Equal(t, http.StatusOK, rec.Code)
}
