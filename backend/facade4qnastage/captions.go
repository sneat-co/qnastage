// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/meetingus/backend/contract4meetingus"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// Tile captions (studio-show-design A8; rulings R4b–R4e, AP-5). One line
// ("Alex T - Founder of QnAStage.tv", at most 48 runes) under a person's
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
// QnAStage reaches them through the ShowCaptions port, which the sneat-go
// host binds. QnAStage owns who may act: the participant on their own line
// (self), the show's host, co-host or moderator on anyone's (moderator),
// except that a moderator never changes a host's or co-host's line and only
// a host or co-host asks for a rejoin. Only on-air-capable people (a host,
// guest or speaker) have a caption to change. Lines follow Meetingus's one
// line rule (contract4meetingus ValidLine), so both sides refuse the same input.

// MaxCaptionRunes bounds a caption line, in grapheme clusters
// (user-perceived characters): Meetingus's MaxCaptionLine.
const MaxCaptionRunes = contract4meetingus.MaxCaptionLine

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
	ErrCaptionNotFound = errors.New("qnastage: no caption for this person on this show")
	// ErrCaptionsUnavailable: no caption store is bound.
	ErrCaptionsUnavailable = errors.New("qnastage: captions are not available")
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
// sneat-go host). It answers ErrCaptionNotFound for a person without one,
// ErrStale (or Meetingus's ErrCaptionStale) for a revision that is not the
// stored one, and may pass Meetingus's ErrCaptionTransition (answered as
// ErrInvalidState) and ErrCaptionInvalid (ErrBadRequest) through; any other
// error is answered as unavailable. List answers the STORED captions only
// (an attendee who never got one is left out; the facade also drops any
// entry with no state or rev).
type ShowCaptions interface {
	Get(ctx context.Context, show dal4qnastage.ShowRef, userID string) (Caption, error)
	List(ctx context.Context, show dal4qnastage.ShowRef) ([]Caption, error)
	Set(ctx context.Context, show dal4qnastage.ShowRef, c CaptionChange) (Caption, error)
	Accept(ctx context.Context, show dal4qnastage.ShowRef, d CaptionDecision) (Caption, error)
	Reject(ctx context.Context, show dal4qnastage.ShowRef, d CaptionDecision) (Caption, error)
	// RequestRejoin marks the moderator's "Apply now": the person's client
	// sees RejoinRequestedAt in its next read and reconnects itself.
	RequestRejoin(ctx context.Context, show dal4qnastage.ShowRef, d CaptionDecision) (Caption, error)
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

// CaptionRow is one caption with what the UI needs to offer the right
// controls: Mine (the caller's own caption: they answer it as the person,
// and Apply now is their own rejoin), OnAir (on-air capable: a host, guest
// or speaker, the only people with a caption to change), OnStream (on the
// picture now: a host, or a guest on stage with broadcast consent; only they
// may be featured), Host (a host or co-host: a moderator does not change
// their line) and Featured (their caption is the lower third now).
type CaptionRow struct {
	Caption
	Mine     bool `json:"mine,omitempty"`
	OnAir    bool `json:"onAir,omitempty"`
	OnStream bool `json:"onStream,omitempty"`
	Host     bool `json:"host,omitempty"`
	Featured bool `json:"featured,omitempty"`
}

// onAirKinds are the room kinds that may be on the picture, so their
// caption matters: a host, an invited guest, a call-in speaker. A moderator
// or organizer works backstage; a viewer only watches.
var onAirKinds = []string{RoomKindHost, RoomKindGuest, RoomKindSpeaker}

// CaptionLine trims a line and checks it with Meetingus's line rule
// (contract4meetingus.ValidLine): NFC, one line, no control or format characters,
// at least one letter or digit, at most MaxCaptionRunes grapheme clusters.
func CaptionLine(line string) (string, error) {
	line = contract4meetingus.NormalizeLine(strings.TrimSpace(line))
	if !contract4meetingus.ValidLine(line, MaxCaptionRunes) {
		return "", fmt.Errorf("%w: a caption is one line of 1 to %d characters", ErrBadRequest, MaxCaptionRunes)
	}
	return line, nil
}

// DefaultCaption is the caption a person starts with (R4b): their display
// title, else their user ID, made a valid line and cut on a grapheme
// boundary (contract4meetingus.SanitizeLine); "" when neither gives one.
func DefaultCaption(title, userID string) string {
	if line := contract4meetingus.SanitizeLine(title, MaxCaptionRunes); line != "" {
		return line
	}
	return contract4meetingus.SanitizeLine(userID, MaxCaptionRunes)
}

// defaultCaption reads the user's title through the port (best effort: a
// failed read falls back to the user ID, it never blocks room entry).
func (f *Facade) defaultCaption(ctx context.Context, userID string) string {
	title := ""
	if t, err := f.userTitles.UserTitle(ctx, userID); err == nil {
		title = t
	}
	return DefaultCaption(title, userID)
}

// captionPerson is what a person's room entry says about their caption:
// onAir (a host, guest or speaker) and onStream (on the picture now: a host
// on the stage, or a guest on the stage with broadcast consent "yes"). A
// call-in speaker on air is never onStream (not featured, not on the show
// page's list): the safe direction, until a later change adds them.
type captionPerson struct{ onAir, onStream bool }

// captionPeople classifies userIDs in one read-only transaction: each
// person's room entry decision, and the stage (read once, only for a host
// or guest) with an on-stage guest's broadcast consent. Without the stage
// port nobody is onStream.
func (f *Facade) captionPeople(ctx context.Context, show dal4qnastage.ShowRef, userIDs []string) (map[string]captionPerson, error) {
	out := make(map[string]captionPerson, len(userIDs))
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		clear(out)
		var stage *CallInTurnStage
		for _, uid := range userIDs {
			d, err := f.roomEntry(ctx, tx, show, uid, true)
			if err != nil {
				return err
			}
			p := captionPerson{onAir: d.Allowed && slices.Contains(onAirKinds, d.Kind)}
			host, guest := d.Allowed && d.Kind == RoomKindHost, d.Allowed && d.Kind == RoomKindGuest && f.broadcastWithdrawal != nil
			if (host || guest) && f.callInTurns != nil {
				if stage == nil {
					st, err := f.readStage(ctx, tx, show)
					if err != nil {
						return err
					}
					stage = &st
				}
				p.onStream = host && slices.Contains(stage.OnAir, uid)
				if guest && slices.Contains(stage.OnAir, uid) {
					b, err := f.guestBroadcast(ctx, tx, show, uid)
					if err != nil {
						return err
					}
					p.onStream = b == GuestBroadcastYes
				}
			}
			out[uid] = p
		}
		return nil
	})
	return out, err
}

