package facade4askstage

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func (e *env) submitAs(c Caller, requestID, text string) string {
	e.t.Helper()
	e.clock.tick()
	r, err := e.f.SubmitQuestion(context.Background(), c, SubmitQuestionRequest{Show: testShow, RequestID: requestID, Text: text, DisplayName: "Viewer " + c.UserID})
	if err != nil {
		e.t.Fatalf("SubmitQuestion: %v", err)
	}
	e.qids = append(e.qids, r.ID)
	e.users = append(e.users, c.UserID)
	return r.ID
}

func (e *env) approve(q string) {
	e.t.Helper()
	e.clock.tick()
	if _, err := e.f.ApproveQuestion(context.Background(), modUser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		e.t.Fatalf("ApproveQuestion: %v", err)
	}
}

// approvedQuestions submits and approves n questions, each by its own person.
func (e *env) approvedQuestions(n int) []string {
	e.t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = e.submitAs(Caller{UserID: fmt.Sprintf("u_%03d", i)}, "r", fmt.Sprintf("Question %d?", i))
		e.approve(ids[i])
	}
	return ids
}

func TestSubmitQuestion_WaitingAndNotPublic(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "req1", "  How do you light a small room?  ")
	if len(q) != 20 || q[:2] != "q_" {
		t.Fatalf("question ID %q is not q_ + 18 characters", q)
	}
	got := e.question(q)
	if got.Text != "How do you light a small room?" || got.Status != "pending" || got.Number != nil ||
		got.Author != (dbo4askstage.Author{UserID: viewer1.UserID, DisplayName: "Viewer u_v1"}) || !got.SubmittedAt.Equal(e.clock.now()) {
		t.Fatalf("question = %+v", got)
	}
	p := e.person(viewer1.UserID)
	if p.DisplayName != "Viewer u_v1" || !p.FirstSeenAt.Equal(e.clock.now()) || p.Pending[q].Text != got.Text || p.Mine[q] != "pending" {
		t.Fatalf("person = %+v", p)
	}
	if o, b := e.open(), e.stamp(); o.V != 0 || b.V != 0 || len(o.Entries) != 0 {
		t.Fatalf("a waiting question changed public state: open v %d, stamp v %d", o.V, b.V)
	}
	// A retried submit returns the same record and takes no second place.
	if again := e.submitAs(viewer1, "req1", "different text"); again != q {
		t.Fatalf("retry made %q, want %q", again, q)
	}
	if p := e.person(viewer1.UserID); len(p.Pending) != 1 {
		t.Fatalf("retry took another waiting place: %+v", p.Pending)
	}
}

func TestSubmitQuestion_Refusals(t *testing.T) {
	ctx := context.Background()
	ok := SubmitQuestionRequest{Show: testShow, RequestID: "r", Text: "Why?", DisplayName: "V"}
	with := func(change func(*SubmitQuestionRequest)) SubmitQuestionRequest {
		r := ok
		change(&r)
		return r
	}
	for _, tc := range []struct {
		name   string
		caller Caller
		req    SubmitQuestionRequest
		want   error
	}{
		{"signed out", Caller{}, ok, ErrUnauthenticated},
		{"bad show", viewer1, with(func(r *SubmitQuestionRequest) { r.Show.HappeningID = "" }), ErrBadRequest},
		{"no request ID", viewer1, with(func(r *SubmitQuestionRequest) { r.RequestID = "" }), ErrBadRequest},
		{"empty text", viewer1, with(func(r *SubmitQuestionRequest) { r.Text = "   " }), ErrBadRequest},
		{"301 characters", viewer1, with(func(r *SubmitQuestionRequest) { r.Text = strings.Repeat("é", 301) }), ErrBadRequest},
		{"no name", viewer1, with(func(r *SubmitQuestionRequest) { r.DisplayName = "" }), ErrBadRequest},
		{"41-character name", viewer1, with(func(r *SubmitQuestionRequest) { r.DisplayName = strings.Repeat("n", 41) }), ErrBadRequest},
		{"no show", viewer1, with(func(r *SubmitQuestionRequest) { r.Show.HappeningID = "missing" }), ErrShowNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.createShow()
			_, err := e.f.SubmitQuestion(ctx, tc.caller, tc.req)
			wantErr(t, err, tc.want)
		})
	}
	t.Run("300 characters fit", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		if _, err := e.f.SubmitQuestion(ctx, viewer1, with(func(r *SubmitQuestionRequest) { r.Text = strings.Repeat("é", 300) })); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSubmitQuestion_ShowState(t *testing.T) {
	ctx := context.Background()
	req := SubmitQuestionRequest{Show: testShow, RequestID: "r", Text: "Why?", DisplayName: "V"}
	t.Run("ended", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		e.endShow()
		_, err := e.f.SubmitQuestion(ctx, viewer1, req)
		wantErr(t, err, ErrShowEnded)
	})
	t.Run("paused", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		c := e.controls()
		c.Submissions = dbo4askstage.SubmissionsPaused
		e.setRecord(dal4askstage.NewControlsKey(testShow), c)
		_, err := e.f.SubmitQuestion(ctx, viewer1, req)
		wantErr(t, err, ErrSubmissionsClosed)
	})
	t.Run("three waiting", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		for i := range 3 {
			e.submitAs(viewer1, fmt.Sprint(i), "Why?")
		}
		e.clock.tick()
		_, err := e.f.SubmitQuestion(ctx, viewer1, req)
		wantErr(t, err, ErrTooManyWaiting)
	})
	t.Run("one a second", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		e.submitAs(viewer1, "a", "Why?")
		_, err := e.f.SubmitQuestion(ctx, viewer1, req)
		wantErr(t, err, ErrTooFast)
	})
	t.Run("a retry within the second returns the same question", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "a", "Why?")
		// The same request again, at once: the lookup finds Q before the limit.
		r, err := e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "a", Text: "Why?", DisplayName: "V"})
		if err != nil || r.ID != q {
			t.Fatalf("retry = %+v, %v; want the same question", r, err)
		}
	})
}

