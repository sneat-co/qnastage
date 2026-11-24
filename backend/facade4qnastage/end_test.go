package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

func (e *env) show() *dbo4qnastage.ShowDbo {
	return readRecord[dbo4qnastage.ShowDbo](e.t, e.db, dal4qnastage.NewShowKey(testShow))
}

// update applies field updates to a record directly, to put it in a state
// the slice's steps cannot reach.
func (e *env) update(key *record.Key, updates ...update.Update) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, key, updates)
	}); err != nil {
		e.t.Fatalf("update %s: %v", key, err)
	}
}

func (e *env) delete(key *record.Key) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, key)
	}); err != nil {
		e.t.Fatalf("delete %s: %v", key, err)
	}
}

func TestEndShow_ClosesSubmissionsAndVotingAndBumps(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[1])); err != nil {
		t.Fatal(err)
	}
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	before, controlsBefore := e.open(), e.controls()
	e.goLive()
	e.clock.tick()
	got, err := e.f.EndShow(context.Background(), hostUser, testShow)
	now := e.clock.now()
	if err != nil || got.State != dbo4qnastage.ShowStateEnded || got.EndedAt == nil || !got.EndedAt.Equal(now) {
		t.Fatalf("EndShow = %+v, %v", got, err)
	}
	// sweepAt is when the count is due: End + 60 s (Sheet 1d, C-5).
	if s := e.show(); s.State != dbo4qnastage.ShowStateEnded || !s.EndedAt.Equal(now) || s.Usage != nil ||
		s.SweepAt == nil || !s.SweepAt.Equal(now.Add(60*time.Second)) || got.SweepAt == nil || !got.SweepAt.Equal(*s.SweepAt) {
		t.Fatalf("show = state %q endedAt %v usage %v sweepAt %v", s.State, s.EndedAt, s.Usage, s.SweepAt)
	}
	c := e.controls()
	if c.Submissions != "closed" || c.Voting != "closed" || !c.EndedAt.Equal(now) ||
		dbo4qnastage.Value(c.Current) != ids[0] || c.Rev != controlsBefore.Rev {
		t.Fatalf("controls = %+v", c)
	}
	o, b := e.open(), e.stamp()
	if o.V != before.V+1 || o.RemovedAt != before.RemovedAt || dbo4qnastage.Value(o.Current) != ids[0] {
		t.Fatalf("open v %d -> %d, removedAt %d -> %d, current %v", before.V, o.V, before.RemovedAt, o.RemovedAt, o.Current)
	}
	if b.V != o.V || b.RemovedAt != o.RemovedAt || b.State != "ending" || b.Submissions != "closed" ||
		dbo4qnastage.Value(b.Current) != ids[0] || !b.At.Equal(now) || b.Mode != "listen" {
		t.Fatalf("stamp = %+v", b)
	}
}

func TestEndShow_RepeatWritesNothing(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	e.endShow()
	before := e.snapshot()
	// A repeat in the same second is a repeat, not a second action.
	got, err := e.f.EndShow(context.Background(), hostUser, testShow)
	if err != nil || got.State != dbo4qnastage.ShowStateEnded {
		t.Fatalf("repeat = %+v, %v", got, err)
	}
	after := e.snapshot()
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("a repeated End changed %s:\nbefore %s\nafter  %s", k, v, after[k])
		}
	}
}

func TestEndShow_Refusals(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		setup  func(e *env)
		caller Caller
		show   dal4qnastage.ShowRef
		want   error
	}{
		{"signed out", func(e *env) { e.createShow() }, Caller{}, testShow, ErrUnauthenticated},
		{"a moderator", func(e *env) { e.createShow() }, modUser, testShow, ErrForbidden},
		{"a viewer", func(e *env) { e.createShow() }, viewer1, testShow, ErrForbidden},
		{"a bad show", func(e *env) {}, hostUser, dal4qnastage.ShowRef{SpaceID: "space1"}, ErrBadRequest},
		{"no show", func(e *env) {}, hostUser, testShow, ErrShowNotFound},
		{"no controls", func(e *env) { e.createShow(); e.delete(dal4qnastage.NewControlsKey(testShow)) }, hostUser, testShow, ErrShowNotFound},
		{"no open", func(e *env) { e.createShow(); e.goLive(); e.delete(dal4qnastage.NewOpenKey(testShow)) }, hostUser, testShow, ErrShowNotFound},
		{"not live: before the start it is cancelled, not ended", func(e *env) { e.createShow() }, hostUser, testShow, ErrShowNotStarted},
		{"cancelled", func(e *env) {
			e.createShow()
			e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("state", dbo4qnastage.ShowStateCancelled))
		}, hostUser, testShow, ErrInvalidState},
		{"too fast", func(e *env) {
			e.createShow()
			e.goLive()
			if err := e.submissions(hostUser, "paused"); err != nil {
				e.t.Fatal(err)
			}
			e.clock.t = e.clock.t.Add(-time.Second) // the test's tick below brings it back within the second
		}, hostUser, testShow, ErrTooFast},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			tc.setup(e)
			e.clock.tick()
			_, err := e.f.EndShow(ctx, tc.caller, tc.show)
			wantErr(t, err, tc.want)
		})
	}
}

