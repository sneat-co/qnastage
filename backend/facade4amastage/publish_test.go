package facade4amastage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// Publishing a free text show (Sheet 1c; docs/slice7-plan.md).

var testReq = ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}

func (e *env) publishShow() (*PlannedShow, error) {
	e.clock.tick()
	return e.f.PublishShow(context.Background(), organiser, testReq)
}

// The step's records, exactly: the show's four fields, the controls, the
// list and the public note with the initial values of slices 1–6's
// initializer; the code claim and the calendar entry are untouched, and the
// calendar is only read.
func TestPublishShow_TheShowAndItsThreeRecords(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	planned := e.datedPlan()
	if _, err := e.f.ResolveCode(ctx, planned.Code); !errors.Is(err, ErrShowNotFound) {
		t.Fatalf("a plan's code resolves: %v", err)
	}
	before := e.readShow()
	entry, claims, calls := raw(t, e.db, entryKey(testShow)), fmt.Sprint(e.claims()), len(e.calendar.log())
	p, err := e.publishShow()
	if err != nil {
		t.Fatal(err)
	}
	now := e.clock.now()
	s := e.readShow()
	sweepAt := friStart.Add(24 * time.Hour)
	if s.State != "scheduled" || s.PublishedAt == nil || !s.PublishedAt.Equal(now) || len(s.StampID) != 23 || s.StampID[:3] != "st_" ||
		s.SweepAt == nil || !s.SweepAt.Equal(sweepAt) || s.Moves.Count != 0 || s.LevelKind() != "text" || s.Charge != nil {
		t.Fatalf("stored show = %+v", s)
	}
	// Nothing else on the show changed.
	before.State, before.PublishedAt, before.StampID, before.SweepAt = s.State, s.PublishedAt, s.StampID, s.SweepAt
	if jsonOf(t, before) != jsonOf(t, s) {
		t.Fatalf("other fields changed:\n%+v\n%+v", before, s)
	}
	want := *planned
	want.State, want.PublishedAt = "scheduled", &now
	if fmt.Sprint(*p) != fmt.Sprint(want) {
		t.Fatalf("answer = %+v, want %+v", p, want)
	}
	wantStart(t, p, friStart, 60)
	stampID := s.StampID
	if got := raw(t, e.db, dal4amastage.NewControlsKey(testShow)); got != `{"current":null,"endedAt":null,"rev":0,"stampID":"`+stampID+`","submissions":"open","voting":"open"}` {
		t.Fatalf("controls = %s", got)
	}
	if got := raw(t, e.db, dal4amastage.NewOpenKey(testShow)); got != `{"current":null,"entries":[],"nextNumber":1,"page":0,"pageChangedAt":{},"removedAt":0,"stampID":"`+stampID+`","statusOf":{},"v":0}` {
		t.Fatalf("open = %s", got)
	}
	b := e.stamp()
	if *b != (dbo4amastage.StampDbo{At: now, State: "scheduled", Submissions: "open", Mode: "listen"}) {
		t.Fatalf("stamp = %+v", b)
	}
	if raw(t, e.db, entryKey(testShow)) != entry || fmt.Sprint(e.claims()) != claims || fmt.Sprint(e.calendar.log()[calls:]) != "[read]" {
		t.Fatalf("the entry or the claim changed, or the calendar was written: %v", e.calendar.log()[calls:])
	}
	// The code answers at once on this instance: the memory never kept the plan.
	if ref, err := e.f.ResolveCode(ctx, planned.Code); err != nil || ref != testShow {
		t.Fatalf("ResolveCode = %+v, %v", ref, err)
	}
	// The level is fixed: edit sees no plan.
	_, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: testReq, Level: new("video")})
	wantErr(t, err, ErrShowNotFound)
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *env) readShow() *dbo4amastage.ShowDbo {
	return readRecord[dbo4amastage.ShowDbo](e.t, e.db, dal4amastage.NewShowKey(testShow))
}

