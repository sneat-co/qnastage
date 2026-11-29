package facade4qnastage

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/strongo/logus"
)

// countWait is how long the count waits after End (Appendix E: "Counting
// waits 60 seconds after End"), the margin for votes still being saved.
const countWait = 60 * time.Second

// EndShow is T7 (roles: host or organiser). One transaction reads S, C and
// O; closes submissions and voting and sets endedAt on C; sets S's state to
// ended with endedAt; and bumps, the stamp getting state "ending" and
// submissions closed. A show that has ended already is returned as it is,
// writing nothing (a retry or a repeat); that check comes first, so a
// retry never writes. A cancelled show is refused (ErrInvalidState), and any
// other show that is not live too (ErrShowNotStarted): before it starts,
// the owner's answer is to cancel it, not end it (docs/slice2-plan.md).
//
// From End, T1, T3, T4, T4b and T5 refuse (each reads C in its own
// transaction), votes stop within 5 s (T2's copy), and T4c still works. The
// count follows from 60 s after End (CountUsage, or the sweep's third rule:
// End sets the show's sweepAt to the end time + 60 s, Sheet 1d, C-5). The
// sweep's forgotten-End rule ends a live show 6 hours after it went live
// through the same write (endLive).
func (f *Facade) EndShow(ctx context.Context, caller Caller, show dal4qnastage.ShowRef) (*dbo4qnastage.ShowDbo, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	unlock, err := f.videoOps.acquire(ctx, show)
	if err != nil {
		return nil, err
	}
	defer unlock()
	call, err := f.newStaffCall(ctx, show, caller, levelHost)
	if err != nil {
		return nil, err
	}
	var result *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := call.recheck(); err != nil {
			return err
		}
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		result = s
		return endLive(ctx, tx, show, s, f.clock, func() error { return call.admit(actionToken(show, "end")) })
	})
	if err != nil {
		return nil, err
	}
	failures := f.endVideo(ctx, show, result)
	unlock()
	if f.videoFailed != nil {
		for _, failure := range failures {
			f.videoFailed(show, failure)
		}
	}
	if f.purchasedVideo(show, result) {
		if err := f.purchasedShows.ResolveEnded(ctx, show); err != nil {
			return nil, err
		}
		// Best effort, after the ending committed: the sweep reports again
		// before it retires the show.
		if err := f.reportDelivered(ctx, show); err != nil {
			logus.Warningf(ctx, "referral report of show %s failed: %v", show.ShowID, err)
		}
	}
	return result, nil
}

// endLive is End's write, shared by EndShow and the sweep's forgotten-End
// rule (Sheet 1d, B: "through the SAME write helper"). s is the show the
// caller read in tx. It reads C: a show that has ended already is left as it
// is (nil, nothing written); a cancelled show is ErrInvalidState and any
// other show that is not live ErrShowNotStarted. Then it reads O, runs admit
// (EndShow's one-a-second limit; nil for the sweep), reads now from the clock
// and writes: the bump (stamp "ending", submissions closed), C closed with
// endedAt, and S ended with endedAt and sweepAt = endedAt + 60 s, when the
// count is due.
func endLive(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo,
	clock func() time.Time, admit func() error) error {
	c, cRec, err := getControls(ctx, tx, show)
	if err != nil {
		return err
	}
	if c.Ended() {
		return nil // ended already: its record is the answer
	}
	switch s.State {
	case dbo4qnastage.ShowStateLive:
	case dbo4qnastage.ShowStateCancelled:
		return fmt.Errorf("%w: a cancelled show cannot be ended", ErrInvalidState)
	default:
		// The owner (2026-11-15): before the show starts it is cancelled,
		// not ended.
		return ErrShowNotStarted
	}
	o, oRec, err := getOpen(ctx, tx, show)
	if err != nil {
		return err
	}
	if admit != nil {
		if err := admit(); err != nil {
			return err
		}
	}
	// End follows every recorded time it closes, whatever this instance's
	// clock: publication, going live, every on-air time and the last
	// submission (ReadBoostQuestion refuses a question recorded after End).
	lastSubmitted, err := lastSubmittedAt(ctx, tx, show)
	if err != nil {
		return err
	}
	now := latest(clock(), s.PublishedAt, s.LiveAt, c.AiredAt, lastSubmitted)
	openUpdates, err := bump(ctx, tx, o, now, false,
		set(dbo4qnastage.StampEnding, dbo4qnastage.FieldState),
		set(dbo4qnastage.SubmissionsClosed, dbo4qnastage.FieldSubmissions))
	if err != nil {
		return err
	}
	if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
		return err
	}
	if err := write(ctx, tx, cRec.Key(),
		set(dbo4qnastage.SubmissionsClosed, dbo4qnastage.FieldSubmissions),
		set(dbo4qnastage.VotingClosed, dbo4qnastage.FieldVoting),
		set(now, dbo4qnastage.FieldEndedAt)); err != nil {
		return err
	}
	sweepAt := now.Add(countWait)
	s.State, s.EndedAt, s.SweepAt = dbo4qnastage.ShowStateEnded, &now, &sweepAt
	return write(ctx, tx, dal4qnastage.NewShowKey(show),
		set(s.State, dbo4qnastage.FieldState), set(now, dbo4qnastage.FieldEndedAt), set(sweepAt, dbo4qnastage.FieldSweepAt))
}

