// Package showclock4askstage holds a video show's timing rules (askstage
// spec show-length-limit, Part 1, approved 2026-11-16; backstage
// docs/askstage/VIDEO_ROOM_BUILD_PLAN.md, slice 9) as pure functions of the
// show's planned time, its go-live time and its extensions. It stores and
// reads nothing: where the go-live time and the extensions are kept is
// storage screen item 6 (not approved), the daily count is item 4, and
// moving the room's close is Meetingus slice 5 (storage item 3). The callers
// that need those are not built yet.
package showclock4askstage

import (
	"errors"
	"time"

	"github.com/sneat-co/askstage/backend/const4askstage"
)

// The rules.
const (
	// RoomOpensBefore: the room opens 30 minutes before the planned time.
	RoomOpensBefore = const4askstage.StartLiveWindowMinutes * time.Minute
	// NotLiveCloseAfter: a show not live 60 minutes after the planned time
	// closes its room and can no longer go live.
	NotLiveCloseAfter = 60 * time.Minute
	// IncludedLimit is the live time every price level includes.
	IncludedLimit = 2 * time.Hour
	// ExtensionStep is the live time one paid extension adds.
	ExtensionStep = 30 * time.Minute
	// MaxLimit is the most live time with extensions.
	MaxLimit = 4 * time.Hour
	// MaxExtensions follows from MaxLimit: (4 h − 2 h) / 30 min.
	MaxExtensions = int((MaxLimit - IncludedLimit) / ExtensionStep)
	// WrapUp runs after the limit, then the stream stops and everyone is
	// disconnected.
	WrapUp = 2 * time.Minute
	// FirstWarning and SecondWarning are before the limit.
	FirstWarning  = 10 * time.Minute
	SecondWarning = 2 * time.Minute
	// HostAbsenceLimit is the consecutive live time without a host or a
	// co-host holding the host role before the show ends (REQ idle-rules).
	HostAbsenceLimit = 10 * time.Minute
	// MaxVideoShowsPerDay is the per-Space guard (REQ per-day-guard), per
	// UTC day (owner question Q4's default).
	MaxVideoShowsPerDay = 3
)

// ErrInvalidClock: a ShowClock that breaks the rules.
var ErrInvalidClock = errors.New("askstage: invalid show clock")

// ShowClock is one video show's timing: its planned time, when it went live
// (zero while not live), and how many extensions were accepted.
type ShowClock struct {
	Planned    time.Time
	LiveAt     time.Time
	Extensions int
}

// Validate checks whole-second times, a go-live inside the go-live window,
// and 0..MaxExtensions extensions, none before go-live.
func (c ShowClock) Validate() error {
	switch {
	case c.Planned.IsZero() || c.Planned.Nanosecond() != 0 || c.LiveAt.Nanosecond() != 0,
		c.Extensions < 0 || c.Extensions > MaxExtensions,
		c.LiveAt.IsZero() && c.Extensions != 0,
		!c.LiveAt.IsZero() && (c.LiveAt.Before(c.OpensAt()) || !c.LiveAt.Before(c.goLiveDeadline())):
		return ErrInvalidClock
	}
	return nil
}

// OpensAt is when the room opens.
func (c ShowClock) OpensAt() time.Time { return c.Planned.Add(-RoomOpensBefore) }

func (c ShowClock) goLiveDeadline() time.Time { return c.Planned.Add(NotLiveCloseAfter) }

func (c ShowClock) live() bool { return !c.LiveAt.IsZero() }

// CanGoLive reports whether a show not yet live may go live at now.
func (c ShowClock) CanGoLive(now time.Time) bool {
	return !c.live() && !now.Before(c.OpensAt()) && now.Before(c.goLiveDeadline())
}

// Limit is the granted live time.
func (c ShowClock) Limit() time.Duration {
	return IncludedLimit + time.Duration(c.Extensions)*ExtensionStep
}

// LimitAt is when the live time ends (zero while not live).
func (c ShowClock) LimitAt() time.Time {
	if !c.live() {
		return time.Time{}
	}
	return c.LiveAt.Add(c.Limit())
}

// ClosesAt is when the room closes: the not-live close before go-live, else
// the limit plus the wrap-up.
func (c ShowClock) ClosesAt() time.Time {
	if !c.live() {
		return c.goLiveDeadline()
	}
	return c.LimitAt().Add(WrapUp)
}

// StreamMaxDuration is the provider-side bound of the show's stream: the
// granted limit plus the wrap-up (C5), never more.
func (c ShowClock) StreamMaxDuration() time.Duration { return c.Limit() + WrapUp }

func (c ShowClock) liveBeforeLimit(now time.Time) bool {
	return c.live() && !now.Before(c.LiveAt) && now.Before(c.LimitAt())
}

// CanExtend reports whether the show is live and below its extension cap at now.
func (c ShowClock) CanExtend(now time.Time) bool {
	return c.liveBeforeLimit(now) && c.Limit() < MaxLimit
}

// Phase is where a show is in its timeline.
type Phase string

const (
	PhaseClosed        Phase = "closed"         // before the room opens
	PhaseOpen          Phase = "open"           // the room is open, not live
	PhaseLive          Phase = "live"           // live, no warning yet
	PhaseFirstWarning  Phase = "first_warning"  // 10 minutes or less left
	PhaseSecondWarning Phase = "second_warning" // 2 minutes or less left
	PhaseWrapUp        Phase = "wrap_up"        // past the limit, in the wrap-up
	PhaseOver          Phase = "over"           // the room must be closed
)

// Phase is the show's phase at now.
func (c ShowClock) Phase(now time.Time) Phase {
	switch {
	case now.Before(c.OpensAt()):
		return PhaseClosed
	case !c.live() && now.Before(c.goLiveDeadline()), c.live() && now.Before(c.LiveAt):
		return PhaseOpen
	case !c.live():
		return PhaseOver
	}
	switch left := c.LimitAt().Sub(now); {
	case left > FirstWarning:
		return PhaseLive
	case left > SecondWarning:
		return PhaseFirstWarning
	case left > 0:
		return PhaseSecondWarning
	case now.Before(c.ClosesAt()):
		return PhaseWrapUp
	}
	return PhaseOver
}

// HostAbsenceEnds reports whether absence ends the live show at now.
// The caller supplies the start of confirmed absence for all people holding
// the host role, or zero while that absence is unconfirmed. Pre-live time
// does not count.
func (c ShowClock) HostAbsenceEnds(absentSince, now time.Time) bool {
	if absentSince.IsZero() || !c.liveBeforeLimit(now) {
		return false
	}
	if absentSince.Before(c.LiveAt) {
		absentSince = c.LiveAt
	}
	return now.Sub(absentSince) >= HostAbsenceLimit
}

// DayKey is the UTC day a go-live counts on, "2006-01-02".
func DayKey(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// VideoShowAllowed reports whether a Space that already went live with
// showsToday video shows on this day may go live with another.
func VideoShowAllowed(showsToday int) bool {
	return showsToday >= 0 && showsToday < MaxVideoShowsPerDay
}
