package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Cancelling a free show before it goes live (the owner, 2026-11-15, revision
// 14's still-to-ask item 8: "Yes"; backstage docs/askstage/SHOW_DATING_SHEET.md,
// Sheet 1b, "Cancel before the start"; docs/slice8-plan.md). The show page
// reads "Cancelled", and its calendar entry is cancelled in the same
// transaction (D3, D5). Only a free show (no charge, no refund, level text);
// nothing about money is touched.

// CancelShow cancels a published show that has not gone live (state
// scheduled), for the Space's owner or admins (anyone else: ErrShowNotFound,
// whatever the show; the role is read before any show read). One transaction
// reads the show, the controls and the list (3 reads), then the port cancels
// the calendar entry with reason cancelled_before_live (it reads the Space
// and the entry; an entry already cancelled is left as it is, a missing one
// is no calendar write and the cancel goes ahead), then writes: the public
// note (v, at, state cancelled, submissions closed, current cleared), the
// list's v and current (cleared, as End's count does), the controls'
// submissions (closed) and the show's state (cancelled). After the commit
// this instance drops its vote copy of the show. The code claim, the show's
// show's state (cancelled) and sweepAt (null: nothing more to look at, Sheet
// 1d, C-5). The code claim and every other field are not written
// (docs/slice8-plan.md, section 3).
//
// Only a free show is this route's: a show with a charge, a refund or a
// level other than text is refused in any state, cancelled included
// (ErrInvalidState), before anything is written. A show already cancelled
// answers as it is, and nothing is written or called. A plan (planning shows
// are deleted, not cancelled, 1a F7), a show that went live or ended, and any
// other state: ErrInvalidState, nothing written. Without the port:
// ErrCalendarUnavailable, nothing read.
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
		case s.Charge != nil || s.Refund != nil || (s.LevelKind() != dbo4askstage.LevelText && !f.purchasedVideo(show, s)):
			// Not a free show, in any state: a charge, a refund (even without
			// a charge) or a video level is the paid flow's, not this route's.
			return ErrInvalidState
		case s.State == dbo4askstage.ShowStateCancelled:
			return nil // cancelled already: the show as it is, nothing written
		case s.State != dbo4askstage.ShowStateScheduled:
			return ErrInvalidState
		}
		return f.cancelWithPurchase(ctx, tx, show, s, func() error {
			return f.showEntries.CancelShowEntry(ctx, tx, caller.UserID, show, CancelReasonCancelledBeforeLive)
		})
	})
	if err != nil {
		return nil, err
	}
	// This instance's copy of the show's state for votes is dropped, so its
	// next vote reads the cancelled show; other instances refuse within T2's
	// 5 s.
	f.votes.forget(show)
	// A cancelled show has no date (slice 7's rule for a cancelled entry).
	return plannedShow(show, s), nil
}

// cancelScheduled is the cancel's write, shared by CancelShow and the sweep's
// no-start rule (Sheet 1d, B: "through the SAME write helper"). s is the
// scheduled free show the caller read in tx. It reads the controls and the
// list, then cancelEntry cancels the calendar entry (after every read of
// AskStage's; a missing entry is no calendar write and the cancel goes
// ahead), then writes: one bump with removal, current cleared on the list and
// the note, the note cancelled with submissions closed, the controls'
// submissions closed, and the show cancelled with sweepAt null. now is read
// once, after the calendar call, inside the caller's attempt.
func cancelScheduled(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo,
	now func() time.Time, cancelEntry func() error) error {
	c, cRec, err := getControls(ctx, tx, show)
	if err != nil {
		return err
	}
	o, oRec, err := getOpen(ctx, tx, show)
	if err != nil {
		return err
	}
	if err := absentOK(cancelEntry()); err != nil {
		return err
	}
	// Nothing stays on air: the list and the note clear current, as the
	// count does after End (a question can be presented before the show
	// goes live). The bump is a removal (removedAt = the new v): the
	// owner's answer of 2026-11-15 ("A": a cancelled show's page lists no
	// questions), so every page stops showing question text at once
	// (Appendix P, P1) and asks again; the answers then hold none.
	o.Current = nil
	openUpdates, err := bump(ctx, tx, o, now(), true,
		set(dbo4askstage.StampCancelled, dbo4askstage.FieldState),
		set(dbo4askstage.SubmissionsClosed, dbo4askstage.FieldSubmissions),
		set(o.Current, dbo4askstage.FieldCurrent))
	if err != nil {
		return err
	}
	if err := write(ctx, tx, oRec.Key(), append(openUpdates, set(o.Current, dbo4askstage.FieldCurrent))...); err != nil {
		return err
	}
	c.Submissions = dbo4askstage.SubmissionsClosed
	if err := write(ctx, tx, cRec.Key(), set(c.Submissions, dbo4askstage.FieldSubmissions)); err != nil {
		return err
	}
	s.State, s.SweepAt = dbo4askstage.ShowStateCancelled, nil
	return write(ctx, tx, dal4askstage.NewShowKey(show), set(s.State, dbo4askstage.FieldState), set(nil, dbo4askstage.FieldSweepAt))
}