// After End the steps that read C or S refuse; votes stop once the
// instance's copy is older than End; the author can still remove (T4c) and
// a moderator can still hide (T4b, the owner 2026-11-15).
func TestEndShow_StepsAfterEnd(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(3)
	waiting := e.submitAs(viewer1, "w", "Waiting?")
	if _, err := e.vote(viewer1, ids[0]); err != nil { // the instance keeps a copy from before End
		t.Fatal(err)
	}
	e.endShow()
	// Within 5 s of the copy's read a vote is still accepted (Sheet A, late votes).
	if _, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[1]}); err != nil {
		t.Fatalf("a vote within 5 s of End: %v", err)
	}
	e.clock.t = e.clock.t.Add(6 * time.Second)
	_, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[2]})
	wantErr(t, err, ErrNotVotable)
	for name, step := range map[string]func() error{ // each reads C in its own transaction
		"T1": func() error {
			_, err := e.f.SubmitQuestion(ctx, viewer2, SubmitQuestionRequest{Show: testShow, RequestID: "x", Text: "Late?", DisplayName: "V"})
			return err
		},
		"T3": func() error { _, err := e.f.ApproveQuestion(ctx, modUser, qreq(waiting)); return err },
		"T4": func() error { _, err := e.f.RejectQuestion(ctx, modUser, qreq(waiting)); return err },
		"T5": func() error { _, err := e.f.PresentQuestion(ctx, hostUser, qreq(ids[0])); return err },
		"T5 pause": func() error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"})
			return err
		},
	} {
		e.clock.tick()
		if err := step(); !errors.Is(err, ErrShowEnded) {
			t.Fatalf("%s after End: %v, want %v", name, err, ErrShowEnded)
		}
	}
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_002"}, qreq(ids[2])); err != nil {
		t.Fatalf("T4c after End: %v", err)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); err != nil {
		t.Fatalf("T4b after End: %v", err)
	}
}

// afterReadDB runs after once, when its first read-only transaction ends.
type afterReadDB struct {
	inner dal.TransactionCoordinator
	after func()
}

func (d *afterReadDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadwriteTransaction(ctx, f, options...)
}

func (d *afterReadDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	err := d.inner.RunReadonlyTransaction(ctx, f, options...)
	if d.after != nil {
		after := d.after
		d.after = nil
		after()
	}
	return err
}

// countedShow: three approved questions (one hidden later, its vote still
// counts), one waiting and one rejected question, five votes (two by people
// who asked nothing, so 7 people for 5 questions), one on air at End, and two
// call-ins recorded on the show; then End.
func (e *env) countedShow() []string {
	e.t.Helper()
	ctx := context.Background()
	e.createShow()
	ids := e.approvedQuestions(3)
	e.submitAs(viewer1, "w", "Waiting?")
	rejected := e.submitAs(viewer2, "r", "Rejected?")
	e.clock.tick()
	if _, err := e.f.RejectQuestion(ctx, modUser, qreq(rejected)); err != nil {
		e.t.Fatal(err)
	}
	for _, v := range []struct {
		c Caller
		q string
	}{{viewer1, ids[0]}, {viewer1, ids[1]}, {viewer2, ids[0]}, {voterOnly1, ids[2]}, {voterOnly2, ids[2]}} {
		if _, err := e.vote(v.c, v.q); err != nil {
			e.t.Fatal(err)
		}
	}
	e.users = append(e.users, voterOnly1.UserID, voterOnly2.UserID)
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1])); err != nil {
		e.t.Fatal(err)
	}
	if err := e.present(hostUser, ids[0]); err != nil {
		e.t.Fatal(err)
	}
	e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("callInsAired", 2))
	e.endShow()
	return ids
}