// "Large" (200 tallies) is poll mode (decision 3, Sheet 1c B).
func TestPublishShow_LargeIsPollMode(t *testing.T) {
	e := planEnv(t)
	req := createReq(testRequestID)
	req.Counters = new(200)
	e.createShowFrom(req)
	if b := e.stamp(); b.Mode != "poll" {
		t.Fatalf("mode = %q, want poll", b.Mode)
	}
}

// A repeat answers the show as it is now and writes nothing, in any state
// past planning; a published show whose entry is gone answers without a date.
func TestPublishShow_ARepeatWritesNothing(t *testing.T) {
	e := datingEnv(t)
	e.datedPlan()
	first, err := e.publishShow()
	if err != nil {
		t.Fatal(err)
	}
	before := e.state()
	again, err := e.publishShow()
	if err != nil || fmt.Sprint(*again) != fmt.Sprint(*first) || e.state() != before {
		t.Fatalf("repeat = %+v, %v (first %+v)", again, err, first)
	}
	e.goLive()
	live, err := e.publishShow()
	if err != nil || live.State != "live" || e.state() == before {
		t.Fatalf("live repeat = %+v, %v", live, err)
	}
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, entryKey(testShow))
	}); err != nil {
		t.Fatal(err)
	}
	gone, err := e.publishShow()
	if err != nil || gone.Start != nil || gone.State != "live" {
		t.Fatalf("repeat without an entry = %+v, %v", gone, err)
	}
	// A fault reading the entry is still a fault.
	e.calendar.failOn = "read"
	_, err = e.publishShow()
	wantErr(t, err, errFault)
}

// Every refusal writes nothing: neither the show nor the entry, and no
// board record or note.
func TestPublishShow_Refusals(t *testing.T) {
	ctx := context.Background()
	stamp := dal4amastage.NewStampKey("st_00000000000000000000")
	for name, tc := range map[string]struct {
		setup func(e *env)
		req   ShowRequest
		want  error
		calls int // calendar calls the step makes
	}{
		"no date": {func(e *env) { e.plan(testRequestID) }, testReq, ErrShowEntryNotFound, 1},
		"video": {func(e *env) {
			e.datedPlan()
			e.showUpdate(update.ByFieldPath([]string{dbo4amastage.FieldLevel, dbo4amastage.FieldKind}, "video"))
		}, testReq, ErrVideoNotAvailable, 0},
		"cancelled entry": {func(e *env) {
			e.datedPlan()
			if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return e.calendar.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonCancelledBeforeLive)
			}); err != nil {
				e.t.Fatal(err)
			}
		}, testReq, ErrInvalidState, 1},
		"a charge": {func(e *env) {
			e.datedPlan()
			e.showUpdate(update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "open"}))
		}, testReq, ErrInvalidState, 1},
		"start passed": {func(e *env) {
			e.datedPlan()
			e.clock.t = friStart.Add(-1100 * time.Millisecond) // the step's tick lands exactly on the start
		}, testReq, ErrStartPassed, 1},
		"no such show":  {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}, ErrShowNotFound, 0},
		"not a show ID": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: "sh_x"}, ErrShowNotFound, 0},
		"bad space":     {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID}, ErrBadRequest, 0},
		"another Space": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "space2", ShowID: testShow.ShowID}, ErrShowNotFound, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.random = repeat(0, 20)
			tc.setup(e)
			e.f = e.facade(e.db)
			before, calls := e.state(), len(e.calendar.log())
			e.clock.tick()
			_, err := e.f.PublishShow(ctx, organiser, tc.req)
			wantErr(t, err, tc.want)
			if e.state() != before || exists(t, e.db, stamp) || len(e.calendar.log())-calls != tc.calls {
				t.Fatalf("a refused publish wrote, or called the calendar %v", e.calendar.log()[calls:])
			}
		})
	}
	// A start a millisecond after now is in the future.
	e := datingEnv(t)
	e.datedPlan()
	e.clock.t = friStart.Add(-1101 * time.Millisecond)
	if _, err := e.publishShow(); err != nil {
		t.Fatalf("a start a second away: %v", err)
	}
	// Without the calendar port: unavailable, nothing read.
	e = datingEnv(t)
	e.datedPlan()
	before := e.state()
	_, err := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).PublishShow(ctx, organiser, testReq)
	wantErr(t, err, ErrCalendarUnavailable)
	if e.state() != before {
		t.Fatal("an unwired publish wrote")
	}
}

