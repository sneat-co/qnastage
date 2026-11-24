package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// fakeGate stands in for the host's in-process Meetingus room.
type fakeGate struct {
	pass RoomPass
	err  error
	got  []string
}

func (g *fakeGate) EnterRoom(_ context.Context, show dal4qnastage.ShowRef, userID, requestID string) (RoomPass, error) {
	g.got = append(g.got, string(show.SpaceID)+"/"+show.ShowID+"/"+userID+"/"+requestID)
	return g.pass, g.err
}

var admitted = RoomPass{Outcome: RoomAdmitted, Token: "eyJ.room.sig", RoomURL: "https://fake.daily.test/grpt-x",
	ExpiresAt: time.Date(2026, 11, 20, 18, 1, 0, 0, time.UTC)}

const roomRequestIDForTest = "rq-room-contract"

func roomCodeEnv(t *testing.T, g RoomGate) (*env, *Facade, string) {
	t.Helper()
	e := newEnv(t)
	s := e.createShow()
	f := newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), Room: g})
	return e, f, s.Code
}

func TestRoomPassValidate(t *testing.T) {
	good := []RoomPass{
		admitted,
		{Outcome: RoomRefused, Reason: "not_found"},
		{Outcome: RoomRefused, Reason: strings.Repeat("r", MaxRoomReasonBytes)},
		{Outcome: RoomPending},
		{Outcome: RoomPending, RetryAfter: time.Second},
		{Outcome: RoomPending, RetryAfter: MaxRoomRetryAfter},
	}
	for _, p := range good {
		if err := p.Validate(); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	noToken, noURL, noExp, refusedToken := admitted, admitted, admitted, RoomPass{Outcome: RoomRefused, Reason: "x", Token: "t"}
	noToken.Token, noURL.RoomURL, noExp.ExpiresAt = "", "", time.Time{}
	bad := []RoomPass{{}, {Outcome: "maybe"}, noToken, noURL, noExp, refusedToken, {Outcome: RoomRefused},
		{Outcome: RoomRefused, Reason: strings.Repeat("r", MaxRoomReasonBytes+1)},
		{Outcome: RoomPending, RetryAfter: MaxRoomRetryAfter + time.Second}, {Outcome: RoomPending, RetryAfter: -time.Second}}
	for _, p := range bad {
		if err := p.Validate(); !errors.Is(err, ErrInvalidRoomPass) {
			t.Errorf("%+v accepted: %v", p, err)
		}
	}
}

func TestRoomPassValidateMixedShapes(t *testing.T) {
	for _, tc := range []struct {
		name string
		pass RoomPass
	}{
		{"refused_expiry", RoomPass{Outcome: RoomRefused, Reason: "not_found", ExpiresAt: admitted.ExpiresAt}},
		{"refused_delay", RoomPass{Outcome: RoomRefused, Reason: "not_found", RetryAfter: time.Second}},
		{"pending_reason", RoomPass{Outcome: RoomPending, RetryAfter: time.Second, Reason: "not_found"}},
		{"pending_expiry", RoomPass{Outcome: RoomPending, RetryAfter: time.Second, ExpiresAt: admitted.ExpiresAt}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.pass.Validate(); !errors.Is(err, ErrInvalidRoomPass) {
				t.Fatalf("Validate() = %v, want %v", err, ErrInvalidRoomPass)
			}
		})
	}
}

// The token never shows in logs or %v.
func TestRoomTokenIsRedacted(t *testing.T) {
	s := fmt.Sprintf("%v %+v %#v %s", admitted, admitted, admitted.Token, admitted.Token)
	if strings.Contains(s, "eyJ.room.sig") || admitted.Token.Reveal() != "eyJ.room.sig" {
		t.Fatal(s)
	}
}

// The code is resolved server-side; the room gets the show; the caller gets
// the pass and nothing that names the Space or the show.
func TestEnterRoomByCode(t *testing.T) {
	g := &fakeGate{pass: admitted}
	_, f, code := roomCodeEnv(t, g)
	p, err := f.EnterRoomByCode(context.Background(), hostUser, RoomEnterByCodeRequest{Code: code, RequestID: roomRequestIDForTest})
	if err != nil || *p != admitted {
		t.Fatal(p, err)
	}
	if len(g.got) != 1 || !strings.HasSuffix(g.got[0], "/"+hostUser.UserID+"/"+roomRequestIDForTest) || !strings.HasPrefix(g.got[0], "space1/") {
		t.Fatal(g.got)
	}
}

func TestEnterRoomByCodeRefusals(t *testing.T) {
	ctx := context.Background()
	g := &fakeGate{pass: admitted}
	_, f, code := roomCodeEnv(t, g)
	if _, err := f.EnterRoomByCode(ctx, Caller{}, RoomEnterByCodeRequest{Code: code, RequestID: roomRequestIDForTest}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
	for _, rid := range []string{"", strings.Repeat("r", 15), strings.Repeat("r", 65)} {
		if _, err := f.EnterRoomByCode(ctx, hostUser, RoomEnterByCodeRequest{Code: code, RequestID: rid}); !errors.Is(err, ErrBadRequest) {
			t.Fatal(rid, err)
		}
	}
	if _, err := f.EnterRoomByCode(ctx, hostUser, RoomEnterByCodeRequest{Code: "ZZZZZZ", RequestID: roomRequestIDForTest}); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	if len(g.got) != 0 {
		t.Fatal("the room was asked for a refused request")
	}
	down := errors.New("room down")
	g.err = down
	if _, err := f.EnterRoomByCode(ctx, hostUser, RoomEnterByCodeRequest{Code: code, RequestID: roomRequestIDForTest}); !errors.Is(err, down) {
		t.Fatal(err)
	}
	g.err, g.pass = nil, RoomPass{Outcome: RoomAdmitted} // a malformed pass from the room: fail closed
	if _, err := f.EnterRoomByCode(ctx, hostUser, RoomEnterByCodeRequest{Code: code, RequestID: roomRequestIDForTest}); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal(err)
	}
	e := newEnv(t)
	noRoom := newFacade(e.db, Options{Now: e.clock.now})
	if _, err := noRoom.EnterRoomByCode(ctx, hostUser, RoomEnterByCodeRequest{Code: code, RequestID: roomRequestIDForTest}); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal(err)
	}
}
