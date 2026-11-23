package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
)

// The organiser's cancel before live of an unpaid show (the owner,
// 2026-11-15; Sheet 1b, "Cancel before the start"; docs/slice8-plan.md).

func (e *env) cancelShow() (*PlannedShow, error) {
	e.clock.tick()
	return e.f.CancelShow(context.Background(), organiser, testReq)
}

// publishedShow dates testShow fri and publishes it through the real steps.
func (e *env) publishedShow() *PlannedShow {
	e.t.Helper()
	e.datedPlan()
	p, err := e.publishShow()
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// The step's records, exactly: the show's state; the controls' submissions;
// the list's v and removedAt (a removal: the owner's "A", no questions on
// the Cancelled page); the note's v, removedAt, at, state and submissions
// (current is cleared: TestCancelShow_ClearsTheQuestionOnAir); the entry cancelled
// by the organiser with reason cancelled_before_live; the show's sweepAt
// cleared (Sheet 1d, C-5). The claim and every other field are untouched,
// and the answer has no date.
func TestCancelShow_TheWrites(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	beforeShow, beforeControls, beforeOpen, beforeStamp := e.readShow(), e.controls(), e.open(), e.stamp()
	claims, calls := fmt.Sprint(e.claims()), len(e.calendar.log())
	p, err := e.cancelShow()
	if err != nil {
		t.Fatal(err)
	}
	now := e.clock.now()
	want := *published
	want.State, want.Start, want.DurationMinutes = "cancelled", nil, 0
	if fmt.Sprint(*p) != fmt.Sprint(want) || p.PublishedAt == nil {
		t.Fatalf("answer = %+v, want %+v", p, want)
	}
	s := e.readShow()
	if beforeShow.SweepAt == nil || !beforeShow.SweepAt.Equal(friStart.Add(24*time.Hour)) {
		t.Fatalf("published sweepAt = %v", beforeShow.SweepAt)
	}
	beforeShow.State, beforeShow.SweepAt = "cancelled", nil
	if jsonOf(t, s) != jsonOf(t, beforeShow) {
		t.Fatalf("show:\n%+v\nwant\n%+v", s, beforeShow)
	}
	beforeControls.Submissions = "closed"
	if jsonOf(t, e.controls()) != jsonOf(t, beforeControls) {
		t.Fatalf("controls = %+v", e.controls())
	}
	beforeOpen.V, beforeOpen.RemovedAt = 1, 1
	if jsonOf(t, e.open()) != jsonOf(t, beforeOpen) {
		t.Fatalf("open = %+v", e.open())
	}
	beforeStamp.V, beforeStamp.RemovedAt, beforeStamp.At, beforeStamp.State, beforeStamp.Submissions = 1, 1, now, "cancelled", "closed"
	if *e.stamp() != *beforeStamp {
		t.Fatalf("stamp = %+v, want %+v", e.stamp(), beforeStamp)
	}
	entry := e.entryOf()
	if entry.Status != "canceled" || *entry.Canceled != (fakeCancel{By: organiser.UserID, Reason: CancelReasonCancelledBeforeLive}) || entry.Version != 2 ||
		entry.Schedule != fri {
		t.Fatalf("entry = %+v", entry)
	}
	if fmt.Sprint(e.claims()) != claims || fmt.Sprint(e.calendar.log()[calls:]) != "[cancel]" {
		t.Fatalf("the claim changed, or the calendar calls were %v", e.calendar.log()[calls:])
	}
	// The code still answers the cancelled show (the page reads "Cancelled").
	if ref, err := e.f.ResolveCode(ctx, published.Code); err != nil || ref != testShow {
		t.Fatalf("ResolveCode = %+v, %v", ref, err)
	}
}

// A repeat answers the show as it is and writes nothing, calling no calendar
// step; so does a cancel of a show cancelled by any other step.
func TestCancelShow_ARepeatWritesNothing(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	first, err := e.cancelShow()
	if err != nil {
		t.Fatal(err)
	}
	before, calls := e.state(), len(e.calendar.log())
	counted := &faultyDB{inner: e.db}
	e.clock.tick()
	again, err := e.facade(counted).CancelShow(context.Background(), organiser, testReq)
	if err != nil || fmt.Sprint(*again) != fmt.Sprint(*first) || e.state() != before || len(e.calendar.log()) != calls || counted.ops != 1 {
		t.Fatalf("repeat = %+v, %v; %d storage operations, calendar %v", again, err, counted.ops, e.calendar.log()[calls:])
	}
}

// An entry already cancelled, or gone: no calendar write, and the show is
// cancelled all the same (Sheet 1b: "the cancel goes ahead").
func TestCancelShow_TheEntryAlreadyCancelledOrGone(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(e *env) error{
		"cancelled": func(e *env) error {
			return e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return e.calendar.CancelShowEntry(ctx, tx, planAdmin.UserID, testShow, CancelReasonCancelledBeforeLive)
			})
		},
		"gone": func(e *env) error {
			return e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Delete(ctx, entryKey(testShow))
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.publishedShow()
			if err := change(e); err != nil {
				t.Fatal(err)
			}
			entry := raw(t, e.db, entryKey(testShow))
			p, err := e.cancelShow()
			if err != nil || p.State != "cancelled" || p.Start != nil || e.readShow().State != "cancelled" || e.stamp().State != "cancelled" ||
				e.controls().Submissions != "closed" {
				t.Fatalf("cancel = %+v, %v", p, err)
			}
			if raw(t, e.db, entryKey(testShow)) != entry {
				t.Fatalf("the entry was written: %s", raw(t, e.db, entryKey(testShow)))
			}
		})
	}
}

