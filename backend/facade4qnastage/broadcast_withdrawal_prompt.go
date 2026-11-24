// Copyright (c) 2026 Sneat Co.
package facade4qnastage

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// BroadcastInvitationRemoval is a separate owning queued-invitation capability.
// Its trusted proof is never interchangeable with a current-turn end proof.
type BroadcastInvitationRemoval interface {
	PrepareInvitationRemoval(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, string, CallInProof) (CallInEndRoles, error)
}

func (f *Facade) prepareWithdrawnPrompt(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, caller Caller, code string, saved BroadcastConsentSnapshot, expected CallInTurnStage) (CallInExpiryWrite, error) {
	var empty CallInExpiryWrite
	if f.broadcastInvitationRemoval == nil {
		return empty, ErrCallInUnavailable
	}
	proof := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4qnastage.ShowRef, uid string) error {
		if actual != tx || ref != show || uid != caller.UserID {
			return ErrForbidden
		}
		consent, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, actual, show, uid)
		if err != nil {
			return err
		}
		if !consent.valid() || !consent.equal(saved) {
			return ErrStale
		}
		s, err := readShow(ctx, actual, show)
		if err != nil {
			return err
		}
		if s.Code != code {
			return ErrShowNotFound
		}
		stage, err := f.callInTurns.Read(ctx, actual, show)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(stage, expected) || stage.Prompt == nil || stage.Prompt.UserID != uid || (stage.Turn != nil && stage.Turn.UserID == uid) {
			return ErrStale
		}
		prompt := stage.Prompt
		p, _, _, err := getPerson(ctx, actual, show, uid, time.Time{})
		if err != nil {
			return err
		}
		if p.CallIn == nil || p.CallIn.State != "prompted" || p.CallIn.PromptID != prompt.PromptID || p.CallIn.QuestionID != prompt.QuestionID || !validQuestionID(prompt.QuestionID) {
			return ErrStale
		}
		q, _, err := getQuestion(ctx, actual, QuestionRequest{Show: show, QuestionID: prompt.QuestionID})
		if err != nil {
			return err
		}
		if q.Author.UserID != uid || callInStatus(prompt.QuestionID, q, p) == nil {
			return ErrInvalidState
		}
		return nil
	}
	if err := proof(ctx, tx, show, caller.UserID); err != nil {
		return empty, err
	}
	roles, err := f.broadcastInvitationRemoval.PrepareInvitationRemoval(ctx, tx, show, caller.UserID, proof)
	if err != nil {
		return empty, err
	}
	if (roles.Write == nil) == !roles.IdentityUnavailable {
		return empty, ErrCallInUnavailable
	}
	next := cloneCallInTurnStage(expected)
	next.Prompt = nil
	next.OnAir = slices.DeleteFunc(next.OnAir, func(uid string) bool { return uid == caller.UserID })
	stage, err := f.callInTurns.Prepare(ctx, tx, show, expected.Rev, caller.UserID, next)
	if err != nil {
		return empty, err
	}
	if stage.Apply == nil || stage.Stage.Rev != expected.Rev+1 || stage.Stage.Prompt != nil || !reflect.DeepEqual(stage.Stage.Turn, expected.Turn) || !reflect.DeepEqual(stage.Stage.OnAir, next.OnAir) {
		return empty, ErrInvalidState
	}
	return CallInExpiryWrite{Stage: stage.Stage, CleanupPending: roles.IdentityUnavailable, Apply: func(ctx context.Context) error {
		if err := stage.Apply(ctx); err != nil {
			return err
		}
		if roles.Write != nil {
			return roles.Write.Apply(ctx)
		}
		return nil
	}}, nil
}
