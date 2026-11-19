package facade4askstage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

// The provider accepts Start only after a different facade has finished
// handling the full-return event and stopped the original stream.
func TestLateStartAfterOriginalRefund(t *testing.T) {
	for _, name := range []string{"accepted", "lost provider reply", "disconnected organizer", "failed compensation", "count completed before reply", "different live generation"} {
		t.Run(name, func(t *testing.T) {
			v, a := individualVideo(t)
			var active atomic.Bool
			var stops atomic.Int32
			starting, release := make(chan struct{}), make(chan struct{})
			sim := coordinatedStreamer{start: func(context.Context, dal4askstage.ShowRef, VideoStream) error {
				close(starting)
				<-release
				active.Store(true)
				if name == "lost provider reply" {
					return errors.New("private-rtmp-secret")
				}
				return nil
			}, stop: func(context.Context, dal4askstage.ShowRef) error {
				n := stops.Add(1)
				if name == "failed compensation" && n == 2 {
					return errors.New("private-rtmp-secret")
				}
				active.Store(false)
				return nil
			}}
			v.f.streamer = sim
			newListener := func() *Facade {
				return newFacade(v.db, Options{Now: v.clock.now, ShowEntries: v.calendar, RoomMemberAccess: v.f.roomMemberAccess, TestSingleShowLifecycle: v.f.singleShowLifecycle, TerminalRoom: v.room, Streamer: sim})
			}
			other := newListener()
			h, err := other.TestSingleShowFeedback(v.show.SpaceID)
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			startDone := make(chan error, 1)
			go func() { _, e := v.f.StartVideoShow(ctx, organiser, v.req()); startDone <- e }()
			select {
			case <-starting:
			case <-time.After(3 * time.Second):
				t.Fatal("no provider start")
			}
			answer, err := h.HandleDirectChargeEvent(t.Context(), serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false))
			require.NoError(t, err)
			require.Equal(t, "accepted", answer)
			require.Equal(t, dbo4askstage.ShowStateEnded, v.stored().State)
			require.Equal(t, int32(1), stops.Load())
			if name == "count completed before reply" {
				v.clock.t = v.clock.t.Add(countWait + time.Second)
				_, err = other.sweepShow(t.Context(), v.show, dbo4askstage.ShowStateEnded)
				require.NoError(t, err)
				require.Nil(t, v.stored().SweepAt)
				require.NotNil(t, v.stored().Usage)
			}
			if name == "different live generation" {
				s := v.stored()
				s.StampID = "different"
				s.State = dbo4askstage.ShowStateLive
				v.setRecord(dal4askstage.NewShowKey(v.show), s)
			}
			if name == "disconnected organizer" {
				cancel()
			}
			close(release)
			startErr := <-startDone
			require.ErrorIs(t, startErr, ErrInvalidState)
			require.NotContains(t, startErr.Error(), "private-rtmp-secret")
			if name == "different live generation" {
				require.Equal(t, int32(1), stops.Load())
				return
			}
			if name == "failed compensation" {
				require.True(t, active.Load())
				require.True(t, pendingLateStop(v.stored()))
				v.clock.t = v.clock.t.Add(countWait + time.Second)
				_, err = newListener().sweepShow(t.Context(), v.show, dbo4askstage.ShowStateEnded)
				require.NoError(t, err)
			}
			require.False(t, active.Load())
			require.False(t, pendingLateStop(v.stored()))
			if name == "count completed before reply" {
				require.Nil(t, v.stored().SweepAt)
			} else {
				require.NotNil(t, v.stored().SweepAt)
			}
		})
	}
}

func TestConfiguredVideoOperationsSerializeTwoFacades(t *testing.T) {
	v, a := individualVideo(t)
	ops := new(VideoOperations)
	entered, release := make(chan struct{}), make(chan struct{})
	sim := coordinatedStreamer{start: func(context.Context, dal4askstage.ShowRef, VideoStream) error { close(entered); <-release; return nil }, stop: func(context.Context, dal4askstage.ShowRef) error { return nil }}
	o := Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar, RoomMemberAccess: v.f.roomMemberAccess, TestSingleShowLifecycle: v.f.singleShowLifecycle, ShowRoom: v.room, TerminalRoom: v.room, Streamer: sim, VideoOperations: ops}
	first, second := newFacade(v.db, o), newFacade(v.db, o)
	h, err := second.TestSingleShowFeedback(v.show.SpaceID)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { _, err := first.StartVideoShow(t.Context(), organiser, v.req()); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("start unavailable")
	}
	event := serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	_, err = h.HandleDirectChargeEvent(ctx, event)
	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, int64(1), v.stored().Charge.LastSeq)
	close(release)
	require.NoError(t, <-done)
	answer, err := h.HandleDirectChargeEvent(t.Context(), event)
	require.NoError(t, err)
	require.Equal(t, "accepted", answer)
	require.Equal(t, dbo4askstage.ShowStateEnded, v.stored().State)
}

