package facade4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"slices"
	"time"
)

// The host binds this to a dedicated private Meetingus subject. Both operations
// recheck product authority and physical provider exclusion outside DAL retries.
type FollowUpMedia interface {
	FollowUpDeparture
	EnterFollowUp(ctx context.Context, show dal4qnastage.ShowRef, roomID, userID, requestID string, placementVersion int) (RoomPass, error)
}

// FollowUpDeparture confirms physical absence across all devices for this exact visit.
type FollowUpDeparture interface {
	LeaveFollowUp(ctx context.Context, show dal4qnastage.ShowRef, roomID, userID string, placementVersion int) error
}

// FollowUpSchedule binds an occurrence to one private room. An abandoned room
// inherits the show's existing maximum unattended lifetime.
func (f *Facade) FollowUpSchedule(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, roomID string) (RoomSchedule, error) {
	if validateShow(show) != nil || !followUpID.MatchString(roomID) || tx == nil {
		return RoomSchedule{}, ErrBadRequest
	}
	room, _, ok, err := readFollowUp(ctx, tx, show, roomID)
	if err != nil {
		return RoomSchedule{}, err
	}
	if !ok {
		return RoomSchedule{}, ErrShowNotFound
	}
	if room.OpenedAt.IsZero() {
		return RoomSchedule{}, ErrInvalidState
	}
	return RoomSchedule{OccurrenceRevision: roomID, OpensAt: room.OpenedAt, StartsAt: room.OpenedAt, EndsAt: followUpDeadline(room), Cancelled: !room.Open}, nil
}

func followUpDeadline(r *dbo4qnastage.FollowUpRoom) time.Time {
	return r.OpenedAt.Add(const4qnastage.LiveSweepAfterHours * time.Hour)
}

func (f *Facade) FollowUpFence(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, roomID, userID string) (time.Time, time.Time, int, error) {
	var zero time.Time
	if validateShow(show) != nil || !followUpID.MatchString(roomID) || !callInID.MatchString(userID) || tx == nil {
		return zero, zero, 0, ErrBadRequest
	}
	p, _, _, err := getPerson(ctx, tx, show, userID, zero)
	if err != nil {
		return zero, zero, 0, err
	}
	if p.FollowUpRoomID != roomID {
		return zero, zero, 0, ErrForbidden
	}
	room, _, ok, err := readFollowUp(ctx, tx, show, roomID)
	if err != nil {
		return zero, zero, 0, err
	}
	m, member := room.Members[userID]
	if !ok || !member || m.SourceBlockedSince.IsZero() {
		return zero, zero, 0, ErrForbidden
	}
	return m.SourceBlockedSince, m.PrivateBlockedSince, p.FollowUpRevision, nil
}

func (f *Facade) FollowUpAccess(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, roomID, userID string) (RoomEntryDecision, error) {
	reject := refuse(RoomRefusedNotFound)
	if validateShow(show) != nil || !followUpID.MatchString(roomID) || !callInID.MatchString(userID) || tx == nil {
		return reject, ErrBadRequest
	}
	p, _, _, err := getPerson(ctx, tx, show, userID, time.Time{})
	if err != nil {
		return reject, err
	}
	if f.followUpMedia == nil || p.FollowUpRoomID != roomID || !f.videoSpace(show.SpaceID) {
		return reject, nil
	}
	room, _, found, err := readFollowUp(ctx, tx, show, roomID)
	if err != nil {
		return reject, err
	}
	m, member := room.Members[userID]
	deadline := followUpDeadline(room)
	if !found || !room.Open || !member || m.SourceBlockedSince.IsZero() || !m.PrivateBlockedSince.IsZero() || !f.clock().Before(deadline) {
		return reject, nil
	}
	a, err := f.followUpRoles(ctx, tx, show, userID)
	if err != nil {
		return reject, err
	}
	if m.Staff && !a.followUpper {
		return reject, nil
	}
	contact := a.contactID
	if contact == "" {
		if f.callInEntitlements == nil {
			return reject, ErrCalendarUnavailable
		}
		identity, err := f.callInEntitlements.Read(ctx, tx, show, userID)
		if err != nil {
			return reject, err
		}
		contact = identity.ContactID
	}
	if contact == "" {
		return reject, nil
	}
	kind := RoomKindSpeaker
	if m.Staff {
		kind = RoomKindOrganizer
	}
	until := f.clock().Add(RoomEntryTTL)
	if until.After(deadline) {
		until = deadline
	}
	return RoomEntryDecision{Allowed: true, Kind: kind, ContactID: contact, ValidUntil: until, MaxDevices: RoomMaxDevices}, nil
}

