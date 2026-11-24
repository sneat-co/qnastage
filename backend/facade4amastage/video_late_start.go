package facade4amastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// All six private diagnostic codes describe a late start on the same ended
// show. The "only" forms indicate that accounting has retired its own work.
const (
	lateStopWithSweep   = "late_start_stop_pending"
	lateStopOnly        = "late_start_stop_only"
	lateStopRunning     = "late_start_stop_running"
	lateStopRunningOnly = "late_start_stop_running_only"
	lateStopDirty       = "late_start_stop_again"
	lateStopDirtyOnly   = "late_start_stop_again_only"
)

func pendingLateStop(s *dbo4amastage.ShowDbo) bool {
	if s.Stream == nil {
		return false
	}
	switch s.Stream.LastError {
	case lateStopWithSweep, lateStopOnly, lateStopRunning, lateStopRunningOnly, lateStopDirty, lateStopDirtyOnly:
		return true
	}
	return false
}

func retireVideoSweep(s *dbo4amastage.ShowDbo) update.Update {
	if pendingLateStop(s) {
		code := lateStopOnly
		switch s.Stream.LastError {
		case lateStopRunning, lateStopRunningOnly:
			code = lateStopRunningOnly
		case lateStopDirty, lateStopDirtyOnly:
			code = lateStopDirtyOnly
		}
		return set(code, dbo4amastage.FieldStream, "lastError")
	}
	return set(nil, dbo4amastage.FieldSweepAt)
}

func sameVideoStart(a, b *dbo4amastage.ShowDbo) bool {
	if a.Kind != dbo4amastage.ShowKind || a.LevelKind() != dbo4amastage.LevelVideo || a.StampID == "" || a.StampID != b.StampID ||
		a.LiveAt == nil || b.LiveAt == nil || !a.LiveAt.Equal(*b.LiveAt) || a.PurchaseID != b.PurchaseID || (a.Charge == nil) != (b.Charge == nil) {
		return false
	}
	return a.Charge == nil || a.Charge.ID == b.Charge.ID
}

func (f *Facade) verifyVideoStartResult(ctx context.Context, show dal4amastage.ShowRef, original *dbo4amastage.ShowDbo, failed bool) (terminal bool, err error) {
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		terminal = false
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) {
			return ErrInvalidState
		}
		key := dal4amastage.NewShowKey(show)
		switch s.State {
		case dbo4amastage.ShowStateLive:
			if failed {
				return write(ctx, tx, key, set(StreamErrorStart, dbo4amastage.FieldStream, "lastError"))
			}
			return nil
		case dbo4amastage.ShowStateEnded:
			terminal = true
			if pendingLateStop(s) {
				// An in-flight Stop may already have taken effect when this Start
				// reached the provider. Its delayed acknowledgement cannot retire us.
				switch s.Stream.LastError {
				case lateStopRunning:
					return write(ctx, tx, key, set(lateStopDirty, dbo4amastage.FieldStream, "lastError"))
				case lateStopRunningOnly:
					return write(ctx, tx, key, set(lateStopDirtyOnly, dbo4amastage.FieldStream, "lastError"))
				}
				return nil
			}
			if s.SweepAt == nil {
				return write(ctx, tx, key, set(lateStopOnly, dbo4amastage.FieldStream, "lastError"), set(f.clock(), dbo4amastage.FieldSweepAt))
			}
			return write(ctx, tx, key, set(lateStopWithSweep, dbo4amastage.FieldStream, "lastError"))
		default:
			return ErrInvalidState
		}
	})
	return terminal, err
}

func (f *Facade) stopLateVideo(ctx context.Context, show dal4amastage.ShowRef, original *dbo4amastage.ShowDbo) error {
	var until time.Time
	key := dal4amastage.NewShowKey(show)
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		until = time.Time{}
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) || s.State != dbo4amastage.ShowStateEnded {
			return ErrInvalidState
		}
		if !pendingLateStop(s) {
			return nil
		}
		now := f.clock()
		code := s.Stream.LastError
		if code != lateStopOnly && code != lateStopWithSweep && s.SweepAt != nil && now.Before(*s.SweepAt) {
			return nil
		}
		if f.streamer == nil {
			return ErrRoomUnavailable
		}
		// The due-show sweep takes over after process loss. Use native Firestore
		// timestamp precision so the exact deadline survives a physical roundtrip.
		until = now.UTC().Truncate(time.Microsecond).Add(2 * endStreamStopTimeout)
		claim := lateStopRunning
		if code == lateStopOnly || code == lateStopRunningOnly || code == lateStopDirtyOnly {
			claim = lateStopRunningOnly
		}
		return write(ctx, tx, key, set(claim, dbo4amastage.FieldStream, "lastError"), set(until, dbo4amastage.FieldSweepAt))
	})
	if err != nil || until.IsZero() {
		return err
	}
	stopCtx, cancel := context.WithTimeout(ctx, endStreamStopTimeout)
	err = f.stopTerminalStream(stopCtx, show, false)
	cancel()
	if err != nil {
		// The durable deadline makes a lost or failed request retryable.
		return ErrStreamFailed
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) || s.State != dbo4amastage.ShowStateEnded {
			return ErrInvalidState
		}
		now := f.clock()
		if !pendingLateStop(s) || s.SweepAt == nil || !s.SweepAt.Equal(until) || !now.Before(until) {
			return nil
		}
		code := s.Stream.LastError
		switch code {
		case lateStopDirty, lateStopDirtyOnly:
			ready := lateStopWithSweep
			if code == lateStopDirtyOnly {
				ready = lateStopOnly
			}
			return write(ctx, tx, key, set(ready, dbo4amastage.FieldStream, "lastError"), set(now, dbo4amastage.FieldSweepAt))
		case lateStopRunningOnly:
			return write(ctx, tx, key, set("", dbo4amastage.FieldStream, "lastError"), set(nil, dbo4amastage.FieldSweepAt))
		case lateStopRunning:
			// Hand the deadline back to the existing count/billing sweep.
			if s.EndedAt != nil && s.EndedAt.Add(countWait).After(now) {
				now = s.EndedAt.Add(countWait)
			}
			return write(ctx, tx, key, set("", dbo4amastage.FieldStream, "lastError"), set(now, dbo4amastage.FieldSweepAt))
		}
		return nil
	})
}
