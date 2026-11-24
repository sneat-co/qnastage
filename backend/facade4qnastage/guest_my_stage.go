// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
)

// MyGuestStageAnswer is GET my_guest_stage: whether the calling guest is on
// the show's stage now (backstage#805 N7). The guest's page polls it, so when
// the host takes the guest off stage their own camera and microphone go off
// and the page says so. It carries nothing about anyone else.
type MyGuestStageAnswer struct {
	OnStage bool `json:"onStage"`
}

// MyGuestStageByCode answers whether the caller, a current guest of the show,
// is on its stage. A caller without the show's guest role (never invited, or
// removed by the host) is ErrForbidden. Before the room exists nobody is on
// stage. It reads only; viewers are protected server-side either way (the
// host's take-off narrows the guest first, L68).
func (f *Facade) MyGuestStageByCode(ctx context.Context, caller Caller, code string) (*MyGuestStageAnswer, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if !validCode(code) || !callInID.MatchString(caller.UserID) {
		return nil, ErrBadRequest
	}
	if f.callInTurns == nil || f.callInEntitlements == nil {
		return nil, ErrCallInUnavailable
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var answer MyGuestStageAnswer
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		access, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
		if err != nil {
			return err
		}
		if !slices.Contains(access.Roles, ParticipantRoleGuest) {
			return ErrForbidden
		}
		st, err := f.readStage(ctx, tx, show)
		if err != nil {
			return err
		}
		answer.OnStage = slices.Contains(st.OnAir, caller.UserID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &answer, nil
}
