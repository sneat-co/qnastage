package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// setEnded marks a show ended at `at` (nil: an ended show stored without endedAt).
func (e *env) setEnded(show dal4qnastage.ShowRef, at *time.Time) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4qnastage.NewShowKey(show), []update.Update{
			update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateEnded),
			update.ByFieldName(dbo4qnastage.FieldEndedAt, at),
		})
	}); err != nil {
		e.t.Fatal(err)
	}
}

// Studio's Completed list: only ended shows, the most recently ended first,
// one without endedAt last; plans, live and cancelled shows are not listed.
func TestEndedShows(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	shows, err := m.e.f.EndedShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(shows) != 1 || shows[0].ID != m.ended.ID || shows[0].State != dbo4qnastage.ShowStateEnded {
		t.Fatalf("mix: %s, %v", ids(shows), err)
	}
	early := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	m.e.setEnded(ref(m.ended), &early)
	m.e.setEnded(ref(m.undated), &late)
	m.e.setEnded(ref(m.dated), nil)
	for _, c := range []Caller{organiser, planAdmin} {
		shows, err = m.e.f.EndedShows(ctx, c, testShow.SpaceID)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{m.undated.ID, m.ended.ID, m.dated.ID}
		if len(shows) != len(want) {
			t.Fatalf("%s: %s", c.UserID, ids(shows))
		}
		for i, id := range want {
			if shows[i].ID != id {
				t.Fatalf("%s: order %s", c.UserID, ids(shows))
			}
		}
		if !shows[0].EndedAt.Equal(late) || shows[2].EndedAt != nil {
			t.Fatalf("endedAt: %v, %v", shows[0].EndedAt, shows[2].EndedAt)
		}
	}
}

// At most EndedShowsListed are answered.
func TestEndedShows_Capped(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for n := range const4qnastage.EndedShowsListed + 2 {
		p := e.plan(rid(n))
		ended := at.Add(time.Duration(n) * time.Hour)
		e.setEnded(dal4qnastage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}, &ended)
	}
	shows, err := e.f.EndedShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(shows) != const4qnastage.EndedShowsListed {
		t.Fatalf("%d shows, %v", len(shows), err)
	}
	if want := at.Add(time.Duration(const4qnastage.EndedShowsListed+1) * time.Hour); !shows[0].EndedAt.Equal(want) {
		t.Fatalf("newest = %v, want %v", shows[0].EndedAt, want)
	}
}

// The same doors as PlanningShows: a bad Space ID, anyone but the owner and
// admins, and a failed read.
func TestEndedShows_Refusals(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	if _, err := m.e.f.EndedShows(ctx, organiser, "not a space id!"); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("bad space: %v", err)
	}
	if _, err := m.e.f.EndedShows(ctx, Caller{UserID: "stranger"}, testShow.SpaceID); !errors.Is(err, ErrShowNotFound) {
		t.Fatalf("stranger: %v", err)
	}
}

type endedReadFails struct{ dal.DB }

func (endedReadFails) RunReadonlyTransaction(context.Context, dal.ROTxWorker, ...dal.TransactionOption) error {
	return errors.New("read failed")
}

func TestEndedShows_ReadFails(t *testing.T) {
	m := newMix(t)
	m.e.f.db = endedReadFails{DB: m.e.db}
	if shows, err := m.e.f.EndedShows(context.Background(), organiser, testShow.SpaceID); err == nil || shows != nil {
		t.Fatalf("%v, %v", shows, err)
	}
}

func TestCompareTimes(t *testing.T) {
	a := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	b := a.Add(time.Minute)
	for _, c := range []struct {
		x, y *time.Time
		want int
	}{{nil, nil, 0}, {nil, &a, -1}, {&a, nil, 1}, {&a, &b, -1}, {&b, &a, 1}, {&a, &a, 0}} {
		if got := compareTimes(c.x, c.y); got != c.want {
			t.Fatalf("compareTimes(%v, %v) = %d", c.x, c.y, got)
		}
	}
}
