// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

const ParticipantRoleFollowUpper = "follow-upper"
const DefaultThankYouMessage = "Thank you for joining the show!"

type followUpAuthority struct {
	contactID                                    string
	host, moderator, followUpper, grantCandidate bool
}

func (f *Facade) followUpRoles(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, uid string) (followUpAuthority, error) {
	var a followUpAuthority
	if f.roomMemberAccess == nil || f.roomStaffAccess == nil {
		return a, ErrRoomUnavailable
	}
	member, err := f.roomMemberAccess.ReadRoomMemberAccess(ctx, tx, show, uid)
	if err != nil {
		return a, err
	}
	if err = member.Validate(); err != nil {
		return a, err
	}
	if member.Member {
		kind := memberRoomKind(member)
		return followUpAuthority{
			contactID: member.ContactID,
			host:      kind == RoomKindHost, moderator: kind == RoomKindModerator,
			followUpper:    slices.Contains(member.Roles, ParticipantRoleFollowUpper),
			grantCandidate: member.Owner || member.Admin || kind == RoomKindHost,
		}, nil
	}
	outside, err := f.roomStaffAccess.ReadRoomStaffAccess(ctx, tx, show, uid)
	if err != nil {
		return a, err
	}
	if outside.Outsider && outside.ContactID != "" {
		a = followUpAuthority{contactID: outside.ContactID, host: slices.Contains(outside.Roles, ParticipantRoleHost), moderator: slices.Contains(outside.Roles, ParticipantRoleModerator)}
	}
	return a, nil
}

func followUpShow(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, code string) (*dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
		return nil, err
	}
	if s.Code != code {
		return nil, ErrShowNotFound
	}
	if s.LevelKind() != dbo4askstage.LevelVideo {
		return nil, ErrInvalidState
	}
	return s, nil
}

// Only the host can read private planning settings. Calendar lets a Space owner
// or admin assign follow-uppers on a dated show, so they can see that control.
// Calendar checks the actor and the chosen recipient again on every grant.
func (f *Facade) followUpControls(ctx context.Context, tx dal.ReadSession, code, userID string, grantStatus bool) (dal4askstage.ShowRef, *dbo4askstage.ShowDbo, followUpAuthority, error) {
	s := new(dbo4askstage.ShowDbo)
	ref, err := resolvePrivateShow(ctx, tx, code, s)
	if err != nil {
		return ref, nil, followUpAuthority{}, err
	}
	a, err := f.followUpRoles(ctx, tx, ref, userID)
	if grantStatus && err == nil && a.grantCandidate {
		a.grantCandidate = false
		if s.LevelKind() == dbo4askstage.LevelVideo && f.staffGrants != nil && f.followUpMedia != nil && (s.State == dbo4askstage.ShowStatePlanning || s.State == dbo4askstage.ShowStateScheduled || s.State == dbo4askstage.ShowStateLive) {
			exists, canceled, e := f.staffGrants.CalendarState(ctx, tx, ref)
			// An unavailable grant check must not hide an independently proven invitation or departure.
			a.grantCandidate = e == nil && exists && !canceled
		}
	}
	canSeePlanning := a.host || grantStatus && a.grantCandidate
	if s.State == dbo4askstage.ShowStatePlanning && (err != nil || !canSeePlanning) {
		err = ErrShowNotFound
	}
	if err == nil && s.LevelKind() != dbo4askstage.LevelVideo {
		err = ErrInvalidState
	}
	return ref, s, a, err
}

func thankYouMessage(settings dbo4askstage.ShowSettings) string {
	if settings.ThankYouMessage == "" {
		return DefaultThankYouMessage
	}
	return settings.ThankYouMessage
}

type FollowUpThanksRequest struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (f *Facade) SetFollowUpThanks(ctx context.Context, c Caller, r FollowUpThanksRequest) error {
	if err := callInCaller(c); err != nil {
		return err
	}
	message := strings.TrimSpace(r.Message)
	if !validCode(r.Code) || utf8.RuneCountInString(message) > 300 || strings.IndexFunc(message, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return ErrBadRequest
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		show, s, a, err := f.followUpControls(ctx, tx, r.Code, c.UserID, false)
		if err != nil {
			return err
		}
		if f.followUpMedia == nil {
			return ErrRoomUnavailable
		}
		if !a.host {
			return ErrForbidden
		}
		switch s.State {
		case dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive:
		default:
			return ErrInvalidState
		}
		if s.Settings.ThankYouMessage == message {
			return nil
		}
		return tx.Update(ctx, dal4askstage.NewShowKey(show), []update.Update{set(message, "settings", "thankYouMessage")})
	})
}
