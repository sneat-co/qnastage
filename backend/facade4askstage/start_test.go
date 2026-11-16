package facade4askstage

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
	want.State = dbo4askstage.ShowStateLive
	if fmt.Sprint(*p) != fmt.Sprint(want) {
		t.Fatalf("answer = %+v, want %+v", p, want)
	}
	wantStart(t, p, friStart, 60)
	s := e.readShow()
	beforeShow.State, beforeShow.SweepAt = dbo4askstage.ShowStateLive, s.SweepAt
	if jsonOf(t, s) != jsonOf(t, beforeShow) || s.SweepAt == nil || !s.SweepAt.Equal(now.Add(6*time.Hour)) {
		t.Fatalf("show:\n%+v\nwant\n%+v (sweepAt %v)", s, beforeShow, s.SweepAt)
	}
	beforeOpen.V = beforeOpen.V + 1
	if jsonOf(t, e.open()) != jsonOf(t, beforeOpen) {
		t.Fatalf("open = %+v", e.open())
	}
	beforeStamp.V, beforeStamp.At, beforeStamp.State = beforeOpen.V, now, dbo4askstage.StampLive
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
	if err != nil || gone.Start != nil || gone.State != dbo4askstage.ShowStateLive {
		t.Fatalf("repeat without an entry = %+v, %v", gone, err)
	}
	// A live show whose entry has no start answers without a date too.
	noStart := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: briefPort{e.calendar, &calendariusmodels.HappeningBrief{ID: testShow.ShowID, DurationMinutes: 60}}})
	dated, err := noStart.StartShow(ctx, organiser, testReq)
	if err != nil || dated.Start != nil || dated.State != dbo4askstage.ShowStateLive {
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
	}{
		"a plan":      {func(e *env) { e.datedPlan() }, testReq, ErrInvalidState, 0},
		"undated":     {func(e *env) { e.plan(testRequestID) }, testReq, ErrInvalidState, 0},
		"ended":       {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "ended")) }, testReq, ErrInvalidState, 0},
		"cancelled":   {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "cancelled")) }, testReq, ErrInvalidState, 0},
		"other state": {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "paid")) }, testReq, ErrInvalidState, 0},
		"video": {func(e *env) {
			e.datedPlan()
			e.showUpdate(update.ByFieldPath([]string{dbo4askstage.FieldLevel, dbo4askstage.FieldKind}, "video"))
		}, testReq, ErrInvalidState, 0},
		"a charge": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "paid"}))
		}, testReq, ErrInvalidState, 0},
		"a refund": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldName("refund", map[string]any{"reason": "x", "state": "done", "at": "2026-11-21T00:00:00Z"}))
		}, testReq, ErrInvalidState, 0},
		"no entry": {func(e *env) {
			e.publishedShow()
			if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Delete(ctx, entryKey(testShow))
			}); err != nil {
				e.t.Fatal(err)
			}
		}, testReq, ErrShowEntryNotFound, 1},
		"entry cancelled": {func(e *env) {
			e.publishedShow()
			if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return e.calendar.CancelShowEntry(ctx, tx, organiser.UserID, testShow, CancelReasonCancelledBeforeLive)
			}); err != nil {
				e.t.Fatal(err)
			}
		}, testReq, ErrInvalidState, 1},
		"too early": {func(e *env) {
			e.publishedShow()
			e.clock.t = friStart.Add(-31 * time.Minute) // the window opens at start − 30 min
		}, testReq, ErrInvalidState, 1},
		"too late": {func(e *env) {
			e.publishedShow()
			e.clock.t = friStart.Add(24 * time.Hour)
		}, testReq, ErrInvalidState, 1},
		"no such show":  {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}, ErrShowNotFound, 0},
		"not a show ID": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: "sh_x"}, ErrShowNotFound, 0},
		"bad space":     {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID}, ErrBadRequest, 0},
		"another Space": {func(e *env) { e.datedPlan() }, ShowRequest{SpaceID: "space2", ShowID: testShow.ShowID}, ErrShowNotFound, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			tc.setup(e)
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
	if s.State != dbo4askstage.ShowStateLive || s.SweepAt == nil || !s.SweepAt.Equal(friStart.Add(7*time.Hour)) {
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
	d := newMeetingDB(e.db, dal4askstage.NewShowKey(testShow))
	fs := e.raceFacades(d)
	var answers [2]*PlannedShow
	var errs [2]error
	var wg sync.WaitGroup
	for i, c := range [2]Caller{organiser, planAdmin} {
		wg.Go(func() { answers[i], errs[i] = fs[i].StartShow(context.Background(), c, testReq) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || answers[0].State != dbo4askstage.ShowStateLive || answers[1].State != dbo4askstage.ShowStateLive ||
		answers[0].Start == nil || answers[1].Start == nil {
		t.Fatalf("answers %+v %+v, %v", answers[0], answers[1], errs)
	}
	if fmt.Sprint(*answers[0]) != fmt.Sprint(*answers[1]) {
		t.Fatalf("answers differ: %+v, %+v", answers[0], answers[1])
	}
	if e.open().V != 1 || e.stamp().V != 1 || e.stamp().State != dbo4askstage.StampLive {
		t.Fatalf("open v %d, stamp v %d, state %s", e.open().V, e.stamp().V, e.stamp().State)
	}
	if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
		t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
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
	if p, err := e.f.StartShow(ctx, planAdmin, testReq); err != nil || p.State != dbo4askstage.ShowStateLive {
		t.Fatalf("an admin's start = %+v, %v", p, err)
	}
}
