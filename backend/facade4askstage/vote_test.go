package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func (e *env) vote(c Caller, q string) (*VoteResult, error) {
	e.clock.tick()
	return e.f.Vote(context.Background(), c, VoteRequest{Show: testShow, QuestionID: q})
}

// tallies sums the N tallies of testShow.
func (e *env) tallies(n int) (counts map[string]int, total int) {
	counts = map[string]int{}
	for i := range n {
		key := dal4askstage.NewVoteCountKey(testShow, i)
		if !exists(e.t, e.db, key) {
			continue
		}
		tally := readRecord[dbo4askstage.VoteCountDbo](e.t, e.db, key)
		for q, c := range tally.Counts {
			counts[q] += c
		}
		total += tally.Total
	}
	return counts, total
}

func TestVote_CountsOnceAndDoesNotBump(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	vBefore := e.open().V
	r, err := e.vote(viewer2, q)
	if err != nil || r.AlreadyVoted || !r.Votes[q] {
		t.Fatalf("vote = %+v, %v", r, err)
	}
	r, err = e.vote(viewer2, q)
	if err != nil || !r.AlreadyVoted {
		t.Fatalf("second vote = %+v, %v", r, err)
	}
	if _, err := e.vote(viewer1, q); err != nil {
		t.Fatal(err)
	}
	counts, total := e.tallies(10)
	if counts[q] != 2 || total != 2 {
		t.Fatalf("tallies: counts %v, total %d; want 2 and 2", counts, total)
	}
	if p := e.person(viewer2.UserID); !p.Votes[q] {
		t.Fatalf("person votes = %v", p.Votes)
	}
	if o, b := e.open(), e.stamp(); o.V != vBefore || b.V != vBefore {
		t.Fatalf("a vote bumped: open v %d, stamp v %d, want %d", o.V, b.V, vBefore)
	}
}

func TestVote_OnlyApprovedOrPresentingWhileRunning(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(4)
	pending := e.submitAs(viewer1, "p", "Waiting?")
	o := e.open()
	o.StatusOf[ids[1]] = dbo4askstage.StatusOfPresenting
	o.StatusOf[ids[2]] = dbo4askstage.StatusOfFinished
	o.Entries[3] = dbo4askstage.Entry{ID: ids[3], N: 4, Hidden: true}
	e.setRecord(dal4askstage.NewOpenKey(testShow), o)
	e.clock.t = e.clock.t.Add(6 * time.Second) // let the vote copy expire
	for q, want := range map[string]error{ids[0]: nil, ids[1]: nil, ids[2]: ErrNotVotable, ids[3]: ErrNotVotable, pending: ErrNotVotable, "q_unknown": ErrNotVotable} {
		_, err := e.vote(viewer2, q)
		if want == nil && err != nil {
			t.Fatalf("vote on %s: %v", q, err)
		}
		if want != nil {
			wantErr(t, err, want)
		}
	}
	// Ended, seen once the copy is older than 5 s.
	e.clock.t = e.clock.t.Add(6 * time.Second)
	if _, err := e.vote(viewer1, ids[1]); err != nil {
		t.Fatal(err)
	}
	e.endShow()
	if _, err := e.vote(viewer1, ids[0]); err != nil {
		t.Fatalf("within 5 s of End the old copy still accepts: %v", err)
	}
	e.clock.t = e.clock.t.Add(6 * time.Second)
	_, err := e.vote(viewer2, ids[0])
	wantErr(t, err, ErrNotVotable)
}

func TestVote_CancelledShow(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
	s.State = dbo4askstage.ShowStateCancelled
	e.setRecord(dal4askstage.NewShowKey(testShow), s)
	_, err := e.vote(viewer2, q)
	wantErr(t, err, ErrNotVotable)
}

