package facade4amastage

import (
	"context"
	"github.com/dal-go/record"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/stretchr/testify/require"
)

func TestCronResumesOriginalPrivateDepartureAfterOutageAndRestart(t *testing.T) {
	x := newPrivateMediaEnv(t)
	_, err := x.enter(modUser, 0, privateDevice)
	require.NoError(t, err)
	x.setState(testShow, dbo4amastage.ShowStateEnded)
	x.f.followUpMedia = nil
	require.ErrorIs(t, x.leave(viewer1, 1), ErrRoomUnavailable)
	roomKey := dal4amastage.NewFollowUpKey(testShow, privateRoomID)
	readRoom := func() *dbo4amastage.FollowUpRoom { return readRecord[dbo4amastage.FollowUpRoom](t, x.db, roomKey) }
	fence := readRoom().Members[viewer1.UserID].PrivateBlockedSince
	require.False(t, fence.IsZero())
	require.Equal(t, privateRoomID, x.status(viewer1).LeavingRoomID)
	require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
	require.NoError(t, x.read(func(ctx context.Context, tx dal.ReadSession) error {
		d, err := x.f.FollowUpAccess(ctx, tx, testShow, privateRoomID, viewer1.UserID)
		require.False(t, d.Allowed)
		return err
	}))
	inventory := []dal4amastage.ShowRef{testShow}
	providerError := errFault
	var attempts int
	cleanup := mediaDispatchProbe{leave: func(version int) error {
		attempts++
		require.Equal(t, 1, version)
		require.Equal(t, fence, readRoom().Members[viewer1.UserID].PrivateBlockedSince)
		return providerError
	}}
	// A fresh facade, configured only for cleanup, has no invitation, entry or
	// transfer authority. The host tick uses durable state instead of browser or process memory.
	f := NewFacade(x.db, Options{
		FollowUpRecoveryShows: inventory, FollowUpMedia: cleanup, FollowUpCleanupOnly: true, Now: x.clock.now,
		RoomMemberAccess: x.f.roomMemberAccess, RoomStaffAccess: x.f.roomStaffAccess,
	})
	inventory[0] = dal4amastage.ShowRef{}
	sum, err := f.SweepShows(t.Context(), x.clock.now())
	require.NoError(t, err)
	require.Equal(t, 1, sum.FollowUpFailures)
	require.Equal(t, 1, attempts)
	require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
	require.Equal(t, privateRoomID, x.person(modUser.UserID).FollowUpRoomID)
	providerError = nil
	sum, err = f.SweepShows(t.Context(), x.clock.now())
	require.NoError(t, err)
	require.Zero(t, sum.FollowUpFailures)
	require.Empty(t, x.person(viewer1.UserID).FollowUpRoomID)
	require.Equal(t, 2, x.person(viewer1.UserID).FollowUpRevision)
	require.Equal(t, privateRoomID, x.person(modUser.UserID).FollowUpRoomID)
	require.True(t, readRoom().Open)
	require.Equal(t, 2, attempts)
	_, err = f.SweepShows(t.Context(), x.clock.now())
	require.NoError(t, err)
	require.Equal(t, 2, attempts)
}

func TestFollowUpRecoveryExpiryNeedsPhysicalDepartureToOpenSource(t *testing.T) {
	x := newPrivateMediaEnv(t)
	ctx := t.Context()
	x.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, ContactID: "hostContact", Roles: []string{ParticipantRoleHost}}, nil
	})
	access := func() bool {
		var d RoomEntryDecision
		require.NoError(t, x.read(func(ctx context.Context, tx dal.ReadSession) error {
			var err error
			d, err = x.f.RoomEntry(ctx, tx, testShow, viewer1.UserID)
			return err
		}))
		return d.Allowed
	}
	require.False(t, access())
	require.NoError(t, x.f.RecoverFollowUpDepartures(ctx, testShow))
	require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
	x.clock.t = followUpDeadline(&x.room)
	x.media.leave = func(int) error { return errFault }
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(ctx, testShow), errFault)
	require.False(t, access())
	x.clock.tick()
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(ctx, testShow), errFault)
	require.False(t, access())
	x.media.leave = func(int) error { return nil }
	require.NoError(t, x.f.RecoverFollowUpDepartures(ctx, testShow))
	require.True(t, access())
	room := readRecord[dbo4amastage.FollowUpRoom](t, x.db, dal4amastage.NewFollowUpKey(testShow, privateRoomID))
	require.False(t, room.Open)
	require.Empty(t, room.Members)
}