// lastSubmittedAt is the newest question's submission time, or nil for a
// show without questions: one record read by the submittedAt index.
func lastSubmittedAt(ctx context.Context, tx dal.ReadTransaction, show dal4qnastage.ShowRef) (*time.Time, error) {
	q := dal.NewQueryBuilder(dal.From(dal4qnastage.NewQuestionsRef(show))).
		OrderBy(dal.DescendingField(dbo4qnastage.FieldSubmittedAt)).Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.QuestionsCollection, reflect.String, new(dbo4qnastage.QuestionDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil || len(records) == 0 {
		return nil, err
	}
	return &records[0].Data().(*dbo4qnastage.QuestionDbo).SubmittedAt, nil
}

// countDue refuses a count before End and in the 60 s after it.
func countDue(s *dbo4qnastage.ShowDbo, now time.Time) error {
	if s.EndedAt == nil {
		return fmt.Errorf("%w: the show has not ended", ErrInvalidState)
	}
	if now.Before(s.EndedAt.Add(countWait)) {
		return ErrCountNotDue
	}
	return nil
}

// countRecords counts a collection's records by reading their keys. The
// sheet prices the count with Firestore's count aggregation; dalgo2firestore
// does not run aggregation queries, so this reads one key per record (a cost
// deviation, docs/slice2-plan.md, owner question 2).
func countRecords(ctx context.Context, qe dal.QueryExecutor, ref dal.CollectionRef) (int, error) {
	query := dal.NewQueryBuilder(dal.From(ref)).SelectKeysOnly(reflect.String)
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, qe)
	return len(records), err
}

// countParticipants streams the existing person records. A recording draft or
// private-room visit alone is not a question or a vote (video sheet V2).
func countParticipants(ctx context.Context, qe dal.QueryExecutor, show dal4qnastage.ShowRef) (int, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewPeopleRef(show))).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey(const4qnastage.PeopleCollection, reflect.String, new(dbo4qnastage.PersonDbo))
	})
	reader, err := qe.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return 0, err
	}
	count := 0
	err = dal.SelectAll(ctx, reader, func(r record.Record) {
		person := r.Data().(*dbo4qnastage.PersonDbo)
		if len(person.Mine) > 0 || len(person.Votes) > 0 {
			count++
		}
	})
	return count, err
}

