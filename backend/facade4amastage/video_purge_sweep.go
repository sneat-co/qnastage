package facade4amastage

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// A tick drains at most SweepBatch original questions. Foreign keys and
// transient failures do not use that allowance. Continue through those pages
// within this invocation, so cold instances make the same progress as warm
// ones. A deadline makes an unfinished search observable to the scheduler.
func (f *Facade) retryMarkedClips(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	remaining := SweepBatch
	var after dal.Cursor
	var failure error
	for {
		if err := ctx.Err(); err != nil {
			return errors.Join(failure, err)
		}
		var records []record.Record
		err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			q := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef(const4amastage.QuestionsCollection, ""))).
				WhereField(dbo4amastage.FieldVideo+"."+dbo4amastage.FieldPurge, dal.Equal, true).
				OrderBy(dal.Ascending(dal.DocumentID())).Limit(SweepBatch)
			if after != "" {
				q = q.StartAfter(after)
			}
			var err error
			records, err = dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectKeysOnly(reflect.String), tx)
			return err
		})
		if err != nil {
			return errors.Join(failure, err)
		}
		for _, rec := range records {
			if err := ctx.Err(); err != nil {
				return errors.Join(failure, err)
			}
			key := rec.Key()
			after = dal.Cursor(key.String())
			if key.Parent() == nil {
				continue
			}
			show, ok := showRefOf(key.Parent())
			questionID, _ := key.ID.(string)
			if !ok || !validQuestionID(questionID) {
				continue
			}
			if err := f.purgeClip(ctx, show, questionID); err != nil {
				failure = err
			} else {
				remaining--
				if remaining == 0 {
					return failure
				}
			}
		}
		if len(records) < SweepBatch {
			return failure
		}
	}
}
