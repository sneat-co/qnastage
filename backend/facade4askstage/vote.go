package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

const (
	// voteStateMaxAge is how old the instance's copy of a show's state may be
	// when a vote is checked against it, counted from the moment it was read
	// (T2).
	voteStateMaxAge = 5 * time.Second
	// voteTxTimeout is the time the vote transaction is given (T2).
	voteTxTimeout = 10 * time.Second
	// voteStateIdle drops a show's copy not used for this long.
	voteStateIdle = 10 * time.Minute
	// voteStateMaxShows bounds the shows one instance keeps a copy of.
	voteStateMaxShows = 1000
)

// voteState is the instance's copy of one show's state for votes: C, S, the
// statuses and newest entries of O, and the question IDs of the closed pages
// (T2). It keeps no question text.
type voteState struct {
	readAt   time.Time
	ended    bool
	counters int
	statusOf map[string]string
	newest   map[string]bool // newest entries by ID: true when not hidden
	pages    map[int]closedPage
}

type closedPage struct {
	changedAt int
	ids       map[string]bool
}

// votable reports whether the copy shows q approved or presenting, not
// hidden, and the show not ended.
func (s *voteState) votable(q string) bool {
	if s.ended {
		return false
	}
	if status, ok := s.statusOf[q]; ok {
		return status == dbo4askstage.StatusOfPresenting
	}
	if visible, ok := s.newest[q]; ok {
		return visible
	}
	for _, p := range s.pages {
		if p.ids[q] {
			return true
		}
	}
	return false
}

// voteStateCache keeps one copy per show. Its mutex guards the map only and
// is never held across a database read: one caller refreshes a show while
// the others wait on that refresh's channel.
type voteStateCache struct {
	mu    sync.Mutex
	shows map[dal4askstage.ShowRef]*voteEntry
	max   int
}

type voteEntry struct {
	state    *voteState
	usedAt   time.Time
	inflight *voteRefresh
}

type voteRefresh struct {
	done    chan struct{}
	waiting int // callers waiting on it, counted under the cache's mutex
	state   *voteState
	err     error
}

func newVoteStateCache() *voteStateCache {
	return &voteStateCache{shows: map[dal4askstage.ShowRef]*voteEntry{}, max: voteStateMaxShows}
}

// entry returns the show's entry, making room for a new one by dropping
// entries idle for 10 minutes, then the least recently used. An entry being
// refreshed is never dropped; when refreshes hold every place, entry answers
// nil and the vote answers "try again", so the cache never holds more than
// max shows. Call with mu held.
func (c *voteStateCache) entry(show dal4askstage.ShowRef, now time.Time) *voteEntry {
	if e, ok := c.shows[show]; ok {
		return e
	}
	if len(c.shows) >= c.max {
		var lru dal4askstage.ShowRef
		var lruAt time.Time
		found := false
		for ref, e := range c.shows {
			if e.inflight != nil {
				continue
			}
			if now.Sub(e.usedAt) >= voteStateIdle {
				delete(c.shows, ref)
				continue
			}
			if !found || e.usedAt.Before(lruAt) {
				lru, lruAt, found = ref, e.usedAt, true
			}
		}
		if len(c.shows) >= c.max && found {
			delete(c.shows, lru)
		}
		if len(c.shows) >= c.max {
			return nil
		}
	}
	e := new(voteEntry)
	c.shows[show] = e
	return e
}

// forget drops the show's copy, so the next vote on this instance reads the
// show again (a cancel on this instance). A refresh already running keeps its
// own answer for the votes waiting on it.
func (c *voteStateCache) forget(show dal4askstage.ShowRef) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.shows, show)
}

