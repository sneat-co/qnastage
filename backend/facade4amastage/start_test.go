package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// Going live for a free text show (Sheet 1d, G1 and C-5; docs/slice10-plan.md).

// The step's records, exactly: the show's state (live) and sweepAt (now +
// 6 h); the list's v; the note's v, at and state (live). The stamp's
// submissions, the controls, the claim and the calendar entry are untouched,
// and the calendar is only read. The answer is the show as Publish answers
// it: state live, with its date from the entry.
func TestStartShow_TheWrites(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	beforeShow, beforeOpen, beforeStamp := e.readShow(), e.open(), e.stamp()
	claims, calls := fmt.Sprint(e.claims()), len(e.calendar.log())
	e.clock.t = friStart // the window opens 30 minutes before; at the start it is open
	p, err := e.f.StartShow(ctx, organiser, testReq)
	if err != nil {
		t.Fatal(err)
	}
	now := e.clock.now()
	want := *published
	want.State = dbo4amastage.ShowStateLive
	if fmt.Sprint(*p) != fmt.Sprint(want) {
		t.Fatalf("answer = %+v, want %+v", p, want)
	}
	wantStart(t, p, friStart, 60)
	s := e.readShow()
	beforeShow.State, beforeShow.SweepAt = dbo4amastage.ShowStateLive, s.SweepAt
	if jsonOf(t, s) != jsonOf(t, beforeShow) || s.SweepAt == nil || !s.SweepAt.Equal(now.Add(6*time.Hour)) {
		t.Fatalf("show:\n%+v\nwant\n%+v (sweepAt %v)", s, beforeShow, s.SweepAt)
	}
	beforeOpen.V = beforeOpen.V + 1
	if jsonOf(t, e.open()) != jsonOf(t, beforeOpen) {
		t.Fatalf("open = %+v", e.open())
	}
	beforeStamp.V, beforeStamp.At, beforeStamp.State = beforeOpen.V, now, dbo4amastage.StampLive
	if *e.stamp() != *beforeStamp {
		t.Fatalf("stamp = %+v, want %+v", e.stamp(), beforeStamp)
	}
	if fmt.Sprint(e.claims()) != claims || fmt.Sprint(e.calendar.log()[calls:]) != "[read]" {
		t.Fatalf("the claim changed, or the calendar calls were %v", e.calendar.log()[calls:])
	}
}

// A repeat on a live show answers the show as it is now and writes nothing
// (2 reads, 0 writes); it tolerates a missing entry or one without a start,
// answering without a date. A fault reading the entry is still a fault.
func TestStartShow_ARepeatAnswersLive(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart
	first, err := e.f.StartShow(ctx, organiser, testReq)
	if err != nil {
		t.Fatal(err)
	}
	before := e.state()
	counted := &faultyDB{inner: e.db}
	again, err := e.facade(counted).StartShow(ctx, organiser, testReq)
	if err != nil || fmt.Sprint(*again) != fmt.Sprint(*first) || e.state() != before || counted.ops != 2 {
		t.Fatalf("repeat = %+v, %v; %d storage operations, state changed %v", again, err, counted.ops, e.state() != before)
	}
	// A live show whose entry is gone answers without a date.
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, entryKey(testShow))
	}); err != nil {
		t.Fatal(err)
	}
	gone, err := e.f.StartShow(ctx, organiser, testReq)
	if err != nil || gone.Start != nil || gone.State != dbo4amastage.ShowStateLive {
		t.Fatalf("repeat without an entry = %+v, %v", gone, err)
	}
	// A live show whose entry has no start answers without a date too.
	noStart := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, DurationMinutes: 60}}})
	dated, err := noStart.StartShow(ctx, organiser, testReq)
	if err != nil || dated.Start != nil || dated.State != dbo4amastage.ShowStateLive {
		t.Fatalf("repeat without a start = %+v, %v", dated, err)
	}
	// A fault reading the entry is still a fault.
	e.calendar.failOn = "read"
	_, err = e.f.StartShow(ctx, organiser, testReq)
	wantErr(t, err, errFault)
}

