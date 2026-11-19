//go:build emulator

package emulatortest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// demoSpaceRoles: u_org owns space1, u_two owns space2.
type demoSpaceRoles struct{}

func (demoSpaceRoles) SpaceRoles(_ context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error) {
	if (spaceID == "space1" && userID == organiser.UserID) || (spaceID == "space2" && userID == "u_two") {
		return []string{facade4askstage.SpaceRoleOwner}, nil
	}
	return nil, nil
}

// demoMembers admits each Space's owner as a member.
type demoMembers struct{}

func (demoMembers) ReadRoomMemberAccess(ctx context.Context, _ dal.ReadSession, show dal4askstage.ShowRef, uid string) (facade4askstage.RoomMemberAccess, error) {
	roles, _ := demoSpaceRoles{}.SpaceRoles(ctx, uid, show.SpaceID)
	if len(roles) == 0 {
		return facade4askstage.RoomMemberAccess{}, nil
	}
	return facade4askstage.RoomMemberAccess{Member: true, ContactID: "c_" + uid, Owner: true}, nil
}

// demoGrants has no role holders: a demo plan within its caps.
type demoGrants struct{ facade4askstage.StaffGrants }

func (demoGrants) RoleHolders(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) ([]string, error) {
	return nil, nil
}

type admitAll struct{}

func (admitAll) EnterRoom(context.Context, dal4askstage.ShowRef, string, string) (facade4askstage.RoomPass, error) {
	return facade4askstage.RoomPass{Outcome: facade4askstage.RoomAdmitted, Token: "t", RoomURL: "https://room.test/x", ExpiresAt: time.Date(2026, 11, 21, 19, 0, 0, 0, time.UTC)}, nil
}

// AC pool-race-one-winner (askstage-demo-show): with 11 free claims in the
// last 24 hours, the owners of two Spaces, on two Facades, opening their free
// demo rooms at the same moment
// get exactly one claim; the other entry is refused as pool-full. The
// in-memory database does not lock against new documents, so this runs on
// the emulator, whose transactions conflict on the pool query.
func TestDemoPoolRaceOneWinner(t *testing.T) {
	ctx := context.Background()
	db := emulatorDB(t)
	c := start()
	newDemoFacade := func() *facade4askstage.Facade {
		return facade4askstage.NewFacade(db, facade4askstage.Options{Now: c.now, Random: rand.Reader, Roles: roles{}, Happenings: happenings{}, SpaceRoles: demoSpaceRoles{},
			ShowEntries: showEntries{}, RoomMemberAccess: demoMembers{}, StaffGrants: demoGrants{}, Room: admitAll{}})
	}
	// Two Spaces, each with its own Facade (two server instances).
	facades := []*facade4askstage.Facade{newDemoFacade(), newDemoFacade()}
	owners := []facade4askstage.Caller{organiser, {UserID: "u_two", SpaceID: "space2", SpaceRoles: []string{facade4askstage.SpaceRoleOwner}}}
	video := dbo4askstage.LevelVideo
	codes := make([]string, 2)
	for i, space := range []coretypes.SpaceID{"space1", "space2"} {
		req := createReq(fmt.Sprintf("rq-emulator-demo-%d", i))
		req.SpaceID, req.Level, req.Demo = space, &video, true
		p, _, err := facades[i].CreateShow(ctx, owners[i], req)
		if err != nil {
			t.Fatal(err)
		}
		r := facade4askstage.ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}
		if _, err := facades[i].SetShowDate(ctx, owners[i], facade4askstage.ShowDateRequest{ShowRequest: r, Schedule: friday}); err != nil {
			t.Fatal(err)
		}
		pub, err := facades[i].PublishShow(ctx, owners[i], r)
		if err != nil {
			t.Fatal(err)
		}
		codes[i] = pub.Code
		c.tick()
	}
	planned := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	for i := range facade4askstage.DemoFreePool - 1 {
		at := planned.Add(-time.Duration(i+1) * time.Hour)
		claim := &dbo4askstage.DemoClaimDbo{By: fmt.Sprintf("u_other%d", i), Space: "spaceother", Show: fmt.Sprintf("sh_other%d", i), At: at}
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewDemoKey(dal4askstage.DemoID(at, claim.Show)), claim))
		}); err != nil {
			t.Fatal(err)
		}
	}
	c.t = planned.Add(-5 * time.Minute)
	openers := []facade4askstage.Caller{{UserID: organiser.UserID, FullSignIn: true}, {UserID: "u_two", FullSignIn: true}}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			_, errs[i] = facades[i].EnterRoomByCode(ctx, openers[i], facade4askstage.RoomEnterByCodeRequest{Code: codes[i], RequestID: fmt.Sprintf("rq-room-race-%04d", i)})
		})
	}
	wg.Wait()
	ok, full := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, facade4askstage.ErrDemoPoolFull):
			full++
		}
	}
	if ok != 1 || full != 1 {
		t.Fatalf("results %v: want one claim and one pool-full refusal", errs)
	}
	slots, err := facades[0].DemoSlots(ctx, organiser)
	if err != nil || slots.Free.Used != facade4askstage.DemoFreePool {
		t.Fatal(slots, err)
	}
}
