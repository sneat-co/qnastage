package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// Schedules after the test clock (2026-11-20 18:00 UTC).
var (
	fri      = ShowSchedule{Date: "2026-11-21", Time: "18:00", TimeZone: "Europe/Dublin", UTCOffset: "+00:00", DurationMinutes: 60}
	friStart = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	sat      = ShowSchedule{Date: "2026-11-22", Time: "21:30", TimeZone: "Europe/Paris", UTCOffset: "+01:00", DurationMinutes: 45}
	satStart = time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC)
)

func datingEnv(t *testing.T) *env {
	t.Helper()
	e := planEnv(t)
	e.calendar = newFakeCalendar(e.db)
	e.f = e.facade(e.db)
	return e
}

func dateReq(s ShowSchedule) ShowDateRequest {
	return ShowDateRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Schedule: s}
}

func with(s ShowSchedule, change func(*ShowSchedule)) ShowSchedule {
	change(&s)
	return s
}

// datedPlan makes testShow, a plan dated fri.
func (e *env) datedPlan() *PlannedShow {
	e.t.Helper()
	e.plan(testRequestID)
	p, err := e.f.SetShowDate(context.Background(), organiser, dateReq(fri))
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// published dates testShow fri and publishes it (sweepAt = fri + 24 h),
// or, with noSweep, then clears sweepAt (a show no built step leaves so).
func (e *env) published(noSweep bool) {
	e.t.Helper()
	e.datedPlan()
	e.publishPlan(testShow)
	if noSweep {
		e.showUpdate(update.ByFieldName(dbo4askstage.FieldSweepAt, nil))
	}
}

func (e *env) showUpdate(updates ...update.Update) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4askstage.NewShowKey(testShow), updates)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// state is everything a dating step may touch: the snapshot and the entry.
func (e *env) state() string {
	return fmt.Sprint(e.snapshot(entryKey(testShow)))
}

func (e *env) entryOf() *fakeEntry { return e.calendar.entry(context.Background(), testShow) }

func wantStart(t *testing.T, p *PlannedShow, start time.Time, minutes int) {
	t.Helper()
	if p.Start == nil || !p.Start.Equal(start) || p.Start.Location() != time.UTC || p.DurationMinutes != minutes {
		t.Fatalf("date = %v, %d; want %v, %d", p.Start, p.DurationMinutes, start, minutes)
	}
}

// The step's reads all come first, then the port's read and write, then the
// step's writes: the in-memory database refuses a read after a write, as
// Firestore does. Pinned here, since every dating test relies on it.
func TestMemoryDB_RefusesAReadAfterAWrite(t *testing.T) {
	db := newEnv(t).db
	err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, record.NewRecordWithData(entryKey(testShow), &fakeEntry{Title: "x"})); err != nil {
			return err
		}
		_, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(testShow), new(dbo4askstage.ShowDbo)))
		return err
	})
	if err == nil {
		t.Fatal("a read after a write was allowed")
	}
}

func TestSetShowDate(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	p := e.plan(testRequestID)
	showBefore := raw(t, e.db, dal4askstage.NewShowKey(testShow))
	counted := &faultyDB{inner: e.db}
	got, err := e.facade(counted).SetShowDate(ctx, organiser, dateReq(fri))
	if err != nil {
		t.Fatal(err)
	}
	wantStart(t, got, friStart, 60)
	if got.ID != p.ID || got.Code != p.Code || got.Title != p.Title || got.State != dbo4askstage.ShowStatePlanning {
		t.Fatalf("answer = %+v", got)
	}
	// 1 read of the show, then the port's read and create; the show is not written (D2).
	if counted.ops != 3 || raw(t, e.db, dal4askstage.NewShowKey(testShow)) != showBefore {
		t.Fatalf("%d operations; show %s", counted.ops, raw(t, e.db, dal4askstage.NewShowKey(testShow)))
	}
	entry := e.entryOf()
	if entry == nil || entry.Title != "Studio Q&A" || entry.Schedule != fri || entry.Version != 1 || fmt.Sprint(entry.Ext) != "map[askstage:map[kind:show]]" {
		t.Fatalf("entry = %+v", entry)
	}
	// The planned page and the list read the date from the entry.
	byCode, err := e.f.ShowByCode(ctx, organiser, p.Code)
	if err != nil {
		t.Fatal(err)
	}
	wantStart(t, byCode, friStart, 60)
	// A second date: already dated, nothing written.
	before := e.state()
	_, err = e.f.SetShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrShowEntryExists)
	if e.state() != before {
		t.Fatal("a refused set wrote")
	}
	if fmt.Sprint(e.calendar.log()) != "[create create]" {
		t.Fatalf("calls = %v", e.calendar.log())
	}
}

