// Copyright (c) 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

var ErrCallInUnavailable = errors.New("qnastage: call-in consent is not configured")
var callInID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

const callInRequested = "requested"

// CallInConsentState contains only facts needed by the product, not room entry rights.
type CallInConsentState struct {
	Removed, Revoked, Yes bool
	Wording               string
}

// CallInConsents is supplied by the host over Meetingus's existing attendee store.
// Both methods must read through tx. PrepareYes returns the pre-operation facts
// and a writer guaranteed to record Yes with the supplied wording in that same
// transaction. It performs no write until that writer is called.
type CallInConsents interface {
	Read(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (CallInConsentState, error)
	PrepareYes(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, string, string) (CallInConsentState, func(context.Context, dal.ReadwriteTransaction) error, error)
}

// CallInStatus is private to the author or staff. It grants no role or room pass.
type CallInStatus struct {
	QuestionID string `json:"questionID"`
	RequestID  string `json:"requestID"`
	State      string `json:"state"`
	Eligible   bool   `json:"eligible"`
}
type OfferCallInRequest struct{ Code, QuestionID, RequestID, Wording string }

// CallerBroadcastNoticeID identifies the complete caller notice displayed before an offer.
const CallerBroadcastNoticeID = "caller-06df0fd86b447caca54e1205b1e3ea0f47f448910512de2bf218e53d0b3ad99a"

func (f *Facade) callInReady() error {
	if f.callInConsents == nil || f.callInWording != CallerBroadcastNoticeID {
		return ErrCallInUnavailable
	}
	return nil
}
func callInCaller(c Caller) error {
	if err := signedIn(c); err != nil {
		return err
	}
	if !callInID.MatchString(c.UserID) {
		return ErrBadRequest
	}
	return nil
}
func callInStatus(id string, q *dbo4qnastage.QuestionDbo, p *dbo4qnastage.PersonDbo) *CallInStatus {
	if q.CallIn == nil || p.CallIn == nil || p.CallIn.QuestionID != id || q.CallIn.RequestID == "" || len(q.CallIn.RequestID) > MaxRequestIDBytes || q.CallIn.State != callInRequested {
		return nil
	}
	c := p.CallIn
	if c.Prompts < 0 || c.Prompts > 2 {
		return nil
	}
	switch c.State {
	case callInRequested:
	case "prompted", "accepted":
		if c.Prompts == 0 {
			return nil
		}
	default:
		return nil
	}
	if c.Prompts == 0 {
		if c.PromptID != "" || !c.ExpiresAt.IsZero() {
			return nil
		}
	} else if !callInID.MatchString(c.PromptID) || c.ExpiresAt.IsZero() {
		return nil
	}
	if q.CallIn.Outcome != nil {
		switch *q.CallIn.Outcome {
		case "aired", "airedAfterEnd", "declinedConsent", "expired", "removed", "failed":
		default:
			return nil
		}
	}
	return &CallInStatus{QuestionID: id, RequestID: q.CallIn.RequestID, State: c.State}
}

// callInShow checks mutable show identity and End in the caller's transaction.
func callInShow(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, code string) error {
	s := new(dbo4qnastage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return err
	}
	if s.Code != code || s.LevelKind() != dbo4qnastage.LevelVideo || s.State != dbo4qnastage.ShowStateLive {
		return ErrInvalidState
	}
	controls, _, err := getControls(ctx, tx, show)
	if err != nil {
		return err
	}
	if controls.Ended() {
		return ErrShowEnded
	}
	return nil
}

// OfferCallInByCode records an author's request and consent atomically. The host
// still decides whether to grant any caller role. No contact or room is allocated.
func (f *Facade) OfferCallInByCode(ctx context.Context, caller Caller, req OfferCallInRequest) (*CallInStatus, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if !validQuestionID(req.QuestionID) || req.RequestID == "" || len(req.RequestID) > MaxRequestIDBytes || !callInID.MatchString(req.Wording) {
		return nil, ErrBadRequest
	}
	if err := f.callInReady(); err != nil {
		return nil, err
	}
	if req.Wording != f.callInWording {
		return nil, ErrBadRequest
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	var result *CallInStatus
	var adm admission
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := callInShow(ctx, tx, show, req.Code); err != nil {
			return err
		}
		q, qr, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: req.QuestionID})
		if err != nil {
			return err
		}
		if q.Author.UserID != caller.UserID {
			return ErrQuestionNotFound
		}
		p, pr, exists, err := getPerson(ctx, tx, show, caller.UserID, f.clock())
		if err != nil {
			return err
		}
		if !exists {
			return ErrInvalidState
		}
		if q.CallIn != nil || p.CallIn != nil {
			result = callInStatus(req.QuestionID, q, p)
			if result == nil {
				return ErrInvalidState
			}
			// A retry never rewrites consent or resets prompts, even after withdrawal,
			// acceptance or removal. It only reports the already-recorded request.
			result, err = f.eligibleCallIn(ctx, tx, show, q, p, req.QuestionID)
			return err
		}
		if q.Status != dbo4qnastage.QuestionApproved || !callInQuestionNamed(q) {
			return ErrInvalidState
		}
		consent, apply, err := f.callInConsents.PrepareYes(ctx, tx, show, caller.UserID, req.Wording)
		if err != nil {
			return err
		}
		if consent.Removed || consent.Revoked {
			return ErrForbidden
		}
		if apply == nil {
			return ErrCallInUnavailable
		}
		if err := f.admit(&adm, caller.UserID, actionToken(show, "offer-call-in", req.QuestionID, req.RequestID)); err != nil {
			return err
		}
		result = &CallInStatus{QuestionID: req.QuestionID, RequestID: req.RequestID, State: callInRequested, Eligible: true}
		q.CallIn = &dbo4qnastage.QuestionCallIn{State: callInRequested, RequestID: req.RequestID}
		p.CallIn = &dbo4qnastage.PersonCallIn{QuestionID: req.QuestionID, State: callInRequested}
		if err := tx.Update(ctx, qr.Key(), []update.Update{set(q.CallIn, "callIn")}); err != nil {
			return err
		}
		if err := tx.Update(ctx, pr.Key(), []update.Update{set(p.CallIn, "callIn")}); err != nil {
			return err
		}
		return apply(ctx, tx)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// callInQuestionNamed checks the canonical submission/removal invariant:
// questionInput requires a nonblank author name; RemoveOwnQuestion clears it
// even when approved/presenting status is retained. Missing/malformed names
// fail closed. RemovedText itself is legal question text and is not a marker.
func callInQuestionNamed(q *dbo4qnastage.QuestionDbo) bool {
	return strings.TrimSpace(q.Author.DisplayName) != ""
}