// Every refusal writes nothing and calls no calendar step, in the sheet's
// order: the level, a charge and a refund are refused before any state
// branch; a live show is the repeat; planning, ended, cancelled and any
// other state are refused; a missing entry, a cancelled entry, too early and
// too late are refused.
func TestStartShow_Refusals(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		setup func(e *env)
		req   ShowRequest
		want  error
		calls int
		clock time.Time // zero: the planned start, inside the window
	}{
		"a plan":      {func(e *env) { e.datedPlan() }, testReq, ErrInvalidState, 0, time.Time{}},
		"undated":     {func(e *env) { e.plan(testRequestID) }, testReq, ErrInvalidState, 0, time.Time{}},
		"ended":       {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "ended")) }, testReq, ErrInvalidState, 0, time.Time{}},
		"cancelled":   {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "cancelled")) }, testReq, ErrInvalidState, 0, time.Time{}},
		"other state": {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "paid")) }, testReq, ErrInvalidState, 0, time.Time{}},
		"video": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldPath([]string{dbo4amastage.FieldLevel, dbo4amastage.FieldKind}, "video"))
		}, testReq, ErrInvalidState, 0, time.Time{}},
		"a charge": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "paid"}))
		}, testReq, ErrInvalidState, 0, time.Time{}},
		"a refund": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldName("refund", map[string]any{"reason": "x", "state": "done", "at": "2026-11-21T00:00:00Z"}))
		}, testReq, ErrInvalidState, 0, time.Time{}},
		"no entry": {func(e *env) {
			e.publishedShow()
			if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Delete(ctx, entryKey(testShow))
			}); err != nil {
				e.t.Fatal(err)
			}
		}, testReq, ErrShowEntryNotFound, 1, time.Time{}},
		"entry cancelled": {func(e *env) {
			e.publishedShow()
			if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return e.calendar.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonCancelledBeforeLive)
			}); err != nil {
				e.t.Fatal(err)
			}
		}, testReq, ErrInvalidState, 1, time.Time{}},
		"too early": {func(e *env) {
			e.publishedShow()
		}, testReq, ErrInvalidState, 1, friStart.Add(-31 * time.Minute)}, // the window opens at start − 30 min
		"too late": {func(e *env) {
			e.publishedShow()
		}, testReq, ErrInvalidState, 1, friStart.Add(24 * time.Hour)},
		"no such show":  {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}, ErrShowNotFound, 0, time.Time{}},
		"not a show ID": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: "sh_x"}, ErrShowNotFound, 0, time.Time{}},
		"bad space":     {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID}, ErrBadRequest, 0, time.Time{}},
		"another Space": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "space2", ShowID: testShow.ShowID}, ErrShowNotFound, 0, time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			tc.setup(e)
			// Each refusal is reached for its own reason: the clock starts
			// inside the window (at the planned start); only the window
			// refusals move it.
			e.clock.t = friStart
			if !tc.clock.IsZero() {
				e.clock.t = tc.clock
			}
			before, calls := e.state(), len(e.calendar.log())
			_, err := e.f.StartShow(ctx, organiser, tc.req)
			wantErr(t, err, tc.want)
			if e.state() != before || len(e.calendar.log())-calls != tc.calls {
				t.Fatalf("a refused start wrote, or called the calendar %v", e.calendar.log()[calls:])
			}
		})
	}
	// Without the calendar port: unavailable, nothing read.
	e := datingEnv(t)
	e.publishedShow()
	before := e.state()
	counted := &faultyDB{inner: e.db}
	_, err := newFacade(counted, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).StartShow(ctx, organiser, testReq)
	wantErr(t, err, ErrCalendarUnavailable)
	if e.state() != before || counted.ops != 0 {
		t.Fatalf("an unwired start wrote, or made %d storage operations", counted.ops)
	}
	// An entry without a start fails closed.
	e = datingEnv(t)
	e.publishedShow()
	before = e.state()
	noStart := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, DurationMinutes: 60}}})
	_, err = noStart.StartShow(ctx, organiser, testReq)
	wantErr(t, err, ErrCalendarUnavailable)
	if e.state() != before {
		t.Fatal("a start with no entry start wrote")
	}
	// A calendar fault is the step's fault, and nothing is written.
	e.calendar.failOn = "read"
	_, err = e.f.StartShow(ctx, organiser, testReq)
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed start wrote")
	}
}

