package facade4askstage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"sync"
	"time"
)

// VideoOperations coordinates native video operations by exact Space and show.
// Share its zero-value pointer across facades for the same database and provider.
// Construct separate coordinators for different databases.
type VideoOperations struct {
	mu    sync.Mutex
	shows map[dal4askstage.ShowRef]*videoOperation
}
type videoOperation struct {
	token chan struct{}
	refs  int
}

func (v *VideoOperations) acquire(ctx context.Context, show dal4askstage.ShowRef) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v.mu.Lock()
	if v.shows == nil {
		v.shows = make(map[dal4askstage.ShowRef]*videoOperation)
	}
	op := v.shows[show]
	if op == nil {
		op = &videoOperation{token: make(chan struct{}, 1)}
		op.token <- struct{}{}
		v.shows[show] = op
	}
	op.refs++
	v.mu.Unlock()
	drop := func() {
		v.mu.Lock()
		op.refs--
		if op.refs == 0 {
			delete(v.shows, show)
		}
		v.mu.Unlock()
	}
	select {
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	case <-op.token:
	}
	var once sync.Once
	release := func() { once.Do(func() { op.token <- struct{}{}; drop() }) }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// videoStartAuthority deliberately does not admit an event host. Configured
// membership is owning, same-session authority; the legacy nil-port branch is
// retained for compatibility and its global role read is NOT atomic with tx.
func (f *Facade) videoStartAuthority(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, caller Caller) error {
	if f.roomMemberAccess == nil {
		return f.planner(ctx, caller, show.SpaceID)
	}
	access, err := f.roomMemberAccess.ReadRoomMemberAccess(ctx, tx, show, caller.UserID)
	if err != nil {
		return err
	}
	if err = access.Validate(); err != nil {
		return err
	}
	if !access.Member || (!access.Owner && !access.Admin) {
		return ErrShowNotFound
	}
	return nil
}

// videoDispatchSnapshot narrows changes made outside this Facade. The lock
// remains held through dispatch, but this is not a cross-process fence.
func (f *Facade) videoDispatchSnapshot(ctx context.Context, caller Caller, show dal4askstage.ShowRef, expected showclock4askstage.ShowClock) (s *dbo4askstage.ShowDbo, p *PlannedShow, err error) {
	if err = ctx.Err(); err != nil {
		return
	}
	err = f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *paymentus.DirectChargeFundingRequest) error {
		if err := f.videoStartAuthority(ctx, tx, show, caller); err != nil {
			return err
		}
		var err error
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		if approved != nil && (entry.ID != show.ShowID || entry.Canceled) {
			return ErrInvalidState
		}
		if s.State != dbo4askstage.ShowStateLive || s.LevelKind() != dbo4askstage.LevelVideo || s.LiveAt == nil || entry.Canceled {
			return ErrInvalidState
		}
		if err := f.videoPurchaseGate(ctx, tx, show, s, approved); err != nil {
			if errors.Is(err, ErrVideoNotAvailable) {
				return ErrInvalidState
			}
			return err
		}
		current := showclock4askstage.ShowClock{Planned: entry.Start.UTC().Truncate(time.Second), LiveAt: s.LiveAt.UTC(), Extensions: s.Extensions, Demo: s.IsDemo()}
		// These are current stored grant facts, not a new go-live cutoff policy.
		if current.Planned.IsZero() || current.LiveAt.IsZero() || current.LiveAt.Nanosecond() != 0 || current.Extensions < 0 || current.Extensions > current.Limits().MaxExtensions || s.GrantedMinutes != int(current.Limit()/time.Minute) || !current.LiveAt.Equal(expected.LiveAt) || current.Extensions != expected.Extensions || !current.Planned.Equal(expected.Planned) || !current.ClosesAt().After(f.clock()) {
			return ErrInvalidState
		}
		p = publishedShow(show, s, entry)
		return nil
	})
	return
}
