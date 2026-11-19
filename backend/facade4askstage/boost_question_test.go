package facade4askstage

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func boostRead(t *testing.T, e *env, show dal4askstage.ShowRef, id string, wantErr error) BoostQuestionEvidence {
	t.Helper()
	var got BoostQuestionEvidence
	err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		got, err = ReadBoostQuestion(ctx, tx, show, id)
		return err
	})
	if !errors.Is(err, wantErr) || (err != nil && got != (BoostQuestionEvidence{})) {
		t.Fatalf("read %v/%s: %+v, err=%v, want %v", show, id, got, err, wantErr)
	}
	return got
}

func TestBoostQuestionAcrossPresentation(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.createShow()
	id := e.submitAs(viewer1, "first", "A real question?")
	read := func() BoostQuestionEvidence { return boostRead(t, e, testShow, id, nil) }
	if got := read(); got.QuestionStatus != "pending" || got.PresentedAt != nil {
		t.Fatal(got)
	}
	e.approve(id)
	if _, err := e.vote(viewer2, id); err != nil {
		t.Fatal(err)
	}
	wantErr(t, e.present(modUser, id), ErrForbidden)
	if got := read(); got.Show != testShow || got.QuestionID != id || got.ShowCreatedBy != organiser.UserID || got.QuestionStatus != "approved" || !got.HasOriginalText || got.PresentedAt != nil {
		t.Fatal(got)
	}
	if err := e.present(hostUser, id); err != nil {
		t.Fatal(err)
	}
	first := read()
	if first.ShowState != "scheduled" || first.QuestionStatus != "presenting" || first.PresentedAt == nil || !first.PresentedAt.Equal(e.clock.now()) {
		t.Fatal(first)
	}
	e.clock.t = friStart
	if _, err := e.f.StartShow(ctx, organiser, testReq); err != nil {
		t.Fatal(err)
	}
	if err := e.present(hostUser, id); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.ShowState != "live" || got.ShowLiveAt != nil || !got.PresentedAt.Equal(*first.PresentedAt) {
		t.Fatal(got)
	}
	next := e.submitAs(viewer2, "second", "Can I follow up?")
	e.approve(next)
	if err := e.present(hostUser, next); err != nil {
		t.Fatal(err)
	}
	finished := read()
	if finished.QuestionStatus != "finished" || !finished.PresentedAt.Equal(*first.PresentedAt) || !finished.FinishedAt.Equal(e.clock.now()) {
		t.Fatal(finished)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(id)); err != nil {
		t.Fatal(err)
	}
	e.withdraw(viewer1, id)
	if got := read(); got.QuestionStatus != "hidden" || got.HasOriginalText || !got.PresentedAt.Equal(*first.PresentedAt) || !got.FinishedAt.Equal(*finished.FinishedAt) {
		t.Fatal(got)
	}
	unanswered := e.submitAs(viewer1, "third", "Still waiting?")
	e.approve(unanswered)
	e.clock.tick()
	if _, err := e.f.EndShow(ctx, organiser, testShow); err != nil {
		t.Fatal(err)
	}
	got := boostRead(t, e, testShow, unanswered, nil)
	if got.ShowState != "ended" || !got.ShowEndedAt.Equal(e.clock.now()) || got.PresentedAt != nil {
		t.Fatal(got)
	}
	if replay := read(); !replay.PresentedAt.Equal(*first.PresentedAt) || !reflect.DeepEqual(replay, read()) {
		t.Fatalf("unstable historical evidence %+v", replay)
	}
}

func TestBoostQuestionRemovalAndCancellation(t *testing.T) {
	e := datingEnv(t)
	e.createShow()
	w := e.submitAs(viewer1, "withdraw", "Old question")
	e.withdraw(viewer1, w)
	original := boostRead(t, e, testShow, w, nil)
	if original.QuestionStatus != "withdrawn" || original.HasOriginalText || original.PresentedAt != nil {
		t.Fatal(original)
	}
	r := e.submitAs(viewer1, "replace", "Replacement question")
	e.approve(r)
	e.withdraw(viewer1, r)
	if got := boostRead(t, e, testShow, r, nil); got.QuestionID == w || got.HasOriginalText || got.PresentedAt != nil || got.QuestionStatus != "approved" {
		t.Fatal(got)
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	if got := boostRead(t, e, testShow, r, nil); got.ShowState != "cancelled" || got.PresentedAt != nil {
		t.Fatal(got)
	}
}

func TestBoostQuestionRefusesMissingOrContradictoryOriginal(t *testing.T) {
	e := newEnv(t)
	s := e.createShow()
	id := e.approvedQuestions(1)[0]
	if _, err := ReadBoostQuestion(context.Background(), nil, testShow, id); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	boostRead(t, e, testShow, "bad", ErrBadRequest)
	other := testShow
	other.SpaceID = "space2"
	boostRead(t, e, other, id, ErrShowNotFound)
	show2, _ := e.createShowWith("rq-test-show-0002")
	boostRead(t, e, show2, id, ErrQuestionNotFound)
	key := dal4askstage.NewShowKey(testShow)
	for _, mutate := range []func(*dbo4askstage.ShowDbo){
		func(s *dbo4askstage.ShowDbo) { s.CreatedBy = "" },
		func(s *dbo4askstage.ShowDbo) { s.State = "planning" },
		func(s *dbo4askstage.ShowDbo) { s.State = "ended" },
	} {
		bad := *s
		mutate(&bad)
		e.setRecord(key, &bad)
		boostRead(t, e, testShow, id, ErrInvalidState)
	}
	e.setRecord(key, s)
	q := e.question(id)
	early := q.SubmittedAt.Add(-time.Second)
	for _, mutate := range []func(*dbo4askstage.QuestionDbo){
		func(q *dbo4askstage.QuestionDbo) { q.Number = nil },
		func(q *dbo4askstage.QuestionDbo) { q.Status = "unknown" },
		func(q *dbo4askstage.QuestionDbo) { q.Status = "presenting" },
		func(q *dbo4askstage.QuestionDbo) { q.PresentedAt = &early },
		func(q *dbo4askstage.QuestionDbo) { q.Status = "finished"; q.FinishedAt = &early },
	} {
		bad := *q
		mutate(&bad)
		e.setRecord(questionKey(id), &bad)
		boostRead(t, e, testShow, id, ErrInvalidState)
	}
	end := q.SubmittedAt.Add(-time.Millisecond)
	s.State = "ended"
	s.EndedAt = &end
	e.setRecord(key, s)
	e.setRecord(questionKey(id), q)
	boostRead(t, e, testShow, id, ErrInvalidState)
}
