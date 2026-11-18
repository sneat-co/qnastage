// Copyright 2026 Sneat.co
package facade4askstage

import (
	"testing"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

func (x *privateMediaEnv) status(c Caller) *FollowUpStatus {
	x.t.Helper()
	status, err := x.f.FollowUpStatusByCode(x.t.Context(), c, privateShowCode)
	require.NoError(x.t, err)
	require.NotNil(x.t, status)
	return status
}

func TestPrivateStatusInvitationsAndStaffReceiptsArePersonal(t *testing.T) {
	x := newPrivateMediaEnv(t)
	x.room.Members["departing"] = dbo4askstage.FollowUpMember{PrivateBlockedSince: x.clock.now()}
	x.saveRoom()
	_, err := x.enter(modUser, 0, privateDevice)
	require.NoError(t, err)

	staff := x.status(modUser)
	require.Equal(t, 1, staff.PlacementVersion)
	require.Equal(t, &FollowUpInvitation{RoomID: privateRoomID, Name: x.room.Name, EntryRequestID: privateDevice}, staff.Invitation)
	require.Equal(t, []FollowUpRoomSummary{{ID: privateRoomID, Name: x.room.Name, InvitedCount: 1}}, staff.Rooms)

	caller := x.status(viewer1)
	require.Equal(t, 1, caller.PlacementVersion)
	require.Equal(t, &FollowUpInvitation{RoomID: privateRoomID, Name: x.room.Name}, caller.Invitation)
	require.Empty(t, caller.Rooms)
	require.Empty(t, caller.OnAir)
	require.Empty(t, caller.LeavingRoomID)
	require.Equal(t, DefaultThankYouMessage, caller.ThankYouMessage)

	outside := x.status(viewer2)
	require.Zero(t, outside.PlacementVersion)
	require.Nil(t, outside.Invitation)
	require.Empty(t, outside.Rooms)
	require.Empty(t, outside.LeavingRoomID)

	const otherRoomID = "abcdeffedcba01234567898765432100"
	otherRoom := dbo4askstage.FollowUpRoom{
		Name: "Other callers", Open: true, OpenedAt: x.clock.now(),
		Members: map[string]dbo4askstage.FollowUpMember{viewer2.UserID: {SourceBlockedSince: x.clock.now()}},
	}
	x.setRecord(dal4askstage.NewFollowUpKey(testShow, otherRoomID), &otherRoom)
	x.setRecord(dal4askstage.NewPersonKey(testShow, viewer2.UserID), &dbo4askstage.PersonDbo{FollowUpRoomID: otherRoomID, FollowUpRevision: 3})
	otherCaller := x.status(viewer2)
	require.Equal(t, &FollowUpInvitation{RoomID: otherRoomID, Name: otherRoom.Name}, otherCaller.Invitation)
	require.Empty(t, otherCaller.Rooms)
	require.Equal(t, caller, x.status(viewer1))
	require.ElementsMatch(t, []FollowUpRoomSummary{
		{ID: privateRoomID, Name: x.room.Name, InvitedCount: 1},
		{ID: otherRoomID, Name: otherRoom.Name, InvitedCount: 1},
	}, x.status(modUser).Rooms)
}

func TestPrivateStatusStageNamesHandlesAndRoleScopes(t *testing.T) {
	x := newPrivateMediaEnv(t)
	x.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), &dbo4askstage.PersonDbo{DisplayName: "Asha", FollowUpRoomID: privateRoomID, FollowUpRevision: 1})
	x.turns.p.st.Rev = 42
	x.turns.onAir = []string{viewer1.UserID, viewer2.UserID}
	for _, role := range []struct {
		name                  string
		transfer, edit, staff bool
	}{
		{ParticipantRoleHost, true, true, false},
		{ParticipantRoleModerator, true, false, false},
		{ParticipantRoleFollowUpper, false, false, true},
	} {
		t.Run(role.name, func(t *testing.T) {
			x.staff.Roles = []string{role.name}
			x.staff.Contributor = true
			s := x.status(modUser)
			require.Equal(t, role.transfer, s.CanTransfer)
			require.Equal(t, role.edit, s.CanEditThanks)
			require.Equal(t, role.staff, s.CanFollowUp)
			require.Equal(t, []FollowUpRoomSummary{{ID: privateRoomID, Name: x.room.Name, InvitedCount: 1}}, s.Rooms)
			require.Nil(t, s.Invitation)
			require.NotNil(t, s.OwnOnAir)
			require.False(t, *s.OwnOnAir)
			if !role.transfer {
				require.Empty(t, s.OnAir)
				require.Zero(t, s.StageVersion)
				return
			}
			require.Equal(t, 42, s.StageVersion)
			require.Len(t, s.OnAir, 2)
			require.Equal(t, "Asha", s.OnAir[0].Name)
			require.Equal(t, "On-air participant 2", s.OnAir[1].Name)
			require.NotEqual(t, s.OnAir[0].ID, s.OnAir[1].ID)
			for i, uid := range x.turns.onAir {
				id := s.OnAir[i].ID
				require.Regexp(t, "^[0-9a-f]{32}$", id)
				require.Equal(t, followUpHandle(testShow, "participant", uid), id)
				other := testShow
				other.ShowID += "-other"
				require.NotEqual(t, followUpHandle(other, "participant", uid), id)
			}
			require.Equal(t, s.OnAir, x.status(modUser).OnAir)
		})
	}
	viewer := x.status(viewer1)
	require.NotNil(t, viewer.OwnOnAir)
	require.True(t, *viewer.OwnOnAir)
	require.Empty(t, viewer.OnAir)
	require.Empty(t, viewer.Rooms)
	require.Zero(t, viewer.StageVersion)

	x.f.followUpMedia = nil
	x.staff.Roles = []string{ParticipantRoleHost, ParticipantRoleFollowUpper}
	off := x.status(modUser)
	require.False(t, off.CanTransfer)
	require.False(t, off.CanFollowUp)
	require.Empty(t, off.Rooms)
	x.f.callInTurns = nil
	require.Nil(t, x.status(viewer1).OwnOnAir)
	for _, state := range []string{dbo4askstage.ShowStateEnded, dbo4askstage.ShowStateCancelled} {
		x.setState(testShow, state)
		s := x.status(viewer1)
		require.NotNil(t, s.OwnOnAir)
		require.False(t, *s.OwnOnAir)
	}
}

