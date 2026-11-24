// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// Guest invites by link (backstage docs/qnastage R7.1a, R7.4a, R6.7; founder
// approval of storage S1–S4, 2026-11-19). A show's host (or a Space owner or
// admin) mints a single-use link; the guest opens /show/{code}?invite=…&pin=…,
// signs in and accepts or declines. Accepting holds the Calendarius show role
// "guest", which lets the guest into the show's call backstage (room kind
// "guest": camera and microphone, never producer controls). The guest is on
// air only when the host puts them on stage AND they gave broadcast consent.
//
// QnAStage stores nothing for it: Invitus carries the token (target type
// qnastage_guest), Contactus the guest's non-member contact, Calendarius the
// role. Both ports are host-wired (sneat-go) over those modules.

// ParticipantRoleGuest is the Calendarius show role of an invited guest.
const ParticipantRoleGuest = "guest"

// RoomKindGuest is the room kind of a guest: sending, not producer.
const RoomKindGuest = ParticipantRoleGuest

// Guest invite statuses, as Invitus names them.
const (
	GuestInvitePending  = "pending"
	GuestInviteAccepted = "accepted"
	GuestInviteDeclined = "declined"
	GuestInviteRevoked  = "revoked"
	GuestInviteExpired  = "expired"
)

// MaxGuestInvites bounds the live (pending or accepted) invites of one show.
const MaxGuestInvites = 20

var (
	// ErrGuestInvitesUnavailable: the host wired no guest invite ports.
	ErrGuestInvitesUnavailable = errors.New("qnastage: guest invites are unavailable")
	// ErrGuestInviteInvalid is the one uniform refusal of a presented invite:
	// unknown, wrong PIN, another show's, or not an QnAStage guest invite.
	ErrGuestInviteInvalid = errors.New("qnastage: invalid guest invite")
	// ErrGuestInviteClosed: the invite was revoked, expired, or claimed by
	// someone else.
	ErrGuestInviteClosed = errors.New("qnastage: guest invite is no longer valid")
	// ErrGuestInviteLimit: a show already has MaxGuestInvites live invites.
	ErrGuestInviteLimit = errors.New("qnastage: too many guest invites")
	// ErrGuestInviteNeedsAccount: an anonymous sign-in may not use a guest
	// invite (it would burn the single-use link on a throwaway identity).
	ErrGuestInviteNeedsAccount = errors.New("qnastage: sign in with a full account to use a guest invite")
	// ErrGuestInviteNotYet: the show is still being planned (not public).
	ErrGuestInviteNotYet = errors.New("qnastage: the show is not published yet")
)

// GuestInviteRecord is one invite as the GuestInvites port answers it.
type GuestInviteRecord struct {
	InviteID   string
	Pin        string
	Show       dal4qnastage.ShowRef
	InviterUID string
	Status     string
	Created    time.Time
	// ClaimedBy is the user who accepted or declined it ("" while pending).
	ClaimedBy string
}

// GuestInvites is the Invitus-backed invite-link port.
//
// Mint is idempotent per (show, inviter, requestID). Resolve and Claim answer
// ErrGuestInviteInvalid for any invite that is not a genuine qnastage_guest
// invite with that PIN, and return terminal invites too (the caller decides).
// Revoke must refuse (ErrGuestInviteInvalid) an invite that is not show's.
// Claim records the user's accept or decline (single use: another user's
// claim answers ErrGuestInviteClosed; the same user's repeat is a no-op).
type GuestInvites interface {
	Mint(ctx context.Context, show dal4qnastage.ShowRef, inviterUID, requestID string) (GuestInviteRecord, error)
	List(ctx context.Context, show dal4qnastage.ShowRef) ([]GuestInviteRecord, error)
	Revoke(ctx context.Context, show dal4qnastage.ShowRef, inviteID string) error
	Resolve(ctx context.Context, inviteID, pin string) (GuestInviteRecord, error)
	Claim(ctx context.Context, inviteID, pin, userID string, accept bool) (GuestInviteRecord, error)
}

