package facade4askstage

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Room entry for a video show: AskStage's side of the shared Meetingus room
// (backstage docs/askstage/VIDEO_ROOM_BUILD_PLAN.md, slice 8). RoomEntry is
// a decision only: it stores nothing and imports nothing from Meetingus. The
// host adapts it to the room's entry authority port (wiring, slice 12).
//
// The roles rule (owner, 2026-11-16, "Yes, roles rule"): the room kind
// MIRRORS the role the person's contact holds on the show in Calendarius
// (rolesOfItem), read through the ParticipantRoles port, which the host
// implements over the Calendarius show-role resolver (ShowEntryRoles). The
// room asks again on every step and reconnect, so removing the role blocks
// re-entry. Space owners and admins without a show role enter backstage as
// "organizer" (Q2). D10 still applies: a moderator must be a contributor.
//
// Not reachable yet: a speaker who is not a Space member. The resolver's
// identity rule resolves members only, so a caller's ordinary Space contact
// (owner, Q6) holds no role through it until Calendarius accepts it (with the
// co-host seat's outsider path: askstage PR 42, contactus PR 152, sneat-go
// PR 1399).

// Room kinds: the Calendarius show roles the room mirrors, plus organizer.
const (
	RoomKindHost      = ParticipantRoleHost
	RoomKindModerator = ParticipantRoleModerator
	RoomKindSpeaker   = ParticipantRoleSpeaker
	RoomKindOrganizer = "organizer"
)

// Room entry refusals, as Meetingus names them.
const (
	RoomRefusedNotFound  = "not_found"
	RoomRefusedCancelled = "cancelled"
	RoomRefusedEnded     = "ended"
)

const (
	// RoomEntryTTL is how long an allowing decision holds (the room asks
	// again for every later step and needs at least 60 s).
	RoomEntryTTL = 5 * time.Minute
	// RoomMaxDevices is how many devices one person may connect at once.
	RoomMaxDevices = 1
)

// ErrInvalidRoomDecision: a RoomEntryDecision that is neither a complete
// allowing decision nor a bare known refusal.
var ErrInvalidRoomDecision = errors.New("askstage: invalid room entry decision")

// RoomEntryDecision is AskStage's answer to "may this user enter this show's
// room now". Allowed carries the kind, the person's contact, the validity
// and the device limit; a refusal carries the Reason only.
type RoomEntryDecision struct {
	Allowed    bool
	Reason     string
	Kind       string
	ContactID  string
	ValidUntil time.Time
	MaxDevices int
}

// Validate accepts a complete allowing decision (a known kind, a contact,
// a validity, 1..RoomMaxDevices devices, no reason) or a bare known refusal.
func (d RoomEntryDecision) Validate() error {
	if d.Allowed {
		if !slices.Contains([]string{RoomKindHost, RoomKindModerator, RoomKindSpeaker, RoomKindOrganizer}, d.Kind) || d.ContactID == "" || d.ValidUntil.IsZero() ||
			d.MaxDevices < 1 || d.MaxDevices > RoomMaxDevices || d.Reason != "" {
			return ErrInvalidRoomDecision
		}
		return nil
	}
	if (d.Reason != RoomRefusedNotFound && d.Reason != RoomRefusedCancelled && d.Reason != RoomRefusedEnded) ||
		d.Kind != "" || d.ContactID != "" || !d.ValidUntil.IsZero() || d.MaxDevices != 0 {
		return ErrInvalidRoomDecision
	}
	return nil
}

// SpaceContacts answers the one active contact in the Space bound to the user
// ("" when there is none or more than one), member or not (a caller's contact
// has no Space role: owner, Q6). The host implements it over Contactus.
type SpaceContacts interface {
	ContactID(ctx context.Context, spaceID coretypes.SpaceID, userID string) (string, error)
}

func refuse(reason string) RoomEntryDecision { return RoomEntryDecision{Reason: reason} }

// RoomEntry decides whether userID may enter the video show's room, reading
// the show through tx (the room's transaction). Without the Space roles,
// roles or contacts ports nobody enters (fail closed); a port error is an
// error, never an admission.
func (f *Facade) RoomEntry(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, userID string) (RoomEntryDecision, error) {
	if userID == "" || f.spaceRoles == nil || f.roles == nil || f.contacts == nil {
		return refuse(RoomRefusedNotFound), nil
	}
	s := new(dbo4askstage.ShowDbo)
	exists, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s))
	if err != nil {
		return RoomEntryDecision{}, err
	}
	switch {
	case !exists || s.LevelKind() != dbo4askstage.LevelVideo:
		return refuse(RoomRefusedNotFound), nil
	case s.State == dbo4askstage.ShowStateCancelled:
		return refuse(RoomRefusedCancelled), nil
	case s.State == dbo4askstage.ShowStateEnded:
		return refuse(RoomRefusedEnded), nil
	case s.State != dbo4askstage.ShowStateScheduled && s.State != dbo4askstage.ShowStateLive:
		return refuse(RoomRefusedNotFound), nil
	}
	kind, err := f.roomKind(ctx, show, userID)
	if err != nil || kind == "" {
		return refuse(RoomRefusedNotFound), err
	}
	contactID, err := f.contacts.ContactID(ctx, show.SpaceID, userID)
	if err != nil || contactID == "" {
		return refuse(RoomRefusedNotFound), err
	}
	return RoomEntryDecision{Allowed: true, Kind: kind, ContactID: contactID,
		ValidUntil: f.clock().Add(RoomEntryTTL), MaxDevices: RoomMaxDevices}, nil
}

// roomKind mirrors the person's show role (the roles rule): host; a
// moderator who is a contributor (D10); a speaker; else a Space owner or
// admin enters as organizer (backstage); anyone else is "".
func (f *Facade) roomKind(ctx context.Context, show dal4askstage.ShowRef, userID string) (string, error) {
	spaceRoles, err := f.spaceRoles.SpaceRoles(ctx, userID, show.SpaceID)
	if err != nil {
		return "", err
	}
	roles, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.ShowID, userID)
	if err != nil {
		return "", err
	}
	switch {
	case slices.Contains(roles, ParticipantRoleHost):
		return RoomKindHost, nil
	case slices.Contains(roles, ParticipantRoleModerator) && slices.Contains(spaceRoles, SpaceRoleContributor):
		return RoomKindModerator, nil
	case slices.Contains(roles, ParticipantRoleSpeaker):
		return RoomKindSpeaker, nil
	case slices.Contains(spaceRoles, SpaceRoleOwner) || slices.Contains(spaceRoles, SpaceRoleAdmin):
		return RoomKindOrganizer, nil
	}
	return "", nil
}
