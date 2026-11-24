// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sneat-co/amastage/backend/dal4amastage"
)

type workerRuntimeFunc func(context.Context) (*Facade, error)

func (fn workerRuntimeFunc) Facade(c context.Context) (*Facade, error) { return fn(c) }

type workerFakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers map[*workerFakeTimer]time.Time
}
type workerFakeTimer struct {
	clock *workerFakeClock
	c     chan time.Time
}

func newWorkerClock() *workerFakeClock {
	return &workerFakeClock{now: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), timers: map[*workerFakeTimer]time.Time{}}
}
func (c *workerFakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *workerFakeClock) NewTimer(d time.Duration) streamTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &workerFakeTimer{clock: c, c: make(chan time.Time, 1)}
	if d <= 0 {
		t.c <- c.now
	} else {
		c.timers[t] = c.now.Add(d)
	}
	return t
}
func (t *workerFakeTimer) C() <-chan time.Time { return t.c }
func (t *workerFakeTimer) Stop()               { t.clock.mu.Lock(); delete(t.clock.timers, t); t.clock.mu.Unlock() }
func (c *workerFakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for t, at := range c.timers {
		if !at.After(c.now) {
			t.c <- c.now
			delete(c.timers, t)
		}
	}
}
func workerLimits() StreamWorkerLimits {
	return StreamWorkerLimits{AttemptTimeout: time.Second, RetryMinimum: time.Second, RetryMaximum: 4 * time.Second, ReconcileInterval: 10 * time.Second}
}
func waitWorker(t *testing.T, fn func() bool) {
	t.Helper()
	until := time.Now().Add(2 * time.Second)
	for !fn() {
		if time.Now().After(until) {
			t.Fatal("worker condition timeout")
		}
		time.Sleep(time.Millisecond)
	}
}

type workerDriver struct {
	starts, updates, stops atomic.Int32
	fail                   atomic.Bool
	onStart                func()
	onSync                 func()
}

