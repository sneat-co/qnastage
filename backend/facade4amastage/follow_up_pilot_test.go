package facade4amastage

import (
	"testing"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/stretchr/testify/require"
)

func TestFollowUpPilotConfigurationOwnsItsInventory(t *testing.T) {
	shows := []dal4amastage.ShowRef{testShow}
	var o Options
	o.SetFollowUpPilotShows(shows)
	shows[0] = dal4amastage.ShowRef{}
	f := NewFacade(nil, o)
	require.True(t, f.allowsNewFollowUpPlacement(testShow))
	o.SetFollowUpPilotShows(nil)
	require.False(t, NewFacade(nil, o).allowsNewFollowUpPlacement(testShow))
	require.True(t, NewFacade(nil, Options{}).allowsNewFollowUpPlacement(testShow))
}

func TestPilotInventoryLimitsOnlyNewPrivatePlacements(t *testing.T) {
	x := newTransferFixture(t)
	x.f.limitFollowUpPlacements = true
	other := dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "another"}
	x.f.followUpRecoveryShows = []dal4amastage.ShowRef{other}
	status, err := x.f.FollowUpStatusByCode(t.Context(), hostUser, x.req.Code)
	require.NoError(t, err)
	require.False(t, status.CanTransfer)
	before := append([]string(nil), x.turns.onAir...)
	_, err = x.transfer(hostUser)
	require.ErrorIs(t, err, ErrRoomUnavailable)
	require.Equal(t, before, x.turns.onAir)
	require.Empty(t, x.person(viewer1.UserID).FollowUpRoomID)

	x.f.followUpRecoveryShows = []dal4amastage.ShowRef{testShow}
	destination, err := x.transfer(hostUser)
	require.NoError(t, err)
	x.f.followUpRecoveryShows = []dal4amastage.ShowRef{}
	replay, err := x.transfer(hostUser)
	require.NoError(t, err)
	require.Equal(t, destination, replay)
	x.req.RequestID = "another-transfer-request-02"
	_, err = x.transfer(hostUser)
	require.ErrorIs(t, err, ErrRoomUnavailable)
}

func TestUnlistedRoomRetainsOriginalVisitAndDeparture(t *testing.T) {
	x := newPrivateMediaEnv(t)
	x.f.limitFollowUpPlacements = true
	x.f.followUpRecoveryShows = []dal4amastage.ShowRef{}
	require.False(t, x.status(modUser).CanFollowUp)
	_, err := x.enter(modUser, 0, privateDevice)
	require.ErrorIs(t, err, ErrRoomUnavailable)
	require.Nil(t, x.status(modUser).Invitation)
	require.NotNil(t, x.status(viewer1).Invitation)
	_, err = x.enter(viewer1, 1, privateDevice)
	require.NoError(t, err)
	require.NoError(t, x.leave(viewer1, 1))
	require.Empty(t, x.person(viewer1.UserID).FollowUpRoomID)
}