// voteState returns the show's copy, reading C, S and O again (one
// read-only transaction, shared by every vote waiting on it) when the kept
// copy is more than 5 s old, and a closed page only when its pageChangedAt
// changed.
func (f *Facade) voteState(ctx context.Context, show dal4askstage.ShowRef) (*voteState, error) {
	c := f.votes
	c.mu.Lock()
	now := f.clock()
	e := c.entry(show, now)
	if e == nil {
		c.mu.Unlock()
		return nil, fmt.Errorf("%w: this instance is refreshing as many shows as it keeps", ErrTryAgain)
	}
	e.usedAt = now
	if e.state != nil && now.Sub(e.state.readAt) <= voteStateMaxAge {
		s := e.state
		c.mu.Unlock()
		return s, nil
	}
	if r := e.inflight; r != nil {
		r.waiting++
		c.mu.Unlock()
		select {
		case <-r.done:
			return r.state, r.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	r := &voteRefresh{done: make(chan struct{})}
	e.inflight = r
	old := e.state
	c.mu.Unlock()

	r.state, r.err = f.readVoteState(ctx, show, old)

	c.mu.Lock()
	e.inflight = nil
	if r.err == nil {
		e.state = r.state
	}
	c.mu.Unlock()
	close(r.done)
	return r.state, r.err
}

func (f *Facade) readVoteState(ctx context.Context, show dal4askstage.ShowRef, old *voteState) (*voteState, error) {
	fresh := &voteState{readAt: f.clock(), pages: map[int]closedPage{}}
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		controls, s, o := new(dbo4askstage.ControlsDbo), new(dbo4askstage.ShowDbo), new(dbo4askstage.OpenDbo)
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewControlsKey(show), controls), ErrShowNotFound); err != nil {
			return err
		}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), o), ErrShowNotFound); err != nil {
			return err
		}
		fresh.ended = controls.Ended() || controls.Voting != dbo4askstage.VotingOpen ||
			s.State == dbo4askstage.ShowStateEnded || s.State == dbo4askstage.ShowStateCancelled
		fresh.counters = s.Settings.Counters
		fresh.statusOf = o.StatusOf
		fresh.newest = make(map[string]bool, len(o.Entries))
		for _, e := range o.Entries {
			fresh.newest[e.ID] = !e.Hidden
		}
		for k := range o.Page {
			changedAt := o.PageChangedAt[strconv.Itoa(k)]
			if old != nil {
				if kept, ok := old.pages[k]; ok && kept.changedAt == changedAt {
					fresh.pages[k] = kept
					continue
				}
			}
			page := new(dbo4askstage.PageDbo)
			if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewPageKey(show, k), page)); err != nil {
				return err
			}
			ids := make(map[string]bool, len(page.Entries))
			for _, e := range page.Entries {
				if !e.Hidden {
					ids[e.ID] = true
				}
			}
			fresh.pages[k] = closedPage{changedAt: changedAt, ids: ids}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrShowNotFound) {
			return nil, err
		}
		return nil, errors.Join(ErrTryAgain, err) // T2: a failed read answers "try again"
	}
	return fresh, nil
}

// VoteRequest asks T2 to add the caller's one vote to a question.
type VoteRequest struct {
	Show       dal4askstage.ShowRef
	QuestionID string
}

// VoteResult is the caller's state after the vote.
type VoteResult struct {
	// AlreadyVoted is true when the person had voted on the question before;
	// nothing was written.
	AlreadyVoted bool
	Votes        map[string]bool
}

// Vote is T2. The person's record and one random tally change together, so
// a vote counts once and nobody votes twice. There is no taking a vote back
// (A2). Votes do not bump: counts are outside the version (Appendix T).
//
// The copy of the show's state is checked to be at most 5 s old after it is
// obtained, and the transaction is given 10 s. Cost deviation, accepted by
// the coordinator: 2 reads, not the sheet's 1, because the tally is read
// before it is written (T0 does not create the tallies and the in-memory
// database has no increment).
func (f *Facade) Vote(ctx context.Context, caller Caller, req VoteRequest) (*VoteResult, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := validateShow(req.Show); err != nil {
		return nil, err
	}
	if req.QuestionID == "" {
		return nil, fmt.Errorf("%w: questionID is required", ErrBadRequest)
	}
	state, err := f.voteState(ctx, req.Show)
	if err != nil {
		return nil, err
	}
	if f.clock().Sub(state.readAt) > voteStateMaxAge {
		return nil, ErrTryAgain // the copy aged past 5 s while this vote waited
	}
	if !state.votable(req.QuestionID) {
		return nil, ErrNotVotable
	}
	ctx, cancel := context.WithTimeout(ctx, voteTxTimeout)
	defer cancel()
	result := new(VoteResult)
	var adm admission // the limit admits this call once, not each attempt
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		person, pRec, found, err := getPerson(ctx, tx, req.Show, caller.UserID, f.clock())
		if err != nil {
			return err
		}
		result.Votes = person.Votes
		if person.Votes[req.QuestionID] {
			result.AlreadyVoted = true
			return nil
		}
		if err := f.admit(&adm, caller.UserID, actionToken(req.Show, "vote", req.QuestionID)); err != nil {
			return err
		}
		n, err := f.randomInt(state.counters)
		if err != nil {
			return err
		}
		tally := new(dbo4askstage.VoteCountDbo)
		tRec := record.NewRecordWithData(dal4askstage.NewVoteCountKey(req.Show, n), tally)
		tallyFound, err := get(ctx, tx, tRec)
		if err != nil {
			return err
		}
		person.Votes[req.QuestionID] = true
		if found {
			err = write(ctx, tx, pRec.Key(), set(true, dbo4askstage.FieldVotes, req.QuestionID))
		} else {
			err = tx.Set(ctx, pRec)
		}
		if err != nil {
			return err
		}
		if !tallyFound {
			tally.Counts, tally.Total = map[string]int{req.QuestionID: 1}, 1
			return tx.Set(ctx, tRec)
		}
		return write(ctx, tx, tRec.Key(),
			set(tally.Counts[req.QuestionID]+1, dbo4askstage.FieldCounts, req.QuestionID),
			set(tally.Total+1, dbo4askstage.FieldTotal))
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
