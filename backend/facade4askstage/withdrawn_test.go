package facade4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// withdraw is T4c by the author on a waiting question, a second after the
// last step.
func (e *env) withdraw(c Caller, q string) *dbo4askstage.QuestionDbo {
	e.t.Helper()
	e.clock.tick()
	got, err := e.f.RemoveOwnQuestion(context.Background(), c, qreq(q))
	if err != nil {
		e.t.Fatalf("withdraw %s: %v", q, err)
	}
	return got
}

// A withdrawn question is treated as a rejected one everywhere but its
// status: the staff commands answer its status and write nothing (approve,
// reject) or refuse it (hide, present, finish), as for a rejected question;
// it is not votable, not in the waiting queue, and holds no waiting place.
func TestWithdrawn_MirrorsRejected(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		status string
		decide func(e *env, q string)
	}{
		{dbo4askstage.QuestionRejected, func(e *env, q string) {
			e.clock.tick()
			if _, err := e.f.RejectQuestion(ctx, modUser, qreq(q)); err != nil {
				t.Fatal(err)
			}
		}},
		{dbo4askstage.QuestionWithdrawn, func(e *env, q string) { e.withdraw(viewer1, q) }},
	} {
		t.Run(c.status, func(t *testing.T) {
			e := newEnv(t)
			show := e.createShow()
			f := e.byCode(defaultSpaceRoles())
			q := e.submitAs(viewer1, "d", "Decided?")
			c.decide(e, q)
			if got := e.question(q); got.Status != c.status {
				t.Fatalf("stored status %q, want %q", got.Status, c.status)
			}
			if p := e.person(viewer1.UserID); p.Mine[q] != c.status || len(p.Pending) != 0 {
				t.Fatalf("person = %+v", p)
			}
			before := e.snapshot()
			for name, step := range map[string]func(context.Context, Caller, QuestionRequest) (*dbo4askstage.QuestionDbo, error){
				"approve": e.f.ApproveQuestion, "reject": e.f.RejectQuestion,
			} {
				e.clock.tick()
				if got, err := step(ctx, modUser, qreq(q)); err != nil || got.Status != c.status {
					t.Fatalf("%s = %+v, %v; want %s", name, got, err, c.status)
				}
			}
			for name, step := range map[string]func(context.Context, Caller, QuestionRequest) (*dbo4askstage.QuestionDbo, error){
				"hide": e.f.HideQuestion, "present": e.f.PresentQuestion, "finish": e.f.FinishQuestion,
			} {
				e.clock.tick()
				caller := hostUser
				if name == "hide" {
					caller = modUser
				}
				_, err := step(ctx, caller, qreq(q))
				wantErr(t, err, ErrInvalidState)
			}
			e.clock.t = e.clock.t.Add(6 * time.Second) // a fresh vote copy
			_, err := e.vote(viewer2, q)
			wantErr(t, err, ErrNotVotable)
			if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
				t.Fatal("a staff command or a vote on a decided question wrote")
			}
			board, err := f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
			if err != nil || len(board.Queue) != 0 {
				t.Fatalf("board queue = %+v, %v", board, err)
			}
			// The place is free: three more wait, a fourth does not.
			for i := range 3 {
				e.submitAs(viewer1, fmt.Sprint("w", i), fmt.Sprint("Waiting ", i, "?"))
			}
			e.clock.tick()
			_, err = e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "w3", Text: "Fourth?", DisplayName: "V"})
			wantErr(t, err, ErrTooManyWaiting)
			// The count: asked, not approved.
			e.endShow()
			e.clock.t = e.clock.t.Add(time.Minute)
			usage, err := e.f.CountUsage(ctx, testShow)
			if err != nil || usage.Questions != 4 || usage.Approved != 0 {
				t.Fatalf("usage = %+v, %v", usage, err)
			}
		})
	}
}

