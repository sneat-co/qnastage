// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// Tile captions (studio-show-design A8; rulings R4b–R4e, AP-5). One line
// ("Alex T - Founder of AskStage.tv", at most 48 runes) under a person's
// video tile and in the stream. The participant has a line; a moderator's
// line is effective at once (awaiting-user) and the participant accepts it
// or rejects it; once a moderator line exists, the participant's edit is a
// counter-proposal (awaiting-moderator) until the moderator accepts it;
// and while they disagree the participant does not enter the room (R4e: a
// room-level block, enforced by Meetingus at admission). Mid-call (founder,
// 2026-11-19: "Rejoin + Apply now"): nobody is kicked; an agreed new line
// goes on the stream at that person's next rejoin (the composed stream keeps
// the token's name, F-S1); "Apply now" reconnects only that person, chosen
// by them or by the staff (RequestCaptionRejoin); setUserName still updates
// the in-room list.
//
// The record and its state machine are Meetingus's (the attendee "caption");
// AskStage reaches them through the ShowCaptions port, which the sneat-go
// host binds. AskStage owns who may act: the participant on their own line
// (self), the show's host, co-host or moderator on anyone's (moderator).

// MaxCaptionRunes bounds a caption line (one line, Daily's tile label).
const MaxCaptionRunes = 48

// Caption actors.
const (
	CaptionActorSelf      = "self"
	CaptionActorModerator = "moderator"
)

// Caption states, as Meetingus names them.
const (
	CaptionAgreed            = "agreed"
	CaptionAwaitingUser      = "awaiting-user"
	CaptionAwaitingModerator = "awaiting-moderator"
	CaptionRejectedByUser    = "rejected-by-user"
)

var (
	// ErrCaptionNotFound: the person has no caption on this show (not an
	// attendee of its room).
	ErrCaptionNotFound = errors.New("askstage: no caption for this person on this show")
	// ErrCaptionsUnavailable: no caption store is bound.
	ErrCaptionsUnavailable = errors.New("askstage: captions are not available")
)