// A cancelled entry that the adapter also left without a start is still a
// cancellation, not a faulty adapter: cancelled is checked before "no start",
// so the answer is ErrInvalidState, not ErrCalendarUnavailable.
func TestStartShow_ACancelledEntryWithoutAStartIsCancelled(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	before := e.state()
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, Canceled: true}}})
	_, err := f.StartShow(ctx, organiser, testReq)
	wantErr(t, err, ErrInvalidState)
	if e.state() != before {
		t.Fatal("a refused start wrote")
	}
}

// A port that answers no entry and no error is a missing entry on the
// scheduled path: ErrShowEntryNotFound, and nothing is written.
func TestStartShow_ANilEntryIsMissing(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	before := e.state()
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, nil}})
	_, err := f.StartShow(ctx, organiser, testReq)
	wantErr(t, err, ErrShowEntryNotFound)
	if e.state() != before {
		t.Fatal("a refused start wrote")
	}
}

// A cancelled entry without a start reaches the live repeat branch as a
// non-nil entry (readEntryBrief leaves the no-start refusal to the caller):
// the answer is still without a date, never a zero date, and nothing is
// written.
func TestStartShow_ALiveRepeatWithACancelledEntryWithoutAStart(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.goLive()
	e.clock.t = friStart
	before := e.state()
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, Canceled: true}}})
	p, err := f.StartShow(ctx, organiser, testReq)
	if err != nil || p.State != dbo4amastage.ShowStateLive || p.Start != nil || p.DurationMinutes != 0 {
		t.Fatalf("a live repeat with a cancelled, dateless entry = %+v, %v", p, err)
	}
	if e.state() != before {
		t.Fatal("a live repeat wrote")
	}
}

// Only a free text show is this route's: a video level, a charge or a refund
// is refused in every state it could otherwise start from — scheduled and
// live alike — before the calendar is read, so a live show carrying any of
// them is refused rather than answered as a live repeat.
func TestStartShow_OnlyAFreeTextShow(t *testing.T) {
	ctx := context.Background()
	charge := update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "paid"})
	refund := update.ByFieldName("refund", map[string]any{"reason": "host_cancelled", "state": "done", "at": "2026-11-21T00:00:00Z"})
	video := update.ByFieldPath([]string{dbo4amastage.FieldLevel, dbo4amastage.FieldKind}, "video")
	for name, change := range map[string]update.Update{"a charge": charge, "a refund": refund, "a video level": video} {
		for _, state := range []string{dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive} {
			e := datingEnv(t)
			e.publishedShow()
			e.showUpdate(update.ByFieldName(dbo4amastage.FieldState, state), change)
			e.clock.t = friStart // inside the window
			before, calls := e.state(), len(e.calendar.log())
			_, err := e.f.StartShow(ctx, organiser, testReq)
			if !errors.Is(err, ErrInvalidState) || e.state() != before || len(e.calendar.log()) != calls {
				t.Fatalf("%s, %s: %v, wrote, or read the calendar", name, state, err)
			}
		}
	}
}

