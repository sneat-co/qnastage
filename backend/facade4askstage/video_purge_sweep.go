package facade4askstage

import (
	"context"
	"errors"
	"reflect"
	"sync"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// The mark itself is durable. This cursor only rotates the bounded scan
// past unchanged foreign or failed entries; a cold process starts at the
// beginning and rereads the outstanding marks.
type clipPurgePage struct {
	mu    sync.Mutex
	after dal.Cursor
}

// Each tick reads at most one page of key projections. A failed delete keeps
// its mark; continue processing the rest of the page before reporting it.
func (f *Facade) retryMarkedClips(ctx context.Context) error {
	page := &f.clipPurgePage
	if !page.mu.TryLock() {
		return nil // this instance already has a tick draining marked files
	}
	defer page.mu.Unlock()
	var records []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef(const4askstage.QuestionsCollection, ""))).
			WhereField(dbo4askstage.FieldVideo+"."+dbo4askstage.FieldPurge, dal.Equal, true).
			OrderBy(dal.Ascending(dal.DocumentID())).Limit(SweepBatch)
		if page.after != "" {
			q = q.StartAfter(page.after)
		}
		var err error
		records, err = dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectKeysOnly(reflect.String), tx)
		return err
	})
	if err != nil {
		return err
	}
	var failures []error
	for _, rec := range records {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		key := rec.Key()
		page.after = dal.Cursor(key.String())
		if key.Parent() == nil {
			continue
		}
		show, ok := showRefOf(key.Parent())
		questionID, _ := key.ID.(string)
		if !ok || !validQuestionID(questionID) {
			continue
		}
		if err := f.purgeClip(ctx, show, questionID); err != nil {
			failures = append(failures, err)
		}
	}
	if len(records) < SweepBatch {
		page.after = ""
	}
	return errors.Join(failures...)
}