// A stamp ID already taken: the step runs again with a new one, at most 5
// times in all, then ErrTryAgain; a failing random source fails the step.
func TestPublishShow_StampClashes(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	publisher := func(random ...[]byte) *Facade {
		return newFacade(e.db, Options{Now: e.clock.now, Random: prefixReader(random...), SpaceRoles: defaultSpaceRoles(), ShowEntries: e.calendar})
	}
	dated := func(rid string) ShowRequest {
		p := e.plan(rid)
		r := ShowDateRequest{ShowRequest: ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}, Schedule: fri}
		if _, err := e.f.SetShowDate(ctx, organiser, r); err != nil {
			t.Fatal(err)
		}
		return r.ShowRequest
	}
	a, b, c := dated(rid(0)), dated(rid(1)), dated(rid(2))
	if _, err := publisher(repeat(0, 20)).PublishShow(ctx, organiser, a); err != nil {
		t.Fatal(err)
	}
	first := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(dal4amastage.ShowRef{SpaceID: a.SpaceID, ShowID: a.ShowID}))
	firstStamp := raw(t, e.db, dal4amastage.NewStampKey(first.StampID))
	// The first draw clashes, the second is free.
	if _, err := publisher(repeat(0, 20)).PublishShow(ctx, organiser, b); err != nil {
		t.Fatal(err)
	}
	second := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(dal4amastage.ShowRef{SpaceID: b.SpaceID, ShowID: b.ShowID}))
	if second.StampID == first.StampID || second.State != "scheduled" || raw(t, e.db, dal4amastage.NewStampKey(first.StampID)) != firstStamp {
		t.Fatalf("second = %+v", second)
	}
	// Every draw clashes: try again, and nothing is written.
	cRef := dal4amastage.ShowRef{SpaceID: c.SpaceID, ShowID: c.ShowID}
	before := raw(t, e.db, dal4amastage.NewShowKey(cRef))
	_, err := publisher(repeat(0, 20*5)).PublishShow(ctx, organiser, c)
	wantErr(t, err, ErrTryAgain)
	// A failing random source fails.
	_, err = newFacade(e.db, Options{Now: e.clock.now, Random: &failingReader{}, SpaceRoles: defaultSpaceRoles(), ShowEntries: e.calendar}).PublishShow(ctx, organiser, c)
	wantErr(t, err, errFault)
	if raw(t, e.db, dal4amastage.NewShowKey(cRef)) != before || exists(t, e.db, dal4amastage.NewControlsKey(cRef)) {
		t.Fatal("a failed publish wrote")
	}
}

// A fault at any storage operation, AMAStage's or the port's read, leaves the
// show, the controls, the list, the note, the claim and the entry unchanged.
func TestPublishShow_EveryStorageFault(t *testing.T) {
	everyFault(t, func(e *env) {
		e.spaceRoles = defaultSpaceRoles()
		e.calendar = newFakeCalendar(e.db)
		e.random = repeat(0, 20)
		e.f = e.facade(e.db)
		e.datedPlan()
	}, func(e *env, f *Facade) error {
		_, err := f.PublishShow(context.Background(), organiser, testReq)
		return err
	}, dal4amastage.NewStampKey("st_00000000000000000000"), entryKey(testShow))
}

