package facade4qnastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type coordinatedStreamer struct {
	start func(context.Context, dal4qnastage.ShowRef, VideoStream) error
	stop  func(context.Context, dal4qnastage.ShowRef) error
}

func (s coordinatedStreamer) StartStream(c context.Context, r dal4qnastage.ShowRef, v VideoStream) error {
	return s.start(c, r, v)
}
func (s coordinatedStreamer) StopStream(c context.Context, r dal4qnastage.ShowRef) error {
	return s.stop(c, r)
}

func TestVideoStartEndCoordinationPreventsLateStart(t *testing.T) {
	v := newVideoEnv(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var roomCalls atomic.Int32
	v.f.showRoom = endTestRetime(func(ctx context.Context, _ dal4qnastage.ShowRef, _ time.Time) error {
		if roomCalls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	var startedAfterEnd atomic.Bool
	v.f.streamer = coordinatedStreamer{start: func(context.Context, dal4qnastage.ShowRef, VideoStream) error {
		startedAfterEnd.Store(v.stored().State == dbo4qnastage.ShowStateEnded)
		return nil
	}, stop: func(context.Context, dal4qnastage.ShowRef) error { return nil }}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	startDone := make(chan error, 1)
	go func() { _, err := v.f.StartVideoShow(ctx, organiser, v.req()); startDone <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// End cannot commit while this Facade's Start still owns an external step.
	endCtx, endCancel := context.WithTimeout(ctx, 50*time.Millisecond)
	_, endErr := v.f.EndShow(endCtx, hostUser, v.show)
	endCancel()
	close(release)
	if err := <-startDone; err != nil {
		t.Fatal(err)
	}
	if !errors.Is(endErr, context.DeadlineExceeded) || startedAfterEnd.Load() {
		t.Fatalf("End while Start pending: err=%v, Start dispatched after End=%v", endErr, startedAfterEnd.Load())
	}
	if _, err := v.f.EndShow(ctx, hostUser, v.show); err != nil {
		t.Fatal(err)
	}
}

type cancelOnAcquired struct {
	context.Context
	checks atomic.Int32
}

func (c *cancelOnAcquired) Err() error {
	if c.checks.Add(1) > 1 {
		return context.Canceled
	}
	return nil
}
func TestVideoOperationLockCancellationAndCleanup(t *testing.T) {
	var ops VideoOperations
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ops.acquire(ctx, testShow); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := ops.acquire(&cancelOnAcquired{Context: t.Context()}, testShow); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	held, err := ops.acquire(t.Context(), testShow)
	if err != nil {
		t.Fatal(err)
	}
	other := testShow
	other.ShowID = "other"
	free, err := ops.acquire(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	free()
	free()
	waitCtx, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := ops.acquire(waitCtx, testShow); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	ops.mu.Lock()
	if len(ops.shows) != 1 || ops.shows[testShow].refs != 1 {
		t.Fatal("lost holder/retained waiter", ops.shows)
	}
	ops.mu.Unlock()
	held()
	held()
	ops.mu.Lock()
	defer ops.mu.Unlock()
	if len(ops.shows) != 0 {
		t.Fatal("lock entries leaked")
	}
}

func TestVideoConfiguredStartAuthority(t *testing.T) {
	for _, mode := range []string{"owner", "admin", "host_only", "nonmember", "invalid", "read_error", "bad_target", "no_calendar", "no_room"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			prohibitLegacyMember(v.f)
			reads := 0
			v.f.roomMemberAccess = memberReadFunc(func(_ context.Context, tx dal.ReadSession, s dal4qnastage.ShowRef, u string) (RoomMemberAccess, error) {
				reads++
				if tx == nil || s != v.show || u != organiser.UserID {
					t.Fatal("wrong owning authority context")
				}
				a := RoomMemberAccess{Member: true, ContactID: "owner_contact", Owner: true}
				switch mode {
				case "admin":
					a.Owner = false
					a.Admin = true
				case "host_only":
					a.Owner = false
					a.Roles = []string{"host"}
				case "nonmember":
					a = RoomMemberAccess{}
				case "invalid":
					a.ContactID = ""
				case "read_error":
					return RoomMemberAccess{}, errFault
				}
				return a, nil
			})
			req := v.req()
			if mode == "bad_target" {
				req.Target = &StreamTarget{}
			}
			if mode == "no_calendar" {
				v.f.showEntries = nil
			}
			if mode == "no_room" {
				v.f.showRoom = nil
			}
			_, err := v.f.StartVideoShow(t.Context(), organiser, req)
			if mode == "owner" || mode == "admin" {
				if err != nil || reads != 3 || len(v.stream.starts) != 1 { // pre-check, go-live, dispatch
					t.Fatal(reads, err)
				}
				return
			}
			if err == nil || len(v.stream.starts) != 0 || v.stored().State != dbo4qnastage.ShowStateScheduled {
				t.Fatal("unsafe refusal", mode, err)
			}
			switch mode {
			case "host_only", "nonmember":
				if !errors.Is(err, ErrShowNotFound) {
					t.Fatal(err)
				}
			case "read_error":
				if !errors.Is(err, errFault) {
					t.Fatal(err)
				}
			}
		})
	}
}

type dispatchCalendar struct {
	ShowEntryPort
	mode string
}

func (c dispatchCalendar) ShowEntryBrief(ctx context.Context, tx dal.ReadwriteTransaction, s dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	if c.mode == "calendar_error" {
		return nil, errFault
	}
	b, err := c.ShowEntryPort.ShowEntryBrief(ctx, tx, s)
	if err != nil {
		return nil, err
	}
	copy := *b
	if c.mode == "calendar_cancel" {
		copy.Canceled = true
	}
	if c.mode == "calendar_move" {
		copy.Start = copy.Start.Add(time.Hour)
	}
	return &copy, nil
}
func TestVideoFreshDispatchRefusesChangedAuthorityAndState(t *testing.T) {
	for _, mode := range []string{"authority_removed", "authority_error", "ended", "text", "grant_changed", "extensions_changed", "live_changed", "live_missing", "expired", "calendar_error", "calendar_cancel", "calendar_move", "request_cancel", "legacy_authority"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			retimed := false
			if mode != "legacy_authority" {
				prohibitLegacyMember(v.f)
				v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
					a := RoomMemberAccess{Member: true, ContactID: "owner_contact", Owner: true}
					if retimed && mode == "authority_removed" {
						a.Owner = false
						a.Roles = []string{"host"}
					}
					if retimed && mode == "authority_error" {
						return a, errFault
					}
					return a, nil
				})
			}
			v.f.showRoom = endTestRetime(func(context.Context, dal4qnastage.ShowRef, time.Time) error {
				retimed = true
				if mode == "request_cancel" {
					cancel()
				}
				if mode == "legacy_authority" {
					v.f.spaceRoles = &fakeSpaceRoles{err: errFault}
				}
				if strings.HasPrefix(mode, "calendar_") {
					v.f.showEntries = dispatchCalendar{ShowEntryPort: v.f.showEntries, mode: mode}
				}
				if mode == "expired" {
					v.clock.t = v.clock.t.Add(122 * time.Minute)
				}
				s := v.stored()
				switch mode {
				case "ended":
					s.State = dbo4qnastage.ShowStateEnded
				case "text":
					s.Level.Kind = dbo4qnastage.LevelText
				case "grant_changed":
					s.GrantedMinutes++
				case "extensions_changed":
					s.Extensions++
					s.GrantedMinutes += 30
				case "live_changed":
					at := s.LiveAt.Add(time.Second)
					s.LiveAt = &at
				case "live_missing":
					s.LiveAt = nil
				default:
					return nil
				}
				v.setRecord(dal4qnastage.NewShowKey(v.show), s)
				return nil
			})
			_, err := v.f.StartVideoShow(ctx, organiser, v.req())
			if err == nil || !retimed || len(v.stream.starts) != 0 {
				t.Fatal("stale dispatch", mode, err)
			}
			v.f.videoOps.mu.Lock()
			defer v.f.videoOps.mu.Unlock()
			if len(v.f.videoOps.shows) != 0 {
				t.Fatal("error leaked lock")
			}
		})
	}
}
func TestVideoFailureReportingCanReenterAfterUnlock(t *testing.T) {
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.tick()
	v.room.err = errors.New("room")
	v.stream.err = errors.New("stop")
	var failures []error
	v.f.videoFailed = func(s dal4qnastage.ShowRef, err error) {
		failures = append(failures, err)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, got := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(got, ErrInvalidState) {
			t.Fatalf("reporter could not reenter: %v", got)
		}
	}
	if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
	if len(failures) != 2 || !errors.Is(failures[0], v.stream.err) || !errors.Is(failures[1], v.room.err) {
		t.Fatal(failures)
	}
}
func TestVideoCanceledStartAndEndDoNotAuthorize(t *testing.T) {
	v := newVideoEnv(t)
	prohibitLegacyMember(v.f)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := v.f.EndShow(ctx, hostUser, v.show); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestVideoStartStructuralPrivacy(t *testing.T) {
	for _, mode := range []string{"space", "show", "anonymous", "legacy_error"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			req := v.req()
			caller := organiser
			v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
				t.Fatal("structurally invalid request read authority")
				return RoomMemberAccess{}, nil
			})
			want := ErrShowNotFound
			switch mode {
			case "space":
				req.SpaceID = ""
				want = ErrBadRequest
			case "show":
				req.ShowID = "bad"
			case "anonymous":
				caller = Caller{}
			case "legacy_error":
				v.f.roomMemberAccess = nil
				v.f.spaceRoles = &fakeSpaceRoles{err: errFault}
				req.ShowID = "bad"
				req.Target = &StreamTarget{}
				want = errFault
			}
			if _, err := v.f.StartVideoShow(t.Context(), caller, req); !errors.Is(err, want) {
				t.Fatal(mode, err)
			}
			if len(v.room.closes) != 0 || len(v.stream.starts) != 0 {
				t.Fatal("invalid identity reached ports")
			}
		})
	}
}

