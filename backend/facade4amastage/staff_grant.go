// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
	"slices"
)

// StaffGrants owns current Calendar authority and target identity. All reads
// precede its transaction-bound write-only plan. It never creates contacts.
type StaffGrants interface {
	CalendarState(context.Context, dal.ReadSession, dal4amastage.ShowRef) (exists, canceled bool, err error)
	Prepare(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, string, string, string) (StaffGrantWrite, error)
}
type StaffGrantWrite interface{ Apply(context.Context) error }
type StaffGrantRequest struct{ Code, ContactID, Role string }
type StaffGrantAnswer struct {
	ContactID string `json:"contactID"`
	Role      string `json:"role"`
}

// Producer errors are diagnostic-only causes, deliberately not unwrapped into
// the HTTP sentinel table. The current producer cannot prove pure denial vs a
// same-shaped storage error; every such error conservatively answers503.
type staffGrantUnavailable struct{ cause error }

func (e staffGrantUnavailable) Error() string {
	return fmt.Sprintf("staff grant unavailable: %v", e.cause)
}

type staffGrantRefusal struct{ cause error }

func (e staffGrantRefusal) Error() string { return e.cause.Error() }

// Resolve through the owning slug API while separating actual absence from
// infrastructure errors, even a DAL error wrapping the missing sentinel.
type staffSlugGetter struct{ dal.ReadSession }

func (g staffSlugGetter) Get(ctx context.Context, r record.Record) error {
	if e := g.GetMulti(ctx, []record.Record{r}); e != nil {
		return staffGrantUnavailable{e}
	}
	if !r.Exists() {
		return record.ErrRecordNotFound
	}
	return nil
}

// A failed preparation has not proved the actor may see an unpublished show.
// Carry the Space out of the aborted transaction for the usual planner check.
type privateStaffGrantFailure struct {
	error
	spaceID coretypes.SpaceID
}

func (f *Facade) GrantStaffRoleByCode(ctx context.Context, caller Caller, r StaffGrantRequest) (*StaffGrantAnswer, error) {
	return f.staffRoleByCode(ctx, caller, r, false, nil)
}

// RevokeStaffRoleByCode removes a viewer (L35) or a guest (R7.1a) through the same path. Only
// the show's host or a Space owner or admin may (viewerGrantAuthority);
// AMAStage refuses a moderator itself.
//
// Removing a guest is permanent for the show (coordinator ruling, R7.1a): their
// accepted invites are revoked first, then one transaction removes the role,
// takes them off stage and records a Meetingus attendee removal (ban and
// eject) through GuestRemoval. Without that port the removal is refused.
func (f *Facade) RevokeStaffRoleByCode(ctx context.Context, caller Caller, r StaffGrantRequest) (*StaffGrantAnswer, error) {
	if r.Role != ParticipantRoleGuest {
		return f.staffRoleByCode(ctx, caller, r, true, nil)
	}
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if f.guestRemoval == nil || f.callInTurns == nil || f.callInEntitlements == nil || f.guestInvitesReady() != nil {
		return nil, ErrRoomUnavailable // fail closed: the guest could stay on stage
	}
	// A removed guest's link must not admit them again (R7.1a).
	uids, err := f.revokeGuestInvitesOf(ctx, caller, r.Code, r.ContactID)
	if err != nil {
		return nil, err
	}
	return f.staffRoleByCode(ctx, caller, r, true, uids)
}

