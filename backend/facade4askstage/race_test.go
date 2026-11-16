package facade4askstage

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// meetingDB holds the first attempt of each of two read-write transactions
// right after it has read the AskStage space record, until the other one has
// read it too (or a second passes). Both then decide on the same counter and
// the same shows, so they really compete; the database must make one of
// them retry. attempts counts the transaction bodies run, retries included.
type meetingDB struct {
	inner    dal.TransactionCoordinator
	space    *record.Key
	arrived  sync.WaitGroup
	attempts atomic.Int32
	// timedOut is set when a first attempt waited the whole second: the two
	// transactions did not both reach the record, so they did not compete.
	timedOut atomic.Bool
}

func newMeetingDB(inner dal.TransactionCoordinator, space *record.Key) *meetingDB {
	d := &meetingDB{inner: inner, space: space}
	d.arrived.Add(2)
	return d
}

func (d *meetingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	first := true
	return d.inner.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		d.attempts.Add(1)
		wait := first
		first = false
		return f(ctx, meetingTx{ReadwriteTransaction: tx, d: d, wait: wait})
	}, options...)
}

func (d *meetingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, f, options...)
}

type meetingTx struct {
	dal.ReadwriteTransaction
	d    *meetingDB
	wait bool
}

func (tx meetingTx) Get(ctx context.Context, rec record.Record) error {
	err := tx.ReadwriteTransaction.Get(ctx, rec)
	if tx.wait && rec.Key().String() == tx.d.space.String() {
		tx.d.arrived.Done()
		met := make(chan struct{})
		go func() { tx.d.arrived.Wait(); close(met) }()
		select {
		case <-met:
		case <-time.After(time.Second):
			tx.d.timedOut.Store(true)
		}
	}
	return err
}

// race runs the owner's and an admin's creates at once, each through its own
// facade (two server instances), over the meeting database.
func (e *env) race(reqs [2]CreateShowRequest) (d *meetingDB, results [2]error) {
	e.t.Helper()
	d = newMeetingDB(e.db, dal4askstage.NewSpaceRecordKey(testShow.SpaceID))
	callers := [2]Caller{organiser, {UserID: "u_admin"}}
	roles := anySpace{organiser.UserID: {SpaceRoleOwner}, "u_admin": {SpaceRoleAdmin}}
	now := e.clock.t
	var wg sync.WaitGroup
	for i := range 2 {
		f := newFacade(d, Options{Now: func() time.Time { return now }, SpaceRoles: roles})
		wg.Go(func() { _, _, results[i] = f.CreateShow(context.Background(), callers[i], reqs[i]) })
	}
	wg.Wait()
	return d, results
}

// oneEach checks one create succeeded and the other was refused with want.
func oneEach(t *testing.T, results [2]error, want error) {
	t.Helper()
	ok, refused := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, want):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("results = %v: want one success and one %v", results, want)
	}
}

// Two creates compete for the 20th not-started slot (F6): one gets it, the
// other is refused; the counter moves once and one claim is made.
func TestCreateShow_TwoCompeteForTheLastNotStartedSlot(t *testing.T) {
	e := planEnv(t)
	for n := range 19 {
		e.plan(rid(n))
	}
	e.clock.tick()
	d, results := e.race([2]CreateShowRequest{createReq(rid(40)), createReq(rid(41))})
	oneEach(t, results, ErrNotStartedLimit)
	if c := e.spaceRecord().ShowsCreated; c.Count != 20 {
		t.Fatalf("counter = %+v, want 20", c)
	}
	if n := len(e.claims()); n != 20 {
		t.Fatalf("claims = %d, want 20", n)
	}
	if n := d.attempts.Load(); n < 3 {
		t.Fatalf("attempts = %d: the two creates did not compete (no retry)", n)
	}
}

// Two creates compete for the 50th create of the day (R3), deleted shows
// included: one gets it, the other is refused; the counter moves once.
func TestCreateShow_TwoCompeteForTheFiftiethOfTheDay(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	e.clock.t = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	for n := range 49 {
		p := e.plan(rid(n))
		e.clock.tick()
		if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}); err != nil {
			t.Fatal(err)
		}
	}
	d, results := e.race([2]CreateShowRequest{createReq(rid(60)), createReq(rid(61))})
	oneEach(t, results, ErrPerDayLimit)
	if c := e.spaceRecord().ShowsCreated; *c != (dbo4askstage.ShowsCreated{Day: "2026-11-20", Count: 50}) {
		t.Fatalf("counter = %+v, want 50 on 2026-11-20", c)
	}
	if n := len(e.claims()); n != 50 { // 49 retired codes and the winner's
		t.Fatalf("claims = %d, want 50", n)
	}
	if n := d.attempts.Load(); n < 3 {
		t.Fatalf("attempts = %d: the two creates did not compete (no retry)", n)
	}
}

// countingDB counts the records its read-write transactions' queries return.
type countingDB struct {
	inner   dal.TransactionCoordinator
	records int
}

func (d *countingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, countingTx{ReadwriteTransaction: tx, d: d})
	}, options...)
}

func (d *countingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, f, options...)
}

type countingTx struct {
	dal.ReadwriteTransaction
	d *countingDB
}

func (tx countingTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	r, err := tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	return countingReader{RecordsReader: r, d: tx.d}, nil
}

type countingReader struct {
	dal.RecordsReader
	d *countingDB
}

func (r countingReader) Next() (record.Record, error) {
	rec, err := r.RecordsReader.Next()
	if err == nil {
		r.d.records++
	}
	return rec, err
}

// T0's count of shows not started reads at most 20 records in all: the
// second query asks only for what the first left (20 - n), however many
// scheduled shows the Space holds.
func TestCreateShow_TheNotStartedCountReadsAtMost20(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	for n := range 5 {
		e.plan(rid(n))
	}
	// 20 scheduled shows, written directly (no create could pass 20).
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for n := range 20 {
			ref := dal4askstage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ShowIDFor(testShow.SpaceID, "u_seed", rid(100+n))}
			s := &dbo4askstage.ShowDbo{Kind: dbo4askstage.ShowKind, State: dbo4askstage.ShowStateScheduled, Languages: []string{"en"}, CreatedAt: e.clock.t}
			if err := tx.Insert(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(ref), s)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	d := &countingDB{inner: e.db}
	e.clock.tick()
	_, _, err := newFacade(d, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles()}).CreateShow(ctx, organiser, createReq(rid(50)))
	wantErr(t, err, ErrNotStartedLimit)
	if d.records != const4askstage.ShowsNotStarted {
		t.Fatalf("the count read %d records, want %d (5 planning, then 15 scheduled)", d.records, const4askstage.ShowsNotStarted)
	}
}
