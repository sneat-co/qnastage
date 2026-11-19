package facade4askstage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func seedClaim(t *testing.T, db dal.DB, by string, at time.Time, paid bool) {
	t.Helper()
	show := fmt.Sprintf("sh_seed%016d", at.UnixNano())
	end := at.Add(10 * time.Minute)
	c := &dbo4askstage.DemoClaimDbo{By: by, Space: "space-secret", Show: show, At: at, Paid: paid, RTMP: true, EndedAt: &end, LiveSeconds: 600, Participants: 4}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewDemoKey(dal4askstage.DemoID(at, show)), c))
	}); err != nil {
		t.Fatal(err)
	}
}

func claimOf(t *testing.T, v *videoEnv) *dbo4askstage.DemoClaimDbo {
	t.Helper()
	var c *demoClaim
	if err := v.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		c, err = showDemoClaim(ctx, tx, v.show)
		return err
	}); err != nil || c == nil {
		t.Fatal("no claim", err)
	}
	return c.data
}

func (v *videoEnv) enterRoom(c Caller) error {
	return v.f.openDemoRoom(context.Background(), c, v.show)
}

// AC free-pool-12-per-24h, at the host's first room entry.
func TestAC_FreePool12Per24h(t *testing.T) {
	v := newDemoEnv(t)
	first := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	for i := range DemoFreePool { // 10:00 yesterday to 09:00 today
		seedClaim(t, v.db, fmt.Sprintf("other%d", i), first.Add(time.Duration(i)*23*time.Hour/11), false)
	}
	seedClaim(t, v.db, "payer", first.Add(time.Hour), true) // paid: not counted
	v.clock.t = time.Date(2026, 11, 19, 9, 30, 0, 0, time.UTC)
	err := v.enterRoom(fullOrganiser)
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoPoolFull) || !u.NextAt.Equal(time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)) {
		t.Fatal(err)
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Free.Used != DemoFreePool || slots.Free.NextFreeAt == nil || len(slots.Slots) != DemoFreePool+1 {
		t.Fatal(slots, err)
	}
	v.clock.t = time.Date(2026, 11, 19, 10, 0, 1, 0, time.UTC)
	if err := v.enterRoom(fullOrganiser); err != nil {
		t.Fatal(err)
	}
	c := claimOf(t, v)
	if c.By != organiser.UserID || c.Paid || c.Show != v.show.ShowID || c.Space != string(v.show.SpaceID) || !c.At.Equal(v.clock.t) {
		t.Fatalf("%+v", c)
	}
	if err := v.enterRoom(fullOrganiser); err != nil { // a repeat writes nothing more
		t.Fatal(err)
	}
}

// AC one-free-per-account-30-days.
func TestAC_OneFreePerAccount30Days(t *testing.T) {
	v := newDemoEnv(t)
	nov1 := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	seedClaim(t, v.db, organiser.UserID, nov1, false)
	seedClaim(t, v.db, organiser.UserID, nov1.Add(-40*24*time.Hour), false) // outside the window
	seedClaim(t, v.db, organiser.UserID, nov1.Add(time.Hour), true)         // paid: not counted
	v.clock.t = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	err := v.enterRoom(fullOrganiser)
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoAccountUsed) || !u.NextAt.Equal(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal(err)
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Account.Eligible || slots.Account.NextEligibleAt == nil {
		t.Fatal(slots, err)
	}
	if ok, err := freeDemoAvailable(t.Context(), v.db, organiser.UserID, v.clock.t); err != nil || ok {
		t.Fatal(ok, err)
	}
	v.clock.t = time.Date(2026, 12, 1, 12, 0, 1, 0, time.UTC)
	if err := v.enterRoom(fullOrganiser); err != nil {
		t.Fatal(err)
	}
}

// AC no-entry-before-claim: before the host opened it, nobody enters a demo
// room and Go live is refused; a guest sign-in or a non-host cannot open it.
func TestAC_NoEntryBeforeClaim(t *testing.T) {
	v := newDemoEnv(t)
	for _, c := range []Caller{organiser, {UserID: "u_guest", FullSignIn: true}} {
		if err := v.enterRoom(c); !errors.Is(err, ErrRoomNotOpen) {
			t.Fatal(c, err)
		}
	}
	d, err := v.f.RoomEntry(t.Context(), v.db, v.show, organiser.UserID)
	if err != nil || d.Allowed || d.Reason != RoomRefusedNotOpened || d.Validate() != nil {
		t.Fatal(d, err)
	}
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); !errors.Is(err, ErrRoomNotOpen) {
		t.Fatal(err)
	}
	v.openDemo(t)
	if d, err := v.f.RoomEntry(t.Context(), v.db, v.show, organiser.UserID); err != nil || !d.Allowed {
		t.Fatal(d, err)
	}
	// an unknown show opens nothing
	if err := v.f.openDemoRoom(t.Context(), fullOrganiser, dal4askstage.ShowRef{SpaceID: v.show.SpaceID, ShowID: "sh_aaaaaaaaaaaaaaaaaaaa"}); err != nil {
		t.Fatal(err)
	}
}

