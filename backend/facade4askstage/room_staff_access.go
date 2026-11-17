// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// RoomStaffAccess is an owning, same-session outsider event identity. A
// successful explicit Outsider and nonempty contact are required; a default
// result or an empty legacy membership projection never grants this exception.
type RoomStaffAccess struct {
	Outsider  bool
	ContactID string
	Roles     []string
}

// RoomStaffAccessReader is optional and independent of caller lifecycle ports.
// It is consulted only after the legacy staff path finds no kind, never as a
// recovery from legacy error/contact refusal. A read error is authoritative for
// this exception and cannot fall back to a weaker grant.
type RoomStaffAccessReader interface {
	ReadRoomStaffAccess(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error)
}