// Every refusal writes nothing and calls no calendar step.
func TestCancelShow_Refusals(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		setup func(e *env)
		req   ShowRequest
		want  error
	}{
		"a plan":      {func(e *env) { e.datedPlan() }, testReq, ErrInvalidState},
		"undated":     {func(e *env) { e.plan(testRequestID) }, testReq, ErrInvalidState},
		"live":        {func(e *env) { e.publishedShow(); e.goLive() }, testReq, ErrInvalidState},
		"ended":       {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "ended")) }, testReq, ErrInvalidState},
		"other state": {func(e *env) { e.publishedShow(); e.showUpdate(update.ByFieldName("state", "paid")) }, testReq, ErrInvalidState},
		"a charge": {func(e *env) {
			e.publishedShow()
			e.showUpdate(update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "paid"}))
		}, testReq, ErrInvalidState},
		"no such show":  {func(e *env) { e.publishedShow() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: otherShow.ShowID}, ErrShowNotFound},
		"not a show ID": {func(e *env) { e.publishedShow() }, ShowRequest{SpaceID: testShow.SpaceID, ShowID: "sh_x"}, ErrShowNotFound},
		"bad space":     {func(e *env) { e.publishedShow() }, ShowRequest{SpaceID: "Bad Space", ShowID: testShow.ShowID}, ErrBadRequest},
		"another Space": {func(e *env) { e.publishedShow() }, ShowRequest{SpaceID: "space2", ShowID: testShow.ShowID}, ErrShowNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			tc.setup(e)
			before, calls := e.state(), len(e.calendar.log())
			e.clock.tick()
			_, err := e.f.CancelShow(ctx, organiser, tc.req)
			wantErr(t, err, tc.want)
			if e.state() != before || len(e.calendar.log()) != calls {
				t.Fatalf("a refused cancel wrote, or called the calendar %v", e.calendar.log()[calls:])
			}
		})
	}
	// Without the calendar port: unavailable, nothing read.
	e := datingEnv(t)
	e.publishedShow()
	before := e.state()
	counted := &faultyDB{inner: e.db}
	_, err := newFacade(counted, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).CancelShow(ctx, organiser, testReq)
	wantErr(t, err, ErrCalendarUnavailable)
	if e.state() != before || counted.ops != 0 {
		t.Fatalf("an unwired cancel wrote, or made %d storage operations", counted.ops)
	}
	// A calendar fault is the step's fault, and nothing is written.
	e.calendar.failOn = "cancel"
	_, err = e.cancelShow()
	wantErr(t, err, errFault)
	if e.state() != before {
		t.Fatal("a failed cancel wrote")
	}
}

// A fault at any storage operation, AMAStage's or the port's, leaves the
// show, the controls, the list, the note, the claim and the entry unchanged.
func TestCancelShow_EveryStorageFault(t *testing.T) {
	everyFault(t, func(e *env) {
		e.spaceRoles = defaultSpaceRoles()
		e.calendar = newFakeCalendar(e.db)
		e.f = e.facade(e.db)
		e.publishedShow()
	}, func(e *env, f *Facade) error {
		_, err := f.CancelShow(context.Background(), organiser, testReq)
		return err
	}, entryKey(testShow))
}

