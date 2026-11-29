package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

// The background job (backstage docs/qnastage/SHOW_GO_LIVE_SHEET.md, Sheet
// 1d, B and Storage, decided by the owner 2026-11-16; docs/slice11-plan.md):
// one sweep, three rules, over the shows whose sweepAt is due.

const (
	// sweepPageSize and sweepPagesMax bound one tick: pages of 100, at most 5
	// (500 shows), continued with a cursor.
	sweepPageSize = 100
	sweepPagesMax = 5
	// sweepRetryAfter is how far a skipped or failed show's sweepAt moves on
	// (the VM's ruling on qnastage#37): shows that never leave the due set by
	// themselves cannot hold the first 500 places on every tick and starve
	// the shows behind them.
	sweepRetryAfter = time.Hour
)

// SweepSummary is what one tick did, for the host's cron log. Cancelled:
// the no-start rule; Ended: the forgotten-End rule; Counted: the count that
// finishes an End; Cleared: a due show in any other state got its sweepAt
// cleared; Skipped: a paid show or a key of another shape, logged and left;
// Failed: a show whose step failed, logged and tried again next tick.
type SweepSummary struct {
	FollowUpFailures int `json:"followUpFailures,omitempty"`
	Cancelled        int `json:"cancelled"`
	Ended            int `json:"ended"`
	Counted          int `json:"counted"`
	Cleared          int `json:"cleared"`
	Skipped          int `json:"skipped"`
	Failed           int `json:"failed"`
}

// sweepOutcome is what one show's step did.
type sweepOutcome int

const (
	sweepNothing sweepOutcome = iota // changed since found, or the count not yet due
	sweepCancelled
	sweepEnded
	sweepCounted
	sweepCleared
	sweepSkipped
)

// SweepShows is the job (Sheet 1d, B), for the host to register on its cron
// dispatcher. now is used only to find due shows: one query on the
// collection group shows, kind = qnastageShow and sweepAt <= now, ordered by
// sweepAt and then the document, in pages of 100 continued with a cursor, at
// most 5 pages or until ctx ends. Each due show is then handled in its own
// transaction (sweepShow), on its own clock. A show whose step fails is
// logged, counted in Failed and passed over; a key that is not
// spaces/{spaceID}/ext/qnastage/shows/{showID} is logged and skipped. The
// sweep answers an error only when the query fails, so one bad show never
// makes the shared scheduler retry every module's sweep.
func (f *Facade) SweepShows(ctx context.Context, now time.Time) (SweepSummary, error) {
	sum, err := f.sweepDueShows(ctx, now)
	// An ended show's lifecycle deadline can already have been cleared. Use
	// the trusted pilot inventory even if the separate due-show query failed.
	for _, show := range f.followUpRecoveryShows {
		if ctx.Err() != nil {
			break
		}
		if recoveryErr := f.RecoverFollowUpDepartures(ctx, show); recoveryErr != nil {
			sum.FollowUpFailures++
			logus.Errorf(ctx, "qnastage: follow-up departure recovery incomplete for %s/%s", show.SpaceID, show.ShowID)
		}
	}
	if f.video != nil && f.video.RetryMarkedClips && ctx.Err() == nil {
		err = errors.Join(err, f.retryMarkedClips(ctx))
	}
	return sum, err
}

func (f *Facade) sweepDueShows(ctx context.Context, now time.Time) (SweepSummary, error) {
	var sum SweepSummary
	var cursor dal.Cursor
	for range sweepPagesMax {
		if ctx.Err() != nil {
			break // the tick's deadline: the rest waits for the next tick
		}
		records, next, err := f.sweepPage(ctx, now, cursor)
		if err != nil {
			return sum, fmt.Errorf("qnastage: the sweep query failed: %w", err)
		}
		for _, rec := range records {
			if ctx.Err() != nil {
				return sum, nil
			}
			f.sweepRecord(ctx, rec, &sum)
		}
		if next == "" {
			break
		}
		cursor = next
	}

	return sum, nil
}

