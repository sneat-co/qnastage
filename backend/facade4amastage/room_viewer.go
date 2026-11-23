package facade4amastage

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// viewerContact is the contact of a viewer role holder, else "".
func viewerContact(roles []string, contactID string) string {
	if contactID != "" && slices.Contains(roles, ParticipantRoleViewer) {
		return contactID
	}
	return ""
}

// speakerOrViewerEntry admits an accepted call-in turn as a speaker first
// (the existing admission rules); only otherwise a viewer role holder enters
// as a viewer (L35), while the room is open: scheduled or live.
func (f *Facade) speakerOrViewerEntry(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, userID string, s *dbo4amastage.ShowDbo, viewer string) (RoomEntryDecision, error) {
	d, err := f.speakerRoomEntry(ctx, tx, show, userID, s)
	if err != nil || d.Allowed || viewer == "" {
		return d, err
	}
	switch s.State {
	case dbo4amastage.ShowStateCancelled:
		return refuse(RoomRefusedCancelled), nil
	case dbo4amastage.ShowStateEnded:
		return refuse(RoomRefusedEnded), nil
	}
	return RoomEntryDecision{Allowed: true, Kind: RoomKindViewer, ContactID: viewer,
		ValidUntil: f.clock().Add(RoomEntryTTL), MaxDevices: RoomMaxDevices}, nil
}

// holdsViewer reports whether userID holds the viewer role on the show,
// through whichever role reader is configured; a read error answers false.
func (f *Facade) holdsViewer(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, userID string) bool {
	return f.holdsShowRole(ctx, tx, show, userID, ParticipantRoleViewer)
}

// holdsShowRole is holdsViewer for any audience-side show role (viewer, guest).
func (f *Facade) holdsShowRole(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, userID, role string) bool {
	if f.roomMemberAccess != nil {
		if a, err := f.roomMemberAccess.ReadRoomMemberAccess(ctx, tx, show, userID); err == nil && a.Member {
			return slices.Contains(a.Roles, role)
		}
	}
	if f.callInEntitlements != nil {
		if a, err := f.callInEntitlements.Read(ctx, tx, show, userID); err == nil && slices.Contains(a.Roles, role) {
			return true
		}
	}
	if f.roomMemberAccess == nil && f.roles != nil {
		if roles, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.ShowID, userID); err == nil && slices.Contains(roles, role) {
			return true
		}
	}
	if f.roomStaffAccess != nil {
		if a, err := f.roomStaffAccess.ReadRoomStaffAccess(ctx, tx, show, userID); err == nil && a.Outsider && slices.Contains(a.Roles, role) {
			return true
		}
	}
	return false
}

// legacyViewerContact is a viewer's member contact through the legacy role
// and contact ports, or "" for anyone without the viewer role (a role port that
// answers "no role on this show" counts as none, not as a failure).
func (f *Facade) legacyViewerContact(ctx context.Context, show dal4amastage.ShowRef, userID string) (string, error) {
	roles, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.ShowID, userID)
	if noCallerRole(err) || (err == nil && !slices.Contains(roles, ParticipantRoleViewer)) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return f.contacts.MemberContactID(ctx, show.SpaceID, userID)
}

// noCallerRole reports the call-in port's "this caller holds no role on the
// show" answer (the host maps Calendarius's ErrShowCallerDenied to
// ErrForbidden). Room entry treats it as no role, not as a failure; every
// other read error stays an error.
func noCallerRole(err error) bool {
	return errors.Is(err, ErrForbidden)
}
