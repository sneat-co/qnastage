package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	rehearsalToken   = "offline-room-pass"
	rehearsalRoomURL = "https://room.example.test/offline"
	rehearsalContact = "fixture-owner-contact"
)

// The fixture asks AskStage for eligibility as a host adapter would, then
// stands in for the room and stream providers without opening a connection.
type videoRoomRehearsal struct {
	facade    *facade4askstage.Facade
	db        dal.DB
	clock     *clock
	show      dal4askstage.ShowRef
	requestID string
	entries   int
	admitted  facade4askstage.RoomEntryDecision
	closes    []time.Time
	starts    []facade4askstage.VideoStream
	stops     int
	failures  []error
}

func (r *videoRoomRehearsal) EnterRoom(ctx context.Context, show dal4askstage.ShowRef, userID, requestID string) (pass facade4askstage.RoomPass, err error) {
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
			pass = facade4askstage.RoomPass{Outcome: facade4askstage.RoomRefused, Reason: decision.Reason}
			return nil
		}
		r.admitted = decision
		pass = facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted, Token: rehearsalToken,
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

func (r *videoRoomRehearsal) SetRoomClose(_ context.Context, _ dal4askstage.ShowRef, at time.Time) error {
	r.closes = append(r.closes, at)
	return nil
}

func (r *videoRoomRehearsal) StartStream(_ context.Context, _ dal4askstage.ShowRef, stream facade4askstage.VideoStream) error {
	r.starts = append(r.starts, stream)
	return nil
}

func (r *videoRoomRehearsal) StopStream(context.Context, dal4askstage.ShowRef) error {
	r.stops++
	r.clock.t = r.clock.t.Add(3 * time.Second)
	return nil
}

func TestVideoRoomHTTPRehearsal(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	room := &videoRoomRehearsal{db: e.db, clock: e.clock}
	opts := options(e.clock, 3)
	opts.ShowEntries, opts.Happenings = e.cal, e.cal
	opts.Room, opts.Contacts, opts.ShowRoom, opts.Streamer = room, room, room, room
	opts.UnpaidVideoSpaces = []coretypes.SpaceID{spaceID}
	opts.VideoFailed = func(_ dal4askstage.ShowRef, err error) { room.failures = append(room.failures, err) }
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

	// Go-live's video command is available through the facade. Room entry
	// and End go through the same API instance and its per-instance facade.
	e.noTick = true
	liveAt := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	e.clock.t = liveAt
	owner := facade4askstage.Caller{UserID: uidOwner}
	startReq := facade4askstage.VideoStartRequest{
		ShowRequest: facade4askstage.ShowRequest{SpaceID: spaceID, ShowID: id},
		Target:      facade4askstage.StreamTarget{URL: "rtmp://stream.example.test/live", Key: "offline-fixture"},
	}
	if _, err := room.facade.StartVideoShow(ctx, owner, startReq); err != nil {
		t.Fatal(err)
	}
	limit := showclock4askstage.IncludedLimit + showclock4askstage.WrapUp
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
	assertEntry("", http.StatusUnauthorized, `{"error":{"code":"unauthenticated","message":"Sign in to do this."}}`)
	if room.entries != 0 {
		t.Fatal("unsigned request reached the room")
	}
	assertEntry(uidOutsider, http.StatusOK, notFound)
	expiry := liveAt.Add(facade4askstage.RoomEntryTTL).Format(time.RFC3339)
	assertEntry(uidOwner, http.StatusOK, fmt.Sprintf(`{"outcome":"admitted","token":%q,"roomURL":%q,"expiresAt":%q}`, rehearsalToken, rehearsalRoomURL, expiry))
	if room.entries != 2 || room.show != (dal4askstage.ShowRef{SpaceID: spaceID, ShowID: id}) || room.requestID != requestID ||
		room.admitted.Kind != facade4askstage.RoomKindOrganizer || room.admitted.ContactID != rehearsalContact {
		t.Fatal("room gate did not receive the resolved show, request ID and organizer eligibility")
	}

	endedAt := liveAt.Add(time.Minute + 300*time.Millisecond)
	e.clock.t = endedAt
	endBody := fmt.Sprintf(`{"code":%q,"requestID":"rq-http-room-end"}`, code)
	e.must(http.MethodPost, PathEndShow, uidOwner, endBody)
	wantClose := endedAt.Truncate(time.Second).Add(2 * time.Second)
	if stored := e.storedShow(id); stored.State != dbo4askstage.ShowStateEnded || stored.EndedAt == nil || !stored.EndedAt.Equal(endedAt) {
		t.Fatal("End did not persist the terminal state and timestamp")
	}
	if len(room.closes) != 2 || !room.closes[1].Equal(wantClose) || room.stops != 1 || len(room.failures) != 0 {
		t.Fatalf("End did not retime before the slow stop: closes=%v stops=%d failures=%v", room.closes, room.stops, room.failures)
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
	if len(room.closes) != 2 || room.stops != 2 || len(room.starts) != 1 || len(room.failures) != 1 {
		t.Fatalf("late replay did not retry only the stop and report unconfirmed closure: closes=%v stops=%d failures=%v",
			room.closes, room.stops, room.failures)
	}
}
