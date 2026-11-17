// Copyright (c) 2026 Sneat.co
package askstageext

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func runtimeHTTP(t *testing.T, r *Runtime) http.HandlerFunc {
	t.Helper()
	var handler http.HandlerFunc
	r.Extension().Register(extension.NewModuleRegistrationArgs(func(method, path string, h http.HandlerFunc) {
		if method == http.MethodGet {
			handler = h
		}
	}, nil))
	if handler == nil {
		t.Fatal("missing handler")
	}
	return handler
}
func runtimeRequest(h http.HandlerFunc) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, "/v0/askstage/board/bbbbbb/live", nil))
	return w
}
func TestRuntimeSharesHTTPCallbacksAndSweep(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	var calls atomic.Int32
	r := NewRuntime(func(context.Context) (dal.DB, error) { calls.Add(1); return db, nil }, facade4askstage.Options{})
	h := runtimeHTTP(t, r)
	if calls.Load() != 0 {
		t.Fatal("eager DB lookup")
	}
	if w := runtimeRequest(h); w.Code != http.StatusNotFound {
		t.Fatal(w.Code, w.Body.String())
	}
	first, err := r.Facade(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.SweepShows(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	again, err := r.Facade(t.Context())
	if err != nil || first != again || calls.Load() != 1 {
		t.Fatal("different lazy instances", calls.Load(), err)
	}
	if err = r.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Facade(t.Context()); got != nil || !errors.Is(err, api4askstage.ErrShutDown) {
		t.Fatal(got, err)
	}
	if _, err = r.SweepShows(t.Context(), time.Now()); !errors.Is(err, api4askstage.ErrShutDown) {
		t.Fatal(err)
	}
	if w := runtimeRequest(h); w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code, w.Body.String())
	}
	if calls.Load() != 1 {
		t.Fatal("created after shutdown")
	}
}
func TestRuntimeConcurrentFirstAccess(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	var calls atomic.Int32
	r := NewRuntime(func(context.Context) (dal.DB, error) { calls.Add(1); return db, nil }, facade4askstage.Options{})
	const count = 16
	results := make(chan *facade4askstage.Facade, count)
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for range count {
		wg.Add(1)
		go func() { defer wg.Done(); f, err := r.Facade(t.Context()); results <- f; errs <- err }()
	}
	wg.Wait()
	close(results)
	close(errs)
	var first *facade4askstage.Facade
	for f := range results {
		if first == nil {
			first = f
		}
		if f != first || f == nil {
			t.Fatal("not shared")
		}
	}
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	if err := r.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
}
func TestRuntimeDatabaseReadinessRetry(t *testing.T) {
	for _, mode := range []string{"error", "nil DB", "nil provider"} {
		t.Run(mode, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			calls := 0
			fault := errors.New("not ready")
			var provider api4askstage.DBProvider = func(context.Context) (dal.DB, error) {
				calls++
				if calls == 1 {
					if mode == "error" {
						return nil, fault
					}
					return nil, nil
				}
				return db, nil
			}
			if mode == "nil provider" {
				provider = nil
			}
			r := NewRuntime(provider, facade4askstage.Options{})
			if got, err := r.Facade(t.Context()); got != nil || err == nil {
				t.Fatal("readiness accepted", got, err)
			}
			if mode != "nil provider" {
				a, err := r.Facade(t.Context())
				if err != nil || a == nil || calls != 2 {
					t.Fatal(a, err, calls)
				}
			}
			if err := r.Shutdown(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestRuntimeIndependentAndNoLateCreation(t *testing.T) {
	old := current.Load()
	t.Cleanup(func() { current.Store(old) })
	db := sneatcoretesting.NewMemoryDB()
	calls := 0
	r := NewRuntime(func(context.Context) (dal.DB, error) { calls++; return db, nil }, facade4askstage.Options{})
	other := NewRuntime(func(context.Context) (dal.DB, error) { return db, nil }, facade4askstage.Options{})
	a, err := r.Facade(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b, err := other.Facade(t.Context())
	if err != nil || a == b {
		t.Fatal("handles shared", err)
	}
	Extension()
	if current.Load() == r.api || current.Load() == other.api {
		t.Fatal("explicit runtime replaced legacy")
	}
	if err := Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Facade(t.Context()); err != nil || got != a {
		t.Fatal("global stopped explicit", err)
	}
	if err := r.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := other.Facade(t.Context()); err != nil || got != b {
		t.Fatal("other stopped", err)
	}
	unused := NewRuntime(func(context.Context) (dal.DB, error) { t.Error("late provider called"); return db, nil }, facade4askstage.Options{})
	if err := unused.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := unused.Facade(t.Context()); got != nil || !errors.Is(err, api4askstage.ErrShutDown) {
		t.Fatal(got, err)
	}
	if err := other.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
func TestRuntimeShutdownDuringFirstLookup(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	r := NewRuntime(func(context.Context) (dal.DB, error) { calls.Add(1); close(entered); <-release; return db, nil }, facade4askstage.Options{})
	access := make(chan error, 1)
	go func() { _, err := r.Facade(t.Context()); access <- err }()
	<-entered
	stopped := make(chan error, 1)
	go func() { stopped <- r.Shutdown(t.Context()) }()
	close(release)
	if err := <-access; err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if got, err := r.Facade(t.Context()); got != nil || !errors.Is(err, api4askstage.ErrShutDown) || calls.Load() != 1 {
		t.Fatal(got, err, calls.Load())
	}
}