// A published show, a plan and a show never made are the same to everyone
// but owners and admins (the unknown show), and the role is resolved before
// any read: a failed lookup answers the same for all three, with no storage
// operation at all.
func TestCancelShow_WhoMayAct(t *testing.T) {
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
			_, err := e.facade(db).CancelShow(ctx, uidOnly(caller), testReq)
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
	// An admin may cancel.
	e := datingEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	e.publishedShow()
	e.clock.tick()
	if p, err := e.f.CancelShow(ctx, planAdmin, testReq); err != nil || p.State != "cancelled" {
		t.Fatalf("an admin's cancel = %+v, %v", p, err)
	}
}

// After a cancel the public page reads "Cancelled": live has the state, the
// title and the agenda, no counts, no start and is never asked again (and
// makes no calendar read); a question is refused at once, a vote once T2's
// copy is refreshed; the list still answers; End and a date change are
// refused; Publish answers the cancelled show.
func TestCancelShow_ThePublicPageReadsCancelled(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	q := e.submitQ(viewer1, "rq-cancel-q1", "What mic?")
	e.clock.tick()
	if _, err := e.f.ApproveQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if live, err := e.f.LiveByCode(ctx, published.Code); err != nil || live.Counts[q] != 1 {
		t.Fatalf("live before = %+v, %v", live, err)
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	reader := newFacade(e.db, Options{Now: e.clock.now, Happenings: fakeHappenings{err: errFault}})
	live, err := reader.LiveByCode(ctx, published.Code)
	if err != nil || live.State != "cancelled" || live.Submissions != "closed" || live.Header.Title != "Studio Q&A" || live.Header.Code != published.Code ||
		!live.Header.Start.IsZero() || len(live.Counts) != 0 || live.PollSeconds != 0 || live.V != 2 {
		t.Fatalf("live after = %+v, %v", live, err)
	}
	list, err := reader.ListByCode(ctx, published.Code, 2)
	if err != nil || list.NotYet || list.Entries != nil || list.V != 2 || list.RemovedAt != 2 {
		t.Fatalf("list after = %+v, %v", list, err)
	}
	e.clock.tick()
	_, err = e.f.SubmitQuestionByCode(ctx, viewer2, SubmitByCodeRequest{Code: published.Code, RequestID: "rq-cancel-q2", Text: "Still on?", DisplayName: "V"})
	wantErr(t, err, ErrSubmissionsClosed)
	e.clock.tick() // within T2's 5 s: the cancel dropped this instance's copy
	_, err = e.f.VoteByCode(ctx, viewer1, VoteByCodeRequest{Code: published.Code, QuestionID: q})
	wantErr(t, err, ErrNotVotable)
	e.clock.tick()
	_, err = e.f.EndShow(ctx, organiser, testShow)
	wantErr(t, err, ErrInvalidState)
	_, err = e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
	wantErr(t, err, ErrInvalidState)
	if p, err := e.publishShow(); err != nil || p.State != "cancelled" || p.Start != nil {
		t.Fatalf("publish after cancel = %+v, %v", p, err)
	}
	e.clock.tick()
	_, err = e.f.SetSubmissions(ctx, organiser, SetSubmissionsRequest{Show: testShow, Rev: e.controls().Rev, Submissions: "open"})
	if err == nil || e.controls().Submissions != "closed" {
		t.Fatalf("reopen after cancel: %v, %s", err, e.controls().Submissions)
	}
}

// submitQ submits a typed question to testShow and remembers it for the snapshot.
func (e *env) submitQ(c Caller, rid, text string) string {
	e.t.Helper()
	e.clock.tick()
	r, err := e.f.SubmitQuestion(context.Background(), c, SubmitQuestionRequest{Show: testShow, RequestID: rid, Text: text, DisplayName: "Viewer"})
	if err != nil {
		e.t.Fatalf("submit: %v", err)
	}
	e.qids = append(e.qids, r.ID)
	return r.ID
}

// cancelled checks the show was cancelled whole: show, note, controls and entry.
func (e *env) cancelledWhole() {
	e.t.Helper()
	if e.readShow().State != "cancelled" || e.stamp().State != "cancelled" || e.stamp().Submissions != "closed" ||
		e.controls().Submissions != "closed" || e.entryOf().Status != "canceled" {
		e.t.Fatalf("not cancelled whole: show %+v, stamp %+v, controls %+v, entry %+v", e.readShow(), e.stamp(), e.controls(), e.entryOf())
	}
}

// Two cancels at once (owner and admin, two instances), held together after
// both read the show: both answer the cancelled show, and the note's version
// is raised once.
func TestCancelShow_TwoAtOnce(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.tick()
	d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
	fs := e.raceFacades(d)
	var answers [2]*PlannedShow
	var errs [2]error
	var wg sync.WaitGroup
	for i, c := range [2]Caller{organiser, planAdmin} {
		wg.Go(func() { answers[i], errs[i] = fs[i].CancelShow(context.Background(), c, testReq) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || fmt.Sprint(*answers[0]) != fmt.Sprint(*answers[1]) || answers[0].State != "cancelled" {
		t.Fatalf("answers %+v %+v, %v", answers[0], answers[1], errs)
	}
	e.cancelledWhole()
	if e.open().V != 1 || e.stamp().V != 1 || e.entryOf().Version != 2 {
		t.Fatalf("open v %d, stamp v %d, entry version %d", e.open().V, e.stamp().V, e.entryOf().Version)
	}
	if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
		t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
	}
}

// A cancel and a date change at once, held together after both read the
// show: whichever commits first, the show ends cancelled with a cancelled
// entry; a change that lost is refused (a cancelled show keeps its date).
func TestCancelShow_RacingADateChange(t *testing.T) {
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.tick()
		d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
		fs := e.raceFacades(d)
		var cancelErr, moveErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, cancelErr = fs[0].CancelShow(context.Background(), organiser, testReq) })
		wg.Go(func() { _, moveErr = fs[1].ChangeShowDate(context.Background(), planAdmin, dateReq(sat)) })
		wg.Wait()
		if cancelErr != nil || (moveErr != nil && !errors.Is(moveErr, ErrInvalidState)) {
			t.Fatalf("cancel %v, change %v", cancelErr, moveErr)
		}
		e.cancelledWhole()
		s, entry := e.readShow(), e.entryOf()
		if moveErr == nil != (entry.Schedule == sat) || moveErr == nil != (s.Moves.Count == 1) {
			t.Fatalf("change %v: show %+v, entry %+v", moveErr, s, entry)
		}
		if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
			t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
		}
	}
}

