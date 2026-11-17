// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
)

type TerminalRoomState string

const (
	TerminalNoAllocatedRoom    TerminalRoomState = "no_allocated_room"
	TerminalCleanupPending     TerminalRoomState = "cleanup_pending"
	TerminalCurrentEpochClosed TerminalRoomState = "current_epoch_closed"
)

// TerminalRoomOutcome reports only the current epoch's provider-room lifecycle.
// Closed does not prove stream/disconnection or historical role cleanup. Absent
// means only the owning Room record was absent, not fleet absence. NextDueAt is
// diagnostic, and CleanupPending is only the current invocation's observation.
type TerminalRoomOutcome struct {
	State                                           TerminalRoomState
	Epoch                                           int
	NextDueAt                                       time.Time
	ProviderFailed, AccountMismatch, CleanupPending bool
}

// TerminalShowRoom accepts no caller-selected deadline; the owner must verify
// canonical cancellation and actual reciprocal current-epoch identity.
type TerminalShowRoom interface {
	CloseTerminalRoom(context.Context, dal4askstage.ShowRef) (TerminalRoomOutcome, error)
}

var ErrRoomCleanupPending = errors.New("askstage: current room cleanup remains pending")

func (o TerminalRoomOutcome) Validate() error {
	switch o.State {
	case TerminalNoAllocatedRoom:
		if o.Epoch != 0 || !o.NextDueAt.IsZero() || o.ProviderFailed || o.AccountMismatch || o.CleanupPending {
			return ErrRoomUnavailable
		}
	case TerminalCurrentEpochClosed:
		if o.Epoch < 1 || o.ProviderFailed || o.AccountMismatch || o.CleanupPending {
			return ErrRoomUnavailable
		}
	case TerminalCleanupPending:
		if o.Epoch < 1 {
			return ErrRoomUnavailable
		}
	default:
		return ErrRoomUnavailable
	}
	return nil
}