// Caption is one person's caption on a show: the participant's line, the
// moderator's proposal, the agreed line (what the token and the tile show),
// the state and the revision every change must name.
type Caption struct {
	UserID        string `json:"userID"`
	UserLine      string `json:"userLine,omitempty"`
	ModeratorLine string `json:"moderatorLine,omitempty"`
	Agreed        string `json:"agreed,omitempty"`
	// Effective is the line in use now (what entry tokens carry): the
	// moderator's as soon as they set one (awaiting-user), else the agreed
	// or the participant's own (Meetingus Caption.Effective()).
	Effective string    `json:"effective,omitempty"`
	State     string    `json:"state"`
	Rev       int       `json:"rev"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
	UpdatedBy string    `json:"updatedBy,omitempty"`
	// RejoinRequestedAt is when the show's staff asked the person's client
	// to reconnect, so a newly agreed line goes on the stream (the founder's
	// "Rejoin + Apply now" ruling, 2026-11-19). Never a server kick.
	RejoinRequestedAt *time.Time `json:"rejoinRequestedAt,omitempty"`
}

// CaptionChange is a Set: Line proposed by Actor (self or moderator) for
// UserID, from revision Rev. A stale Rev answers ErrStale; repeating the
// same change at the new revision is a no-op (idempotent).
type CaptionChange struct {
	UserID, Line, Actor, ActorUserID string
	Rev                              int
}

// CaptionDecision is an Accept or Reject of the other side's line.
type CaptionDecision struct {
	UserID, Actor, ActorUserID string
	Rev                        int
}

// ShowCaptions is the port to Meetingus's attendee captions (bound by the
// sneat-go host). It answers ErrCaptionNotFound for a person without one and
// ErrStale for a revision that is not the stored one; any other error is
// answered as unavailable. List answers every attendee's caption.
type ShowCaptions interface {
	Get(ctx context.Context, show dal4askstage.ShowRef, userID string) (Caption, error)
	List(ctx context.Context, show dal4askstage.ShowRef) ([]Caption, error)
	Set(ctx context.Context, show dal4askstage.ShowRef, c CaptionChange) (Caption, error)
	Accept(ctx context.Context, show dal4askstage.ShowRef, d CaptionDecision) (Caption, error)
	Reject(ctx context.Context, show dal4askstage.ShowRef, d CaptionDecision) (Caption, error)
	// RequestRejoin marks the moderator's "Apply now": the person's client
	// sees RejoinRequestedAt in its next read and reconnects itself.
	RequestRejoin(ctx context.Context, show dal4askstage.ShowRef, d CaptionDecision) (Caption, error)
}

// UserTitles answers a user's display title (full name), "" when none: the
// default caption (R4b). The host binds it to the user record.
type UserTitles interface {
	UserTitle(ctx context.Context, userID string) (string, error)
}

// CaptionRequest addresses one person's caption by the show's code; an empty
// UserID is the caller's own.
type CaptionRequest struct {
	Code   string
	UserID string
	Line   string
	Rev    int
}

// CaptionLine trims a line and checks it: one line, 1..48 runes, no control
// characters.
func CaptionLine(line string) (string, error) {
	line = strings.TrimSpace(line)
	n := utf8.RuneCountInString(line)
	if n == 0 || n > MaxCaptionRunes || strings.IndexFunc(line, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: a caption is one line of 1 to %d characters", ErrBadRequest, MaxCaptionRunes)
	}
	return line, nil
}

// DefaultCaption is the caption a person starts with (R4b): their display
// title, else their user ID, cut to 48 runes.
func DefaultCaption(title, userID string) string {
	line := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)), " ")
	if line == "" {
		line = userID
	}
	if r := []rune(line); len(r) > MaxCaptionRunes {
		line = string(r[:MaxCaptionRunes])
	}
	return line
}

// defaultCaption reads the user's title through the port (best effort: a
// failed read falls back to the user ID, it never blocks room entry).
func (f *Facade) defaultCaption(ctx context.Context, userID string) string {
	title := ""
	if f.userTitles != nil {
		if t, err := f.userTitles.UserTitle(ctx, userID); err == nil {
			title = t
		}
	}
	return DefaultCaption(title, userID)
}

// captionActor resolves the show and who acts: the caller on their own
// caption (self), or the show's host, co-host or moderator on anyone's.
func (f *Facade) captionActor(ctx context.Context, caller Caller, req CaptionRequest) (dal4askstage.ShowRef, string, string, error) {
	if err := signedIn(caller); err != nil {
		return dal4askstage.ShowRef{}, "", "", err
	}
	if f.captions == nil {
		return dal4askstage.ShowRef{}, "", "", ErrCaptionsUnavailable
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return dal4askstage.ShowRef{}, "", "", err
	}
	if req.UserID == "" || req.UserID == caller.UserID {
		return show, caller.UserID, CaptionActorSelf, nil
	}
	if !callInID.MatchString(req.UserID) {
		return dal4askstage.ShowRef{}, "", "", fmt.Errorf("%w: userID is not valid", ErrBadRequest)
	}
	if _, err := f.staffLevelOf(ctx, show, caller); err != nil {
		return dal4askstage.ShowRef{}, "", "", err
	}
	return show, req.UserID, CaptionActorModerator, nil
}

// captionPortError keeps the port's two known refusals and hides the rest.
func captionPortError(err error) error {
	for _, known := range []error{ErrCaptionNotFound, ErrStale, ErrBadRequest} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ErrTryAgain
	}
	return ErrCaptionsUnavailable
}

// ShowCaption answers one person's caption: the caller's own, or (for the
// show's staff) anyone's.
func (f *Facade) ShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	show, userID, _, err := f.captionActor(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	c, err := f.captions.Get(ctx, show, userID)
	if err != nil {
		return nil, captionPortError(err)
	}
	return &c, nil
}

// ShowCaptionsByCode lists every attendee's caption, for the show's staff.
func (f *Facade) ShowCaptionsByCode(ctx context.Context, caller Caller, code string) ([]Caption, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if f.captions == nil {
		return nil, ErrCaptionsUnavailable
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if _, err := f.staffLevelOf(ctx, show, caller); err != nil {
		return nil, err
	}
	list, err := f.captions.List(ctx, show)
	if err != nil {
		return nil, captionPortError(err)
	}
	if list == nil {
		list = []Caption{}
	}
	return list, nil
}

// SetShowCaption proposes a line: the participant's own, or a moderator's
// for them (which wins unless they reject it).
func (f *Facade) SetShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	line, err := CaptionLine(req.Line)
	if err != nil {
		return nil, err
	}
	show, userID, actor, err := f.captionActor(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	c, err := f.captions.Set(ctx, show, CaptionChange{UserID: userID, Line: line, Actor: actor, ActorUserID: caller.UserID, Rev: req.Rev})
	if err != nil {
		return nil, captionPortError(err)
	}
	return &c, nil
}

// AcceptShowCaption accepts the other side's line (the participant accepts
// the moderator's, or a moderator accepts the participant's).
func (f *Facade) AcceptShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	return f.decideCaption(ctx, caller, req, ShowCaptions.Accept)
}

// RejectShowCaption rejects the other side's line. A participant who
// rejects the moderator's line does not enter the room until both agree.
func (f *Facade) RejectShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	return f.decideCaption(ctx, caller, req, ShowCaptions.Reject)
}

func (f *Facade) decideCaption(ctx context.Context, caller Caller, req CaptionRequest, decide func(ShowCaptions, context.Context, dal4askstage.ShowRef, CaptionDecision) (Caption, error)) (*Caption, error) {
	show, userID, actor, err := f.captionActor(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	c, err := decide(f.captions, ctx, show, CaptionDecision{UserID: userID, Actor: actor, ActorUserID: caller.UserID, Rev: req.Rev})
	if err != nil {
		return nil, captionPortError(err)
	}
	return &c, nil
}

// RequestCaptionRejoin is the staff's "Apply now" for someone else: their
// client reconnects on its next read, so the agreed line goes on the stream
// (the stream keeps the name the entry token carried until a rejoin). The
// person's own "Apply now" is their client's, with no server call.
func (f *Facade) RequestCaptionRejoin(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	if req.UserID == "" || req.UserID == caller.UserID {
		return nil, fmt.Errorf("%w: apply your own caption by rejoining", ErrBadRequest)
	}
	return f.decideCaption(ctx, caller, req, ShowCaptions.RequestRejoin)
}