// A video plan and a text plan are the same to everyone but owners and
// admins (the unknown show), and the role is resolved before any read: a
// failed lookup answers the same for both and for a show never made, with
// no storage operation at all.
func TestPublishShow_AVideoPlanIsIndistinguishable(t *testing.T) {
	ctx := context.Background()
	for _, caller := range []Caller{{}, planOutside, planMember, hostUser, {UserID: "u_failing"}} {
		answers := map[string]string{}
		for _, kind := range []string{"text", "video", "never made"} {
			e := datingEnv(t)
			e.spaceRoles = planRoles()
			if caller.UserID == "u_failing" {
				e.spaceRoles = &fakeSpaceRoles{err: errFault}
			}
			if kind != "never made" {
				e.datedPlan()
				e.showUpdate(update.ByFieldPath([]string{dbo4amastage.FieldLevel, dbo4amastage.FieldKind}, kind))
			}
			db := &faultyDB{inner: e.db}
			_, err := e.facade(db).PublishShow(ctx, caller, testReq)
			if db.ops != 0 {
				t.Fatalf("%+v, %s: %d storage operations before the role was known", caller, kind, db.ops)
			}
			answers[kind] = fmt.Sprint(err)
		}
		if answers["text"] != answers["video"] || answers["text"] != answers["never made"] {
			t.Fatalf("%+v: %v", caller, answers)
		}
	}
}

// Level and audience at create and edit (P1, P3).
func TestPlanLevel_CreateAndEdit(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	if p.Level.Kind != "text" {
		t.Fatalf("default level %+v", p.Level)
	}
	counted := &faultyDB{inner: e.db}
	same, err := e.facade(counted).EditShow(ctx, organiser, EditShowRequest{ShowRequest: testReq, Level: new("text")})
	if err != nil || same.Level.Kind != "text" || counted.ops != 1 {
		t.Fatalf("an unchanged level: %+v, %v, %d storage operations, want the 1 read", same, err, counted.ops)
	}
	for _, bad := range []string{"", "audio", "Text"} {
		_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: testReq, Level: new(bad)})
		wantErr(t, err, ErrBadRequest)
	}
	video, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: testReq, Level: new("video"), Title: new("Paid AMA")})
	if err != nil || video.Level.Kind != "video" || video.Title != "Paid AMA" {
		t.Fatalf("edit to video: %+v, %v", video, err)
	}
	if got := raw(t, e.db, dal4amastage.NewShowKey(testShow)); !strings.Contains(got, `"level":{"kind":"video"}`) || !strings.Contains(got, `"title":"Paid AMA"`) {
		t.Fatalf("stored: %s", got)
	}
	e.clock.tick()
	v := createReq(rid(1))
	v.Level, v.Counters = new("video"), new(200)
	created, _, err := e.f.CreateShow(ctx, organiser, v)
	s := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(dal4amastage.ShowRef{SpaceID: created.SpaceID, ShowID: created.ID}))
	if err != nil || created.Level.Kind != "video" || s.LevelKind() != "video" || s.Settings.Counters != 200 {
		t.Fatalf("a video create: %+v %+v, %v", created, s, err)
	}
	everyFault(t, func(e *env) { e.spaceRoles = defaultSpaceRoles(); e.f = e.facade(e.db); e.plan(testRequestID) }, func(e *env, f *Facade) error {
		_, err := f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: testReq, Level: new("video")})
		return err
	})
}

// raceFacades are two facades (two server instances) over d, each with its
// own random source: so their stamp IDs differ.
func (e *env) raceFacades(d dal.TransactionCoordinator) [2]*Facade {
	now := e.clock.t
	var fs [2]*Facade
	for i := range 2 {
		fs[i] = newFacade(d, Options{Now: func() time.Time { return now }, Random: prefixReader(repeat(byte(i+1), 20)), SpaceRoles: planRoles(), ShowEntries: e.calendar})
	}
	return fs
}

// stampIDOf is the stamp ID a facade over random bytes b draws first.
func stampIDOf(b byte) string {
	id, _ := newFacade(nil, Options{Random: prefixReader(repeat(b, 20))}).newStampID()
	return id
}