func TestVote_QuestionOnAClosedPage(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(101)
	if _, err := e.vote(viewer1, ids[0]); err != nil {
		t.Fatalf("vote on page 0: %v", err)
	}
	// A refresh keeps page 0 while its pageChangedAt is unchanged, and re-reads
	// it once a hide on it changes pageChangedAt.
	e.clock.t = e.clock.t.Add(6 * time.Second)
	if _, err := e.vote(viewer2, ids[1]); err != nil {
		t.Fatalf("vote after refresh: %v", err)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, QuestionRequest{Show: testShow, QuestionID: ids[2]}); err != nil {
		t.Fatal(err)
	}
	e.clock.t = e.clock.t.Add(6 * time.Second)
	_, err := e.vote(viewer2, ids[2])
	wantErr(t, err, ErrNotVotable)
	if st := e.f.votes.shows[testShow].state; st.pages[0].changedAt != e.open().PageChangedAt["0"] {
		t.Fatalf("page 0 not re-read: kept changedAt %d", st.pages[0].changedAt)
	}
}

func TestVote_Refusals(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	q := ids[0]
	ctx := context.Background()
	_, err := e.f.Vote(ctx, Caller{}, VoteRequest{Show: testShow, QuestionID: q})
	wantErr(t, err, ErrUnauthenticated)
	_, err = e.f.Vote(ctx, viewer1, VoteRequest{Show: dal4askstage.ShowRef{SpaceID: "space1"}, QuestionID: q})
	wantErr(t, err, ErrBadRequest)
	_, err = e.f.Vote(ctx, viewer1, VoteRequest{Show: testShow})
	wantErr(t, err, ErrBadRequest)
	_, err = e.f.Vote(ctx, viewer1, VoteRequest{Show: dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "none"}, QuestionID: q})
	wantErr(t, err, ErrShowNotFound)
	if _, err := e.vote(viewer1, q); err != nil {
		t.Fatal(err)
	}
	// Within the same second: a retry answers "voted", another vote is too fast.
	if r, err := e.f.Vote(ctx, viewer1, VoteRequest{Show: testShow, QuestionID: q}); err != nil || !r.AlreadyVoted {
		t.Fatalf("retry = %+v, %v", r, err)
	}
	_, err = e.f.Vote(ctx, viewer1, VoteRequest{Show: testShow, QuestionID: ids[1]})
	wantErr(t, err, ErrTooFast)
	broken := newFacade(e.db, Options{Now: e.clock.now, Random: &failingReader{}})
	_, err = broken.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: q})
	wantErr(t, err, errFault)
}

func TestRandom_RejectsBiasedDraws(t *testing.T) {
	f := newFacade(nil, Options{Random: prefixReader([]byte{0xFF, 0xFF, 0x00, 0x03}, []byte{250, 1})})
	if n, err := f.randomInt(10); err != nil || n != 3 {
		t.Fatalf("randomInt = %d, %v; want 3", n, err)
	}
	if s, err := f.randomString("abc", 1); err != nil || s != "b" {
		t.Fatalf("randomString = %q, %v; want b", s, err)
	}
}

// steppingClock moves on by step at every reading.
type steppingClock struct {
	t    time.Time
	step time.Duration
}

func (c *steppingClock) now() time.Time { c.t = c.t.Add(c.step); return c.t }

// The age of the copy is checked after it is obtained: a copy that is more
// than 5 s old by then (a slow read, or a long wait) answers "try again".
func TestVote_StateAgeCheckedAfterTheRead(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	clock := &steppingClock{t: e.clock.now(), step: 6 * time.Second}
	f := newFacade(e.db, Options{Now: clock.now})
	_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
	wantErr(t, err, ErrTryAgain)
}

// deadlineDB records the deadline of every read-write transaction.
type deadlineDB struct {
	dal.TransactionCoordinator
	deadline time.Time
	ok       bool
}

func (d *deadlineDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	d.deadline, d.ok = ctx.Deadline()
	return d.TransactionCoordinator.RunReadwriteTransaction(ctx, f, options...)
}

