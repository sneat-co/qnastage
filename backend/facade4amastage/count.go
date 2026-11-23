package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

const (
	// countTimeout is the background count's own deadline, apart from any
	// caller's request.
	countTimeout = 2 * time.Minute
	// countRetryGap is how long this instance waits after a failed count
	// before a live build starts another, so failures do not repeat the
	// key scan at the build rate.
	countRetryGap = time.Minute
	// countFlightsMax bounds the shows one instance counts at once and the
	// failed counts it remembers.
	countFlightsMax = 1000
)

// errCountPanicked is a count that panicked: an ordinary count failure, so a
// bug in the count can never end the server process (the review of
// amastage#5, M1).
var errCountPanicked = errors.New("amastage: the count panicked")

// countFlights runs at most one count per show at a time in this instance
// (single flight). Every caller shares the running count's result. Each
// count runs in its own goroutine with its own bounded context, never on a
// public read's request. Other instances can still count the same show at
// the same time: only the read-write transaction makes sure usage is
// written once (docs/slice2-plan.md).
type countFlights struct {
	mu       sync.Mutex
	running  map[dal4amastage.ShowRef]*countFlight
	failedAt map[dal4amastage.ShowRef]time.Time
	// overflowAt is the last failure the full failure memory could not
	// keep. For a minute after it, a live build starts no count for a show
	// the memory does not hold, so the back-off never fails open
	// (docs/slice3-plan.md, A2).
	overflowAt time.Time
	max        int
	stopped    bool            // Shutdown was called: no count starts
	base       context.Context // every count's parent; Shutdown cancels it
	cancel     context.CancelFunc
	wg         sync.WaitGroup // the running counts and their reports, for tests and Shutdown
}

type countFlight struct {
	done  chan struct{}
	usage *dbo4amastage.ShowUsage
	err   error
}

func newCountFlights() *countFlights {
	base, cancel := context.WithCancel(context.Background())
	return &countFlights{running: map[dal4amastage.ShowRef]*countFlight{}, failedAt: map[dal4amastage.ShowRef]time.Time{},
		max: countFlightsMax, base: base, cancel: cancel}
}

// isAnswer tells a count's refusal (not due, not ended) from a failure.
func isAnswer(err error) bool {
	return errors.Is(err, ErrCountNotDue) || errors.Is(err, ErrInvalidState)
}

// backingOff reports whether a live build must wait before counting show
// again: within a minute of its kept failure, or, when the show has no kept
// failure, within a minute of a failure the full memory could not keep.
// Call with mu held.
func (m *countFlights) backingOff(show dal4amastage.ShowRef, now time.Time) bool {
	if at, failed := m.failedAt[show]; failed {
		return now.Sub(at) < countRetryGap
	}
	return !m.overflowAt.IsZero() && now.Sub(m.overflowAt) < countRetryGap
}

// startCount returns the show's running count, or starts one. A live build
// (afterFailureGap) does not start one within a minute of a failed count. It
// answers nil when it starts nothing, and always after Shutdown.
func (f *Facade) startCount(show dal4amastage.ShowRef, afterFailureGap bool) *countFlight {
	m := f.counts
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return nil
	}
	if fl := m.running[show]; fl != nil {
		return fl
	}
	if afterFailureGap && m.backingOff(show, f.clock()) {
		return nil
	}
	if len(m.running) >= m.max {
		return nil
	}
	fl := &countFlight{done: make(chan struct{})}
	m.running[show] = fl
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		fl.usage, fl.err = f.runCount(show)
		failed := fl.err != nil && !isAnswer(fl.err)
		m.mu.Lock()
		delete(m.running, show)
		if failed {
			m.failed(show, f.clock())
		} else {
			delete(m.failedAt, show)
		}
		m.mu.Unlock()
		close(fl.done) // the result is published before the hook runs
		if failed {
			f.reportCountFailure(show, fl.err)
		}
	}()
	return fl
}

// runCount is one background count with its own deadline. A panic in it is
// turned into a count failure.
func (f *Facade) runCount(show dal4amastage.ShowRef) (usage *dbo4amastage.ShowUsage, err error) {
	ctx, cancel := context.WithTimeout(f.counts.base, countTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			usage, err = nil, fmt.Errorf("%w: %v", errCountPanicked, r)
		}
	}()
	return f.countUsage(ctx, show)
}

// reportCountFailure tells the host's hook. A panicking hook is dropped: it
// cannot be told about itself, and it must not end the process.
func (f *Facade) reportCountFailure(show dal4amastage.ShowRef, err error) {
	if f.countFailed == nil {
		return
	}
	defer func() { _ = recover() }()
	f.countFailed(show, err)
}

// failed remembers a failed count, bounded: when full it drops failures
// older than the gap, and if it is still full the failure is not kept but
// its time is (overflowAt), which holds every show the memory does not hold
// back for a minute. Call with mu held.
func (m *countFlights) failed(show dal4amastage.ShowRef, now time.Time) {
	if len(m.failedAt) >= m.max {
		for s, at := range m.failedAt {
			if now.Sub(at) >= countRetryGap {
				delete(m.failedAt, s)
			}
		}
		if len(m.failedAt) >= m.max {
			m.overflowAt = now
			return
		}
	}
	m.failedAt[show] = now
}

// Shutdown stops this instance's counts, for the host to call before it
// exits: no count starts from then on (Live starts none, CountUsage answers
// ErrTryAgain), and Shutdown waits for the running counts and their reports
// to the hook. When ctx ends first, it cancels the running counts and
// answers ctx's error without waiting further. Transactions keep every
// record whole either way.
func (f *Facade) Shutdown(ctx context.Context) error {
	m := f.counts
	m.mu.Lock()
	m.stopped = true
	m.mu.Unlock()
	defer m.cancel()
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// CountUsage makes the count of Sheet E (the server; for the 5-minute sweep
// and the host's summary when they are built): once, from 60 s after End.
// It joins the show's running count in this instance, or starts one, and
// waits for its result. The count runs with its own deadline; ctx bounds
// only the wait.
func (f *Facade) CountUsage(ctx context.Context, show dal4amastage.ShowRef) (*dbo4amastage.ShowUsage, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	fl := f.startCount(show, false)
	if fl == nil {
		return nil, fmt.Errorf("%w: this instance is running as many counts as it holds, or shutting down", ErrTryAgain)
	}
	select {
	case <-fl.done:
		return fl.usage, fl.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
