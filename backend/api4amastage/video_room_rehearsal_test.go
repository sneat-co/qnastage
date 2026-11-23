package api4amastage

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/amastage/backend/showclock4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	rehearsalToken   = "offline-room-pass"
	rehearsalRoomURL = "https://room.example.test/offline"
	rehearsalContact = "fixture-owner-contact"
)

// The fixture asks AMAStage for eligibility as a host adapter would, then
// stands in for the room and stream providers without opening a connection.
type videoRoomRehearsal struct {
	facade        *facade4amastage.Facade
	db            dal.DB
	clock         *clock
	show          dal4amastage.ShowRef
	requestID     string
	entries       int
	admitted      facade4amastage.RoomEntryDecision
	closes        []time.Time
	starts        []facade4amastage.VideoStream
	stops         int
	terminalCalls int
	failures      []error
}

func (r *videoRoomRehearsal) EnterRoom(ctx context.Context, show dal4amastage.ShowRef, userID, requestID string) (pass facade4amastage.RoomPass, err error) {
	r.show, r.requestID = show, requestID
	r.entries++
	err = r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		decision, err := r.facade.RoomEntry(ctx, tx, show, userID)
		if err != nil {
			return err
		}
		if err := decision.Validate(); err != nil {
			return err
		}
		if !decision.Allowed {
			pass = facade4amastage.RoomPass{Outcome: facade4amastage.RoomRefused, Reason: decision.Reason}
			return nil
		}
		r.admitted = decision
		pass = facade4amastage.RoomPass{Outcome: facade4amastage.RoomAdmitted, Token: rehearsalToken,
			RoomURL: rehearsalRoomURL, ExpiresAt: decision.ValidUntil}
		return nil
	})
	return
}

func (*videoRoomRehearsal) MemberContactID(_ context.Context, space coretypes.SpaceID, userID string) (string, error) {
	if space == spaceID && userID == uidOwner {
		return rehearsalContact, nil
	}
	return "", nil
}

func (r *videoRoomRehearsal) SetRoomClose(_ context.Context, _ dal4amastage.ShowRef, at time.Time) error {
	r.closes = append(r.closes, at)
	return nil
}

func (r *videoRoomRehearsal) CloseTerminalRoom(context.Context, dal4amastage.ShowRef) (facade4amastage.TerminalRoomOutcome, error) {
	r.terminalCalls++
	return facade4amastage.TerminalRoomOutcome{State: facade4amastage.TerminalCurrentEpochClosed, Epoch: 1}, nil
}

func (r *videoRoomRehearsal) StartStream(_ context.Context, _ dal4amastage.ShowRef, stream facade4amastage.VideoStream) error {
	r.starts = append(r.starts, stream)
	return nil
}

func (r *videoRoomRehearsal) StopStream(context.Context, dal4amastage.ShowRef) error {
	r.stops++
	r.clock.t = r.clock.t.Add(3 * time.Second)
	return nil
}

