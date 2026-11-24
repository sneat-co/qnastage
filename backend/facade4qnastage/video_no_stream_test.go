package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// countingSynchronizer records every SyncStream call.
type countingSynchronizer struct{ calls int }

func (c *countingSynchronizer) SyncStream(context.Context, dal4qnastage.ShowRef, string) error {
	c.calls++
	return nil
}

func (v *videoEnv) noStreamReq() VideoStartRequest {
	r := v.req()
	r.Target = nil
	return r
}

// AC go-live-without-destination (qnastage-video-without-stream).
func TestAC_GoLiveWithoutDestination(t *testing.T) {
	v := newVideoEnv(t)
	v.f.streamer = nil // a no-stream go-live needs no streamer
	v.clock.t = friStart.Add(5 * time.Minute)
	p, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq())
	if err != nil || p.State != dbo4qnastage.ShowStateLive || p.StreamMode != dbo4qnastage.StreamModeNone || p.LiveAt == nil || p.GrantedMinutes != 120 {
		t.Fatal(p, err)
	}
	s := v.stored()
	closes := friStart.Add(5*time.Minute + 2*time.Hour + 2*time.Minute)
	if s.State != dbo4qnastage.ShowStateLive || s.Stream == nil || s.Stream.Mode != dbo4qnastage.StreamModeNone || s.SweepAt == nil || !s.SweepAt.Equal(closes) {
		t.Fatalf("%+v", s)
	}
	if len(v.room.closes) != 1 || !v.room.closes[0].Equal(closes) || len(v.stream.starts) != 0 {
		t.Fatal(v.room.closes, v.stream.starts)
	}
	// with a destination the mode is rtmp
	w := newVideoEnv(t)
	if _, err := w.f.StartVideoShow(t.Context(), organiser, w.req()); err != nil {
		t.Fatal(err)
	}
	if s := w.stored(); s.Stream == nil || s.Stream.Mode != dbo4qnastage.StreamModeRTMP || len(w.stream.starts) != 1 {
		t.Fatalf("%+v", s.Stream)
	}
}

// AC partial-destination-refused.
func TestAC_PartialDestinationRefused(t *testing.T) {
	v := newVideoEnv(t)
	for name, r := range map[string]VideoStartRequest{
		"second without first": {ShowRequest: v.req().ShowRequest, SecondTarget: &target},
		"url without key":      {ShowRequest: v.req().ShowRequest, Target: &StreamTarget{URL: "rtmp://a.example.test/live"}},
		"key without url":      {ShowRequest: v.req().ShowRequest, Target: &StreamTarget{Key: "k"}},
	} {
		if _, err := v.f.StartVideoShow(t.Context(), organiser, r); !errors.Is(err, ErrBadRequest) {
			t.Fatal(name, err)
		}
	}
	if s := v.stored(); s.State != dbo4qnastage.ShowStateScheduled || s.Stream != nil || len(v.room.closes) != 0 {
		t.Fatalf("%+v", s)
	}
	// a destination needs a streamer
	v.f.streamer = nil
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal(err)
	}
}

// AC repeat-keeps-mode.
func TestAC_RepeatKeepsMode(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	p, err := v.f.StartVideoShow(t.Context(), organiser, v.req()) // now with a destination
	if err != nil || p.StreamMode != dbo4qnastage.StreamModeNone || len(v.stream.starts) != 0 || len(v.room.closes) != 2 {
		t.Fatal(p, err, v.stream.starts)
	}
	if s := v.stored(); s.Stream.Mode != dbo4qnastage.StreamModeNone {
		t.Fatal(s.Stream)
	}
	w := newVideoEnv(t)
	if _, err := w.f.StartVideoShow(t.Context(), organiser, w.req()); err != nil {
		t.Fatal(err)
	}
	p, err = w.f.StartVideoShow(t.Context(), organiser, w.noStreamReq())
	if err != nil || p.StreamMode != dbo4qnastage.StreamModeRTMP || len(w.stream.starts) != 1 || w.stream.stops != 0 {
		t.Fatal(p, err, w.stream.starts, w.stream.stops)
	}
}

// AC sync-noop-without-stream.
func TestAC_SyncNoopWithoutStream(t *testing.T) {
	v := newVideoEnv(t)
	sync := &countingSynchronizer{}
	v.f.videoSynchronizer = sync
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	if err := v.f.SyncVideoStream(t.Context(), v.show); err != nil {
		t.Fatal(err)
	}
	if sync.calls != 0 || v.stream.stops != 0 || len(v.stream.starts) != 0 {
		t.Fatal(sync.calls, v.stream.stops)
	}
	// even after End, a none show's sync has nothing to stop
	v.clock.tick()
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	if err := v.f.SyncVideoStream(t.Context(), v.show); err != nil || v.stream.stops != 0 {
		t.Fatal(err, v.stream.stops)
	}
}

// recoveringStreamer is a driver with location recovery.
type recoveringStreamer struct {
	*fakeStreamer
	recoveries int
}

func (r *recoveringStreamer) RecoverKnownLocation(context.Context, dal4qnastage.ShowRef) error {
	r.recoveries++
	return nil
}

// AC end-without-stream.
func TestAC_EndWithoutStream(t *testing.T) {
	v := newVideoEnv(t)
	rec := &recoveringStreamer{fakeStreamer: v.stream}
	v.f.streamer = rec
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	s, err := v.f.EndShow(t.Context(), hostUser, v.show)
	if err != nil || s.State != dbo4qnastage.ShowStateEnded {
		t.Fatal(s, err)
	}
	if v.room.terminalCalls != 1 || v.stream.stops != 0 || rec.recoveries != 0 || len(v.failed) != 0 {
		t.Fatal(v.room.terminalCalls, v.stream.stops, rec.recoveries, v.failed)
	}
	if s := v.stored(); s.Stream == nil || s.Stream.LastError != "" {
		t.Fatalf("%+v", s.Stream)
	}
}

// The live page and the host board name the stream mode; the board also
// carries the timing and a demo's caps.
func TestNoStreamModeOnLiveAndHostBoard(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	live, err := v.f.LiveByCode(t.Context(), v.code)
	if err != nil || live.StreamMode != dbo4qnastage.StreamModeNone {
		t.Fatal(live, err)
	}
	b, err := v.f.HostBoardByCode(t.Context(), hostUser, v.code)
	if err != nil || b.StreamMode != dbo4qnastage.StreamModeNone || b.LiveAt == nil || b.GrantedMinutes != 10 || !b.Demo || !b.Video ||
		b.DemoCaps == nil || *b.DemoCaps != (DemoCaps{VideoQuestionsLeft: 2, GuestsLeft: 2}) {
		t.Fatal(b, err)
	}
	p, err := v.f.ShowByCode(t.Context(), organiser, v.code)
	if err != nil || p.DemoCaps == nil {
		t.Fatal(p, err)
	}
}
