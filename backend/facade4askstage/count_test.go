package facade4askstage

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
)

// scanDB counts the key scans' queries, can hold them until released, and
// can fail them.
type scanDB struct {
	inner   dal.TransactionCoordinator
	queries atomic.Int32
	gate    chan struct{} // when set, a query waits until it is closed
	fail    atomic.Bool
}

func (d *scanDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadwriteTransaction(ctx, f, options...)
}

func (d *scanDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, scanTx{ReadTransaction: tx, d: d})
	}, options...)
}

type scanTx struct {
	dal.ReadTransaction
	d *scanDB
}

func (tx scanTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	tx.d.queries.Add(1)
	if tx.d.gate != nil {
		<-tx.d.gate
	}
	if tx.d.fail.Load() {
		return nil, errFault
	}
	return tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

func dueShow(e *env) {
	e.countedShow()
	e.clock.t = e.clock.t.Add(countWait)
}

// Astra's review: concurrent public reads must not each start the key scan.
// Twenty builds at once start one count, which runs off their requests; a
// CountUsage meanwhile joins it.
func TestCount_ConcurrentBuildsScanOnce(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	v := e.open().V
	db := &scanDB{inner: e.db, gate: make(chan struct{})}
	f := e.facade(db)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			live, err := f.Live(ctx, testShow)
			if err != nil || live.State != "ending" {
				t.Errorf("live = %+v, %v", live, err)
			}
		})
	}
	wg.Wait() // every build answered while the count is held: none waited on it
	joined := make(chan error, 1)
	go func() {
		usage, err := f.CountUsage(ctx, testShow)
		if err == nil && usage.Questions != 5 {
			err = errors.New("wrong usage")
		}
		joined <- err
	}()
	close(db.gate)
	if err := <-joined; err != nil {
		t.Fatalf("CountUsage joining the running count: %v", err)
	}
	f.counts.wg.Wait()
	if got := db.queries.Load(); got != 2 {
		t.Fatalf("%d scan queries; want 2 (one count: questions and people)", got)
	}
	if e.show().Usage == nil || e.open().V != v+1 {
		t.Fatalf("usage %v, open v %d -> %d", e.show().Usage, v, e.open().V)
	}
	// Counted: a later count reads the show and scans nothing.
	if _, err := f.CountUsage(ctx, testShow); err != nil || db.queries.Load() != 2 {
		t.Fatalf("a count after usage was set: %v, %d scan queries", err, db.queries.Load())
	}
}

// A failed count is reported, and a build does not start another for a
// minute; CountUsage may.
func TestCount_AFailedCountWaitsAMinuteForTheNextBuild(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db}
	db.fail.Store(true)
	f := e.facade(db)
	var reported []error
	f.countFailed = func(show dal4askstage.ShowRef, err error) {
		if show != testShow {
			t.Errorf("reported for %+v", show)
		}
		time.Sleep(20 * time.Millisecond) // a slow hook: waiters must still find it done
		reported = append(reported, err)
	}
	build := func() {
		t.Helper()
		if _, err := f.Live(ctx, testShow); err != nil {
			t.Fatal(err)
		}
		f.counts.wg.Wait()
	}
	build()
	if db.queries.Load() != 1 || len(reported) != 1 || !errors.Is(reported[0], errFault) {
		t.Fatalf("queries %d, reported %v", db.queries.Load(), reported)
	}
	e.clock.t = e.clock.t.Add(countRetryGap - time.Millisecond)
	build()
	if db.queries.Load() != 1 {
		t.Fatal("a build started a count within a minute of a failed one")
	}
	_, err := f.CountUsage(ctx, testShow)
	wantErr(t, err, errFault)
	if db.queries.Load() != 2 || len(reported) != 2 { // reported before CountUsage returned
		t.Fatalf("CountUsage: %d queries, reported %v", db.queries.Load(), reported)
	}
	e.clock.t = e.clock.t.Add(countRetryGap)
	db.fail.Store(false)
	build()
	if e.show().Usage == nil || len(f.counts.failedAt) != 0 {
		t.Fatalf("after the gap: usage %v, failures kept %v", e.show().Usage, f.counts.failedAt)
	}
}

// A count that is not due is an answer, not a failure: not reported, and it
// does not hold back the next build.
func TestCount_NotDueIsNotAFailure(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	reported := 0
	e.f.countFailed = func(dal4askstage.ShowRef, error) { reported++ }
	_, err := e.f.CountUsage(context.Background(), testShow)
	wantErr(t, err, ErrInvalidState)
	e.endShow()
	_, err = e.f.CountUsage(context.Background(), testShow)
	wantErr(t, err, ErrCountNotDue)
	if reported != 0 || len(e.f.counts.failedAt) != 0 {
		t.Fatalf("reported %d, failures kept %v", reported, e.f.counts.failedAt)
	}
}

