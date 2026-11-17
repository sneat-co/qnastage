package facade4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
)

// rehearsalRoomGate connects the two AskStage entry points inside one test.
// It uses the real eligibility decision and a synthetic provider pass.
type rehearsalRoomGate struct {
	facade     *Facade
	admissions int
}

func TestEndVideoSlowStopPreservesRoomRetime(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(time.Minute + 300*time.Millisecond)
	v.stream.beforeStop = func() { v.clock.t = v.clock.t.Add(3 * time.Second) }

	ended, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || ended == nil || ended.EndedAt == nil || ended.State != dbo4askstage.ShowStateEnded {
		t.Fatalf("End = %v, %v", ended, err)
	}
	wantClose := friStart.Add(time.Minute + 2*time.Second)
	if len(v.room.closes) != 2 || !v.room.closes[1].Equal(wantClose) || v.stream.stops != 1 || len(v.failed) != 0 {
		t.Fatalf("first End must retime at %v before the slow stop: closes = %v, stops = %d, failures = %v",
			wantClose, v.room.closes, v.stream.stops, v.failed)
	}

	replay, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || replay == nil || replay.EndedAt == nil || !replay.EndedAt.Equal(*ended.EndedAt) {
		t.Fatalf("late End = %v, %v", replay, err)
	}
	if v.stream.stops != 2 || len(v.room.closes) != 2 || len(v.stream.starts) != 1 {
		t.Fatalf("late End must stop again without retiming or restarting: closes = %v, stops = %d, starts = %d",
			v.room.closes, v.stream.stops, len(v.stream.starts))
	}
	if len(v.failed) != 1 || !errors.Is(v.failed[0], errTerminalRoomCloseUnconfirmed) {
		t.Fatalf("late End must report an unconfirmed room close: %v", v.failed)
	}
}

func TestEndVideoCleanupFailuresAreIndependent(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("cleanup failed")
	for _, tc := range []struct {
		name    string
		roomErr error
		stopErr error
	}{
		{name: "retime fails", roomErr: failure},
		{name: "stop fails", stopErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newVideoEnv(t)
			if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
				t.Fatal(err)
			}
			v.clock.t = friStart.Add(time.Minute)
			v.room.err, v.stream.err = tc.roomErr, tc.stopErr
			v.f.videoFailed = func(_ dal4askstage.ShowRef, err error) {
				if len(v.room.closes) != 2 || v.stream.stops != 1 {
					t.Fatal("cleanup was reported before both ports had been attempted")
				}
				v.failed = append(v.failed, err)
			}
			ended, err := v.f.EndShow(ctx, hostUser, v.show)
			if err != nil || ended == nil || ended.State != dbo4askstage.ShowStateEnded {
				t.Fatalf("End = %v, %v", ended, err)
			}
			if len(v.failed) != 1 || !errors.Is(v.failed[0], failure) {
				t.Fatalf("expected one cleanup failure, got %v", v.failed)
			}
		})
	}
}

func TestEndVideoRetryAfterRoomDeadline(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(time.Minute)
	stopFailure := errors.New("stop failed")
	roomFailure := errors.New("room retime failed")
	v.stream.err, v.room.err = stopFailure, roomFailure
	ended, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || ended == nil || ended.EndedAt == nil {
		t.Fatalf("End = %v, %v", ended, err)
	}
	if len(v.failed) != 2 || !errors.Is(v.failed[0], stopFailure) || !errors.Is(v.failed[1], roomFailure) {
		t.Fatalf("initial cleanup failures = %v", v.failed)
	}
	v.clock.t = v.clock.t.Add(2 * time.Second)
	v.stream.err, v.room.err = nil, nil
	repeated, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || repeated == nil || repeated.EndedAt == nil || !repeated.EndedAt.Equal(*ended.EndedAt) {
		t.Fatalf("late End = %v, %v", repeated, err)
	}
	if v.stream.stops != 2 || len(v.stream.starts) != 1 || len(v.room.closes) != 2 {
		t.Fatal("late replay must retry stop and avoid issuing an expired or extended room retime")
	}
	if len(v.failed) != 3 || !errors.Is(v.failed[2], errTerminalRoomCloseUnconfirmed) {
		t.Fatalf("late replay must surface unconfirmed room closure: %v", v.failed)
	}
}