// Two Publishes at once (owner and admin, two instances), held together after
// both read the entry: one transaction's writes, both answer 200 with the
// same show, and exactly one note.
func TestPublishShow_TwoAtOnce(t *testing.T) {
	e := datingEnv(t)
	e.datedPlan()
	e.clock.tick()
	d := newMeetingDB(e.db, entryKey(testShow))
	fs := e.raceFacades(d)
	var answers [2]*PlannedShow
	var errs [2]error
	var wg sync.WaitGroup
	for i, c := range [2]Caller{organiser, planAdmin} {
		wg.Go(func() { answers[i], errs[i] = fs[i].PublishShow(context.Background(), c, testReq) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || fmt.Sprint(*answers[0]) != fmt.Sprint(*answers[1]) {
		t.Fatalf("answers %+v %+v, %v", answers[0], answers[1], errs)
	}
	s := e.readShow()
	notes := 0
	for _, b := range []byte{1, 2} {
		if exists(t, e.db, dal4amastage.NewStampKey(stampIDOf(b))) {
			notes++
			if stampIDOf(b) != s.StampID {
				t.Fatalf("the note %s is not the show's %s", stampIDOf(b), s.StampID)
			}
		}
	}
	if notes != 1 || e.controls().StampID != s.StampID || e.open().StampID != s.StampID {
		t.Fatalf("notes = %d; show %s, controls %s, open %s", notes, s.StampID, e.controls().StampID, e.open().StampID)
	}
	if n := d.attempts.Load(); n < 3 {
		t.Fatalf("attempts = %d: the two did not compete", n)
	}
}

// Publish and delete at once, held together after both read the show: one
// wins, the other answers the unknown show, and the records are one or the
// other's, whole.
func TestPublishShow_RacingDelete(t *testing.T) {
	e := datingEnv(t)
	e.datedPlan()
	e.clock.tick()
	d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
	fs := e.raceFacades(d)
	var pubErr, delErr error
	var wg sync.WaitGroup
	wg.Go(func() { _, pubErr = fs[0].PublishShow(context.Background(), organiser, testReq) })
	wg.Go(func() { delErr = fs[1].DeleteShow(context.Background(), planAdmin, testReq) })
	wg.Wait()
	switch {
	case pubErr == nil && errors.Is(delErr, ErrShowNotFound):
		if e.readShow().State != "scheduled" || !exists(t, e.db, entryKey(testShow)) || !exists(t, e.db, dal4amastage.NewControlsKey(testShow)) {
			t.Fatal("published, but not whole")
		}
	case delErr == nil && errors.Is(pubErr, ErrShowNotFound):
		if exists(t, e.db, dal4amastage.NewShowKey(testShow)) || exists(t, e.db, entryKey(testShow)) || exists(t, e.db, dal4amastage.NewControlsKey(testShow)) ||
			!e.claims()[0].Tombstoned {
			t.Fatal("deleted, but not whole")
		}
	default:
		t.Fatalf("publish %v, delete %v", pubErr, delErr)
	}
	if n := d.attempts.Load(); n < 3 {
		t.Fatalf("attempts = %d: the two did not compete", n)
	}
}

// Publish and a date change at once, held together after both read the
// entry: whichever commits first, the show ends published at the new start
// with sweepAt = that start + 24 h (slice 6's invariant), and a change after
// Publish counts as a move.
func TestPublishShow_RacingADateChange(t *testing.T) {
	for range 4 {
		e := datingEnv(t)
		e.datedPlan()
		e.clock.tick()
		d := newMeetingDB(e.db, entryKey(testShow))
		fs := e.raceFacades(d)
		var pubErr, moveErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, pubErr = fs[0].PublishShow(context.Background(), organiser, testReq) })
		wg.Go(func() { _, moveErr = fs[1].ChangeShowDate(context.Background(), planAdmin, dateReq(sat)) })
		wg.Wait()
		if pubErr != nil || moveErr != nil {
			t.Fatalf("publish %v, change %v", pubErr, moveErr)
		}
		s := e.readShow()
		if s.State != "scheduled" || s.SweepAt == nil || !s.SweepAt.Equal(satStart.Add(24*time.Hour)) || e.entryOf().Schedule != sat || s.Moves.Count > 1 {
			t.Fatalf("show %+v, entry %+v", s, e.entryOf())
		}
		if n := d.attempts.Load(); n < 3 {
			t.Fatalf("attempts = %d: the two did not compete", n)
		}
	}
}

// After Publish, sweepAt follows the entry's start through the moves
// (slice 6's invariant, now set by the real Publish).
func TestPublishShow_SweepAtThroughTheMoves(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	if _, err := e.publishShow(); err != nil {
		t.Fatal(err)
	}
	// A length change alone is not a move (N-3).
	if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 90 }))); err != nil {
		t.Fatal(err)
	}
	if s := e.readShow(); s.Moves.Count != 0 || !s.SweepAt.Equal(friStart.Add(24*time.Hour)) {
		t.Fatalf("after a length change: %+v", s)
	}
	for i, slot := range []struct {
		s     ShowSchedule
		start time.Time
	}{{sat, satStart}, {fri, friStart}} {
		if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(slot.s)); err != nil {
			t.Fatal(err)
		}
		if s := e.readShow(); s.Moves.Count != i+1 || !s.SweepAt.Equal(slot.start.Add(24*time.Hour)) {
			t.Fatalf("move %d: %+v", i+1, s)
		}
	}
	_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrMovesLimit)
}

