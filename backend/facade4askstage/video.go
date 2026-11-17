package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
)

// Video go-live and End (backstage docs/askstage/VIDEO_ROOM_BUILD_PLAN.md,
// slice 11), with the owner's answers of 2026-11-16: unpaid video shows only
// in founder test Spaces (Q8; a paid show waits for Paymentus, G5), the four
// timing fields on the show (storage item 6), an open room's close moved by
// Meetingus (item 3). The ports are the host's; the stream calls are
// PROVISIONAL until the provider test (G13). Not built here: extensions
// (paid, G5; an extension restarts the stream, Q3), the 3-a-day guard record
// (item 4: its path is defined in sneat-datatug first), host absence on the
// sweep.

// MaxStreamTargetBytes bounds the ingest URL and the stream key.
const MaxStreamTargetBytes = 512

// StreamErrorStart is the stream's LastError after a failed start.
const StreamErrorStart = "start_failed"

var (
	// ErrStreamFailed: the stream did not start; the show is live and a
	// repeat of StartVideoShow tries again.
	ErrStreamFailed = errors.New("askstage: the stream did not start")
	errStreamTarget = errors.New("askstage: the stream target is not valid")
)

// StreamTarget is the creator's RTMP ingest URL and stream key, sent with
// the go-live and never stored or logged.
type StreamTarget struct {
	URL string
	Key string
}

const redactedTarget = "[redacted stream target]"

// Format keeps the target out of every fmt verb.
func (StreamTarget) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redactedTarget)) }

// LogValue keeps the target out of log/slog.
func (StreamTarget) LogValue() slog.Value { return slog.StringValue(redactedTarget) }

// Validate checks an rtmp or rtmps URL with a host and a key, each at most
// MaxStreamTargetBytes. The error never carries either value.
func (t StreamTarget) Validate() error {
	u, err := url.Parse(t.URL)
	if err != nil || (u.Scheme != "rtmp" && u.Scheme != "rtmps") || u.Host == "" || t.Key == "" ||
		len(t.URL) > MaxStreamTargetBytes || len(t.Key) > MaxStreamTargetBytes {
		return fmt.Errorf("%w: %w", ErrBadRequest, errStreamTarget)
	}
	return nil
}

// VideoStream is one stream start: where, for how long at most (the granted
// limit plus the wrap-up, C5) and the on-stream mark (D7).
type VideoStream struct {
	Target      StreamTarget
	MaxDuration time.Duration
	Overlay     string
}

// ShowRoom moves a show's room close (the host: Meetingus RoomTiming).
type ShowRoom interface {
	SetRoomClose(ctx context.Context, show dal4askstage.ShowRef, closesAt time.Time) error
}

// ShowStreamer starts and stops a show's stream (the host: Meetingus
// LiveStreamer). PROVISIONAL until the provider test.
type ShowStreamer interface {
	StartStream(ctx context.Context, show dal4askstage.ShowRef, s VideoStream) error
	StopStream(ctx context.Context, show dal4askstage.ShowRef) error
}

// VideoStartRequest is a video go-live: the show and the creator's target.
type VideoStartRequest struct {
	ShowRequest
	Target StreamTarget
}

func (f *Facade) unpaidVideo(space coretypes.SpaceID) bool {
	return slices.Contains(f.unpaidVideoSpaces, space)
}

// streamMark is D7's mark: "🎙️ AskStage.tv/{code}  @{handle}".
func streamMark(code string, ch *dbo4askstage.ShowChannel) string {
	mark := "🎙️ AskStage.tv/" + code
	if ch != nil && ch.Handle != "" {
		mark += "  @" + ch.Handle
	}
	return mark
}