// GuestAdmission gives an accepted guest the show role: it ensures the
// guest's (non-member) contact in the show's Space and grants Calendarius's
// "guest" role, re-checking that the inviter may still invite. Idempotent.
// The host must call stillAccepted inside the grant transaction, with that
// transaction, before any write, and grant nothing when it fails: it proves
// the invite was not revoked between the claim and the grant.
type GuestAdmission interface {
	AdmitGuest(ctx context.Context, show dal4qnastage.ShowRef, inviterUID, guestUID string, stillAccepted func(context.Context, dal.ReadSession) error) error
}

// GuestInviteTxReader re-reads one invite through the caller's session.
// AcceptedInTx answers ErrGuestInviteClosed unless the invite is the show's
// and still accepted by userID; other errors are read faults.
type GuestInviteTxReader interface {
	AcceptedInTx(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, inviteID, userID string) error
}

// GuestInviteRequest names a show and, for create, the client's retry key.
type GuestInviteRequest struct{ Code, RequestID string }

// GuestInviteAnswer is one invite as the host sees it. Pin is shown only to
// the show's managers, so they can copy a pending link again.
type GuestInviteAnswer struct {
	InviteID string    `json:"inviteID"`
	Pin      string    `json:"pin,omitempty"`
	Status   string    `json:"status"`
	Created  time.Time `json:"created,omitzero"`
}

// ShowGuestsAnswer is GET show_guests: the show's invites and current guests.
type ShowGuestsAnswer struct {
	Invites []GuestInviteAnswer `json:"invites"`
	Guests  []ShowGuest         `json:"guests"`
	Limit   int                 `json:"limit"`
	// StageRev is the stage revision set_guest_stage takes (0 before anyone
	// entered the room).
	StageRev int `json:"stageRev"`
}

// GuestInviteRef is what a guest presents: the show code, invite and PIN.
type GuestInviteRef struct{ Code, InviteID, Pin string }

// GuestInviteView is what the invited person sees about their invite.
type GuestInviteView struct {
	// Status is pending, accepted, declined, revoked or expired; "claimed"
	// when someone else used it.
	Status string `json:"status"`
	// Mine is true when the caller accepted or declined it.
	Mine bool `json:"mine,omitempty"`
}

func (f *Facade) guestInvitesReady() error {
	if f.guestInvites == nil || f.guestAdmission == nil {
		return ErrGuestInvitesUnavailable
	}
	return nil
}

func guestManageableState(s *dbo4qnastage.ShowDbo) error {
	switch s.State {
	case dbo4qnastage.ShowStatePlanning, dbo4qnastage.ShowStateScheduled, dbo4qnastage.ShowStateLive:
		return nil
	}
	return ErrInvalidState
}

// guestManagedShow resolves code to a video show the caller manages.
func (f *Facade) guestManagedShow(ctx context.Context, caller Caller, code string) (dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo, error) {
	show, s, _, err := f.guestManagedShowMember(ctx, caller, code)
	return show, s, err
}

// guestManagedShowMember is guestManagedShow that also says whether the
// caller is a member of the show's Space (only a member can invite: Calendarius
// re-checks the inviter as a Space user at accept).
func (f *Facade) guestManagedShowMember(ctx context.Context, caller Caller, code string) (dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo, bool, error) {
	if err := signedIn(caller); err != nil {
		return dal4qnastage.ShowRef{}, nil, false, err
	}
	if !validCode(code) {
		return dal4qnastage.ShowRef{}, nil, false, ErrShowNotFound
	}
	if err := f.guestInvitesReady(); err != nil {
		return dal4qnastage.ShowRef{}, nil, false, err
	}
	var show dal4qnastage.ShowRef
	var s *dbo4qnastage.ShowDbo
	var member bool
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		show, s, member, err = f.viewerManagerShow(ctx, tx, caller, code)
		return err
	})
	return show, s, member, err
}

func liveGuestInvite(r GuestInviteRecord) bool {
	return r.Status == GuestInvitePending || r.Status == GuestInviteAccepted
}