// The window is exact: from start − 30 minutes (inclusive) until start + 24
// hours (exclusive). A nanosecond before it opens, or exactly at the close,
// is refused; the opening instant and the instant just before the close start.
func TestStartShow_WindowBoundaries(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		at   time.Time
		want error
	}{
		"start − 30 min − 1 ns": {friStart.Add(-30*time.Minute - time.Nanosecond), ErrInvalidState},
		"start − 30 min":        {friStart.Add(-30 * time.Minute), nil},
		"start + 24 h − 1 ns":   {friStart.Add(24*time.Hour - time.Nanosecond), nil},
		"start + 24 h":          {friStart.Add(24 * time.Hour), ErrInvalidState},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.publishedShow()
			before := e.state()
			e.clock.t = tc.at
			p, err := e.f.StartShow(ctx, organiser, testReq)
			if tc.want != nil {
				wantErr(t, err, tc.want)
				if e.state() != before {
					t.Fatal("a refused start wrote")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.State != dbo4amastage.ShowStateLive {
				t.Fatalf("answer = %+v, want live", p)
			}
			wantStart(t, p, friStart, 60)
		})
	}
}

// A fault at any storage operation leaves the show, the list, the note, the
// claim and the entry unchanged.
func TestStartShow_EveryStorageFault(t *testing.T) {
	everyFault(t, func(e *env) {
		e.spaceRoles = defaultSpaceRoles()
		e.calendar = newFakeCalendar(e.db)
		e.f = e.facade(e.db)
		e.publishedShow()
		e.clock.t = friStart
	}, func(e *env, f *Facade) error {
		_, err := f.StartShow(context.Background(), organiser, testReq)
		return err
	}, entryKey(testShow))
}

// now is read from the clock inside each attempt: a transaction retried
// after the clock moved writes the retry's time, not the first attempt's.
func TestStartShow_NowIsRereadPerAttempt(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart
	db := &retryOnceDB{inner: e.db, armed: true}
	f := e.facade(db)
	db.between = func() { e.clock.t = e.clock.t.Add(time.Hour) }
	if _, err := f.StartShow(context.Background(), organiser, testReq); err != nil {
		t.Fatal(err)
	}
	s := e.readShow()
	if s.State != dbo4amastage.ShowStateLive || s.SweepAt == nil || !s.SweepAt.Equal(friStart.Add(7*time.Hour)) {
		t.Fatalf("show = %+v, want sweepAt %v", s, friStart.Add(7*time.Hour))
	}
	if b := e.stamp(); !b.At.Equal(friStart.Add(time.Hour)) {
		t.Fatalf("stamp.at = %v, want %v (the retry's now)", b.At, friStart.Add(time.Hour))
	}
}

// Two Go lives at once (owner and admin, two instances), held together after
// both read the show: the loser re-reads a live show and answers as it is;
// both answer live with the date, and the note's version is raised once.
func TestStartShow_TwoAtOnce(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart
	d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
	fs := e.raceFacades(d)
	var answers [2]*PlannedShow
	var errs [2]error
	var wg sync.WaitGroup
	for i, c := range [2]Caller{organiser, planAdmin} {
		wg.Go(func() { answers[i], errs[i] = fs[i].StartShow(context.Background(), c, testReq) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || answers[0].State != dbo4amastage.ShowStateLive || answers[1].State != dbo4amastage.ShowStateLive ||
		answers[0].Start == nil || answers[1].Start == nil {
		t.Fatalf("answers %+v %+v, %v", answers[0], answers[1], errs)
	}
	if fmt.Sprint(*answers[0]) != fmt.Sprint(*answers[1]) {
		t.Fatalf("answers differ: %+v, %+v", answers[0], answers[1])
	}
	if e.open().V != 1 || e.stamp().V != 1 || e.stamp().State != dbo4amastage.StampLive {
		t.Fatalf("open v %d, stamp v %d, state %s", e.open().V, e.stamp().V, e.stamp().State)
	}
	if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
		t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
	}
}

// StartShow and CancelShow at once, held together after both read the show:
// one commits (the show goes live or is cancelled), the other is refused with
// ErrInvalidState; the show, the note, the list and the entry are one or the
// other's, whole, and the list's version is raised once.
func TestStartShow_RacingACancel(t *testing.T) {
	ctx := context.Background()
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.t = friStart
		d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
		fs := e.raceFacades(d)
		var start *PlannedShow
		var startErr, cancelErr error
		var wg sync.WaitGroup
		wg.Go(func() { start, startErr = fs[0].StartShow(ctx, organiser, testReq) })
		wg.Go(func() { _, cancelErr = fs[1].CancelShow(ctx, planAdmin, testReq) })
		wg.Wait()
		if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
			t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
		}
		switch {
		case startErr == nil && errors.Is(cancelErr, ErrInvalidState):
			if start == nil || start.State != dbo4amastage.ShowStateLive || start.Start == nil ||
				e.readShow().State != dbo4amastage.ShowStateLive || e.stamp().State != dbo4amastage.StampLive ||
				e.open().V != 1 || e.entryOf().Canceled != nil {
				t.Fatalf("start won, but not whole: answer %+v, show %+v, open %+v, stamp %+v, entry %+v",
					start, e.readShow(), e.open(), e.stamp(), e.entryOf())
			}
		case cancelErr == nil && errors.Is(startErr, ErrInvalidState):
			e.cancelledWhole()
			if e.open().V != 1 || e.open().RemovedAt != 1 || e.stamp().State != dbo4amastage.StampCancelled {
				t.Fatalf("cancel won, but the list is not whole: open %+v, stamp %+v", e.open(), e.stamp())
			}
		default:
			t.Fatalf("start %v, cancel %v", startErr, cancelErr)
		}
	}
}