func TestSetShowDate_Refusals(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.plan(testRequestID)
	past := with(fri, func(s *ShowSchedule) { s.Date, s.Time = "2026-11-20", "17:59" })
	for name, tc := range map[string]struct {
		req  ShowDateRequest
		want error
	}{
		"bad space":       {ShowDateRequest{ShowRequest: ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID}, Schedule: fri}, ErrBadRequest},
		"not a show ID":   {ShowDateRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: "hp8Fz"}, Schedule: fri}, ErrShowNotFound},
		"no such show":    {ShowDateRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}, Schedule: fri}, ErrShowNotFound},
		"another Space":   {ShowDateRequest{ShowRequest: ShowRequest{SpaceID: "space2", ShowID: testShow.ShowID}, Schedule: fri}, ErrShowNotFound},
		"no date":         {dateReq(with(fri, func(s *ShowSchedule) { s.Date = "" })), ErrBadRequest},
		"no time":         {dateReq(with(fri, func(s *ShowSchedule) { s.Time = "" })), ErrBadRequest},
		"no time zone":    {dateReq(with(fri, func(s *ShowSchedule) { s.TimeZone = "" })), ErrBadRequest},
		"no offset":       {dateReq(with(fri, func(s *ShowSchedule) { s.UTCOffset = "" })), ErrBadRequest},
		"no length":       {dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 0 })), ErrBadRequest},
		"negative length": {dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = -5 })), ErrBadRequest},
		"over a week":     {dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 7*24*60 + 1 })), ErrBadRequest},
		"unknown zone":    {dateReq(with(fri, func(s *ShowSchedule) { s.TimeZone = "Mars/Base" })), ErrBadRequest},
		"wrong offset":    {dateReq(with(fri, func(s *ShowSchedule) { s.TimeZone = "Europe/Paris" })), ErrBadRequest},
		"no such day":     {dateReq(with(fri, func(s *ShowSchedule) { s.Date = "2026-11-31" })), ErrBadRequest},
		"no such hour":    {dateReq(with(fri, func(s *ShowSchedule) { s.Time = "24:00" })), ErrBadRequest},
		"in the past":     {dateReq(past), ErrBadRequest},
	} {
		before := e.state()
		_, err := e.f.SetShowDate(ctx, organiser, tc.req)
		wantErrOrNil(t, name, err, tc.want)
		if e.state() != before || len(e.calendar.log()) != 0 {
			t.Fatalf("%s: a refused set wrote or called the calendar (%v)", name, e.calendar.log())
		}
	}
	// The start exactly now is not in the future; a minute later is.
	now := e.clock.now().Add(time.Minute).Truncate(time.Minute)
	e.clock.t = now
	_, err := e.f.SetShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.Date, s.Time = now.Format(time.DateOnly), now.Format("15:04") })))
	wantErr(t, err, ErrBadRequest)
	// The bounds pass at a week; a published show cannot gain a date (N-2).
	if _, err := e.f.SetShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 7 * 24 * 60 }))); err != nil {
		t.Fatalf("a week: %v", err)
	}
	e.plan(otherRequestID)
	e.publishPlan(otherShow)
	entry := raw(t, e.db, entryKey(otherShow))
	other := dateReq(sat)
	other.ShowID = otherShow.ShowID
	_, err = e.f.SetShowDate(ctx, organiser, other)
	wantErr(t, err, ErrInvalidState)
	if raw(t, e.db, entryKey(otherShow)) != entry {
		t.Fatal("a published show was dated again")
	}
}

