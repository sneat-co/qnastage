package facade4askstage

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// MyQuestion is one entry of the caller's own list (people/{u}.mine).
type MyQuestion struct {
	ID string `json:"id"`
	// Status is the question's status as the own list keeps it: pending,
	// approved, rejected, withdrawn, hidden, presenting or finished. A
	// question its author withdrew while it waited reads withdrawn (the
	// owner, 2026-11-15); one withdrawn before that value existed reads
	// rejected, as it was stored (docs/slice3-plan.md, D).
	Status string `json:"status"`
	// Text and At are the waiting text and its time, kept only while the
	// question waits (status pending); empty otherwise.
	Text string     `json:"text,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

// MyQuestionsAnswer is the caller's own list for one show.
type MyQuestionsAnswer struct {
	Questions []MyQuestion `json:"questions"`
}

// MyQuestions answers the signed-in caller's own questions for a show, for
// the audience page after a reload: one read of people/{caller}, nothing
// written, nothing new stored. Every own entry is listed with its status, in
// question-ID order (the record keeps no time for decided entries); the
// waiting text only while the status is pending. A person with no record
// gets an empty list.
func (f *Facade) MyQuestions(ctx context.Context, caller Caller, show dal4askstage.ShowRef) (*MyQuestionsAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := validateShow(show); err != nil {
		return nil, err
	}
	var person *dbo4askstage.PersonDbo
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		person, _, _, err = getPerson(ctx, tx, show, caller.UserID, time.Time{})
		return err
	})
	if err != nil {
		return nil, err
	}
	answer := &MyQuestionsAnswer{Questions: make([]MyQuestion, 0, len(person.Mine))}
	for id, status := range person.Mine {
		entry := MyQuestion{ID: id, Status: status}
		if pending, kept := person.Pending[id]; kept && status == dbo4askstage.QuestionPending {
			entry.Text, entry.At = pending.Text, &pending.At
		}
		answer.Questions = append(answer.Questions, entry)
	}
	slices.SortFunc(answer.Questions, func(a, b MyQuestion) int { return strings.Compare(a.ID, b.ID) })
	return answer, nil
}

// MyQuestionsByCode is MyQuestions for the public show code (Sheet D): the
// audience page knows the code, not the Space or the happening.
func (f *Facade) MyQuestionsByCode(ctx context.Context, caller Caller, code string) (*MyQuestionsAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return f.MyQuestions(ctx, caller, show)
}

// SubmitByCodeRequest asks T1 for the show a public code names.
type SubmitByCodeRequest struct {
	Code        string
	RequestID   string
	Text        string
	DisplayName string
}

// SubmitQuestionByCode resolves the show code on the server (Sheet D, the
// 60 s code memory) and runs T1 unchanged: the same request-ID retry, the
// limits and the checks. The request ID, the text and the name are checked
// before the code is looked up, so a request T1 would refuse reads nothing.
func (f *Facade) SubmitQuestionByCode(ctx context.Context, caller Caller, req SubmitByCodeRequest) (*QuestionResult, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := checkSubmitInput(req); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return f.SubmitQuestion(ctx, caller, SubmitQuestionRequest{Show: show, RequestID: req.RequestID, Text: req.Text, DisplayName: req.DisplayName})
}

// VoteByCodeRequest asks T2 for the show a public code names.
type VoteByCodeRequest struct {
	Code       string
	QuestionID string
}

// VoteByCode resolves the show code on the server and runs T2 unchanged:
// one vote per person and question, the 5 s copy and the 10 s deadline.
// The question ID's form is checked before the code is looked up.
func (f *Facade) VoteByCode(ctx context.Context, caller Caller, req VoteByCodeRequest) (*VoteResult, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := checkQuestionID(req.QuestionID); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return f.Vote(ctx, caller, VoteRequest{Show: show, QuestionID: req.QuestionID})
}