type cancelAfterDispatchDB struct {
	dal.TransactionCoordinator
	n      int
	cancel context.CancelFunc
}

func (d *cancelAfterDispatchDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, options ...dal.TransactionOption) error {
	d.n++
	err := d.TransactionCoordinator.RunReadwriteTransaction(ctx, fn, options...)
	if d.n == 2 && err == nil {
		d.cancel()
	}
	return err
}
func TestVideoCancellationAfterFinalReadBlocksDispatch(t *testing.T) {
	v := newVideoEnv(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// n: -1 skips the read-only pre-check; the cancel follows the dispatch read.
	v.f.db = &cancelAfterDispatchDB{TransactionCoordinator: v.db, n: -1, cancel: cancel}
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(v.room.closes) != 1 || len(v.stream.starts) != 0 {
		t.Fatal("canceled after final read dispatched")
	}
}
func TestVideoIgnoredCancellationRetainsLockUntilPortReturns(t *testing.T) {
	v := newVideoEnv(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	v.f.showRoom = endTestRetime(func(context.Context, dal4qnastage.ShowRef, time.Time) error {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		return nil
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := v.f.StartVideoShow(ctx, organiser, v.req()); done <- err }()
	<-entered
	cancel()
	waiting, stop := context.WithTimeout(t.Context(), 25*time.Millisecond)
	_, err := v.f.EndShow(waiting, hostUser, v.show)
	stop()
	close(release)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("detached in-flight port", err)
	}
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(v.stream.starts) != 0 {
		t.Fatal("canceled Start dispatched")
	}
	if _, err = v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
		t.Fatal(err)
	}
}
