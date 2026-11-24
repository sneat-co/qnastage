package admin4qnastage

import (
	"context"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	fieldCreatedAt = "createdAt"
	fieldPaidAt    = "paidAt"
	// spacesCollection is coretypes.NewSpaceKey's collection.
	spacesCollection = "spaces"
)

// ShowRow is a show as the admin lists it.
type ShowRow struct {
	SpaceID   string                    `json:"spaceID"`
	ShowID    string                    `json:"showID"`
	Code      string                    `json:"code,omitempty"`
	Title     string                    `json:"title"`
	State     string                    `json:"state"`
	Level     string                    `json:"level"`
	Demo      bool                      `json:"demo,omitempty"`
	Channel   *dbo4qnastage.ShowChannel `json:"channel,omitempty"`
	CreatedBy string                    `json:"createdBy"`
	CreatedAt time.Time                 `json:"createdAt"`
}

type show struct {
	spaceID, showID string
	dbo             *dbo4qnastage.ShowDbo
}

func (s show) row() ShowRow {
	return ShowRow{
		SpaceID: s.spaceID, ShowID: s.showID, Code: s.dbo.Code, Title: s.dbo.Title, State: s.dbo.State,
		Level: s.dbo.LevelKind(), Demo: s.dbo.IsDemo(), Channel: s.dbo.Channel,
		CreatedBy: s.dbo.CreatedBy, CreatedAt: s.dbo.CreatedAt,
	}
}

type purchase struct {
	spaceID, id string
	dbo         *dbo4qnastage.PurchaseDbo
}

// qnastageSpace is the Space of a record under spaces/{space}/ext/qnastage,
// "" for any other path (a collection group also matches other modules'
// collections of the same name).
func qnastageSpace(key *record.Key) string {
	ext := key.Parent()
	if ext == nil || ext.Collection() != const4qnastage.ExtCollection || ext.ID != const4qnastage.ExtensionIDString {
		return ""
	}
	space := ext.Parent()
	if space == nil || space.Collection() != spacesCollection || space.Parent() != nil {
		return ""
	}
	id, _ := space.ID.(string)
	return id
}

// readAll runs q in a read-only transaction.
func (s *Service) readAll(ctx context.Context, q dal.Query) (records []record.Record, err error) {
	err = s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		records, err = dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
		return err
	})
	return records, err
}

// recentShows are the newest shows of every Space (the collection group
// shows: kind, createdAt DESC).
func (s *Service) recentShows(ctx context.Context, limit int) ([]show, error) {
	q := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef(const4qnastage.ShowsCollection, ""))).
		WhereField(dbo4qnastage.FieldKind, dal.Equal, dbo4qnastage.ShowKind).
		OrderBy(dal.DescendingField(fieldCreatedAt)).
		Limit(limit).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
		})
	return s.showsOf(ctx, q)
}

// spaceShows are a Space's newest shows.
func (s *Service) spaceShows(ctx context.Context, spaceID string) ([]show, error) {
	q := dal.NewQueryBuilder(dal.From(dal4qnastage.NewShowsRef(coretypes.SpaceID(spaceID)))).
		OrderBy(dal.DescendingField(fieldCreatedAt)).
		Limit(SpaceShowsLimit).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
		})
	return s.showsOf(ctx, q)
}

func (s *Service) showsOf(ctx context.Context, q dal.Query) ([]show, error) {
	records, err := s.readAll(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]show, 0, len(records))
	for _, r := range records {
		if space := qnastageSpace(r.Key()); space != "" {
			out = append(out, show{spaceID: space, showID: r.Key().ID.(string), dbo: r.Data().(*dbo4qnastage.ShowDbo)})
		}
	}
	return out, nil
}

// recentPurchases are the newest purchases of every Space (the collection
// group purchases: paidAt DESC). QnAStage's is the only "purchases"
// collection the fleet defines (sneat-datatug; the firestore-collections CI
// gate fails on an undefined path), so the group holds QnAStage's records
// only; qnastageSpace still drops any other path. dalgo has no field-IN
// filter to narrow it by plan.
func (s *Service) recentPurchases(ctx context.Context, limit int) ([]purchase, error) {
	q := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef(const4qnastage.PurchasesCollection, ""))).
		OrderBy(dal.DescendingField(fieldPaidAt)).
		Limit(limit).
		SelectIntoRecord(newPurchaseRecord)
	return s.purchasesOf(ctx, q)
}

// spacePurchases are a Space's newest purchases.
func (s *Service) spacePurchases(ctx context.Context, spaceID string) ([]purchase, error) {
	q := dal.NewQueryBuilder(dal.From(dal4qnastage.NewPurchasesRef(coretypes.SpaceID(spaceID)))).
		OrderBy(dal.DescendingField(fieldPaidAt)).
		Limit(SpacePurchases).
		SelectIntoRecord(newPurchaseRecord)
	return s.purchasesOf(ctx, q)
}

func newPurchaseRecord() record.Record {
	return record.NewRecordWithIncompleteKey(const4qnastage.PurchasesCollection, reflect.String, new(dbo4qnastage.PurchaseDbo))
}

func (s *Service) purchasesOf(ctx context.Context, q dal.Query) ([]purchase, error) {
	records, err := s.readAll(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]purchase, 0, len(records))
	for _, r := range records {
		if space := qnastageSpace(r.Key()); space != "" {
			out = append(out, purchase{spaceID: space, id: r.Key().ID.(string), dbo: r.Data().(*dbo4qnastage.PurchaseDbo)})
		}
	}
	return out, nil
}

// spaceRecord reads spaces/{space}/ext/qnastage; a missing one is zero.
func (s *Service) spaceRecord(ctx context.Context, spaceID string) (*dbo4qnastage.SpaceDbo, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return nil, ErrBadRequest
	}
	dbo := new(dbo4qnastage.SpaceDbo)
	err := s.db.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(spaceID)), dbo))
	if err != nil && !record.IsNotFound(err) {
		return nil, err
	}
	return dbo, nil
}
