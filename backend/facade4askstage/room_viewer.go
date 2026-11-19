package facade4askstage

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
func (f *Facade) speakerOrViewerEntry(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, userID string, s *dbo4askstage.ShowDbo, viewer string) (RoomEntryDecision, error) {
	d, err := f.speakerRoomEntry(ctx, tx, show, userID, s)
	if err != nil || d.Allowed || viewer == "" {
		return d, err
	}
	switch s.State {
	case dbo4askstage.ShowStateCancelled:
		return refuse(RoomRefusedCancelled), nil
	case dbo4askstage.ShowStateEnded:
		return refuse(RoomRefusedEnded), nil
	}
	return RoomEntryDecision{Allowed: true, Kind: RoomKindViewer, ContactID: viewer,
		ValidUntil: f.clock().Add(RoomEntryTTL), MaxDevices: RoomMaxDevices}, nil
}