// The port fails, or any storage operation fails (the step's or the port's):
// nothing is written, neither the show nor the entry.
func TestSetShowDate_AllOrNothing(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.plan(testRequestID)
	e.calendar.failOn = "create"
	before := e.state()
	_, err := e.f.SetShowDate(ctx, organiser, dateReq(fri))
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed port call left a write")
	}
	everyFault(t, func(e *env) {
		e.calendar = newFakeCalendar(e.db)
		e.spaceRoles = defaultSpaceRoles()
		e.f = e.facade(e.db)
		e.plan(testRequestID)
	},
		func(e *env, f *Facade) error { _, err := f.SetShowDate(ctx, organiser, dateReq(fri)); return err }, entryKey(testShow))
}

func TestChangeShowDate_APlanMovesFreely(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.plan(testRequestID)
	// An undated plan has no entry to change.
	before := e.state()
	_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(fri))
	wantErr(t, err, ErrShowEntryNotFound)
	if e.state() != before {
		t.Fatal("a refused change wrote")
	}
	if _, err := e.f.SetShowDate(ctx, organiser, dateReq(fri)); err != nil {
		t.Fatal(err)
	}
	showBefore := raw(t, e.db, dal4askstage.NewShowKey(testShow))
	// Five moves and a length change while planning (D4): the show record is untouched.
	for n := range 5 {
		s := with(sat, func(s *ShowSchedule) { s.Time = fmt.Sprintf("1%d:00", n) })
		got, err := e.f.ChangeShowDate(ctx, organiser, dateReq(s))
		if err != nil {
			t.Fatalf("move %d: %v", n, err)
		}
		if e.entryOf().Schedule != s || got.Start == nil {
			t.Fatalf("move %d: entry %+v", n, e.entryOf())
		}
	}
	counted := &faultyDB{inner: e.db}
	got, err := e.facade(counted).ChangeShowDate(ctx, organiser, dateReq(with(sat, func(s *ShowSchedule) { s.DurationMinutes = 90 })))
	if err != nil {
		t.Fatal(err)
	}
	wantStart(t, got, satStart, 90)
	if counted.ops != 3 || raw(t, e.db, dal4askstage.NewShowKey(testShow)) != showBefore || e.entryOf().Version != 7 {
		t.Fatalf("%d operations, version %d, show %s", counted.ops, e.entryOf().Version, raw(t, e.db, dal4askstage.NewShowKey(testShow)))
	}
}

func TestChangeShowDate_APublishedShowMovesTwice(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.published(false)
	sweep := func() time.Time { return *e.show().SweepAt }
	// A length change alone is not a move (N-3).
	if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 90 }))); err != nil {
		t.Fatal(err)
	}
	if s := e.show(); s.Moves.Count != 0 || !sweep().Equal(friStart.Add(24*time.Hour)) || e.entryOf().Schedule.DurationMinutes != 90 {
		t.Fatalf("show %+v, entry %+v", s, e.entryOf())
	}
	// Two moves: each counts and carries the no-start deadline with it.
	counted := &faultyDB{inner: e.db}
	if _, err := e.facade(counted).ChangeShowDate(ctx, organiser, dateReq(sat)); err != nil {
		t.Fatal(err)
	}
	if s := e.show(); counted.ops != 4 || s.Moves.Count != 1 || !sweep().Equal(satStart.Add(24*time.Hour)) || e.entryOf().Schedule != sat {
		t.Fatalf("%d operations, show %+v", counted.ops, s)
	}
	if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(fri)); err != nil {
		t.Fatal(err)
	}
	if s := e.show(); s.Moves.Count != 2 || !sweep().Equal(friStart.Add(24*time.Hour)) {
		t.Fatalf("show %+v", s)
	}
	// A third: refused, nothing written. A length change still passes.
	before := e.state()
	_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrMovesLimit)
	if e.state() != before {
		t.Fatal("a refused move wrote")
	}
	if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.DurationMinutes = 120 }))); err != nil {
		t.Fatal(err)
	}
	if e.show().Moves.Count != 2 || e.entryOf().Schedule.DurationMinutes != 120 {
		t.Fatal("a length change after the limit")
	}
	// The same wall time in another zone is another instant: a move.
	e.showUpdate(update.ByFieldPath([]string{dbo4askstage.FieldMoves, dbo4askstage.FieldCount}, 1))
	if _, err := e.f.ChangeShowDate(ctx, organiser, dateReq(with(fri, func(s *ShowSchedule) { s.TimeZone, s.UTCOffset = "Europe/Paris", "+01:00" }))); err != nil {
		t.Fatal(err)
	}
	if e.show().Moves.Count != 2 {
		t.Fatal("another zone was not a move")
	}
}

