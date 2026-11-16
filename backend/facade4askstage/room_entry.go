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
// Built here: the staff path (organisers, the show's host, a moderator who
// is a contributor, D10). NOT built, because each waits on something not yet
// approved or landed: the outsider co-host path (askstage PR 42, contactus PR
// 152, sneat-go PR 1399) and the speaker path (owner question Q6 and the
// caller contact, storage screen item 5).

// Room kinds AskStage decides, as Meetingus names them (Calendarius roles).
const (
	RoomKindHost      = "host"
	RoomKindModerator = "moderator"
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
		if (d.Kind != RoomKindHost && d.Kind != RoomKindModerator) || d.ContactID == "" || d.ValidUntil.IsZero() ||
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

// SpaceContacts answers the user's one active member contact in the Space
// ("" when there is none or more than one). The host implements it over
// Contactus.
type SpaceContacts interface {
	MemberContactID(ctx context.Context, spaceID coretypes.SpaceID, userID string) (string, error)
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
	contactID, err := f.contacts.MemberContactID(ctx, show.SpaceID, userID)
	if err != nil || contactID == "" {
		return refuse(RoomRefusedNotFound), err
	}
	return RoomEntryDecision{Allowed: true, Kind: kind, ContactID: contactID,
		ValidUntil: f.clock().Add(RoomEntryTTL), MaxDevices: RoomMaxDevices}, nil
}

// roomKind is the staff rule of authorize (Appendix B) as a room kind: the
// show's host is host; an organiser who is not its host, and a moderator who
// is a contributor (D10), are moderator (backstage); anyone else is "".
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
	case slices.Contains(spaceRoles, SpaceRoleOwner) || slices.Contains(spaceRoles, SpaceRoleAdmin):
		return RoomKindModerator, nil
	case slices.Contains(roles, ParticipantRoleModerator) && slices.Contains(spaceRoles, SpaceRoleContributor):
		return RoomKindModerator, nil
	}
	return "", nil
}
