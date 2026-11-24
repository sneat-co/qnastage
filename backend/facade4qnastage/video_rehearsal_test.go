package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showclock4qnastage"
)

// rehearsalRoomGate connects the two QnAStage entry points inside one test.
// It uses the real eligibility decision and a synthetic provider pass.
type rehearsalRoomGate struct {
	facade     *Facade
	admissions int
}

func TestEndVideoSlowStopPreservesTerminalRetry(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(time.Minute + 300*time.Millisecond)
	v.stream.beforeStop = func() { v.clock.t = v.clock.t.Add(3 * time.Second) }
	ended, err := v.f.EndShow(t.Context(), hostUser, v.show)
	if err != nil || ended.EndedAt == nil {
		t.Fatal(ended, err)
	}
	repeated, err := v.f.EndShow(t.Context(), hostUser, v.show)
	if err != nil || !repeated.EndedAt.Equal(*ended.EndedAt) || v.room.terminalCalls != 2 || len(v.room.closes) != 1 || v.stream.stops != 2 || len(v.failed) != 0 {
		t.Fatal(repeated, err, v.failed)
	}
}
func TestEndVideoCleanupFailuresAreIndependent(t *testing.T) {
	failure := errors.New("cleanup failed")
	for _, which := range []string{"room", "stop"} {
		t.Run(which, func(t *testing.T) {
			v := newVideoEnv(t)
			if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
				t.Fatal(err)
			}
			v.clock.tick()
			if which == "room" {
				v.room.err = failure
			} else {
				v.stream.err = failure
			}
			v.f.videoFailed = func(_ dal4qnastage.ShowRef, err error) {
				if v.room.terminalCalls != 1 || v.stream.stops != 1 {
					t.Fatal("reported before both ports")
				}
				v.failed = append(v.failed, err)
			}
			if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil || len(v.failed) != 1 || !errors.Is(v.failed[0], failure) {
				t.Fatal(err, v.failed)
			}
		})
	}
}
func TestEndVideoRetryAfterRoomDeadline(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	v.stream.err = errors.New("stop")
	v.room.err = errors.New("room")
	ended, err := v.f.EndShow(t.Context(), hostUser, v.show)
	if err != nil || len(v.failed) != 2 {
		t.Fatal(err, v.failed)
	}
	v.clock.t = v.clock.t.Add(time.Hour)
	v.stream.err = nil
	v.room.err = nil
	repeated, err := v.f.EndShow(t.Context(), hostUser, v.show)
	if err != nil || !repeated.EndedAt.Equal(*ended.EndedAt) || v.room.terminalCalls != 2 || len(v.room.closes) != 1 || v.stream.stops != 2 || len(v.failed) != 2 {
		t.Fatal(err, v.failed)
	}
}
func TestEndVideoStopDoesNotDependOnRoomPort(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	v.f.terminalRoom = nil
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil || v.stream.stops != 1 || len(v.failed) != 1 || !errors.Is(v.failed[0], ErrRoomUnavailable) || v.room.terminalCalls != 0 || len(v.room.closes) != 1 {
		t.Fatal(err, v.failed)
	}
	v.f.terminalRoom = v.room
	v.f.streamer = nil
	incomplete := v.stored()
	incomplete.EndedAt = nil
	unlock, err := v.f.videoOps.acquire(t.Context(), v.show)
	if err != nil {
		t.Fatal(err)
	}
	failures := v.f.endVideo(t.Context(), v.show, incomplete)
	unlock()
	if len(failures) != 0 || v.room.terminalCalls != 1 || len(v.room.closes) != 1 {
		t.Fatal("terminal owner verifies stored state, no timestamp invented", failures)
	}
}

func (g *rehearsalRoomGate) EnterRoom(ctx context.Context, show dal4qnastage.ShowRef, userID, _ string) (pass RoomPass, err error) {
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
	if err != nil || started == nil || started.State != dbo4qnastage.ShowStateLive {
		t.Fatalf("go-live = %v, %v", started, err)
	}
	limit := showclock4qnastage.IncludedLimit + showclock4qnastage.WrapUp
	if len(v.stream.starts) != 1 || v.stream.starts[0].MaxDuration != limit ||
		len(v.room.closes) != 1 || !v.room.closes[0].Equal(friStart.Add(limit)) {
		t.Fatal("go-live did not propagate the granted deadline")
	}

	v.clock.t = friStart.Add(30 * time.Minute)
	ended, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || ended == nil || ended.State != dbo4qnastage.ShowStateEnded || ended.EndedAt == nil {
		t.Fatalf("End = %v, %v", ended, err)
	}
	v.clock.t = v.clock.t.Add(time.Second)
	repeated, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || repeated == nil || repeated.EndedAt == nil || !repeated.EndedAt.Equal(*ended.EndedAt) {
		t.Fatalf("repeated End changed the original end = %v, %v", repeated, err)
	}
	if len(v.room.closes) != 1 || v.room.terminalCalls != 2 || v.stream.stops != 2 || len(v.stream.starts) != 1 {
		t.Fatal("End and its replay must request cleanup without restarting the stream")
	}
	pass, err = v.f.EnterRoomByCode(ctx, hostUser, roomRequest)
	if err != nil || pass == nil || pass.Outcome != RoomRefused || pass.Reason != RoomRefusedEnded || gate.admissions != 1 {
		t.Fatalf("post-End host entry = %v, %v; admission calls = %d", pass, err, gate.admissions)
	}
}
