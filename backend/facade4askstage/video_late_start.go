package facade4askstage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Both diagnostic values refer to the authorized live generation on this
// terminal show. Only the second owns the entire sweep deadline.
const (
	lateStopWithSweep = "late_start_stop_pending"
	lateStopOnly      = "late_start_stop_only"
)

func pendingLateStop(s *dbo4askstage.ShowDbo) bool {
	return s.Stream != nil && (s.Stream.LastError == lateStopWithSweep || s.Stream.LastError == lateStopOnly)
}

// Once the count or billing work has finished, the media retry owns the
// remaining deadline. Its acknowledgement can then retire it.
func retireVideoSweep(s *dbo4askstage.ShowDbo) update.Update {
	if pendingLateStop(s) {
		return set(lateStopOnly, dbo4askstage.FieldStream, "lastError")
	}
	return set(nil, dbo4askstage.FieldSweepAt)
}

func sameVideoStart(a, b *dbo4askstage.ShowDbo) bool {
	if a.Kind != dbo4askstage.ShowKind || a.LevelKind() != dbo4askstage.LevelVideo || a.StampID == "" || a.StampID != b.StampID ||
		a.LiveAt == nil || b.LiveAt == nil || !a.LiveAt.Equal(*b.LiveAt) || a.PurchaseID != b.PurchaseID || (a.Charge == nil) != (b.Charge == nil) {
		return false
	}
	return a.Charge == nil || a.Charge.ID == b.Charge.ID
}

func (f *Facade) verifyVideoStartResult(ctx context.Context, show dal4askstage.ShowRef, original *dbo4askstage.ShowDbo, failed bool) (terminal bool, err error) {
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		terminal = false
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) {
			return ErrInvalidState
		}
		key := dal4askstage.NewShowKey(show)
		switch s.State {
		case dbo4askstage.ShowStateLive:
			if failed {
				return write(ctx, tx, key, set(StreamErrorStart, dbo4askstage.FieldStream, "lastError"))
			}
			return nil
		case dbo4askstage.ShowStateEnded:
			terminal = true
			if pendingLateStop(s) {
				return nil
			}
			if s.SweepAt == nil {
				return write(ctx, tx, key, set(lateStopOnly, dbo4askstage.FieldStream, "lastError"), set(f.clock(), dbo4askstage.FieldSweepAt))
			}
			return write(ctx, tx, key, set(lateStopWithSweep, dbo4askstage.FieldStream, "lastError"))
		default:
			return ErrInvalidState
		}
	})
	return terminal, err
}

func (f *Facade) stopLateVideo(ctx context.Context, show dal4askstage.ShowRef, original *dbo4askstage.ShowDbo) error {
	var armed bool
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) || s.State != dbo4askstage.ShowStateEnded {
			return ErrInvalidState
		}
		armed = pendingLateStop(s)
		return nil
	})
	if err != nil || !armed {
		return err
	}
	if f.streamer == nil {
		return ErrRoomUnavailable
	}
	stopCtx, cancel := context.WithTimeout(ctx, endStreamStopTimeout)
	err = f.streamer.StopStream(stopCtx, show)
	cancel()
	if err != nil {
		// Keep the durable diagnostic. Provider errors can contain private target URLs.
		return ErrStreamFailed
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) || s.State != dbo4askstage.ShowStateEnded {
			return ErrInvalidState
		}
		if !pendingLateStop(s) {
			return nil
		}
		changes := []update.Update{set("", dbo4askstage.FieldStream, "lastError")}
		if s.Stream.LastError == lateStopOnly {
			changes = append(changes, set(nil, dbo4askstage.FieldSweepAt))
		}
		return write(ctx, tx, dal4askstage.NewShowKey(show), changes...)
	})
}
