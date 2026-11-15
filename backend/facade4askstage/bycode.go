package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The by-code entry points (docs/slice4-plan.md, section 3). A show is named
// by its public code only: the owner has decided that the show record will
// stand on its own (layout in review), so the HTTP contract never carries a
// Space ID or a happening ID, and a later path change touches these
// functions, not the routes. Each one checks sign-in, then the request's
// form, then resolves the code (ResolveCode, the 60 s memory), then the
// caller's Space roles in the resolved show's Space (the SpaceRoles port),
// and runs the existing step unchanged: its role check before and on every
// attempt, its one-a-second limit and its retry answer.

// SpaceRoles answers a user's roles in a Space: the user record's copy
// (Appendix B, Roles). The host implements it.
type SpaceRoles interface {
	SpaceRoles(ctx context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error)
}

// MaxRequestIDBytes bounds a request ID taken by a by-code entry point.
const MaxRequestIDBytes = 128

// QuestionByCodeRequest names one question of the show a public code names.
type QuestionByCodeRequest struct {
	Code       string
	QuestionID string
}

// validQuestionID reports whether id has the form questionID draws: "q_" and
// 18 base62 characters. Any other ID cannot name a question, and checking it
// before any read keeps a malformed ID out of a record key.
func validQuestionID(id string) bool {
	if len(id) != 20 || !strings.HasPrefix(id, "q_") {
		return false
	}
	for _, c := range id[2:] {
		if !strings.ContainsRune(base62, c) {
			return false
		}
	}
	return true
}

func checkQuestionID(id string) error {
	if !validQuestionID(id) {
		return fmt.Errorf("%w: questionID is not a question ID", ErrBadRequest)
	}
	return nil
}

// signedIn refuses a caller without a user ID, before anything is read.
func signedIn(caller Caller) error {
	if caller.UserID == "" {
		return ErrUnauthenticated
	}
	return nil
}

// resolveFor resolves the code and fills the caller's roles in the show's
// Space from the SpaceRoles port. With no port the caller keeps what it was
// given (a host that passes the roles itself, or none: fail closed).
func (f *Facade) resolveFor(ctx context.Context, caller Caller, code string) (dal4askstage.ShowRef, Caller, error) {
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return show, caller, err
	}
	if f.spaceRoles == nil {
		return show, caller, nil
	}
	roles, err := f.spaceRoles.SpaceRoles(ctx, caller.UserID, show.SpaceID)
	if err != nil {
		return show, caller, err
	}
	return show, Caller{UserID: caller.UserID, SpaceID: show.SpaceID, SpaceRoles: roles}, nil
}

// questionStep runs one question step for the show a code names.
func (f *Facade) questionStep(ctx context.Context, caller Caller, req QuestionByCodeRequest,
	step func(context.Context, Caller, QuestionRequest) (*dbo4askstage.QuestionDbo, error)) (*dbo4askstage.QuestionDbo, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if err := checkQuestionID(req.QuestionID); err != nil {
		return nil, err
	}
	show, caller, err := f.resolveFor(ctx, caller, req.Code)
	if err != nil {
		return nil, err
	}
	return step(ctx, caller, QuestionRequest{Show: show, QuestionID: req.QuestionID})
}

// ApproveQuestionByCode is T3 for the show a code names.
func (f *Facade) ApproveQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.ApproveQuestion)
}

// RejectQuestionByCode is T4 for the show a code names.
func (f *Facade) RejectQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.RejectQuestion)
}

// HideQuestionByCode is T4b for the show a code names.
func (f *Facade) HideQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.HideQuestion)
}

// PresentQuestionByCode is T5 present for the show a code names.
func (f *Facade) PresentQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.PresentQuestion)
}

// FinishQuestionByCode is T5 finish for the show a code names.
func (f *Facade) FinishQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.FinishQuestion)
}

// RemoveOwnQuestionByCode is T4c (the author withdraws or removes their own
// question) for the show a code names. It needs no Space role; the author
// check stays inside the step's transaction.
func (f *Facade) RemoveOwnQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4askstage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.RemoveOwnQuestion)
}

// SetSubmissionsByCodeRequest asks T5 pause, reopen or close for the show a
// code names.
type SetSubmissionsByCodeRequest struct {
	Code        string
	Submissions string
}

// SetSubmissionsByCode is T5 pause, reopen and close for the show a code
// names.
func (f *Facade) SetSubmissionsByCode(ctx context.Context, caller Caller, req SetSubmissionsByCodeRequest) (*dbo4askstage.ControlsDbo, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	switch req.Submissions {
	case dbo4askstage.SubmissionsOpen, dbo4askstage.SubmissionsPaused, dbo4askstage.SubmissionsClosed:
	default:
		return nil, fmt.Errorf("%w: submissions can be open, paused or closed", ErrBadRequest)
	}
	show, caller, err := f.resolveFor(ctx, caller, req.Code)
	if err != nil {
		return nil, err
	}
	return f.SetSubmissions(ctx, caller, SetSubmissionsRequest{Show: show, Submissions: req.Submissions})
}

// EndShowByCode is T7 for the show a code names. It answers the show's public
// state after the step: "ending" from End until the count, then "ended" (the
// stamp's form, Appendix A).
func (f *Facade) EndShowByCode(ctx context.Context, caller Caller, code string) (string, error) {
	if err := signedIn(caller); err != nil {
		return "", err
	}
	show, caller, err := f.resolveFor(ctx, caller, code)
	if err != nil {
		return "", err
	}
	s, err := f.EndShow(ctx, caller, show)
	if err != nil {
		return "", err
	}
	if s.Usage != nil {
		return dbo4askstage.StampEnded, nil
	}
	return dbo4askstage.StampEnding, nil
}