// A demo cancelled before its room opened uses nothing; once opened, its
// claim stays used, listed as live (no end recorded).
func TestDemoClaimSurvivesCancel(t *testing.T) {
	v := newDemoEnv(t)
	if _, err := v.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}); err != nil {
		t.Fatal(err)
	}
	if slots, err := v.f.DemoSlots(t.Context(), organiser); err != nil || slots.Free.Used != 0 || !slots.Account.Eligible || len(slots.Slots) != 0 {
		t.Fatal(slots, err)
	}
	w := newDemoEnv(t)
	w.openDemo(t)
	if _, err := w.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: w.show.SpaceID, ShowID: w.show.ShowID}); err != nil {
		t.Fatal(err)
	}
	if slots, err := w.f.DemoSlots(t.Context(), organiser); err != nil || slots.Free.Used != 1 || slots.Account.Eligible || !slots.Slots[0].Live {
		t.Fatal(slots, err)
	}
	if _, err := w.f.DemoSlots(t.Context(), Caller{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
}

// admittedRoom is a terminal room that counts admitted people.
type admittedRoom struct {
	*fakeShowRoom
	people int
	err    error
}

func (a admittedRoom) AdmittedPeople(context.Context, dal4askstage.ShowRef) (int, error) {
	return a.people, a.err
}

// AC claim-updated-at-end and history-without-names.
func TestAC_ClaimUpdatedAtEnd(t *testing.T) {
	for _, viaSweep := range []bool{false, true} {
		v := newDemoEnv(t)
		v.f.terminalRoom = admittedRoom{fakeShowRoom: v.room, people: 4}
		v.openDemo(t)
		if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
			t.Fatal(err)
		}
		want := 540
		if viaSweep {
			want = 600 // the limit; the sweep ends at the close, 2 minutes later
			v.clock.t = friStart.Add(12 * time.Minute)
			if _, err := v.f.SweepShows(t.Context(), v.clock.t); err != nil {
				t.Fatal(err)
			}
		} else {
			v.clock.t = friStart.Add(9 * time.Minute)
			if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
				t.Fatal(err)
			}
		}
		c := claimOf(t, v)
		if c.EndedAt == nil || (!viaSweep && c.LiveSeconds != want) || (viaSweep && c.LiveSeconds != 720) || c.Participants != 4 || !c.RTMP || len(v.failed) != 0 {
			t.Fatalf("%+v %v", c, v.failed)
		}
	}
	v := newDemoEnv(t)
	v.openDemo(t)
	seedClaim(t, v.db, "someone", friStart.Add(-time.Hour), true)
	slots, err := v.f.DemoSlots(t.Context(), Caller{UserID: "another"})
	if err != nil || len(slots.Slots) != 2 || slots.Slots[0].Participants != 4 || !slots.Slots[1].Live {
		t.Fatal(slots, err)
	}
	raw, _ := json.Marshal(slots)
	for _, id := range []string{organiser.UserID, "someone", string(v.show.SpaceID), v.show.ShowID, "space-secret", "sh_seed", "paid"} {
		if strings.Contains(string(raw), id) {
			t.Fatal(id, string(raw))
		}
	}
}

// A failure to count the people is reported, not returned.
func TestDemoClaimEndFailures(t *testing.T) {
	v := newDemoEnv(t)
	v.f.terminalRoom = admittedRoom{fakeShowRoom: v.room, err: errFault}
	v.openDemo(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	if len(v.failed) != 1 || !errors.Is(v.failed[0], errFault) {
		t.Fatal(v.failed)
	}
	// a never-live demo records 0 seconds; a show without a claim is skipped
	v.f.terminalRoom = v.room
	end := friStart
	demo := &dbo4askstage.ShowDbo{EndedAt: &end, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}}
	if err := v.f.completeDemoClaim(t.Context(), v.show, demo); err != nil || claimOf(t, v).LiveSeconds != 0 {
		t.Fatal(err)
	}
	other := dal4askstage.ShowRef{SpaceID: v.show.SpaceID, ShowID: "sh_aaaaaaaaaaaaaaaaaaaa"}
	if err := v.f.completeDemoClaim(t.Context(), other, demo); err != nil {
		t.Fatal(err)
	}
}

// Every storage fault of opening a demo room is returned.
func TestDemoOpenEveryStorageFault(t *testing.T) {
	for n := 1; ; n++ {
		v := newDemoEnv(t)
		seedClaim(t, v.db, "other", friStart.Add(-time.Hour), false)
		db := &faultyDB{inner: v.db, failAt: n}
		f := newFacade(db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar, RoomMemberAccess: demoMembers})
		err := f.openDemoRoom(t.Context(), fullOrganiser, v.show)
		if db.ops < n {
			break
		}
		if !errors.Is(err, errFault) {
			t.Fatal(n, err)
		}
	}
	for n := 1; n <= 3; n++ {
		db := &faultyDB{inner: sneatcoretesting.NewMemoryDB(), failAt: n}
		if _, err := newFacade(db, Options{}).DemoSlots(t.Context(), organiser); n < 3 && !errors.Is(err, errFault) {
			t.Fatal(n, err)
		}
	}
	if (&DemoUnavailable{Reason: ErrDemoPoolFull}).Error() != ErrDemoPoolFull.Error() {
		t.Fatal("error text")
	}
	if _, err := freeDemoAvailable(t.Context(), faultySession{}, "u", time.Now()); err == nil {
		t.Fatal("fault hidden")
	}
}

type faultySession struct{ dal.ReadSession }

func (faultySession) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return nil, errFault
}
