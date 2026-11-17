// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if !validPromptRequest(r) {
		return nil, ErrBadRequest
	}
	if err := f.turnsReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return nil, err
	}
	return f.endCallIn(ctx, show, caller, r, host, nil)
}
func (f *Facade) endExpiredCallIn(ctx context.Context, show dal4askstage.ShowRef, code, by string, expected expiredTurnReconciliation) (*CallInTurnAnswer, error) {
	return f.endCallIn(ctx, show, Caller{UserID: by}, CallInPromptRequest{Code: code, PromptID: expected.turn.PromptID, Rev: expected.rev}, false, &expected)
}

// endSnapshot verifies only cleanup authority. Withdrawn consent, a finished
// question or an ended show must not prevent removal of a matching old turn.
// Calendar still checks the actual uniquely bound contact for removal only.
func (f *Facade) endSnapshot(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, caller Caller, r CallInPromptRequest, host bool, expired *expiredTurnReconciliation) (CallInTurnStage, string, error) {
	var empty CallInTurnStage
	s := new(dbo4askstage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return empty, "", err
	}
	if s.Code != r.Code || s.LevelKind() != dbo4askstage.LevelVideo {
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
func (f *Facade) endCallIn(ctx context.Context, show dal4askstage.ShowRef, caller Caller, r CallInPromptRequest, host bool, expired *expiredTurnReconciliation) (*CallInTurnAnswer, error) {
	var answer *CallInTurnAnswer
	var adm admission
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		answer = nil
		st, qid, err := f.endSnapshot(ctx, tx, show, caller, r, host, expired)
		if err != nil {
			return err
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
		proof := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4askstage.ShowRef, user string) error {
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
		roles, err := f.callInEntitlements.PrepareEnd(ctx, tx, show, uid, proof)
		if err != nil {
			return err
		}
		if (roles.Write == nil) == !roles.IdentityUnavailable {
			return ErrCallInUnavailable
		}
		if st.Turn == nil {
			if roles.Write != nil {
				if err = roles.Write.Apply(ctx); err != nil {
					return err
				}
			}
			answer = turnAnswer(st, qid, f.clock())
			answer.RolesCleanupPending = roles.IdentityUnavailable
			return nil
		}
		next := st
		next.Turn = nil
		next.OnAir = slices.DeleteFunc(slices.Clone(st.OnAir), func(id string) bool { return id == uid })
		sw, err := f.callInTurns.Prepare(ctx, tx, show, st.Rev, caller.UserID, next)
		if err != nil {
			return err
		}
		if sw.Apply == nil || sw.Stage.Rev != st.Rev+1 || sw.Stage.Turn != nil || !reflect.DeepEqual(sw.Stage.Prompt, st.Prompt) || !reflect.DeepEqual(sw.Stage.OnAir, next.OnAir) {
			return ErrInvalidState
		}
		// An automatic expiry reconciliation is part of the original Accept call;
		// its final acceptance owns the rate-limit admission, not a second action.
		if expired == nil {
			if err = f.admit(&adm, caller.UserID, actionToken(show, "end-call-in", qid, r.PromptID)); err != nil {
				return err
			}
		}
		if err = sw.Apply(ctx); err != nil {
			return err
		}
		if roles.Write != nil {
			if err = roles.Write.Apply(ctx); err != nil {
				return err
			}
		}
		answer = turnAnswer(sw.Stage, qid, f.clock())
		answer.RolesCleanupPending = roles.IdentityUnavailable
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}
