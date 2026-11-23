// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/strongo/logus"
)

// HostStopCallInByCode and LeaveCallInByCode clear database turn authority.
// They do not assert that a provider session has disconnected.
func (f *Facade) HostStopCallInByCode(ctx context.Context, caller Caller, r CallInPromptRequest) (*CallInTurnAnswer, error) {
	return f.endCallInByCode(ctx, caller, r, true)
}
func (f *Facade) LeaveCallInByCode(ctx context.Context, caller Caller, r CallInPromptRequest) (*CallInTurnAnswer, error) {
	return f.endCallInByCode(ctx, caller, r, false)
}
func (f *Facade) endCallInByCode(ctx context.Context, caller Caller, r CallInPromptRequest, host bool) (*CallInTurnAnswer, error) {
	answer, _, err := f.endCallInStep(ctx, caller, r, host, nil)
	return answer, err
}

// endCallInStep is the stop/leave step; task is nil for a request and the
// retry's intent for a retry. Narrow first (L68, narrow_first.go): with
// RoomNarrowing configured, the caller on the turn is narrowed out of the
// room before the transaction; a failed write answers as before and, with
// NarrowRetry, enqueues a bounded retry at the same revision and prompt.
// retry reports whether a failure may pass (a fault rather than a refusal).
func (f *Facade) endCallInStep(ctx context.Context, caller Caller, r CallInPromptRequest, host bool, task *NarrowRetryTask) (_ *CallInTurnAnswer, retry bool, _ error) {
	if err := callInCaller(caller); err != nil {
		return nil, false, err
	}
	if !validPromptRequest(r) {
		return nil, false, ErrBadRequest
	}
	if err := f.turnsReady(); err != nil {
		return nil, false, err
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return nil, !narrowRefusal(err), err
	}
	if task != nil && show != task.show() {
		return nil, false, errNarrowSettled
	}
	if f.narrowing != nil {
		f.narrowCallInEnd(ctx, show, caller, r, host)
	}
	answer, onTurn, attempted, err := f.endCallInWrite(ctx, show, caller, r, host, nil, task != nil)
	if err != nil {
		if attempted && task == nil && onTurn != "" {
			_ = f.enqueueNarrowRetry(ctx, NarrowRetryTask{SpaceID: show.SpaceID, ShowID: show.ShowID, Code: r.Code, UserID: onTurn, Change: NarrowCallInEnd, Rev: r.Rev, QuestionID: r.QuestionID, PromptID: r.PromptID, By: caller.UserID, Host: host, Attempt: 1})
		}
		return nil, attempted || !narrowRefusal(err), err
	}
	return answer, false, nil
}

// narrowCallInEnd narrows the caller on the turn out of the room before the
// stop/leave transaction, only when that transaction would end a turn: the
// same checks (host, revision, prompt), read-only. Anything else narrows
// nothing and leaves the answer to the transaction.
func (f *Facade) narrowCallInEnd(ctx context.Context, show dal4amastage.ShowRef, caller Caller, r CallInPromptRequest, host bool) {
	var uid string
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		st, _, err := f.endSnapshot(ctx, tx, show, caller, r, host, nil)
		if err != nil {
			return err
		}
		if st.Turn == nil {
			return errNarrowSettled // cleanup only: nobody is on the turn
		}
		uid = st.Turn.UserID
		return nil
	})
	if err != nil {
		logus.Infof(ctx, "amastage narrow-first: call-in end not narrowed: %v", err)
		return
	}
	f.narrow(ctx, show, uid)
}
func (f *Facade) endExpiredCallIn(ctx context.Context, show dal4amastage.ShowRef, code, by string, expected expiredTurnReconciliation) (*CallInTurnAnswer, error) {
	return f.endCallIn(ctx, show, Caller{UserID: by}, CallInPromptRequest{Code: code, PromptID: expected.turn.PromptID, Rev: expected.rev}, false, &expected)
}