// CreateGuestInviteByCode mints a guest link for the show's host or a Space
// owner or admin. A retry with the same RequestID returns the same link.
func (f *Facade) CreateGuestInviteByCode(ctx context.Context, caller Caller, r GuestInviteRequest) (*GuestInviteAnswer, error) {
	if r.RequestID == "" || len(r.RequestID) > MaxRequestIDBytes {
		return nil, ErrBadRequest
	}
	show, s, member, err := f.guestManagedShowMember(ctx, caller, r.Code)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrForbidden // a host from outside the Space cannot admit guests
	}
	if err = guestManageableState(s); err != nil {
		return nil, err
	}
	existing, err := f.guestInvites.List(ctx, show)
	if err != nil {
		return nil, err
	}
	live := 0
	for _, e := range existing {
		if liveGuestInvite(e) {
			live++
		}
	}
	if live >= MaxGuestInvites {
		return nil, ErrGuestInviteLimit
	}
	inv, err := f.guestInvites.Mint(ctx, show, caller.UserID, r.RequestID)
	if err != nil {
		return nil, err
	}
	return &GuestInviteAnswer{InviteID: inv.InviteID, Pin: inv.Pin, Status: inv.Status, Created: inv.Created}, nil
}

// ShowGuestsByCode lists a show's guest invites (newest first) and its
// current guests, for the people who may invite them.
func (f *Facade) ShowGuestsByCode(ctx context.Context, caller Caller, code string) (*ShowGuestsAnswer, error) {
	show, _, err := f.guestManagedShow(ctx, caller, code)
	if err != nil {
		return nil, err
	}
	invites, err := f.guestInvites.List(ctx, show)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(invites, func(a, b GuestInviteRecord) int { return b.Created.Compare(a.Created) })
	answer := &ShowGuestsAnswer{Invites: make([]GuestInviteAnswer, 0, len(invites)), Guests: []ShowGuest{}, Limit: MaxGuestInvites}
	for _, inv := range invites {
		a := GuestInviteAnswer{InviteID: inv.InviteID, Status: inv.Status, Created: inv.Created}
		if inv.Status == GuestInvitePending {
			a.Pin = inv.Pin
		}
		answer.Invites = append(answer.Invites, a)
	}
	reader, ok := f.staffGrants.(StaffRoleHolderBriefs)
	if !ok {
		return nil, ErrCalendarUnavailable
	}
	if err = f.guestStageReady(); err != nil {
		return nil, err
	}
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer.Guests = answer.Guests[:0]
		holders, err := reader.RoleHolderBriefs(ctx, tx, show, ParticipantRoleGuest)
		if err != nil {
			return err
		}
		users, err := f.guestUsers(ctx, tx, show, invites)
		if err != nil {
			return err
		}
		st, err := f.readStage(ctx, tx, show)
		if err != nil {
			return err
		}
		answer.StageRev = st.Rev
		for _, h := range holders {
			g := ShowGuest{ContactID: h.ContactID, Name: h.Name, Broadcast: GuestBroadcastAbsent}
			if uid, ok := users[h.ContactID]; ok {
				g.OnStage = slices.Contains(st.OnAir, uid)
				if g.Broadcast, err = f.guestBroadcast(ctx, tx, show, uid); err != nil {
					return err
				}
			}
			answer.Guests = append(answer.Guests, g)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}

// RevokeGuestInviteByCode revokes one of the show's invites so the link stops
// working (R7.1a). An accepted guest keeps the role until removed with
// revoke_staff_role (role "guest").
func (f *Facade) RevokeGuestInviteByCode(ctx context.Context, caller Caller, r GuestInviteRef) error {
	if r.InviteID == "" || len(r.InviteID) > MaxRequestIDBytes {
		return ErrBadRequest
	}
	show, _, err := f.guestManagedShow(ctx, caller, r.Code)
	if err != nil {
		return err
	}
	return f.guestInvites.Revoke(ctx, show, r.InviteID)
}

// presentedInvite resolves a guest's invite and checks it is this show's.
func (f *Facade) presentedInvite(ctx context.Context, caller Caller, r GuestInviteRef) (GuestInviteRecord, *dbo4qnastage.ShowDbo, error) {
	if err := signedIn(caller); err != nil {
		return GuestInviteRecord{}, nil, err
	}
	if !validCode(r.Code) || r.InviteID == "" || r.Pin == "" || len(r.InviteID) > MaxRequestIDBytes || len(r.Pin) > MaxRequestIDBytes {
		return GuestInviteRecord{}, nil, ErrGuestInviteInvalid
	}
	if err := f.guestInvitesReady(); err != nil {
		return GuestInviteRecord{}, nil, err
	}
	show, s, err := f.readByCode(ctx, r.Code)
	if errors.Is(err, ErrShowNotFound) {
		return GuestInviteRecord{}, nil, ErrGuestInviteInvalid
	}
	if err != nil {
		return GuestInviteRecord{}, nil, err
	}
	inv, err := f.guestInvites.Resolve(ctx, r.InviteID, r.Pin)
	if err != nil {
		return GuestInviteRecord{}, nil, err
	}
	if inv.Show != show {
		return GuestInviteRecord{}, nil, ErrGuestInviteInvalid
	}
	return inv, s, nil
}

func guestView(inv GuestInviteRecord, userID string) *GuestInviteView {
	v := &GuestInviteView{Status: inv.Status}
	if inv.ClaimedBy != "" {
		if inv.ClaimedBy == userID {
			v.Mine = true
		} else {
			v.Status = "claimed"
		}
	}
	return v
}

// GuestInviteByCode tells the invited, signed-in person what their invite is.
func (f *Facade) GuestInviteByCode(ctx context.Context, caller Caller, r GuestInviteRef) (*GuestInviteView, error) {
	inv, _, err := f.presentedInvite(ctx, caller, r)
	if err != nil {
		return nil, err
	}
	return guestView(inv, caller.UserID), nil
}

// AcceptGuestInviteByCode claims the invite and admits the caller as the
// show's guest. A failed admission is retried by accepting again.
func (f *Facade) AcceptGuestInviteByCode(ctx context.Context, caller Caller, r GuestInviteRef) (*GuestInviteView, error) {
	return f.answerGuestInvite(ctx, caller, r, true)
}

// DeclineGuestInviteByCode records the caller's decline; it grants nothing.
func (f *Facade) DeclineGuestInviteByCode(ctx context.Context, caller Caller, r GuestInviteRef) (*GuestInviteView, error) {
	return f.answerGuestInvite(ctx, caller, r, false)
}

func (f *Facade) answerGuestInvite(ctx context.Context, caller Caller, r GuestInviteRef, accept bool) (*GuestInviteView, error) {
	if caller.UserID != "" && !caller.FullSignIn {
		return nil, ErrGuestInviteNeedsAccount
	}
	inv, s, err := f.presentedInvite(ctx, caller, r)
	if err != nil {
		return nil, err
	}
	if accept && f.guestInviteTx == nil {
		return nil, ErrGuestInvitesUnavailable // fail closed: no in-transaction re-check
	}
	if err = guestManageableState(s); err != nil {
		return nil, err
	}
	if s.State == dbo4qnastage.ShowStatePlanning {
		return nil, ErrGuestInviteNotYet // the guest page cannot show a planned show
	}
	switch {
	case inv.Status == GuestInviteRevoked || inv.Status == GuestInviteExpired,
		inv.ClaimedBy != "" && inv.ClaimedBy != caller.UserID:
		return nil, ErrGuestInviteClosed
	}
	show := inv.Show // verified against the code by presentedInvite
	if inv, err = f.guestInvites.Claim(ctx, r.InviteID, r.Pin, caller.UserID, accept); err != nil {
		return nil, err
	}
	if accept {
		// Admit only on this caller's own accepted claim of this show's invite.
		if inv.Status != GuestInviteAccepted || inv.ClaimedBy != caller.UserID || inv.Show != show {
			return nil, ErrGuestInviteClosed
		}
		inviteID, uid := r.InviteID, caller.UserID
		stillAccepted := func(ctx context.Context, tx dal.ReadSession) error {
			return f.guestInviteTx.AcceptedInTx(ctx, tx, show, inviteID, uid)
		}
		if err = f.guestAdmission.AdmitGuest(ctx, show, inv.InviterUID, caller.UserID, stillAccepted); err != nil {
			return nil, err
		}
	}
	return guestView(inv, caller.UserID), nil
}

// GuestBroadcastConsentByCode records a guest's "yes" to being broadcast live
// (R7.4a), with the same notice and Meetingus consent record callers use.
// Without it the stream layout leaves the guest out even when the host puts
// them on stage. Withdrawal is withdraw_broadcast_consent.
func (f *Facade) GuestBroadcastConsentByCode(ctx context.Context, caller Caller, code, wording string) (*MyBroadcastConsentAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if err := f.callInReady(); err != nil {
		return nil, err
	}
	if wording != f.callInWording {
		return nil, ErrBadRequest
	}
	if f.callInEntitlements == nil {
		return nil, ErrCallInUnavailable
	}
	if !validCode(code) {
		return nil, ErrShowNotFound
	}
	var show dal4qnastage.ShowRef
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s := new(dbo4qnastage.ShowDbo)
		var err error
		show, err = resolvePrivateShow(ctx, tx, code, s)
		if err != nil {
			return err
		}
		if err = guestManageableState(s); err != nil {
			return err
		}
		access, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
		if noCallerRole(err) {
			return ErrShowNotFound
		}
		if err != nil {
			return err
		}
		if !slices.Contains(access.Roles, ParticipantRoleGuest) {
			return ErrShowNotFound
		}
		consent, apply, err := f.callInConsents.PrepareYes(ctx, tx, show, caller.UserID, wording)
		if err != nil {
			return err
		}
		if consent.Removed || consent.Revoked {
			return ErrForbidden
		}
		if apply == nil {
			return ErrCallInUnavailable
		}
		return apply(ctx, tx)
	})
	if err != nil {
		return nil, err
	}
	f.onStream.forget(show) // a new "yes" may put them on the stream now
	return &MyBroadcastConsentAnswer{Consent: "yes"}, nil
}

