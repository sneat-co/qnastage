// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"slices"
)

// RoomMemberAccess combines owning reciprocal membership facts with current
// event roles, read through one supplied session. Member=false means verified
// nonmembership, never a storage/identity failure. Errors forbid all fallbacks.
type RoomMemberAccess struct {
	Member, Contributor, Owner, Admin bool
	ContactID                         string
	Roles                             []string
}

var ErrInvalidRoomMemberAccess = errors.New("amastage: invalid member room authority")

func (a RoomMemberAccess) Validate() error {
	if a.Member {
		if a.ContactID == "" {
			return ErrInvalidRoomMemberAccess
		}
	} else if a.Contributor || a.Owner || a.Admin || len(a.Roles) != 0 {
		return ErrInvalidRoomMemberAccess
	}
	return nil
}

// RoomMemberAccessReader is optional. When configured it replaces ONLY the
// legacy room membership/role reads; it never falls back to those readers.
// Implementations must return detached values and use the supplied session.
type RoomMemberAccessReader interface {
	ReadRoomMemberAccess(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error)
}

func memberRoomKind(a RoomMemberAccess) string {
	switch {
	case slices.Contains(a.Roles, ParticipantRoleHost):
		return RoomKindHost
	case slices.Contains(a.Roles, ParticipantRoleModerator) && a.Contributor:
		return RoomKindModerator
	case a.Owner || a.Admin:
		return RoomKindOrganizer
	case slices.Contains(a.Roles, ParticipantRoleGuest):
		return RoomKindGuest
	default:
		return ""
	}
}
