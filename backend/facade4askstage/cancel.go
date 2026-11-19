package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// CancelShow lets the Space owner or an admin cancel a scheduled show before
// it goes live. Calendar cancellation and the public state change share one
// transaction. Packs release their reservation. An individually paid show on
// the configured TEST rail retires its code and saves its full refund decision
// before handing it to Paymentus. A retry reuses the original decision.
// See backstage/docs/askstage/STORAGE_SHEETS.md, T12, T13 and T16, and
// paymentus/spec/features/wallet-money-movements for financial ownership.
func (f *Facade) CancelShow(ctx context.Context, caller Caller, req ShowRequest) (*PlannedShow, error) {
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	if f.showEntries == nil {
		return nil, ErrCalendarUnavailable
	}
	// An opened demo's Cancel is a terminal room step: serialize it with
	// Start, End and the sweep, as they are.
	unlock := func() {}
	if f.terminalRoom != nil {
		if unlock, err = f.videoOps.acquire(ctx, show); err != nil {
			return nil, err
		}
	}
	defer func() { unlock() }()
	var s *dbo4askstage.ShowDbo
	var pending *singleCancellation
	endedDemo := false
	err = f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *p.DirectChargeFundingRequest) (err error) {
		pending, endedDemo = nil, false
		if s, err = readShow(ctx, tx, show); err != nil {
			return err
		}
		if s.IsDemo() && s.DemoClaimID != "" && s.State == dbo4askstage.ShowStateScheduled {
			// An opened demo is spent: Cancel ends it, never refunds (L40),
			// with the same authority and funding checks as Go live.
			if err = f.videoStartAuthority(ctx, tx, show, caller); err != nil {
				return err
			}
			if s.Charge != nil {
				if err = f.singleShowFunding(show, s, approved); err != nil {
					return err
				}
			}
			endedDemo = true
			return endUnstartedDemo(ctx, tx, show, s, f.clock)
		}
		if s.Charge != nil && f.singleShowLifecycle != nil && f.singleShowLifecycle.SpaceID == show.SpaceID {
			if err = f.videoStartAuthority(ctx, tx, show, caller); err != nil {
				return err
			}
			pending, err = f.cancelIndividual(ctx, tx, show, s, approved, func() error {
				return f.showEntries.CancelShowEntry(ctx, tx, caller.UserID, show, CancelReasonCancelledBeforeLive)
			}, CancelReasonCancelledBeforeLive)
			return err
		}
		if approved != nil {
			return ErrInvalidState
		}
		switch {
		case s.Charge != nil || s.Refund != nil || (s.LevelKind() != dbo4askstage.LevelText && !f.purchasedVideo(show, s) && !freeDemo(s)):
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
	if endedDemo {
		failures := f.endVideo(ctx, show, s)
		unlock()
		unlock = func() {}
		f.reportVideoFailures(show, failures)
		return plannedShow(show, s), nil
	}
	if pending != nil {
		if err = f.declareIndividual(ctx, show, *pending); err != nil {
			return nil, err
		}
	}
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

// reportVideoFailures hands terminal room failures to the failure hook.
func (f *Facade) reportVideoFailures(show dal4askstage.ShowRef, failures []error) {
	if f.videoFailed == nil {
		return
	}
	for _, failure := range failures {
		f.videoFailed(show, failure)
	}
}
