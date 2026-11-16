package facade4askstage

import (
	"context"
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

	roomRequest := RoomEnterByCodeRequest{Code: v.code, RequestID: "rehearsal-entry"}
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
		v.stream.stops != 2 || len(v.stream.starts) != 1 {
		t.Fatal("End and its replay must request cleanup without restarting the stream")
	}
	// The draft computes a fresh room expiry on retry. Production terminal
	// cleanup still needs a close operation that cannot move the deadline out.
	pass, err = v.f.EnterRoomByCode(ctx, hostUser, roomRequest)
	if err != nil || pass == nil || pass.Outcome != RoomRefused || pass.Reason != RoomRefusedEnded || gate.admissions != 1 {
		t.Fatalf("post-End host entry = %v, %v; admission calls = %d", pass, err, gate.admissions)
	}
}
