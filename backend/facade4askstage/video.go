package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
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

// A streamer opts into receiving a second destination. An older host driver
// must refuse a two-destination start before the show goes live.
type simulcastCapability interface {
	ValidateSimulcast(first, second StreamTarget) error
}

// validateVideoTargets accepts no destination at all (L35: go live without
// streaming), one, or two distinct ones. A second without a first is refused.
func validateVideoTargets(first, second *StreamTarget, streamer ShowStreamer) error {
	if first == nil {
		if second != nil {
			return fmt.Errorf("%w: %w", ErrBadRequest, errStreamTarget)
		}
		return nil
	}
	if err := first.Validate(); err != nil {
		return err
	}
	if second == nil {
		return nil
	}
	if err := second.Validate(); err != nil {
		return err
	}
	if first.endpointIdentity() == second.endpointIdentity() {
		return fmt.Errorf("%w: %w", ErrBadRequest, errStreamTarget)
	}
	supported, ok := streamer.(simulcastCapability)
	if !ok {
		return ErrRoomUnavailable
	}
	return supported.ValidateSimulcast(*first, *second)
}

// endpointIdentity is called only after Validate. Scheme and hostname are
// case-insensitive, while the ingest path and stream key must retain case.
func (t StreamTarget) endpointIdentity() string {
	u, _ := url.Parse(t.URL)
	u.Host = strings.ToLower(u.Host)
	return strings.TrimRight(u.String(), "/") + "/" + t.Key
}

