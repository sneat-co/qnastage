package facade4askstage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// SubmitQuestionRequest asks T1 to submit a typed question.
type SubmitQuestionRequest struct {
	Show dal4askstage.ShowRef
	// RequestID is drawn at random by the page for each submit; the question
	// ID is a hash of it and the author, so a retried submit finds the same
	// record (Appendix A).
	RequestID   string
	Text        string
	DisplayName string
}

func (r *SubmitQuestionRequest) validate() error {
	if err := validateShow(r.Show); err != nil {
		return err
	}
	if r.RequestID == "" {
		return fmt.Errorf("%w: requestID is required", ErrBadRequest)
	}
	r.Text = strings.TrimSpace(r.Text)
	if r.Text == "" || utf8.RuneCountInString(r.Text) > const4askstage.QuestionTextMaxChars || len(r.Text) > const4askstage.QuestionTextMaxBytes {
		return fmt.Errorf("%w: a question is 1 to %d characters", ErrBadRequest, const4askstage.QuestionTextMaxChars)
	}
	r.DisplayName = strings.TrimSpace(r.DisplayName)
	if r.DisplayName == "" || utf8.RuneCountInString(r.DisplayName) > const4askstage.DisplayNameMaxChars {
		return fmt.Errorf("%w: a display name is 1 to %d characters", ErrBadRequest, const4askstage.DisplayNameMaxChars)
	}
	return nil
}

// QuestionResult is a question with its ID.
type QuestionResult struct {
	ID       string
	Question *dbo4askstage.QuestionDbo
}

// SubmitQuestion is T1: a waiting question. It changes nothing public, so it
// does not bump (Appendix T step table).
func (f *Facade) SubmitQuestion(ctx context.Context, caller Caller, req SubmitQuestionRequest) (*QuestionResult, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	if err := f.limiter.allow(caller.UserID, f.clock()); err != nil {
		return nil, err
	}
	result := &QuestionResult{ID: questionID(caller.UserID, req.RequestID), Question: new(dbo4askstage.QuestionDbo)}
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		qRec := record.NewRecordWithData(dal4askstage.NewQuestionKey(req.Show, result.ID), result.Question)
		retry, err := get(ctx, tx, qRec)
		if err != nil || retry {
			return err
		}
		controls := new(dbo4askstage.ControlsDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewControlsKey(req.Show), controls), ErrShowNotFound); err != nil {
			return err
		}
		if controls.Ended() {
			return ErrShowEnded
		}
		if controls.Submissions != dbo4askstage.SubmissionsOpen {
			return ErrSubmissionsClosed
		}
		now := f.clock()
		person, pRec, err := getPerson(ctx, tx, req.Show, caller.UserID, now)
		if err != nil {
			return err
		}
		if len(person.Pending) >= const4askstage.WaitingQuestionsPerPerson {
			return ErrTooManyWaiting
		}
		*result.Question = dbo4askstage.QuestionDbo{
			Text:        req.Text,
			Author:      dbo4askstage.Author{UserID: caller.UserID, DisplayName: req.DisplayName},
			Status:      dbo4askstage.QuestionPending,
			SubmittedAt: now,
		}
		person.DisplayName = req.DisplayName
		person.Pending[result.ID] = dbo4askstage.PendingText{Text: req.Text, At: now}
		setMine(person, result.ID, dbo4askstage.QuestionPending)
		if err := tx.Insert(ctx, qRec); err != nil {
			return err
		}
		return tx.Set(ctx, pRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// getPerson reads people/{userID}, or starts a new one first seen now.
func getPerson(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, userID string, now time.Time) (*dbo4askstage.PersonDbo, record.Record, error) {
	person := new(dbo4askstage.PersonDbo)
	rec := record.NewRecordWithData(dal4askstage.NewPersonKey(show, userID), person)
	found, err := get(ctx, tx, rec)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		person.FirstSeenAt = now
	}
	if person.Pending == nil {
		person.Pending = map[string]dbo4askstage.PendingText{}
	}
	if person.Mine == nil {
		person.Mine = map[string]string{}
	}
	if person.Votes == nil {
		person.Votes = map[string]bool{}
	}
	return person, rec, nil
}

// setMine records a question's status in the person's own list, bounded at
// 50: when a new entry would pass it, decided entries drop off in question-ID
// order (the map keeps no age; docs/slice1-plan.md item 5).
func setMine(person *dbo4askstage.PersonDbo, questionID, status string) {
	if _, listed := person.Mine[questionID]; !listed && len(person.Mine) >= const4askstage.OwnQuestionsListed {
		ids := make([]string, 0, len(person.Mine))
		for id, s := range person.Mine {
			if s != dbo4askstage.QuestionPending {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids[:len(person.Mine)-const4askstage.OwnQuestionsListed+1] {
			delete(person.Mine, id)
		}
	}
	person.Mine[questionID] = status
}
