package facade4askstage

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func (e *env) present(c Caller, q string) error {
	e.clock.tick()
	_, err := e.f.PresentQuestion(context.Background(), c, qreq(q))
	return err
}

func (e *env) finish(c Caller, q string) error {
	e.clock.tick()
	_, err := e.f.FinishQuestion(context.Background(), c, qreq(q))
	return err
}

// revOf is the stored controls revision of testShow, read through f's own
// database.
func revOf(f *Facade) int {
	c := new(dbo4askstage.ControlsDbo)
	_ = f.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewControlsKey(testShow), c))
	})
	return c.Rev
}

// rev is the stored controls revision: the one a staff board shows now.
func (e *env) rev() int {
	e.t.Helper()
	return e.controls().Rev
}

func (e *env) submissions(c Caller, state string) error {
	e.clock.tick()
	_, err := e.f.SetSubmissions(context.Background(), c, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: state})
	return err
}

func TestPresentAndFinish(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q, c, o, b := e.question(ids[0]), e.controls(), e.open(), e.stamp()
	if q.Status != "presenting" || q.PresentedAt == nil || !q.PresentedAt.Equal(e.clock.now()) || dbo4askstage.Value(c.Current) != ids[0] || c.Rev != 1 ||
		dbo4askstage.Value(o.Current) != ids[0] || o.StatusOf[ids[0]] != "p" || o.V != 3 || b.V != 3 || dbo4askstage.Value(b.Current) != ids[0] {
		t.Fatalf("after present: question %+v controls %+v open v %d; stamp %+v", q, c, o.V, b)
	}
	if err := e.present(hostUser, ids[0]); err != nil || e.open().V != 3 {
		t.Fatalf("a repeated present bumped or failed: %v", err)
	}
	wantErr(t, e.finish(hostUser, ids[1]), ErrInvalidState) // not on air
	if err := e.finish(organiser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q, c, o, b = e.question(ids[0]), e.controls(), e.open(), e.stamp()
	if q.Status != "finished" || q.FinishedAt == nil || c.Current != nil || c.Rev != 2 ||
		o.Current != nil || o.StatusOf[ids[0]] != "f" || o.V != 4 || b.V != 4 || b.Current != nil {
		t.Fatalf("after finish: question %+v controls %+v open v %d; stamp %+v", q, c, o.V, b)
	}
	// Unset current is stored as null, as the sheet shows unset values.
	for _, rec := range []string{raw(t, e.db, dal4askstage.NewControlsKey(testShow)), raw(t, e.db, dal4askstage.NewOpenKey(testShow)), raw(t, e.db, dal4askstage.NewStampKey(o.StampID))} {
		if !strings.Contains(rec, `"current":null`) {
			t.Fatalf("current is not stored as null: %s", rec)
		}
	}
	if err := e.finish(hostUser, ids[0]); err != nil || e.open().V != 4 {
		t.Fatalf("a repeated finish bumped or failed: %v", err)
	}
	wantErr(t, e.present(hostUser, ids[0]), ErrInvalidState) // finished never reopens
}

// T5 (approved 2026-11-15, answer "A"): presenting Y while X is on air
// finishes X and puts Y on air in one transaction, with one bump.
func TestPresent_OverTheQuestionOnAir(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(3)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	cBefore, vBefore := e.controls(), e.open().V
	if err := e.present(hostUser, ids[1]); err != nil {
		t.Fatal(err)
	}
	x, y, c, o, b := e.question(ids[0]), e.question(ids[1]), e.controls(), e.open(), e.stamp()
	now := e.clock.now()
	if x.Status != "finished" || x.FinishedAt == nil || !x.FinishedAt.Equal(now) {
		t.Fatalf("the one on air before: %+v", x)
	}
	if y.Status != "presenting" || y.PresentedAt == nil || !y.PresentedAt.Equal(now) {
		t.Fatalf("the one presented: %+v", y)
	}
	if dbo4askstage.Value(c.Current) != ids[1] || c.Rev != cBefore.Rev+1 || dbo4askstage.Value(o.Current) != ids[1] ||
		o.StatusOf[ids[0]] != "f" || o.StatusOf[ids[1]] != "p" || o.V != vBefore+1 || b.V != vBefore+1 || dbo4askstage.Value(b.Current) != ids[1] || o.RemovedAt != 0 {
		t.Fatalf("controls %+v; open v %d current %v statusOf %v; stamp %+v", c, o.V, o.Current, o.StatusOf, b)
	}
	// A retry or repeat of the same present writes nothing.
	before := e.snapshot()
	if err := e.present(hostUser, ids[1]); err != nil || fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatalf("a repeated present: %v, or it wrote", err)
	}
	// The one finished never reopens.
	wantErr(t, e.present(hostUser, ids[0]), ErrInvalidState)
}

// If the record of the question on air is not presenting (no step leaves
// that state), presenting over it is refused and writes nothing.
func TestPresent_OverAnInconsistentQuestionOnAir(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q := e.question(ids[0])
	q.Status = "approved"
	e.setRecord(questionKey(ids[0]), q)
	before := e.snapshot()
	wantErr(t, e.present(hostUser, ids[1]), ErrInvalidState)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("a refused present wrote")
	}
	c := e.controls()
	c.Current = dbo4askstage.Str("q_gone")
	e.setRecord(dal4askstage.NewControlsKey(testShow), c)
	wantErr(t, e.present(hostUser, ids[1]), ErrQuestionNotFound)
}