func TestCountUsage_WaitsForEndAnd60Seconds(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	_, err := e.f.CountUsage(ctx, testShow)
	wantErr(t, err, ErrInvalidState)
	e.endShow()
	e.clock.t = e.clock.t.Add(59 * time.Second)
	_, err = e.f.CountUsage(ctx, testShow)
	wantErr(t, err, ErrCountNotDue)
	if e.show().Usage != nil || e.stamp().State != "ending" {
		t.Fatal("a refused count wrote")
	}
	e.clock.t = e.clock.t.Add(time.Second)
	if _, err := e.f.CountUsage(ctx, testShow); err != nil {
		t.Fatalf("at 60 s: %v", err)
	}
	_, err = e.f.CountUsage(ctx, dal4qnastage.ShowRef{SpaceID: "space1", ShowID: "none"})
	wantErr(t, err, ErrShowNotFound)
	_, err = e.f.CountUsage(ctx, dal4qnastage.ShowRef{})
	wantErr(t, err, ErrBadRequest)
}

func TestCountUsage_CountsOnceAndBumps(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids := e.countedShow()
	// Recording and follow-up placement can create people without a question or vote.
	e.setRecord(dal4qnastage.NewPersonKey(testShow, "recorded-only"), &dbo4qnastage.PersonDbo{Recordings: 1})
	e.setRecord(dal4qnastage.NewPersonKey(testShow, "follow-up-only"), &dbo4qnastage.PersonDbo{FollowUpRevision: 1})
	before := e.open()
	// Votes are the sum of every tally's total. Each of the 10 tallies is
	// given its own power of two, with no counts to match: a sum that left
	// out any tally, or added anything else, would differ from 1023. The
	// other numbers all differ too: 5 questions, 3 approved, 2 call-ins, 7
	// people.
	setTallies(t, e.db, func(n int) int { return 1 << n })
	e.clock.t = e.clock.t.Add(countWait)
	usage, err := e.f.CountUsage(ctx, testShow)
	if err != nil {
		t.Fatal(err)
	}
	want := dbo4qnastage.ShowUsage{Questions: 5, Approved: 3, Votes: 1023, CallIns: 2, Participants: 7}
	if *usage != want {
		t.Fatalf("usage = %+v, want %+v", *usage, want)
	}
	// The count finishes the End: sweepAt is cleared (Sheet 1d, C-5).
	if s := e.show(); s.Usage == nil || *s.Usage != want || s.SweepAt != nil {
		t.Fatalf("stored usage = %+v, sweepAt %v", s.Usage, s.SweepAt)
	}
	o, b := e.open(), e.stamp()
	if o.V != before.V+1 || o.Current != nil || o.RemovedAt != before.RemovedAt || dbo4qnastage.Value(e.controls().Current) != ids[0] {
		t.Fatalf("open v %d -> %d, current %v, removedAt %d", before.V, o.V, o.Current, o.RemovedAt)
	}
	if b.V != o.V || b.RemovedAt != o.RemovedAt || b.State != "ended" || b.Current != nil || b.Submissions != "closed" || !b.At.Equal(e.clock.now()) {
		t.Fatalf("stamp = %+v", b)
	}
	// Kept, not recounted: a later count changes nothing, even when the
	// records it would count have changed.
	for n := range 10 {
		if key := dal4qnastage.NewVoteCountKey(testShow, n); exists(t, e.db, key) {
			e.update(key, update.ByFieldName("total", 999))
		}
	}
	e.clock.tick()
	snap := e.snapshot()
	again, err := e.f.CountUsage(ctx, testShow)
	if err != nil || *again != want {
		t.Fatalf("again = %+v, %v", again, err)
	}
	after := e.snapshot()
	for k, v := range snap {
		if after[k] != v {
			t.Fatalf("a repeated count changed %s", k)
		}
	}
}

