// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	core "github.com/sneat-co/sneat-go-core"
)

// Guest on and off stage (M2, design 2026-11-19). The host puts an accepted
// guest on the show's stage (Meetingus Stage.OnAir) or takes them off. Being
// on stage lets viewers receive the guest; the stream layout still leaves out
// a guest without broadcast consent (R7.4a), so the answer's Broadcast tells
// the host UI whether they are actually broadcast. Nothing is stored here.

// MaxOnAir is the stage's limit of people on air at once.
const MaxOnAir = 6

// ErrGuestNotFound: the contact is not a current guest of the show.
var ErrGuestNotFound = errors.New("askstage: no such guest on this show")

// ErrStageFull: MaxOnAir people (host, callers and guests together) are on air.
var ErrStageFull = errors.New("askstage: the stage is full")

// GuestStageRequest puts one guest on or off stage at the stage revision the
// host last read (show_guests' or this answer's stageRev).
type GuestStageRequest struct {
	Code, ContactID string
	OnStage         bool
	Rev             int
}

// Broadcast consent of a guest as the host UI shows it.
const (
	GuestBroadcastYes       = "yes"
	GuestBroadcastAbsent    = "absent"
	GuestBroadcastWithdrawn = "withdrawn"
)

// GuestStageAnswer is set_guest_stage's answer.
type GuestStageAnswer struct {
	ContactID string `json:"contactID"`
	OnStage   bool   `json:"onStage"`
	// Rev is the stage revision after the change (the next request's rev).
	Rev int `json:"rev"`
	// Broadcast is the guest's consent: yes, absent or withdrawn. Only "yes"
	// is broadcast while on stage.
	Broadcast string `json:"broadcast"`
}

// ShowGuest is one current guest on show_guests.
type ShowGuest struct {
	ContactID string `json:"contactID"`
	Name      string `json:"name"`
	OnStage   bool   `json:"onStage"`
	Broadcast string `json:"broadcast"`
}

// guestStageReady: the ports set_guest_stage and show_guests read through.
func (f *Facade) guestStageReady() error {
	if err := f.guestInvitesReady(); err != nil {
		return err
	}
	if f.callInTurns == nil || f.callInEntitlements == nil || f.broadcastWithdrawal == nil {
		return ErrCallInUnavailable
	}
	return nil
}

// guestUsers maps each current guest's contact to their user: the claimant of
// an accepted invite whose show access, read through tx, still names that
// contact and holds the guest role.
func (f *Facade) guestUsers(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, invites []GuestInviteRecord) (map[string]string, error) {
	users := map[string]string{}
	for _, inv := range invites {
		if inv.Status != GuestInviteAccepted || inv.ClaimedBy == "" {
			continue
		}
		a, err := f.callInEntitlements.Read(ctx, tx, show, inv.ClaimedBy)
		if noCallerRole(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if a.ContactID != "" && slices.Contains(a.Roles, ParticipantRoleGuest) {
			if other, ok := users[a.ContactID]; ok && other != inv.ClaimedBy {
				return nil, ErrInvalidState // one contact, two users
			}
			users[a.ContactID] = inv.ClaimedBy
		}
	}
	return users, nil
}

// readStage is callInTurns.Read with "no room yet" as an empty stage.
func (f *Facade) readStage(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef) (CallInTurnStage, error) {
	st, err := f.callInTurns.Read(ctx, tx, show)
	if errors.Is(err, ErrRoomUnavailable) {
		return CallInTurnStage{}, nil
	}
	return st, err
}

// guestBroadcast is the guest's broadcast consent as the host UI shows it.
func (f *Facade) guestBroadcast(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, uid string) (string, error) {
	c, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, uid)
	if err != nil {
		return "", err
	}
	if !c.valid() {
		return "", ErrRoomUnavailable
	}
	if !c.Present {
		return GuestBroadcastAbsent, nil
	}
	return c.Answer, nil
}