func TestInterruptedLateStartRecoveryAcrossSchedulerRestart(t *testing.T) {
	v, _ := individualVideo(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	start := v.stored()
	_, err = v.f.EndShow(ctx, organiser, v.show)
	require.NoError(t, err)
	// Model a worker dying after the native terminal outcome was verified but
	// before its corrective provider call. The first sweep had already retired.
	k := dal4askstage.NewShowKey(v.show)
	require.NoError(t, v.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, k, set(nil, dbo4askstage.FieldSweepAt))
	}))
	ended, err := v.f.verifyVideoStartResult(ctx, v.show, start, false)
	require.NoError(t, err)
	require.True(t, ended)
	require.Equal(t, lateStopOnly, v.stored().Stream.LastError)
	newWorker := newFacade(v.db, Options{Now: v.clock.now, Streamer: v.stream})
	v.stream.err = errFault
	_, err = newWorker.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
	require.ErrorIs(t, err, ErrStreamFailed)
	require.NotNil(t, v.stored().SweepAt)
	v.clock.t = v.clock.t.Add(2 * time.Hour)
	v.stream.err = nil
	_, err = newWorker.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
	require.NoError(t, err)
	require.Nil(t, v.stored().SweepAt)
	require.False(t, pendingLateStop(v.stored()))
}

func TestLateVideoReconnectionCannotClearForeignWork(t *testing.T) {
	for _, problem := range []string{"missing before", "missing after", "different before", "different after", "finished before", "finished after", "not terminal", "nil streamer", "already pending"} {
		t.Run(problem, func(t *testing.T) {
			v := newVideoEnv(t)
			ctx := t.Context()
			_, err := v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			original := v.stored()
			_, err = v.f.EndShow(ctx, hostUser, v.show)
			require.NoError(t, err)
			terminal, err := v.f.verifyVideoStartResult(ctx, v.show, original, false)
			require.NoError(t, err)
			require.True(t, terminal)
			key := dal4askstage.NewShowKey(v.show)
			mutate := func() {
				s := v.stored()
				switch problem {
				case "missing before", "missing after":
					require.NoError(t, v.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, key) }))
					return
				case "different before", "different after":
					s.StampID = "replacement"
				case "finished before", "finished after":
					s.Stream.LastError = ""
				case "not terminal":
					s.State = dbo4askstage.ShowStateScheduled
				}
				v.setRecord(key, s)
			}
			switch problem {
			case "already pending":
				terminal, err = v.f.verifyVideoStartResult(ctx, v.show, original, true)
				require.NoError(t, err)
				require.True(t, terminal)
				return
			case "nil streamer":
				v.f.streamer = nil
			case "not terminal":
				mutate()
				_, err = v.f.verifyVideoStartResult(ctx, v.show, original, true)
				require.ErrorIs(t, err, ErrInvalidState)
				return
			case "missing after", "different after", "finished after":
				v.stream.beforeStop = mutate
			default:
				mutate()
			}
			stops := v.stream.stops
			err = v.f.stopLateVideo(ctx, v.show, original)
			switch problem {
			case "finished before", "finished after":
				require.NoError(t, err)
			case "missing after", "missing before":
				require.ErrorIs(t, err, ErrShowNotFound)
			case "nil streamer":
				require.ErrorIs(t, err, ErrRoomUnavailable)
			default:
				require.ErrorIs(t, err, ErrInvalidState)
			}
			if problem == "different before" || problem == "finished before" || problem == "missing before" {
				require.Equal(t, stops, v.stream.stops)
			}
		})
	}
}

