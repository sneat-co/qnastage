package facade4qnastage

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	askConsentV1      = "ask-publication-v1"
	AskConsentVersion = askConsentV1
	askText           = "text"
	askPending        = "pending"
	askApproved       = "approved"
	askRejected       = "rejected"
	askWithdrawn      = "withdrawn"
	askPageSize       = 25
)

var (
	ErrAskPageNotFound  = errors.New("qnastage: Ask page not found")
	ErrAskHandleTaken   = errors.New("qnastage: Ask page handle unavailable")
	askRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
)

type AskSubmission struct {
	Handle         string `json:"handle"`
	RequestID      string `json:"requestId"`
	Text           string `json:"text"`
	ConsentVersion string `json:"consentVersion"`
}

type AskQuestionCommand struct {
	Handle     string `json:"handle"`
	QuestionID string `json:"questionId"`
	Action     string `json:"action"`
}

type AskQuestionView struct {
	ID   string    `json:"id"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

type AskQuestionsPage struct {
	Handle         string            `json:"handle"`
	ConsentVersion string            `json:"consentVersion,omitempty"`
	Questions      []AskQuestionView `json:"questions"`
	Next           string            `json:"next,omitempty"`
}

func askQuestionRecord(spaceID coretypes.SpaceID, id string, q *dbo4qnastage.AskQuestion) record.Record {
	return record.NewRecordWithData(dal4qnastage.NewAskQuestionKey(spaceID, id), q)
}

func (f *Facade) SubmitAskQuestion(ctx context.Context, caller Caller, req AskSubmission) (string, error) {
	if !caller.FullSignIn || caller.UserID == "" {
		return "", ErrUnauthenticated
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.ConsentVersion != AskConsentVersion || !askRequestIDPattern.MatchString(req.RequestID) ||
		req.Text == "" || !utf8.ValidString(req.Text) || len(req.Text) > const4qnastage.QuestionTextMaxBytes ||
		utf8.RuneCountInString(req.Text) > const4qnastage.QuestionTextMaxChars {
		return "", ErrBadRequest
	}
	if err := f.admit(new(admission), caller.UserID, "ask-submit/"+req.Handle+"/"+req.RequestID); err != nil {
		return "", err
	}
	id := questionID(caller.UserID, req.Handle+"/"+req.RequestID)
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, req.Handle, true)
		if err != nil {
			return err
		}
		q := new(dbo4qnastage.AskQuestion)
		rec := askQuestionRecord(spaceID, id, q)
		exists, err := get(ctx, tx, rec)
		if err != nil {
			return err
		}
		if exists {
			if q.AuthorUserID != caller.UserID || q.Kind != askText || q.Text != req.Text ||
				q.ConsentVersion != req.ConsentVersion || q.State == askWithdrawn {
				return ErrInvalidState
			}
			return nil
		}
		now := f.clock().UTC()
		*q = dbo4qnastage.AskQuestion{
			AuthorUserID: caller.UserID, Kind: askText, Text: req.Text, State: askPending,
			CreatedAt: now, ConsentVersion: req.ConsentVersion, ConsentedAt: now,
		}
		return tx.Insert(ctx, rec)
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func (f *Facade) UpdateAskQuestion(ctx context.Context, caller Caller, req AskQuestionCommand) error {
	if !caller.FullSignIn || caller.UserID == "" {
		return ErrUnauthenticated
	}
	if !validQuestionID(req.QuestionID) || (req.Action != "approve" && req.Action != "reject" && req.Action != "withdraw") {
		return ErrBadRequest
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		// Withdrawal remains available when the Space is inactive.
		spaceID, err := f.resolveAskPage(ctx, tx, req.Handle, req.Action == "approve")
		if err != nil {
			return err
		}
		if req.Action != "withdraw" {
			if err := askPageManager(ctx, tx, spaceID, caller.UserID); err != nil {
				return err
			}
		}
		q := new(dbo4qnastage.AskQuestion)
		rec := askQuestionRecord(spaceID, req.QuestionID, q)
		if err := mustGet(ctx, tx, rec, ErrQuestionNotFound); err != nil {
			return err
		}
		if req.Action == "withdraw" && q.AuthorUserID != caller.UserID {
			return ErrQuestionNotFound
		}
		changed, err := changeAskQuestion(q, req.Action, f.clock().UTC())
		if err != nil || !changed {
			return err
		}
		switch req.Action {
		case "approve":
			return write(ctx, tx, rec.Key(), set(q.State, "state"), set(q.ApprovedAt, "approvedAt"))
		case "withdraw":
			return write(ctx, tx, rec.Key(), set(q.State, "state"), set(q.Text, "text"), set(q.MediaRef, "mediaRef"))
		default:
			return write(ctx, tx, rec.Key(), set(q.State, "state"))
		}
	})
}

func changeAskQuestion(q *dbo4qnastage.AskQuestion, action string, now time.Time) (bool, error) {
	switch action {
	case "approve":
		if q.State == askApproved {
			return false, nil
		}
		if q.State != askPending || !hasAskConsent(q) || now.Before(q.ConsentedAt) {
			return false, ErrInvalidState
		}
		q.State, q.ApprovedAt = askApproved, now
	case "reject":
		if q.State == askRejected {
			return false, nil
		}
		if q.State != askPending && q.State != askApproved {
			return false, ErrInvalidState
		}
		q.State = askRejected
	case "withdraw":
		if q.State == askWithdrawn {
			return false, nil
		}
		q.State, q.Text, q.MediaRef = askWithdrawn, "", ""
	}
	return true, nil
}

func hasAskConsent(q *dbo4qnastage.AskQuestion) bool {
	// Keep versions that authorize this publication readable when submission
	// moves to a new notice. New submissions still accept only AskConsentVersion.
	switch q.ConsentVersion {
	case askConsentV1:
		return q.Kind == askText && !q.CreatedAt.IsZero() && !q.ConsentedAt.Before(q.CreatedAt)
	default:
		return false
	}
}

func (f *Facade) ReadAskPage(ctx context.Context, handle, after string) (AskQuestionsPage, error) {
	return f.readAskQuestions(ctx, handle, after, "", askApproved)
}

func (f *Facade) ReadAskModeration(ctx context.Context, caller Caller, handle, after, state string) (AskQuestionsPage, error) {
	if !caller.FullSignIn || caller.UserID == "" {
		return AskQuestionsPage{}, ErrUnauthenticated
	}
	if state != askPending && state != askApproved {
		return AskQuestionsPage{}, ErrBadRequest
	}
	return f.readAskQuestions(ctx, handle, after, caller.UserID, state)
}

func (f *Facade) readAskQuestions(ctx context.Context, handle, after, manager, state string) (AskQuestionsPage, error) {
	if after != "" && !validQuestionID(after) {
		return AskQuestionsPage{}, ErrBadRequest
	}
	var page AskQuestionsPage
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		spaceID, err := f.resolveAskPage(ctx, tx, handle, manager == "")
		if err != nil {
			return err
		}
		if manager != "" {
			if err := askPageManager(ctx, tx, spaceID, manager); err != nil {
				return err
			}
		}
		page = AskQuestionsPage{Handle: handle, Questions: []AskQuestionView{}}
		if manager == "" {
			page.ConsentVersion = AskConsentVersion
		}
		query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewAskQuestionsRef(spaceID))).
			WhereField("state", dal.Equal, state).
			OrderBy(dal.Ascending(dal.DocumentID())).Limit(askPageSize + 1)
		if after != "" {
			query = query.StartAfter(dal.Cursor(after))
		}
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query.SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.AskQuestionsCollection, reflect.String, new(dbo4qnastage.AskQuestion))
		}), tx)
		if err != nil {
			return err
		}
		for _, rec := range records {
			q, id := rec.Data().(*dbo4qnastage.AskQuestion), rec.Key().ID.(string)
			if !validQuestionID(id) || q.State != state {
				return ErrInvalidState
			}
			if len(page.Questions) == askPageSize {
				page.Next = page.Questions[len(page.Questions)-1].ID
				break
			}
			at := q.CreatedAt
			if manager == "" {
				if !hasAskConsent(q) || q.ApprovedAt.Before(q.ConsentedAt) {
					return ErrInvalidState
				}
				at = q.ApprovedAt
			}
			page.Questions = append(page.Questions, AskQuestionView{ID: id, Text: q.Text, At: at})
		}
		return nil
	})
	if err != nil {
		return AskQuestionsPage{}, err
	}
	return page, nil
}
