package api4qnastage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const uidPlatformAdmin = "u-platform-admin"

// adminCheck is a host check: the admin's token passes, no token is a
// sign-in refusal, uidOwner is a non-admin, any other token fails the check.
func adminCheck(r *http.Request) error {
	switch r.Header.Get("Authorization") {
	case "Bearer " + token(uidPlatformAdmin):
		return nil
	case "":
		return f.ErrUnauthenticated
	case "Bearer " + token(uidOwner):
		return f.ErrNotPlatformAdmin
	}
	return errors.New("the check itself failed")
}

type adminDiscounts struct{ revokeErr error }

func (adminDiscounts) AdminListDiscounts(context.Context, string, int) ([]facade4invitus.InviteEntry, error) {
	return nil, nil
}
func (adminDiscounts) AdminCodeClaims(context.Context, string, int) ([]dbo4invitus.CodeClaim, error) {
	return nil, nil
}
func (d adminDiscounts) AdminRevokeDiscount(context.Context, string, string) (facade4invitus.InviteEntry, error) {
	return facade4invitus.InviteEntry{}, d.revokeErr
}
func (adminDiscounts) AdminUserDiscount(context.Context, string, string) (referral4invitus.Record, error) {
	return referral4invitus.Record{}, nil
}

type adminUsers struct{}

func (adminUsers) ReadUsers(context.Context, []string) (map[string]admin4qnastage.UserFacts, error) {
	return map[string]admin4qnastage.UserFacts{}, nil
}
func (adminUsers) FindUserByEmail(context.Context, string) (string, bool, error) {
	return "", false, nil
}

type adminChannels struct{}

func (adminChannels) ReadChannels(context.Context, []admin4qnastage.ChannelRef) (map[admin4qnastage.ChannelRef]admin4qnastage.ChannelFacts, error) {
	return nil, nil
}

func TestAdminRoutes(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 3)
	require.Equal(t, 404, e.do(http.MethodGet, PathAdminSwitches, uidPlatformAdmin, "").Code, "off without the host's check")

	o.PlatformAdmin = adminCheck
	o.Admin = admin4qnastage.Config{Users: adminUsers{}, Channels: adminChannels{}, Discounts: adminDiscounts{},
		Switches: admin4qnastage.Switches{LivePayments: true, PackMode: "live"}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)

	every := []string{PathAdminCreators, PathAdminPurchases, PathAdminDiscounts, PathAdminProblems, PathAdminSwitches,
		PathAdminLookup + "?email=bob@example.com", PathAdminLookup + "?platform=youtube&channelID=UCbob"}
	for _, path := range every {
		assert.Equal(t, 401, e.do(http.MethodGet, path, "", "").Code, path)
		w := e.do(http.MethodGet, path, uidOwner, "")
		assert.Equal(t, 403, w.Code, path)
		assert.Contains(t, w.Body.String(), "admin_only")
		assert.Equal(t, 403, e.do(http.MethodGet, path, "u-other", "").Code, "a failing check refuses: "+path)
		w = e.must(http.MethodGet, path, uidPlatformAdmin, "")
		assert.Contains(t, w.Header().Get("Cache-Control"), "no-store", path)
	}
	assert.Equal(t, 403, e.do(http.MethodPost, PathAdminDisableDiscount, uidOwner, `{"id":"ASK7QX2P"}`).Code)

	sw := e.must(http.MethodGet, PathAdminSwitches, uidPlatformAdmin, "")
	assert.Contains(t, sw.Body.String(), `"livePayments":true`)
	assert.Contains(t, sw.Body.String(), `"packMode":"live"`)
	assert.Equal(t, 400, e.do(http.MethodGet, PathAdminLookup+"?platform=youtube", uidPlatformAdmin, "").Code)
	assert.Equal(t, 400, e.do(http.MethodGet, PathAdminLookup+"?email=nope", uidPlatformAdmin, "").Code)

	disabled := e.must(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `{"id":"ASK7QX2P"}`)
	require.JSONEq(t, `{"id":"ASK7QX2P","revoked":true}`, disabled.Body.String())
	assert.Contains(t, disabled.Header().Get("Cache-Control"), "no-store")
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `{"id":""}`).Code)
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `not json`).Code)

	o.Admin.Discounts = adminDiscounts{revokeErr: discount4invitus.ErrDiscountInUse}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 409, e.do(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `{"id":"V7K2QX9MPA"}`).Code)
	for _, err := range []error{discount4invitus.ErrDiscountNotFound, discount4invitus.ErrWrongTargetType} {
		o.Admin.Discounts = adminDiscounts{revokeErr: err}
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		assert.Equal(t, 404, e.do(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `{"id":"ZZZZZZZZ"}`).Code)
	}

	// A section whose port the host did not bind.
	o.Admin = admin4qnastage.Config{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	w := e.do(http.MethodGet, PathAdminDiscounts, uidPlatformAdmin, "")
	assert.Equal(t, 503, w.Code)
	assert.Contains(t, w.Body.String(), "admin_unavailable")

	// The only write: the same refusals, and no-store.
	assert.Equal(t, 401, e.do(http.MethodPost, PathAdminDisableDiscount, "", `{"id":"ASK7QX2P"}`).Code)
	assert.Equal(t, 403, e.do(http.MethodPost, PathAdminDisableDiscount, "u-other", `{"id":"ASK7QX2P"}`).Code)
	assert.Equal(t, 405, e.do(http.MethodGet, PathAdminDisableDiscount, uidPlatformAdmin, "").Code)
	assert.Equal(t, 405, e.do(http.MethodPost, PathAdminSwitches, uidPlatformAdmin, `{}`).Code)

	// A refused origin is refused before the check.
	r := httptest.NewRequest(http.MethodGet, RoutePrefix+PathAdminSwitches, nil)
	r.Header.Set("Origin", "https://evil.example")
	r.Header.Set("Authorization", "Bearer "+token(uidPlatformAdmin))
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	assert.Equal(t, 403, w.Code)

	// No database: refused for the admin, never reached for anyone else.
	for _, db := range []DBProvider{
		nil,
		func(context.Context) (dal.DB, error) { return nil, nil },
		func(context.Context) (dal.DB, error) { return nil, errors.New("down") },
	} {
		e.api = New(db, o)
		assert.Equal(t, 503, e.do(http.MethodGet, PathAdminSwitches, uidPlatformAdmin, "").Code)
		assert.Equal(t, 403, e.do(http.MethodGet, PathAdminSwitches, uidOwner, "").Code)
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	require.NoError(t, e.api.Shutdown(context.Background()))
	assert.Equal(t, 503, e.do(http.MethodGet, PathAdminSwitches, uidPlatformAdmin, "").Code)

	o.PlatformAdmin = nil
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 404, e.do(http.MethodPost, PathAdminDisableDiscount, uidPlatformAdmin, `{"id":"ASK7QX2P"}`).Code, "unmounted")
}

