package facade4askstage

import (
	"context"
	"testing"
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

func (e *env) submissions(c Caller, state string) error {
	e.clock.tick()
	_, err := e.f.SetSubmissions(context.Background(), c, SetSubmissionsRequest{Show: testShow, Submissions: state})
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
	if q.Status != "presenting" || q.PresentedAt == nil || c.Current != ids[0] || c.Rev != 1 ||
		o.Current != ids[0] || o.StatusOf[ids[0]] != "p" || o.V != 3 || b.V != 3 || b.Current != ids[0] {
		t.Fatalf("after present: question %+v controls %+v open v %d current %q; stamp %+v", q, c, o.V, o.Current, b)
	}
	if err := e.present(hostUser, ids[0]); err != nil || e.open().V != 3 {
		t.Fatalf("a repeated present bumped or failed: %v", err)
	}
	wantErr(t, e.present(hostUser, ids[1]), ErrAnotherOnAir)
	wantErr(t, e.finish(hostUser, ids[1]), ErrInvalidState)
	if err := e.finish(organiser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q, c, o, b = e.question(ids[0]), e.controls(), e.open(), e.stamp()
	if q.Status != "finished" || q.FinishedAt == nil || c.Current != "" || c.Rev != 2 ||
		o.Current != "" || o.StatusOf[ids[0]] != "f" || o.V != 4 || b.V != 4 || b.Current != "" {
		t.Fatalf("after finish: question %+v controls %+v open v %d current %q; stamp %+v", q, c, o.V, o.Current, b)
	}
	if err := e.finish(hostUser, ids[0]); err != nil || e.open().V != 4 {
		t.Fatalf("a repeated finish bumped or failed: %v", err)
	}
	wantErr(t, e.present(hostUser, ids[0]), ErrInvalidState) // finished never reopens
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
	if c := e.controls(); c.Current != ids[0] {
		t.Fatalf("current = %q, want %q", c.Current, ids[0])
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
	if err := e.submissions(hostUser, "open"); err != nil || e.stamp().Submissions != "open" || e.open().V != 2 {
		t.Fatalf("resume: %v", err)
	}
	if err := e.submissions(organiser, "closed"); err != nil || e.stamp().Submissions != "closed" || e.open().V != 3 {
		t.Fatalf("close: %v", err)
	}
	_, tooFast := e.f.SetSubmissions(context.Background(), organiser, SetSubmissionsRequest{Show: testShow, Submissions: "paused"})
	wantErr(t, tooFast, ErrTooFast)
	if c := e.controls(); c.Voting != "open" {
		t.Fatalf("closing submissions closed voting: %+v", c)
	}
	wantErr(t, e.submissions(hostUser, "open"), ErrInvalidState)
	wantErr(t, e.submissions(hostUser, "later"), ErrBadRequest)
	wantErr(t, e.submissions(modUser, "paused"), ErrForbidden)
	_, err := e.f.SetSubmissions(context.Background(), hostUser, SetSubmissionsRequest{Submissions: "paused"})
	wantErr(t, err, ErrBadRequest)
	e.endShow()
	wantErr(t, e.submissions(hostUser, "paused"), ErrShowEnded)
}

func TestHostCommands_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	var ids []string
	approved := func(e *env) { e.createShow(); ids = e.approvedQuestions(1) }
	presenting := func(e *env) { approved(e); _ = e.present(hostUser, ids[0]) }
	everyFault(t, approved, func(e *env, f *Facade) error { _, err := f.PresentQuestion(ctx, hostUser, qreq(ids[0])); return err })
	everyFault(t, presenting, func(e *env, f *Facade) error { _, err := f.FinishQuestion(ctx, hostUser, qreq(ids[0])); return err })
	everyFault(t, approved, func(e *env, f *Facade) error {
		_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Submissions: "paused"})
		return err
	})
}
