package facade4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

type endTestRetime func(context.Context, dal4askstage.ShowRef, time.Time) error

func (retime endTestRetime) SetRoomClose(ctx context.Context, show dal4askstage.ShowRef, at time.Time) error {
	return retime(ctx, show, at)
}

type endTestStreamer struct {
	ShowStreamer
	stop func(context.Context, dal4askstage.ShowRef) error
}

func (stream endTestStreamer) StopStream(ctx context.Context, show dal4askstage.ShowRef) error {
	return stream.stop(ctx, show)
}

func TestEndVideoStopHasOwnCleanupContext(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(context.Background(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(time.Minute + 300*time.Millisecond)
	endedAt := v.clock.t

	type requestValueKey struct{}
	request, cancel := context.WithCancel(context.WithValue(context.Background(), requestValueKey{}, "fixture"))
	t.Cleanup(cancel)
	var retimeFinished time.Time
	v.f.terminalRoom = terminalTestPort(func(ctx context.Context, show dal4askstage.ShowRef) (TerminalRoomOutcome, error) {
		if ctx == request || ctx.Err() != nil || show != v.show {
			t.Fatal("terminal needs fresh context", show)
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("unbounded terminal context")
		}
		stored := v.stored()
		if stored.State != dbo4askstage.ShowStateEnded || stored.EndedAt == nil || !stored.EndedAt.Equal(endedAt) {
			t.Fatal("retime ran before End committed")
		}
		cancel()
		retimeFinished = time.Now()
		return TerminalRoomOutcome{}, context.Canceled
	})

	stopFailure := errors.New("stream stop failed")
	var stopContext context.Context
	v.f.streamer = endTestStreamer{ShowStreamer: v.f.streamer, stop: func(ctx context.Context, show dal4askstage.ShowRef) error {
		if retimeFinished.IsZero() || !errors.Is(request.Err(), context.Canceled) || show != v.show {
			t.Fatal("stream stop ran before the room retime canceled the request")
		}
		if err := ctx.Err(); err != nil {
			t.Fatalf("stream stop received request cancellation: %v", err)
		}
		deadline, ok := ctx.Deadline()
		if !ok || deadline.Before(retimeFinished.Add(10*time.Second)) || deadline.After(time.Now().Add(10*time.Second)) {
			t.Fatalf("stream stop must have a fresh ten-second deadline, got %v", deadline)
		}
		if ctx.Value(requestValueKey{}) != "fixture" {
			t.Fatal("stream stop lost the request's values")
		}
		if len(v.failed) != 0 {
			t.Fatal("cleanup failure reported before both ports ran")
		}
		stopContext = ctx
		return stopFailure
	}}

	ended, err := v.f.EndShow(request, hostUser, v.show)
	if err != nil || ended == nil || ended.State != dbo4askstage.ShowStateEnded {
		t.Fatalf("End = %v, %v", ended, err)
	}
	if stopContext == nil || !errors.Is(stopContext.Err(), context.Canceled) {
		t.Fatal("End did not release the stream cleanup context")
	}
	if len(v.failed) != 2 || !errors.Is(v.failed[0], stopFailure) || !errors.Is(v.failed[1], context.Canceled) {
		t.Fatalf("cleanup failures = %v, want stream failure and room cancellation", v.failed)
	}
}
