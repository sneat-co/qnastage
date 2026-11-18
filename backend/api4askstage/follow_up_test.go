package api4askstage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/stretchr/testify/require"
)

func TestHostSetsAndClearsFollowUpThanks(t *testing.T) {
	e, _ := hostBroadcastEnv(t)
	send := func(user, message string) int {
		b, err := json.Marshal(f.FollowUpThanksRequest{Code: e.code, Message: message})
		require.NoError(t, err)
		return e.do(http.MethodPost, PathFollowUpThanks, user, string(b)).Code
	}
	show := func() dbo4askstage.ShowSettings {
		fac, err := e.api.Facade(context.Background())
		require.NoError(t, err)
		ref, err := fac.ResolveCode(context.Background(), e.code)
		require.NoError(t, err)
		s := new(dbo4askstage.ShowDbo)
		err = e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(ref), s))
		})
		require.NoError(t, err)
		return s.Settings
	}
	initial := show()
	require.Equal(t, 401, send("", "thanks"))
	require.Equal(t, 403, send(uidOwner, "thanks"))
	require.Equal(t, 400, send(uidHost, strings.Repeat("é", 301)))
	require.Equal(t, 200, send(uidHost, "  Thanks, team! 🎙  "))
	closing := e.must(http.MethodGet, PathFollowUpStatus+"?code="+e.code, uidViewerA, "")
	var result f.FollowUpStatus
	require.NoError(t, json.Unmarshal(closing.Body.Bytes(), &result))
	require.Equal(t, "Thanks, team! 🎙", result.ThankYouMessage)
	current := show()
	require.Equal(t, "Thanks, team! 🎙", current.ThankYouMessage)
	require.Equal(t, 200, send(uidHost, " "))
	require.Equal(t, initial, show())
}

type testFollowUpMedia struct{ leaving error }

func (*testFollowUpMedia) EnterFollowUp(context.Context, dal4askstage.ShowRef, string, string, string) (f.RoomPass, error) {
	return f.RoomPass{Outcome: f.RoomPending}, nil
}
func (m *testFollowUpMedia) LeaveFollowUp(context.Context, dal4askstage.ShowRef, string, string) error {
	return m.leaving
}

func TestFollowUpTransfersSelectedGroup(t *testing.T) {
	e, _ := callInAPIEnv(t)
	o := options(e.clock, 2)
	authority := hostHTTPAuthority{}
	m := new(testFollowUpMedia)
	o.FollowUpMedia = m
	o.RoomStaffAccess = authority
	o.RoomMemberAccess = authority
	turns := &syntheticTurns{p: &syntheticPromptPort{clock: e.clock}, onAir: []string{uidViewerA, uidViewerB, uidHost}}
	o.CallInTurns = turns
	o.CallInEntitlements = &syntheticEntitlements{roles: map[string][]string{}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	status := func(uid string) f.FollowUpStatus {
		w := e.must(http.MethodGet, PathFollowUpStatus+"?code="+e.code, uid, "")
		var s f.FollowUpStatus
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &s))
		return s
	}
	s := status(uidHost)
	require.True(t, s.CanTransfer)
	require.Len(t, s.OnAir, 3)
	initial := status(uidViewerA)
	require.Equal(t, f.DefaultThankYouMessage, initial.ThankYouMessage)
	require.Empty(t, initial.OnAir)
	post := func(route, uid string, payload any) *httptest.ResponseRecorder {
		b, err := json.Marshal(payload)
		require.NoError(t, err)
		return e.do("POST", route, uid, string(b))
	}
	transfer := f.FollowUpTransfer{Code: e.code, StageVersion: s.StageVersion, ParticipantIDs: []string{s.OnAir[0].ID, s.OnAir[1].ID}, NewRoomName: "Prize details", RequestID: "0123456789012345"}
	require.Equal(t, 403, post(PathFollowUpTransfer, uidViewerA, transfer).Code)
	w := post(PathFollowUpTransfer, uidHost, transfer)
	require.Equal(t, 200, w.Code, w.Body.String())
	var dest f.FollowUpDestination
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &dest))
	require.NotEmpty(t, dest.RoomID)
	require.Equal(t, w.Body.String(), post(PathFollowUpTransfer, uidHost, transfer).Body.String())
	require.Equal(t, []string{uidHost}, turns.onAir)
	for _, uid := range []string{uidViewerA, uidViewerB} {
		s = status(uid)
		require.Empty(t, s.Rooms)
		require.NotNil(t, s.Invitation)
		require.Equal(t, dest.RoomID, s.Invitation.RoomID)
	}
	require.Nil(t, status(uidOwner).Invitation)
	rooms := status(uidHost).Rooms
	require.Len(t, rooms, 1)
	require.Equal(t, 2, rooms[0].WaitingCount)
	stale := transfer
	stale.RequestID = "abcdefghijklmnop"
	require.Equal(t, 409, post(PathFollowUpTransfer, uidHost, stale).Code)
	require.Equal(t, []string{uidHost}, turns.onAir)
	enter := f.FollowUpEnterRequest{Code: e.code, RoomID: dest.RoomID, DeviceID: "abcdef0123456789"}
	require.Equal(t, 403, post(PathFollowUpEnter, uidOwner, enter).Code)
	require.Equal(t, 200, post(PathFollowUpEnter, uidViewerA, enter).Code)
	leave := f.FollowUpLeaveRequest{Code: e.code, RoomID: dest.RoomID}
	m.leaving = f.ErrRoomUnavailable
	require.Equal(t, 503, post(PathFollowUpLeave, uidViewerA, leave).Code)
	require.Equal(t, dest.RoomID, status(uidViewerA).LeavingRoomID)
	require.Equal(t, 403, post(PathFollowUpEnter, uidViewerA, enter).Code)
	m.leaving = nil
	require.Equal(t, 200, post(PathFollowUpLeave, uidViewerA, leave).Code)
	require.Nil(t, status(uidViewerA).Invitation)
	require.Equal(t, 1, status(uidHost).Rooms[0].WaitingCount)
	require.Equal(t, 200, post(PathFollowUpLeave, uidViewerB, leave).Code)
	require.Empty(t, status(uidHost).Rooms)
}
