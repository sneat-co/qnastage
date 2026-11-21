package api4askstage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/admin4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

// adminScenario records the admin page's routes (askstage/admin/<name>,
// goldens admin_<name>) and the free-show claim (claim_free_shows), so the
// TS client's route names have their goldens (api-errors.spec.ts).
func adminScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 3)
	o.PlatformAdmin = adminCheck
	o.Admin = admin4askstage.Config{Users: adminUsers{}, Channels: adminChannels{}, Discounts: adminDiscounts{},
		FreeShows: adminFreeShows{}, Switches: admin4askstage.Switches{LivePayments: true, PackMode: "live"}}
	o.PurchasedShows, o.RedemptionAudience, o.FirstPurchases = contractBookings{}, testRedemption(e.clock.now, false), failingRecorder{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	get := func(path string) *httptest.ResponseRecorder {
		return e.must(http.MethodGet, path, uidPlatformAdmin, "")
	}
	post := func(path, body string) *httptest.ResponseRecorder {
		return e.must(http.MethodPost, path, uidPlatformAdmin, body)
	}
	return []recorded{
		{"admin_switches", get(PathAdminSwitches)},
		{"admin_creators", get(PathAdminCreators)},
		{"admin_purchases", get(PathAdminPurchases)},
		{"admin_discounts", get(PathAdminDiscounts)},
		{"admin_problems", get(PathAdminProblems)},
		{"admin_lookup", get(PathAdminLookup + "?email=ann%40example.com")},
		{"admin_free_shows", get(PathAdminFreeShows)},
		{"admin_disable_discount", post(PathAdminDisableDiscount, `{"id":"ASK7QX2P"}`)},
		{"admin_create_free_shows", post(PathAdminCreateFreeShows, `{"email":"ann@example.com","units":2,"band":"1"}`)},
		{"admin_revoke_free_shows", post(PathAdminRevokeFreeShows, `{"id":"FREECODE22"}`)},
		{"claim_free_shows", claimScenario(t)},
	}
}

// claimScenario claims a seeded email code (a fixed ID, so the golden is
// stable) with the real Invitus service as the free-show and first-purchase
// ports.
func claimScenario(t *testing.T) *httptest.ResponseRecorder {
	e := newEnv(t)
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: make([]byte, 32), Now: e.clock.now})
	require.NoError(t, err)
	o := options(e.clock, 3)
	o.FreeShows, o.FirstPurchases, o.PurchasedShows, o.RedemptionAudience = svc, svc, contractBookings{}, testRedemption(e.clock.now, false)
	o.ClaimantEmail = func(context.Context, string) (f.FreeShowsClaimant, error) {
		return f.FreeShowsClaimant{Email: "ann@example.com", EmailVerified: true}, nil
	}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	now := e.clock.now()
	code := facade4invitus.NewMassInviteEntryWithDbo("FREECODE22", &dbo4invitus.InviteDbo{
		InviteBase: dbo4invitus.InviteBase{Type: dbo4invitus.InviteTypeMass, Channel: "link",
			From: dbo4invitus.InviteFrom{InviteContact: dbo4invitus.InviteContact{UserID: "u-admin"}}},
		FromUserID: "u-admin", Status: dbo4invitus.InviteStatusPending,
		TargetType: dbo4invitus.TargetTypeAskStageFreeShows, TargetIDs: []string{"u-admin", "email:ann@example.com"},
		Limit: 1, Expires: now.Add(discount4invitus.FreeShowsLife), GrantUnits: 2, GrantBand: "1", CreatedAt: now,
		Created: dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "askstage", RemoteAddr: "server"}},
	})
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, code.Record)
	}))
	return e.must(http.MethodPost, PathClaimFreeShows, uidOwner, `{"code":"FREECODE22","spaceID":"`+string(spaceID)+`"}`)
}