func TestFollowUpRecoveryRejectsStaleOrUnverifiedInventory(t *testing.T) {
	x := newPrivateMediaEnv(t)
	other := testShow
	other.ShowID = "other"
	calls := 0
	x.media.leave = func(int) error { calls++; return nil }
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(t.Context(), dal4amastage.ShowRef{}), ErrBadRequest)
	require.NoError(t, x.f.RecoverFollowUpDepartures(t.Context(), other))
	x.f.db = &faultyDB{inner: x.db, failAt: 1}
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(t.Context(), testShow), errFault)
	x.f.db = x.db
	x.setRecord(dal4amastage.NewPersonKey(testShow, viewer2.UserID), &dbo4amastage.PersonDbo{FollowUpRoomID: "invalid", FollowUpRevision: 1})
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(t.Context(), testShow), ErrInvalidState)
	x.delete(dal4amastage.NewPersonKey(testShow, viewer2.UserID))
	x.room.Open = false
	x.saveRoom()
	x.f.db = &afterReadDB{inner: x.db, after: func() { x.place(viewer1.UserID, 3) }}
	require.NoError(t, x.f.RecoverFollowUpDepartures(t.Context(), testShow))
	require.Zero(t, calls)
	require.Equal(t, 3, x.person(viewer1.UserID).FollowUpRevision)
	x.f.db = x.db
	ctx, cancel := context.WithCancel(t.Context())
	x.f.db = &afterReadDB{inner: x.db, after: cancel}
	require.ErrorIs(t, x.f.RecoverFollowUpDepartures(ctx, testShow), context.Canceled)
	require.Zero(t, calls)
	x.f.db = x.db
	require.NoError(t, x.f.RecoverFollowUpDepartures(t.Context(), testShow))
	require.Equal(t, 1, calls)
}

func TestFollowUpCronIsIndependentOfShowDeadlineQuery(t *testing.T) {
	x := newPrivateMediaEnv(t)
	x.clock.t = followUpDeadline(&x.room)
	x.f.followUpRecoveryShows = []dal4amastage.ShowRef{testShow}
	x.f.sweepQuery = func(context.Context, time.Time, dal.Cursor) ([]record.Record, dal.Cursor, error) {
		return nil, "", errFault
	}
	sum, err := x.f.SweepShows(t.Context(), x.clock.now())
	require.ErrorIs(t, err, errFault)
	require.Zero(t, sum.FollowUpFailures)
	require.Empty(t, x.person(viewer1.UserID).FollowUpRoomID)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = x.f.SweepShows(ctx, x.clock.now())
	require.NoError(t, err)
}

func TestRecoveryRemovesRevokedFollowUpperWhileCallersWait(t *testing.T) {
	x := newPrivateMediaEnv(t)
	ctx := t.Context()
	_, err := x.enter(modUser, 0, privateDevice)
	require.NoError(t, err)
	original := x.person(modUser.UserID).FollowUpRevision
	check := func() error { return x.f.RecoverFollowUpDepartures(ctx, testShow) }
	require.NoError(t, check())
	require.Equal(t, privateRoomID, x.person(modUser.UserID).FollowUpRoomID)
	authority := x.f.roomMemberAccess
	x.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, errFault
	})
	require.ErrorIs(t, check(), errFault)
	readRoom := func() *dbo4amastage.FollowUpRoom {
		return readRecord[dbo4amastage.FollowUpRoom](t, x.db, dal4amastage.NewFollowUpKey(testShow, privateRoomID))
	}
	require.True(t, readRoom().Members[modUser.UserID].PrivateBlockedSince.IsZero())
	x.f.roomMemberAccess = authority
	x.staff.Roles = nil
	x.media.leave = func(v int) error { require.Equal(t, original, v); return ErrRoomUnavailable }
	require.ErrorIs(t, check(), ErrRoomUnavailable)
	require.False(t, readRoom().Members[modUser.UserID].PrivateBlockedSince.IsZero())
	require.Equal(t, privateRoomID, x.person(modUser.UserID).FollowUpRoomID)
	x.media.leave = func(v int) error { require.Equal(t, original, v); return nil }
	require.NoError(t, check())
	require.Empty(t, x.person(modUser.UserID).FollowUpRoomID)
	require.Equal(t, original+1, x.person(modUser.UserID).FollowUpRevision)
	require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
	require.True(t, readRoom().Open)
}