// countUsage is the count of Sheet E and Appendix E: once, from 60 s after
// End. A read-only transaction reads S (a count already written, or a show
// not yet due, answers at once) and counts the question and person records;
// one read-write transaction then reads S again (another count may have
// written it), O and the N tallies, writes S.usage, and bumps: O.current is
// cleared, and the stamp gets state "ended" and current cleared. A count
// that finds usage set returns it unchanged, writing nothing.
//
// Between the two transactions no question can be submitted (T1 reads C)
// and recording-only or follow-up-only people are excluded. Votes are checked
// against a copy at most 5 s old and given 10 s, so all of them are expected
// saved within about 15 s of End, a TARGET the 60 s wait covers (Appendix
// E): a vote saved later than that is in the tallies but can be missing
// from usage, as the sheet accepts.
func (f *Facade) countUsage(ctx context.Context, show dal4qnastage.ShowRef) (*dbo4qnastage.ShowUsage, error) {
	var questions, people int
	var clipStamp string
	var clipBoardVersion int
	var counted *dbo4qnastage.ShowUsage
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		s := new(dbo4qnastage.ShowDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if counted = s.Usage; counted != nil {
			return nil
		}
		if err := countDue(s, f.clock()); err != nil {
			return err
		}
		if questions, err = countRecords(ctx, tx, dal4qnastage.NewQuestionsRef(show)); err != nil {
			return err
		}
		clipStamp = ""
		// Existing recordings need a durable disposition even on a writer
		// without an object-store binding. An empty show needs no extra reads.
		if questions > 0 && s.State == dbo4qnastage.ShowStateEnded && s.LevelKind() == dbo4qnastage.LevelVideo {
			if validateTakeID(s.StampID, "st_") != nil {
				// Older shows can have typed questions and only an Open stamp.
				// Require the original Show stamp when a recording actually exists.
				if err := requireNoRecordings(ctx, tx, show); err != nil {
					return err
				}
			} else {
				o, _, err := getOpen(ctx, tx, show)
				if err != nil {
					return err
				}
				clipStamp, clipBoardVersion = s.StampID, o.V
			}
		}
		people, err = countParticipants(ctx, tx, show)
		return err
	})
	if err != nil {
		return nil, err
	}
	if counted != nil {
		return counted, nil
	}
	if clipStamp != "" {
		if err := f.markEndedPrivateClips(ctx, show, clipStamp); err != nil {
			return nil, err
		}
	}
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s := new(dbo4qnastage.ShowDbo)
		sRec := record.NewRecordWithData(dal4qnastage.NewShowKey(show), s)
		if err := mustGet(ctx, tx, sRec, ErrShowNotFound); err != nil {
			return err
		}
		if counted = s.Usage; counted != nil {
			return nil // another count wrote it first
		}
		o, oRec, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		// Hide remains authorized after End. If a moderator hid an approved
		// clip while cleanup was reading its pages, the next count must
		// revisit that original before usage can retire discovery.
		if clipStamp != "" && (s.StampID != clipStamp || o.V != clipBoardVersion) {
			return ErrTryAgain
		}
		votes := 0
		for n := range s.Settings.Counters {
			tally := new(dbo4qnastage.VoteCountDbo)
			if _, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewVoteCountKey(show, n), tally)); err != nil {
				return err
			}
			votes += tally.Total
		}
		usage := &dbo4qnastage.ShowUsage{
			Questions:    questions,
			Approved:     o.NextNumber - 1,
			Votes:        votes,
			CallIns:      s.CallInsAired,
			Participants: people,
		}
		o.Current = nil
		openUpdates, err := bump(ctx, tx, o, f.clock(), false,
			set(dbo4qnastage.StampEnded, dbo4qnastage.FieldState),
			set(o.Current, dbo4qnastage.FieldCurrent))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), append(openUpdates, set(o.Current, dbo4qnastage.FieldCurrent))...); err != nil {
			return err
		}
		// The count finishes the End: nothing more for the sweep to look at
		// (Sheet 1d, C-5; owner, 2026-11-16).
		usageUpdate := set(usage, dbo4qnastage.FieldUsage)
		if f.purchasedVideo(show, s) || (s.Charge != nil && s.Charge.State == "paid") {
			// Only the paid sweep clears the retry after both the count and
			// authoritative delivery resolution have completed.
			err = write(ctx, tx, sRec.Key(), usageUpdate)
		} else {
			err = write(ctx, tx, sRec.Key(), usageUpdate, retireVideoSweep(s))
		}
		if err != nil {
			return err
		}
		counted = usage
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counted, nil
}
