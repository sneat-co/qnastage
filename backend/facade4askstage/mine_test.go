package facade4askstage

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// E: the caller's own list after a reload, from their person record only:
// every own entry with its status, the waiting text only while it waits, in
// question-ID order. Nothing is written.
func TestMyQuestions_TheCallersOwnList(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	approved := e.submitAs(viewer1, "a", "Approved?")
	e.approve(approved)
	rejected := e.submitAs(viewer1, "r", "Rejected?")
	e.clock.tick()
	if _, err := e.f.RejectQuestion(ctx, modUser, qreq(rejected)); err != nil {
		t.Fatal(err)
	}
	waiting := e.submitAs(viewer1, "w", "Still waiting?")
	withdrawn := e.submitAs(viewer1, "x", "Withdrawn?")
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(withdrawn)); err != nil {
		t.Fatal(err)
	}
	e.submitAs(viewer2, "o", "Someone else's?")
	before := e.snapshot()
	got, err := e.f.MyQuestions(ctx, viewer1, testShow)
	if err != nil {
		t.Fatal(err)
	}
	waitedAt := e.person(viewer1.UserID).Pending[waiting].At
	want := []MyQuestion{
		{ID: approved, Status: "approved"},
		{ID: rejected, Status: "rejected"},
		{ID: waiting, Status: "pending", Text: "Still waiting?", At: &waitedAt},
		{ID: withdrawn, Status: "withdrawn"},
	}
	slices.SortFunc(want, func(a, b MyQuestion) int {
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	if !reflect.DeepEqual(got.Questions, want) {
		t.Fatalf("own list = %+v\nwant %+v", got.Questions, want)
	}
	byCode, err := e.f.MyQuestionsByCode(ctx, viewer1, show.Code)
	if err != nil || !reflect.DeepEqual(byCode, got) {
		t.Fatalf("by code = %+v, %v", byCode, err)
	}
	if fmt := e.snapshot(); !reflect.DeepEqual(fmt, before) {
		t.Fatal("reading the own list wrote")
	}
}

// A kept text whose entry is no longer waiting (written before the text was
// erased at once) is never answered.
func TestMyQuestions_AKeptTextIsShownOnlyWhileWaiting(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "w", "Waiting?")
	p := e.person(viewer1.UserID)
	p.Mine[q] = "rejected"
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	got, err := e.f.MyQuestions(context.Background(), viewer1, testShow)
	if err != nil || len(got.Questions) != 1 || got.Questions[0].Text != "" || got.Questions[0].At != nil {
		t.Fatalf("own list = %+v, %v", got, err)
	}
}

func TestMyQuestions_Refusals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	got, err := e.f.MyQuestions(ctx, viewer2, testShow) // no person record
	if err != nil || got.Questions == nil || len(got.Questions) != 0 {
		t.Fatalf("no record = %+v, %v", got, err)
	}
	_, err = e.f.MyQuestions(ctx, Caller{}, testShow)
	wantErr(t, err, ErrUnauthenticated)
	_, err = e.f.MyQuestions(ctx, viewer1, dal4askstage.ShowRef{})
	wantErr(t, err, ErrBadRequest)
	_, err = e.f.MyQuestionsByCode(ctx, Caller{}, show.Code)
	wantErr(t, err, ErrUnauthenticated)
	_, err = e.f.MyQuestionsByCode(ctx, viewer1, "zzzzzz")
	wantErr(t, err, ErrShowNotFound)
	db := &faultyDB{inner: e.db, failAt: 1}
	_, err = e.facade(db).MyQuestions(ctx, viewer1, testShow)
	wantErr(t, err, errFault)
}