// sweepRecord handles one query result and adds what it did to sum.
func (f *Facade) sweepRecord(ctx context.Context, rec record.Record, sum *SweepSummary) {
	show, ok := showRefOf(rec.Key())
	if !ok {
		logus.Errorf(ctx, "qnastage: sweep: skipped a record with an unexpected key %v", rec.Key())
		sum.Skipped++
		return
	}
	outcome, err := f.sweepShow(ctx, show, rec.Data().(*dbo4qnastage.ShowDbo).State)
	if err != nil {
		logus.Errorf(ctx, "qnastage: sweep: the show %s/%s failed: %v", show.SpaceID, show.ShowID, err)
		sum.Failed++
		return
	}
	switch outcome {
	case sweepCancelled:
		sum.Cancelled++
	case sweepEnded:
		sum.Ended++
	case sweepCounted:
		sum.Counted++
	case sweepCleared:
		sum.Cleared++
	case sweepSkipped:
		logus.Warningf(ctx, "qnastage: sweep: skipped the paid show %s/%s", show.SpaceID, show.ShowID)
		sum.Skipped++
	}
}

// sweepShow runs the rule for one due show in its own transaction. It
// re-reads S and acts only if the state is still found, sweepAt is set and
// not after the clock read inside the attempt, and the show is a free text
// show (level text, no charge, no refund; a paid show is skipped, never
// cancelled or ended; its sweepAt moves an hour on, so it does not hold a
// place in every tick's 500). Then, by state: scheduled is cancelled through
// Cancel's write (cancelScheduled) with the calendar entry cancelled by the
// system, reason no_start (without the calendar port the step fails, so a
// show is never cancelled while its entry stays active); live is ended
// through End's write (endLive), with no role check and no one-a-second
// limit; ended without a count runs the count after the transaction
// (CountUsage, which clears sweepAt); any other state (records written
// before slice 11) gets sweepAt cleared and nothing else. After a cancel or
// an end this instance's vote copy forgets the show. A show whose step
// fails gets its sweepAt moved an hour on in a transaction of its own
// (retryLater), and the failure is answered.
func (f *Facade) sweepShow(ctx context.Context, show dal4qnastage.ShowRef, found string) (sweepOutcome, error) {
	var outcome sweepOutcome
	var paid, individual, late, demo *dbo4qnastage.ShowDbo
	var pending *singleCancellation
	// Serialize any paid video terminal transition and its cleanup with Start.
	if f.purchasedShows != nil || f.singleShowLifecycle != nil || f.terminalRoom != nil {
		unlock, err := f.videoOps.acquire(ctx, show)
		if err != nil {
			return sweepNothing, err
		}
		defer unlock()
	}
	err := f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *p.DirectChargeFundingRequest) error {
		outcome = sweepNothing
		paid, individual, pending, late, demo = nil, nil, nil, nil, nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if f.purchasedVideo(show, s) {
			paid = s
		}
		if freeDemo(s) {
			demo = s // a free demo's time limit closes its room like End (L36)
		}
		now := f.clock()
		switch {
		case s.State != found || s.SweepAt == nil || s.SweepAt.After(now):
			return nil // changed since the query found it
		case s.State == dbo4qnastage.ShowStateEnded && pendingLateStop(s):
			late = s
			return nil
		case approved != nil && s.Charge == nil:
			return ErrInvalidState
		case s.State == dbo4qnastage.ShowStateScheduled && s.IsDemo() && s.DemoClaimID != "":
			// An opened demo not live by planned+10m ends then (L40); a paid
			// one is delivered, never refunded.
			demo, outcome = s, sweepEnded
			return endUnstartedDemo(ctx, tx, show, s, f.clock)
		case f.singleShowLifecycle != nil && f.singleShowLifecycle.SpaceID == show.SpaceID && s.Charge != nil:
			if _, err := f.singleShowOriginal(show, s); err != nil {
				return err
			}
			switch s.State {
			case dbo4qnastage.ShowStateCancelled:
				if f.singleShowLifecycle.Cancellation == nil {
					return ErrInvalidState
				}
				pending, err = f.savedIndividualCancellation(show, s)
				return err
			case dbo4qnastage.ShowStateScheduled:
				reader, ok := f.showEntries.(PaidShowEntryReader)
				if !ok {
					return ErrCalendarUnavailable
				}
				entry, err := reader.ShowEntryForPayment(ctx, tx, show)
				missing := errors.Is(err, ErrShowEntryNotFound)
				if err != nil && !missing {
					return err
				}
				if missing != (entry == nil) || (entry != nil && entry.ID != show.ShowID) {
					return ErrCalendarUnavailable
				}
				reason := "happening_deleted"
				cancelEntry := func() error { return nil }
				if !missing {
					reason = CancelReasonCancelledBeforeLive
					if !entry.Canceled {
						if entry.Start.IsZero() {
							return ErrCalendarUnavailable
						}
						due := entry.Start.UTC().Add(noStartAfter(s))
						if due.After(now) {
							return write(ctx, tx, dal4qnastage.NewShowKey(show), set(due, dbo4qnastage.FieldSweepAt))
						}
						reason = CancelReasonNoStart
						cancelEntry = func() error { return f.showEntries.CancelShowEntryBySystem(ctx, tx, show, reason) }
					}
				}
				outcome = sweepCancelled
				pending, err = f.cancelIndividual(ctx, tx, show, s, approved, cancelEntry, reason)
				return err
			case dbo4qnastage.ShowStateLive:
				individual = s
				outcome = sweepEnded
				return endLive(ctx, tx, show, s, f.clock, nil)
			case dbo4qnastage.ShowStateEnded:
				individual = s
				outcome = sweepCounted
				return nil
			default:
				return ErrInvalidState
			}
		case s.Charge != nil || s.Refund != nil || (s.LevelKind() != dbo4qnastage.LevelText && !f.purchasedVideo(show, s) && !freeDemo(s)):
			outcome = sweepSkipped
			return writeRetryAt(ctx, tx, show, now)
		case s.State == dbo4qnastage.ShowStateScheduled:
			if f.showEntries == nil {
				return ErrCalendarUnavailable
			}
			outcome = sweepCancelled
			return f.cancelWithPurchase(ctx, tx, show, s, func() error {
				return f.showEntries.CancelShowEntryBySystem(ctx, tx, show, CancelReasonNoStart)
			})
		case s.State == dbo4qnastage.ShowStateLive:
			if paid != nil {
				if err := f.purchasedShows.CheckForCleanup(ctx, tx, show); err != nil {
					return err
				}
			}
			outcome = sweepEnded
			return endLive(ctx, tx, show, s, f.clock, nil)
		case s.State == dbo4qnastage.ShowStateEnded && (s.Usage == nil || paid != nil):
			outcome = sweepCounted // run after this transaction
			return nil
		}
		outcome = sweepCleared
		s.SweepAt = nil
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set(nil, dbo4qnastage.FieldSweepAt))
	})
	if err != nil {
		return sweepNothing, f.retryLater(ctx, show, found, err)
	}
	if late != nil {
		if err := f.stopLateVideo(ctx, show, late); err != nil {
			return sweepNothing, f.retryLater(ctx, show, found, err)
		}
		return sweepCleared, nil
	}
	if pending != nil {
		if err := f.declareIndividual(ctx, show, *pending); err != nil {
			return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateCancelled, err)
		}
	}
	if individual != nil {
		if failures := f.endVideo(ctx, show, individual); len(failures) > 0 {
			return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateEnded, errors.Join(failures...))
		}
	}
	if demo != nil && (outcome == sweepEnded || outcome == sweepCounted) {
		// Retried on the count's pass, so a failed room close or claim
		// completion is not left behind.
		if failures := f.endVideo(ctx, show, demo); len(failures) > 0 {
			return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateEnded, errors.Join(failures...))
		}
	}
	if paid != nil && (outcome == sweepEnded || outcome == sweepCounted) {
		if failures := f.endVideo(ctx, show, paid); len(failures) > 0 {
			return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateEnded, errors.Join(failures...))
		}
		if err := f.purchasedShows.ResolveEnded(ctx, show); err != nil {
			return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateEnded, err)
		}
	}
	switch outcome {
	case sweepCancelled, sweepEnded:
		f.votes.forget(show)
	case sweepCounted:
		if _, err := f.CountUsage(ctx, show); err != nil {
			if errors.Is(err, ErrCountNotDue) {
				return sweepNothing, nil
			}
			return sweepNothing, f.retryLater(ctx, show, found, err)
		}
		if individual != nil {
			if err := f.resolveIndividualDelivery(ctx, show); err != nil {
				return sweepNothing, f.retryLater(ctx, show, dbo4qnastage.ShowStateEnded, err)
			}
		}
		if paid != nil {
			// Reported again until it succeeds: the show stays due until then.
			if err := f.reportDelivered(ctx, show); err != nil {
				return sweepNothing, f.retryLater(ctx, show, found, err)
			}
			err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				s, err := readShow(ctx, tx, show)
				if err != nil {
					return err
				}
				if s.State != dbo4qnastage.ShowStateEnded || s.Usage == nil {
					return ErrInvalidState
				}
				return write(ctx, tx, dal4qnastage.NewShowKey(show), retireVideoSweep(s))
			})
			if err != nil {
				return sweepNothing, f.retryLater(ctx, show, found, err)
			}
		}
	}
	return outcome, nil
}