// StartShow and a date change at once, held together after both read the
// show: if the change commits first the start is refused (the new start is out
// of the window); if the start commits first the change is refused (a live
// show keeps its date). The list's version is raised only by a start.
func TestStartShow_RacingADateChangeOutOfTheWindow(t *testing.T) {
	ctx := context.Background()
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.t = friStart
		d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
		fs := e.raceFacades(d)
		var startErr, moveErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, startErr = fs[0].StartShow(ctx, organiser, testReq) })
		wg.Go(func() { _, moveErr = fs[1].ChangeShowDate(ctx, planAdmin, dateReq(sat)) })
		wg.Wait()
		if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
			t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
		}
		s, entry := e.readShow(), e.entryOf()
		switch {
		case startErr == nil && errors.Is(moveErr, ErrInvalidState):
			if s.State != dbo4amastage.ShowStateLive || s.SweepAt == nil || !s.SweepAt.Equal(friStart.Add(6*time.Hour)) ||
				entry.Schedule != fri || s.Moves.Count != 0 || e.open().V != 1 || e.stamp().State != dbo4amastage.StampLive {
				t.Fatalf("start won, but not whole: show %+v, entry %+v, open %+v, stamp %+v", s, entry, e.open(), e.stamp())
			}
		case moveErr == nil && errors.Is(startErr, ErrInvalidState):
			if s.State != dbo4amastage.ShowStateScheduled || s.SweepAt == nil || !s.SweepAt.Equal(satStart.Add(24*time.Hour)) ||
				entry.Schedule != sat || s.Moves.Count != 1 || e.open().V != 0 || e.stamp().State != dbo4amastage.StampScheduled {
				t.Fatalf("the change won, but not whole: show %+v, entry %+v, open %+v, stamp %+v", s, entry, e.open(), e.stamp())
			}
		default:
			t.Fatalf("start %v, change %v", startErr, moveErr)
		}
	}
}

