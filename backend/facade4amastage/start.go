package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

// Going live for a free text show (Sheet 1d, G1 and C-5, approved by the
// owner 2026-11-16; docs/slice10-plan.md). A text show goes live only when
// the host presses Go live; nothing happens automatically at the planned
// time. The window is from 30 minutes before the planned start until 24
// hours after it, and a live show ends by itself 6 hours after going live
// (the sweep job of slice 11), so Go live sets sweepAt = now + 6 h.

// StartShow makes a scheduled free text show live (Sheet 1d, A), for the
// Space's owner or admins (anyone else: ErrShowNotFound, whatever the show;
// the role is read before any show read). The pre-transaction checks are
// exactly Publish's and Cancel's (planShow); only then, without the calendar
// port: ErrCalendarUnavailable. One transaction reads the show and then its
// calendar entry, and now from the clock inside each attempt, checks (in
// order) that the show is a free text show (no charge, no refund, level
// text: ErrInvalidState), that a live show answers as it is now (2 reads, 0
// writes; a repeat, or two admins at once, both answer the show with its
// date, tolerating a missing entry or one without a start), that any state
// but scheduled is refused (ErrInvalidState), that the entry exists
// (ErrShowEntryNotFound), is not cancelled (ErrInvalidState) and has a start
// (else ErrCalendarUnavailable: a faulty adapter fails closed), and that now
// is not before start − 30 minutes nor at or after start + 24 hours
// (ErrInvalidState). Then it writes: the public note's v and at with the
// stamp state live (one bump, no removal) and open's v, and the show's state
// (live) and sweepAt (now + 6 h). Controls C are not read or written (C-6);
// the calendar entry is not written. A successful Go live: 3 reads, 3
// writes, plus the role check. Nothing is written on any refusal.
func (f *Facade) StartShow(ctx context.Context, caller Caller, req ShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	if f.showEntries == nil {
		return nil, ErrCalendarUnavailable
	}
	var s *dbo4amastage.ShowDbo
	var p *PlannedShow
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		switch {
		case s.Charge != nil || s.Refund != nil || s.LevelKind() != dbo4amastage.LevelText:
			// Not a free text show, in any state (as Publish and Cancel;
			// checked before any state branch).
			return ErrInvalidState
		case s.State == dbo4amastage.ShowStateLive:
			// Already live: the show as it is now, nothing written. A repeat,
			// or a second Go live at the same time, is not an error.
			entry, err := f.readEntryBrief(ctx, tx, show)
			if errors.Is(err, ErrShowEntryNotFound) || (entry != nil && entry.Start.IsZero()) {
				entry, err = nil, nil // answered without a date
			}
			p = publishedShow(show, s, entry)
			return err
		case s.State != dbo4amastage.ShowStateScheduled:
			// Planning, ended, cancelled (the job's included) or any other
			// state: not startable.
			return ErrInvalidState
		}
		entry, err := f.readEntryBrief(ctx, tx, show)
		if err != nil {
			return err
		}
		now := f.clock()
		if entry.Canceled {
			return ErrInvalidState
		}
		if entry.Start.IsZero() {
			return fmt.Errorf("%w: %w", ErrCalendarUnavailable, errNoStart)
		}
		if now.Before(entry.Start.Add(-const4amastage.StartLiveWindowMinutes * time.Minute)) {
			return ErrInvalidState
		}
		if !now.Before(entry.Start.Add(const4amastage.NoStartAfterHours * time.Hour)) {
			return ErrInvalidState
		}
		o, oRec, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		openUpdates, err := bump(ctx, tx, o, now, false,
			set(dbo4amastage.StampLive, dbo4amastage.FieldState))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		sweepAt := now.Add(const4amastage.LiveSweepAfterHours * time.Hour)
		s.State = dbo4amastage.ShowStateLive
		s.SweepAt = &sweepAt
		if err := write(ctx, tx, dal4amastage.NewShowKey(show),
			set(s.State, dbo4amastage.FieldState), set(sweepAt, dbo4amastage.FieldSweepAt)); err != nil {
			return err
		}
		p = publishedShow(show, s, entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// readEntryBrief is StartShow's read of the show's entry, without the
// no-start refusal readEntry adds for Publish: it answers a missing entry as
// ErrShowEntryNotFound but returns a dateless brief as it is, so StartShow
// checks the entry in its own order (cancelled first, then no start).
func (f *Facade) readEntryBrief(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	entry, err := f.showEntries.ShowEntryBrief(ctx, tx, show)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, ErrShowEntryNotFound
	}
	return entry, nil
}