// retryLater moves a failed show's sweepAt an hour on, in its own
// transaction, under the same guard as the step (the state still found,
// sweepAt set and due on the attempt's clock), and answers the step's
// failure; a failure of this write too is joined to it.
func (f *Facade) retryLater(ctx context.Context, show dal4qnastage.ShowRef, found string, failure error) error {
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		now := f.clock()
		if s.State != found || s.SweepAt == nil || s.SweepAt.After(now) {
			return nil
		}
		return writeRetryAt(ctx, tx, show, now)
	})
	if err != nil {
		return errors.Join(failure, fmt.Errorf("moving sweepAt on: %w", err))
	}
	return failure
}

// writeRetryAt sets the show's sweepAt to now + 1 hour: its only write.
func writeRetryAt(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, now time.Time) error {
	return write(ctx, tx, dal4qnastage.NewShowKey(show), set(now.Add(sweepRetryAfter), dbo4qnastage.FieldSweepAt))
}

// sweepPage is one page of the due-show query; a field so the tests can page
// on the in-memory adapter, which cannot continue a query ordered by a field.
func (f *Facade) sweepPage(ctx context.Context, now time.Time, after dal.Cursor) ([]record.Record, dal.Cursor, error) {
	if f.sweepQuery != nil {
		return f.sweepQuery(ctx, now, after)
	}
	return f.queryDue(ctx, now, after)
}