func TestCount_Bounded(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db, gate: make(chan struct{})}
	f := e.facade(db)
	f.counts.max = 1
	if _, err := f.Live(ctx, testShow); err != nil { // holds the one place
		t.Fatal(err)
	}
	other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hpOther"}
	_, err := f.CountUsage(ctx, other)
	wantErr(t, err, ErrTryAgain)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = f.CountUsage(cancelled, testShow) // joins, then stops waiting
	wantErr(t, err, context.Canceled)
	close(db.gate)
	f.counts.wg.Wait()
	_, err = f.CountUsage(ctx, dal4askstage.ShowRef{})
	wantErr(t, err, ErrBadRequest)

	m := newCountFlights()
	m.max = 2
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	a, b, c := dal4askstage.ShowRef{SpaceID: "s", HappeningID: "a"}, dal4askstage.ShowRef{SpaceID: "s", HappeningID: "b"}, dal4askstage.ShowRef{SpaceID: "s", HappeningID: "c"}
	m.failed(a, now)
	m.failed(b, now.Add(30*time.Second))
	m.failed(c, now.Add(40*time.Second)) // full, none expired: not kept
	if _, kept := m.failedAt[c]; kept || len(m.failedAt) != 2 {
		t.Fatalf("failures = %v", m.failedAt)
	}
	m.failed(c, now.Add(61*time.Second)) // a expired: dropped
	if _, kept := m.failedAt[a]; kept || len(m.failedAt) != 2 {
		t.Fatalf("failures = %v", m.failedAt)
	}
}

// The review of askstage#5: the count's two transactions read people and
// tallies apart, so a vote landing between them would be in usage.votes but
// its voter missing from participants. That cannot happen only because of
// the timing the sheet sets: a vote is checked against a copy at most 5 s
// old and its transaction is given 10 s, so a vote whose copy was read
// before End cannot commit later than about End + 15 s, well before the
// count may start at End + 60 s. This test pins that ordering: the latest
// accepted late vote, its transaction's deadline, and the next vote
// refused.
func TestVote_ALateVoteCannotLandAfterTheCountStarts(t *testing.T) {
	// The sheet's values (T2, Appendix E), and their ordering.
	if voteStateMaxAge != 5*time.Second || voteTxTimeout != 10*time.Second || countWait != 60*time.Second {
		t.Fatalf("copy age %v, vote deadline %v, count wait %v; the sheet says 5 s, 10 s and 60 s", voteStateMaxAge, voteTxTimeout, countWait)
	}
	if !(voteStateMaxAge+voteTxTimeout < countWait) {
		t.Fatalf("a vote may commit %v after its copy was read; the count starts %v after End", voteStateMaxAge+voteTxTimeout, countWait)
	}
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	e.goLive()
	e.clock.tick()
	if _, err := e.vote(viewer1, ids[0]); err != nil { // reads the copy, before End
		t.Fatal(err)
	}
	copyReadAt := e.clock.now()
	e.endShow()
	endedAt := *e.show().EndedAt
	db := &deadlineDB{TransactionCoordinator: e.db}
	e.f.db = db // the same facade: its copy read before End
	// The latest vote the copy still accepts: exactly 5 s after its read.
	e.clock.t = copyReadAt.Add(voteStateMaxAge)
	if _, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[1]}); err != nil {
		t.Fatalf("the latest late vote: %v", err)
	}
	if returned := time.Now(); !db.ok || db.deadline.After(returned.Add(voteTxTimeout)) {
		t.Fatalf("the vote's transaction deadline is %v after it returned (set %t); want at most %v", db.deadline.Sub(returned), db.ok, voteTxTimeout)
	}
	if latest := copyReadAt.Add(voteStateMaxAge + voteTxTimeout); !latest.Before(endedAt.Add(countWait)) {
		t.Fatalf("the late vote may commit at %v, not before the count may start at %v", latest, endedAt.Add(countWait))
	}
	// A moment later the copy is too old; the fresh one shows the show ended.
	e.clock.t = e.clock.t.Add(time.Millisecond)
	_, err := e.f.Vote(ctx, voterOnly1, VoteRequest{Show: testShow, QuestionID: ids[1]})
	wantErr(t, err, ErrNotVotable)
}