func TestEndVideoStopDoesNotDependOnRoomPort(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	v.f.showRoom = nil
	if _, err := v.f.EndShow(ctx, hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	if v.stream.stops != 1 || len(v.room.closes) != 1 {
		t.Fatal("a missing room port blocked the stream stop")
	}
	v.f.showRoom, v.f.streamer = v.room, nil
	incomplete := v.stored()
	incomplete.EndedAt = nil
	unlock, err := v.f.videoOps.acquire(ctx, v.show)
	if err != nil {
		t.Fatal(err)
	}
	failures := v.f.endVideo(ctx, v.show, incomplete)
	unlock()
	if len(v.room.closes) != 1 || len(v.failed) != 0 || len(failures) != 1 || !errors.Is(failures[0], errTerminalRoomCloseUnconfirmed) {
		t.Fatal("a missing terminal timestamp must surface an unconfirmed room close")
	}
}

func (g *rehearsalRoomGate) EnterRoom(ctx context.Context, show dal4askstage.ShowRef, userID, _ string) (pass RoomPass, err error) {
	err = g.facade.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		decision, err := g.facade.RoomEntry(ctx, tx, show, userID)
		if err != nil {
			return err
		}
		if err := decision.Validate(); err != nil {
			return err
		}
		if !decision.Allowed {
			pass = RoomPass{Outcome: RoomRefused, Reason: decision.Reason}
			return nil
		}
		g.admissions++
		pass = admitted
		pass.ExpiresAt = decision.ValidUntil
		return nil
	})
	return
}

func TestOfflineVideoRoomRehearsal(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	gate := &rehearsalRoomGate{facade: v.f}
	v.f.room = gate
	v.f.contacts = allContacts()
	spaceRoles := defaultSpaceRoles()
	spaceRoles.roles[hostUser.UserID] = []string{"member"}
	v.f.spaceRoles = spaceRoles

	roomRequest := RoomEnterByCodeRequest{Code: v.code, RequestID: "rehearsal-entry-1"}
	pass, err := v.f.EnterRoomByCode(ctx, viewer1, roomRequest)
	if err != nil || pass == nil || pass.Outcome != RoomRefused || pass.Reason != RoomRefusedNotFound || gate.admissions != 0 {
		t.Fatalf("ineligible viewer entry = %v, %v; admission calls = %d", pass, err, gate.admissions)
	}
	pass, err = v.f.EnterRoomByCode(ctx, hostUser, roomRequest)
	if err != nil || pass == nil || pass.Outcome != RoomAdmitted || gate.admissions != 1 {
		t.Fatalf("host entry = %v, %v; admission calls = %d", pass, err, gate.admissions)
	}
	if want := v.clock.t.Add(RoomEntryTTL); !pass.ExpiresAt.Equal(want) {
		t.Fatalf("host pass expiry = %v, want %v", pass.ExpiresAt, want)
	}

	started, err := v.f.StartVideoShow(ctx, organiser, v.req())
	if err != nil || started == nil || started.State != dbo4askstage.ShowStateLive {
		t.Fatalf("go-live = %v, %v", started, err)
	}
	limit := showclock4askstage.IncludedLimit + showclock4askstage.WrapUp
	if len(v.stream.starts) != 1 || v.stream.starts[0].MaxDuration != limit ||
		len(v.room.closes) != 1 || !v.room.closes[0].Equal(friStart.Add(limit)) {
		t.Fatal("go-live did not propagate the granted deadline")
	}

	v.clock.t = friStart.Add(30 * time.Minute)
	ended, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || ended == nil || ended.State != dbo4askstage.ShowStateEnded || ended.EndedAt == nil {
		t.Fatalf("End = %v, %v", ended, err)
	}
	v.clock.t = v.clock.t.Add(time.Second)
	repeated, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || repeated == nil || repeated.EndedAt == nil || !repeated.EndedAt.Equal(*ended.EndedAt) {
		t.Fatalf("repeated End changed the original end = %v, %v", repeated, err)
	}
	if len(v.room.closes) != 3 || !v.room.closes[1].Before(v.room.closes[0]) ||
		!v.room.closes[2].Equal(v.room.closes[1]) || v.stream.stops != 2 || len(v.stream.starts) != 1 {
		t.Fatal("End and its replay must request cleanup without restarting the stream")
	}
	pass, err = v.f.EnterRoomByCode(ctx, hostUser, roomRequest)
	if err != nil || pass == nil || pass.Outcome != RoomRefused || pass.Reason != RoomRefusedEnded || gate.admissions != 1 {
		t.Fatalf("post-End host entry = %v, %v; admission calls = %d", pass, err, gate.admissions)
	}
}
