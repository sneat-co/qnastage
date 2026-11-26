// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

// StreamDriver is a consumer-owned boundary. The host binds one shared stage
// streamer, not raw competing provider sends. Errors MUST be opaque, without
// target/credential text. The coordinator additionally discards arbitrary errors.
type StreamDriver interface {
	ShowStreamer
	ShowStreamSynchronizer
	RecoverStream(context.Context, dal4qnastage.ShowRef) error
}

type StreamCoordinatorLimits struct {
	MaxTrackedLocations int
	CleanupBudget       time.Duration
}

func (l StreamCoordinatorLimits) Validate() error {
	if l.MaxTrackedLocations <= 0 || l.CleanupBudget <= 0 {
		return ErrStreamCoordinatorConfig
	}
	return nil
}

var (
	ErrStreamCoordinatorConfig   = errors.New("invalid stream coordinator configuration")
	ErrStreamCoordinatorCapacity = errors.New("stream coordinator capacity exhausted")
	ErrStreamCoordinatorClosing  = errors.New("stream coordinator is closing")
	ErrStreamOperation           = errors.New("stream operation failed")
	ErrStreamCleanupRequired     = errors.New("stream cleanup remains required")
	ErrStreamRecoveryRequired    = errors.New("known-location stream recovery remains required")
	ErrStreamNotRunning          = errors.New("stream requires an explicit start")
)

type StreamCoordinatorState string

const (
	StreamRunning          StreamCoordinatorState = "running"
	StreamCleanupRequired  StreamCoordinatorState = "cleanup_required"
	StreamRecoveryRequired StreamCoordinatorState = "recovery_required"
)

type StreamObligation struct {
	Show       dal4qnastage.ShowRef
	State      StreamCoordinatorState
	RetryAfter time.Time
	Diagnostic string
}

// StreamShutdown is a detached snapshot, not a provider/fleet absence proof.
type StreamShutdown struct {
	Closed      bool
	Obligations []StreamObligation
}

// StreamCoordinator owns one process's bounded stream registry. It is not a
// worker, durable delivery mechanism or cross-replica fence. Do not mount until
// single-owner lifetime, recovery discovery and event synchronization are proved.
// Metadata mutex is never held during driver calls; op serializes all sends.
type StreamCoordinator struct {
	driver          StreamDriver
	limits          StreamCoordinatorLimits
	op              chan struct{}
	mu              sync.Mutex
	entries         map[dal4qnastage.ShowRef]*streamEntry
	closing, closed bool
	worker          *StreamWorker
	used            bool
	// failedAdoptions remembers shows whose adoption failed, until their next
	// successful start, so a sync does not resume, update and stop in a loop.
	failedAdoptions map[dal4qnastage.ShowRef]struct{}
}

func NewStreamCoordinator(driver StreamDriver, limits StreamCoordinatorLimits) (*StreamCoordinator, error) {
	if driver == nil {
		return nil, ErrStreamCoordinatorConfig
	}
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	x := &StreamCoordinator{driver: driver, limits: limits, op: make(chan struct{}, 1), entries: map[dal4qnastage.ShowRef]*streamEntry{}}
	x.op <- struct{}{}
	return x, nil
}
func (x *StreamCoordinator) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-x.op:
	}
	release := func() { x.op <- struct{}{}; x.wakeWorker() }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
