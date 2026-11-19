// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
)

type coordinatorDriver struct {
	start, update, stop, recover           int
	startErr, syncErr, stopErr, recoverErr error
	onStart                                func(context.Context)
	onStop                                 func(context.Context)
	onSync                                 func(context.Context)
}

func (d *coordinatorDriver) StartStream(ctx context.Context, _ dal4askstage.ShowRef, _ VideoStream) error {
	d.start++
	if d.onStart != nil {
		d.onStart(ctx)
	}
	return d.startErr
}
func (d *coordinatorDriver) SyncStream(ctx context.Context, _ dal4askstage.ShowRef, _ string) error {
	d.update++
	if d.onSync != nil {
		d.onSync(ctx)
	}
	return d.syncErr
}
func (d *coordinatorDriver) StopStream(ctx context.Context, _ dal4askstage.ShowRef) error {
	d.stop++
	if d.onStop != nil {
		d.onStop(ctx)
	}
	return d.stopErr
}
func (d *coordinatorDriver) RecoverStream(context.Context, dal4askstage.ShowRef) error {
	d.recover++
	return d.recoverErr
}
func newCoordinator(t *testing.T) (*StreamCoordinator, *coordinatorDriver) {
	t.Helper()
	d := &coordinatorDriver{}
	x, err := NewStreamCoordinator(d, StreamCoordinatorLimits{MaxTrackedLocations: 2, CleanupBudget: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return x, d
}
func coordinatorVideo() VideoStream {
	return VideoStream{Target: StreamTarget{URL: "rtmp://synthetic.test/live", Key: "private-test-target"}, MaxDuration: time.Minute, Overlay: "mark"}
}
func TestStreamCoordinatorTransitions(t *testing.T) {
	x, d := newCoordinator(t)
	ctx := t.Context()
	s := testShow
	if err := x.SyncStream(ctx, s, "overlay"); !errors.Is(err, ErrStreamNotRunning) || d.update != 0 {
		t.Fatal(err)
	}
	if err := x.StopStream(ctx, s); err != nil || d.stop != 0 {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := x.StartStream(ctx, s, coordinatorVideo()); err != nil {
			t.Fatal(err)
		}
	}
	if d.start != 2 || x.Snapshot().Obligations[0].State != StreamRunning {
		t.Fatal(d)
	}
	if err := x.SyncStream(ctx, s, "new"); err != nil || d.update != 1 {
		t.Fatal(err)
	}
	d.syncErr = errors.New("private-test-target")
	d.stopErr = d.syncErr
	if err := x.SyncStream(ctx, s, "new"); !errors.Is(err, ErrStreamCleanupRequired) || strings.Contains(err.Error(), "private-test-target") {
		t.Fatal(err)
	}
	if err := x.StartStream(ctx, s, coordinatorVideo()); !errors.Is(err, ErrStreamCleanupRequired) || d.start != 2 {
		t.Fatal(err)
	}
	if err := x.SyncStream(ctx, s, "new"); !errors.Is(err, ErrStreamCleanupRequired) || d.update != 2 {
		t.Fatal(err)
	}
	d.stopErr = nil
	if err := x.SyncStream(ctx, s, "new"); !errors.Is(err, ErrStreamNotRunning) || len(x.Snapshot().Obligations) != 0 {
		t.Fatal(err)
	}
	if err := x.SyncStream(ctx, s, "new"); !errors.Is(err, ErrStreamNotRunning) || d.update != 2 {
		t.Fatal(err)
	}
	d.syncErr = nil
	if err := x.StartStream(ctx, s, coordinatorVideo()); err != nil {
		t.Fatal(err)
	}
	if err := x.StopStream(ctx, s); err != nil || len(x.Snapshot().Obligations) != 0 {
		t.Fatal(err)
	}
}
func TestStreamCoordinatorUnknownStartCapacityAndRecovery(t *testing.T) {
	x, d := newCoordinator(t)
	x.limits.MaxTrackedLocations = 1
	ctx := t.Context()
	s := testShow
	other := s
	other.ShowID = "sh_bbbbbbbbbbbbbbbbbbbb"
	d.startErr = errors.New("private-test-target")
	d.stopErr = errors.New("stop")
	if err := x.StartStream(ctx, s, coordinatorVideo()); !errors.Is(err, ErrStreamCleanupRequired) {
		t.Fatal(err)
	}
	if err := x.StartStream(ctx, other, coordinatorVideo()); !errors.Is(err, ErrStreamCoordinatorCapacity) || d.start != 1 {
		t.Fatal(err, d.start)
	}
	if err := x.RecoverKnownLocation(ctx, other); !errors.Is(err, ErrStreamCoordinatorCapacity) || d.recover != 0 {
		t.Fatal(err)
	}
	d.stopErr = nil
	d.startErr = nil
	if err := x.StartStream(ctx, s, coordinatorVideo()); err != nil {
		t.Fatal(err)
	} // explicit retry after cleanup
	d.recoverErr = errors.New("candidate read failed")
	if err := x.RecoverKnownLocation(ctx, s); !errors.Is(err, ErrStreamRecoveryRequired) {
		t.Fatal(err)
	}
	if err := x.StopStream(ctx, s); !errors.Is(err, ErrStreamRecoveryRequired) {
		t.Fatal(err)
	}
	if err := x.StartStream(ctx, s, coordinatorVideo()); !errors.Is(err, ErrStreamRecoveryRequired) {
		t.Fatal(err)
	}
	if err := x.SyncStream(ctx, s, "mark"); !errors.Is(err, ErrStreamRecoveryRequired) {
		t.Fatal(err)
	}
	d.recoverErr = nil
	if err := x.RecoverKnownLocation(ctx, s); err != nil || len(x.Snapshot().Obligations) != 0 {
		t.Fatal(err)
	}
	d.startErr = context.Canceled
	if err := x.StartStream(ctx, other, coordinatorVideo()); !errors.Is(err, context.Canceled) || len(x.Snapshot().Obligations) != 0 {
		t.Fatal(err)
	}
}
func TestStreamCoordinatorShutdownRetainsOwnership(t *testing.T) {
	x, d := newCoordinator(t)
	ctx := t.Context()
	s := testShow
	if err := x.StartStream(ctx, s, coordinatorVideo()); err != nil {
		t.Fatal(err)
	}
	d.stopErr = errors.New("private-test-target")
	out, err := x.Shutdown(ctx)
	if !errors.Is(err, ErrStreamCleanupRequired) || out.Closed || len(out.Obligations) != 1 {
		t.Fatal(out, err)
	}
	out.Obligations[0].State = StreamRunning
	if x.Snapshot().Obligations[0].State != StreamCleanupRequired {
		t.Fatal("aliased snapshot")
	}
	if err := x.StartStream(ctx, s, coordinatorVideo()); !errors.Is(err, ErrStreamCoordinatorClosing) {
		t.Fatal(err)
	}
	d.stopErr = nil
	if err := x.SyncStream(ctx, s, "mark"); !errors.Is(err, ErrStreamNotRunning) {
		t.Fatal(err)
	}
	out, err = x.Shutdown(ctx)
	if err != nil || !out.Closed {
		t.Fatal(out, err)
	}
	if err := x.RecoverKnownLocation(ctx, s); !errors.Is(err, ErrStreamCoordinatorClosing) {
		t.Fatal(err)
	}
	// Recovery remains independently necessary while shutting down.
	y, e := newCoordinator(t)
	e.recoverErr = errFault
	if err := y.RecoverKnownLocation(ctx, s); err == nil {
		t.Fatal("recover")
	}
	out, err = y.Shutdown(ctx)
	if !errors.Is(err, ErrStreamRecoveryRequired) || out.Closed {
		t.Fatal(out, err)
	}
	e.recoverErr = nil
	if err := y.RecoverKnownLocation(ctx, s); err != nil {
		t.Fatal(err)
	}
	if out, err = y.Shutdown(ctx); err != nil || !out.Closed {
		t.Fatal(out, err)
	}
}
func TestStreamCoordinatorShutdownDuringIgnoredCancellation(t *testing.T) {
	x, d := newCoordinator(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	d.onStart = func(context.Context) { close(entered); <-release }
	done := make(chan error, 1)
	go func() { done <- x.StartStream(t.Context(), testShow, coordinatorVideo()) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("Start not entered")
	}
	short, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	out, err := x.Shutdown(short)
	if !errors.Is(err, context.DeadlineExceeded) || out.Closed || len(out.Obligations) != 1 {
		t.Fatal(out, err)
	}
	// Snapshot is nonblocking while the driver holds the operation token.
	if x.Snapshot().Obligations[0].State != StreamCleanupRequired {
		t.Fatal("reservation lost")
	}
	once.Do(func() { close(release) })
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := x.StartStream(t.Context(), testShow, coordinatorVideo()); !errors.Is(err, ErrStreamCoordinatorClosing) {
		t.Fatal(err)
	}
	out, err = x.Shutdown(t.Context())
	if err != nil || !out.Closed || d.stop != 1 {
		t.Fatal(out, err, d.stop)
	}
}
func TestStreamCoordinatorValidationAndCancellation(t *testing.T) {
	if _, err := NewStreamCoordinator(nil, StreamCoordinatorLimits{1, time.Second}); err == nil {
		t.Fatal("nil")
	}
	if _, err := NewStreamCoordinator(&coordinatorDriver{}, StreamCoordinatorLimits{}); err == nil {
		t.Fatal("limits")
	}
	x, d := newCoordinator(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := []func(context.Context, dal4askstage.ShowRef) error{
		func(c context.Context, s dal4askstage.ShowRef) error { return x.StartStream(c, s, coordinatorVideo()) },
		func(c context.Context, s dal4askstage.ShowRef) error { return x.SyncStream(c, s, "mark") }, x.StopStream, x.RecoverKnownLocation,
	}
	for _, call := range calls {
		if err := call(ctx, testShow); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if err := call(t.Context(), dal4askstage.ShowRef{}); err == nil {
			t.Fatal("invalid show")
		}
	}
	if d.start+d.update+d.stop+d.recover != 0 {
		t.Fatal(d)
	}
	if err := x.StartStream(t.Context(), testShow, VideoStream{}); err == nil {
		t.Fatal("target")
	}
	// Deterministic cancellation immediately after taking the token.
	c := &cancelOnAcquired{Context: t.Context()}
	if _, err := x.acquire(c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := opaqueStreamError(fmt.Errorf("unsafe: %w", context.DeadlineExceeded)); !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "unsafe") {
		t.Fatal(err)
	}
}
func TestStreamCoordinatorShutdownBudgetAndSnapshotOrdering(t *testing.T) {
	x, d := newCoordinator(t)
	s2 := testShow
	s2.ShowID = "sh_bbbbbbbbbbbbbbbbbbbb"
	s3 := s2
	s3.SpaceID = "another"
	for _, s := range []dal4askstage.ShowRef{testShow, s2} {
		if err := x.StartStream(t.Context(), s, coordinatorVideo()); err != nil {
			t.Fatal(err)
		}
	}
	if x.Snapshot().Obligations[0].Show.ShowID >= x.Snapshot().Obligations[1].Show.ShowID {
		t.Fatal("order")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.onStop = func(c context.Context) {
		if c.Err() != nil {
			t.Fatal("cleanup inherited cancellation")
		}
		cancel()
	}
	out, err := x.Shutdown(ctx)
	if !errors.Is(err, context.Canceled) || len(out.Obligations) != 1 || out.Closed {
		t.Fatal(out, err)
	}
	y, _ := newCoordinator(t)
	_ = y.StartStream(t.Context(), testShow, coordinatorVideo())
	_ = y.StartStream(t.Context(), s3, coordinatorVideo())
	if y.Snapshot().Obligations[0].Show.SpaceID != "another" {
		t.Fatal("space order")
	}
}

func TestStreamCoordinatorCancellationAfterCleanupNeverRestarts(t *testing.T) {
	x, d := newCoordinator(t)
	d.startErr = errFault
	d.stopErr = errFault
	if err := x.StartStream(t.Context(), testShow, coordinatorVideo()); !errors.Is(err, ErrStreamCleanupRequired) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.startErr = nil
	d.stopErr = nil
	d.onStop = func(c context.Context) {
		cancel()
		if c.Err() != nil {
			t.Fatal("cleanup canceled")
		}
	}
	if err := x.StartStream(ctx, testShow, coordinatorVideo()); !errors.Is(err, context.Canceled) || d.start != 1 || len(x.Snapshot().Obligations) != 0 {
		t.Fatal(err, d.start)
	}
}

type simulcastTestDriver struct{ *coordinatorDriver }

func (d simulcastTestDriver) ValidateSimulcast(_, _ StreamTarget) error { return nil }
func TestStreamCoordinatorSimulcastCapability(t *testing.T) {
	x, d := newCoordinator(t)
	first := StreamTarget{URL: "rtmps://first.example.test/live", Key: "synthetic-one"}
	second := StreamTarget{URL: "rtmps://second.example.test/live", Key: "synthetic-two"}
	if !errors.Is(x.ValidateSimulcast(first, second), ErrRoomUnavailable) {
		t.Fatal("legacy driver reported simulcast support")
	}
	if err := validateVideoTargets(&first, &second, d); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal(err)
	}
	invalid := StreamTarget{}
	if err := validateVideoTargets(&first, &invalid, x); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	if err := validateVideoTargets(&first, &first, x); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	x.driver = simulcastTestDriver{d}
	for _, distinct := range []StreamTarget{{URL: "RTMPS://FIRST.EXAMPLE.TEST/LIVE", Key: first.Key}, {URL: "RTMPS://FIRST.EXAMPLE.TEST/live", Key: "Synthetic-one"}} {
		if err := validateVideoTargets(&first, &distinct, x); err != nil {
			t.Fatal("case-sensitive path or key was conflated", err)
		}
	}
	if err := validateVideoTargets(&first, &second, x); err != nil {
		t.Fatal(err)
	}
}