// withoutGuest is st with uid off stage (and their turn, if any, cleared).
func withoutGuest(st CallInTurnStage, uid string) CallInTurnStage {
	next := cloneCallInTurnStage(st)
	next.OnAir = slices.DeleteFunc(next.OnAir, func(u string) bool { return u == uid })
	if next.Turn != nil && next.Turn.UserID == uid {
		next.Turn = nil
	}
	return next
}

// stageWriteMatches is the post-check of every stage plan: the adapter wrote
// exactly next at the following revision.
func stageWriteMatches(sw CallInStageWrite, rev int, next CallInTurnStage) bool {
	return sw.Apply != nil && sw.Stage.Rev == rev+1 && reflect.DeepEqual(sw.Stage.Prompt, next.Prompt) &&
		reflect.DeepEqual(sw.Stage.Turn, next.Turn) && slices.Equal(sw.Stage.OnAir, next.OnAir)
}

// SetGuestStageByCode puts an accepted guest on the live show's stage or
// takes them off, for the show's host only (the call-in prompt rule). A
// repeat of the current state answers it without a write; any other request
// at a revision that is not current is ErrStale.
func (f *Facade) SetGuestStageByCode(ctx context.Context, caller Caller, r GuestStageRequest) (*GuestStageAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if !validCode(r.Code) || !core.IsAlphanumericOrUnderscore(r.ContactID) || r.Rev < 0 {
		return nil, ErrBadRequest
	}
	if err := f.guestStageReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return nil, err
	}
	invites, err := f.guestInvites.List(ctx, show)
	if err != nil {
		return nil, err
	}
	var answer *GuestStageAnswer
	var changed bool
	var guest string
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		answer, changed, guest = nil, false, ""
		if err := callInShow(ctx, tx, show, r.Code); err != nil {
			return err
		}
		access, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
		if err != nil {
			return err
		}
		if !access.CanHost {
			return ErrForbidden
		}
		users, err := f.guestUsers(ctx, tx, show, invites)
		if err != nil {
			return err
		}
		uid, ok := users[r.ContactID]
		if !ok {
			return ErrGuestNotFound
		}
		guest = uid
		broadcast, err := f.guestBroadcast(ctx, tx, show, uid)
		if err != nil {
			return err
		}
		st, err := f.callInTurns.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		answer = &GuestStageAnswer{ContactID: r.ContactID, OnStage: r.OnStage, Rev: st.Rev, Broadcast: broadcast}
		if slices.Contains(st.OnAir, uid) == r.OnStage {
			return nil // already so: idempotent
		}
		if st.Rev != r.Rev {
			return ErrStale
		}
		var next CallInTurnStage
		if r.OnStage {
			if len(st.OnAir) >= MaxOnAir {
				return ErrStageFull
			}
			next = cloneCallInTurnStage(st)
			next.OnAir = append(next.OnAir, uid)
		} else {
			next = withoutGuest(st, uid)
		}
		sw, err := f.callInTurns.Prepare(ctx, tx, show, r.Rev, caller.UserID, next)
		if err != nil {
			return err
		}
		if !stageWriteMatches(sw, r.Rev, next) {
			return ErrInvalidState
		}
		if err = sw.Apply(ctx); err != nil {
			return err
		}
		answer.Rev, changed = sw.Stage.Rev, true
		return nil
	})
	if err != nil {
		return nil, err
	}
	if changed { // an idempotent repeat changed nothing to hint about
		f.notifyVideoInvalidated(ctx, show)
		if !r.OnStage {
			f.dropFeatured(ctx, show, guest) // off the picture: no lower third
		}
	}
	return answer, nil
}

// broadcastOnAir: someone on the show's stage consented to be broadcast. No
// stage ports or no room yet: nobody.
func (f *Facade) broadcastOnAir(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef) (bool, error) {
	if f.callInTurns == nil || f.broadcastWithdrawal == nil {
		return false, nil
	}
	st, err := f.readStage(ctx, tx, show)
	if err != nil {
		return false, err
	}
	for _, uid := range st.OnAir {
		c, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, uid)
		if err != nil {
			return false, err
		}
		if c.Present && c.Answer == GuestBroadcastYes {
			return true, nil
		}
	}
	return false, nil
}