func (f *Facade) staffRoleByCode(ctx context.Context, caller Caller, r StaffGrantRequest, revoke bool, guestUIDs []string) (*StaffGrantAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if !validCode(r.Code) || !core.IsAlphanumericOrUnderscore(r.ContactID) || (r.Role != "host" && r.Role != "moderator" && r.Role != ParticipantRoleFollowUpper && r.Role != ParticipantRoleViewer && r.Role != ParticipantRoleGuest) ||
		(revoke && r.Role != ParticipantRoleViewer && r.Role != ParticipantRoleGuest) || (!revoke && r.Role == ParticipantRoleGuest) {
		return nil, ErrBadRequest
	}
	if f.staffGrants == nil {
		return nil, ErrCalendarUnavailable
	}
	var committed dal4amastage.ShowRef
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		info, e := slugs.Resolve(ctx, staffSlugGetter{tx}, showSlugNamespace(), r.Code)
		if slugs.IsSlugNotFound(e) {
			return staffGrantRefusal{ErrShowNotFound}
		}
		if e != nil {
			return staffGrantUnavailable{e}
		}
		if info.Tombstoned {
			return staffGrantRefusal{ErrShowNotFound}
		}
		space, id, ok := cutTarget(info.TargetID)
		if !ok || info.TargetKind != const4amastage.ShowSlugKind {
			return staffGrantUnavailable{errMalformedTarget}
		}
		show := dal4amastage.ShowRef{SpaceID: space, ShowID: id}
		s := new(dbo4amastage.ShowDbo)
		rec := record.NewRecordWithData(dal4amastage.NewShowKey(show), s)
		if e = tx.GetMulti(ctx, []record.Record{rec}); e != nil {
			return staffGrantUnavailable{e}
		}
		if !rec.Exists() || s.Code != r.Code {
			return staffGrantRefusal{ErrShowNotFound}
		}
		switch s.State {
		case dbo4amastage.ShowStatePlanning, dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive:
		default:
			return staffGrantRefusal{ErrInvalidState}
		}
		var plan StaffGrantWrite
		if r.Role == ParticipantRoleFollowUpper && (s.LevelKind() != dbo4amastage.LevelVideo || f.followUpMedia == nil) {
			e = staffGrantRefusal{ErrRoomUnavailable}
		} else if e = f.viewerGrantAuthority(ctx, tx, show, caller, r.Role); e != nil {
		} else if revoke && s.LevelKind() != dbo4amastage.LevelVideo {
			e = staffGrantRefusal{ErrInvalidState} // a text show has no viewers
		} else if revoke {
			plan, e = f.prepareStaffRevoke(ctx, tx, show, caller.UserID, r)
			if e == nil && r.Role == ParticipantRoleGuest {
				plan, e = f.prepareGuestRemoval(ctx, tx, show, caller.UserID, r.ContactID, guestUIDs, plan)
			}
		} else if e = f.checkStaffCaps(ctx, tx, show, s, r); e == nil {
			plan, e = f.prepareStaffGrant(ctx, tx, show, caller.UserID, r)
		}
		if e != nil {
			if s.State == dbo4amastage.ShowStatePlanning {
				return privateStaffGrantFailure{error: e, spaceID: show.SpaceID}
			}
			return e
		}
		if e = plan.Apply(ctx); e != nil {
			return staffGrantUnavailable{e}
		}
		committed = show
		return nil
	})
	if err != nil {
		var private privateStaffGrantFailure
		if errors.As(err, &private) {
			if f.planner(ctx, caller, private.spaceID) != nil {
				return nil, ErrShowNotFound
			}
			err = private.error
		}
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return nil, refusal.cause
		}
		return nil, staffGrantUnavailable{err}
	}
	if revoke && r.Role == ParticipantRoleGuest {
		if sw, ok := f.guestRemoval.(GuestRemovalSweeper); ok {
			if err := sw.SweepAfterGuestRemoval(ctx, committed); err != nil {
				logus.Warningf(ctx, "amastage guest removal: room sweep failed (the tick retries): show=%s: %v", committed.ShowID, err)
			}
		}
		f.notifyVideoInvalidated(ctx, committed)
		for _, uid := range guestUIDs {
			f.dropFeatured(ctx, committed, uid) // no role: off the picture now
		}
	}
	return &StaffGrantAnswer{ContactID: r.ContactID, Role: r.Role}, nil
}

func (f *Facade) prepareStaffGrant(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, actor string, r StaffGrantRequest) (StaffGrantWrite, error) {
	exists, canceled, err := f.staffGrants.CalendarState(ctx, tx, show)
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	if !exists {
		return nil, staffGrantRefusal{ErrShowEntryNotFound}
	}
	if canceled {
		return nil, staffGrantRefusal{ErrInvalidState}
	}
	plan, err := f.staffGrants.Prepare(ctx, tx, show, actor, r.ContactID, r.Role)
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	if plan == nil {
		return nil, staffGrantUnavailable{ErrCalendarUnavailable}
	}
	return plan, nil
}

// StaffRoleRevoker is the staff-grant port's optional remove-role step: a
// write-only plan prepared after its reads, like Prepare.
type StaffRoleRevoker interface {
	PrepareRevoke(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, actor, contactID, role string) (StaffGrantWrite, error)
}

func (f *Facade) prepareStaffRevoke(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, actor string, r StaffGrantRequest) (StaffGrantWrite, error) {
	revoker, ok := f.staffGrants.(StaffRoleRevoker)
	if !ok {
		return nil, staffGrantUnavailable{ErrCalendarUnavailable}
	}
	exists, canceled, err := f.staffGrants.CalendarState(ctx, tx, show)
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	if !exists {
		return nil, staffGrantRefusal{ErrShowEntryNotFound}
	}
	if canceled {
		return nil, staffGrantRefusal{ErrInvalidState}
	}
	plan, err := revoker.PrepareRevoke(ctx, tx, show, actor, r.ContactID, r.Role)
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	if plan == nil {
		return nil, staffGrantUnavailable{ErrCalendarUnavailable}
	}
	return plan, nil
}

// viewerGrantAuthority: only the show's host or a Space owner or admin adds
// or removes a viewer ("Host adds viewers", L35, L40). AMAStage refuses a
// moderator itself, although Calendarius's guest-role rule would allow one.
func (f *Facade) viewerGrantAuthority(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, caller Caller, role string) error {
	if role != ParticipantRoleViewer && role != ParticipantRoleGuest {
		return nil
	}
	_, err := f.viewerAuthority(ctx, tx, show, caller)
	return err
}