// VideoStream is one stream start: where, for how long at most (the granted
// limit plus the wrap-up, C5) and the on-stream mark (D7).
type VideoStream struct {
	Target       StreamTarget
	SecondTarget *StreamTarget
	MaxDuration  time.Duration
	Overlay      string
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
// A nil Target goes live without streaming (L35, stream.mode "none").
type VideoStartRequest struct {
	ShowRequest
	Target       *StreamTarget
	SecondTarget *StreamTarget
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
		if err := validateVideoTargets(req.Target, req.SecondTarget, f.streamer); err != nil {
			return err
		}
		if f.showEntries == nil {
			return ErrCalendarUnavailable
		}
		if f.showRoom == nil || (req.Target != nil && f.streamer == nil) {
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
	err = f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *paymentus.DirectChargeFundingRequest) error {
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
		if err := f.videoPurchaseGate(ctx, tx, show, s, approved); err != nil {
			return err
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		if approved != nil && (entry.ID != show.ShowID || entry.Canceled) {
			return ErrInvalidState
		}
		if s.Kind != dbo4askstage.ShowKind || s.StampID == "" {
			return ErrInvalidState
		}
		if s.IsDemo() && req.SecondTarget != nil {
			return fmt.Errorf("%w: a demo streams to at most one destination", ErrBadRequest) // L38
		}
		if f.purchasedVideo(show, s) {
			if err := f.purchasedShows.CheckReserved(ctx, tx, show, entry.Start); err != nil {
				return err
			}
		}
		clock = showclock4askstage.ShowClock{Planned: entry.Start.UTC().Truncate(time.Second), Demo: s.IsDemo()}
		if s.State == dbo4askstage.ShowStateLive && s.LiveAt != nil {
			clock.LiveAt, clock.Extensions = s.LiveAt.UTC(), s.Extensions
			p = publishedShow(show, s, entry)
			return nil
		}
		mode := dbo4askstage.StreamModeNone
		if req.Target != nil {
			mode = dbo4askstage.StreamModeRTMP
		}
		now := f.clock().Truncate(time.Second)
		if s.State != dbo4askstage.ShowStateScheduled || entry.Canceled || !clock.CanGoLive(now) {
			return ErrInvalidState
		}
		if s.IsDemo() && s.DemoClaimID == "" {
			return ErrRoomNotOpen // Go live requires the demo's claim: its room was opened (L39)
		}
		if err := f.checkDemoPlanCaps(ctx, tx, show, s); err != nil {
			return err // still within the demo's co-host and viewer caps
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
		if s.Stream == nil {
			s.Stream = &dbo4askstage.ShowStream{}
		}
		s.Stream.Mode = mode
		if err := write(ctx, tx, dal4askstage.NewShowKey(show), set(s.State, dbo4askstage.FieldState), set(now, dbo4askstage.FieldLiveAt),
			set(s.GrantedMinutes, dbo4askstage.FieldGrantedMinutes), set(0, dbo4askstage.FieldExtensions),
			set(closes, dbo4askstage.FieldSweepAt), set(mode, dbo4askstage.FieldStream, dbo4askstage.FieldMode)); err != nil {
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
	// The stored mode rules a repeat: a none show never starts a stream, and
	// a repeat without a destination never touches a running one (L35).
	if s.StreamMode() == dbo4askstage.StreamModeNone || req.Target == nil {
		withDemoCaps(p, s)
		return p, nil
	}
	original := s
	s, p, err = f.videoDispatchSnapshot(ctx, caller, show, clock)
	if err != nil {
		return nil, err
	}
	if !sameVideoStart(s, original) {
		return nil, ErrInvalidState
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stream := VideoStream{Target: *req.Target, SecondTarget: req.SecondTarget, MaxDuration: clock.StreamMaxDuration(), Overlay: streamMark(s.Code, s.Channel)}
	startErr := f.streamer.StartStream(ctx, show, stream)
	// Provider errors can follow a successful remote start. Reconcile after
	// either reply, even when the organizer disconnected during the call.
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
	defer cancel()
	terminal, verifyErr := f.verifyVideoStartResult(verify, show, s, startErr != nil)
	if verifyErr != nil {
		if startErr != nil {
			return nil, errors.Join(ErrStreamFailed, verifyErr)
		}
		return nil, verifyErr
	}
	if terminal {
		if err := f.stopLateVideo(verify, show, s); err != nil {
			return nil, errors.Join(ErrInvalidState, err)
		}
		return nil, ErrInvalidState
	}
	if startErr != nil {
		return nil, ErrStreamFailed
	}
	withDemoCaps(p, s)
	return p, nil
}

const endStreamStopTimeout = 10 * time.Second

// endVideo requests canonical terminal room cleanup and independently stops
// the stream. Each gets its own fresh bounded cleanup context. Caller holds
// videoOps and reports returned failures only after releasing that lock.
func (f *Facade) endVideo(ctx context.Context, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) []error {
	if s.LevelKind() != dbo4askstage.LevelVideo {
		return nil
	}
	noAllocatedRoom := false
	roomErr := ErrRoomUnavailable
	if f.terminalRoom != nil {
		roomCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
		outcome, err := f.terminalRoom.CloseTerminalRoom(roomCtx, show)
		cancel()
		roomErr = err
		if roomErr == nil {
			roomErr = outcome.Validate()
			noAllocatedRoom = roomErr == nil && outcome.State == TerminalNoAllocatedRoom
		}
		if roomErr == nil && outcome.State == TerminalCleanupPending {
			roomErr = ErrRoomCleanupPending
		}
	}
	var stopErr error
	// A show live without a stream, or a demo that never went live, has
	// nothing to stop (L35, L40); skipping the stop also skips the driver's
	// location recovery.
	if f.streamer != nil && s.StreamMode() != dbo4askstage.StreamModeNone && s.LiveAt != nil {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
		stopErr = f.stopTerminalStream(stopCtx, show, noAllocatedRoom)
		cancel()
	}
	var failures []error
	claimCtx, cancelClaim := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
	claimErr := f.completeDemoClaim(claimCtx, show, s)
	cancelClaim()
	for _, err := range []error{stopErr, roomErr, claimErr} {
		if err != nil {
			failures = append(failures, err)
		}
	}
	return failures
}

// A fresh coordinator has no process-local stream entries. A verified terminal
// room or an unknown room outcome requires the owning driver to recover the
// original persisted room epochs. The explicit no-room result still permits
// cleanup of any existing in-process obligation without requiring a locator.
func (f *Facade) stopTerminalStream(ctx context.Context, show dal4askstage.ShowRef, noAllocatedRoom bool) error {
	if !noAllocatedRoom {
		if recovery, ok := f.streamer.(interface {
			RecoverKnownLocation(context.Context, dal4askstage.ShowRef) error
		}); ok {
			return recovery.RecoverKnownLocation(ctx, show)
		}
	}
	return f.streamer.StopStream(ctx, show)
}