type FollowUpEnterRequest struct {
	PlacementVersion *int   `json:"placementVersion"`
	Code             string `json:"code"`
	RoomID           string `json:"roomID"`
	DeviceID         string `json:"deviceID"`
}

func (f *Facade) EnterFollowUpByCode(ctx context.Context, c Caller, r FollowUpEnterRequest) (RoomPass, error) {
	var zero RoomPass
	if err := callInCaller(c); err != nil {
		return zero, err
	}
	if r.PlacementVersion == nil || *r.PlacementVersion < 0 || !validCode(r.Code) || !followUpID.MatchString(r.RoomID) || !roomEnterRequestIDPattern.MatchString(r.DeviceID) {
		return zero, ErrBadRequest
	}
	if f.followUpMedia == nil || f.callInTurns == nil {
		return zero, ErrRoomUnavailable
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return zero, err
	}
	if !f.videoSpace(show.SpaceID) {
		return zero, ErrVideoNotAvailable // kill switch: no follow-up room outside the video Spaces
	}
	var committedVersion int
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := followUpShow(ctx, tx, show, r.Code)
		if err != nil {
			return err
		}
		if s.State != dbo4qnastage.ShowStateLive && s.State != dbo4qnastage.ShowStateEnded {
			return ErrInvalidState
		}
		p, pr, _, err := getPerson(ctx, tx, show, c.UserID, f.clock())
		if err != nil {
			return err
		}
		if p.FollowUpRevision != *r.PlacementVersion {
			// A lost reply to the claim can be retried only for that same active claim.
			if p.FollowUpRoomID != r.RoomID || p.FollowUpRevision-1 != *r.PlacementVersion {
				return ErrStale
			}
			room, _, found, err := readFollowUp(ctx, tx, show, r.RoomID)
			if err != nil {
				return err
			}
			if !found || room.Members[c.UserID].EntryRequest != r.DeviceID {
				return ErrStale
			}
		}
		if p.FollowUpRoomID == r.RoomID {
			committedVersion = p.FollowUpRevision
			decision, err := f.FollowUpAccess(ctx, tx, show, r.RoomID, c.UserID)
			if err != nil {
				return err
			}
			if !decision.Allowed {
				return ErrForbidden
			}
			return nil
		}
		a, err := f.followUpRoles(ctx, tx, show, c.UserID)
		if err != nil {
			return err
		}
		if !a.followUpper {
			return ErrForbidden
		}
		if !f.allowsNewFollowUpPlacement(show) {
			return ErrRoomUnavailable
		}
		if p.FollowUpRoomID != "" {
			return ErrInvalidState
		}
		st, err := f.callInTurns.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		if slices.Contains(st.OnAir, c.UserID) {
			return ErrInvalidState
		}
		room, rec, ok, err := readFollowUp(ctx, tx, show, r.RoomID)
		if err != nil {
			return err
		}
		if !ok || !room.Open || !f.clock().Before(followUpDeadline(room)) {
			return ErrInvalidState
		}
		if room.Members == nil {
			return ErrInvalidState
		}
		if _, exists := room.Members[c.UserID]; !exists && len(room.Members)+len(room.Transfers) >= maxFollowUpEntries {
			return ErrInvalidState
		}
		room.Members[c.UserID] = dbo4qnastage.FollowUpMember{Staff: true, EntryRequest: r.DeviceID, SourceBlockedSince: f.clock().UTC()}
		p.FollowUpRoomID = r.RoomID
		p.FollowUpRevision++
		committedVersion = p.FollowUpRevision
		if err = tx.Set(ctx, pr); err != nil {
			return err
		}
		return tx.Set(ctx, rec)
	})
	if err != nil {
		return zero, err
	}
	pass, err := f.followUpMedia.EnterFollowUp(ctx, show, r.RoomID, c.UserID, r.DeviceID, committedVersion)
	if err != nil {
		return zero, err
	}
	if pass.Validate() != nil {
		return zero, ErrRoomUnavailable
	}
	return pass, nil
}

