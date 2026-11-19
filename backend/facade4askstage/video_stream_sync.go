// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// ShowStreamSynchronizer is a trusted runtime capability, not a public route.
// Implementations must never Update an untracked or cleanup-only stream.
// A dispatched Sync failure must attempt fresh-context Stop and retain any
// unresolved cleanup. The same owning coordinator must supply ShowStreamer.
type ShowStreamSynchronizer interface {
	SyncStream(context.Context, dal4askstage.ShowRef, string) error
}

// ErrVideoSyncUnresolved means the caller must retain/retry its safety obligation.
// In particular cancellation while waiting for videoOps is not confirmed cleanup.
var ErrVideoSyncUnresolved = errors.New("video synchronization remains unresolved")

// SyncVideoStream revalidates canonical product state under the same local lock
// as Start/End. It grants no caller authority and must not be publicly mounted.
// Failures before dispatch attempt explicit Stop, never an update with stale data.
func (f *Facade) SyncVideoStream(ctx context.Context, show dal4askstage.ShowRef) error {
	return f.syncVideoStream(ctx, show, nil, nil)
}

// A worker reservation is fenced after videoOps admission and remains fenced
// through canonical reads and provider dispatch, including fail-closed cleanup.
// Lock order stays videoOps -> coordinator operations -> coordinator metadata.
func (f *Facade) syncVideoStream(ctx context.Context, show dal4askstage.ShowRef, owner *StreamCoordinator, work *streamWork) error {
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
	var overlay string
	var live *dbo4askstage.ShowDbo
	noStream := false
	err = f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *paymentus.DirectChargeFundingRequest) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		// A show live without a stream has nothing to update or stop (L35),
		// and needs no calendar, synchronizer or streamer to say so.
		if noStream = s.StreamMode() == dbo4askstage.StreamModeNone; noStream {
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
		if s.State != dbo4askstage.ShowStateLive || s.LevelKind() != dbo4askstage.LevelVideo || s.LiveAt == nil || entry.Canceled {
			return ErrInvalidState
		}
		if err := f.videoPurchaseGate(ctx, tx, show, s, approved); err != nil {
			if errors.Is(err, ErrVideoNotAvailable) {
				return ErrInvalidState
			}
			return err
		}
		clock := showclock4askstage.ShowClock{Planned: entry.Start.UTC().Truncate(time.Second), LiveAt: s.LiveAt.UTC(), Extensions: s.Extensions, Demo: s.IsDemo()}
		if clock.Planned.IsZero() || clock.LiveAt.IsZero() || clock.LiveAt.Nanosecond() != 0 || clock.Extensions < 0 || clock.Extensions > clock.Limits().MaxExtensions || s.GrantedMinutes != int(clock.Limit()/time.Minute) || !clock.ClosesAt().After(f.clock()) {
			return ErrInvalidState
		}
		overlay, live = streamMark(s.Code, s.Channel), s
		return nil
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
		err = owner.syncLocked(ctx, show, overlay)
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
			err = f.videoSynchronizer.SyncStream(ctx, show, overlay)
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

// streamResume is a live show's stored picture, for a driver to resume after
// a restart. A preset's URLs are filled here; a channel's background is left
// to the host, which resolves Choice for Channel through videostreaming.
func streamResume(s *dbo4askstage.ShowDbo, mark string) StreamResume {
	r := StreamResume{Mark: mark}
	if st := s.Stream; st != nil {
		r.Vertical = st.Vertical
		if bg := st.Background; bg != nil {
			r.Choice = BackgroundChoice{Preset: bg.Preset, BackgroundID: bg.BackgroundID}
		}
	}
	if ch := s.Channel; ch != nil && ch.ChannelID != "" {
		r.Channel = &ChannelChoice{Platform: ch.Platform, ChannelID: ch.ChannelID}
	}
	switch {
	case r.Choice.Preset != "":
		r.Background = presetURLs(r.Choice.Preset)
	case r.Channel == nil:
		r.Background = presetURLs(DefaultBackgroundPreset)
	}
	return r
}
