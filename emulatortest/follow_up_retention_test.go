//go:build emulator

package emulatortest

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/stretchr/testify/require"
)

type followUpStaffReader struct{}

func (followUpStaffReader) ReadRoomMemberAccess(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, user string) (f.RoomMemberAccess, error) {
	if user == host.UserID {
		return f.RoomMemberAccess{Member: true, ContactID: "staff", Roles: []string{f.ParticipantRoleFollowUpper}}, nil
	}
	return f.RoomMemberAccess{}, nil
}

func (followUpStaffReader) ReadRoomStaffAccess(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (f.RoomStaffAccess, error) {
	return f.RoomStaffAccess{}, nil
}

func TestEndedShowRetainsPrivateTransferReceiptOnFirestore(t *testing.T) {
	ctx, db, clock := t.Context(), emulatorDB(t), start()
	planner := newFacade(db, clock, nil)
	show, data := publish(t, ctx, planner, db, "retain-followup-private", friday)
	data.Level = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}
	data.State = dbo4amastage.ShowStateEnded
	const roomID = "0123456789abcdef0123456789abcdef"
	const closedID = "fedcba9876543210fedcba9876543210"
	const user = "caller-with-a-dash"
	const version = 3
	room := dbo4amastage.FollowUpRoom{
		Name: "Private room", Open: true, OpenedAt: clock.now(),
		Members:   map[string]dbo4amastage.FollowUpMember{user: {SourceBlockedSince: clock.now()}},
		Transfers: map[string]string{"a30745bd2acc76b02a819981d4101c2d": "d30745bd2acc76b02a819981d4101c2d"},
	}
	closed := room
	closed.Open = false
	foreign := show
	foreign.ShowID = "another-show"
	roomKey := dal4amastage.NewFollowUpKey(show, roomID)
	personKey := dal4amastage.NewPersonKey(show, user)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, rec := range []record.Record{
			record.NewRecordWithData(dal4amastage.NewShowKey(show), data),
			record.NewRecordWithData(roomKey, &room),
			record.NewRecordWithData(dal4amastage.NewFollowUpKey(show, closedID), &closed),
			record.NewRecordWithData(dal4amastage.NewFollowUpKey(foreign, roomID), &room),
			record.NewRecordWithData(personKey, &dbo4amastage.PersonDbo{FollowUpRoomID: roomID, FollowUpRevision: version}),
		} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		return nil
	}))
	facade := f.NewFacade(db, f.Options{Now: clock.now, RoomMemberAccess: followUpStaffReader{}, RoomStaffAccess: followUpStaffReader{}, FollowUpMedia: departureProbe{leave: func(_ context.Context, ref dal4amastage.ShowRef, id, uid string, v int) error {
		require.Equal(t, show, ref)
		require.Equal(t, roomID, id)
		require.Equal(t, user, uid)
		require.Equal(t, version, v)
		return nil
	}}})
	board := func(user string) *f.FollowUpStatus {
		status, err := facade.FollowUpStatusByCode(ctx, f.Caller{UserID: user}, data.Code)
		require.NoError(t, err)
		return status
	}
	require.Equal(t, []f.FollowUpRoomSummary{{ID: roomID, Name: room.Name, InvitedCount: 1}}, board(host.UserID).Rooms)
	require.Empty(t, board("stranger").Rooms)
	require.Equal(t, roomID, board(user).Invitation.RoomID)
	require.ErrorIs(t, planner.DeleteShow(ctx, organiser, f.ShowRequest{SpaceID: show.SpaceID, ShowID: show.ShowID}), f.ErrShowNotFound)
	require.Equal(t, room.Transfers, read[dbo4amastage.FollowUpRoom](t, db, roomKey).Transfers)
	placement := version
	require.NoError(t, facade.LeaveFollowUpByCode(ctx, f.Caller{UserID: user}, f.FollowUpLeaveRequest{Code: data.Code, RoomID: roomID, PlacementVersion: &placement}))
	require.Empty(t, board(host.UserID).Rooms)
	require.Nil(t, board(user).Invitation)
	replay := read[dbo4amastage.FollowUpRoom](t, db, roomKey)
	require.False(t, replay.Open)
	require.Empty(t, replay.Members)
	require.Equal(t, room.Transfers, replay.Transfers)
	require.Equal(t, room.Name, replay.Name)
	require.Equal(t, version+1, read[dbo4amastage.PersonDbo](t, db, personKey).FollowUpRevision)
	require.Contains(t, read[dbo4amastage.FollowUpRoom](t, db, dal4amastage.NewFollowUpKey(foreign, roomID)).Members, user)
}
