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
	id := v.stored().DemoClaimID
	if id == "" {
		t.Fatal("no claim")
	}
	return readRecord[dbo4askstage.DemoClaimDbo](t, v.db, dal4askstage.NewDemoKey(id))
}

func (v *videoEnv) enterRoom(c Caller) error {
	return v.f.openDemoRoom(context.Background(), c, v.show)
}

// AC free-pool-12-per-24h, at the host's first room entry.
func TestAC_FreePool12Per24h(t *testing.T) {
	// The room window is 20 minutes, so the AC's times are shifted: the
	// oldest of 12 free claims frees 5 minutes after the refused opening.
	v := newDemoEnv(t)
	v.clock.t = friStart.Add(-5 * time.Minute)
	first := v.clock.t.Add(-DemoPoolWindow + 5*time.Minute)
	for i := range DemoFreePool {
		seedClaim(t, v.db, fmt.Sprintf("other%d", i), first.Add(time.Duration(i)*time.Hour), false)
	}
	seedClaim(t, v.db, "payer", first.Add(time.Minute), true) // paid: not counted
	err := v.enterRoom(fullOrganiser)
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoPoolFull) || !u.NextAt.Equal(first.Add(DemoPoolWindow)) {
		t.Fatal(err)
	}
	if v.stored().DemoClaimID != "" {
		t.Fatal("a refusal wrote the show")
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Free.Used != DemoFreePool || slots.Free.NextFreeAt == nil || len(slots.Slots) != DemoFreePool+1 {
		t.Fatal(slots, err)
	}
	v.clock.t = first.Add(DemoPoolWindow + time.Second)
	if err := v.enterRoom(fullOrganiser); err != nil {
		t.Fatal(err)
	}
	c := claimOf(t, v)
	if c.By != organiser.UserID || c.Paid || c.Show != v.show.ShowID || c.Space != string(v.show.SpaceID) || !c.At.Equal(v.clock.t) {
		t.Fatalf("%+v", c)
	}
	id := v.stored().DemoClaimID
	second := Caller{UserID: organiser.UserID, FullSignIn: true}
	if err := v.enterRoom(second); err != nil || v.stored().DemoClaimID != id { // a repeat enters against the same claim
		t.Fatal(err)
	}
	if slots, _ := v.f.DemoSlots(t.Context(), organiser); slots.Free.Used != DemoFreePool {
		t.Fatal("a repeat claimed again", slots.Free.Used)
	}
}

// AC one-free-per-account-30-days.
func TestAC_OneFreePerAccount30Days(t *testing.T) {
	v := newDemoEnv(t)
	v.clock.t = friStart.Add(-5 * time.Minute)
	earlier := v.clock.t.Add(-DemoAccountWindow + 5*time.Minute) // the AC's 1 November, shifted into the room window
	seedClaim(t, v.db, organiser.UserID, earlier, false)
	seedClaim(t, v.db, organiser.UserID, earlier.Add(-40*24*time.Hour), false) // outside the window
	seedClaim(t, v.db, organiser.UserID, earlier.Add(time.Hour), true)         // paid: not counted
	err := v.enterRoom(fullOrganiser)
	var u *DemoUnavailable
	if !errors.As(err, &u) || !errors.Is(err, ErrDemoAccountUsed) || !u.NextAt.Equal(earlier.Add(DemoAccountWindow)) {
		t.Fatal(err)
	}
	slots, err := v.f.DemoSlots(t.Context(), organiser)
	if err != nil || slots.Account.Eligible || slots.Account.NextEligibleAt == nil {
		t.Fatal(slots, err)
	}
	if ok, err := freeDemoAvailable(t.Context(), v.db, organiser.UserID, v.clock.t); err != nil || ok {
		t.Fatal(ok, err)
	}
	v.clock.t = earlier.Add(DemoAccountWindow + time.Second)
	if err := v.enterRoom(fullOrganiser); err != nil {
		t.Fatal(err)
	}
}