// checkSubmitInput checks a typed question's request ID, text and name, in
// the same way T1 does, before the code is looked up: nothing is read for a
// request T1 would refuse.
func checkSubmitInput(req SubmitByCodeRequest) error {
	if req.RequestID == "" || len(req.RequestID) > MaxRequestIDBytes {
		return fmt.Errorf("%w: requestID is 1 to %d bytes", ErrBadRequest, MaxRequestIDBytes)
	}
	_, _, err := questionInput(req.Text, req.DisplayName)
	return err
}

// Staff roles as the host board answers them: an organiser may do what a
// host may, so both are "host".
const (
	StaffRoleHost      = "host"
	StaffRoleModerator = "moderator"
)

// HostBoardQueueMax is how many waiting questions the host board lists.
const HostBoardQueueMax = 50

// WaitingQuestion is one waiting question on the host board: its own text
// and the author's display name, never the author's account.
type WaitingQuestion struct {
	ID          string    `json:"id"`
	Text        string    `json:"text"`
	Name        string    `json:"name"`
	SubmittedAt time.Time `json:"submittedAt"`
}

// HostBoardAnswer is the staff board (the host lane's contract,
// docs/slice4-plan.md section 3): the labels and the public fields from one
// moment, the caller's staff role and the waiting queue.
type HostBoardAnswer struct {
	Labels
	Header      LiveHeader        `json:"header"`
	Role        string            `json:"role"`
	State       string            `json:"state"`
	Submissions string            `json:"submissions"`
	Current     string            `json:"current,omitempty"`
	Mode        string            `json:"mode"`
	StampID     string            `json:"stampID"`
	Queue       []WaitingQuestion `json:"queue"`
	QueueMore   bool              `json:"queueMore,omitempty"`
	AsOf        time.Time         `json:"asOf"`
}

// staffLevelOf answers the caller's staff level on the show: host (an
// organiser counts as host) or moderator; ErrForbidden for anyone else.
func (f *Facade) staffLevelOf(ctx context.Context, show dal4askstage.ShowRef, caller Caller) (staffLevel, error) {
	err := f.authorize(ctx, show, caller, levelHost)
	if err == nil {
		return levelHost, nil
	}
	if !errors.Is(err, ErrForbidden) {
		return 0, err
	}
	if err := f.authorize(ctx, show, caller, levelModerator); err != nil {
		return 0, err
	}
	return levelModerator, nil
}

// HostBoardByCode is the staff board read for the show a code names (roles:
// moderator or above). It writes nothing. One read-only transaction reads S,
// the stamp, O and the waiting queue (questions with status pending, oldest
// first, by the sheet's index status + submittedAt, Appendix A), so the
// labels and the public fields come from one moment (S5); the header's title
// and start are read through the Happenings port outside it, as T6 does. It
// also answers after End, when hiding still works. The state and submissions
// are the stamp's (the public form: "ending" after End), the question on air
// is open's.
func (f *Facade) HostBoardByCode(ctx context.Context, caller Caller, code string) (*HostBoardAnswer, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	show, caller, err := f.resolveFor(ctx, caller, code)
	if err != nil {
		return nil, err
	}
	level, err := f.staffLevelOf(ctx, show, caller)
	if err != nil {
		return nil, err
	}
	answer := &HostBoardAnswer{Role: StaffRoleModerator, Queue: []WaitingQuestion{}}
	if level > levelModerator {
		answer.Role = StaffRoleHost
	}
	s, b, o := new(dbo4askstage.ShowDbo), new(dbo4askstage.StampDbo), new(dbo4askstage.OpenDbo)
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer.AsOf = f.clock()
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewStampKey(s.StampID), b)); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), o)); err != nil {
			return err
		}
		query := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(show))).
			WhereField(dbo4askstage.FieldStatus, dal.Equal, dbo4askstage.QuestionPending).
			OrderBy(dal.AscendingField(dbo4askstage.FieldSubmittedAt)).
			Limit(HostBoardQueueMax + 1).
			SelectIntoRecord(func() record.Record {
				return record.NewRecordWithIncompleteKey(const4askstage.QuestionsCollection, reflect.String, new(dbo4askstage.QuestionDbo))
			})
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
		if err != nil {
			return err
		}
		for _, rec := range records {
			q := rec.Data().(*dbo4askstage.QuestionDbo)
			answer.Queue = append(answer.Queue, WaitingQuestion{ID: fmt.Sprint(rec.Key().ID), Text: q.Text, Name: q.Author.DisplayName, SubmittedAt: q.SubmittedAt})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(answer.Queue) > HostBoardQueueMax {
		answer.Queue, answer.QueueMore = answer.Queue[:HostBoardQueueMax], true
	}
	answer.Labels = labelsOf(o)
	answer.Header.Code = s.Code
	answer.State, answer.Submissions, answer.Current, answer.Mode, answer.StampID = b.State, b.Submissions, dbo4askstage.Value(o.Current), b.Mode, s.StampID
	if f.happenings != nil {
		brief, err := f.happenings.HappeningBrief(ctx, show.SpaceID, show.HappeningID)
		if err != nil {
			return nil, err
		}
		if brief != nil {
			answer.Header.Title, answer.Header.Start = brief.Title, brief.Start
		}
	}
	return answer, nil
}
