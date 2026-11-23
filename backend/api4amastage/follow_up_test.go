package api4amastage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/stretchr/testify/require"
)

func TestHostSetsAndClearsFollowUpThanks(t *testing.T) {
	e, _ := callInAPIEnv(t)
	o := options(e.clock, 2)
	o.RoomMemberAccess, o.RoomStaffAccess, o.FollowUpMedia = hostHTTPAuthority{}, hostHTTPAuthority{}, new(testFollowUpMedia)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	send := func(user, message string) int {
		b, err := json.Marshal(f.FollowUpThanksRequest{Code: e.code, Message: message})
		require.NoError(t, err)
		return e.do(http.MethodPost, PathFollowUpThanks, user, string(b)).Code
	}
	show := func() dbo4amastage.ShowSettings {
		fac, err := e.api.Facade(context.Background())
		require.NoError(t, err)
		ref, err := fac.ResolveCode(context.Background(), e.code)
		require.NoError(t, err)
		s := new(dbo4amastage.ShowDbo)
		err = e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(ref), s))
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

func (*testFollowUpMedia) EnterFollowUp(context.Context, dal4amastage.ShowRef, string, string, string, int) (f.RoomPass, error) {
	return f.RoomPass{Outcome: f.RoomPending}, nil
}
func (m *testFollowUpMedia) LeaveFollowUp(context.Context, dal4amastage.ShowRef, string, string, int) error {
	return m.leaving
}

type followUpTestAuthority struct{ hostHTTPAuthority }

func (a followUpTestAuthority) ReadRoomMemberAccess(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, uid string) (f.RoomMemberAccess, error) {
	access, err := a.hostHTTPAuthority.ReadRoomMemberAccess(ctx, tx, show, uid)
	if uid == uidModerator {
		access = f.RoomMemberAccess{Member: true, ContactID: "staff1", Roles: []string{f.ParticipantRoleFollowUpper}}
	}
	return access, err
}
func followUpJourney(t *testing.T) []recorded {
	var responses []recorded
	e, _ := callInAPIEnv(t)
	o := options(e.clock, 2)
	authority := followUpTestAuthority{}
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
	responses = append(responses, recorded{PathFollowUpStatus, e.must(http.MethodGet, PathFollowUpStatus+"?code="+e.code, uidHost, "")})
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
	responses = append(responses, recorded{PathFollowUpThanks, post(PathFollowUpThanks, uidHost, f.FollowUpThanksRequest{Code: e.code, Message: "Thank you for calling!"})})
	transfer := f.FollowUpTransfer{Code: e.code, StageVersion: s.StageVersion, ParticipantIDs: []string{s.OnAir[0].ID, s.OnAir[1].ID}, NewRoomName: "Prize details", RequestID: "0123456789012345"}
	require.Equal(t, 403, post(PathFollowUpTransfer, uidViewerA, transfer).Code)
	w := post(PathFollowUpTransfer, uidHost, transfer)
	require.Equal(t, 200, w.Code, w.Body.String())
	responses = append(responses, recorded{PathFollowUpTransfer, w})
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
	require.Equal(t, 2, rooms[0].InvitedCount)
	stale := transfer
	stale.RequestID = "abcdefghijklmnop"
	require.Equal(t, 409, post(PathFollowUpTransfer, uidHost, stale).Code)
	require.Equal(t, []string{uidHost}, turns.onAir)
	zero, first := 0, 1
	enter := f.FollowUpEnterRequest{PlacementVersion: &zero, Code: e.code, RoomID: dest.RoomID, DeviceID: "abcdef0123456789"}
	require.Equal(t, 403, post(PathFollowUpEnter, uidOwner, enter).Code)
	enter.PlacementVersion = &first
	w = post(PathFollowUpEnter, uidViewerA, enter)
	require.Equal(t, 200, w.Code)
	responses = append(responses, recorded{PathFollowUpEnter, w})
	leave := f.FollowUpLeaveRequest{PlacementVersion: &first, Code: e.code, RoomID: dest.RoomID}
	// The organizer may join the invitees, leave, and join the same group
	// afresh. Delayed commands from their previous visit have no effect.
	staffEnter := f.FollowUpEnterRequest{Code: e.code, RoomID: dest.RoomID, DeviceID: "staffenter12345678", PlacementVersion: &zero}
	w = post(PathFollowUpEnter, uidModerator, staffEnter)
	require.Equal(t, 200, w.Code, w.Body.String())
	w = post(PathFollowUpEnter, uidModerator, staffEnter)
	require.Equal(t, 200, w.Code, w.Body.String())
	claimed := status(uidModerator)
	require.Equal(t, 1, claimed.PlacementVersion)
	require.Equal(t, staffEnter.DeviceID, claimed.Invitation.EntryRequestID)
	require.Empty(t, status(uidViewerA).Invitation.EntryRequestID)
	require.NotContains(t, e.must(http.MethodGet, PathFollowUpStatus+"?code="+e.code, uidHost, "").Body.String(), staffEnter.DeviceID)
	staffLeave := f.FollowUpLeaveRequest{Code: e.code, RoomID: dest.RoomID, PlacementVersion: &first}
	require.Equal(t, 200, post(PathFollowUpLeave, uidModerator, staffLeave).Code)
	require.Equal(t, 409, post(PathFollowUpEnter, uidModerator, staffEnter).Code)
	secondVisit := status(uidModerator).PlacementVersion
	require.Equal(t, 2, secondVisit)
	staffEnter.PlacementVersion = &secondVisit
	staffEnter.DeviceID = "staffreturn1234567"
	require.Equal(t, 200, post(PathFollowUpEnter, uidModerator, staffEnter).Code)
	require.Equal(t, 409, post(PathFollowUpLeave, uidModerator, staffLeave).Code)
	active := status(uidModerator)
	require.NotNil(t, active.Invitation)
	require.Equal(t, 3, active.PlacementVersion)
	staffLeave.PlacementVersion = &active.PlacementVersion
	require.Equal(t, 200, post(PathFollowUpLeave, uidModerator, staffLeave).Code)
	m.leaving = f.ErrRoomUnavailable
	require.Equal(t, 503, post(PathFollowUpLeave, uidViewerA, leave).Code)
	require.Equal(t, dest.RoomID, status(uidViewerA).LeavingRoomID)
	require.Equal(t, 403, post(PathFollowUpEnter, uidViewerA, enter).Code)
	m.leaving = nil
	w = post(PathFollowUpLeave, uidViewerA, leave)
	require.Equal(t, 200, w.Code)
	responses = append(responses, recorded{PathFollowUpLeave, w})
	require.Nil(t, status(uidViewerA).Invitation)
	require.Equal(t, 1, status(uidHost).Rooms[0].InvitedCount)
	require.Equal(t, 200, post(PathFollowUpLeave, uidViewerB, leave).Code)
	require.Empty(t, status(uidHost).Rooms)

	// Start a second group, add someone to the existing room, then attempt to
	// transfer the remaining host after the room's admission window closes.
	turns.onAir = []string{uidViewerA, uidViewerB, uidHost}
	turns.p.st.Rev++
	s = status(uidHost)
	next := f.FollowUpTransfer{Code: e.code, StageVersion: s.StageVersion, ParticipantIDs: []string{s.OnAir[0].ID}, NewRoomName: "Second group", RequestID: "newgroup01234567"}
	w = post(PathFollowUpTransfer, uidHost, next)
	require.Equal(t, 200, w.Code, w.Body.String())
	var second f.FollowUpDestination
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &second))
	s = status(uidHost)
	next = f.FollowUpTransfer{Code: e.code, StageVersion: s.StageVersion, ParticipantIDs: []string{s.OnAir[0].ID}, RoomID: second.RoomID, RequestID: "existing01234567"}
	w = post(PathFollowUpTransfer, uidHost, next)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, 2, status(uidHost).Rooms[0].InvitedCount)
	s = status(uidHost)
	next.StageVersion = s.StageVersion
	next.ParticipantIDs = []string{s.OnAir[0].ID}
	next.RequestID = "expiredroom0123456"
	e.clock.t = e.clock.t.Add(7 * time.Hour)
	require.Empty(t, status(uidHost).Rooms)
	w = post(PathFollowUpTransfer, uidHost, next)
	require.Equal(t, 409, w.Code, w.Body.String())
	require.Equal(t, []string{uidHost}, turns.onAir)
	return responses
}