// The rule the move count rests on (docs/slice6-plan.md, 4.1): after
// Publish, sweepAt equals the entry's start + 24 h after every dating step,
// accepted or refused, so sweepAt − 24 h is the current start.
func TestChangeShowDate_SweepAtFollowsTheEntryStart(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.published(false)
	check := func(step string) {
		t.Helper()
		brief, err := e.calendar.HappeningBrief(ctx, testShow.SpaceID, testShow.ShowID)
		if err != nil || brief == nil {
			t.Fatalf("%s: brief %v, %v", step, brief, err)
		}
		if s := e.show(); s.SweepAt == nil || !s.SweepAt.Equal(brief.Start.Add(24*time.Hour)) {
			t.Fatalf("%s: sweepAt %v, entry start %v", step, s.SweepAt, brief.Start)
		}
	}
	check("after Publish")
	for n, s := range []ShowSchedule{
		with(fri, func(s *ShowSchedule) { s.DurationMinutes = 90 }), // length only
		sat, // a move
		with(sat, func(s *ShowSchedule) { s.TimeZone, s.UTCOffset, s.Time = "Europe/Dublin", "+00:00", "20:30" }), // same instant, other zone
		fri, // the second move
		with(sat, func(s *ShowSchedule) { s.Time = "09:00" }), // a third: refused
		with(fri, func(s *ShowSchedule) { s.DurationMinutes = 30 }),
	} {
		_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(s))
		if n == 4 {
			wantErr(t, err, ErrMovesLimit)
		} else if err != nil {
			t.Fatalf("change %d: %v", n, err)
		}
		check(fmt.Sprintf("change %d", n))
	}
	if e.show().Moves.Count != 2 {
		t.Fatalf("moves = %d", e.show().Moves.Count)
	}
}

func TestChangeShowDate_APublishedShowWithoutSweepAtCountsAMove(t *testing.T) {
	e := datingEnv(t)
	e.published(true)
	if _, err := e.f.ChangeShowDate(context.Background(), organiser, dateReq(fri)); err != nil {
		t.Fatal(err)
	}
	if s := e.show(); s.Moves.Count != 1 || !s.SweepAt.Equal(friStart.Add(24*time.Hour)) {
		t.Fatalf("show %+v", s)
	}
}