// captionPersonOf is captionPeople for one person.
func (f *Facade) captionPersonOf(ctx context.Context, show dal4qnastage.ShowRef, userID string) (captionPerson, error) {
	people, err := f.captionPeople(ctx, show, []string{userID})
	return people[userID], err
}

// isHostLevel reports whether userID is a host (or co-host, or organiser)
// of the show. Without both role ports it cannot tell, and answers true:
// the moderator-write check then fails closed.
func (f *Facade) isHostLevel(ctx context.Context, show dal4qnastage.ShowRef, userID string) (bool, error) {
	if f.roles == nil || f.spaceRoles == nil {
		return true, nil
	}
	err := f.authorize(ctx, show, Caller{UserID: userID}, levelHost)
	if errors.Is(err, ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}

// captionCall is who acts on whose caption: the caller on their own (self),
// or the show's staff at level on someone else's (moderator).
type captionCall struct {
	show   dal4qnastage.ShowRef
	userID string
	actor  string
	level  staffLevel
}

// captionActor resolves the show and who acts: the caller on their own
// caption (self), or the show's host, co-host or moderator on anyone's.
func (f *Facade) captionActor(ctx context.Context, caller Caller, req CaptionRequest) (captionCall, error) {
	if err := signedIn(caller); err != nil {
		return captionCall{}, err
	}
	if f.captions == nil {
		return captionCall{}, ErrCaptionsUnavailable
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return captionCall{}, err
	}
	if req.UserID == "" || req.UserID == caller.UserID {
		return captionCall{show: show, userID: caller.UserID, actor: CaptionActorSelf}, nil
	}
	if !callInID.MatchString(req.UserID) {
		return captionCall{}, fmt.Errorf("%w: userID is not valid", ErrBadRequest)
	}
	level, err := f.staffLevelOf(ctx, show, caller)
	if err != nil {
		return captionCall{}, err
	}
	return captionCall{show: show, userID: req.UserID, actor: CaptionActorModerator, level: level}, nil
}

// captionWriter is captionActor for a change (op), with the write rules:
// the staff act at need or above, and a moderator never on a host's or
// co-host's line; the person must be on-air capable (whoever acts); one
// caption change a second per caller (the action limiter).
func (f *Facade) captionWriter(ctx context.Context, caller Caller, req CaptionRequest, op string, need staffLevel) (captionCall, error) {
	c, err := f.captionActor(ctx, caller, req)
	if err != nil {
		return captionCall{}, err
	}
	if c.actor == CaptionActorModerator {
		if c.level < need {
			return captionCall{}, ErrForbidden
		}
		if c.level < levelHost {
			host, err := f.isHostLevel(ctx, c.show, c.userID)
			if err != nil {
				return captionCall{}, err
			}
			if host {
				return captionCall{}, fmt.Errorf("%w: a moderator does not change a host's caption", ErrForbidden)
			}
		}
	}
	p, err := f.captionPersonOf(ctx, c.show, c.userID)
	if err != nil {
		return captionCall{}, err
	}
	if !p.onAir {
		return captionCall{}, fmt.Errorf("%w: only a host, guest or speaker has a caption", ErrForbidden)
	}
	if err := f.limiter.allow(caller.UserID, actionToken(c.show, "caption-"+op, c.userID, req.Line, strconv.Itoa(req.Rev)), f.clock()); err != nil {
		return captionCall{}, err
	}
	return c, nil
}

// captionPortError keeps the port's known refusals (QnAStage's, or
// Meetingus's own caption errors passed through) and hides the rest: a
// stale rev is ErrStale, an action the caption's state does not allow
// ErrInvalidState, an invalid line ErrBadRequest.
func captionPortError(err error) error {
	for _, known := range []struct{ in, out error }{
		{ErrCaptionNotFound, ErrCaptionNotFound},
		{ErrStale, ErrStale},
		{contract4meetingus.ErrCaptionStale, ErrStale},
		{contract4meetingus.ErrCaptionTransition, ErrInvalidState},
		{contract4meetingus.ErrCaptionInvalid, ErrBadRequest},
		{ErrBadRequest, ErrBadRequest},
		{context.Canceled, ErrTryAgain},
		{context.DeadlineExceeded, ErrTryAgain},
	} {
		if errors.Is(err, known.in) {
			return known.out
		}
	}
	return ErrCaptionsUnavailable
}

// ShowCaption answers one person's caption: the caller's own, or (for the
// show's staff) anyone's, with whether they are on air and on the stream.
func (f *Facade) ShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*CaptionRow, error) {
	c, err := f.captionActor(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	got, err := f.captions.Get(ctx, c.show, c.userID)
	if err != nil {
		return nil, captionPortError(err)
	}
	p, err := f.captionPersonOf(ctx, c.show, c.userID)
	if err != nil {
		return nil, err
	}
	return &CaptionRow{Caption: got, Mine: c.userID == caller.UserID, OnAir: p.onAir, OnStream: p.onStream}, nil
}

// storedCaption: the port answered a caption that exists (a person who
// never got one has no state and no rev).
func storedCaption(c Caption) bool { return c.Rev > 0 && c.State != "" }

// ShowCaptionsByCode lists every stored caption, for the show's staff, each
// with whether it is the caller's, its person is on air or on the stream,
// is a host or co-host, and is featured. People are classified in one
// read-only transaction with one stage read; the host-level check is one
// role read per row (the role port answers one user at a time). A featured
// person no longer on the stream (off stage, consent withdrawn, role gone)
// has the lower third hidden here, so it drops on the Studio's next refresh.
func (f *Facade) ShowCaptionsByCode(ctx context.Context, caller Caller, code string) ([]CaptionRow, error) {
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
	list = slices.DeleteFunc(list, func(c Caption) bool { return !storedCaption(c) })
	uids := make([]string, len(list))
	for i, c := range list {
		uids[i] = c.UserID
	}
	people, err := f.captionPeople(ctx, show, uids)
	if err != nil {
		return nil, err
	}
	featured := f.banners.get(show)
	stillFeatured := false
	rows := make([]CaptionRow, 0, len(list))
	for _, c := range list {
		p := people[c.UserID]
		row := CaptionRow{Caption: c, Mine: c.UserID == caller.UserID, OnAir: p.onAir, OnStream: p.onStream}
		if row.Host, err = f.isHostLevel(ctx, show, c.UserID); err != nil {
			return nil, err
		}
		if featured != "" && c.UserID == featured && p.onStream {
			row.Featured, stillFeatured = true, true
		}
		rows = append(rows, row)
	}
	if featured != "" && !stillFeatured {
		f.dropBanner(ctx, show, featured)
	}
	return rows, nil
}

// SetShowCaption proposes a line: the participant's own, or a moderator's
// for them (which wins unless they reject it).
func (f *Facade) SetShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	line, err := CaptionLine(req.Line)
	if err != nil {
		return nil, err
	}
	req.Line = line
	c, err := f.captionWriter(ctx, caller, req, "set", levelModerator)
	if err != nil {
		return nil, err
	}
	got, err := f.captions.Set(ctx, c.show, CaptionChange{UserID: c.userID, Line: line, Actor: c.actor, ActorUserID: caller.UserID, Rev: req.Rev})
	if err != nil {
		return nil, captionPortError(err)
	}
	return &got, nil
}