func (x *StreamCoordinator) state(show dal4qnastage.ShowRef) (StreamCoordinatorState, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	entry := x.entries[show]
	if entry == nil {
		return "", x.closing
	}
	return entry.state, x.closing
}
func (x *StreamCoordinator) reserve(show dal4qnastage.ShowRef, state StreamCoordinatorState, starting bool) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.closed {
		return ErrStreamCoordinatorClosing
	}
	if _, ok := x.entries[show]; !ok && len(x.entries) >= x.limits.MaxTrackedLocations {
		return ErrStreamCoordinatorCapacity
	}
	entry := x.entries[show]
	if entry == nil {
		entry = &streamEntry{}
		x.entries[show] = entry
	}
	entry.state = state
	entry.starting = starting
	if starting {
		entry.layout = StreamLayoutAutomatic
	}
	entry.markDirty()
	x.used = true
	return nil
}
func (x *StreamCoordinator) forget(show dal4qnastage.ShowRef) {
	x.mu.Lock()
	delete(x.entries, show)
	x.mu.Unlock()
}
func opaqueStreamError(err error) error {
	if err == nil {
		return nil
	}
	// Never wrap the supplied error: even an otherwise classified provider error
	// may contain a target in its message or an unsafe Unwrap payload.
	if errors.Is(err, context.Canceled) {
		return errors.Join(ErrStreamOperation, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(ErrStreamOperation, context.DeadlineExceeded)
	}
	return ErrStreamOperation
}

// stopLocked retains recovery barriers even when an ordinary Stop succeeds.
func (x *StreamCoordinator) stopLocked(ctx context.Context, show dal4qnastage.ShowRef) error {
	state, _ := x.state(show)
	if state == "" {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), x.limits.CleanupBudget)
	defer cancel()
	err := opaqueStreamError(x.driver.StopStream(cleanup, show))
	if state == StreamRecoveryRequired {
		return errors.Join(ErrStreamRecoveryRequired, err)
	}
	if err != nil {
		_ = x.reserve(show, StreamCleanupRequired, false)
		return errors.Join(ErrStreamCleanupRequired, err)
	}
	x.forget(show)
	return nil
}

// StreamResume is a running stream's picture after a restart: never a
// destination or key. Background holds the URLs stored at go-live.
type StreamResume struct {
	Mark       string
	Background StreamBackgroundURLs
	Vertical   bool
}

// StreamResumer is an optional StreamDriver capability (the host: meetingus
// StageStream.Resume): take over a stream this process did not start,
// sending nothing to its destinations. Without it a restarted process keeps
// refusing Sync (ErrStreamNotRunning), as before. The host must assert its
// binding at compile time (var _ facade4qnastage.StreamResumer = ...), since
// a mismatched method silently disables adoption. It is not a cross-process
// fence: two instances may both adopt one stream, which only doubles updates.
type StreamResumer interface {
	ResumeStream(ctx context.Context, show dal4qnastage.ShowRef, r StreamResume) error
}

// adopt takes over a running stream this process does not track. It is a
// no-op for a tracked one, and without a resumer. A failed resume, or no room
// to track the stream, is a failed start: the stream is stopped (fail
// closed), and the show is not adopted again until a successful start.
func (x *StreamCoordinator) adopt(ctx context.Context, show dal4qnastage.ShowRef, r StreamResume) error {
	resumer, ok := x.driver.(StreamResumer)
	if !ok {
		return nil
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	if state, closing := x.state(show); state != "" || closing {
		return nil
	}
	if x.adoptionFailed(show) {
		return ErrStreamNotRunning
	}
	if err := x.reserve(show, StreamCleanupRequired, false); err != nil {
		x.markAdoptionFailed(show)
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), x.limits.CleanupBudget)
		defer cancel()
		return errors.Join(err, opaqueStreamError(x.driver.StopStream(cleanup, show)))
	}
	if err := opaqueStreamError(resumer.ResumeStream(ctx, show, r)); err != nil {
		x.markAdoptionFailed(show)
		return errors.Join(err, x.stopLocked(ctx, show))
	}
	_ = x.reserve(show, StreamRunning, false)
	x.setAdopted(show, true)
	return nil
}

func (x *StreamCoordinator) setAdopted(show dal4qnastage.ShowRef, v bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e := x.entries[show]; e != nil {
		e.adopted = v
	}
}

func (x *StreamCoordinator) wasAdopted(show dal4qnastage.ShowRef) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	e := x.entries[show]
	return e != nil && e.adopted
}