// A cancel and a Publish repeat at once: the repeat writes nothing, so the
// cancel's records are whole, and the repeat answers the show as it was or
// as it is now.
func TestCancelShow_RacingAPublishRepeat(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.tick()
	d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
	fs := e.raceFacades(d)
	var cancelErr, pubErr error
	var pub *PlannedShow
	var wg sync.WaitGroup
	wg.Go(func() { _, cancelErr = fs[0].CancelShow(context.Background(), organiser, testReq) })
	wg.Go(func() { pub, pubErr = fs[1].PublishShow(context.Background(), planAdmin, testReq) })
	wg.Wait()
	if cancelErr != nil || pubErr != nil || (pub.State != "scheduled" && pub.State != "cancelled") || (pub.State == "cancelled") != (pub.Start == nil) {
		t.Fatalf("cancel %v, publish %+v %v", cancelErr, pub, pubErr)
	}
	e.cancelledWhole()
	// Both read the show before either committed (the meeting did not time
	// out); a repeat writes nothing, so it may commit without a retry.
	if d.timedOut.Load() {
		t.Fatal("the two did not both read the show")
	}
}

// A cancel and the show's first Publish at once, held together after both
// read the show: the cancel has read a plan, so it is refused and writes
// nothing, whichever commits first, and the show is published whole: never
// half published and half cancelled. (A cancel that starts after Publish has
// committed cancels the published show: TestCancelShow_TheWrites.)
func TestCancelShow_RacingTheFirstPublish(t *testing.T) {
	for range 4 {
		e := datingEnv(t)
		e.datedPlan()
		e.clock.tick()
		d := newMeetingDB(e.db, dal4amastage.NewShowKey(testShow))
		fs := e.raceFacades(d)
		var cancelErr, pubErr error
		var wg sync.WaitGroup
		wg.Go(func() { _, cancelErr = fs[0].CancelShow(context.Background(), organiser, testReq) })
		wg.Go(func() { _, pubErr = fs[1].PublishShow(context.Background(), planAdmin, testReq) })
		wg.Wait()
		if pubErr != nil || !errors.Is(cancelErr, ErrInvalidState) || d.timedOut.Load() {
			t.Fatalf("publish %v, cancel %v, timed out %v", pubErr, cancelErr, d.timedOut.Load())
		}
		if s := e.readShow(); s.State != "scheduled" || e.stamp().State != "scheduled" || e.controls().Submissions != "open" || e.entryOf().Canceled != nil {
			t.Fatalf("not published whole: %+v", s)
		}
	}
}