// AcceptShowCaption accepts the other side's line (the participant accepts
// the moderator's, or a moderator accepts the participant's).
func (f *Facade) AcceptShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	return f.decideCaption(ctx, caller, req, "accept", levelModerator, ShowCaptions.Accept)
}

// RejectShowCaption rejects the moderator's line, for the participant only
// (a moderator proposes another line instead: 400). A participant who
// rejects it does not enter the room until both agree.
func (f *Facade) RejectShowCaption(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	if req.UserID != "" && req.UserID != caller.UserID {
		return nil, fmt.Errorf("%w: propose another line instead of rejecting theirs", ErrBadRequest)
	}
	return f.decideCaption(ctx, caller, req, "reject", levelModerator, ShowCaptions.Reject)
}

func (f *Facade) decideCaption(ctx context.Context, caller Caller, req CaptionRequest, op string, need staffLevel, decide func(ShowCaptions, context.Context, dal4qnastage.ShowRef, CaptionDecision) (Caption, error)) (*Caption, error) {
	req.Line = ""
	c, err := f.captionWriter(ctx, caller, req, op, need)
	if err != nil {
		return nil, err
	}
	got, err := decide(f.captions, ctx, c.show, CaptionDecision{UserID: c.userID, Actor: c.actor, ActorUserID: caller.UserID, Rev: req.Rev})
	if err != nil {
		return nil, captionPortError(err)
	}
	return &got, nil
}

