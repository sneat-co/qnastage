package facade4qnastage

import (
	"context"
	"errors"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// RecoverFollowUpDepartures retries outstanding physical departures for one
// trusted show, regardless of its lifecycle state. It has no client route.
// The scoped range excludes unplaced people and visits already released.
// Its revision pins each attempt to the visit seen in this read, even if the
// same user subsequently returns to the same room.
func (f *Facade) RecoverFollowUpDepartures(ctx context.Context, show dal4qnastage.ShowRef) error {
	if err := validateShow(show); err != nil {
		return err
	}
	var people []record.Record
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewPeopleRef(show))).
			WhereField("followUpRoomID", dal.GreaterThen, "").SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.PeopleCollection, reflect.String, new(dbo4qnastage.PersonDbo))
		})
		var err error
		people, err = dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
		return err
	})
	if err != nil {
		return err
	}
	var failures error
	for _, rec := range people {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := rec.Data().(*dbo4qnastage.PersonDbo)
		uid, _ := rec.Key().ID.(string)
		if !callInID.MatchString(uid) || !followUpID.MatchString(p.FollowUpRoomID) || p.FollowUpRevision < 1 {
			failures = errors.Join(failures, ErrInvalidState)
			continue
		}
		err = f.leaveFollowUp(ctx, show, p.FollowUpRoomID, uid, p.FollowUpRevision, false)
		if err != nil && !errors.Is(err, ErrStale) {
			failures = errors.Join(failures, err)
		}
	}
	return failures
}
