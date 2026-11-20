package admin4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFreeShows struct {
	created            []dbo4invitus.FreeShowsTarget
	units              []int
	list               []facade4invitus.InviteEntry
	revoked            []string
	createErr, listErr error
	revokeErr          error
}

func (f *fakeFreeShows) CreateFreeShows(_ context.Context, _, admin string, target dbo4invitus.FreeShowsTarget, units int, band string, _ func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	if f.createErr != nil {
		return facade4invitus.InviteEntry{}, f.createErr
	}
	f.created, f.units = append(f.created, target), append(f.units, units)
	return facade4invitus.NewInviteEntryWithDbo("FREECODE22", &dbo4invitus.InviteDbo{
		TargetType: dbo4invitus.TargetTypeAskStageFreeShows, TargetIDs: []string{admin, target.String()}, FromUserID: admin,
		Status: dbo4invitus.InviteStatusPending, GrantUnits: units, GrantBand: band, CreatedAt: t0, Expires: t0.Add(time.Hour),
	}), nil
}

func (f *fakeFreeShows) AdminListFreeShows(context.Context, string, int) ([]facade4invitus.InviteEntry, error) {
	return f.list, f.listErr
}

func (f *fakeFreeShows) AdminRevokeFreeShows(_ context.Context, _, id string) error {
	f.revoked = append(f.revoked, id)
	return f.revokeErr
}

func noRemote() dbmodels.RemoteClientInfo { return dbmodels.RemoteClientInfo{} }

func TestCreateFreeShows(t *testing.T) {
	w := newWorld(t)
	fs := &fakeFreeShows{}
	_, err := w.svc.CreateFreeShows(w.ctx, "u-admin", CreateFreeShowsRequest{Email: "a@b.c", Band: "0"}, noRemote)
	assert.ErrorIs(t, err, ErrUnavailable)
	w.svc.cfg.FreeShows = fs

	code, err := w.svc.CreateFreeShows(w.ctx, "u-admin", CreateFreeShowsRequest{Email: " Ann@Example.com ", Band: "2"}, noRemote)
	require.NoError(t, err)
	assert.Equal(t, FreeShowsCode{ID: "FREECODE22", TargetKind: "email", Target: "ann@example.com", Units: 1, Band: "2", Status: "pending",
		CreatedAt: t0, Expires: t0.Add(time.Hour)}, code, "units default to 1")
	code, err = w.svc.CreateFreeShows(w.ctx, "u-admin", CreateFreeShowsRequest{Platform: "twitch", ChannelID: " 4455 ", Units: 5, Band: "5"}, noRemote)
	require.NoError(t, err)
	assert.Equal(t, "twitch", code.TargetKind)
	assert.Equal(t, "4455", code.Target)
	assert.Equal(t, []int{1, 5}, fs.units)

	for _, bad := range []CreateFreeShowsRequest{
		{Band: "0"}, // no target
		{Email: "a@b.c", Platform: "youtube", ChannelID: "UC", Band: "0"}, // both
		{Platform: "kick", ChannelID: "x", Band: "0"},
		{Email: "a@b.c", Platform: "youtube", Band: "0"}, // a platform with an email
		{Email: "nope", Band: "0"},
		{Email: "a@b.c", Units: 6, Band: "0"},
		{Email: "a@b.c", Band: "6"},
		{Platform: "youtube", ChannelID: "UC bad", Band: "0"},
	} {
		_, err = w.svc.CreateFreeShows(w.ctx, "u-admin", bad, noRemote)
		assert.ErrorIs(t, err, ErrBadRequest, "%+v", bad)
	}
	fs.createErr = errBoom
	_, err = w.svc.CreateFreeShows(w.ctx, "u-admin", CreateFreeShowsRequest{Email: "a@b.c", Band: "0"}, noRemote)
	assert.ErrorIs(t, err, errBoom)
}

func TestListAndRevokeFreeShows(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.ListFreeShows(w.ctx)
	assert.ErrorIs(t, err, ErrUnavailable)
	assert.ErrorIs(t, w.svc.RevokeFreeShows(w.ctx, "X"), ErrUnavailable)
	claimed := t0.Add(-time.Minute)
	fs := &fakeFreeShows{list: []facade4invitus.InviteEntry{
		facade4invitus.NewInviteEntryWithDbo("CLAIMEDBOB", &dbo4invitus.InviteDbo{TargetIDs: []string{"u-admin", "youtube:UCbob"}, GrantUnits: 2, GrantBand: "1",
			Status: dbo4invitus.InviteStatusAccepted, AcceptedByUserIDs: []string{"u-bob"}, Claimed: claimed, Expires: t0.Add(time.Hour)}),
		facade4invitus.NewInviteEntryWithDbo("EXPIREDANN", &dbo4invitus.InviteDbo{TargetIDs: []string{"u-admin", "email:ann@example.com"},
			Status: dbo4invitus.InviteStatusPending, Expires: t0}),
		facade4invitus.NewInviteEntryWithDbo("BROKENROWS", &dbo4invitus.InviteDbo{TargetIDs: []string{"u-admin"}, Status: dbo4invitus.InviteStatusRevoked, Expires: t0}),
	}}
	w.svc.cfg.FreeShows = fs
	codes, err := w.svc.ListFreeShows(w.ctx)
	require.NoError(t, err)
	require.Len(t, codes, 3)
	assert.Equal(t, "accepted", codes[0].Status)
	assert.Equal(t, "bob@example.com", codes[0].ClaimEmail)
	assert.Equal(t, &claimed, codes[0].ClaimedAt)
	assert.Equal(t, "expired", codes[1].Status, "a pending code past its expiry")
	assert.Equal(t, "revoked", codes[2].Status)
	assert.Empty(t, codes[2].TargetKind)

	w.u.err = errBoom
	_, err = w.svc.ListFreeShows(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	w.u.err = nil
	fs.listErr = errBoom
	_, err = w.svc.ListFreeShows(w.ctx)
	assert.ErrorIs(t, err, errBoom)

	assert.ErrorIs(t, w.svc.RevokeFreeShows(w.ctx, ""), ErrBadRequest)
	require.NoError(t, w.svc.RevokeFreeShows(w.ctx, "CLAIMEDBOB"))
	assert.Equal(t, []string{"CLAIMEDBOB"}, fs.revoked)
}