// AC no-entry-before-claim: before the host opened it, nobody enters a demo
// room and Go live is refused; a guest sign-in or a non-host cannot open it.
func TestAC_NoEntryBeforeClaim(t *testing.T) {
	v := newDemoEnv(t)
	// a room-role holder who cannot open (here: no full sign-in) is told the
	// room is not open; a stranger that there is no room
	for c, want := range map[string]error{organiser.UserID: ErrRoomNotOpen, "u_guest": ErrShowNotFound} {
		if err := v.enterRoom(Caller{UserID: c, FullSignIn: c == "u_guest"}); !errors.Is(err, want) {
			t.Fatal(c, err)
		}
	}
	d, err := v.f.RoomEntry(t.Context(), v.db, v.show, organiser.UserID)
	if err != nil || d.Allowed || d.Reason != RoomRefusedNotFound || d.Validate() != nil {
		t.Fatal(d, err)
	}
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); !errors.Is(err, ErrRoomNotOpen) {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(-11 * time.Minute) // AC one-claim-per-show: too early
	if err := v.enterRoom(fullOrganiser); !errors.Is(err, ErrInvalidState) || v.stored().DemoClaimID != "" {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(10 * time.Minute) // the deadline
	if err := v.enterRoom(fullOrganiser); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
	v.clock.t = friStart
	v.openDemo(t)
	if d, err := v.f.RoomEntry(t.Context(), v.db, v.show, organiser.UserID); err != nil || !d.Allowed {
		t.Fatal(d, err)
	}
	if s := v.stored(); !s.SweepAt.Equal(friStart.Add(10 * time.Minute)) {
		t.Fatal(s.SweepAt)
	}
	// after the claim the date is fixed
	later := fri
	later.Date = "2026-11-28"
	if _, err := v.f.ChangeShowDate(t.Context(), organiser, ShowDateRequest{ShowRequest: ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}, Schedule: later}); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
	// an unknown show opens nothing
	if err := v.f.openDemoRoom(t.Context(), fullOrganiser, dal4askstage.ShowRef{SpaceID: v.show.SpaceID, ShowID: "sh_aaaaaaaaaaaaaaaaaaaa"}); err != nil {
		t.Fatal(err)
	}
}

// A demo cancelled before its room opened uses nothing; once opened, Cancel
// ends it and its claim stays used with liveSeconds 0 (L40).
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
	if slots, err := w.f.DemoSlots(t.Context(), organiser); err != nil || !slots.Slots[0].Live {
		t.Fatal(slots, err) // opened, not ended: listed as live
	}
	p, err := w.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: w.show.SpaceID, ShowID: w.show.ShowID})
	if err != nil || p.State != dbo4askstage.ShowStateEnded {
		t.Fatal(p, err)
	}
	if c := claimOf(t, w); c.EndedAt == nil || c.LiveSeconds != 0 || w.room.terminalCalls != 1 || w.stream.stops != 0 {
		t.Fatalf("%+v", c)
	}
	if slots, err := w.f.DemoSlots(t.Context(), organiser); err != nil || slots.Free.Used != 1 || slots.Account.Eligible || slots.Slots[0].Live {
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
	// a show without a claim ID is skipped; a missing claim is an error
	v.f.terminalRoom = v.room
	end := friStart
	if err := v.f.completeDemoClaim(t.Context(), v.show, &dbo4askstage.ShowDbo{EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	if err := v.f.completeDemoClaim(t.Context(), v.show, &dbo4askstage.ShowDbo{EndedAt: &end, DemoClaimID: "missing"}); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
}

// Every storage fault of opening a demo room is returned.
func TestDemoOpenEveryStorageFault(t *testing.T) {
	for n := 1; ; n++ {
		v := newDemoEnv(t)
		seedClaim(t, v.db, "other", friStart.Add(-time.Hour), false)
		db := &faultyDB{inner: v.db, failAt: n}
		f := newFacade(db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar, RoomMemberAccess: demoMembers,
			StaffGrants: &holdersFixture{staffFixture: &staffFixture{exists: true}, holders: map[string][]string{}}})
		err := f.openDemoRoom(t.Context(), fullOrganiser, v.show)
		if db.ops < n {
			if err != nil || readRecord[dbo4askstage.ShowDbo](t, v.db, dal4askstage.NewShowKey(v.show)).DemoClaimID == "" {
				t.Fatal("the fault-free run did not claim", err)
			}
			break
		}
		if !errors.Is(err, errFault) {
			t.Fatal(n, err)
		}
	}
	// a non-opener's role probe fault is returned
	v := newDemoEnv(t)
	db := &faultyDB{inner: v.db, failAt: 2}
	f := newFacade(db, Options{Now: v.clock.now, ShowEntries: v.calendar, RoomMemberAccess: demoMembers})
	if err := f.openDemoRoom(t.Context(), Caller{UserID: "u_guest"}, v.show); !errors.Is(err, errFault) {
		t.Fatal(err)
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

// AC unstarted-claim-closes: a demo opened at P-8m and never taken live ends
// at P+10m; its claim gets endedAt and liveSeconds 0; the slot stays used.
func TestAC_UnstartedClaimCloses(t *testing.T) {
	v := newDemoEnv(t)
	v.clock.t = friStart.Add(-8 * time.Minute)
	v.openDemo(t)
	v.clock.t = friStart.Add(10 * time.Minute)
	if _, err := v.f.SweepShows(t.Context(), v.clock.t); err != nil {
		t.Fatal(err)
	}
	s := v.stored()
	c := claimOf(t, v)
	if s.State != dbo4askstage.ShowStateEnded || c.EndedAt == nil || c.LiveSeconds != 0 || v.stream.stops != 0 || v.room.terminalCalls != 1 {
		t.Fatalf("%+v %+v", s, c)
	}
	if slots, _ := v.f.DemoSlots(t.Context(), organiser); slots.Free.Used != 1 {
		t.Fatal(slots)
	}
}
