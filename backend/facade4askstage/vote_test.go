package facade4askstage

import (
	"context"
	"testing"
	"time"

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
	if st := e.f.votes.shows[testShow]; st.pages[0].changedAt != e.open().PageChangedAt["0"] {
		t.Fatalf("page 0 not re-read: kept changedAt %d", st.pages[0].changedAt)
	}
}

func TestVote_Refusals(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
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
	_, err = e.f.Vote(ctx, viewer1, VoteRequest{Show: testShow, QuestionID: q})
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

func TestVote_EveryStorageFault(t *testing.T) {
	var q string
	setup := func(e *env) { e.createShow(); q = e.approvedQuestions(1)[0] }
	everyFault(t, setup, func(e *env, f *Facade) error {
		_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
		return err
	})
	setupPaged := func(e *env) { e.createShow(); q = e.approvedQuestions(100)[0] }
	everyFault(t, setupPaged, func(e *env, f *Facade) error {
		_, err := f.Vote(context.Background(), viewer2, VoteRequest{Show: testShow, QuestionID: q})
		return err
	})
}
