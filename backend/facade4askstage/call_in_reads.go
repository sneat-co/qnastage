// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// MyCallInAnswer is read-only, private, and never evidence of a granted role.
type MyCallInAnswer struct {
	CallIn *CallInStatus `json:"callIn"`
}

func (f *Facade) eligibleCallIn(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, q *dbo4askstage.QuestionDbo, p *dbo4askstage.PersonDbo, id string) (*CallInStatus, error) {
	status := callInStatus(id, q, p)
	if status == nil {
		return nil, nil
	}
	consent, err := f.callInConsents.Read(ctx, tx, show, q.Author.UserID)
	if err != nil {
		return nil, err
	}
	active, err := callInQuestionActive(ctx, tx, show, q, id)
	if err != nil {
		return nil, err
	}
	canPrompt := status.State == callInRequested || (status.State == "prompted" && f.clock().After(p.CallIn.ExpiresAt))
	status.Eligible = canPrompt && q.CallIn.Outcome == nil && active && p.CallIn.Prompts < 2 && !consent.Removed && !consent.Revoked && consent.Yes && consent.Wording == f.callInWording
	return status, nil
}
func (f *Facade) MyCallInByCode(ctx context.Context, caller Caller, code string) (*MyCallInAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if err := f.callInReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	answer := new(MyCallInAnswer)
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer.CallIn = nil
		if err := callInShow(ctx, tx, show, code); err != nil {
			return err
		}
		p, _, _, err := getPerson(ctx, tx, show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		if p.CallIn == nil {
			return nil
		}
		if !validQuestionID(p.CallIn.QuestionID) {
			return ErrInvalidState
		}
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: p.CallIn.QuestionID})
		if err != nil {
			return err
		}
		if q.Author.UserID != caller.UserID {
			return ErrQuestionNotFound
		}
		answer.CallIn, err = f.eligibleCallIn(ctx, tx, show, q, p, p.CallIn.QuestionID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}

const CallInScanPageSize = 50

// CallInOffer carries only staff-readable question data, never account IDs or consent logs.
type CallInOffer struct {
	CallInStatus
	Text string `json:"text"`
	Name string `json:"name"`
}
type CallInOffersAnswer struct {
	Offers []CallInOffer `json:"offers"`
	Next   string        `json:"next,omitempty"`
}

// CallInQuestionsQuery uses the existing automatic single-field index on
// callIn.state, with document-ID order. Each page reads at most fifty requests.
// The cursor advances across rejected entries too, avoiding starvation.
func CallInQuestionsQuery(show dal4askstage.ShowRef, after string) dal.Query {
	q := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(show))).WhereField("callIn.state", dal.Equal, callInRequested).OrderBy(dal.Ascending(dal.DocumentID())).Limit(CallInScanPageSize)
	if after != "" {
		q = q.StartAfter(dal.Cursor(after))
	}
	return q.SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey(const4askstage.QuestionsCollection, reflect.String, new(dbo4askstage.QuestionDbo))
	})
}

// CallInOffersByCode is the host/organizer projection for this caller workflow.
// It does not change moderator HostBoard access or decide moderator grant rights.
func (f *Facade) CallInOffersByCode(ctx context.Context, caller Caller, code, after string) (*CallInOffersAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if after != "" && !validQuestionID(after) {
		return nil, ErrBadRequest
	}
	if err := f.callInReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	answer := new(CallInOffersAnswer)
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer.Offers = []CallInOffer{}
		answer.Next = ""
		// Recheck the existing role authority for each transaction attempt.
		// That port reads outside this DAL transaction; it is not a transactional
		// role fence. Show, question, person and consent reads below share tx.
		if err := f.authorize(ctx, show, caller, levelHost); err != nil {
			return err
		}
		if err := callInShow(ctx, tx, show, code); err != nil {
			return err
		}
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, CallInQuestionsQuery(show, after), tx)
		if err != nil {
			return err
		}
		if len(records) == CallInScanPageSize {
			answer.Next = fmt.Sprint(records[len(records)-1].Key().ID)
		}
		for _, rec := range records {
			q := rec.Data().(*dbo4askstage.QuestionDbo)
			id := fmt.Sprint(rec.Key().ID)
			if q.CallIn == nil || q.CallIn.State != callInRequested || (q.Status != dbo4askstage.QuestionApproved && q.Status != dbo4askstage.QuestionPresenting) || !callInID.MatchString(q.Author.UserID) {
				continue
			}
			p, _, _, err := getPerson(ctx, tx, show, q.Author.UserID, time.Time{})
			if err != nil {
				return err
			}
			status, err := f.eligibleCallIn(ctx, tx, show, q, p, id)
			if err != nil {
				return err
			}
			if status != nil && status.Eligible {
				answer.Offers = append(answer.Offers, CallInOffer{CallInStatus: *status, Text: q.Text, Name: q.Author.DisplayName})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}