func TestVote_TransactionIsGiven10Seconds(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	db := &deadlineDB{TransactionCoordinator: e.db}
	f := e.facade(db)
	start := time.Now()
	if _, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	end := time.Now()
	if !db.ok || db.deadline.Before(start.Add(voteTxTimeout)) || db.deadline.After(end.Add(voteTxTimeout)) {
		t.Fatalf("vote transaction deadline %v (set %v), want 10 s after the call", db.deadline.Sub(start), db.ok)
	}
}

// blockingDB holds every read-only transaction of one show until release
// is closed, and fails them with err when set.
type blockingDB struct {
	dal.TransactionCoordinator
	started chan struct{}
	release chan struct{}
	err     error
}

func (d *blockingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	d.started <- struct{}{}
	<-d.release
	if d.err != nil {
		return d.err
	}
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, f, options...)
}

// One caller refreshes a show's copy; others wait on that refresh, not on a
// lock, so a vote for another show, or a caller that gives up, is not held.
func TestVoteState_SharedRefreshHoldsNoLockAcrossTheRead(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	e.approvedQuestions(1)
	db := &blockingDB{TransactionCoordinator: e.db, started: make(chan struct{}, 4), release: make(chan struct{})}
	f := e.facade(db)
	first := make(chan error, 1)
	go func() { _, err := f.voteState(ctx, testShow); first <- err }()
	<-db.started
	// While the read is held: a second caller waits on the same refresh...
	second := make(chan *voteState, 1)
	go func() { s, _ := f.voteState(ctx, testShow); second <- s }()
	waiters := func() int {
		f.votes.mu.Lock()
		defer f.votes.mu.Unlock()
		return f.votes.shows[testShow].inflight.waiting
	}
	for waiters() < 1 {
		time.Sleep(time.Millisecond)
	}
	// ...a caller that gives up returns at once...
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	gaveUp := make(chan error, 1)
	go func() { _, err := f.voteState(cancelled, testShow); gaveUp <- err }()
	select {
	case err := <-gaveUp:
		wantErr(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		close(db.release)
		t.Fatal("a cancelled caller did not give up")
	}
	// ...and another show is not held behind it.
	other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "other"}
	otherDone := make(chan error, 1)
	go func() { _, err := f.voteState(ctx, other); otherDone <- err }()
	<-db.started // the other show's read started while the first is held
	close(db.release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if s := <-second; s == nil || s != f.votes.shows[testShow].state {
		t.Fatal("the waiting caller did not get the shared refresh")
	}
	wantErr(t, <-otherDone, ErrShowNotFound)
	if len(db.started) != 0 {
		t.Fatal("the waiting caller read again")
	}
}

// A vote waiting on another caller's refresh gives up when its own context
// is cancelled, without waiting for the refresh.
func TestVote_WaitingVoteIsCancelled(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	db := &blockingDB{TransactionCoordinator: e.db, started: make(chan struct{}, 2), release: make(chan struct{})}
	defer close(db.release)
	f := e.facade(db)
	go func() { _, _ = f.voteState(ctx, testShow) }()
	<-db.started
	waitCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := f.Vote(waitCtx, viewer2, VoteRequest{Show: testShow, QuestionID: q})
		done <- err
	}()
	for {
		f.votes.mu.Lock()
		n := f.votes.shows[testShow].inflight.waiting
		f.votes.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		wantErr(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled vote kept waiting on the refresh")
	}
}

func TestVoteState_FailedReadAnswersTryAgain(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	db := &blockingDB{TransactionCoordinator: e.db, started: make(chan struct{}, 1), release: make(chan struct{}), err: errFault}
	close(db.release)
	f := e.facade(db)
	_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
	wantErr(t, err, ErrTryAgain)
	wantErr(t, err, errFault)
	if f.votes.shows[testShow].state != nil {
		t.Fatal("a failed read was kept")
	}
}

func TestVoteStateCache_Bounded(t *testing.T) {
	c := newVoteStateCache()
	c.max = 2
	t0 := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	show := func(h string) dal4askstage.ShowRef { return dal4askstage.ShowRef{SpaceID: "space1", HappeningID: h} }
	c.entry(show("a"), t0).usedAt = t0
	c.entry(show("b"), t0).usedAt = t0.Add(time.Minute)
	// Full: the least recently used goes.
	c.entry(show("c"), t0.Add(2*time.Minute)).usedAt = t0.Add(2 * time.Minute)
	if _, kept := c.shows[show("a")]; kept || len(c.shows) != 2 {
		t.Fatalf("LRU not dropped: %v", c.shows)
	}
	// Idle for 10 minutes: dropped, whatever the order.
	c.entry(show("d"), t0.Add(12*time.Minute))
	if _, kept := c.shows[show("b")]; kept {
		t.Fatal("an idle entry was kept")
	}
	if c.entry(show("d"), t0) != c.shows[show("d")] {
		t.Fatal("an existing entry was replaced")
	}
	// An entry being refreshed is never dropped, and no room is made past max.
	c = newVoteStateCache()
	c.max = 1
	c.entry(show("a"), t0).inflight = &voteRefresh{}
	if e := c.entry(show("b"), t0.Add(time.Hour)); e != nil {
		t.Fatal("a show was admitted while refreshes hold every place")
	}
	if _, kept := c.shows[show("a")]; !kept || len(c.shows) != 1 {
		t.Fatalf("cache = %v, want only the refreshing show", c.shows)
	}
}

// With max 1: while show A's refresh is held, a vote for show B answers
// "try again" and the cache holds one show; after A's refresh B is admitted
// in A's place, still one show.
func TestVoteStateCache_CapacityDuringConcurrentRefreshes(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	db := &blockingDB{TransactionCoordinator: e.db, started: make(chan struct{}, 4), release: make(chan struct{})}
	f := e.facade(db)
	f.votes.max = 1
	size := func() int {
		f.votes.mu.Lock()
		defer f.votes.mu.Unlock()
		return len(f.votes.shows)
	}
	held := make(chan error, 1)
	go func() { _, err := f.voteState(ctx, testShow); held <- err }()
	<-db.started
	other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "other"}
	for range 3 {
		_, err := f.Vote(ctx, viewer2, VoteRequest{Show: other, QuestionID: q})
		wantErr(t, err, ErrTryAgain)
		if n := size(); n != 1 {
			t.Fatalf("cache holds %d shows during A's refresh, max 1", n)
		}
	}
	close(db.release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	if n := size(); n != 1 {
		t.Fatalf("cache holds %d shows after A's refresh, max 1", n)
	}
	_, err := f.voteState(ctx, other)
	wantErr(t, err, ErrShowNotFound) // admitted and read: the show does not exist
	if _, kept := f.votes.shows[testShow]; kept || size() != 1 {
		t.Fatalf("after B: cache = %v, want B only", f.votes.shows)
	}
}

func TestVote_EveryStorageFault(t *testing.T) {
	var q string
	setup := func(e *env) { e.createShow(); q = e.approvedQuestions(1)[0] }
	everyFault(t, setup, func(e *env, f *Facade) error {
		_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
		return err
	})
	// A person who exists, and tallies that exist.
	withTallies := func(e *env) {
		setup(e)
		e.submitAs(viewer2, "own", "Own?")
		for n := range 10 {
			e.setRecord(dal4askstage.NewVoteCountKey(testShow, n), &dbo4askstage.VoteCountDbo{Counts: map[string]int{q: 1}, Total: 1})
		}
	}
	everyFault(t, withTallies, func(e *env, f *Facade) error {
		_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
		return err
	})
	setupPaged := func(e *env) { e.createShow(); q = e.approvedQuestions(100)[0] }
	everyFault(t, setupPaged, func(e *env, f *Facade) error {
		_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
		return err
	})
}
