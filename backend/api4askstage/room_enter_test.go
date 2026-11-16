package api4askstage

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

type fakeRoomGate struct {
	pass facade4askstage.RoomPass
	got  dal4askstage.ShowRef
}

func (g *fakeRoomGate) EnterRoom(_ context.Context, show dal4askstage.ShowRef, _, _ string) (facade4askstage.RoomPass, error) {
	g.got = show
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

func TestRoomEnterAdmitted(t *testing.T) {
	exp := time.Date(2026, 11, 20, 18, 1, 0, 0, time.UTC)
	e, g := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted, Token: "eyJ.room.sig",
		RoomURL: "https://fake.daily.test/grpt-x", ExpiresAt: exp})
	rec := e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`)
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["outcome"] != "admitted" || got["token"] != "eyJ.room.sig" || got["roomURL"] != "https://fake.daily.test/grpt-x" ||
		got["expiresAt"] != "2026-11-20T18:01:00Z" || len(got) != 4 {
		t.Fatal(got)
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
	if b := strings.TrimSpace(e.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`).Body.String()); b != `{"outcome":"refused","reason":"not_found"}` {
		t.Fatalf("%q", b)
	}
	e2, _ := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomPending, RetryAfter: 1500 * time.Millisecond})
	var got map[string]any
	if err := json.Unmarshal(e2.must(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e2.code+`","requestID":"rq-room-1"}`).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["outcome"] != "pending" || got["retryAfter"] != float64(2) {
		t.Fatal(got)
	}
}

func TestRoomEnterErrors(t *testing.T) {
	e, _ := roomAPI(t, facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted}) // a malformed pass
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, "", `{"code":"`+e.code+`","requestID":"rq-room-1"}`); rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+e.code+`","requestID":"rq-room-1","spaceID":"s"}`); rec.Code != http.StatusBadRequest {
		t.Fatal("an unknown field is refused", rec.Code)
	}
	if rec := e.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"ZZZZZZ","requestID":"rq-room-1"}`); rec.Code != http.StatusNotFound {
		t.Fatal(rec.Code)
	}
	plain := newEnv(t) // no room wired
	if rec := plain.do(http.MethodPost, PathRoomEnter, uidHost, `{"code":"`+plain.code+`","requestID":"rq-room-1"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatal(rec.Code)
	}
}