// The agenda (the show's description) reaches the public page in the live
// answer, and the staff board, from the show record those answers already
// read (Sheet 1c, T-7; H6): no extra read. A show without one leaves it out.
func TestPublishShow_TheAgendaIsInTheLiveAnswer(t *testing.T) {
	ctx := context.Background()
	ops := map[string]int{}
	for _, agenda := range []string{"We talk about home studios.", ""} {
		e := newEnv(t)
		req := createReq(testRequestID)
		req.Description = agenda
		_, show := e.createShowFrom(req)
		counted := &faultyDB{inner: e.db}
		live, err := e.facade(counted).LiveByCode(ctx, show.Code)
		if err != nil || live.Header.Description != agenda {
			t.Fatalf("live header = %+v, %v", live, err)
		}
		ops[agenda] = counted.ops
		board, err := e.byCode(defaultSpaceRoles()).HostBoardByCode(ctx, uidOnly(modUser), show.Code)
		if err != nil || board.Header.Description != agenda {
			t.Fatalf("board header = %+v, %v", board, err)
		}
		if got := jsonOf(t, live.Header); strings.Contains(got, "description") != (agenda != "") {
			t.Fatalf("live header JSON = %s", got)
		}
	}
	if ops["We talk about home studios."] != ops[""] {
		t.Fatalf("the agenda costs a read: %v", ops)
	}
}

// briefPort answers Publish's read of the entry with brief and no error,
// as a faulty host adapter might.
type briefPort struct {
	*fakeCalendar
	brief *calendariusmodels.HappeningBrief
}

func (p briefPort) ShowEntryBrief(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return p.brief, nil
}

// An entry read that answers nothing, or an entry without a start, fails
// closed: no panic, no start_passed, nothing written, and no zero time in a
// repeat's answer.
func TestPublishShow_ABadEntryReadFailsClosed(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		brief *calendariusmodels.HappeningBrief
		want  error
	}{
		"nothing":  {nil, ErrShowEntryNotFound},
		"no start": {&calendariusmodels.HappeningBrief{ID: testShow.ShowID, DurationMinutes: 60}, ErrCalendarUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.datedPlan()
			before := e.state()
			f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(), ShowEntries: briefPort{e.calendar, tc.brief}})
			_, err := f.PublishShow(ctx, organiser, testReq)
			wantErr(t, err, tc.want)
			if e.state() != before {
				t.Fatal("a failed publish wrote")
			}
			// A published show whose entry reads as nothing, or without a
			// start, answers without a date.
			if _, err := e.publishShow(); err != nil {
				t.Fatal(err)
			}
			p, err := f.PublishShow(ctx, organiser, testReq)
			if err != nil || p.Start != nil || p.DurationMinutes != 0 || p.State != "scheduled" {
				t.Fatalf("repeat = %+v, %v", p, err)
			}
		})
	}
}

