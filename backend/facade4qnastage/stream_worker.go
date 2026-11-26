// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

var (
	ErrStreamWorkerNotReady     = errors.New("stream worker is not ready")
	ErrStreamWorkerConfig       = errors.New("invalid stream worker configuration or binding")
	ErrStreamRuntimeUnavailable = errors.New("stream runtime is unavailable or inconsistent")
)

// All delivery timing is explicit local policy, not a durable delivery promise.
type StreamWorkerLimits struct{ AttemptTimeout, RetryMinimum, RetryMaximum, ReconcileInterval time.Duration }

func (l StreamWorkerLimits) Validate() error {
	if l.AttemptTimeout <= 0 || l.RetryMinimum <= 0 || l.RetryMaximum < l.RetryMinimum || l.ReconcileInterval <= 0 {
		return ErrStreamWorkerConfig
	}
	return nil
}

// StreamRuntime is implemented by the ONE owning qnastageext.Runtime without a
// reverse dependency. Resolve its facade on each attempt, never cache another.
type StreamRuntime interface {
	Facade(context.Context) (*Facade, error)
}

// Nonzero-size immutable tokens avoid generation overflow and pointer equality
// of distinct zero-size allocations. Only current/ack/in-flight tokens survive.
type streamGeneration struct{ value byte }
type streamEntry struct {
	state                    StreamCoordinatorState
	starting                 bool
	generation, ack          *streamGeneration
	retryAfter, nextPeriodic time.Time
	retryDelay               time.Duration
	diagnostic               string
	// vertical: the running stream was started with a portrait destination.
	vertical bool
	// adopted: this process took the stream over (Resume) and has not
	// started it since.
	adopted bool
	layout  StreamLayoutPreset
}

func (e *streamEntry) markDirty() { e.generation = &streamGeneration{value: 1} }

type streamTimer interface {
	C() <-chan time.Time
	Stop()
}
type streamClock interface {
	Now() time.Time
	NewTimer(time.Duration) streamTimer
}
type wallStreamClock struct{}

func (wallStreamClock) Now() time.Time { return time.Now() }
func (wallStreamClock) NewTimer(d time.Duration) streamTimer {
	return wallStreamTimer{time.NewTimer(d)}
}

type wallStreamTimer struct{ t *time.Timer }

func (t wallStreamTimer) C() <-chan time.Time { return t.t.C }
func (t wallStreamTimer) Stop()               { t.t.Stop() }

// StreamWorker adds in-process convergence to the coordinator's SAME bounded
// registry. Wake channel carries no locations and is never the work ledger.
// All fields except immutable limits/clock/wake are guarded by owner.mu.
type StreamWorker struct {
	owner           *StreamCoordinator
	limits          StreamWorkerLimits
	clock           streamClock
	wake            chan struct{}
	runtime         StreamRuntime
	resolved        *Facade
	started, active bool
	cancel          context.CancelFunc
	done            chan struct{}
	cursor          int
}

func NewStreamWorker(owner *StreamCoordinator, limits StreamWorkerLimits) (*StreamWorker, error) {
	return newStreamWorker(owner, limits, wallStreamClock{})
}
func newStreamWorker(owner *StreamCoordinator, limits StreamWorkerLimits, clock streamClock) (*StreamWorker, error) {
	if owner == nil {
		return nil, ErrStreamWorkerConfig
	}
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if owner.worker != nil || owner.used || owner.closing {
		return nil, ErrStreamWorkerConfig
	}
	w := &StreamWorker{owner: owner, limits: limits, clock: clock, wake: make(chan struct{}, 1)}
	owner.worker = w
	return w, nil
}
func (w *StreamWorker) BindRuntime(runtime StreamRuntime) error {
	w.owner.mu.Lock()
	defer w.owner.mu.Unlock()
	if runtime == nil || w.runtime != nil || w.started || w.owner.closing {
		return ErrStreamWorkerConfig
	}
	w.runtime = runtime
	return nil
}
func (w *StreamWorker) Start(ctx context.Context) error {
	if ctx == nil {
		return ErrStreamWorkerConfig
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	w.owner.mu.Lock()
	defer w.owner.mu.Unlock()
	if w.runtime == nil || w.started || w.owner.closing {
		return ErrStreamWorkerNotReady
	}
	ctx, w.cancel = context.WithCancel(ctx)
	w.done = make(chan struct{})
	w.started = true
	w.active = true
	go w.loop(ctx)
	return nil
}
func (w *StreamWorker) signal() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Hint accepts canceled postcommit contexts, never retains them or allocates a
// location. Advancing dirtiness does NOT lower a failed entry's retry deadline.
func (w *StreamWorker) Hint(_ context.Context, show dal4qnastage.ShowRef) {
	if validateShow(show) != nil {
		return
	}
	w.owner.mu.Lock()
	if !w.owner.closing {
		if entry := w.owner.entries[show]; entry != nil {
			entry.markDirty()
		}
	}
	w.owner.mu.Unlock()
	w.signal()
}
func (x *StreamCoordinator) wakeWorker() {
	x.mu.Lock()
	w := x.worker
	x.mu.Unlock()
	if w != nil {
		w.signal()
	}
}

// admitWorkerUse atomically closes worker attachment before checking readiness.
// Recovery closes attachment in reserve, under the same metadata mutex.
func (x *StreamCoordinator) admitWorkerUse() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.used = true
	return x.worker == nil || x.worker.active
}
func (x *StreamCoordinator) setStarting(show dal4qnastage.ShowRef, v bool) {
	x.mu.Lock()
	if e := x.entries[show]; e != nil {
		e.starting = v
		if !v {
			e.markDirty()
		}
	}
	x.mu.Unlock()
}

