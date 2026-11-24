package facade4amastage

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/meetingus/backend/contract4meetingus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// Room entry for a video show: AMAStage's side of the shared Meetingus room
// (backstage docs/amastage/VIDEO_ROOM_BUILD_PLAN.md, slice 8). RoomEntry is
// a decision only: it stores nothing and takes only the line rule from Meetingus. The
// host adapts it to the room's entry authority port (wiring, slice 12).
//
// The roles rule (owner, 2026-11-16, "Yes, roles rule"): the room kind
// MIRRORS the role the person's contact holds on the show in Calendarius
// (rolesOfItem), read through the ParticipantRoles port, which the host
// implements over the Calendarius show-role resolver (ShowEntryRoles). The
// room asks again on every step and reconnect, so removing the role blocks
// re-entry. Space owners and admins without a show role enter backstage as
// "organizer" under the draft Q2 mapping. D10 requires a moderator to be
// a contributor.
//
// Configured RoomMemberAccess replaces legacy room reads with owning same-session
// reciprocal membership and event roles. Legacy staff require an active member
// contact when this optional port is absent. A separate same-transaction
// authority may admit validated event-only outsider hosts and moderators.
// Speaker entry needs
// its own admission path, including the accepted turn and broadcast consent.

// Room kinds: the Calendarius show roles the room mirrors, plus organizer.
const (
	RoomKindHost      = ParticipantRoleHost
	RoomKindModerator = ParticipantRoleModerator
	RoomKindOrganizer = "organizer"
	RoomKindSpeaker   = ParticipantRoleSpeaker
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
var ErrInvalidRoomDecision = errors.New("amastage: invalid room entry decision")

// RoomEntryDecision is AMAStage's answer to "may this user enter this show's
// room now". Allowed carries the kind, the person's contact, the validity
// and the device limit; a refusal carries the Reason only.
type RoomEntryDecision struct {
	Allowed    bool
	Reason     string
	Kind       string
	ContactID  string
	ValidUntil time.Time
	MaxDevices int
	// DefaultCaption is the person's starting caption line (R4b: their
	// display title, else their user ID; a valid line of at most
	// MaxCaptionRunes grapheme clusters), set for an on-air-capable kind
	// (host, guest, speaker) when a UserTitles port is bound. Empty:
	// Meetingus starts from the user ID.
	DefaultCaption string
}

// Validate accepts a complete allowing decision (a known kind, a contact,
// a validity, 1..RoomMaxDevices devices, no reason) or a bare known refusal.
func (d RoomEntryDecision) Validate() error {
	if d.Allowed {
		if !slices.Contains([]string{RoomKindHost, RoomKindModerator, RoomKindOrganizer, RoomKindSpeaker, RoomKindViewer, RoomKindGuest}, d.Kind) || d.ContactID == "" || d.ValidUntil.IsZero() ||
			d.MaxDevices < 1 || d.MaxDevices > RoomMaxDevices || d.Reason != "" || (d.DefaultCaption != "" && !contract4meetingus.ValidLine(d.DefaultCaption, MaxCaptionRunes)) {
			return ErrInvalidRoomDecision
		}
		return nil
	}
	if (d.Reason != RoomRefusedNotFound && d.Reason != RoomRefusedCancelled && d.Reason != RoomRefusedEnded) ||
		d.Kind != "" || d.ContactID != "" || !d.ValidUntil.IsZero() || d.MaxDevices != 0 || d.DefaultCaption != "" {
		return ErrInvalidRoomDecision
	}
	return nil
}

// SpaceContacts answers the one active member contact in the Space bound to
// the user. A missing, ambiguous or inactive membership returns an empty ID.
// The host implements it over Contactus.
type SpaceContacts interface {
	MemberContactID(ctx context.Context, spaceID coretypes.SpaceID, userID string) (string, error)
}

func refuse(reason string) RoomEntryDecision { return RoomEntryDecision{Reason: reason} }

// RoomEntry decides whether userID may enter the video show's room, reading
// the show through tx (the room's transaction). Missing authority fails closed.
// Errors always carry a zero decision.
func (f *Facade) RoomEntry(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, userID string) (RoomEntryDecision, error) {
	d, err := f.roomEntry(ctx, tx, show, userID, false)
	if err == nil && d.Allowed && f.userTitles != nil && slices.Contains(onAirKinds, d.Kind) {
		d.DefaultCaption = f.defaultCaption(ctx, userID)
	}
	return d, err
}

// roomEntry is RoomEntry; ignoreClaim decides as if an unopened demo were
// opened, so EnterRoomByCode can tell a room-role holder (room_not_open)
// from a stranger (not found).
func (f *Facade) roomEntry(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, userID string, ignoreClaim bool) (RoomEntryDecision, error) {
	if err := validateShow(show); err != nil {
		return RoomEntryDecision{}, err
	}
	if userID == "" || ((f.spaceRoles == nil || f.roles == nil || f.contacts == nil) && f.turnsReady() != nil && f.roomStaffAccess == nil && f.roomMemberAccess == nil) {
		return refuse(RoomRefusedNotFound), nil
	}
	s := new(dbo4amastage.ShowDbo)
	exists, err := get(ctx, tx, record.NewRecordWithData(dal4amastage.NewShowKey(show), s))
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if !exists || s.LevelKind() != dbo4amastage.LevelVideo || !f.videoSpace(show.SpaceID) {
		return refuse(RoomRefusedNotFound), nil // the kill switch: no room outside the video Spaces
	}
	switch s.State {
	case dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive, dbo4amastage.ShowStateCancelled, dbo4amastage.ShowStateEnded:
	default:
		return refuse(RoomRefusedNotFound), nil
	}
	if !ignoreClaim && s.IsDemo() && s.DemoClaimID == "" && (s.State == dbo4amastage.ShowStateScheduled || s.State == dbo4amastage.ShowStateLive) {
		// Nobody enters before the room is opened (L40). not_found is the
		// reason Meetingus's entry authority knows for it.
		return refuse(RoomRefusedNotFound), nil
	}
	// A private handoff blocks source admission until all private devices leave.
	person, _, _, err := getPerson(ctx, tx, show, userID, time.Time{})
	if err != nil {
		return RoomEntryDecision{}, err
	}
	if person.FollowUpRoomID != "" {
		return refuse(RoomRefusedNotFound), nil
	}
	var kind, contactID string
	verifiedMember := false
	if f.roomMemberAccess != nil {
		access, readErr := f.roomMemberAccess.ReadRoomMemberAccess(ctx, tx, show, userID)
		if readErr != nil {
			return RoomEntryDecision{}, readErr
		}
		if err := access.Validate(); err != nil {
			return RoomEntryDecision{}, err
		}
		verifiedMember = access.Member
		if verifiedMember {
			kind = memberRoomKind(access)
			contactID = access.ContactID
			if kind == "" {
				return f.speakerOrViewerEntry(ctx, tx, show, userID, s, viewerContact(access.Roles, access.ContactID))
			}
		}
	}
	// A current dedicated speaker is resolved entirely through the supplied
	// transaction. A caller-specific refusal/error must not gate legacy staff.
	var speakerReadErr error
	var viewer string // the contact of a viewer role holder, for the last fallback
	if !verifiedMember && f.turnsReady() == nil && f.callInReady() == nil {
		access, readErr := f.callInEntitlements.Read(ctx, tx, show, userID)
		if noCallerRole(readErr) {
			access, readErr = CallInAccess{}, nil // no role on the show, not a read failure
		}
		speakerReadErr = readErr
		viewer = viewerContact(access.Roles, access.ContactID)
		if readErr == nil && slices.Contains(access.Roles, ParticipantRoleSpeaker) && !access.CanHost && !slices.Contains(access.Roles, ParticipantRoleModerator) && !slices.Contains(access.Roles, ParticipantRoleGuest) {
			// An expired turn still falls back to the viewer seat.
			return f.speakerOrViewerEntry(ctx, tx, show, userID, s, viewer)
		}
	}
	if f.roomMemberAccess == nil && f.spaceRoles != nil && f.roles != nil && f.contacts != nil {
		kind, err = f.roomKind(ctx, show, userID)
		if err != nil {
			return RoomEntryDecision{}, err
		}
		if kind == "" && viewer == "" {
			if viewer, err = f.legacyViewerContact(ctx, show, userID); err != nil {
				return RoomEntryDecision{}, err
			}
		}
	}
	if kind == "" && f.roomStaffAccess != nil {
		access, readErr := f.roomStaffAccess.ReadRoomStaffAccess(ctx, tx, show, userID)
		if readErr != nil {
			return RoomEntryDecision{}, readErr
		}
		if access.Outsider && access.ContactID != "" {
			switch {
			case slices.Contains(access.Roles, ParticipantRoleHost):
				kind = RoomKindHost
			case slices.Contains(access.Roles, ParticipantRoleModerator):
				kind = RoomKindModerator
			case slices.Contains(access.Roles, ParticipantRoleGuest):
				kind = RoomKindGuest // an invited guest (R7.1a): backstage, no producer controls
			}
			if v := viewerContact(access.Roles, access.ContactID); v != "" {
				viewer = v
			}
			contactID = access.ContactID
		}
	}
	if kind == "" {
		if speakerReadErr != nil {
			return RoomEntryDecision{}, speakerReadErr
		}
		return f.speakerOrViewerEntry(ctx, tx, show, userID, s, viewer)
	}
	if contactID == "" {
		contactID, err = f.contacts.MemberContactID(ctx, show.SpaceID, userID)
		if err != nil {
			return RoomEntryDecision{}, err
		}
		if contactID == "" {
			return refuse(RoomRefusedNotFound), nil
		}
	}
	switch s.State {
	case dbo4amastage.ShowStateCancelled:
		return refuse(RoomRefusedCancelled), nil
	case dbo4amastage.ShowStateEnded:
		return refuse(RoomRefusedEnded), nil
	}
	return RoomEntryDecision{Allowed: true, Kind: kind, ContactID: contactID,
		ValidUntil: f.clock().Add(RoomEntryTTL), MaxDevices: RoomMaxDevices}, nil
}

// roomKind mirrors the person's show role (the roles rule): host; a
// moderator who is a contributor (D10). A Space owner or admin without
// either qualifying show role enters backstage as organizer.
func (f *Facade) roomKind(ctx context.Context, show dal4amastage.ShowRef, userID string) (string, error) {
	spaceRoles, err := f.spaceRoles.SpaceRoles(ctx, userID, show.SpaceID)
	if err != nil || len(spaceRoles) == 0 {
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
	case slices.Contains(spaceRoles, SpaceRoleOwner) || slices.Contains(spaceRoles, SpaceRoleAdmin):
		return RoomKindOrganizer, nil
	case slices.Contains(roles, ParticipantRoleGuest):
		return RoomKindGuest, nil
	}
	return "", nil
}