type (
	adminRoom      struct{ f.ShowRoom }
	adminStreamer  struct{ f.ShowStreamer }
	adminCommerce  struct{ s.Commerce }
	adminFirstDisc struct{ f.FirstDiscounts }
)

func TestAdminConfigDerivesSwitches(t *testing.T) {
	a := New(nil, f.Options{})
	assert.Equal(t, admin4qnastage.Switches{}, a.adminConfig().Switches, "nothing composed")

	o := f.Options{
		ShowRoom: adminRoom{}, Streamer: adminStreamer{}, ShowPurchases: adminCommerce{},
		SingleShowCheckout: &f.SingleShowCheckoutConfig{}, FirstDiscounts: adminFirstDisc{}, ChannelDiscounts: noChannels{},
		UnpaidVideoSpaces: []coretypes.SpaceID{"spfounder"},
		Admin:             admin4qnastage.Config{Switches: admin4qnastage.Switches{LivePayments: true}},
	}
	o.PurchaseAdmission.Stopped = true
	sw := New(nil, o).adminConfig().Switches
	assert.Equal(t, admin4qnastage.Switches{
		LiveVideo: true, LiveVideoAllSpaces: true, UnpaidVideoSpaceIDs: []string{"spfounder"}, LivePayments: true,
		PackMode: "live", SingleShowMode: "test", CheckoutAdmissionStopped: true, Discounts: true,
	}, sw)

	o.VideoSpaces = &f.VideoSpacePolicy{IDs: []coretypes.SpaceID{"spbob"}}
	o.Admin.Switches = admin4qnastage.Switches{SingleShowMode: "live"}
	sw = New(nil, o).adminConfig().Switches
	assert.False(t, sw.LiveVideoAllSpaces)
	assert.Equal(t, []string{"spbob"}, sw.LiveVideoSpaceIDs)
	assert.Equal(t, "test", sw.PackMode)
	assert.Equal(t, "live", sw.SingleShowMode, "a host-set mode is kept")
}

type adminFreeShows struct{ createErr error }

func (a adminFreeShows) CreateFreeShows(_ context.Context, _, admin string, target dbo4invitus.FreeShowsTarget, units int, band string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	_ = remote()
	return facade4invitus.NewInviteEntryWithDbo("FREECODE22", &dbo4invitus.InviteDbo{TargetIDs: []string{admin, target.String()},
		Status: dbo4invitus.InviteStatusPending, GrantUnits: units, GrantBand: band}), a.createErr
}
func (adminFreeShows) AdminListFreeShows(context.Context, string, int) ([]facade4invitus.InviteEntry, error) {
	return nil, nil
}
func (adminFreeShows) AdminRevokeFreeShows(_ context.Context, _, id string) error {
	if id == "CLAIMEDXXX" {
		return discount4invitus.ErrFreeShowsClaimed
	}
	return nil
}

