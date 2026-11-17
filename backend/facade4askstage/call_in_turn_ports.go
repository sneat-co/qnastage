// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// CallInRoomTurn is internal stage data, never a public account identifier.
type CallInRoomTurn struct {
	UserID, PromptID string
	EndsAt           time.Time
}

type CallInTurnStage struct {
	CallInStage
	By    string
	At    time.Time
	OnAir []string
	Turn  *CallInRoomTurn
}

// CallInStageWrite is a detached result and a write-only, transaction-bound
// apply operation. One stage plan per transaction attempt; never reuse a plan
// across retries. The host binds this to the owning Meetingus prepared API.
type CallInStageWrite struct {
	Stage CallInTurnStage
	Apply func(context.Context) error
}

type CallInTurns interface {
	Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (CallInTurnStage, error)
	Prepare(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, int, string, CallInTurnStage) (CallInStageWrite, error)
}

// CallInAccess is current owning Calendar/contact authority, read through tx.
// It grants no membership. ContactID and roles remain internal to adapters.
type CallInAccess struct {
	ContactID string
	Roles     []string
	CanHost   bool
}

// CallInProof is a trusted product operation, never an HTTP boolean. The owning
// Calendar adapter invokes it with the exact supplied transaction/ref/user
// during preparation, before any writes. Each attempt constructs a new proof.
type CallInProof func(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string) error

type CallInRoleWrite interface{ Apply(context.Context) error }

// CallInEndRoles distinguishes an owning identity fact from every read/proof
// error. IdentityUnavailable is valid only after the supplied proof succeeds.
// Exactly one of Write and IdentityUnavailable must be present on success.
type CallInEndRoles struct {
	Write               CallInRoleWrite
	IdentityUnavailable bool
}

type CallInEntitlements interface {
	Read(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (CallInAccess, error)
	PrepareCaller(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, string) (CallInRoleWrite, error)
	PrepareAccept(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, CallInProof) (CallInRoleWrite, error)
	PrepareEnd(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, CallInProof) (CallInEndRoles, error)
}