// DueShowsQuery is the sweep's query (Sheet 1d, Storage: the index kind +
// sweepAt on the collection group shows, approved in Sheet 1a, R2): kind =
// qnastageShow and sweepAt <= now, ordered by sweepAt and then the document
// (the order a cursor continues), at most limit, after the cursor when one
// is given. A show whose sweepAt is null is never returned (Firestore's range
// filters match only values of the operand's type). Exported for the driver
// test (emulatortest).
func DueShowsQuery(now time.Time, limit int, after dal.Cursor) dal.Query {
	qb := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef(const4qnastage.ShowsCollection, ""))).
		WhereField(dbo4qnastage.FieldKind, dal.Equal, dbo4qnastage.ShowKind).
		WhereField(dbo4qnastage.FieldSweepAt, dal.LessOrEqual, now).
		OrderBy(dal.AscendingField(dbo4qnastage.FieldSweepAt), dal.Ascending(dal.DocumentID())).
		Limit(limit)
	if after != "" {
		qb = qb.StartAfter(after)
	}
	return qb.SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
	})
}

// queryDue reads one page of due shows in a read-only transaction. A full
// page answers the reader's cursor after its last record; a shorter page is
// the last one (no cursor).
func (f *Facade) queryDue(ctx context.Context, now time.Time, after dal.Cursor) (records []record.Record, next dal.Cursor, err error) {
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		records, next = nil, ""
		reader, err := tx.ExecuteQueryToRecordsReader(ctx, DueShowsQuery(now, sweepPageSize, after))
		if err != nil {
			return err
		}
		defer func() { _ = reader.Close() }()
		for len(records) < sweepPageSize {
			rec, err := reader.Next()
			if errors.Is(err, dal.ErrNoMoreRecords) {
				return nil
			}
			if err != nil {
				return err
			}
			records = append(records, rec)
		}
		cursor, err := reader.Cursor()
		next = dal.Cursor(cursor)
		return err
	})
	return records, next, err
}

// showRefOf names the show a due record's key is: exactly
// spaces/{spaceID}/ext/qnastage/shows/{showID}, with a valid Space ID and a
// non-empty show ID. Any other key is not QnAStage's show record.
func showRefOf(key *record.Key) (dal4qnastage.ShowRef, bool) {
	var show dal4qnastage.ShowRef
	show.ShowID, _ = key.ID.(string)
	if ext := key.Parent(); ext != nil && ext.Parent() != nil {
		spaceID, _ := ext.Parent().ID.(string)
		show.SpaceID = coretypes.SpaceID(spaceID)
	}
	if validateShow(show) != nil || key.String() != dal4qnastage.NewShowKey(show).String() {
		return dal4qnastage.ShowRef{}, false
	}
	return show, true
}