func (x *StreamCoordinator) adoptionFailed(show dal4qnastage.ShowRef) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	_, failed := x.failedAdoptions[show]
	return failed
}

// markAdoptionFailed is bounded like the tracked locations: past the bound
// the oldest memory is dropped (a later adoption may then retry once).
func (x *StreamCoordinator) markAdoptionFailed(show dal4qnastage.ShowRef) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.failedAdoptions == nil {
		x.failedAdoptions = map[dal4qnastage.ShowRef]struct{}{}
	}
	if len(x.failedAdoptions) >= x.limits.MaxTrackedLocations {
		clear(x.failedAdoptions)
	}
	x.failedAdoptions[show] = struct{}{}
}

func (x *StreamCoordinator) forgetAdoptionFailure(show dal4qnastage.ShowRef) {
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.failedAdoptions, show)
}

// SetStreamBanner passes the lower third to a driver that can show it, for a
// stream this process runs (else ErrStreamNotRunning). The coordinator's
// state is in-process: it assumes one host instance runs the streams (see
// the backend README), so a banner sent to another instance answers
// ErrStreamNotRunning. A driver error is
// opaque and never stops the stream: the banner is decoration.
func (x *StreamCoordinator) SetStreamBanner(ctx context.Context, show dal4qnastage.ShowRef, b StreamBanner) error {
	setter, ok := x.driver.(StreamBannerSetter)
	if !ok {
		return ErrRoomUnavailable
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	if state, _ := x.state(show); state != StreamRunning {
		return ErrStreamNotRunning
	}
	return opaqueStreamError(setter.SetStreamBanner(ctx, show, b))
}

// ValidateVertical checks the concrete driver before the go-live transaction commits.
func (x *StreamCoordinator) ValidateVertical(landscape, portrait StreamTarget) error {
	d, ok := x.driver.(verticalCapability)
	if !ok {
		return ErrRoomUnavailable
	}
	return d.ValidateVertical(landscape, portrait)
}

// verticalOnly reports a driver answer that is only the portrait feed's:
// exactly the bare sentinel (never one joined with another failure), for a
// stream started with a portrait destination. Landscape runs, so the entry
// stays running and the sentinel is answered.
func verticalOnly(err error, vertical bool) bool {
	return vertical && err == ErrVerticalStreamFailed //nolint:errorlint // exactly the bare sentinel
}

func (x *StreamCoordinator) setVertical(show dal4qnastage.ShowRef, v bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e := x.entries[show]; e != nil {
		e.vertical = v
	}
}

func (x *StreamCoordinator) isVertical(show dal4qnastage.ShowRef) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	e := x.entries[show]
	return e != nil && e.vertical
}

// ValidateSimulcast checks the concrete driver before the go-live transaction commits.
func (x *StreamCoordinator) ValidateSimulcast(first, second StreamTarget) error {
	d, ok := x.driver.(simulcastCapability)
	if !ok {
		return ErrRoomUnavailable
	}
	return d.ValidateSimulcast(first, second)
}