// RequestCaptionRejoin is the host's or co-host's "Apply now" for someone
// else (R4f: the person or the host decides): their client reconnects once
// it sees a request later than its own join, so the agreed line goes on the
// stream (the stream keeps the name the entry token carried until a
// rejoin). Only for an agreed line (ErrInvalidState otherwise): while the
// person rejects the moderator's line a reconnect would be refused, so a
// request would be a kick. The person's own "Apply now" is their client's,
// with no server call; their client also skips the reconnect when the
// agreed line is the one it joined with.
func (f *Facade) RequestCaptionRejoin(ctx context.Context, caller Caller, req CaptionRequest) (*Caption, error) {
	if req.UserID == "" || req.UserID == caller.UserID {
		return nil, fmt.Errorf("%w: apply your own caption by rejoining", ErrBadRequest)
	}
	req.Line = ""
	c, err := f.captionWriter(ctx, caller, req, "rejoin", levelHost)
	if err != nil {
		return nil, err
	}
	cur, err := f.captions.Get(ctx, c.show, c.userID)
	if err != nil {
		return nil, captionPortError(err)
	}
	if cur.State != CaptionAgreed {
		return nil, fmt.Errorf("%w: Apply now needs an agreed caption", ErrInvalidState)
	}
	got, err := f.captions.RequestRejoin(ctx, c.show, CaptionDecision{UserID: c.userID, Actor: c.actor, ActorUserID: caller.UserID, Rev: req.Rev})
	if err != nil {
		return nil, captionPortError(err)
	}
	return &got, nil
}
