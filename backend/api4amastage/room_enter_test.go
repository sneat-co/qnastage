package api4amastage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/sneatauth"
)

type fakeRoomGate struct {
	pass      facade4amastage.RoomPass
	got       dal4amastage.ShowRef
	requestID string
}

func (g *fakeRoomGate) EnterRoom(_ context.Context, show dal4amastage.ShowRef, _, requestID string) (facade4amastage.RoomPass, error) {
	g.got = show
	g.requestID = requestID
	return g.pass, nil
}

func roomAPI(t *testing.T, pass facade4amastage.RoomPass) (*env, *fakeRoomGate) {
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
	e, g := roomAPI(t, facade4amastage.RoomPass{Outcome: facade4amastage.RoomAdmitted, Token: "eyJ.room.sig",
		RoomURL: "https://fake.daily.test/grpt-x", ExpiresAt: exp})
	return e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-contract"}`), g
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
	e, _ := roomAPI(t, facade4amastage.RoomPass{Outcome: facade4amastage.RoomRefused, Reason: "not_found"})
	if got := e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-contract"}`).Body.String(); got != `{"outcome":"refused","reason":"not_found"}` {
		t.Errorf("refused body = %q", got)
	}
	e2, _ := roomAPI(t, facade4amastage.RoomPass{Outcome: facade4amastage.RoomPending, RetryAfter: 1500 * time.Millisecond})
	if got := e2.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e2.code+`","requestID":"rq-room-contract"}`).Body.String(); got != `{"outcome":"pending","retryAfter":2}` {
		t.Errorf("pending body = %q", got)
	}
}

func TestRoomEnterMalformedPass(t *testing.T) {
	exp := time.Date(2026, 11, 20, 18, 1, 0, 0, time.UTC)
	const diagnostic = "internal_refusal"
	for _, tc := range []struct {
		name string
		pass facade4amastage.RoomPass
	}{
		{"admitted_missing_fields", facade4amastage.RoomPass{Outcome: facade4amastage.RoomAdmitted}},
		{"admitted_with_diagnostic", facade4amastage.RoomPass{Outcome: facade4amastage.RoomAdmitted, Reason: diagnostic,
			Token: "eyJ.room.sig", RoomURL: "https://fake.daily.test/grpt-x", ExpiresAt: exp}},
		{"refused_expiry", facade4amastage.RoomPass{Outcome: facade4amastage.RoomRefused, Reason: diagnostic, ExpiresAt: exp}},
		{"refused_delay", facade4amastage.RoomPass{Outcome: facade4amastage.RoomRefused, Reason: diagnostic, RetryAfter: time.Second}},
		{"pending_reason", facade4amastage.RoomPass{Outcome: facade4amastage.RoomPending, Reason: diagnostic, RetryAfter: time.Second}},
		{"pending_expiry", facade4amastage.RoomPass{Outcome: facade4amastage.RoomPending, ExpiresAt: exp, RetryAfter: time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, g := roomAPI(t, tc.pass)
			rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-contract"}`)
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
	e, g := roomAPI(t, facade4amastage.RoomPass{Outcome: facade4amastage.RoomPending})
	if rec := e.do(http.MethodPost, PathRoomEnter, "", `{"code":"`+e.code+`","requestID":"rq-room-contract"}`); rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-contract","spaceID":"s"}`); rec.Code != http.StatusBadRequest {
		t.Fatal("an unknown field is refused", rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"ZZZZZZ","requestID":"rq-room-contract"}`); rec.Code != http.StatusNotFound {
		t.Fatal(rec.Code)
	}
	if g.got != (dal4amastage.ShowRef{}) {
		t.Fatal("the room was asked for an invalid request")
	}
	plain := newEnv(t) // no room wired
	if rec := plain.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+plain.code+`","requestID":"rq-room-contract"}`); rec.Code != http.StatusServiceUnavailable || rec.Body.String() != roomUnavailableBody {
		t.Errorf("response = %d %s, want 503 %s", rec.Code, rec.Body, roomUnavailableBody)
	}
}

func TestRoomEnterRequestIDBounds(t *testing.T) {
	e, g := roomAPI(t, facade4amastage.RoomPass{Outcome: facade4amastage.RoomPending})
	const badRequestBody = `{"error":{"code":"bad_request","message":"The request is not valid."}}`
	for _, tc := range []struct {
		name   string
		id     string
		status int
	}{
		{"empty", "", http.StatusBadRequest},
		{"15 bytes", strings.Repeat("r", 15), http.StatusBadRequest},
		{"65 bytes", strings.Repeat("r", 65), http.StatusBadRequest},
		{"128 bytes", strings.Repeat("r", 128), http.StatusBadRequest},
		{"unicode", strings.Repeat("r", 15) + "é", http.StatusBadRequest},
		{"slash", strings.Repeat("r", 15) + "/", http.StatusBadRequest},
		{"space", strings.Repeat("r", 15) + " ", http.StatusBadRequest},
		{"UUID", "a2f5361b-693c-4e4c-8350-3391c4ce6c80", http.StatusOK},
		{"16 bytes", "Abcdefghijk-12_3", http.StatusOK},
		{"64 bytes", strings.Repeat("Aa0_-234", 8), http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g.requestID, g.got = "", dal4amastage.ShowRef{}
			rec := e.do(http.MethodPost, PathRoomEnter, uidHost, fmt.Sprintf(`{"code":%q,"requestID":%q}`, e.code, tc.id))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.status == http.StatusOK {
				if g.requestID != tc.id || g.got != testShow {
					t.Fatalf("room received %q for %v, want %q for %v", g.requestID, g.got, tc.id, testShow)
				}
				return
			}
			if g.got != (dal4amastage.ShowRef{}) || g.requestID != "" {
				t.Fatal("an invalid request ID reached the room")
			}
			if rec.Body.String() != badRequestBody || rec.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("response = %q, Cache-Control = %q", rec.Body.String(), rec.Header().Get("Cache-Control"))
			}
		})
	}
	// With both fields invalid, the request-ID check still wins over show lookup.
	rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"ZZZZZZ","requestID":"short"}`)
	if rec.Code != http.StatusBadRequest || rec.Body.String() != badRequestBody {
		t.Fatalf("invalid ID with unknown code: response = %d %s", rec.Code, rec.Body.String())
	}
}

// room_enter classifies the sign-in, so a demo's opener can be a full one.
func TestRoomEnterClassifiesFullSignIn(t *testing.T) {
	e := newEnv(t)
	g := &fakeRoomGate{pass: facade4amastage.RoomPass{Outcome: facade4amastage.RoomRefused, Reason: "not_found"}}
	o := options(e.clock, 2)
	o.ShowEntries, o.Happenings, o.Room = e.cal, e.cal, g
	asked := 0
	o.FullSignIn = func(*sneatauth.Token) bool { asked++; return true }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-contract"}`)
	if asked != 1 {
		t.Fatal("the room entry did not classify the sign-in", asked)
	}
}