// F: submit and vote by the public show code. The code is resolved on the
// server, then T1 and T2 run as by the show: the same idempotency and
// limits.
func TestSubmitAndVoteByCode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	e.clock.tick()
	req := SubmitByCodeRequest{Code: show.Code, RequestID: "c1", Text: "By code?", DisplayName: "V"}
	first, err := e.f.SubmitQuestionByCode(ctx, viewer1, req)
	if err != nil || first.ID != questionID(viewer1.UserID, "c1") || first.Question.Status != "pending" {
		t.Fatalf("submit by code = %+v, %v", first, err)
	}
	e.qids = append(e.qids, first.ID)
	before := e.snapshot()
	again, err := e.f.SubmitQuestionByCode(ctx, viewer1, req) // a retry within the second
	if err != nil || again.ID != first.ID || e.question(first.ID).Text != "By code?" {
		t.Fatalf("retry = %+v, %v", again, err)
	}
	if !reflect.DeepEqual(e.snapshot(), before) {
		t.Fatal("a retried submit by code wrote")
	}
	_, err = e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: show.Code, RequestID: "c2", Text: "Again?", DisplayName: "V"})
	wantErr(t, err, ErrTooFast) // the one-a-second limit holds by code too
	for i, rid := range []string{"c2", "c3"} {
		e.clock.tick()
		if _, err := e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: show.Code, RequestID: rid, Text: "More?", DisplayName: "V"}); err != nil {
			t.Fatalf("submit %d: %v", i, err)
		}
	}
	e.clock.tick()
	_, err = e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: show.Code, RequestID: "c4", Text: "Fourth?", DisplayName: "V"})
	wantErr(t, err, ErrTooManyWaiting)

	e.approve(first.ID)
	e.clock.tick()
	r, err := e.f.VoteByCode(ctx, viewer2, VoteByCodeRequest{Code: show.Code, QuestionID: first.ID})
	if err != nil || r.AlreadyVoted || !r.Votes[first.ID] {
		t.Fatalf("vote by code = %+v, %v", r, err)
	}
	e.clock.tick()
	if r, err := e.f.VoteByCode(ctx, viewer2, VoteByCodeRequest{Code: show.Code, QuestionID: first.ID}); err != nil || !r.AlreadyVoted {
		t.Fatalf("a second vote by code = %+v, %v", r, err)
	}
	if counts, total := e.tallies(10); counts[first.ID] != 1 || total != 1 {
		t.Fatalf("tallies %v total %d", counts, total)
	}
}

func TestByCode_Refusals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	_, err := e.f.SubmitQuestionByCode(ctx, Caller{}, SubmitByCodeRequest{Code: show.Code, RequestID: "r", Text: "T?", DisplayName: "V"})
	wantErr(t, err, ErrUnauthenticated)
	_, err = e.f.VoteByCode(ctx, Caller{}, VoteByCodeRequest{Code: show.Code, QuestionID: "q_" + strings.Repeat("A", 18)})
	wantErr(t, err, ErrUnauthenticated)
	for _, code := range []string{"", "zzzzzz"} {
		_, err = e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: code, RequestID: "r", Text: "T?", DisplayName: "V"})
		wantErr(t, err, ErrShowNotFound)
		_, err = e.f.VoteByCode(ctx, viewer1, VoteByCodeRequest{Code: code, QuestionID: "q_" + strings.Repeat("A", 18)})
		wantErr(t, err, ErrShowNotFound)
	}
	// A retired code the instance does not remember is not found.
	e.retire(show.Code)
	_, err = e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: show.Code, RequestID: "r", Text: "T?", DisplayName: "V"})
	wantErr(t, err, ErrShowNotFound)
	// The request is still checked by T1 and T2.
	e.claim("cccccc", "space1/"+testShow.HappeningID)
	_, err = e.f.SubmitQuestionByCode(ctx, viewer1, SubmitByCodeRequest{Code: "cccccc", RequestID: "r", Text: " ", DisplayName: "V"})
	wantErr(t, err, ErrBadRequest)
	_, err = e.f.VoteByCode(ctx, viewer1, VoteByCodeRequest{Code: "cccccc"})
	wantErr(t, err, ErrBadRequest)
}

// The list comes in question-ID order, whatever order the record's map
// holds: 20 entries, more than a small map keeps in insertion order.
func TestMyQuestions_InQuestionIDOrder(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	e.submitAs(viewer1, "w", "Waiting?")
	p := e.person(viewer1.UserID)
	for i := range 20 {
		p.Mine[questionID(viewer1.UserID, string(rune('a'+i)))] = "approved"
	}
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	for range 3 {
		got, err := e.f.MyQuestions(context.Background(), viewer1, testShow)
		if err != nil || len(got.Questions) != 21 {
			t.Fatalf("own list = %+v, %v", got, err)
		}
		if !slices.IsSortedFunc(got.Questions, func(a, b MyQuestion) int { return strings.Compare(a.ID, b.ID) }) {
			t.Fatalf("not in question-ID order: %+v", got.Questions)
		}
	}
}
