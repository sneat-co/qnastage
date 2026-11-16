package api4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// SweepShows runs the sweep on the instance's facade, building it on first
// use; a database that is not ready is that tick's error.
func TestAPI_SweepShows(t *testing.T) {
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	notReady := New(func(context.Context) (dal.DB, error) { return nil, errFaultDB }, facade4askstage.Options{})
	if _, err := notReady.SweepShows(context.Background(), now); !errors.Is(err, errFaultDB) {
		t.Fatalf("not ready: %v", err)
	}
	db := sneatcoretesting.NewMemoryDB()
	a := New(func(context.Context) (dal.DB, error) { return db, nil }, facade4askstage.Options{})
	sum, err := a.SweepShows(context.Background(), now)
	if err != nil || sum != (facade4askstage.SweepSummary{}) {
		t.Fatalf("empty sweep = %+v, %v", sum, err)
	}
}

var errFaultDB = errors.New("database not ready")