func TestCountUsage_AnotherCountWroteFirst(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.countedShow()
	e.clock.t = e.clock.t.Add(countWait)
	v := e.open().V
	db := &afterReadDB{inner: e.db}
	db.after = func() {
		if _, err := e.f.CountUsage(ctx, testShow); err != nil {
			t.Fatal(err)
		}
	}
	usage, err := e.facade(db).CountUsage(ctx, testShow)
	if err != nil || usage.Questions != 5 {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	if got := e.open().V; got != v+1 {
		t.Fatalf("open v %d -> %d: the count bumped twice", v, got)
	}
}

func TestLive_MakesTheCountFrom60sAfterEnd(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids := e.countedShow()
	e.clock.t = e.clock.t.Add(30 * time.Second)
	live, err := e.f.Live(ctx, testShow)
	if err != nil || live.State != "ending" || live.PollSeconds != 5 || e.show().Usage != nil {
		t.Fatalf("at 30 s: live = %+v, %v", live, err)
	}
	e.clock.t = e.clock.t.Add(30 * time.Second)
	// From 60 s the build answers the current state and starts the count in
	// the background; the next build answers "ended".
	live, err = e.f.Live(ctx, testShow)
	if err != nil || live.State != "ending" {
		t.Fatalf("at 60 s: live = %+v, %v", live, err)
	}
	e.f.counts.wg.Wait()
	if e.show().Usage == nil {
		t.Fatal("no count after the build at 60 s")
	}
	live, err = e.f.Live(ctx, testShow)
	if err != nil {
		t.Fatal(err)
	}
	o := e.open()
	if live.State != "ended" || live.PollSeconds != 0 || live.Current != "" || live.V != o.V || live.RemovedAt != o.RemovedAt || e.show().Usage == nil {
		t.Fatalf("after the count: live = %+v, open v %d", live, o.V)
	}
	// ids[1] is hidden, so its vote is left out of the counts.
	if len(live.Counts) != 2 || live.Counts[ids[0]] != 2 || live.Counts[ids[2]] != 2 {
		t.Fatalf("final counts = %v", live.Counts)
	}
	// Later builds find the count and write nothing.
	e.clock.tick()
	snap := e.snapshot()
	if _, err := e.f.Live(ctx, testShow); err != nil {
		t.Fatal(err)
	}
	after := e.snapshot()
	for k, v := range snap {
		if after[k] != v {
			t.Fatalf("a build after the count wrote %s", k)
		}
	}
}

func TestEndAndCount_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	onAir := func(e *env) {
		e.createShow()
		ids := e.approvedQuestions(2)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
		e.goLive()
	}
	everyFault(t, onAir, func(e *env, f *Facade) error { _, err := f.EndShow(ctx, hostUser, testShow); return err })
	due := func(e *env) {
		e.countedShow()
		e.clock.t = e.clock.t.Add(countWait)
	}
	everyFault(t, due, func(e *env, f *Facade) error { _, err := f.CountUsage(ctx, testShow); return err })
	// Live reads, then starts the count in the background. A fault in its
	// own reads comes back from Live; a fault in the count reaches the
	// CountFailed hook. Either way every record is as before: the count
	// writes all of its records in one transaction or none.
	for n := 1; ; n++ {
		e := newEnv(t)
		due(e)
		e.clock.tick()
		before := e.snapshot()
		db := &faultyDB{inner: e.db, failAt: n}
		f := e.facade(db)
		var countErr error
		f.countFailed = func(_ dal4qnastage.ShowRef, err error) { countErr = err }
		_, err := f.Live(ctx, testShow)
		f.counts.wg.Wait()
		if db.ops < n {
			if err != nil || countErr != nil || n == 1 || e.show().Usage == nil {
				t.Fatalf("without a fault: %v, %v after %d operations", err, countErr, db.ops)
			}
			break
		}
		if err == nil {
			err = countErr
		}
		wantErr(t, err, errFault)
		after := e.snapshot()
		for k, v := range before {
			if after[k] != v {
				t.Fatalf("fault at operation %d left a partial write in %s", n, k)
			}
		}
	}
}

var (
	voterOnly1 = Caller{UserID: "u_vo1"}
	voterOnly2 = Caller{UserID: "u_vo2"}
)

// setTallies writes every one of testShow's 10 tallies with the given total.
func setTallies(t *testing.T, db dal.DB, total func(n int) int) {
	t.Helper()
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for n := range 10 {
			if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewVoteCountKey(testShow, n), &dbo4qnastage.VoteCountDbo{Counts: map[string]int{}, Total: total(n)})); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