// A cancel and a question submit at once, held together after both read the
// controls: either the question is in (submitted first) and the show is
// cancelled after it, or the submit is refused; never a question in a
// cancelled show's controls after the close.
func TestCancelShow_RacingASubmit(t *testing.T) {
	for range 4 {
		e := datingEnv(t)
		e.publishedShow()
		e.clock.tick()
		d := newMeetingDB(e.db, dal4amastage.NewControlsKey(testShow))
		fs := e.raceFacades(d)
		var cancelErr, submitErr error
		var q *QuestionResult
		var wg sync.WaitGroup
		wg.Go(func() { _, cancelErr = fs[0].CancelShow(context.Background(), organiser, testReq) })
		wg.Go(func() {
			q, submitErr = fs[1].SubmitQuestion(context.Background(), viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "rq-race-1", Text: "Hi?", DisplayName: "V"})
		})
		wg.Wait()
		if cancelErr != nil || (submitErr != nil && !errors.Is(submitErr, ErrSubmissionsClosed)) {
			t.Fatalf("cancel %v, submit %v", cancelErr, submitErr)
		}
		e.cancelledWhole()
		id := questionID(viewer1.UserID, "rq-race-1")
		if (submitErr == nil) != exists(t, e.db, questionKey(id)) || (submitErr == nil && q.Question.Status != "pending") {
			t.Fatalf("submit %v, question stored %v", submitErr, exists(t, e.db, questionKey(id)))
		}
		// A submit that commits first leaves the cancel's reads as they were
		// (it writes the question and the person only), so neither retries;
		// a cancel that commits first makes the submit run again and refuse.
		if n := d.attempts.Load(); d.timedOut.Load() || (submitErr != nil && n < 3) {
			t.Fatalf("attempts = %d, timed out %v, submit %v", n, d.timedOut.Load(), submitErr)
		}
	}
}

// heldDB holds the first attempt of a transaction right after it read key,
// until release is closed: so another step can commit in between.
type heldDB struct {
	dal.TransactionCoordinator
	key      string
	reached  chan struct{}
	release  chan struct{}
	attempts atomic.Int32
}

func (d *heldDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.TransactionCoordinator.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, heldTx{ReadwriteTransaction: tx, d: d, first: d.attempts.Add(1) == 1})
	}, options...)
}

type heldTx struct {
	dal.ReadwriteTransaction
	d     *heldDB
	first bool
}

func (tx heldTx) Get(ctx context.Context, rec record.Record) error {
	err := tx.ReadwriteTransaction.Get(ctx, rec)
	if tx.first && rec.Key().String() == tx.d.key {
		close(tx.d.reached)
		<-tx.d.release
	}
	return err
}

// The cancel-first order, held exactly: a submit reads the open controls, the
// cancel commits, then the submit goes on; its commit fails on the changed
// controls, it runs again and is refused, and no question is stored.
func TestCancelShow_ACancelBetweenASubmitsReadAndCommit(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.tick()
	d := &heldDB{TransactionCoordinator: e.db, key: dal4amastage.NewControlsKey(testShow).String(), reached: make(chan struct{}), release: make(chan struct{})}
	submitter := newFacade(d, Options{Now: e.clock.now})
	var submitErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, submitErr = submitter.SubmitQuestion(context.Background(), viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "rq-held-1", Text: "Hi?", DisplayName: "V"})
	}()
	<-d.reached
	if _, err := e.f.CancelShow(context.Background(), organiser, testReq); err != nil {
		t.Fatal(err)
	}
	close(d.release)
	<-done
	wantErr(t, submitErr, ErrSubmissionsClosed)
	if d.attempts.Load() < 2 || exists(t, e.db, questionKey(questionID(viewer1.UserID, "rq-held-1"))) {
		t.Fatalf("attempts %d; the question was stored", d.attempts.Load())
	}
	e.cancelledWhole()
}
