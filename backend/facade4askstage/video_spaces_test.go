package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

// The three kill-switch policies a test runs each video step under, with
// whether the test Space is inside. nil (unset) is the rest of the suite.
func videoSpacePolicies(inside coretypes.SpaceID) []struct {
	name    string
	policy  *VideoSpacePolicy
	allowed bool
} {
	return []struct {
		name    string
		policy  *VideoSpacePolicy
		allowed bool
	}{
		{"all", &VideoSpacePolicy{All: true}, true},
		{"listed", &VideoSpacePolicy{IDs: []coretypes.SpaceID{"elsewhere", inside}}, true},
		{"outside", &VideoSpacePolicy{IDs: []coretypes.SpaceID{"elsewhere"}}, false},
		{"empty", &VideoSpacePolicy{}, false},
	}
}

func TestVideoSpacePolicyCloneAndUnset(t *testing.T) {
	var nilPolicy *VideoSpacePolicy
	require.Nil(t, nilPolicy.clone())
	ids := []coretypes.SpaceID{"a"}
	f := newFacade(newEnv(t).db, Options{VideoSpaces: &VideoSpacePolicy{IDs: ids}})
	ids[0] = "b" // a caller's later change does not leak in
	require.True(t, f.videoSpace("a"))
	require.False(t, f.videoSpace("b"))
	require.True(t, newFacade(newEnv(t).db, Options{}).videoSpace("any"), "unset: every Space as before")
}

// 3. Publish: a free demo publishes only inside the policy.
func TestVideoSpacesPublish(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			v := newPlannedDemo(t)
			require.Equal(t, testShow.SpaceID, v.show.SpaceID)
			v.f.videoSpaces = c.policy
			_, err := v.f.PublishShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
			if c.allowed {
				require.NoError(t, err)
				require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State)
			} else {
				require.ErrorIs(t, err, ErrVideoNotAvailable)
				require.Equal(t, dbo4askstage.ShowStatePlanning, v.stored().State)
			}
		})
	}
}

// 2. The demo room's opening (and EnterRoomByCode around it).
func TestVideoSpacesOpenDemoRoom(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			v := newDemoEnv(t)
			v.f.videoSpaces = c.policy
			err := v.enterRoom(fullOrganiser)
			if c.allowed {
				require.NoError(t, err)
				require.NotEmpty(t, v.stored().DemoClaimID)
			} else {
				require.ErrorIs(t, err, ErrVideoNotAvailable)
				require.Empty(t, v.stored().DemoClaimID, "a refusal wrote nothing")
			}
		})
	}
}

// All keeps the free demo's caps: the account limit still refuses.
func TestVideoSpacesAllKeepsDemoCaps(t *testing.T) {
	v := newDemoEnv(t)
	v.f.videoSpaces = &VideoSpacePolicy{All: true}
	v.clock.t = friStart.Add(-5 * time.Minute)
	seedClaim(t, v.db, organiser.UserID, v.clock.t.Add(-time.Hour), false)
	require.ErrorIs(t, v.enterRoom(fullOrganiser), ErrDemoAccountUsed)

	p := newDemoEnv(t)
	p.f.videoSpaces = &VideoSpacePolicy{All: true}
	p.clock.t = friStart.Add(-5 * time.Minute)
	for i := range DemoFreePool {
		seedClaim(t, p.db, fmt.Sprintf("other%d", i), p.clock.t.Add(-time.Duration(i+1)*time.Minute), false)
	}
	require.ErrorIs(t, p.enterRoom(fullOrganiser), ErrDemoPoolFull)
}

// 1. The purchase gate: go-live of an opened free demo, and a charged show.
func TestVideoSpacesPurchaseGate(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			v := newDemoEnv(t)
			v.openDemo(t) // opened before the switch
			v.f.videoSpaces = c.policy
			p, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			if c.allowed {
				require.NoError(t, err)
				require.Equal(t, dbo4askstage.ShowStateLive, p.State)
			} else {
				require.ErrorIs(t, err, ErrVideoNotAvailable)
				require.Empty(t, v.stream.starts)
				require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State)
			}
			if !c.allowed {
				// A charged show is refused before any funding check.
				charged := &dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}, Charge: &dbo4askstage.ShowCharge{}}
				require.ErrorIs(t, v.f.videoPurchaseGate(t.Context(), nil, v.show, charged, nil), ErrVideoNotAvailable)
			}
		})
	}
}

// Switching the policy off stops a running stream at its next sync: the
// purchase gate refuses, the sync answers ErrInvalidState and the stream is
// stopped. The show itself is left live for its sweep.
func TestVideoSpacesSyncStopsRunningStream(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			v := newVideoEnv(t)
			_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.NoError(t, err)
			v.f.videoSynchronizer = videoSyncFunc(func(context.Context, dal4askstage.ShowRef, string) error { return nil })
			v.f.videoSpaces = c.policy
			err = v.f.SyncVideoStream(t.Context(), v.show)
			if c.allowed {
				require.NoError(t, err)
				require.Zero(t, v.stream.stops)
			} else {
				require.ErrorIs(t, err, ErrInvalidState)
				require.Equal(t, 1, v.stream.stops)
			}
			require.Equal(t, dbo4askstage.ShowStateLive, v.stored().State)
		})
	}
}

// 4. Room entry: no room outside the policy, for anyone, already scheduled
// and opened shows included; EnterRoomByCode does not ask Meetingus.
func TestVideoSpacesRoomEntry(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			v := newDemoEnv(t)
			v.openDemo(t)
			gate := &fakeGate{pass: admitted}
			v.f.room = gate
			v.f.videoSpaces = c.policy
			d, err := v.f.RoomEntry(t.Context(), v.db, v.show, organiser.UserID)
			require.NoError(t, err)
			_, enterErr := v.f.EnterRoomByCode(t.Context(), fullOrganiser, RoomEnterByCodeRequest{Code: v.code, RequestID: roomRequestIDForTest})
			if c.allowed {
				require.True(t, d.Allowed, "%+v", d)
				require.NoError(t, enterErr)
				require.Len(t, gate.got, 1)
			} else {
				require.Equal(t, refuse(RoomRefusedNotFound), d)
				require.NoError(t, d.Validate())
				require.ErrorIs(t, enterErr, ErrVideoNotAvailable)
				require.Empty(t, gate.got)
			}
		})
	}
}

// The follow-up room: neither its entry nor its media decision outside the policy.
func TestVideoSpacesFollowUp(t *testing.T) {
	for _, c := range videoSpacePolicies(testShow.SpaceID) {
		t.Run(c.name, func(t *testing.T) {
			x := newPrivateMediaEnv(t)
			x.f.videoSpaces = c.policy
			var d RoomEntryDecision
			require.NoError(t, x.read(func(ctx context.Context, tx dal.ReadSession) (err error) {
				d, err = x.f.FollowUpAccess(ctx, tx, testShow, privateRoomID, viewer1.UserID)
				return err
			}))
			_, err := x.enter(viewer1, 1, privateDevice)
			if c.allowed {
				require.True(t, d.Allowed, "%+v", d)
				require.False(t, errors.Is(err, ErrVideoNotAvailable), "%v", err)
			} else {
				require.False(t, d.Allowed)
				require.ErrorIs(t, err, ErrVideoNotAvailable)
			}
		})
	}
}