// A repeated withdrawal answers withdrawn again and changes only the
// question record's text and name, already erased: nothing public, the
// decision and the own list stay.
func TestWithdrawn_Repeat(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "w", "Withdraw me?")
	first := e.withdraw(viewer1, q)
	before := e.snapshot()
	e.clock.tick()
	db := &faultyDB{inner: e.db} // counts the storage operations, fails none
	again, err := e.facade(db).RemoveOwnQuestion(context.Background(), viewer1, qreq(q))
	if err != nil || db.ops != 2 { // Q read and Q written: no board record, no person record
		t.Fatalf("repeat: %v after %d storage operations", err, db.ops)
	}
	if again.Status != dbo4askstage.QuestionWithdrawn || first.Status != again.Status {
		t.Fatalf("repeat = %+v, first %+v", again, first)
	}
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("a repeated withdrawal changed a record")
	}
	// After End it still answers the same.
	e.endShow()
	if got := e.withdraw(viewer1, q); got.Status != dbo4askstage.QuestionWithdrawn {
		t.Fatalf("after End = %+v", got)
	}
}

// Questions withdrawn before the value existed are stored as rejected, by
// their author; they stay so (no migration): a repeat keeps rejected, and
// the own list answers rejected.
func TestWithdrawn_EarlierWithdrawalsStayRejected(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "w", "Old withdrawal?")
	stored := e.question(q)
	stored.Status, stored.Text, stored.Author.DisplayName = dbo4askstage.QuestionRejected, dbo4askstage.RemovedText, ""
	stored.Decided = &dbo4askstage.Decided{By: viewer1.UserID, At: e.clock.t, Action: dbo4askstage.ActionReject}
	e.setRecord(questionKey(q), stored)
	p := e.person(viewer1.UserID)
	delete(p.Pending, q)
	p.Mine[q] = dbo4askstage.QuestionRejected
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	if got := e.withdraw(viewer1, q); got.Status != dbo4askstage.QuestionRejected {
		t.Fatalf("repeat on an earlier withdrawal = %+v", got)
	}
	if p := e.person(viewer1.UserID); p.Mine[q] != dbo4askstage.QuestionRejected {
		t.Fatalf("person = %+v", p)
	}
	mine, err := e.f.MyQuestions(ctx, viewer1, testShow)
	if err != nil || len(mine.Questions) != 1 || mine.Questions[0].Status != dbo4askstage.QuestionRejected {
		t.Fatalf("own list = %+v, %v", mine, err)
	}
}

// A stored record with status withdrawn loads, and the own list answers it
// without text, also when an older record still keeps a waiting text.
func TestWithdrawn_StoredRecordsLoad(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "w", "Kept text?")
	stored := e.question(q)
	stored.Status = dbo4askstage.QuestionWithdrawn
	e.setRecord(questionKey(q), stored)
	if got := e.question(q); got.Status != dbo4askstage.QuestionWithdrawn || got.Text != "Kept text?" {
		t.Fatalf("question = %+v", got)
	}
	p := e.person(viewer1.UserID)
	p.Mine[q] = dbo4askstage.QuestionWithdrawn // the waiting text kept
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	mine, err := e.f.MyQuestions(ctx, viewer1, testShow)
	if err != nil || len(mine.Questions) != 1 || mine.Questions[0] != (MyQuestion{ID: q, Status: dbo4askstage.QuestionWithdrawn}) {
		t.Fatalf("own list = %+v, %v", mine, err)
	}
	if b, _ := json.Marshal(mine); strings.Contains(string(b), "Kept text?") {
		t.Fatalf("own list carries the text: %s", b)
	}
	// The kept text holds no place.
	if n := waiting(p); n != 0 {
		t.Fatalf("waiting = %d", n)
	}
}

// A withdrawn entry drops off a full own list like any decided entry, before
// a later ID's entry and never instead of a waiting one.
func TestSetMine_DropsAWithdrawnEntry(t *testing.T) {
	p := &dbo4askstage.PersonDbo{Mine: map[string]string{"q_00": dbo4askstage.QuestionPending}, Pending: map[string]dbo4askstage.PendingText{"q_00": {Text: "Waiting?"}}}
	p.Mine["q_01"] = dbo4askstage.QuestionWithdrawn
	for i := range 48 {
		p.Mine[fmt.Sprintf("q_%02d", 10+i)] = dbo4askstage.QuestionRejected
	}
	setMine(p, "q_zz", dbo4askstage.QuestionPending)
	if _, kept := p.Mine["q_01"]; kept || p.Mine["q_00"] != dbo4askstage.QuestionPending || len(p.Mine) != 50 {
		t.Fatalf("mine = %v", p.Mine)
	}
}
