// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"testing"
	"time"
)

func TestVideoSyncCanonicalFailureStops(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	syncer, ok := any(v.f).(interface {
		SyncVideoStream(context.Context, dal4amastage.ShowRef) error
	})
	if !ok {
		t.Fatal("running video has no trusted fresh-canonical Sync/Stop entry point")
	}
	v.f.showEntries = nil
	if err := syncer.SyncVideoStream(t.Context(), v.show); err == nil || v.stream.stops != 1 {
		t.Fatal("canonical failure must stop existing stream", err, v.stream.stops)
	}
}

type videoSyncFunc func(context.Context, dal4amastage.ShowRef, string) error

func (fn videoSyncFunc) SyncStream(c context.Context, s dal4amastage.ShowRef, o string) error {
	return fn(c, s, o)
}
func TestVideoSyncFreshReadAndFailureCleanup(t *testing.T) {
	for _, mode := range []string{"healthy", "missing_sync", "missing_stop", "stop_failure", "ended", "bad_grant", "expired", "calendar_cancel", "calendar_error", "missing_show", "canceled_wait", "canceled_after_read"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
				t.Fatal(err)
			}
			calls := 0
			v.f.videoSynchronizer = videoSyncFunc(func(_ context.Context, s dal4amastage.ShowRef, overlay string) error {
				calls++
				if s != v.show || overlay != streamMark(v.stored().Code, v.stored().Channel) {
					t.Fatal("stale overlay")
				}
				return nil
			})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "missing_sync":
				v.f.videoSynchronizer = nil
			case "missing_stop":
				v.f.videoSynchronizer = nil
				v.f.streamer = nil
			case "stop_failure":
				v.f.videoSynchronizer = nil
				v.stream.err = errFault
			case "ended":
				s := v.stored()
				s.State = dbo4amastage.ShowStateEnded
				v.setRecord(dal4amastage.NewShowKey(v.show), s)
			case "bad_grant":
				s := v.stored()
				s.GrantedMinutes++
				v.setRecord(dal4amastage.NewShowKey(v.show), s)
			case "expired":
				v.clock.t = v.clock.t.Add(123 * time.Minute)
			case "calendar_cancel", "calendar_error":
				v.f.showEntries = dispatchCalendar{ShowEntryPort: v.f.showEntries, mode: mode}
			case "missing_show":
				v.show.ShowID = "sh_bbbbbbbbbbbbbbbbbbbb"
			case "canceled_wait":
				cancel()
			case "canceled_after_read":
				v.f.db = &cancelAfterDispatchDB{TransactionCoordinator: v.db, n: 1, cancel: cancel}
			}
			err := v.f.SyncVideoStream(ctx, v.show)
			if mode == "healthy" {
				if err != nil || calls != 1 || v.stream.stops != 0 {
					t.Fatal(err, calls)
				}
				return
			}
			if err == nil || calls != 0 {
				t.Fatal(mode, err, calls)
			}
			if mode == "canceled_wait" {
				if !errors.Is(err, ErrVideoSyncUnresolved) || v.stream.stops != 0 {
					t.Fatal(err)
				}
				return
			}
			if mode == "missing_stop" {
				if !errors.Is(err, ErrVideoSyncUnresolved) {
					t.Fatal(err)
				}
				return
			}
			if v.stream.stops != 1 {
				t.Fatal("failure did not stop", v.stream.stops)
			}
			if mode == "stop_failure" && (!errors.Is(err, errFault) || !errors.Is(err, ErrVideoSyncUnresolved)) {
				t.Fatal(err)
			}
		})
	}
	v := newVideoEnv(t)
	if err := v.f.SyncVideoStream(t.Context(), dal4amastage.ShowRef{}); err == nil {
		t.Fatal("invalid")
	}
}

func TestVideoSyncSerializesWithEnd(t *testing.T) {
	v := newVideoEnv(t)
	coordinator, d := newCoordinator(t)
	v.f.streamer = coordinator
	v.f.videoSynchronizer = coordinator
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	d.onSync = func(context.Context) { close(entered); <-release }
	done := make(chan error, 1)
	go func() { done <- v.f.SyncVideoStream(t.Context(), v.show) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("Sync not dispatched")
	}
	wait, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	_, err := v.f.EndShow(wait, hostUser, v.show)
	cancel()
	close(release)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("End passed in-flight Sync", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v.stored().State != dbo4amastage.ShowStateLive || d.stop != 0 || d.recover != 0 {
		t.Fatal("canceled End mutated")
	}
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	// Terminal recovery stops both tracked streams and all persisted room epochs.
	if err := v.f.SyncVideoStream(t.Context(), v.show); err == nil || d.update != 1 || d.recover != 1 || d.stop != 0 {
		t.Fatal("late Sync updated ended show", err, d)
	}
}