func (x *StreamCoordinator) StartStream(ctx context.Context, show dal4qnastage.ShowRef, s VideoStream) error {
	if err := validateShow(show); err != nil {
		return err
	}
	if err := validateVideoTargets(&s.Target, s.SecondTarget, x.driver); err != nil {
		return err
	}
	if err := validateVertical(&s.Target, s.SecondTarget, s.Vertical, x); err != nil {
		return err
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	state, closing := x.state(show)
	if closing {
		return ErrStreamCoordinatorClosing
	}
	if !x.admitWorkerUse() {
		return ErrStreamWorkerNotReady
	}
	if state == StreamRecoveryRequired {
		return ErrStreamRecoveryRequired
	}
	if state == StreamCleanupRequired {
		if err := x.stopLocked(ctx, show); err != nil {
			return err
		}
	}
	// Cleanup deliberately ignores request cancellation. Recheck before a new
	// send so a successful cleanup cannot lead to Start on an expired request.
	if err := ctx.Err(); err != nil {
		return err
	}
	// Reserve before any potentially applied send; do not store s or its target.
	if err := x.reserve(show, StreamCleanupRequired, true); err != nil {
		return err
	}
	defer x.setStarting(show, false)
	driverErr := x.driver.StartStream(ctx, show, s)
	if verticalOnly(driverErr, s.Vertical != nil) {
		_ = x.reserve(show, StreamRunning, false)
		x.setVertical(show, true)
		x.setAdopted(show, false)
		x.forgetAdoptionFailure(show)
		return ErrVerticalStreamFailed
	}
	if err := opaqueStreamError(driverErr); err != nil {
		return errors.Join(err, x.stopLocked(ctx, show))
	}
	_ = x.reserve(show, StreamRunning, false)
	x.setVertical(show, s.Vertical != nil)
	x.setAdopted(show, false)
	x.forgetAdoptionFailure(show)
	return nil
}
func (x *StreamCoordinator) SyncStream(ctx context.Context, show dal4qnastage.ShowRef, overlay string) error {
	if err := validateShow(show); err != nil {
		return err
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	return x.syncLocked(ctx, show, overlay)
}

func (x *StreamCoordinator) syncLocked(ctx context.Context, show dal4qnastage.ShowRef, overlay string) error {
	return x.updatePictureLocked(ctx, show, func() error { return x.driver.SyncStream(ctx, show, overlay) })
}

// StreamLayoutAvailable reports a driver with preset support.
func (x *StreamCoordinator) StreamLayoutAvailable() bool {
	setter, ok := x.driver.(StreamLayoutSetter)
	return ok && setter.StreamLayoutAvailable()
}

// CurrentStreamLayout reports a layout confirmed by this stream owner.
func (x *StreamCoordinator) CurrentStreamLayout(show dal4qnastage.ShowRef) StreamLayoutPreset {
	x.mu.Lock()
	defer x.mu.Unlock()
	if entry := x.entries[show]; entry != nil && entry.state == StreamRunning && !x.closing {
		return entry.layout
	}
	return ""
}

// SetStreamLayout serializes the layout update with participant changes and stops.
func (x *StreamCoordinator) SetStreamLayout(ctx context.Context, show dal4qnastage.ShowRef, preset StreamLayoutPreset) error {
	setter, ok := x.driver.(StreamLayoutSetter)
	if !ok || !setter.StreamLayoutAvailable() {
		return ErrRoomUnavailable
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	return x.applyLayoutLocked(ctx, show, preset, func() error { return setter.SetStreamLayout(ctx, show, preset) })
}

// StreamQuestionFocusAvailable reports a driver that can render a question card.
func (x *StreamCoordinator) StreamQuestionFocusAvailable() bool {
	setter, ok := x.driver.(StreamQuestionFocusSetter)
	return ok && setter.StreamQuestionFocusAvailable()
}

func (x *StreamCoordinator) SetStreamQuestionFocus(ctx context.Context, show dal4qnastage.ShowRef, question string) error {
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	return x.setQuestionFocusLocked(ctx, show, question)
}

func (x *StreamCoordinator) setQuestionFocusLocked(ctx context.Context, show dal4qnastage.ShowRef, question string) error {
	setter, ok := x.driver.(StreamQuestionFocusSetter)
	if !ok || !setter.StreamQuestionFocusAvailable() {
		return ErrRoomUnavailable
	}
	return x.applyLayoutLocked(ctx, show, StreamLayoutQuestion, func() error {
		return setter.SetStreamQuestionFocus(ctx, show, question)
	})
}

func (x *StreamCoordinator) applyLayoutLocked(ctx context.Context, show dal4qnastage.ShowRef, preset StreamLayoutPreset, apply func() error) error {
	err := x.updatePictureLocked(ctx, show, apply)
	if err == nil || errors.Is(err, ErrVerticalStreamFailed) {
		x.mu.Lock()
		x.entries[show].layout = preset
		x.mu.Unlock()
	}
	return err
}

func (x *StreamCoordinator) updatePictureLocked(ctx context.Context, show dal4qnastage.ShowRef, update func() error) error {
	state, closing := x.state(show)
	if state == StreamRecoveryRequired {
		return ErrStreamRecoveryRequired
	}
	if state == "" {
		return ErrStreamNotRunning
	}
	if closing || state == StreamCleanupRequired {
		return errors.Join(ErrStreamNotRunning, x.stopLocked(ctx, show))
	}
	driverErr := update()
	if verticalOnly(driverErr, x.isVertical(show)) {
		return ErrVerticalStreamFailed
	}
	if err := opaqueStreamError(driverErr); err != nil {
		if x.wasAdopted(show) {
			// Any Sync driver error on an adopted stream (fail closed,
			// nobody on air, or any other provider failure) stops it and
			// marks the adoption failed, so the next Sync does not adopt it
			// again: no resume/stop loop.
			x.markAdoptionFailed(show)
		}
		return errors.Join(err, x.stopLocked(ctx, show))
	}
	return nil
}
func (x *StreamCoordinator) StopStream(ctx context.Context, show dal4qnastage.ShowRef) error {
	if err := validateShow(show); err != nil {
		return err
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	return x.stopLocked(ctx, show)
}
func (x *StreamCoordinator) RecoverKnownLocation(ctx context.Context, show dal4qnastage.ShowRef) error {
	if err := validateShow(show); err != nil {
		return err
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return errors.Join(ErrStreamRecoveryRequired, err)
	}
	defer release()
	if err := x.reserve(show, StreamRecoveryRequired, false); err != nil {
		return err
	}
	if err := opaqueStreamError(x.driver.RecoverStream(ctx, show)); err != nil {
		return errors.Join(ErrStreamRecoveryRequired, err)
	}
	x.forget(show)
	return nil
}

// Snapshot never waits for a provider call and contains no credential/error text.
func (x *StreamCoordinator) Snapshot() StreamShutdown {
	x.mu.Lock()
	defer x.mu.Unlock()
	out := StreamShutdown{Closed: x.closed, Obligations: make([]StreamObligation, 0, len(x.entries))}
	for show, entry := range x.entries {
		out.Obligations = append(out.Obligations, StreamObligation{Show: show, State: entry.state, RetryAfter: entry.retryAfter, Diagnostic: entry.diagnostic})
	}
	sort.Slice(out.Obligations, func(i, j int) bool {
		a, b := out.Obligations[i].Show, out.Obligations[j].Show
		if a.SpaceID != b.SpaceID {
			return a.SpaceID < b.SpaceID
		}
		return a.ShowID < b.ShowID
	})
	return out
}

// Shutdown closes Start admission immediately. A timeout never detaches an
// active call or discards obligations. Retain this object and dependencies until
// cleanup/recovery succeeds; a process exit still loses this memory.
func (x *StreamCoordinator) Shutdown(ctx context.Context) (StreamShutdown, error) {
	x.mu.Lock()
	x.closing = true
	worker := x.worker
	x.mu.Unlock()
	if worker != nil {
		if err := worker.drain(ctx); err != nil {
			return x.Snapshot(), errors.Join(ErrVideoSyncUnresolved, err)
		}
	}
	release, err := x.acquire(ctx)
	if err != nil {
		return x.Snapshot(), errors.Join(ErrVideoSyncUnresolved, err)
	}
	defer release()
	var failures []error
	for _, o := range x.Snapshot().Obligations {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		if err := x.stopLocked(ctx, o.Show); err != nil {
			failures = append(failures, err)
		}
	}
	x.mu.Lock()
	x.closed = len(x.entries) == 0
	x.mu.Unlock()
	return x.Snapshot(), errors.Join(failures...)
}