// StartShow and a length-only change at once (the start is unchanged, so not a
// move): the start always goes live, and the change either commits first (the
// answer and the entry have the new length) or is refused after the start (a
// live show keeps its date); the list's version is raised once.
func TestStartShow_RacingALengthChange(t *testing.T) {
	ctx := context.Background()
	longer := with(fri, func(s *ShowSchedule) { s.DurationMinutes = 90 })
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.t = friStart.Add(-30 * time.Minute) // in the window, before the unchanged start
		d := newMeetingDB(e.db, entryKey(testShow))
		fs := e.raceFacades(d)
		var start *PlannedShow
		var startErr, moveErr error
		var wg sync.WaitGroup
		wg.Go(func() { start, startErr = fs[0].StartShow(ctx, organiser, testReq) })
		wg.Go(func() { _, moveErr = fs[1].ChangeShowDate(ctx, planAdmin, dateReq(longer)) })
		wg.Wait()
		if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
			t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
		}
		s, entry := e.readShow(), e.entryOf()
		if startErr != nil || start == nil || start.State != dbo4amastage.ShowStateLive || s.State != dbo4amastage.ShowStateLive {
			t.Fatalf("start = %+v, %v; show %+v", start, startErr, s)
		}
		if e.open().V != 1 || e.stamp().State != dbo4amastage.StampLive {
			t.Fatalf("the start did not bump once: open %+v, stamp %+v", e.open(), e.stamp())
		}
		switch {
		case moveErr == nil:
			if entry.Schedule != longer || start.DurationMinutes != 90 {
				t.Fatalf("after the length change: entry %+v, answer %+v", entry, start)
			}
		case errors.Is(moveErr, ErrInvalidState):
			if entry.Schedule != fri || start.DurationMinutes != 60 {
				t.Fatalf("after the start: entry %+v, answer %+v", entry, start)
			}
		default:
			t.Fatalf("change %v", moveErr)
		}
		if s.Moves.Count != 0 {
			t.Fatalf("a length change is not a move: %+v", s)
		}
	}
}

// startEndFacades are two facades (two server instances) over d, each with the
// Space roles, the host's participant roles and the calendar: so a start and
// an End can race as the owner and the host.
func (e *env) startEndFacades(d dal.TransactionCoordinator) [2]*Facade {
	now := e.clock.t
	var fs [2]*Facade
	for i := range 2 {
		fs[i] = newFacade(d, Options{Now: func() time.Time { return now }, Random: prefixReader(repeat(byte(i+1), 20)),
			Roles: defaultRoles(), SpaceRoles: planRoles(), ShowEntries: e.calendar})
	}
	return fs
}

// EndShow racing a start while the show is still scheduled: the end reads the
// scheduled show and is refused (before the start it is cancelled, not ended);
// the start goes live whole, with one bump.
func TestStartShow_RacingAnEndWhileScheduled(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart
	d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
	fs := e.startEndFacades(d)
	var startErr, endErr error
	var wg sync.WaitGroup
	wg.Go(func() { _, startErr = fs[0].StartShow(ctx, organiser, testReq) })
	wg.Go(func() { _, endErr = fs[1].EndShow(ctx, hostUser, testShow) })
	wg.Wait()
	if d.timedOut.Load() {
		t.Fatal("the two did not both read the show")
	}
	if startErr != nil || !errors.Is(endErr, ErrShowNotStarted) {
		t.Fatalf("start %v, end %v", startErr, endErr)
	}
	if s := e.readShow(); s.State != dbo4amastage.ShowStateLive || e.open().V != 1 || e.stamp().State != dbo4amastage.StampLive {
		t.Fatalf("not started whole: show %+v, open %+v, stamp %+v", s, e.open(), e.stamp())
	}
}

// After a committed start the show is live, so End succeeds: the show ends,
// the stamp is ending, and the list was bumped once by the start and once by
// the end.
func TestStartShow_ThenEnd(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart
	if p, err := e.f.StartShow(ctx, organiser, testReq); err != nil || p.State != dbo4amastage.ShowStateLive {
		t.Fatalf("start = %+v, %v", p, err)
	}
	if e.open().V != 1 || e.stamp().State != dbo4amastage.StampLive {
		t.Fatalf("the start did not bump once: open %+v, stamp %+v", e.open(), e.stamp())
	}
	e.clock.tick()
	got, err := e.f.EndShow(ctx, hostUser, testShow)
	if err != nil || got.State != dbo4amastage.ShowStateEnded {
		t.Fatalf("end = %+v, %v", got, err)
	}
	if s := e.readShow(); s.State != dbo4amastage.ShowStateEnded || e.stamp().State != dbo4amastage.StampEnding ||
		e.open().V != 2 || e.controls().Submissions != dbo4amastage.SubmissionsClosed {
		t.Fatalf("not ended whole: show %+v, open %+v, stamp %+v, controls %+v", s, e.open(), e.stamp(), e.controls())
	}
}