func TestSubmitQuestion_SecondQuestionUpdatesThePersonField(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	first := e.submitAs(viewer1, "a", "First?")
	e.clock.tick()
	r, err := e.f.SubmitQuestion(context.Background(), viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "b", Text: "Second?", DisplayName: "New name"})
	if err != nil {
		t.Fatal(err)
	}
	p := e.person(viewer1.UserID)
	if len(p.Pending) != 2 || p.Pending[first].Text != "First?" || p.Pending[r.ID].Text != "Second?" ||
		p.Mine[first] != "pending" || p.Mine[r.ID] != "pending" || p.DisplayName != "New name" {
		t.Fatalf("person = %+v", p)
	}
}

func TestSetMine_DropsDecidedEntriesPast50(t *testing.T) {
	p := &dbo4askstage.PersonDbo{Mine: map[string]string{"q_pending": "pending"},
		Pending: map[string]dbo4askstage.PendingText{"q_00": {Text: "kept text of a removed waiting question"}}}
	for i := range 49 {
		p.Mine[fmt.Sprintf("q_%02d", i)] = "approved"
	}
	updates := setMine(p, "q_new", "pending")
	if len(p.Mine) != 50 || p.Mine["q_pending"] != "pending" || p.Mine["q_new"] != "pending" {
		t.Fatalf("mine = %v", p.Mine)
	}
	if _, kept := p.Mine["q_00"]; kept {
		t.Fatal("the first decided entry in ID order was not dropped")
	}
	if _, kept := p.Pending["q_00"]; kept {
		t.Fatal("a dropped entry's kept waiting text stayed")
	}
	var paths []string
	for _, u := range updates {
		paths = append(paths, pathOf(u))
	}
	if strings.Join(paths, " ") != "mine.q_00 pending.q_00 mine.q_new" {
		t.Fatalf("updates = %v", paths)
	}
	if updates := setMine(p, "q_new", "approved"); len(p.Mine) != 50 || len(updates) != 1 { // already listed: nothing drops
		t.Fatalf("updating a listed entry dropped one: %d, %d updates", len(p.Mine), len(updates))
	}
}

// A pending entry never drops off the own list, whatever its ID: the
// waiting count reads it, so dropping one would let a 4th waiting question in.
func TestSetMine_NeverDropsAPendingEntry(t *testing.T) {
	p := &dbo4askstage.PersonDbo{Mine: map[string]string{}, Pending: map[string]dbo4askstage.PendingText{}}
	for _, id := range []string{"q_00", "q_01"} { // sort before every decided entry
		p.Mine[id] = "pending"
		p.Pending[id] = dbo4askstage.PendingText{Text: "Waiting?"}
	}
	for i := range 48 {
		p.Mine[fmt.Sprintf("q_%02d", 10+i)] = "rejected"
	}
	setMine(p, "q_zz", "pending")
	p.Pending["q_zz"] = dbo4askstage.PendingText{Text: "Third?"}
	if p.Mine["q_00"] != "pending" || p.Mine["q_01"] != "pending" || len(p.Mine) != 50 || waiting(p) != 3 {
		t.Fatalf("mine = %v, waiting %d", p.Mine, waiting(p))
	}
	if _, kept := p.Mine["q_10"]; kept {
		t.Fatal("the first decided entry was not the one dropped")
	}
}

func TestSubmitQuestion_EveryStorageFault(t *testing.T) {
	req := SubmitQuestionRequest{Show: testShow, RequestID: "r", Text: "Why?", DisplayName: "V"}
	q := questionID(viewer1.UserID, "r")
	step := func(e *env, f *Facade) error {
		_, err := f.SubmitQuestion(context.Background(), viewer1, req)
		return err
	}
	// A new person, then a person who already asked.
	everyFault(t, func(e *env) { e.createShow() }, step, questionKey(q))
	everyFault(t, func(e *env) { e.createShow(); e.submitAs(viewer1, "earlier", "Earlier?") }, step, questionKey(q))
}
