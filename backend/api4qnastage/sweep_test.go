package api4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

var errFaultDB = errors.New("database not ready")

// dueCancelledShow writes a cancelled show whose sweepAt is still set (a
// record from before slice 11): the sweep clears it once it is due.
func dueCancelledShow(t *testing.T, db dal.DB, due time.Time) {
	t.Helper()
	key := dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: "space1", ShowID: "sh_due"})
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateCancelled, SweepAt: &due}))
	}); err != nil {
		t.Fatal(err)
	}
}

// SweepShows runs the sweep on the instance's facade, building it on first
// use, with the tick's now: a show due at T is not found at T − 1 s and is
// at T. A database that is not ready is that tick's error.
func TestAPI_SweepShows(t *testing.T) {
	due := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	notReady := New(func(context.Context) (dal.DB, error) { return nil, errFaultDB }, facade4qnastage.Options{})
	if _, err := notReady.SweepShows(context.Background(), due); !errors.Is(err, errFaultDB) {
		t.Fatalf("not ready: %v", err)
	}
	db := sneatcoretesting.NewMemoryDB()
	dueCancelledShow(t, db, due)
	a := New(func(context.Context) (dal.DB, error) { return db, nil }, facade4qnastage.Options{Now: func() time.Time { return due }})
	if sum, err := a.SweepShows(context.Background(), due.Add(-time.Second)); err != nil || sum != (facade4qnastage.SweepSummary{}) {
		t.Fatalf("before due = %+v, %v", sum, err)
	}
	if sum, err := a.SweepShows(context.Background(), due); err != nil || sum != (facade4qnastage.SweepSummary{Cleared: 1}) {
		t.Fatalf("at due = %+v, %v", sum, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.SweepShows(cancelled, due); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled = %v", err)
	}
}
