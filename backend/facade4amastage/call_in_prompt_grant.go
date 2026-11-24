// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"reflect"
	"time"
)

// prepareCallerPrompt prepares both owning records before the first write.
// P's mirror is the caller's final write, so any failure rolls the grant and
// stage back together. Current Calendar host authority is checked inside tx.
func (f *Facade) prepareCallerPrompt(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, rev int, by string, p CallInRoomPrompt) (CallInStage, error) {
	var empty CallInStage
	previous, err := f.callInTurns.Read(ctx, tx, show)
	if err != nil {
		return empty, err
	}
	roles, err := f.callInEntitlements.PrepareCaller(ctx, tx, show, by, p.UserID)
	if err != nil {
		return empty, err
	}
	if roles == nil {
		return empty, ErrCallInUnavailable
	}
	next := previous
	next.Prompt = &p
	before := f.clock()
	sw, err := f.callInTurns.Prepare(ctx, tx, show, rev, by, next)
	if err != nil {
		return empty, err
	}
	actual := sw.Stage.Prompt
	if sw.Apply == nil || sw.Stage.Rev != rev+1 || actual == nil || actual.UserID != p.UserID || actual.QuestionID != p.QuestionID || actual.PromptID != p.PromptID || actual.ExtendedAt != nil || actual.ExpiresAt.Before(before.Add(30*time.Second)) || actual.ExpiresAt.After(f.clock().Add(30*time.Second)) || !reflect.DeepEqual(sw.Stage.OnAir, previous.OnAir) || !reflect.DeepEqual(sw.Stage.Turn, previous.Turn) {
		return empty, ErrInvalidState
	}
	if err = sw.Apply(ctx); err != nil {
		return empty, err
	}
	if err = roles.Apply(ctx); err != nil {
		return empty, err
	}
	return sw.Stage.CallInStage, nil
}