func TestCompletedCountPreservesOutstandingStopAndRetiresBoth(t *testing.T) {
	v := newVideoEnv(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	original := v.stored()
	_, err = v.f.EndShow(ctx, hostUser, v.show)
	require.NoError(t, err)
	_, err = v.f.verifyVideoStartResult(ctx, v.show, original, false)
	require.NoError(t, err)
	require.Equal(t, lateStopWithSweep, v.stored().Stream.LastError)
	v.clock.t = v.clock.t.Add(countWait + time.Second)
	_, err = v.f.CountUsage(ctx, v.show)
	require.NoError(t, err)
	require.Equal(t, lateStopOnly, v.stored().Stream.LastError)
	require.NotNil(t, v.stored().SweepAt)
	require.NoError(t, v.f.stopLateVideo(ctx, v.show, original))
	require.Nil(t, v.stored().SweepAt)
	require.NotNil(t, v.stored().Usage)
}

// A stopped publisher can start again before an earlier Stop's response arrives.
func TestOldStopAcknowledgementCannotRetireNewLateStart(t *testing.T) {
	for _, mode := range []string{"count outstanding", "count completed", "lost stop holder", "late acknowledgement", "new pending", "removed deadline", "count finishes during stop", "count finishes while dirty"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			ctx := t.Context()
			_, err := v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			original := v.stored()
			_, err = v.f.EndShow(ctx, hostUser, v.show)
			require.NoError(t, err)
			count := func() {
				v.clock.t = v.clock.t.Add(countWait)
				_, err := v.f.CountUsage(ctx, v.show)
				require.NoError(t, err)
			}
			if mode == "count completed" {
				count()
			}
			arm := func() {
				ended, err := v.f.verifyVideoStartResult(ctx, v.show, original, false)
				require.NoError(t, err)
				require.True(t, ended)
			}
			arm()
			stopped, ack := make(chan struct{}), make(chan struct{})
			var active atomic.Bool
			var stops atomic.Int32
			sim := coordinatedStreamer{stop: func(context.Context, dal4askstage.ShowRef) error {
				active.Store(false)
				if stops.Add(1) == 1 {
					close(stopped)
					<-ack
				}
				return nil
			}}
			v.f.streamer = sim
			other := newFacade(v.db, Options{Now: v.clock.now, Streamer: sim})
			done := make(chan error, 1)
			go func() { done <- v.f.stopLateVideo(ctx, v.show, original) }()
			<-stopped
			if mode == "count finishes during stop" {
				count()
			}
			active.Store(true)
			arm()
			arm()
			if mode == "count finishes while dirty" {
				count()
			}
			if mode == "count finishes during stop" || mode == "count finishes while dirty" {
				close(ack)
				require.NoError(t, <-done)
				require.True(t, pendingLateStop(v.stored()))
				require.NoError(t, other.stopLateVideo(ctx, v.show, original))
				require.Nil(t, v.stored().SweepAt)
				return
			}
			require.NoError(t, other.stopLateVideo(ctx, v.show, original))
			require.Equal(t, int32(1), stops.Load())
			switch mode {
			case "lost stop holder":
				v.clock.t = v.clock.t.Add(2 * endStreamStopTimeout)
				require.NoError(t, other.stopLateVideo(ctx, v.show, original))
				require.False(t, active.Load())
				active.Store(true)
				arm()
			case "late acknowledgement":
				v.clock.t = v.clock.t.Add(2 * endStreamStopTimeout)
			case "new pending", "removed deadline":
				s := v.stored()
				s.Stream.LastError = lateStopOnly
				if mode == "removed deadline" {
					s.SweepAt = nil
				}
				v.setRecord(dal4askstage.NewShowKey(v.show), s)
			}
			close(ack)
			require.NoError(t, <-done)
			require.True(t, pendingLateStop(v.stored()))
			require.True(t, active.Load())
			require.NoError(t, other.stopLateVideo(ctx, v.show, original))
			require.False(t, pendingLateStop(v.stored()))
			require.False(t, active.Load())
		})
	}
}

// The process that saw the second Start may die after recording its outcome,
// before it gets another chance to call the provider.
func TestSweepRetriesStartRecordedWhileEarlierStopReplyWasInFlight(t *testing.T) {
	v := newVideoEnv(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	original := v.stored()
	_, err = v.f.EndShow(ctx, hostUser, v.show)
	require.NoError(t, err)
	_, err = v.f.verifyVideoStartResult(ctx, v.show, original, false)
	require.NoError(t, err)
	var active bool
	v.stream.beforeStop = func() {
		// Stop already took effect; the next Start arrived and was recorded.
		active = true
		ended, err := v.f.verifyVideoStartResult(ctx, v.show, original, false)
		require.NoError(t, err)
		require.True(t, ended)
	}
	require.NoError(t, v.f.stopLateVideo(ctx, v.show, original))
	require.True(t, active)
	require.True(t, pendingLateStop(v.stored()), "the older acknowledgement discarded the later Start")
	v.stream.beforeStop = func() { active = false }
	worker := newFacade(v.db, Options{Now: v.clock.now, Streamer: v.stream})
	_, err = worker.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
	require.NoError(t, err)
	require.False(t, active)
	require.False(t, pendingLateStop(v.stored()))
}
