package facade4askstage

import (
	"context"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Every submitted recording stores video.purge, including false; typed questions omit video.
func requireNoRecordings(ctx context.Context, tx dal.ReadTransaction, show dal4askstage.ShowRef) error {
	for _, marked := range []bool{false, true} {
		query := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(show))).
			WhereField(dbo4askstage.FieldVideo+"."+dbo4askstage.FieldPurge, dal.Equal, marked).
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
func (f *Facade) markEndedPrivateClips(ctx context.Context, show dal4askstage.ShowRef, stampID string) error {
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
			if s.Kind != dbo4askstage.ShowKind || s.LevelKind() != dbo4askstage.LevelVideo ||
				s.State != dbo4askstage.ShowStateEnded || s.StampID != stampID {
				return ErrInvalidState
			}
			if s.Usage != nil {
				return nil
			}
			if err := countDue(s, f.clock()); err != nil {
				return err
			}
			q := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(show))).
				WhereField(dbo4askstage.FieldVideo+"."+dbo4askstage.FieldPurge, dal.Equal, false).
				OrderBy(dal.Ascending(dal.DocumentID())).Limit(SweepBatch)
			if after != "" {
				q = q.StartAfter(after)
			}
			records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q.SelectIntoRecord(func() record.Record {
				return record.NewRecordWithIncompleteKey(const4askstage.QuestionsCollection, reflect.String, new(dbo4askstage.QuestionDbo))
			}), tx)
			if err != nil {
				return err
			}
			for _, r := range records {
				question := r.Data().(*dbo4askstage.QuestionDbo)
				if question.Video != nil && question.Video.Pub == "" && terminalPrivateStatus(question.Status) {
					if err := write(ctx, tx, r.Key(), set(true, dbo4askstage.FieldVideo, dbo4askstage.FieldPurge)); err != nil {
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
	case dbo4askstage.QuestionPending, dbo4askstage.QuestionHidden, dbo4askstage.QuestionRejected:
		return true
	default:
		return false
	}
}