func (d *workerDriver) StartStream(context.Context, dal4amastage.ShowRef, VideoStream) error {
	d.starts.Add(1)
	if d.onStart != nil {
		d.onStart()
	}
	return nil
}
func (d *workerDriver) SyncStream(context.Context, dal4amastage.ShowRef, string) error {
	d.updates.Add(1)
	if d.onSync != nil {
		d.onSync()
	}
	if d.fail.Load() {
		return errFault
	}
	return nil
}
func (d *workerDriver) StopStream(context.Context, dal4amastage.ShowRef) error {
	d.stops.Add(1)
	if d.fail.Load() {
		return errFault
	}
	return nil
}
func (d *workerDriver) RecoverStream(context.Context, dal4amastage.ShowRef) error { return nil }
func workerEnv(t *testing.T) (*videoEnv, *StreamCoordinator, *StreamWorker, *workerDriver, *workerFakeClock) {
	t.Helper()
	v := newVideoEnv(t)
	d := &workerDriver{}
	x, err := NewStreamCoordinator(d, StreamCoordinatorLimits{2, time.Second})
	if err != nil {
		t.Fatal(err)
	}
	c := newWorkerClock()
	w, err := newStreamWorker(x, workerLimits(), c)
	if err != nil {
		t.Fatal(err)
	}
	v.f.streamer = x
	v.f.videoSynchronizer = x
	if err := w.BindRuntime(workerRuntimeFunc(func(context.Context) (*Facade, error) { return v.f, nil })); err != nil {
		t.Fatal(err)
	}
	if err := w.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = x.Shutdown(ctx)
	})
	return v, x, w, d, c
}
func TestStreamWorkerHintsPeriodicAndMinimumRetry(t *testing.T) {
	v, x, w, d, clock := workerEnv(t)
	w.Hint(t.Context(), v.show) // no reservation yet: Start success still refreshes
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	waitWorker(t, func() bool { return d.updates.Load() == 1 })
	waitWorker(t, func() bool { x.mu.Lock(); defer x.mu.Unlock(); e := x.entries[v.show]; return e.ack == e.generation })
	clock.advance(10 * time.Second)
	w.signal()
	waitWorker(t, func() bool { return d.updates.Load() == 2 })
	d.fail.Store(true)
	w.Hint(t.Context(), v.show)
	waitWorker(t, func() bool { return len(x.Snapshot().Obligations) == 1 && x.Snapshot().Obligations[0].Diagnostic != "" })
	stops := d.stops.Load()
	retry := x.Snapshot().Obligations[0].RetryAfter
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for i := 0; i < 1000; i++ {
		w.Hint(canceled, v.show)
	}
	if !x.Snapshot().Obligations[0].RetryAfter.Equal(retry) {
		t.Fatal("hint lowered retry")
	}
	clock.advance(500 * time.Millisecond)
	w.signal()
	work, _ := w.next()
	if work.entry != nil {
		t.Fatal("retry before minimum")
	}
	if d.stops.Load() != stops {
		t.Fatal("storm retried provider")
	}
	d.fail.Store(false)
	clock.advance(500 * time.Millisecond)
	w.signal()
	waitWorker(t, func() bool { return len(x.Snapshot().Obligations) == 0 })
	if d.starts.Load() != 1 {
		t.Fatal("automatic restart")
	}
}
func TestStreamWorkerGenerationReservationAndFairness(t *testing.T) {
	x, _ := newCoordinator(t)
	c := newWorkerClock()
	w, err := newStreamWorker(x, workerLimits(), c)
	if err != nil {
		t.Fatal(err)
	}
	_ = x.reserve(testShow, StreamRunning, false)
	work, _ := w.next()
	w.Hint(t.Context(), testShow)
	w.complete(work, nil)
	newer, _ := w.next()
	if newer.entry == nil || newer.generation == work.generation {
		t.Fatal("lost later hint")
	}
	x.forget(testShow)
	_ = x.reserve(testShow, StreamRunning, false)
	replacement := x.entries[testShow]
	w.complete(newer, nil)
	if replacement.ack != nil {
		t.Fatal("old completion acknowledged replacement")
	}
	second := testShow
	second.ShowID = "sh_bbbbbbbbbbbbbbbbbbbb"
	_ = x.reserve(second, StreamRunning, false)
	first, _ := w.next()
	again, _ := w.next()
	if first.show == again.show {
		t.Fatal("unfair due selection")
	}
	w.complete(first, errFault)
	entry := x.entries[first.show]
	for _, delay := range []time.Duration{2 * time.Second, 4 * time.Second, 4 * time.Second} {
		w.complete(first, errFault)
		if entry.retryDelay != delay {
			t.Fatal(entry.retryDelay)
		}
	}
	w.complete(first, nil)
	if entry.retryDelay != 0 || entry.diagnostic != "" {
		t.Fatal("retry not reset")
	}
	entry.state = StreamRecoveryRequired
	other := x.entries[again.show]
	other.starting = true
	if work, _ := w.next(); work.entry != nil {
		t.Fatal("recovery/starting dispatched")
	}
}
func TestStreamWorkerRuntimeFailuresAndBinding(t *testing.T) {
	if _, err := NewStreamWorker(nil, workerLimits()); err == nil {
		t.Fatal("nil")
	}
	x, _ := newCoordinator(t)
	if _, err := NewStreamWorker(x, StreamWorkerLimits{}); err == nil {
		t.Fatal("limits")
	}
	w, err := NewStreamWorker(x, workerLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewStreamWorker(x, workerLimits()); err == nil {
		t.Fatal("second worker")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want error
	}{
		{"unbound worker", t.Context(), ErrStreamWorkerNotReady},
		{"missing context", nil, ErrStreamWorkerConfig},
		{"cancelled context", ctx, context.Canceled},
	} {
		if err := w.Start(tc.ctx); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := w.BindRuntime(nil); err == nil {
		t.Fatal("nil runtime")
	}
	if err := x.StartStream(t.Context(), testShow, coordinatorVideo()); !errors.Is(err, ErrStreamWorkerNotReady) {
		t.Fatal(err)
	}
	var resolved *Facade
	var resolveErr error
	runtime := workerRuntimeFunc(func(context.Context) (*Facade, error) { return resolved, resolveErr })
	if err := w.BindRuntime(runtime); err != nil {
		t.Fatal(err)
	}
	if err := w.BindRuntime(runtime); err == nil {
		t.Fatal("rebind")
	}
	work := streamWork{show: testShow}
	for _, mode := range []string{"error", "nil", "mismatch", "good", "different_facade"} {
		switch mode {
		case "error":
			resolveErr = errFault
		case "nil":
			resolveErr = nil
		case "mismatch":
			resolved = newVideoEnv(t).f
		case "good", "different_facade":
			resolved = newVideoEnv(t).f
			resolved.streamer = x
			resolved.videoSynchronizer = x
		}
		err := w.attempt(t.Context(), work)
		if mode == "good" {
			if errors.Is(err, ErrStreamRuntimeUnavailable) {
				t.Fatal(err)
			}
		} else if !errors.Is(err, ErrStreamRuntimeUnavailable) {
			t.Fatal(mode, err)
		}
	}
	w.Hint(t.Context(), dal4amastage.ShowRef{})
	if _, err := x.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	} // attached but never started
	if err := w.Start(t.Context()); err == nil {
		t.Fatal("closed")
	}
	y, _ := newCoordinator(t)
	_ = y.reserve(testShow, StreamRunning, false)
	y.forget(testShow)
	if _, err := NewStreamWorker(y, workerLimits()); err == nil {
		t.Fatal("attach after prior activity")
	}
}
func TestStreamWorkerStartupHintAndDrain(t *testing.T) {
	v, x, w, d, _ := workerEnv(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	d.onStart = func() { close(entered); <-release }
	done := make(chan error, 1)
	go func() { _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); done <- err }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("start")
	}
	for i := 0; i < 50; i++ {
		w.Hint(t.Context(), v.show)
	}
	work, _ := w.next()
	if work.entry != nil || d.updates.Load() != 0 {
		t.Fatal("worker dispatched during start")
	}
	once.Do(func() { close(release) })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitWorker(t, func() bool { return d.updates.Load() > 0 })
	if err := w.Start(t.Context()); err == nil {
		t.Fatal("second loop")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	out, err := x.Shutdown(ctx)
	if err != nil || !out.Closed {
		t.Fatal(out, err)
	}
	w.Hint(t.Context(), v.show)
	if len(x.Snapshot().Obligations) != 0 {
		t.Fatal("late hint allocated")
	}
}
func TestStreamWorkerIgnoredCancellationRetainsDrain(t *testing.T) {
	v, x, w, d, _ := workerEnv(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	d.onSync = func() { close(entered); <-release }
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("sync")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	out, err := x.Shutdown(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || out.Closed || len(out.Obligations) != 1 {
		t.Fatal(out, err)
	}
	select {
	case <-w.done:
		t.Fatal("detached worker")
	default:
	}
	once.Do(func() { close(release) })
	ctx2, cancel2 := context.WithTimeout(t.Context(), time.Second)
	defer cancel2()
	out, err = x.Shutdown(ctx2)
	if err != nil || !out.Closed {
		t.Fatal(out, err)
	}
}

func TestStreamWorkerAttachmentAdmission(t *testing.T) {
	t.Run("use wins before reservation", func(t *testing.T) {
		x, _ := newCoordinator(t)
		if !x.admitWorkerUse() {
			t.Fatal("standalone coordinator refused")
		}
		if _, err := NewStreamWorker(x, workerLimits()); !errors.Is(err, ErrStreamWorkerConfig) {
			t.Fatal("worker attached after use admission", err)
		}
	})
	t.Run("attachment wins before use", func(t *testing.T) {
		x, d := newCoordinator(t)
		if _, err := NewStreamWorker(x, workerLimits()); err != nil {
			t.Fatal(err)
		}
		err := x.StartStream(t.Context(), testShow, VideoStream{Target: StreamTarget{URL: "rtmps://example.test/live", Key: "synthetic"}})
		if !errors.Is(err, ErrStreamWorkerNotReady) || d.start != 0 || d.update != 0 || d.stop != 0 {
			t.Fatal("unstarted worker admitted provider operation", err, d)
		}
	})
	t.Run("start wins before attachment", func(t *testing.T) {
		x, d := newCoordinator(t)
		entered, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		defer once.Do(func() { close(release) })
		d.onStart = func(context.Context) { close(entered); <-release }
		done := make(chan error, 1)
		go func() {
			done <- x.StartStream(t.Context(), testShow, VideoStream{Target: StreamTarget{URL: "rtmps://example.test/live", Key: "synthetic"}})
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("start not entered")
		}
		if _, err := NewStreamWorker(x, workerLimits()); !errors.Is(err, ErrStreamWorkerConfig) {
			t.Fatal("worker attached during admitted start", err)
		}
		once.Do(func() { close(release) })
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
	t.Run("recovery closes attachment", func(t *testing.T) {
		x, _ := newCoordinator(t)
		if err := x.RecoverKnownLocation(t.Context(), testShow); err != nil {
			t.Fatal(err)
		}
		if _, err := NewStreamWorker(x, workerLimits()); !errors.Is(err, ErrStreamWorkerConfig) {
			t.Fatal("worker attached after recovery", err)
		}
	})
}

func TestStreamWorkerRetiredAttemptCannotTouchReplacement(t *testing.T) {
	for _, barrier := range []string{"runtime", "video_operations"} {
		for _, invalid := range []bool{false, true} {
			name := barrier + "/valid"
			if invalid {
				name = barrier + "/canonical_failure"
			}
			t.Run(name, func(t *testing.T) {
				v := newVideoEnv(t)
				d := &workerDriver{}
				x, err := NewStreamCoordinator(d, StreamCoordinatorLimits{MaxTrackedLocations: 2, CleanupBudget: time.Second})
				if err != nil {
					t.Fatal(err)
				}
				w, err := newStreamWorker(x, workerLimits(), newWorkerClock())
				if err != nil {
					t.Fatal(err)
				}
				// Drive one captured attempt explicitly; no background loop can
				// dispatch unrelated work while replacement counters are checked.
				w.active = true
				v.f.streamer, v.f.videoSynchronizer = x, x
				if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
					t.Fatal(err)
				}
				work, _ := w.next()
				if work.entry == nil {
					t.Fatal("missing reservation")
				}
				entered, releaseRuntime := make(chan struct{}), make(chan struct{})
				w.runtime = workerRuntimeFunc(func(context.Context) (*Facade, error) {
					close(entered)
					if barrier == "runtime" {
						<-releaseRuntime
					}
					return v.f, nil
				})
				unlock := func() {}
				if barrier == "video_operations" {
					unlock, err = v.f.videoOps.acquire(t.Context(), v.show)
					if err != nil {
						t.Fatal(err)
					}
				}
				var releaseOnce sync.Once
				release := func() { releaseOnce.Do(func() { close(releaseRuntime); unlock() }) }
				defer release()
				done := make(chan error, 1)
				go func() { done <- w.attempt(t.Context(), work) }()
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("runtime not reached")
				}
				if err := x.StopStream(t.Context(), v.show); err != nil {
					t.Fatal(err)
				}
				// The new reservation is created by the actual provider-facing
				// start operation, not by changing the registry in the test.
				if err := x.StartStream(t.Context(), v.show, VideoStream{Target: *v.req().Target}); err != nil {
					t.Fatal(err)
				}
				if invalid {
					v.f.showEntries = nil
				}
				starts, updates, stops := d.starts.Load(), d.updates.Load(), d.stops.Load()
				release()
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(time.Second):
					t.Fatal("attempt blocked")
				}
				if d.starts.Load() != starts || d.updates.Load() != updates || d.stops.Load() != stops {
					t.Fatal("stale attempt touched provider")
				}
				if state, _ := x.state(v.show); state != StreamRunning {
					t.Fatal("replacement changed", state)
				}
			})
		}
	}
}

func TestStreamWorkerCanceledCoordinatorAdmissionReleasesVideoLock(t *testing.T) {
	v := newVideoEnv(t)
	x, d := newCoordinator(t)
	unlock, err := x.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- v.f.syncVideoStream(ctx, v.show, x, &streamWork{show: v.show}) }()
	waitWorker(t, func() bool {
		v.f.videoOps.mu.Lock()
		defer v.f.videoOps.mu.Unlock()
		op := v.f.videoOps.shows[v.show]
		return op != nil && len(op.token) == 0
	})
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrVideoSyncUnresolved) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled worker retained video lock")
	}
	if d.start != 0 || d.stop != 0 || d.update != 0 {
		t.Fatal("canceled admission dispatched provider")
	}
	v.f.videoOps.mu.Lock()
	defer v.f.videoOps.mu.Unlock()
	if len(v.f.videoOps.shows) != 0 {
		t.Fatal("video operation reference leaked")
	}
}