// viewerAuthority is viewerGrantAuthority for the viewer role that also says
// whether the caller is a current member of the show's Space (with Space
// roles), from the same reads: show_contacts needs both. Read faults are
// staffGrantUnavailable (503), refusals staffGrantRefusal; member is meaningful
// only when err is nil.
func (f *Facade) viewerAuthority(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, caller Caller) (member bool, err error) {
	if f.roomMemberAccess != nil {
		a, err := f.roomMemberAccess.ReadRoomMemberAccess(ctx, tx, show, caller.UserID)
		if err == nil {
			err = a.Validate()
		}
		if err != nil {
			return false, staffGrantUnavailable{err}
		}
		if a.Member {
			if a.Owner || a.Admin || slices.Contains(a.Roles, ParticipantRoleHost) {
				return true, nil
			}
			return true, staffGrantRefusal{ErrForbidden} // a member without host, owner or admin
		}
	} else {
		if f.spaceRoles != nil {
			roles, err := f.spaceRoles.SpaceRoles(ctx, caller.UserID, show.SpaceID)
			if err != nil {
				return false, staffGrantUnavailable{err}
			}
			member = len(roles) > 0
			if slices.Contains(roles, SpaceRoleOwner) || slices.Contains(roles, SpaceRoleAdmin) {
				return member, nil
			}
		}
		if f.roles != nil {
			held, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.ShowID, caller.UserID)
			if err != nil {
				return member, staffGrantUnavailable{err}
			}
			if slices.Contains(held, ParticipantRoleHost) {
				return member, nil
			}
		}
	}
	if f.roomStaffAccess != nil {
		a, err := f.roomStaffAccess.ReadRoomStaffAccess(ctx, tx, show, caller.UserID)
		if err != nil {
			return member, staffGrantUnavailable{err}
		}
		if a.Outsider && slices.Contains(a.Roles, ParticipantRoleHost) {
			return member, nil
		}
	}
	return member, staffGrantRefusal{ErrForbidden}
}

// GuestRemoval is the host's (Meetingus) removal of a guest from the show's
// meeting: in tx, after its reads and before any write, it prepares ONE write
// of next as the stage (at rev, by actor, so the stage revision becomes
// rev+1) together with a permanent attendee Removal of guestUID (ban and
// eject). It is called only after the stage was read, so the room exists;
// any error, ErrRoomUnavailable included, refuses the removal.
type GuestRemoval interface {
	PrepareGuestRemovalInTx(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, actor, guestUID string, rev int, next CallInTurnStage) (CallInStageWrite, error)
}

// GuestRemovalSweeper is an optional GuestRemoval capability: after the
// removal committed, sweep the show's room at once so the removed guest is
// disconnected now, as a standalone revocation does, instead of at the next
// lifecycle tick. Best effort: the committed removal queued a sweep that the
// tick runs if this one fails (its error is logged, never returned). It
// runs on the host's removal request, so it adds the sweep's provider calls
// to that request's latency, as a standalone revocation does.
type GuestRemovalSweeper interface {
	SweepAfterGuestRemoval(ctx context.Context, show dal4amastage.ShowRef) error
}

// staffWrites applies its plans in order.
type staffWrites []StaffGrantWrite

func (w staffWrites) Apply(ctx context.Context) error {
	for _, p := range w {
		if err := p.Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

type stageApply func(context.Context) error

func (a stageApply) Apply(ctx context.Context) error { return a(ctx) }

// prepareGuestRemoval adds the guest's stage removal and Meetingus ban to the
// role removal plan, in the same transaction. Each user found by the invites
// is re-verified through tx as the contact's guest; none found means there is
// no user to take off stage or ban (the role removal still goes ahead).
func (f *Facade) prepareGuestRemoval(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, actor, contactID string, uids []string, roles StaffGrantWrite) (StaffGrantWrite, error) {
	var guestUID string
	for _, uid := range uids {
		a, err := f.callInEntitlements.Read(ctx, tx, show, uid)
		if noCallerRole(err) {
			continue
		}
		if err != nil {
			return nil, staffGrantUnavailable{err}
		}
		if a.ContactID != contactID || !slices.Contains(a.Roles, ParticipantRoleGuest) {
			continue
		}
		if guestUID != "" {
			return nil, staffGrantUnavailable{ErrInvalidState} // one contact, two users
		}
		guestUID = uid
	}
	if guestUID == "" {
		return roles, nil
	}
	st, err := f.callInTurns.Read(ctx, tx, show)
	if errors.Is(err, ErrRoomUnavailable) {
		return roles, nil
	}
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	next := withoutGuest(st, guestUID)
	// The room was read above: "no room" now is a fault, never a reason to
	// drop the ban and eject (fail closed).
	sw, err := f.guestRemoval.PrepareGuestRemovalInTx(ctx, tx, show, actor, guestUID, st.Rev, next)
	if err != nil {
		return nil, staffGrantUnavailable{err}
	}
	if !stageWriteMatches(sw, st.Rev, next) {
		return nil, staffGrantUnavailable{ErrInvalidState}
	}
	return staffWrites{roles, stageApply(sw.Apply)}, nil
}
