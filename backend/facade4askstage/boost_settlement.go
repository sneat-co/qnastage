package facade4askstage

import (
	"context"
	"errors"
	"reflect"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// QuestionTakeSettlement enrolls a finite set of local pilot shows. The host retains
// each show's enrollment until its original takes have finished reconciliation.
// Settle validates the private take again inside each Paymentus wallet transaction.
type QuestionTakeSettlement interface {
	Shows(context.Context) ([]dal4askstage.ShowRef, error)
	Settle(context.Context, p.CreditTarget) error
}

const takeQuestionPageSize = 32

type originalQuestionTake struct {
	LiveTake *dbo4askstage.QuestionLiveTake `firestore:"liveTake" json:"liveTake"`
}

// boostEnrolled reports whether show is in the host's finite boost enrolment
// (Options.QuestionBoostRankShows). Ranking, offers, checkout, reservations,
// live takes and settlement all use this one check.
func (f *Facade) boostEnrolled(show dal4askstage.ShowRef) bool {
	return slices.Contains(f.boostRankShows, show)
}

// BoostEnrolled reports whether target's show is enrolled for boosts.
func (f *Facade) BoostEnrolled(target p.CreditTarget) bool {
	return f.boostEnrolled(dal4askstage.ShowRef{SpaceID: coretypes.SpaceID(target.SpaceID), ShowID: target.ServiceID})
}

// settleTake settles one recorded take and then clears its due marker, so
// recovery never settles it again. Settle is idempotent: a failure after it
// (or a lost marker write) only leaves the take for one more recovery.
func (f *Facade) settleTake(ctx context.Context, s dal4askstage.ShowRef, id string) error {
	if f.takeSettlement == nil {
		return nil
	}
	if err := f.takeSettlement.Settle(ctx, creditTarget(s, id)); err != nil {
		return err
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, rec, err := getQuestion(ctx, tx, QuestionRequest{Show: s, QuestionID: id})
		if err != nil || q.LiveTake == nil || !q.SettlementDue {
			return err
		}
		return write(ctx, tx, rec.Key(), set(false, dbo4askstage.FieldSettlementDue))
	})
}

// RecoverQuestionTakes replays committed host takes that are still due, even
// after Hide or End, including if the original process died before calling the
// settlement port. Only enrolled shows are swept.
func (f *Facade) RecoverQuestionTakes(ctx context.Context) error {
	if f.takeSettlement == nil {
		return nil
	}
	shows, err := f.takeSettlement.Shows(ctx)
	if err != nil {
		return err
	}
	var failures error
	for _, s := range shows {
		if err := ctx.Err(); err != nil {
			return errors.Join(failures, err)
		}
		if validateShow(s) != nil || !validShowID(s.ShowID) {
			failures = errors.Join(failures, ErrBadRequest)
			continue
		}
		if !f.boostEnrolled(s) {
			continue
		}
		failures = errors.Join(failures, f.recoverShowTakes(ctx, s))
	}
	return failures
}

func (f *Facade) recoverShowTakes(ctx context.Context, s dal4askstage.ShowRef) error {
	var after string
	var failures error
	for {
		var docs []record.Record
		err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			// Only takes still due: a settled take is never read or settled again.
			q := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(s))).
				WhereField(dbo4askstage.FieldSettlementDue, dal.Equal, true).
				OrderBy(dal.Ascending(dal.DocumentID())).Limit(takeQuestionPageSize)
			if after != "" {
				q = q.StartAfter(dal.Cursor(after))
			}
			var err error
			docs, err = dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectIntoRecord(func() record.Record {
				// Read only the private receipt from each original. The full product
				// and financial proof belongs to the settlement transaction.
				return record.NewRecordWithIncompleteKey(const4askstage.QuestionsCollection, reflect.String, new(originalQuestionTake))
			}), tx)
			return err
		})
		if err != nil {
			return errors.Join(failures, err)
		}
		for _, doc := range docs {
			after = doc.Key().ID.(string)
			take := doc.Data().(*originalQuestionTake).LiveTake
			if take == nil {
				continue
			}
			if !validQuestionID(after) {
				failures = errors.Join(failures, ErrInvalidState)
				continue
			}
			failures = errors.Join(failures, f.settleTake(ctx, s, after))
		}
		if len(docs) < takeQuestionPageSize {
			return failures
		}
	}
}

func creditTarget(s dal4askstage.ShowRef, id string) p.CreditTarget {
	return p.CreditTarget{SpaceID: string(s.SpaceID), ServiceID: s.ShowID, SubjectID: id}
}