// revokeGuestInvitesOf revokes the accepted invites of the guest whose
// contact is contactID, so a removed guest cannot re-admit themselves with
// their old link, and answers the users who claimed that contact's invites
// (a revoked one too: a retry after a failed removal must still find them).
// It runs before the role removal, while the guest's user still resolves to
// that contact. Authority is the managers' (create/list).
func (f *Facade) revokeGuestInvitesOf(ctx context.Context, caller Caller, code, contactID string) ([]string, error) {
	show, _, err := f.guestManagedShow(ctx, caller, code)
	if err != nil {
		return nil, err
	}
	invites, err := f.guestInvites.List(ctx, show)
	if err != nil {
		return nil, err
	}
	var theirs, uids []string
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		theirs, uids = nil, nil
		for _, inv := range invites {
			if inv.ClaimedBy == "" || (inv.Status != GuestInviteAccepted && inv.Status != GuestInviteRevoked) {
				continue
			}
			a, err := f.callInEntitlements.Read(ctx, tx, show, inv.ClaimedBy)
			if noCallerRole(err) {
				continue
			}
			if err != nil {
				return err
			}
			if a.ContactID != contactID {
				continue
			}
			if !slices.Contains(uids, inv.ClaimedBy) {
				uids = append(uids, inv.ClaimedBy)
			}
			if inv.Status == GuestInviteAccepted {
				theirs = append(theirs, inv.InviteID)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Narrow first (L68): the removal's writes (these revocations, then the
	// role removal with its ban) can fail while reads work, so the guest's
	// users are narrowed out of the room before any of them.
	f.narrow(ctx, show, uids...)
	for _, id := range theirs {
		if err = f.guestInvites.Revoke(ctx, show, id); err != nil {
			return nil, err
		}
	}
	return uids, nil
}
