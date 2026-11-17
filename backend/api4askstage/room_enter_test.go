package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

type fakeRoomGate struct {
	pass      facade4askstage.RoomPass
	got       dal4askstage.ShowRef
	requestID string
}

func (g *fakeRoomGate) EnterRoom(_ context.Context, show dal4askstage.ShowRef, _, requestID string) (facade4askstage.RoomPass, error) {
	g.got = show
	g.requestID = requestID
	return g.pass, nil
}

func roomAPI(t *testing.T, pass facade4askstage.RoomPass) (*env, *fakeRoomGate) {
	t.Helper()
	e := newEnv(t)
	g := &fakeRoomGate{pass: pass}
	o := options(e.clock, 2)
	o.ShowEntries, o.Happenings, o.Room = e.cal, e.cal, g
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e, g
}

const roomUnavailableBody = `{"error":{"code":"unavailable","message":"The service is not available; try again later."}}`

func admittedRoomEntry(t *testing.T) (*httptest.ResponseRecorder, *fakeRoomGate) {
	t.Helper()
	exp := time.Date(2026, 11, 20, 19, 1, 0, 0, time.FixedZone("UTC+1", 3600))
	e, g := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted, Token: "eyJ.room.sig",
		RoomURL: "https://fake.daily.test/grpt-x", ExpiresAt: exp})
	return e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`), g
}

func TestRoomEnterAdmitted(t *testing.T) {
	rec, g := admittedRoomEntry(t)
	const want = `{"outcome":"admitted","token":"eyJ.room.sig","roomURL":"https://fake.daily.test/grpt-x","expiresAt":"2026-11-20T18:01:00Z"}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if g.got != testShow {
		t.Fatal("the room was not asked for the code's show", g.got)
	}
	body := rec.Body.String()
	if strings.Contains(body, string(spaceID)) || strings.Contains(body, showID) {
		t.Fatal("the answer names the Space or the show:", body)
	}
}

func TestRoomEnterRefusedAndPending(t *testing.T) {
	e, _ := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomRefused, Reason: "not_found"})
	if got := e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`).Body.String(); got != `{"outcome":"refused","reason":"not_found"}` {
		t.Errorf("refused body = %q", got)
	}
	e2, _ := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending, RetryAfter: 1500 * time.Millisecond})
	if got := e2.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e2.code+`","requestID":"rq-room-1"}`).Body.String(); got != `{"outcome":"pending","retryAfter":2}` {
		t.Errorf("pending body = %q", got)
	}
}

func TestRoomEnterMalformedPass(t *testing.T) {
	exp := time.Date(2026, 11, 20, 18, 1, 0, 0, time.UTC)
	const diagnostic = "internal_refusal"
	for _, tc := range []struct {
		name string
		pass facade4askstage.RoomPass
	}{
		{"admitted_missing_fields", facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted}},
		{"admitted_with_diagnostic", facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted, Reason: diagnostic,
			Token: "eyJ.room.sig", RoomURL: "https://fake.daily.test/grpt-x", ExpiresAt: exp}},
		{"refused_expiry", facade4askstage.RoomPass{Outcome: facade4askstage.RoomRefused, Reason: diagnostic, ExpiresAt: exp}},
		{"refused_delay", facade4askstage.RoomPass{Outcome: facade4askstage.RoomRefused, Reason: diagnostic, RetryAfter: time.Second}},
		{"pending_reason", facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending, Reason: diagnostic, RetryAfter: time.Second}},
		{"pending_expiry", facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending, ExpiresAt: exp, RetryAfter: time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, g := roomAPI(t, tc.pass)
			rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`)
			if g.got != testShow {
				t.Fatalf("room received show %v, want %v", g.got, testShow)
			}
			// Compare the entire body so credentials, URLs, private IDs and port diagnostics cannot slip into the error.
			if rec.Code != http.StatusServiceUnavailable || rec.Body.String() != roomUnavailableBody {
				t.Errorf("response = %d %s, want 503 %s", rec.Code, rec.Body, roomUnavailableBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Errorf("Cache-Control = %q, want private, no-store", got)
			}
			if got := rec.Header().Get("CDN-Cache-Control"); got != "" {
				t.Errorf("CDN-Cache-Control = %q, want no CDN cache policy", got)
			}
		})
	}
}

func TestRoomEnterErrors(t *testing.T) {
	e, g := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending})
	if rec := e.do(http.MethodPost, PathRoomEnter, "", `{"code":"`+e.code+`","requestID":"rq-room-1"}`); rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1","spaceID":"s"}`); rec.Code != http.StatusBadRequest {
		t.Fatal("an unknown field is refused", rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"ZZZZZZ","requestID":"rq-room-1"}`); rec.Code != http.StatusNotFound {
		t.Fatal(rec.Code)
	}
	if g.got != (dal4askstage.ShowRef{}) {
		t.Fatal("the room was asked for an invalid request")
	}
	plain := newEnv(t) // no room wired
	if rec := plain.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+plain.code+`","requestID":"rq-room-1"}`); rec.Code != http.StatusServiceUnavailable || rec.Body.String() != roomUnavailableBody {
		t.Errorf("response = %d %s, want 503 %s", rec.Code, rec.Body, roomUnavailableBody)
	}
}

func TestRoomEnterRequestIDBounds(t *testing.T) {
	e, g := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending})
	const max = facade4askstage.MaxRequestIDBytes
	for _, tc := range []struct {
		size   int
		status int
	}{
		{0, http.StatusBadRequest},
		{max + 1, http.StatusBadRequest},
		{1, http.StatusOK},
		{max, http.StatusOK},
	} {
		id := strings.Repeat("r", tc.size)
		g.requestID = ""
		rec := e.do(http.MethodPost, PathRoomEnter, uidHost, fmt.Sprintf(`{"code":%q,"requestID":%q}`, e.code, id))
		if rec.Code != tc.status {
			t.Errorf("request ID of %d bytes: status = %d, want %d", tc.size, rec.Code, tc.status)
		}
		wantID := ""
		if tc.status == http.StatusOK {
			wantID = id
		}
		if g.requestID != wantID {
			t.Errorf("request ID of %d bytes: room received %q, want %q", tc.size, g.requestID, wantID)
		}
	}
}