func TestVideoRoomHTTPRehearsal(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	room := &videoRoomRehearsal{db: e.db, clock: e.clock}
	opts := options(e.clock, 3)
	roles := spaceRoles{uidOwner: {facade4amastage.SpaceRoleOwner}, uidAdmin: {facade4amastage.SpaceRoleAdmin}}
	opts.SpaceRoles = roles
	opts.ShowEntries, opts.Happenings = e.cal, e.cal
	opts.Room, opts.Contacts, opts.ShowRoom, opts.Streamer = room, room, room, room
	opts.TerminalRoom = room
	opts.UnpaidVideoSpaces = []coretypes.SpaceID{spaceID}
	opts.VideoFailed = func(_ dal4amastage.ShowRef, err error) { room.failures = append(room.failures, err) }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	var err error
	room.facade, err = e.api.getFacade(ctx)
	if err != nil {
		t.Fatal(err)
	}

	id, code := e.plan(uidOwner, "rq-room-rehearsal-show")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))

	// Exercise video Go-live through HTTP with fake ports; production wiring
	// and the facade's provisional timing policy are separate gates.
	e.noTick = true
	liveAt := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	e.clock.t = liveAt
	startBody := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmp://stream.example.test/live","key":"offline-fixture"}}`, spaceID, id)
	assertStartRefused := func(uid string) {
		t.Helper()
		w := e.do(http.MethodPost, "start_video_show", uid, startBody)
		if w.Code != http.StatusNotFound || w.Body.String() != `{"error":{"code":"show_not_found","message":"No show has this code."}}` {
			t.Fatalf("video Start refusal = %d %s", w.Code, w.Body)
		}
	}
	for _, uid := range []string{"", uidOutsider, uidMember} {
		assertStartRefused(uid)
	}

	if stored := e.storedShow(id); stored.State != dbo4amastage.ShowStateScheduled || stored.LiveAt != nil ||
		len(room.closes) != 0 || len(room.starts) != 0 || room.stops != 0 {
		t.Fatal("denied video Start changed show state or reached a room/stream port")
	}
	w := e.must(http.MethodPost, "start_video_show", uidAdmin, startBody)
	if w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("CDN-Cache-Control") != "" {
		t.Fatal("video Start must be private and uncacheable")
	}
	limit := showclock4amastage.IncludedLimit + showclock4amastage.WrapUp
	if len(room.closes) != 1 || !room.closes[0].Equal(liveAt.Add(limit)) ||
		len(room.starts) != 1 || room.starts[0].MaxDuration != limit {
		t.Fatal("go-live did not pass its granted deadline to both ports")
	}

	const requestID = "rq-http-room-rehearsal"
	entryBody := fmt.Sprintf(`{"code":%q,"requestID":%q}`, code, requestID)
	assertEntry := func(uid string, status int, body string) {
		t.Helper()
		w := e.do(http.MethodPost, PathRoomEnter, uid, entryBody)
		if w.Code != status || w.Body.String() != body {
			t.Fatalf("room entry as %q = %d %s, want %d %s", uid, w.Code, w.Body, status, body)
		}
		if w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("CDN-Cache-Control") != "" {
			t.Fatalf("room entry as %q returned cache headers %v", uid, w.Header())
		}
	}
	const notFound = `{"outcome":"refused","reason":"not_found"}`
	const unauthenticated = `{"error":{"code":"unauthenticated","message":"Sign in to do this."}}`
	assertEntry("", http.StatusUnauthorized, unauthenticated)
	if room.entries != 0 {
		t.Fatal("unsigned request reached the room")
	}
	assertEntry(uidOutsider, http.StatusOK, notFound)
	expiry := liveAt.Add(facade4amastage.RoomEntryTTL).Format(time.RFC3339)
	assertEntry(uidOwner, http.StatusOK, fmt.Sprintf(`{"outcome":"admitted","token":%q,"roomURL":%q,"expiresAt":%q}`, rehearsalToken, rehearsalRoomURL, expiry))
	if room.entries != 2 || room.show != (dal4amastage.ShowRef{SpaceID: spaceID, ShowID: id}) || room.requestID != requestID ||
		room.admitted.Kind != facade4amastage.RoomKindOrganizer || room.admitted.ContactID != rehearsalContact {
		t.Fatal("room gate did not receive the resolved show, request ID and organizer eligibility")
	}

	endedAt := liveAt.Add(time.Minute + 300*time.Millisecond)
	e.clock.t = endedAt
	endBody := fmt.Sprintf(`{"code":%q,"requestID":"rq-http-room-end"}`, code)
	// An administrator's already-live Start is retryable only while the
	// role port still approves the caller. Use the same caller and request.
	roles[uidAdmin] = []string{facade4amastage.SpaceRoleContributor}
	assertStartRefused(uidAdmin)
	const forbidden = `{"error":{"code":"forbidden","message":"You are not on this show's team for this action."}}`
	for _, tc := range []struct {
		uid    string
		status int
		body   string
	}{
		{uid: "", status: http.StatusUnauthorized, body: unauthenticated},
		{uid: uidOutsider, status: http.StatusForbidden, body: forbidden},
		{uid: uidAdmin, status: http.StatusForbidden, body: forbidden},
	} {
		w := e.do(http.MethodPost, PathEndShow, tc.uid, endBody)
		if w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("denied End as %q = %d %s, headers %v", tc.uid, w.Code, w.Body, w.Header())
		}
	}
	if stored := e.storedShow(id); stored.State != dbo4amastage.ShowStateLive || stored.EndedAt != nil ||
		len(room.closes) != 1 || len(room.starts) != 1 || room.stops != 0 {
		t.Fatal("denied video command changed show state or reached a room/stream port")
	}

	e.must(http.MethodPost, PathEndShow, uidOwner, endBody)
	if stored := e.storedShow(id); stored.State != dbo4amastage.ShowStateEnded || stored.EndedAt == nil || !stored.EndedAt.Equal(endedAt) {
		t.Fatal("End did not persist the terminal state and timestamp")
	}
	if len(room.closes) != 1 || room.terminalCalls != 1 || room.stops != 1 || len(room.failures) != 0 {
		t.Fatalf("End did not reconcile terminal room before the slow stop: closes=%v stops=%d failures=%v", room.closes, room.stops, room.failures)
	}
	assertEntry(uidOwner, http.StatusOK, `{"outcome":"refused","reason":"ended"}`)
	assertEntry(uidOutsider, http.StatusOK, notFound)
	if room.entries != 4 {
		t.Fatal("terminal denials did not reach the room eligibility boundary")
	}

	e.must(http.MethodPost, PathEndShow, uidOwner, endBody)
	if stored := e.storedShow(id); stored.EndedAt == nil || !stored.EndedAt.Equal(endedAt) {
		t.Fatal("late replay changed the stored end timestamp")
	}
	if len(room.closes) != 1 || room.terminalCalls != 2 || room.stops != 2 || len(room.starts) != 1 || len(room.failures) != 0 {
		t.Fatalf("late replay did not retry terminal cleanup and stop: closes=%v stops=%d failures=%v",
			room.closes, room.stops, room.failures)
	}
}
