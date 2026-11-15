package facade4askstage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Cancelling a free show before it goes live (the owner, 2026-11-15, revision
// 14's still-to-ask item 8: "Yes"; backstage docs/askstage/SHOW_DATING_SHEET.md,
// Sheet 1b, "Cancel before the start"; docs/slice8-plan.md). The show page
// reads "Cancelled", and its calendar entry is cancelled in the same
// transaction (D3, D5). Only an unpaid show: one with a charge is refused,
// and nothing about money is touched.

// CancelShow cancels a published show that has not gone live (state
// scheduled), for the Space's owner or admins (anyone else: ErrShowNotFound,
// whatever the show; the role is read before any show read). One transaction
// reads the show, the controls and the list (3 reads), then the port cancels
// the calendar entry with reason cancelled_before_live (it reads the Space
// and the entry; an entry already cancelled is left as it is, a missing one is
// no calendar write and the cancel goes ahead), then writes: the public note
// (v, at, state cancelled, submissions closed), the list's v, the controls'
// submissions (closed) and the show's state (cancelled). The code claim, the
// show's sweepAt and every other field are not written (docs/slice8-plan.md,
// section 3).
//
// A show already cancelled answers as it is, and nothing is written or
// called. A plan (planning shows are deleted, not cancelled, 1a F7), a show
// that went live or ended, any other state, and a show with a charge:
// ErrInvalidState, nothing written. Without the port: ErrCalendarUnavailable,
// nothing read.
func (f *Facade) CancelShow(ctx context.Context, caller Caller, req ShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	if f.showEntries == nil {
		return nil, ErrCalendarUnavailable
	}
	var s *dbo4askstage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		switch {
		case s.State == dbo4askstage.ShowStateCancelled:
			return nil // cancelled already: the show as it is, nothing written
		case s.State != dbo4askstage.ShowStateScheduled || s.Charge != nil:
			return ErrInvalidState
		}
		c, cRec, err := getControls(ctx, tx, show)
		if err != nil {
			return err
		}
		o, oRec, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		// The calendar's read and write, after every read of AskStage's.
		if err := absentOK(f.showEntries.CancelShowEntry(ctx, tx, caller.UserID, show, CancelReasonCancelledBeforeLive)); err != nil {
			return err
		}
		openUpdates, err := bump(ctx, tx, o, f.clock(), false,
			set(dbo4askstage.StampCancelled, dbo4askstage.FieldState),
			set(dbo4askstage.SubmissionsClosed, dbo4askstage.FieldSubmissions))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		c.Submissions = dbo4askstage.SubmissionsClosed
		if err := write(ctx, tx, cRec.Key(), set(c.Submissions, dbo4askstage.FieldSubmissions)); err != nil {
			return err
		}
		s.State = dbo4askstage.ShowStateCancelled
		return write(ctx, tx, dal4askstage.NewShowKey(show), set(s.State, dbo4askstage.FieldState))
	})
	if err != nil {
		return nil, err
	}
	// A cancelled show has no date (slice 7's rule for a cancelled entry).
	return plannedShow(show, s), nil
}