func TestStreamWorkerCrossSpaceRetryOrderingFromZeroClock(t *testing.T) {
	x, _ := newCoordinator(t)
	clock := newWorkerClock()
	clock.now = time.Time{} // a virtual clock may start at its zero origin
	w, err := newStreamWorker(x, workerLimits(), clock)
	if err != nil {
		t.Fatal(err)
	}
	first := testShow
	first.SpaceID = "space_a"
	second := testShow
	second.SpaceID = "space_b"
	if err := x.reserve(second, StreamRunning, false); err != nil {
		t.Fatal(err)
	}
	if err := x.reserve(first, StreamRunning, false); err != nil {
		t.Fatal(err)
	}
	a, _ := w.next()
	b, _ := w.next()
	if a.show != first || b.show != second {
		t.Fatal("cross-space scheduling not deterministic/fair", a.show, b.show)
	}
	w.complete(a, errFault)
	w.complete(b, errFault)
	w.complete(b, errFault) // second space backs off twice as long
	work, wake := w.next()
	if work.entry != nil || !wake.Equal(clock.Now().Add(workerLimits().RetryMinimum)) {
		t.Fatal("wrong earliest retry", work.show, wake)
	}
	clock.advance(workerLimits().RetryMinimum)
	work, _ = w.next()
	if work.show != first {
		t.Fatal("longer retry ran early", work.show)
	}
	w.complete(work, nil)
	work, wake = w.next()
	if work.entry != nil || !wake.Equal(clock.Now().Add(workerLimits().RetryMinimum)) {
		t.Fatal("lost second-space retry", work.show, wake)
	}
}

func TestStreamWorkerDrainStopsArmedPeriodicTimer(t *testing.T) {
	coordinator, _ := newCoordinator(t)
	clock := newWorkerClock()
	worker, err := newStreamWorker(coordinator, workerLimits(), clock)
	if err != nil {
		t.Fatal(err)
	}
	// One completed generation is waiting for its periodic reconciliation.
	if err := coordinator.reserve(testShow, StreamRunning, false); err != nil {
		t.Fatal(err)
	}
	work, _ := worker.next()
	worker.complete(work, nil)
	if err := worker.BindRuntime(workerRuntimeFunc(func(context.Context) (*Facade, error) {
		t.Error("draining an idle worker must not dispatch another reconciliation")
		return nil, ErrStreamRuntimeUnavailable
	})); err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitWorker(t, func() bool {
		clock.mu.Lock()
		defer clock.mu.Unlock()
		return len(clock.timers) == 1
	})
	if err := worker.drain(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(clock.timers) != 0 {
		t.Fatal("worker left an armed timer after draining")
	}
}