func TestFinish_QuestionNotOnAir(t *testing.T) {
	// A presenting question that is not controls.current (state set by
	// hand) finishes without clearing the one on air.
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q := e.question(ids[1])
	q.Status = "presenting"
	e.setRecord(questionKey(ids[1]), q)
	if err := e.finish(hostUser, ids[1]); err != nil {
		t.Fatal(err)
	}
	if c := e.controls(); dbo4askstage.Value(c.Current) != ids[0] {
		t.Fatalf("current = %v, want %q", c.Current, ids[0])
	}
}

func TestPresent_Refusals(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(1)
	wantErr(t, e.present(modUser, ids[0]), ErrForbidden)
	wantErr(t, e.present(hostUser, "q_missing"), ErrQuestionNotFound)
	pending := e.submitAs(viewer1, "p", "Waiting?")
	wantErr(t, e.present(hostUser, pending), ErrInvalidState)
	e.endShow()
	wantErr(t, e.present(hostUser, ids[0]), ErrShowEnded)
}

func TestSetSubmissions(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	if err := e.submissions(hostUser, "paused"); err != nil {
		t.Fatal(err)
	}
	c, o, b := e.controls(), e.open(), e.stamp()
	if c.Submissions != "paused" || c.Rev != 1 || o.V != 1 || b.V != 1 || b.Submissions != "paused" {
		t.Fatalf("after pause: controls %+v open v %d stamp %+v", c, o.V, b)
	}
	if err := e.submissions(hostUser, "paused"); err != nil || e.open().V != 1 {
		t.Fatalf("pausing again bumped or failed: %v", err)
	}
	// Reopen (approved 2026-11-15): open and paused any number of times,
	// each change bumping like pause.
	for i, state := range []string{"open", "paused", "open"} {
		if err := e.submissions(hostUser, state); err != nil {
			t.Fatal(err)
		}
		c, o, b := e.controls(), e.open(), e.stamp()
		if c.Submissions != state || c.Rev != 2+i || o.V != 2+i || b.V != 2+i || b.Submissions != state || !b.At.Equal(e.clock.now()) {
			t.Fatalf("after %s: controls %+v open v %d stamp %+v", state, c, o.V, b)
		}
	}
	if _, err := e.f.SubmitQuestion(context.Background(), viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "reopened", Text: "Open again?", DisplayName: "V"}); err != nil {
		t.Fatalf("a submit after reopening: %v", err)
	}
	if err := e.submissions(organiser, "closed"); err != nil || e.stamp().Submissions != "closed" || e.open().V != 5 {
		t.Fatalf("close: %v", err)
	}
	// Closed is final.
	before := e.snapshot()
	wantErr(t, e.submissions(hostUser, "open"), ErrInvalidState)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("a refused reopen wrote")
	}
	if c := e.controls(); c.Voting != "open" {
		t.Fatalf("closing submissions closed voting: %+v", c)
	}
	wantErr(t, e.submissions(hostUser, "paused"), ErrInvalidState)
	wantErr(t, e.submissions(hostUser, "later"), ErrBadRequest)
	wantErr(t, e.submissions(modUser, "paused"), ErrForbidden)
	_, err := e.f.SetSubmissions(context.Background(), hostUser, SetSubmissionsRequest{Rev: e.rev(), Submissions: "paused"})
	wantErr(t, err, ErrBadRequest)
	e.endShow()
	wantErr(t, e.submissions(hostUser, "paused"), ErrShowEnded)
}

func TestSetSubmissions_OneASecond(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(1)
	if err := e.submissions(hostUser, "paused"); err != nil {
		t.Fatal(err)
	}
	_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "closed"})
	wantErr(t, err, ErrTooFast)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	_, err = e.f.FinishQuestion(ctx, hostUser, qreq(ids[0]))
	wantErr(t, err, ErrTooFast)
}

func TestHostCommands_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	var ids []string
	approved := func(e *env) { e.createShow(); ids = e.approvedQuestions(1) }
	presenting := func(e *env) {
		approved(e)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, approved, func(e *env, f *Facade) error { _, err := f.PresentQuestion(ctx, hostUser, qreq(ids[0])); return err })
	everyFault(t, presenting, func(e *env, f *Facade) error { _, err := f.FinishQuestion(ctx, hostUser, qreq(ids[0])); return err })
	everyFault(t, approved, func(e *env, f *Facade) error {
		_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"})
		return err
	})
	everyFault(t, approved, func(e *env, f *Facade) error {
		_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "closed"})
		return err
	})
	paused := func(e *env) {
		approved(e)
		if err := e.submissions(hostUser, "paused"); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, paused, func(e *env, f *Facade) error {
		_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "open"})
		return err
	})
	twoOneOnAir := func(e *env) {
		e.createShow()
		ids = e.approvedQuestions(2)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, twoOneOnAir, func(e *env, f *Facade) error { _, err := f.PresentQuestion(ctx, hostUser, qreq(ids[1])); return err })
	everyFault(t, twoOneOnAir, func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
	finished := func(e *env) {
		twoOneOnAir(e)
		if err := e.finish(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, finished, func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
	onAirOnAPage := func(e *env) {
		e.createShow()
		ids = e.approvedQuestions(101)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, onAirOnAPage, func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
}
