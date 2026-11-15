package facade4askstage

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
// the owner's answer is to cancel it, not end it (docs/slice2-plan.md). Until going live is designed (U9),
// nothing in production reaches the live state, so End cannot run there.
//
// From End, T1, T3, T4, T4b and T5 refuse (each reads C in its own
// transaction), votes stop within 5 s (T2's copy), and T4c still works. The
// count follows from 60 s after End (CountUsage). Ending by rule (host
// absence, the hourly check) is not built (docs/slice2-plan.md).
func (f *Facade) EndShow(ctx context.Context, caller Caller, show dal4askstage.ShowRef) (*dbo4askstage.ShowDbo, error) {
	if err := validateShow(show); err != nil {
		return nil, err
	}
	if err := f.authorize(ctx, show, caller, levelHost); err != nil {
		return nil, err
	}
	var adm admission // the limit admits this call once, not each attempt
	var result *dbo4askstage.ShowDbo
	callCtx := ctx // the role is checked with the call's context, not the transaction's
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f.recheck(callCtx, &adm, show, caller, levelHost); err != nil {
			return err
		}
		s := new(dbo4askstage.ShowDbo)
		sRec := record.NewRecordWithData(dal4askstage.NewShowKey(show), s)
		if err := mustGet(ctx, tx, sRec, ErrShowNotFound); err != nil {
			return err
		}
		result = s
		c := new(dbo4askstage.ControlsDbo)
		cRec := record.NewRecordWithData(dal4askstage.NewControlsKey(show), c)
		if err := mustGet(ctx, tx, cRec, ErrShowNotFound); err != nil {
			return err
		}
		if c.Ended() {
			return nil // ended already: its record is the answer
		}
		switch s.State {
		case dbo4askstage.ShowStateLive:
		case dbo4askstage.ShowStateCancelled:
			return fmt.Errorf("%w: a cancelled show cannot be ended", ErrInvalidState)
		default:
			// The owner (2026-11-15): before the show starts it is cancelled,
			// not ended. Going live is not designed (U9), so no show reaches
			// "live" in production yet.
			return ErrShowNotStarted
		}
		o, oRec, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		if err := f.admit(&adm, caller.UserID, "end:"+string(show.SpaceID)+"/"+show.HappeningID); err != nil {
			return err
		}
		now := f.clock()
		openUpdates, err := bump(ctx, tx, o, now, false,
			set(dbo4askstage.StampEnding, dbo4askstage.FieldState),
			set(dbo4askstage.SubmissionsClosed, dbo4askstage.FieldSubmissions))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
			return err
		}
		if err := write(ctx, tx, cRec.Key(),
			set(dbo4askstage.SubmissionsClosed, dbo4askstage.FieldSubmissions),
			set(dbo4askstage.VotingClosed, dbo4askstage.FieldVoting),
			set(now, dbo4askstage.FieldEndedAt)); err != nil {
			return err
		}
		s.State, s.EndedAt = dbo4askstage.ShowStateEnded, &now
		return write(ctx, tx, sRec.Key(), set(s.State, dbo4askstage.FieldState), set(now, dbo4askstage.FieldEndedAt))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// countDue refuses a count before End and in the 60 s after it.
func countDue(s *dbo4askstage.ShowDbo, now time.Time) error {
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

// countUsage is the count of Sheet E and Appendix E: once, from 60 s after
// End. A read-only transaction reads S (a count already written, or a show
// not yet due, answers at once) and counts the question and person records;
// one read-write transaction then reads S again (another count may have
// written it), O and the N tallies, writes S.usage, and bumps: O.current is
// cleared, and the stamp gets state "ended" and current cleared. A count
// that finds usage set returns it unchanged, writing nothing.
//
// Between the two transactions no question can be submitted (T1 reads C)
// and a person record is made only by a submit or a vote. Votes are checked
// against a copy at most 5 s old and given 10 s, so all of them are expected
// saved within about 15 s of End, a TARGET the 60 s wait covers (Appendix
// E): a vote saved later than that is in the tallies but can be missing
// from usage, as the sheet accepts.
func (f *Facade) countUsage(ctx context.Context, show dal4askstage.ShowRef) (*dbo4askstage.ShowUsage, error) {
	var questions, people int
	var counted *dbo4askstage.ShowUsage
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		s := new(dbo4askstage.ShowDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if counted = s.Usage; counted != nil {
			return nil
		}
		if err := countDue(s, f.clock()); err != nil {
			return err
		}
		if questions, err = countRecords(ctx, tx, dal4askstage.NewQuestionsRef(show)); err != nil {
			return err
		}
		people, err = countRecords(ctx, tx, dal4askstage.NewPeopleRef(show))
		return err
	})
	if err != nil {
		return nil, err
	}
	if counted != nil {
		return counted, nil
	}
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s := new(dbo4askstage.ShowDbo)
		sRec := record.NewRecordWithData(dal4askstage.NewShowKey(show), s)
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
		votes := 0
		for n := range s.Settings.Counters {
			tally := new(dbo4askstage.VoteCountDbo)
			if _, err := get(ctx, tx, record.NewRecordWithData(dal4askstage.NewVoteCountKey(show, n), tally)); err != nil {
				return err
			}
			votes += tally.Total
		}
		usage := &dbo4askstage.ShowUsage{
			Questions:    questions,
			Approved:     o.NextNumber - 1,
			Votes:        votes,
			CallIns:      s.CallInsAired,
			Participants: people,
		}
		o.Current = nil
		openUpdates, err := bump(ctx, tx, o, f.clock(), false,
			set(dbo4askstage.StampEnded, dbo4askstage.FieldState),
			set(o.Current, dbo4askstage.FieldCurrent))
		if err != nil {
			return err
		}
		if err := write(ctx, tx, oRec.Key(), append(openUpdates, set(o.Current, dbo4askstage.FieldCurrent))...); err != nil {
			return err
		}
		if err := write(ctx, tx, sRec.Key(), set(usage, dbo4askstage.FieldUsage)); err != nil {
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