type claimFreeShows struct{ f.FreeShows }

// failingRecorder is a bound first-purchase recorder the route test never reaches.
type failingRecorder struct{ f.FirstPurchaseRecorder }

func TestAdminFreeShowsRoutes(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 3)
	o.PlatformAdmin = adminCheck
	o.Admin = admin4qnastage.Config{Users: adminUsers{}, FreeShows: adminFreeShows{}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 503, e.do(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `{"email":"a@b.c","units":1,"band":"0"}`).Code,
		"no purchase reservation: a grant could fund no show, so no code is created")
	assert.Equal(t, 503, e.do(http.MethodGet, PathAdminFreeShows, uidPlatformAdmin, "").Code)
	assert.Equal(t, 503, e.do(http.MethodPost, PathAdminRevokeFreeShows, uidPlatformAdmin, `{"id":"FREECODE22"}`).Code)
	o.PurchasedShows = contractBookings{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 503, e.do(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `{"email":"a@b.c","units":1,"band":"0"}`).Code,
		"no redemption audience: PublishShow could not redeem a grant")
	o.RedemptionAudience = testRedemption(e.clock.now, false)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 503, e.do(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `{"email":"a@b.c","units":1,"band":"0"}`).Code,
		"no first-purchase recorder: no claim could succeed")
	o.FirstPurchases = failingRecorder{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)

	assert.Equal(t, 403, e.do(http.MethodPost, PathAdminCreateFreeShows, uidOwner, `{"email":"a@b.c","band":"0"}`).Code)
	created := e.must(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `{"email":"Ann@Example.com","units":3,"band":"2"}`)
	assert.Contains(t, created.Body.String(), `"id":"FREECODE22"`)
	assert.Contains(t, created.Body.String(), `"target":"ann@example.com"`)
	assert.Contains(t, created.Body.String(), `"units":3`)
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `not json`).Code)
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminCreateFreeShows, uidPlatformAdmin, `{"band":"0"}`).Code)
	assert.Equal(t, "[]", strings.TrimSpace(e.must(http.MethodGet, PathAdminFreeShows, uidPlatformAdmin, "").Body.String()))
	require.JSONEq(t, `{"id":"FREECODE22","revoked":true}`, e.must(http.MethodPost, PathAdminRevokeFreeShows, uidPlatformAdmin, `{"id":"FREECODE22"}`).Body.String())
	assert.Equal(t, 409, e.do(http.MethodPost, PathAdminRevokeFreeShows, uidPlatformAdmin, `{"id":"CLAIMEDXXX"}`).Code)
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminRevokeFreeShows, uidPlatformAdmin, `{"id":""}`).Code)
	assert.Equal(t, 400, e.do(http.MethodPost, PathAdminRevokeFreeShows, uidPlatformAdmin, `[]`).Code)

	// The creator's ID comes from a verified sign-in: a check that passes a
	// request without one still gets 401 here.
	o.PlatformAdmin = func(*http.Request) error { return nil }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 401, e.do(http.MethodPost, PathAdminCreateFreeShows, "", `{"email":"a@b.c","band":"0"}`).Code)
}

func TestClaimFreeShowsRoute(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 3)
	require.Equal(t, 404, e.do(http.MethodPost, PathClaimFreeShows, uidOwner, `{}`).Code, "off without the free-show port")
	o.FreeShows = claimFreeShows{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	require.Equal(t, 404, e.do(http.MethodPost, PathClaimFreeShows, uidOwner, `{}`).Code, "off without the purchase reservation")
	o.PurchasedShows, o.RedemptionAudience = contractBookings{}, testRedemption(e.clock.now, false)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	require.Equal(t, 404, e.do(http.MethodPost, PathClaimFreeShows, uidOwner, `{}`).Code, "off without a first-purchase recorder")
	o.FirstPurchases = failingRecorder{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	assert.Equal(t, 401, e.do(http.MethodPost, PathClaimFreeShows, "", `{"code":"FREECODE22","spaceID":"s1"}`).Code)
	// The claim reaches the facade: the free-show port (an empty fake) answers.
	w := e.do(http.MethodPost, PathClaimFreeShows, uidOwner, `{"code":"FREECODE22","spaceID":"s1"}`)
	assert.NotEqual(t, 404, w.Code)
	for err, status := range map[error]int{
		f.ErrFreeShowsNotYours: 403, f.ErrFreeShowsEmailUnverified: 403, f.ErrFreeShowsChannelNotLinked: 409, f.ErrFreeShowsDiscountHeld: 409, discount4invitus.ErrFreeShowsNotFound: 404,
		discount4invitus.ErrFreeShowsClaimed: 409, discount4invitus.ErrFreeShowsClosed: 410, discount4invitus.ErrBadFreeShows: 400,
	} {
		assert.Equal(t, status, classify(err).Status, err.Error())
	}
}