func TestFollowUpStatusRequiresOneShowCode(t *testing.T) {
	e, _ := hostBroadcastEnv(t)
	e.must(http.MethodGet, PathFollowUpStatus+"?code="+e.code, uidViewerA, "")
	for _, query := range []string{"", "room=abc", "code=" + e.code + "&room=abc", "code=" + e.code + "&code=" + e.code, "code=" + e.code + "&extra=%ZZ"} {
		resp := e.do(http.MethodGet, PathFollowUpStatus+"?"+query, uidViewerA, "")
		require.Equal(t, http.StatusBadRequest, resp.Code, query)
		require.Contains(t, resp.Body.String(), `"bad_request"`, query)
	}
}

func TestFollowUpRoutesConcealPlanningShow(t *testing.T) {
	e, _ := callInAPIEnv(t)
	cfg := e.api.options
	cfg.FollowUpMedia = new(testFollowUpMedia)
	cfg.CallInTurns = &syntheticTurns{p: &syntheticPromptPort{clock: e.clock}}
	cfg.RoomStaffAccess, cfg.RoomMemberAccess = followUpTestAuthority{}, followUpTestAuthority{}
	e.api = New(e.api.db, cfg)
	_, code := e.plan(uidOwner, "private-plan-followup")
	const roomID = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, PathFollowUpStatus + "?code=CODE", ""},
		{http.MethodPost, PathFollowUpThanks, `{"code":"CODE","message":"Private closing"}`},
		{http.MethodPost, PathFollowUpTransfer, `{"code":"CODE","stageVersion":1,"requestID":"request-0123456789","newRoomName":"Private","participantIDs":["` + roomID + `"]}`},
		{http.MethodPost, PathFollowUpEnter, `{"code":"CODE","roomID":"` + roomID + `","placementVersion":0,"deviceID":"device-0123456789"}`},
		{http.MethodPost, PathFollowUpLeave, `{"code":"CODE","roomID":"` + roomID + `","placementVersion":0}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			request := func(code string) *httptest.ResponseRecorder {
				return e.do(tc.method, strings.ReplaceAll(tc.path, "CODE", code), uidViewerA, strings.ReplaceAll(tc.body, "CODE", code))
			}
			unknown, plan := request("cccccc"), request(code)
			require.Equal(t, http.StatusNotFound, unknown.Code)
			require.Equal(t, unknown.Code, plan.Code)
			require.Equal(t, unknown.Body.String(), plan.Body.String())
			require.Equal(t, unknown.Header().Get("Cache-Control"), plan.Header().Get("Cache-Control"))
		})
	}
}