func TestPrivateStatusPreservesDepartureAfterLossOfAccess(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*privateMediaEnv)
		listed bool
	}{
		{"role removed", func(x *privateMediaEnv) { x.staff.Roles = nil }, false},
		{"room expired", func(x *privateMediaEnv) { x.clock.t = followUpDeadline(&x.room) }, false},
		{"room closed", func(x *privateMediaEnv) { x.room.Open = false }, false},
		{"departure started", func(x *privateMediaEnv) {
			m := x.room.Members[modUser.UserID]
			m.PrivateBlockedSince = x.clock.now()
			x.room.Members[modUser.UserID] = m
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newPrivateMediaEnv(t)
			_, err := x.enter(modUser, 0, privateDevice)
			require.NoError(t, err)
			x.room = *readRecord[dbo4askstage.FollowUpRoom](t, x.db, dal4askstage.NewFollowUpKey(testShow, privateRoomID))
			tc.change(x)
			x.saveRoom()
			s := x.status(modUser)
			require.Equal(t, privateRoomID, s.LeavingRoomID)
			require.Equal(t, 1, s.PlacementVersion)
			require.Nil(t, s.Invitation)
			require.Equal(t, tc.listed, len(s.Rooms) > 0)
			require.Empty(t, x.status(viewer2).LeavingRoomID)
		})
	}
}

func TestPrivateStatusRejectsUnverifiableState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		caller Caller
		code   string
		change func(*privateMediaEnv)
		want   error
	}{
		{"signed out", Caller{}, privateShowCode, nil, ErrUnauthenticated},
		{"bad code", viewer1, "!", nil, ErrBadRequest},
		{"retired code", viewer1, privateShowCode, func(x *privateMediaEnv) { x.retire(privateShowCode) }, ErrShowNotFound},
		{"unavailable roles", viewer1, privateShowCode, func(x *privateMediaEnv) { x.f.roomMemberAccess = nil }, ErrRoomUnavailable},
		{"bad room pointer", viewer1, privateShowCode, func(x *privateMediaEnv) {
			x.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), &dbo4askstage.PersonDbo{FollowUpRoomID: "wrong"})
		}, ErrInvalidState},
		{"missing room", viewer1, privateShowCode, func(x *privateMediaEnv) { x.delete(dal4askstage.NewFollowUpKey(testShow, privateRoomID)) }, ErrInvalidState},
		{"missing invitation", viewer1, privateShowCode, func(x *privateMediaEnv) { delete(x.room.Members, viewer1.UserID); x.saveRoom() }, ErrInvalidState},
		{"stage read failed", viewer1, privateShowCode, func(x *privateMediaEnv) { x.turns.p.readErr = errFault }, errFault},
		{"duplicate participant", modUser, privateShowCode, func(x *privateMediaEnv) { x.turns.onAir = []string{"same", "same"} }, ErrInvalidState},
		{"malformed participant", modUser, privateShowCode, func(x *privateMediaEnv) { x.turns.onAir = []string{"/"} }, ErrInvalidState},
		{"oversized stage", modUser, privateShowCode, func(x *privateMediaEnv) {
			x.turns.onAir = []string{"one", "two", "three", "four", "five", "six", "seven"}
		}, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newPrivateMediaEnv(t)
			x.staff.Roles = []string{ParticipantRoleHost}
			if tc.change != nil {
				tc.change(x)
			}
			s, err := x.f.FollowUpStatusByCode(t.Context(), tc.caller, tc.code)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, s)
		})
	}
}

func TestPrivateStatusReturnsNoPartialBoardOnStorageFailure(t *testing.T) {
	x := newPrivateMediaEnv(t)
	_, err := x.enter(modUser, 0, privateDevice)
	require.NoError(t, err)
	x.staff.Roles = []string{ParticipantRoleHost, ParticipantRoleFollowUpper}
	x.turns.onAir = []string{viewer1.UserID}
	baseline := &faultyDB{inner: x.db}
	x.f.db = baseline
	status := x.status(modUser)
	require.Len(t, status.OnAir, 1)
	require.Len(t, status.Rooms, 1)
	require.NotNil(t, status.Invitation)
	require.Positive(t, baseline.ops)
	// Fail each physical read, from resolving the public code to listing rooms.
	for n := 1; n <= baseline.ops; n++ {
		x.f.db = &faultyDB{inner: x.db, failAt: n}
		result, err := x.f.FollowUpStatusByCode(t.Context(), modUser, privateShowCode)
		require.ErrorIs(t, err, errFault, "storage read %d", n)
		require.Nil(t, result, "storage read %d", n)
	}
}
