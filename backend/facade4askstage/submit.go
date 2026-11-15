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
	"github.com/dal-go/record/update"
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
	var err error
	r.Text, r.DisplayName, err = questionInput(r.Text, r.DisplayName)
	return err
}

// questionInput trims and checks a typed question's text and display name
// (Appendix A, Limits): 1 to 300 characters and at most 1,200 bytes of text,
// a name of 1 to 40 characters.
func questionInput(text, name string) (string, string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > const4askstage.QuestionTextMaxChars || len(text) > const4askstage.QuestionTextMaxBytes {
		return "", "", fmt.Errorf("%w: a question is 1 to %d characters", ErrBadRequest, const4askstage.QuestionTextMaxChars)
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > const4askstage.DisplayNameMaxChars {
		return "", "", fmt.Errorf("%w: a display name is 1 to %d characters", ErrBadRequest, const4askstage.DisplayNameMaxChars)
	}
	return text, name, nil
}

// QuestionResult is a question with its ID.
type QuestionResult struct {
	ID       string
	Question *dbo4askstage.QuestionDbo
}

// SubmitQuestion is T1: a waiting question. It changes nothing public, so it
// does not bump (Appendix T step table). The transaction first reads Q(q);
// a retry finds it and returns it before any check, the one-a-second limit
// included.
func (f *Facade) SubmitQuestion(ctx context.Context, caller Caller, req SubmitQuestionRequest) (*QuestionResult, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	result := &QuestionResult{ID: questionID(caller.UserID, req.RequestID), Question: new(dbo4askstage.QuestionDbo)}
	var adm admission // the limit admits this call once, not each attempt
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		qRec := record.NewRecordWithData(dal4askstage.NewQuestionKey(req.Show, result.ID), result.Question)
		retry, err := get(ctx, tx, qRec)
		if err != nil || retry {
			return err
		}
		if err := f.admit(&adm, caller.UserID, actionToken(req.Show, "submit", result.ID)); err != nil {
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
		person, pRec, found, err := getPerson(ctx, tx, req.Show, caller.UserID, now)
		if err != nil {
			return err
		}
		if waiting(person) >= const4askstage.WaitingQuestionsPerPerson {
			return ErrTooManyWaiting
		}
		*result.Question = dbo4askstage.QuestionDbo{
			Text:        req.Text,
			Author:      dbo4askstage.Author{UserID: caller.UserID, DisplayName: req.DisplayName},
			Status:      dbo4askstage.QuestionPending,
			SubmittedAt: now,
		}
		pending := dbo4askstage.PendingText{Text: req.Text, At: now}
		person.DisplayName = req.DisplayName
		person.Pending[result.ID] = pending
		pUpdates := append([]update.Update{
			set(req.DisplayName, dbo4askstage.FieldDisplayName),
			set(pending, dbo4askstage.FieldPending, result.ID),
		}, setMine(person, result.ID, dbo4askstage.QuestionPending)...)
		if err := tx.Insert(ctx, qRec); err != nil {
			return err
		}
		if !found {
			return tx.Set(ctx, pRec)
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// waiting counts the person's questions that still hold a waiting place: a
// waiting text whose own-list status is still pending. A question approved,
// rejected or withdrawn (mine.q withdrawn, or rejected when withdrawn before
// that value existed) no longer holds a place, even when an older record
// still keeps its waiting text.
func waiting(person *dbo4askstage.PersonDbo) int {
	n := 0
	for id := range person.Pending {
		if person.Mine[id] == dbo4askstage.QuestionPending {
			n++
		}
	}
	return n
}

// getPerson reads people/{userID}, or starts a new one first seen now. It
// reports whether the record exists.
func getPerson(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, userID string, now time.Time) (*dbo4askstage.PersonDbo, record.Record, bool, error) {
	person := new(dbo4askstage.PersonDbo)
	rec := record.NewRecordWithData(dal4askstage.NewPersonKey(show, userID), person)
	found, err := get(ctx, tx, rec)
	if err != nil {
		return nil, nil, false, err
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
	return person, rec, found, nil
}

// getAuthor reads the author's person record, which T1 creates with the
// question; a missing one is an error, not a new record.
func getAuthor(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, userID string) (*dbo4askstage.PersonDbo, record.Record, error) {
	person, rec, found, err := getPerson(ctx, tx, show, userID, time.Time{})
	if err == nil && !found {
		err = errAuthorMissing
	}
	return person, rec, err
}

// setMine records a question's status in the person's own list, bounded at
// 50, and returns the field updates that do the same. When a new entry would
// pass 50, decided entries drop off in question-ID order: the list keeps no
// time, so "older" cannot be told without reading the questions (an open
// question for the owner, docs/slice1-plan.md). A dropped entry's kept
// waiting text (a removed waiting question) drops with it.
func setMine(person *dbo4askstage.PersonDbo, questionID, status string) []update.Update {
	var updates []update.Update
	if _, listed := person.Mine[questionID]; !listed && len(person.Mine) >= const4askstage.OwnQuestionsListed {
		ids := make([]string, 0, len(person.Mine))
		for id, s := range person.Mine {
			if s != dbo4askstage.QuestionPending {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids[:min(len(ids), len(person.Mine)-const4askstage.OwnQuestionsListed+1)] {
			delete(person.Mine, id)
			updates = append(updates, update.DeleteByFieldPath(dbo4askstage.FieldMine, id))
			if _, kept := person.Pending[id]; kept {
				delete(person.Pending, id)
				updates = append(updates, update.DeleteByFieldPath(dbo4askstage.FieldPending, id))
			}
		}
	}
	person.Mine[questionID] = status
	return append(updates, set(status, dbo4askstage.FieldMine, questionID))
}