// A published show's entry that is gone is never recreated; a show that went
// live, ended or was cancelled keeps its date (N-4).
func TestChangeShowDate_Refusals(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.published(false)
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, entryKey(testShow))
	}); err != nil {
		t.Fatal(err)
	}
	before := e.state()
	_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrShowEntryNotFound)
	if e.state() != before {
		t.Fatal("a refused change wrote")
	}
	for _, state := range []string{dbo4askstage.ShowStateLive, dbo4askstage.ShowStateEnded, dbo4askstage.ShowStateCancelled, "ending"} {
		e.showUpdate(update.ByFieldName(dbo4askstage.FieldState, state))
		calls := len(e.calendar.log())
		_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
		wantErr(t, err, ErrInvalidState)
		if len(e.calendar.log()) != calls {
			t.Fatalf("%s: the calendar was called", state)
		}
	}
	// No Space roles port, no calendar: the slice 5 order, then unavailable.
	_, err = newFacade(e.db, Options{Now: e.clock.now, ShowEntries: e.calendar}).ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrShowNotFound)
	_, err = newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrCalendarUnavailable)
	_, err = e.f.ChangeShowDate(ctx, organiser, dateReq(with(sat, func(s *ShowSchedule) { s.UTCOffset = "+02:00" })))
	wantErr(t, err, ErrBadRequest)
}

func TestChangeShowDate_AllOrNothing(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.published(false)
	e.calendar.failOn = "schedule"
	before := e.state()
	_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed port call left a write")
	}
	// The move writes the show after the port: a fault there rolls the entry back.
	everyFault(t, func(e *env) {
		e.calendar = newFakeCalendar(e.db)
		e.spaceRoles = defaultSpaceRoles()
		e.f = e.facade(e.db)
		e.published(false)
	},
		func(e *env, f *Facade) error { _, err := f.ChangeShowDate(ctx, organiser, dateReq(sat)); return err }, entryKey(testShow))
}

func TestRemoveShowDate(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	showBefore := raw(t, e.db, dal4askstage.NewShowKey(testShow))
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}
	got, err := e.f.RemoveShowDate(ctx, organiser, req)
	if err != nil || got.Start != nil || got.ID != testShow.ShowID {
		t.Fatalf("remove = %+v, %v", got, err)
	}
	if e.entryOf() != nil || raw(t, e.db, dal4askstage.NewShowKey(testShow)) != showBefore {
		t.Fatal("the entry is still there, or the show changed")
	}
	byCode, err := e.f.ShowByCode(ctx, organiser, got.Code)
	if err != nil || byCode.Start != nil {
		t.Fatalf("show_by_code = %+v, %v", byCode, err)
	}
	// A repeat answers success and writes nothing; then the plan can be dated again.
	before := e.state()
	if _, err := e.f.RemoveShowDate(ctx, organiser, req); err != nil || e.state() != before {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := e.f.SetShowDate(ctx, organiser, dateReq(sat)); err != nil {
		t.Fatal(err)
	}
	// Refusals: a published show keeps its entry (N-2); no calendar; no such show.
	e.calendar.failOn = "delete"
	before = e.state()
	_, err = e.f.RemoveShowDate(ctx, organiser, req)
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed port call left a write")
	}
	e.calendar.failOn = ""
	e.publishPlan(testShow)
	_, err = e.f.RemoveShowDate(ctx, organiser, req)
	wantErr(t, err, ErrInvalidState)
	if e.entryOf() == nil {
		t.Fatal("a published show lost its entry")
	}
	_, err = newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).RemoveShowDate(ctx, organiser, req)
	wantErr(t, err, ErrCalendarUnavailable)
	_, err = e.f.RemoveShowDate(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID})
	wantErr(t, err, ErrShowNotFound)
	_, err = e.f.RemoveShowDate(ctx, organiser, ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID})
	wantErr(t, err, ErrBadRequest)
	everyFault(t, func(e *env) {
		e.calendar = newFakeCalendar(e.db)
		e.spaceRoles = defaultSpaceRoles()
		e.f = e.facade(e.db)
		e.datedPlan()
	},
		func(e *env, f *Facade) error { _, err := f.RemoveShowDate(ctx, organiser, req); return err }, entryKey(testShow))
}

