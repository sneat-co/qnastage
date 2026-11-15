package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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

// countFlights runs at most one count per show at a time in this instance
// (single flight). Every caller shares the running count's result. Each
// count runs in its own goroutine with its own bounded context, never on a
// public read's request. Other instances can still count the same show at
// the same time: only the read-write transaction makes sure usage is
// written once (docs/slice2-plan.md).
type countFlights struct {
	mu       sync.Mutex
	running  map[dal4askstage.ShowRef]*countFlight
	failedAt map[dal4askstage.ShowRef]time.Time
	max      int
	wg       sync.WaitGroup // the running counts, for tests and shutdown
}

type countFlight struct {
	done  chan struct{}
	usage *dbo4askstage.ShowUsage
	err   error
}

func newCountFlights() *countFlights {
	return &countFlights{running: map[dal4askstage.ShowRef]*countFlight{}, failedAt: map[dal4askstage.ShowRef]time.Time{}, max: countFlightsMax}
}

// isAnswer tells a count's refusal (not due, not ended) from a failure.
func isAnswer(err error) bool {
	return errors.Is(err, ErrCountNotDue) || errors.Is(err, ErrInvalidState)
}

// startCount returns the show's running count, or starts one. A live build
// (afterFailureGap) does not start one within a minute of a failed count. It
// answers nil when it starts nothing.
func (f *Facade) startCount(show dal4askstage.ShowRef, afterFailureGap bool) *countFlight {
	m := f.counts
	m.mu.Lock()
	defer m.mu.Unlock()
	if fl := m.running[show]; fl != nil {
		return fl
	}
	if at, failed := m.failedAt[show]; afterFailureGap && failed && f.clock().Sub(at) < countRetryGap {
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
		ctx, cancel := context.WithTimeout(context.Background(), countTimeout)
		defer cancel()
		fl.usage, fl.err = f.countUsage(ctx, show)
		m.mu.Lock()
		delete(m.running, show)
		switch {
		case fl.err == nil || isAnswer(fl.err):
			delete(m.failedAt, show)
		default:
			m.failed(show, f.clock())
		}
		m.mu.Unlock()
		if fl.err != nil && !isAnswer(fl.err) && f.countFailed != nil {
			f.countFailed(show, fl.err) // before the waiters are released
		}
		close(fl.done)
	}()
	return fl
}

// failed remembers a failed count, bounded: when full it drops failures
// older than the gap, and if it is still full the failure is not kept.
// Call with mu held.
func (m *countFlights) failed(show dal4askstage.ShowRef, now time.Time) {
	if len(m.failedAt) >= m.max {
		for s, at := range m.failedAt {
			if now.Sub(at) >= countRetryGap {
				delete(m.failedAt, s)
			}
		}
		if len(m.failedAt) >= m.max {
			return
		}
	}
	m.failedAt[show] = now
}

// CountUsage makes the count of Sheet E (the server; for the 5-minute sweep
// and the host's summary when they are built): once, from 60 s after End.
// It joins the show's running count in this instance, or starts one, and
// waits for its result. The count runs with its own deadline; ctx bounds
// only the wait.
func (f *Facade) CountUsage(ctx context.Context, show dal4askstage.ShowRef) (*dbo4askstage.ShowUsage, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	fl := f.startCount(show, false)
	if fl == nil {
		return nil, fmt.Errorf("%w: this instance is running as many counts as it holds", ErrTryAgain)
	}
	select {
	case <-fl.done:
		return fl.usage, fl.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