// endSnapshot verifies only cleanup authority. Withdrawn consent, a finished
// question or an ended show must not prevent removal of a matching old turn.
// Calendar still checks the actual uniquely bound contact for removal only.
func (f *Facade) endSnapshot(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, caller Caller, r CallInPromptRequest, host bool, expired *expiredTurnReconciliation) (CallInTurnStage, string, error) {
	var empty CallInTurnStage
	s := new(dbo4amastage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4amastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return empty, "", err
	}
	if s.Code != r.Code || s.LevelKind() != dbo4amastage.LevelVideo {
		return empty, "", ErrInvalidState
	}
	if host {
		a, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
		if err != nil {
			return empty, "", err
		}
		if !a.CanHost {
			return empty, "", ErrForbidden
		}
	}
	st, err := f.callInTurns.Read(ctx, tx, show)
	if err != nil {
		return empty, "", err
	}
	if expired != nil {
		if st.Rev != expired.rev || !reflect.DeepEqual(st.Turn, &expired.turn) || !reflect.DeepEqual(st.Prompt, expired.prompt) {
			return empty, "", ErrStale
		}
		if f.clock().Before(expired.turn.EndsAt) {
			return empty, "", ErrInvalidState
		}
	} else if st.Rev != r.Rev || (st.Turn != nil && st.Turn.PromptID != r.PromptID) {
		return empty, "", ErrStale
	}
	uid := caller.UserID
	if st.Turn != nil {
		uid = st.Turn.UserID
		if expired == nil && !host && uid != caller.UserID {
			return empty, "", ErrForbidden
		}
	}
	if st.Turn == nil && host {
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: r.QuestionID})
		if err != nil {
			return empty, "", err
		}
		uid = q.Author.UserID
	}
	if !callInID.MatchString(uid) {
		return empty, "", ErrInvalidState
	}
	p, _, _, err := getPerson(ctx, tx, show, uid, time.Time{})
	if err != nil {
		return empty, "", err
	}
	if p.CallIn == nil || p.CallIn.State != "accepted" || p.CallIn.PromptID != r.PromptID || !validQuestionID(p.CallIn.QuestionID) {
		return empty, "", ErrStale
	}
	if expired == nil && p.CallIn.QuestionID != r.QuestionID {
		return empty, "", ErrStale
	}
	q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: p.CallIn.QuestionID})
	if err != nil {
		return empty, "", err
	}
	if q.Author.UserID != uid || callInStatus(p.CallIn.QuestionID, q, p) == nil {
		return empty, "", ErrInvalidState
	}
	return st, p.CallIn.QuestionID, nil
}
func (f *Facade) endCallIn(ctx context.Context, show dal4amastage.ShowRef, caller Caller, r CallInPromptRequest, host bool, expired *expiredTurnReconciliation) (*CallInTurnAnswer, error) {
	answer, _, _, err := f.endCallInWrite(ctx, show, caller, r, host, expired, false)
	return answer, err
}

// endCallInWrite is endCallIn's transaction. It also answers the user on the
// turn it ended ("" for cleanup only) and whether the write was attempted.
// retried marks a delayed narrow retry (L68): the request it repeats was
// already admitted, so the retry never takes the person's one-a-second slot.
func (f *Facade) endCallInWrite(ctx context.Context, show dal4amastage.ShowRef, caller Caller, r CallInPromptRequest, host bool, expired *expiredTurnReconciliation, retried bool) (_ *CallInTurnAnswer, onTurn string, attempted bool, _ error) {
	var answer *CallInTurnAnswer
	var adm admission
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		answer, onTurn, attempted = nil, "", false
		st, qid, err := f.endSnapshot(ctx, tx, show, caller, r, host, expired)
		if err != nil {
			return err
		}
		if st.Turn != nil {
			onTurn = st.Turn.UserID
		}
		// A cleanup-only retry is bound to the retained accepted P/Q identity.
		// A newer turn (even another caller) must never authorize old cleanup.
		uid := caller.UserID
		if st.Turn != nil {
			uid = st.Turn.UserID
		} else if host {
			q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: qid})
			if err != nil {
				return err
			}
			uid = q.Author.UserID
		}
		proof := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4amastage.ShowRef, user string) error {
			if actual != tx || ref != show || user != uid {
				return ErrForbidden
			}
			current, _, err := f.endSnapshot(ctx, actual, show, caller, r, host, expired)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(current.Turn, st.Turn) || current.Rev != st.Rev {
				return ErrStale
			}
			return nil
		}
		plan, err := f.prepareCallInEndWrites(ctx, tx, show, st, uid, caller.UserID, proof)
		if err != nil {
			return err
		}
		// An automatic expiry reconciliation is part of the original Accept call;
		// its final acceptance owns the rate-limit admission, not a second action.
		// A delayed retry repeats an admitted request: no second admission.
		if expired == nil && !retried && st.Turn != nil {
			if err = f.admit(&adm, caller.UserID, actionToken(show, "end-call-in", qid, r.PromptID)); err != nil {
				return err
			}
		}
		attempted = true
		if err = plan.Apply(ctx); err != nil {
			return err
		}
		answer = turnAnswer(plan.Stage, qid, f.clock())
		answer.RolesCleanupPending = plan.CleanupPending
		return nil
	})
	if err != nil {
		return nil, onTurn, attempted, err
	}
	f.notifyVideoInvalidated(ctx, show)
	return answer, onTurn, attempted, nil
}