// StartVideoShow makes a scheduled unpaid video show live, for the Space's
// owner or admins, inside the go-live window (C2). One transaction writes
// the stamp's live state and the show's state, liveAt, grantedMinutes (the
// included 120), extensions (0) and sweepAt (the room's close). Then the
// room's close is set (go-live + limit + wrap-up) and only then the stream
// started, bounded by the granted limit + wrap-up. A show already live
// writes nothing and applies both again (absolute values), so a repeat is
// the retry after a port failure. A stream failure is kept on the show
// (stream.lastError) and answered ErrStreamFailed.
func (f *Facade) StartVideoShow(ctx context.Context, caller Caller, req VideoStartRequest) (*PlannedShow, error) {
	if err := checkSpaceID(req.SpaceID); err != nil {
		return nil, err
	}
	show := dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID}
	// Acquire before any role lookup; an authorization made while waiting could
	// otherwise be stale by the time this operation begins.
	unlock, err := f.videoOps.acquire(ctx, show)
	if err != nil {
		return nil, err
	}
	defer unlock()
	configured := f.roomMemberAccess != nil
	if configured {
		if caller.UserID == "" || !validShowID(req.ShowID) {
			return nil, ErrShowNotFound
		}
	} else {
		if show, err = f.planShow(ctx, caller, req.ShowRequest); err != nil {
			return nil, err
		}
	}
	checkPorts := func() error {
		if err := req.Target.Validate(); err != nil {
			return err
		}
		if f.showEntries == nil {
			return ErrCalendarUnavailable
		}
		if f.showRoom == nil || f.streamer == nil {
			return ErrRoomUnavailable
		}
		return nil
	}
	if !configured {
		if err := checkPorts(); err != nil {
			return nil, err
		}
	}
	var p *PlannedShow
	var clock showclock4askstage.ShowClock
	var s *dbo4askstage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if configured {
			if err := f.videoStartAuthority(ctx, tx, show, caller); err != nil {
				return err
			}
			if err := checkPorts(); err != nil {
				return err
			}
		}
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		if s.LevelKind() != dbo4askstage.LevelVideo || s.Charge != nil || !f.unpaidVideo(show.SpaceID) {
			return ErrVideoNotAvailable
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		clock = showclock4askstage.ShowClock{Planned: entry.Start.UTC().Truncate(time.Second)}
		if s.State == dbo4askstage.ShowStateLive && s.LiveAt != nil {
			clock.LiveAt, clock.Extensions = s.LiveAt.UTC(), s.Extensions
			p = publishedShow(show, s, entry)
			return nil
		}
		now := f.clock().Truncate(time.Second)
		if s.State != dbo4askstage.ShowStateScheduled || entry.Canceled || !clock.CanGoLive(now) {
			return ErrInvalidState
		}
		o, oRec, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		openUpdates, err := bump(ctx, tx, o, now, false, set(dbo4askstage.StampLive, dbo4askstage.FieldState))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		clock.LiveAt = now
		closes := clock.ClosesAt()
		s.State, s.LiveAt, s.GrantedMinutes, s.Extensions, s.SweepAt = dbo4askstage.ShowStateLive, &now, int(clock.Limit()/time.Minute), 0, &closes
		if err := write(ctx, tx, dal4askstage.NewShowKey(show), set(s.State, dbo4askstage.FieldState), set(now, dbo4askstage.FieldLiveAt),
			set(s.GrantedMinutes, dbo4askstage.FieldGrantedMinutes), set(0, dbo4askstage.FieldExtensions),
			set(closes, dbo4askstage.FieldSweepAt)); err != nil {
			return err
		}
		p = publishedShow(show, s, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := f.showRoom.SetRoomClose(ctx, show, clock.ClosesAt()); err != nil {
		return nil, err
	}
	s, p, err = f.videoDispatchSnapshot(ctx, caller, show, clock)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stream := VideoStream{Target: req.Target, MaxDuration: clock.StreamMaxDuration(), Overlay: streamMark(s.Code, s.Channel)}
	if err := f.streamer.StartStream(ctx, show, stream); err != nil {
		if werr := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return write(ctx, tx, dal4askstage.NewShowKey(show), set(dbo4askstage.ShowStream{LastError: StreamErrorStart}, dbo4askstage.FieldStream))
		}); werr != nil {
			return nil, errors.Join(ErrStreamFailed, werr)
		}
		return nil, ErrStreamFailed
	}
	return p, nil
}

var errTerminalRoomCloseUnconfirmed = errors.New("askstage: terminal room close cannot be confirmed through retime")

const endStreamStopTimeout = 10 * time.Second

// endVideo requests a room retime first while the deadline derived from the
// stored end is still future. It then attempts the stream stop on every End.
// Stream stop gets a fresh cleanup budget even if the request was canceled.
// The caller reports individual failures after both attempts and unlocking.
// Caller holds videoOps; reporting runs only after the caller releases it.
func (f *Facade) endVideo(ctx context.Context, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) []error {
	if s.LevelKind() != dbo4askstage.LevelVideo {
		return nil
	}
	var roomErr error
	if f.showRoom != nil {
		roomErr = errTerminalRoomCloseUnconfirmed
		if s.EndedAt != nil {
			closesAt := s.EndedAt.Truncate(time.Second).Add(2 * time.Second)
			if closesAt.After(f.clock()) {
				roomErr = f.showRoom.SetRoomClose(ctx, show, closesAt)
			}
		}
	}
	var stopErr error
	if f.streamer != nil {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
		stopErr = f.streamer.StopStream(stopCtx, show)
		cancel()
	}
	var failures []error
	for _, err := range []error{stopErr, roomErr} {
		if err != nil {
			failures = append(failures, err)
		}
	}
	return failures
}