// Rename (Sheet 1b): a dated plan's new title is the entry's too, in the same
// transaction; an agenda change makes no calendar call.
func TestEditShow_RenamesTheEntry(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}
	if _, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("AMA: home studios")}); err != nil {
		t.Fatal(err)
	}
	if e.entryOf().Title != "AMA: home studios" || e.show().Title != "AMA: home studios" || e.entryOf().Version != 2 {
		t.Fatalf("entry %+v", e.entryOf())
	}
	// The agenda alone, or the same title with it: no calendar call.
	for _, edit := range []EditShowRequest{{ShowRequest: req, Description: strp("Agenda")}, {ShowRequest: req, Title: strp("AMA: home studios"), Description: strp("Agenda 2")}} {
		if _, err := e.f.EditShow(ctx, organiser, edit); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(e.calendar.log()) != "[create title]" || e.show().Description != "Agenda 2" {
		t.Fatalf("calls = %v", e.calendar.log())
	}
	// The port fails: neither title changes.
	e.calendar.failOn = "title"
	before := e.state()
	_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("Other")})
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed port call left a write")
	}
	e.calendar.failOn = ""
	// An undated plan: the port finds no entry, and the show is renamed.
	other := e.plan(otherRequestID)
	if _, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: other.ID}, Title: strp("Undated")}); err != nil {
		t.Fatal(err)
	}
	if readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(otherShow)).Title != "Undated" || raw(t, e.db, entryKey(otherShow)) != "absent" {
		t.Fatal("the undated plan's rename")
	}
	// An entry with the show's ID but not the show marker is a fault: nothing written.
	e.setRecord(entryKey(otherShow), &fakeEntry{Title: "Someone else's"})
	before = fmt.Sprint(e.snapshot(entryKey(otherShow), dal4askstage.NewShowKey(otherShow)))
	_, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: other.ID}, Title: strp("Again")})
	wantErr(t, err, errNotAShowEntry)
	if fmt.Sprint(e.snapshot(entryKey(otherShow), dal4askstage.NewShowKey(otherShow))) != before {
		t.Fatal("a refused rename wrote")
	}
	everyFault(t, func(e *env) {
		e.calendar = newFakeCalendar(e.db)
		e.spaceRoles = defaultSpaceRoles()
		e.f = e.facade(e.db)
		e.datedPlan()
	},
		func(e *env, f *Facade) error {
			_, err := f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("New")})
			return err
		}, entryKey(testShow))
}

// Delete a plan (Sheet 1b): a dated plan, its code and its entry go together,
// or none of them (D3's example).
func TestDeleteShow_DeletesTheEntry(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	p := e.datedPlan()
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}
	e.calendar.failOn = "delete"
	before := e.state()
	wantErr(t, e.f.DeleteShow(ctx, organiser, req), errFault)
	if e.state() != before {
		t.Fatal("a failed port call left a write")
	}
	e.calendar.failOn = ""
	if err := e.f.DeleteShow(ctx, organiser, req); err != nil {
		t.Fatal(err)
	}
	if exists(t, e.db, dal4askstage.NewShowKey(testShow)) || e.entryOf() != nil {
		t.Fatal("the show or its entry is still there")
	}
	for _, c := range e.claims() {
		if string(c.Slug) == p.Code && !c.Tombstoned {
			t.Fatal("the code was not retired")
		}
	}
	// An undated plan: the port finds nothing, the plan is deleted.
	e.plan(otherRequestID)
	if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}); err != nil {
		t.Fatal(err)
	}
	if exists(t, e.db, dal4askstage.NewShowKey(otherShow)) || fmt.Sprint(e.calendar.log()) != "[create delete delete delete]" {
		t.Fatalf("calls = %v", e.calendar.log())
	}
	everyFault(t, func(e *env) {
		e.calendar = newFakeCalendar(e.db)
		e.spaceRoles = defaultSpaceRoles()
		e.f = e.facade(e.db)
		e.datedPlan()
	},
		func(e *env, f *Facade) error { return f.DeleteShow(ctx, organiser, req) }, entryKey(testShow))
}