// The state decides, explicitly: planning publishes; scheduled, live, ended
// and cancelled answer the show as it is; any other state is refused. The
// level is checked first, in any state; a cancelled entry gives no date.
func TestPublishShow_ByState(t *testing.T) {
	ctx := context.Background()
	for _, state := range []string{"scheduled", "live", "ended", "cancelled"} {
		e := datingEnv(t)
		e.datedPlan()
		if _, err := e.publishShow(); err != nil {
			t.Fatal(err)
		}
		e.showUpdate(update.ByFieldName(dbo4amastage.FieldState, state))
		before := e.state()
		p, err := e.publishShow()
		if err != nil || p.State != state || p.Start == nil || e.state() != before {
			t.Fatalf("%s: %+v, %v", state, p, err)
		}
	}
	for _, state := range []string{"", "draft"} {
		e := datingEnv(t)
		e.datedPlan()
		e.showUpdate(update.ByFieldName(dbo4amastage.FieldState, state))
		before, calls := e.state(), len(e.calendar.log())
		_, err := e.publishShow()
		wantErr(t, err, ErrInvalidState)
		if e.state() != before || len(e.calendar.log()) != calls {
			t.Fatalf("%q: wrote, or read the entry", state)
		}
	}
	// A published show at the video level: refused, like a video plan.
	e := datingEnv(t)
	e.datedPlan()
	if _, err := e.publishShow(); err != nil {
		t.Fatal(err)
	}
	e.showUpdate(update.ByFieldPath([]string{dbo4amastage.FieldLevel, dbo4amastage.FieldKind}, "video"))
	_, err := e.publishShow()
	wantErr(t, err, ErrVideoNotAvailable)
	// A published show whose entry is cancelled answers without a date.
	e = datingEnv(t)
	e.datedPlan()
	if _, err := e.publishShow(); err != nil {
		t.Fatal(err)
	}
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return e.calendar.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonCancelledBeforeLive)
	}); err != nil {
		t.Fatal(err)
	}
	p, err := e.publishShow()
	if err != nil || p.Start != nil || p.DurationMinutes != 0 {
		t.Fatalf("repeat with a cancelled entry = %+v, %v", p, err)
	}
}

// A planning show whose calendar entry is cancelled and has no start answers
// ErrCalendarUnavailable (the faulty adapter fails closed), never
// ErrInvalidState: Publish checks the entry's start before the cancellation.
// Nothing is written.
func TestPublishShow_APlanningShowWithACancelledEntryWithoutAStart(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	before := e.state()
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, Canceled: true}}})
	_, err := f.PublishShow(ctx, organiser, testReq)
	wantErr(t, err, ErrCalendarUnavailable)
	if e.state() != before {
		t.Fatal("a refused publish wrote")
	}
}

// A cancelled entry without a start answers Publish's repeat branch without a
// date: readEntry answers errNoStart (a dateless entry, cancelled or not),
// the repeat branch swallows it, and nothing is written.
func TestPublishShow_ARepeatWithACancelledEntryWithoutAStart(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	before := e.state()
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, Canceled: true}}})
	p, err := f.PublishShow(ctx, organiser, testReq)
	if err != nil || p.State != dbo4amastage.ShowStateScheduled || p.Start != nil || p.DurationMinutes != 0 {
		t.Fatalf("a repeat with a cancelled, dateless entry = %+v, %v", p, err)
	}
	if e.state() != before {
		t.Fatal("a publish repeat wrote")
	}
}
