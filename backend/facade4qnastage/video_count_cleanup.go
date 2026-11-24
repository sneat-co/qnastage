package facade4qnastage

import (
	"context"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// Every submitted recording stores video.purge, including false; typed questions omit video.
func requireNoRecordings(ctx context.Context, tx dal.ReadTransaction, show dal4qnastage.ShowRef) error {
	for _, marked := range []bool{false, true} {
		query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewQuestionsRef(show))).
			WhereField(dbo4qnastage.FieldVideo+"."+dbo4qnastage.FieldPurge, dal.Equal, marked).
			Limit(1).SelectKeysOnly(reflect.String)
		rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			return ErrInvalidState
		}
	}
	return nil
}

// Mark private submitted recordings before usage retires terminal discovery.
// End closes submission and approval. The count fences subsequent hides with the board version.
// Each page commits only its durable marks; the scheduled worker deletes the
// bytes after commit, independently of the usage count and financial outcome.
func (f *Facade) markEndedPrivateClips(ctx context.Context, show dal4qnastage.ShowRef, stampID string) error {
	var after dal.Cursor
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var next dal.Cursor
		err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			next = ""
			s, err := getShow(ctx, tx, show)
			if err != nil {
				return err
			}
			if s.Kind != dbo4qnastage.ShowKind || s.LevelKind() != dbo4qnastage.LevelVideo ||
				s.State != dbo4qnastage.ShowStateEnded || s.StampID != stampID {
				return ErrInvalidState
			}
			if s.Usage != nil {
				return nil
			}
			if err := countDue(s, f.clock()); err != nil {
				return err
			}
			q := dal.NewQueryBuilder(dal.From(dal4qnastage.NewQuestionsRef(show))).
				WhereField(dbo4qnastage.FieldVideo+"."+dbo4qnastage.FieldPurge, dal.Equal, false).
				OrderBy(dal.Ascending(dal.DocumentID())).Limit(SweepBatch)
			if after != "" {
				q = q.StartAfter(after)
			}
			records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectIntoRecord(func() record.Record {
				return record.NewRecordWithIncompleteKey(const4qnastage.QuestionsCollection, reflect.String, new(dbo4qnastage.QuestionDbo))
			}), tx)
			if err != nil {
				return err
			}
			for _, r := range records {
				question := r.Data().(*dbo4qnastage.QuestionDbo)
				if question.Video != nil && question.Video.Pub == "" && terminalPrivateStatus(question.Status) {
					if err := write(ctx, tx, r.Key(), set(true, dbo4qnastage.FieldVideo, dbo4qnastage.FieldPurge)); err != nil {
						return err
					}
				}
			}
			if len(records) == SweepBatch {
				next = dal.Cursor(records[len(records)-1].Key().ID.(string))
			}
			return nil
		})
		if err != nil || next == "" {
			return err
		}
		after = next
	}
}

func terminalPrivateStatus(status string) bool {
	switch status {
	case dbo4qnastage.QuestionPending, dbo4qnastage.QuestionHidden, dbo4qnastage.QuestionRejected:
		return true
	default:
		return false
	}
}