type streamWork struct {
	show       dal4qnastage.ShowRef
	entry      *streamEntry
	generation *streamGeneration
}

// next is called by the sole loop. A stable rotating selection prevents equal
// due entries (including continually invalidated ones) from starving siblings.
func (w *StreamWorker) next() (streamWork, time.Time) {
	x := w.owner
	x.mu.Lock()
	defer x.mu.Unlock()
	keys := make([]dal4qnastage.ShowRef, 0, len(x.entries))
	for show := range x.entries {
		keys = append(keys, show)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].SpaceID != keys[j].SpaceID {
			return keys[i].SpaceID < keys[j].SpaceID
		}
		return keys[i].ShowID < keys[j].ShowID
	})
	var earliest time.Time
	now := w.clock.Now()
	for n := 0; n < len(keys); n++ {
		i := (w.cursor + n) % len(keys)
		show := keys[i]
		e := x.entries[show]
		if e.starting || e.state == StreamRecoveryRequired {
			continue
		}
		due := e.nextPeriodic
		if e.generation != e.ack || e.state == StreamCleanupRequired {
			due = now
		}
		if due.IsZero() {
			due = now
		}
		if e.retryAfter.After(due) {
			due = e.retryAfter
		}
		if !due.After(now) {
			w.cursor = (i + 1) % len(keys)
			return streamWork{show, e, e.generation}, time.Time{}
		}
		if earliest.IsZero() || due.Before(earliest) {
			earliest = due
		}
	}
	return streamWork{}, earliest
}
func (w *StreamWorker) complete(work streamWork, err error) {
	x := w.owner
	x.mu.Lock()
	defer x.mu.Unlock()
	e := x.entries[work.show]
	if e != work.entry {
		return
	}
	now := w.clock.Now()
	if err != nil {
		if e.retryDelay == 0 {
			e.retryDelay = w.limits.RetryMinimum
		} else if e.retryDelay > w.limits.RetryMaximum/2 {
			e.retryDelay = w.limits.RetryMaximum
		} else {
			e.retryDelay *= 2
		}
		e.retryAfter = now.Add(e.retryDelay)
		e.diagnostic = "sync_unresolved"
		return
	}
	// A newer hint remains dirty; acknowledge only the captured immutable token.
	e.ack = work.generation
	e.retryAfter = time.Time{}
	e.retryDelay = 0
	e.diagnostic = ""
	e.nextPeriodic = now.Add(w.limits.ReconcileInterval)
}
func (w *StreamWorker) attempt(ctx context.Context, work streamWork) error {
	f, err := w.runtime.Facade(ctx)
	if err != nil || f == nil || f.streamer != w.owner || f.videoSynchronizer != w.owner {
		return ErrStreamRuntimeUnavailable
	}
	w.owner.mu.Lock()
	if w.resolved == nil {
		w.resolved = f
	}
	same := w.resolved == f
	w.owner.mu.Unlock()
	if !same {
		return ErrStreamRuntimeUnavailable
	}

	return f.syncVideoStream(ctx, work.show, w.owner, &work)
}
func (w *StreamWorker) loop(ctx context.Context) {
	defer func() {
		w.owner.mu.Lock()
		w.active = false
		w.owner.closing = true
		w.owner.mu.Unlock()
		close(w.done)
	}()
	for {
		if ctx.Err() != nil {
			return
		}
		work, due := w.next()
		if work.entry != nil {
			attempt, cancel := context.WithTimeout(ctx, w.limits.AttemptTimeout)
			err := w.attempt(attempt, work)
			cancel()
			w.complete(work, err)
			continue
		}
		var timer streamTimer
		var tick <-chan time.Time
		if !due.IsZero() {
			timer = w.clock.NewTimer(max(due.Sub(w.clock.Now()), 0))
			tick = timer.C()
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-w.wake:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}
func (w *StreamWorker) drain(ctx context.Context) error {
	w.owner.mu.Lock()
	cancel, done := w.cancel, w.done
	w.owner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
