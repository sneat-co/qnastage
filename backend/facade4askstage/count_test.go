package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
	gate    chan struct{} // when set, a query waits until it is closed, or its context ends
	fail    atomic.Bool
	panics  atomic.Bool // the query panics, as a bug in the scan would
	ros     atomic.Int32
}

func (d *scanDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadwriteTransaction(ctx, f, options...)
}

func (d *scanDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	d.ros.Add(1)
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
		select {
		case <-tx.d.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if tx.d.panics.Load() {
		panic("injected panic in the scan")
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
	f.counts.wg.Wait() // the hook runs after the result is published
	if db.queries.Load() != 2 || len(reported) != 2 {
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
	m.failed(c, now.Add(40*time.Second)) // full, none expired: not kept, but remembered as an overflow
	if _, kept := m.failedAt[c]; kept || len(m.failedAt) != 2 || !m.overflowAt.Equal(now.Add(40*time.Second)) {
		t.Fatalf("failures = %v, overflow at %v", m.failedAt, m.overflowAt)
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
	if voteStateMaxAge+voteTxTimeout >= countWait {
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

// A1, the review of askstage#5 (M1): a panic in the background count must
// not end the server. It becomes an ordinary count failure: reported to the
// hook, kept for the back-off, and the waiters are released.
func TestCount_APanicIsAFailureNotACrash(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db}
	db.panics.Store(true)
	f := e.facade(db)
	reported := make(chan error, 2)
	f.countFailed = func(_ dal4askstage.ShowRef, err error) { reported <- err }
	if live, err := f.Live(ctx, testShow); err != nil || live.State != "ending" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	f.counts.wg.Wait()
	if err := <-reported; !errors.Is(err, errCountPanicked) || !strings.Contains(err.Error(), "injected panic") {
		t.Fatalf("reported %v; want the panic as a count failure", err)
	}
	if _, kept := f.counts.failedAt[testShow]; !kept || len(f.counts.running) != 0 {
		t.Fatalf("failures %v, running %v", f.counts.failedAt, f.counts.running)
	}
	_, err := f.CountUsage(ctx, testShow) // a waiter gets the panic as its error
	wantErr(t, err, errCountPanicked)
	f.counts.wg.Wait()
	// The database is still usable: the panic left no transaction open.
	db.panics.Store(false)
	if usage, err := f.CountUsage(ctx, testShow); err != nil || usage == nil {
		t.Fatalf("a count after the panic: %+v, %v", usage, err)
	}
}

// A1: a panicking CountFailed hook is dropped; the waiters already have the
// result, and the next count runs.
func TestCount_APanickingHookIsDropped(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db}
	db.fail.Store(true)
	f := e.facade(db)
	calls := 0
	f.countFailed = func(dal4askstage.ShowRef, error) { calls++; panic("injected panic in the hook") }
	_, err := f.CountUsage(ctx, testShow)
	wantErr(t, err, errFault)
	f.counts.wg.Wait()
	db.fail.Store(false)
	if usage, err := f.CountUsage(ctx, testShow); err != nil || usage == nil || calls != 1 {
		t.Fatalf("after a panicking hook: %+v, %v, %d hook calls", usage, err, calls)
	}
}

// A1, the reviewer's minor 4: the result is published before the hook runs,
// so a hook that blocks does not hold the count's waiters.
func TestCount_ABlockedHookDoesNotHoldWaiters(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db}
	db.fail.Store(true)
	f := e.facade(db)
	release := make(chan struct{})
	f.countFailed = func(dal4askstage.ShowRef, error) { <-release }
	_, err := f.CountUsage(ctx, testShow)
	wantErr(t, err, errFault)
	close(release)
	f.counts.wg.Wait()
}

// The child half of TestCount_APanicDoesNotEndTheProcess.
const panicChildEnv = "ASKSTAGE_COUNT_PANIC_CHILD"

// A1, as the reviewer proved M1: in a child process the count's scan panics
// and the hook panics too. Before the fix the child exits with status 2 and
// a goroutine trace; now it must finish normally.
func TestCount_APanicDoesNotEndTheProcess(t *testing.T) {
	if os.Getenv(panicChildEnv) == "1" {
		e := newEnv(t)
		dueShow(e)
		db := &scanDB{inner: e.db}
		db.panics.Store(true)
		f := e.facade(db)
		f.countFailed = func(dal4askstage.ShowRef, error) { panic("injected panic in the hook") }
		if _, err := f.Live(context.Background(), testShow); err != nil {
			t.Fatal(err)
		}
		f.counts.wg.Wait()
		fmt.Println("child survived")
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCount_APanicDoesNotEndTheProcess$", "-test.count=1")
	cmd.Env = append(os.Environ(), panicChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "child survived") {
		t.Fatalf("the child process: %v\n%s", err, out)
	}
}

// A2, the review of askstage#5 (major 1): when the failure memory is full,
// a failure that cannot be kept still holds live builds back for a minute,
// for every show the memory does not hold. CountUsage still counts.
func TestCount_BackOffHoldsWhenTheFailureMemoryIsFull(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db}
	db.fail.Store(true)
	f := e.facade(db)
	f.counts.max = 1
	f.counts.failedAt[dal4askstage.ShowRef{SpaceID: "s", HappeningID: "full"}] = e.clock.now() // the memory is full
	build := func() {
		t.Helper()
		if _, err := f.Live(ctx, testShow); err != nil {
			t.Fatal(err)
		}
		f.counts.wg.Wait()
	}
	build() // fails; the failure cannot be kept
	if _, kept := f.counts.failedAt[testShow]; kept || db.queries.Load() != 1 {
		t.Fatalf("failures %v, queries %d", f.counts.failedAt, db.queries.Load())
	}
	e.clock.t = e.clock.t.Add(countRetryGap - time.Millisecond)
	build()
	if db.queries.Load() != 1 {
		t.Fatal("a build scanned again within a minute of a failure the memory could not keep")
	}
	_, err := f.CountUsage(ctx, testShow) // the server's entry point is not held back
	wantErr(t, err, errFault)
	f.counts.wg.Wait()
	if db.queries.Load() != 2 {
		t.Fatalf("CountUsage: %d queries", db.queries.Load())
	}
	e.clock.t = e.clock.t.Add(countRetryGap)
	db.fail.Store(false)
	build() // a minute after the last failure it could not keep, builds count again
	if e.show().Usage == nil {
		t.Fatal("no count after the back-off")
	}
}

// A3, the review of askstage#5 (m1): Shutdown waits for running counts, and
// no count starts after it.
func TestShutdown_WaitsForRunningCounts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db, gate: make(chan struct{})}
	f := e.facade(db)
	if _, err := f.Live(ctx, testShow); err != nil { // starts the count, held
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- f.Shutdown(ctx) }()
	select {
	case err := <-stopped:
		t.Fatalf("Shutdown returned %v while a count was running", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(db.gate)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if e.show().Usage == nil {
		t.Fatal("the running count did not finish")
	}
	other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hpOther"}
	_, err := f.CountUsage(ctx, other)
	wantErr(t, err, ErrTryAgain)
}

// A3: when Shutdown's context ends first, the running counts are cancelled
// and Shutdown answers the context's error.
func TestShutdown_CancelsCountsWhenItsContextEnds(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	db := &scanDB{inner: e.db, gate: make(chan struct{})} // never opened: only cancelling ends the scan
	f := e.facade(db)
	reported := make(chan error, 1)
	f.countFailed = func(_ dal4askstage.ShowRef, err error) { reported <- err }
	if _, err := f.Live(ctx, testShow); err != nil {
		t.Fatal(err)
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	wantErr(t, f.Shutdown(ended), context.Canceled)
	f.counts.wg.Wait()
	wantErr(t, <-reported, context.Canceled)
	if e.show().Usage != nil {
		t.Fatal("a cancelled count wrote usage")
	}
	if _, err := f.Live(ctx, testShow); err != nil || db.queries.Load() != 1 {
		t.Fatalf("a build after Shutdown: %v, %d queries", err, db.queries.Load())
	}
}

// A5, a surviving mutant of askstage#5: once usage is set, a live build
// starts no count flight. It runs its own read-only transaction and no other.
func TestLive_StartsNoCountOnceUsageIsSet(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dueShow(e)
	if _, err := e.f.CountUsage(ctx, testShow); err != nil {
		t.Fatal(err)
	}
	db := &scanDB{inner: e.db}
	f := e.facade(db)
	if live, err := f.Live(ctx, testShow); err != nil || live.State != "ended" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	f.counts.wg.Wait()
	if got := db.ros.Load(); got != 1 {
		t.Fatalf("%d read-only transactions; want 1 (the build's own, no count)", got)
	}
}
