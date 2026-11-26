// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showclock4qnastage"
)

// ShowStreamSynchronizer is a trusted runtime capability, not a public route.
// Implementations must never Update an untracked or cleanup-only stream.
// A dispatched Sync failure must attempt fresh-context Stop and retain any
// unresolved cleanup. The same owning coordinator must supply ShowStreamer.
type ShowStreamSynchronizer interface {
	SyncStream(context.Context, dal4qnastage.ShowRef, string) error
}

// ErrVideoSyncUnresolved means the caller must retain/retry its safety obligation.
// In particular cancellation while waiting for videoOps is not confirmed cleanup.
var ErrVideoSyncUnresolved = errors.New("video synchronization remains unresolved")

// SyncVideoStream revalidates canonical product state under the same local lock
// as Start/End. It grants no caller authority and must not be publicly mounted.
// Failures before dispatch attempt explicit Stop, never an update with stale data.
func (f *Facade) SyncVideoStream(ctx context.Context, show dal4qnastage.ShowRef) error {
	return f.syncVideoStream(ctx, show, nil, nil)
}

// A worker reservation is fenced after videoOps admission and remains fenced
// through canonical reads and provider dispatch, including fail-closed cleanup.
// Lock order stays videoOps -> coordinator operations -> coordinator metadata.
func (f *Facade) syncVideoStream(ctx context.Context, show dal4qnastage.ShowRef, owner *StreamCoordinator, work *streamWork) error {
	if err := validateShow(show); err != nil {
		return err
	}
	release, err := f.videoOps.acquire(ctx, show)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	if work != nil {
		unlock, acquireErr := owner.acquire(ctx)
		if acquireErr != nil {
			return errors.Join(ErrVideoSyncUnresolved, acquireErr)
		}
		defer unlock()
		owner.mu.Lock()
		current := owner.entries[show] == work.entry
		owner.mu.Unlock()
		if !current {
			return nil // retired work cannot touch a replacement reservation
		}
	}
	if work == nil {
		owner, _ = f.videoSynchronizer.(*StreamCoordinator)
	}
	focus := owner != nil && owner.CurrentStreamLayout(show) == StreamLayoutQuestion
	var overlay, question string
	var live *dbo4qnastage.ShowDbo
	noStream := false
	err = f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *paymentus.DirectChargeFundingRequest) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		// A show live without a stream has nothing to update or stop (L35),
		// and needs no calendar, synchronizer or streamer to say so.
		if noStream = s.StreamMode() == dbo4qnastage.StreamModeNone; noStream {
			return nil
		}
		if f.showEntries == nil {
			return ErrCalendarUnavailable
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		if approved != nil && (entry.ID != show.ShowID || entry.Canceled) {
			return ErrInvalidState
		}
		if s.State != dbo4qnastage.ShowStateLive || s.LevelKind() != dbo4qnastage.LevelVideo || s.LiveAt == nil || entry.Canceled {
			return ErrInvalidState
		}
		if err := f.videoPurchaseGate(ctx, tx, show, s, approved); err != nil {
			if errors.Is(err, ErrVideoNotAvailable) {
				return ErrInvalidState
			}
			return err
		}
		clock := showclock4qnastage.ShowClock{Planned: entry.Start.UTC().Truncate(time.Second), LiveAt: s.LiveAt.UTC(), Extensions: s.Extensions, Demo: s.IsDemo()}
		if clock.Planned.IsZero() || clock.LiveAt.IsZero() || clock.LiveAt.Nanosecond() != 0 || clock.Extensions < 0 || clock.Extensions > clock.Limits().MaxExtensions || s.GrantedMinutes != int(clock.Limit()/time.Minute) || !clock.ClosesAt().After(f.clock()) {
			return ErrInvalidState
		}
		overlay, live = streamMark(s.Code, s.Channel), s
		if focus {
			question, err = currentStreamQuestion(ctx, tx, show)
		}
		return err
	})
	if err == nil && noStream {
		return nil
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && f.videoSynchronizer == nil {
		err = ErrRoomUnavailable
	}
	if err != nil {
		if f.streamer == nil {
			return errors.Join(ErrVideoSyncUnresolved, err, ErrRoomUnavailable)
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
		defer cancel()
		var stopErr error
		if work != nil {
			stopErr = owner.stopLocked(cleanup, show)
		} else {
			stopErr = f.streamer.StopStream(cleanup, show)
		}
		if stopErr != nil {
			return errors.Join(ErrVideoSyncUnresolved, err, stopErr)
		}
		return err
	}
	// The coordinator's entries do not survive a restart: the stored show
	// says whether the running stream has a portrait feed.
	vertical := live.Stream != nil && live.Stream.Vertical
	if work != nil {
		owner.setVertical(show, vertical)
		if focus {
			err = owner.setQuestionFocusLocked(ctx, show, question)
		} else {
			err = owner.syncLocked(ctx, show, overlay)
		}
	} else {
		if x, ok := f.videoSynchronizer.(*StreamCoordinator); ok {
			// After a restart this process does not know the running stream:
			// adopt it (the driver resumes its picture, no key is sent). A
			// stream whose last start failed is not running: nothing to adopt.
			if live.Stream == nil || live.Stream.LastError != StreamErrorStart {
				err = x.adopt(ctx, show, streamResume(live, overlay))
			}
			x.setVertical(show, vertical)
		}
		if err == nil {
			if focus {
				err = owner.SetStreamQuestionFocus(ctx, show, question)
			} else {
				err = f.videoSynchronizer.SyncStream(ctx, show, overlay)
			}
		}
	}
	if err == ErrVerticalStreamFailed && vertical { //nolint:errorlint // exactly the bare sentinel
		// Landscape keeps going; the host sees the portrait feed stopped.
		record, cancel := context.WithTimeout(context.WithoutCancel(ctx), endStreamStopTimeout)
		defer cancel()
		_, err = f.recordVertical(record, show, live, true)
	}
	return err
}

// streamResume is a live show's stored picture, for a driver to resume
// after a restart: the stored background URLs (a show live before they were
// stored falls back to its preset, else the default preset), and vertical
// only while its feed has not failed.
func streamResume(s *dbo4qnastage.ShowDbo, mark string) StreamResume {
	r := StreamResume{Mark: mark, Background: presetURLs(DefaultBackgroundPreset)}
	st := s.Stream
	if st == nil {
		return r
	}
	r.Vertical = st.Vertical && st.VerticalStatus != dbo4qnastage.VerticalStatusFailed
	switch {
	case st.BackgroundURLs != nil:
		r.Background = StreamBackgroundURLs{Landscape: st.BackgroundURLs.Landscape, Portrait: st.BackgroundURLs.Portrait}
	case st.Background != nil && st.Background.Preset != "":
		r.Background = presetURLs(st.Background.Preset)
	}
	return r
}