// The planned page and the list read each plan's date from its entry (D2);
// a failed read is answered as one (the caller is an owner or admin).
func TestPlannedShows_CarryTheirDate(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	undated := e.plan(otherRequestID)
	shows, err := e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(shows) != 2 {
		t.Fatalf("list = %v, %v", shows, err)
	}
	for _, s := range shows {
		if s.ID == undated.ID {
			if s.Start != nil || s.DurationMinutes != 0 {
				t.Fatalf("an undated plan has a date: %+v", s)
			}
			continue
		}
		wantStart(t, s, friStart, 60)
	}
	// A failed calendar read leaves the date out (logged); the plans are still answered.
	broken := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(), Happenings: fakeHappenings{err: errFault, brief: &calendariusmodels.HappeningBrief{Start: friStart, DurationMinutes: 60}}})
	listed, err := broken.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(listed) != 2 || listed[0].Start != nil || listed[1].Start != nil {
		t.Fatalf("list with a failing calendar = %v, %v", listed, err)
	}
	byCode, err := broken.ShowByCode(ctx, organiser, e.show().Code)
	if err != nil || byCode.ID != testShow.ShowID || byCode.Start != nil || byCode.DurationMinutes != 0 {
		t.Fatalf("show_by_code with a failing calendar = %+v, %v", byCode, err)
	}
	// Without the Happenings port a plan has no date.
	bare, err := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || bare[0].Start != nil || bare[1].Start != nil {
		t.Fatalf("list without the port = %v, %v", bare, err)
	}
}

// R5 for the dating steps: only the Space's owner and admins; everyone else,
// and every caller without the Space roles port, gets ErrShowNotFound and
// nothing is written or asked of the calendar. A role lookup that fails
// answers the same for a dated plan and a show that never existed.
func TestDatingSteps_WhoMayAct(t *testing.T) {
	ctx := context.Background()
	steps := map[string]func(f *Facade, c Caller, id string) error{
		"set": func(f *Facade, c Caller, id string) error {
			r := dateReq(sat)
			r.ShowID = id
			_, err := f.SetShowDate(ctx, c, r)
			return err
		},
		"change": func(f *Facade, c Caller, id string) error {
			r := dateReq(sat)
			r.ShowID = id
			_, err := f.ChangeShowDate(ctx, c, r)
			return err
		},
		"remove": func(f *Facade, c Caller, id string) error {
			_, err := f.RemoveShowDate(ctx, c, ShowRequest{SpaceID: testShow.SpaceID, ShowID: id})
			return err
		},
		"publish": func(f *Facade, c Caller, id string) error {
			_, err := f.PublishShow(ctx, c, ShowRequest{SpaceID: testShow.SpaceID, ShowID: id})
			return err
		},
	}
	for name, step := range steps {
		for _, who := range []struct {
			name   string
			caller Caller
			unwire bool
			pass   bool
		}{
			{"anonymous", Caller{}, false, false},
			{"non-member", planOutside, false, false},
			{"member", planMember, false, false},
			{"a host of a show", hostUser, false, false},
			{"admin", planAdmin, false, true},
			{"owner", Caller{UserID: organiser.UserID}, false, true},
			{"owner, roles port unwired", organiser, true, false},
		} {
			t.Run(name+"/"+who.name, func(t *testing.T) {
				e := datingEnv(t)
				e.spaceRoles = planRoles()
				e.f = e.facade(e.db)
				if name != "set" {
					e.datedPlan()
				} else {
					e.plan(testRequestID)
				}
				f := e.f
				if who.unwire {
					f = newFacade(e.db, Options{Now: e.clock.now, ShowEntries: e.calendar})
				}
				calls := len(e.calendar.log())
				before := e.state()
				err := step(f, who.caller, testShow.ShowID)
				if who.pass {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				wantErr(t, err, ErrShowNotFound)
				if e.state() != before || len(e.calendar.log()) != calls {
					t.Fatal("a refused step wrote or called the calendar")
				}
			})
		}
		t.Run(name+"/roles lookup fails", func(t *testing.T) {
			e := datingEnv(t)
			e.datedPlan()
			f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: &fakeSpaceRoles{err: errFault}, ShowEntries: e.calendar})
			before := e.state()
			dated, never := step(f, organiser, testShow.ShowID), step(f, organiser, otherShow.ShowID)
			if !errors.Is(dated, errFault) || !errors.Is(never, errFault) || fmt.Sprint(dated) != fmt.Sprint(never) || e.state() != before {
				t.Fatalf("a dated plan %v, a show never made %v", dated, never)
			}
		})
	}
}