type FollowUpLeaveRequest struct {
	PlacementVersion *int   `json:"placementVersion"`
	Code             string `json:"code"`
	RoomID           string `json:"roomID"`
}

func (f *Facade) LeaveFollowUpByCode(ctx context.Context, c Caller, r FollowUpLeaveRequest) error {
	if err := callInCaller(c); err != nil {
		return err
	}
	if r.PlacementVersion == nil || *r.PlacementVersion < 0 || !validCode(r.Code) || !followUpID.MatchString(r.RoomID) {
		return ErrBadRequest
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return err
	}
	return f.leaveFollowUp(ctx, show, r.RoomID, c.UserID, *r.PlacementVersion, true)
}

// Recovery can release an original visit that is leaving, closed, expired,
// or held by a staff member whose show-specific role has been revoked.
func (f *Facade) leaveFollowUp(ctx context.Context, show dal4qnastage.ShowRef, roomID, userID string, version int, explicit bool) error {
	var blocked time.Time
	// Fence private admission before touching the provider. Keep the source
	// blocked until the provider confirms departure, even if this request dies.
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		blocked = time.Time{}
		p, _, _, err := getPerson(ctx, tx, show, userID, time.Time{})
		if err != nil {
			return err
		}
		if p.FollowUpRoomID == "" {
			return nil
		}
		if p.FollowUpRoomID != roomID || p.FollowUpRevision != version {
			return ErrStale
		}
		room, rec, ok, err := readFollowUp(ctx, tx, show, roomID)
		if err != nil {
			return err
		}
		m, member := room.Members[userID]
		if !ok || !member || m.SourceBlockedSince.IsZero() || version < 1 {
			return ErrInvalidState
		}
		blocked = m.PrivateBlockedSince
		if !blocked.IsZero() {
			return nil
		}
		if !explicit && room.Open && (room.OpenedAt.IsZero() || f.clock().Before(followUpDeadline(room))) {
			if !m.Staff {
				return nil
			}
			// Read current staff authority in the same transaction as the fence.
			// A failed membership read cannot establish that the role was revoked.
			authority, err := f.followUpRoles(ctx, tx, show, userID)
			if err != nil || authority.followUpper {
				return err
			}
		}
		blocked = f.clock().UTC().Truncate(time.Microsecond)
		m.PrivateBlockedSince = blocked
		room.Members[userID] = m
		return tx.Set(ctx, rec)
	})
	if err != nil || blocked.IsZero() {
		return err
	}
	departure := f.followUpDeparture
	if departure == nil {
		departure = f.followUpMedia
	}
	if departure == nil {
		return ErrRoomUnavailable
	}
	if err = departure.LeaveFollowUp(ctx, show, roomID, userID, version); err != nil {
		return err
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, pr, _, err := getPerson(ctx, tx, show, userID, time.Time{})
		if err != nil {
			return err
		}
		if p.FollowUpRoomID == "" {
			return nil
		}
		if p.FollowUpRoomID != roomID || p.FollowUpRevision != version {
			return ErrStale
		}
		room, rec, ok, err := readFollowUp(ctx, tx, show, roomID)
		if err != nil {
			return err
		}
		if !ok || !room.Members[userID].PrivateBlockedSince.Equal(blocked) {
			return ErrStale
		}
		delete(room.Members, userID)
		if len(room.Members) == 0 {
			room.Open = false
		}
		p.FollowUpRoomID = ""
		p.FollowUpRevision++
		if err = tx.Set(ctx, pr); err != nil {
			return err
		}
		return tx.Set(ctx, rec)
	})
}
