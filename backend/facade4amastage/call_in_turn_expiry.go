// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// CallInExpiryWrite is a transaction-bound, write-only cleanup plan. Copies
// share the first Apply result. CleanupPending is an observed identity refusal,
// not a durable retry intent or a statement that media has disconnected.
type CallInExpiryWrite struct {
	Stage          CallInTurnStage
	CleanupPending bool
	Apply          func(context.Context) error
}

// PrepareCallInTurnExpiryInTx is a trusted scheduler port, never an HTTP
// command. The caller owns the transaction and all gate/sweep queue writes.
// Preparation performs reads only; its plan must be discarded on tx retry.
func (f *Facade) PrepareCallInTurnExpiryInTx(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, expected CallInTurnStage, now time.Time) (CallInExpiryWrite, error) {
	var empty CallInExpiryWrite
	if tx == nil || validateShow(show) != nil || expected.Turn == nil || !callInID.MatchString(expected.Turn.UserID) || !callInID.MatchString(expected.Turn.PromptID) || now.IsZero() || expected.Turn.EndsAt.IsZero() || now.Before(expected.Turn.EndsAt) {
		return empty, ErrBadRequest
	}
	if err := f.turnsReady(); err != nil {
		return empty, err
	}
	expected = cloneCallInTurnStage(expected)
	s := new(dbo4amastage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4amastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return empty, err
	}
	uid := expected.Turn.UserID
	r := CallInPromptRequest{Code: s.Code, PromptID: expected.Turn.PromptID, Rev: expected.Rev}
	expired := &expiredTurnReconciliation{rev: expected.Rev, turn: *expected.Turn, prompt: expected.Prompt}
	check := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4amastage.ShowRef, user string) error {
		if actual != tx || ref != show || user != uid {
			return ErrForbidden
		}
		current, _, err := f.endSnapshot(ctx, actual, show, Caller{UserID: uid}, r, false, expired)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, expected) {
			return ErrStale
		}
		return nil
	}
	if err := check(ctx, tx, show, uid); err != nil {
		return empty, err
	}
	return f.prepareCallInEndWrites(ctx, tx, show, expected, uid, string(const4amastage.ExtensionID), check)
}

func cloneCallInTurnStage(st CallInTurnStage) CallInTurnStage {
	st.OnAir = slices.Clone(st.OnAir)
	if st.Prompt != nil {
		p := *st.Prompt
		if p.ExtendedAt != nil {
			at := *p.ExtendedAt
			p.ExtendedAt = &at
		}
		st.Prompt = &p
	}
	if st.Turn != nil {
		t := *st.Turn
		st.Turn = &t
	}
	return st
}

// prepareCallInEndWrites is shared by explicit stop/leave and scheduled expiry.
// One stage plan and one owning Calendar plan are composed after all reads.
func (f *Facade) prepareCallInEndWrites(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, st CallInTurnStage, uid, by string, proof CallInProof) (CallInExpiryWrite, error) {
	var empty CallInExpiryWrite
	roles, err := f.callInEntitlements.PrepareEnd(ctx, tx, show, uid, proof)
	if err != nil {
		return empty, err
	}
	if (roles.Write == nil) == !roles.IdentityUnavailable {
		return empty, ErrCallInUnavailable
	}
	var stageApply func(context.Context) error
	result := cloneCallInTurnStage(st)
	if st.Turn != nil {
		next := cloneCallInTurnStage(st)
		next.Turn = nil
		next.OnAir = slices.DeleteFunc(next.OnAir, func(id string) bool { return id == uid })
		sw, err := f.callInTurns.Prepare(ctx, tx, show, st.Rev, by, next)
		if err != nil {
			return empty, err
		}
		if sw.Apply == nil || sw.Stage.Rev != st.Rev+1 || sw.Stage.Turn != nil || !reflect.DeepEqual(sw.Stage.Prompt, st.Prompt) || !reflect.DeepEqual(sw.Stage.OnAir, next.OnAir) {
			return empty, ErrInvalidState
		}
		result = cloneCallInTurnStage(sw.Stage)
		stageApply = sw.Apply
	}
	var once sync.Once
	var applyErr error
	apply := func(ctx context.Context) error {
		once.Do(func() {
			if stageApply != nil {
				applyErr = stageApply(ctx)
				if applyErr != nil {
					return
				}
			}
			if roles.Write != nil {
				applyErr = roles.Write.Apply(ctx)
			}
		})
		return applyErr
	}
	return CallInExpiryWrite{Stage: result, CleanupPending: roles.IdentityUnavailable, Apply: apply}, nil
}