// The fake keeps the port's contract for the cancel operations too, which no
// built step calls yet (docs/slice6-plan.md, 4.8).
func TestFakeCalendar_Cancels(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.datedPlan()
	run := func(op func(tx dal.ReadwriteTransaction) error) error {
		return e.db.RunReadwriteTransaction(ctx, func(_ context.Context, tx dal.ReadwriteTransaction) error { return op(tx) })
	}
	c := e.calendar
	wantErr(t, run(func(tx dal.ReadwriteTransaction) error {
		return c.CancelShowEntryBySystem(ctx, tx, otherShow, CancelReasonNoStart)
	}), ErrShowEntryNotFound)
	for _, bad := range []func(tx dal.ReadwriteTransaction) error{
		func(tx dal.ReadwriteTransaction) error {
			return c.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonNoStart)
		},
		func(tx dal.ReadwriteTransaction) error {
			return c.CancelShowEntry(ctx, tx, "", testShow, CancelReasonCancelledBeforeLive)
		},
		func(tx dal.ReadwriteTransaction) error {
			return c.CancelShowEntryBySystem(ctx, tx, testShow, CancelReasonCancelledBeforeLive)
		},
	} {
		if run(bad) == nil {
			t.Fatal("the fake took a cancel the port refuses")
		}
	}
	if err := run(func(tx dal.ReadwriteTransaction) error {
		return c.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonCancelledBeforeLive)
	}); err != nil {
		t.Fatal(err)
	}
	if err := run(func(tx dal.ReadwriteTransaction) error {
		return c.CancelShowEntryBySystem(ctx, tx, testShow, CancelReasonPaymentReturned)
	}); err != nil {
		t.Fatal(err)
	}
	if got := e.entryOf(); got.Status != "canceled" || *got.Canceled != (fakeCancel{By: organiser.UserID, Reason: CancelReasonCancelledBeforeLive}) || got.Version != 2 {
		t.Fatalf("entry = %+v", got)
	}
	if !slices.Contains(c.log(), "cancelBySystem") {
		t.Fatal("calls")
	}
}

// A title the calendar would refuse (surrounding whitespace, invalid UTF-8) is
// refused at create and edit (400), so a plan can always be dated and renamed
// once dated; the fake refuses it too, as the real adapter does.
func TestPlanTitles_AreValidCalendarTitles(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	for _, title := range []string{" AMA", "AMA ", "AMA\n", "\tAMA", "AMA \xff"} {
		r := createReq("rq-title-check-0001")
		r.Title = title
		_, _, err := e.f.CreateShow(ctx, organiser, r)
		wantErr(t, err, ErrBadRequest)
	}
	e.datedPlan()
	before := e.state()
	_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Title: strp("Renamed ")})
	wantErr(t, err, ErrBadRequest)
	if e.state() != before || len(e.calendar.log()) != 1 {
		t.Fatal("a refused rename wrote or called the calendar")
	}
	// Inner spaces are fine on both sides.
	if _, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Title: strp("AMA:  home studios")}); err != nil {
		t.Fatal(err)
	}
	if e.entryOf().Title != "AMA:  home studios" {
		t.Fatalf("entry title %q", e.entryOf().Title)
	}
	if validEntry("AMA ", fri) == nil || validEntry("AMA", with(fri, func(s *ShowSchedule) { s.UTCOffset = "+05:00" })) == nil || validEntry("AMA", fri) != nil {
		t.Fatal("the fake does not keep the contract's entry rules")
	}
}