// A repeat StartShow on a live show racing EndShow: the repeat writes nothing
// (it answers live) or is refused once the show has ended; End always
// succeeds, and the list is bumped exactly once by the start and once by the
// end.
func TestStartShow_ARepeatOnALiveShowRacingEnd(t *testing.T) {
	ctx := context.Background()
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.t = friStart
		if _, err := e.f.StartShow(ctx, organiser, testReq); err != nil {
			t.Fatal(err)
		}
		d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
		fs := e.startEndFacades(d)
		var repeat *PlannedShow
		var repeatErr, endErr error
		var wg sync.WaitGroup
		wg.Go(func() { repeat, repeatErr = fs[0].StartShow(ctx, organiser, testReq) })
		wg.Go(func() { _, endErr = fs[1].EndShow(ctx, hostUser, testShow) })
		wg.Wait()
		if d.timedOut.Load() {
			t.Fatal("the two did not both read the show")
		}
		if endErr != nil {
			t.Fatalf("end %v", endErr)
		}
		if repeatErr != nil && !errors.Is(repeatErr, ErrInvalidState) {
			t.Fatalf("repeat %v", repeatErr)
		}
		if repeatErr == nil && (repeat == nil || repeat.State != dbo4amastage.ShowStateLive) {
			t.Fatalf("a live repeat = %+v, %v", repeat, repeatErr)
		}
		if s := e.readShow(); s.State != dbo4amastage.ShowStateEnded || e.stamp().State != dbo4amastage.StampEnding || e.open().V != 2 {
			t.Fatalf("not ended whole: show %+v, open %+v, stamp %+v", s, e.open(), e.stamp())
		}
	}
}

// A published show, a plan and a show never made are the same to everyone
// but owners and admins (the unknown show), and the role is resolved before
// any read: a failed lookup answers the same for all three, with no storage
// operation at all.
func TestStartShow_WhoMayAct(t *testing.T) {
	ctx := context.Background()
	for _, caller := range []Caller{{}, planOutside, planMember, hostUser, modUser, {UserID: "u_failing"}} {
		answers := map[string]string{}
		for _, kind := range []string{"published", "plan", "never made"} {
			e := datingEnv(t)
			e.spaceRoles = planRoles()
			if caller.UserID == "u_failing" {
				e.spaceRoles = &fakeSpaceRoles{err: errFault}
			}
			switch kind {
			case "published":
				e.publishedShow()
			case "plan":
				e.datedPlan()
			}
			before := e.state()
			db := &faultyDB{inner: e.db}
			_, err := e.facade(db).StartShow(ctx, uidOnly(caller), testReq)
			if db.ops != 0 || e.state() != before {
				t.Fatalf("%+v, %s: %d storage operations before the role was known, or a write", caller, kind, db.ops)
			}
			answers[kind] = fmt.Sprint(err)
		}
		if answers["published"] != answers["plan"] || answers["published"] != answers["never made"] {
			t.Fatalf("%+v: %v", caller, answers)
		}
		if caller.UserID != "u_failing" && answers["published"] != ErrShowNotFound.Error() {
			t.Fatalf("%+v: %v", caller, answers)
		}
	}
	// An admin may start a show.
	e := datingEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	e.publishedShow()
	e.clock.t = friStart
	if p, err := e.f.StartShow(ctx, planAdmin, testReq); err != nil || p.State != dbo4amastage.ShowStateLive {
		t.Fatalf("an admin's start = %+v, %v", p, err)
	}
}
