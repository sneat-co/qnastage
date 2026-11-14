package facade4askstage

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// voteStateMaxAge is how old the instance's copy of a show's state may be
// when a vote is checked against it (T2, decision 3 "late votes").
const voteStateMaxAge = 5 * time.Second

// voteState is the instance's copy of one show's state for votes: C, S, O
// and the question IDs of the closed pages (T2).
type voteState struct {
	readAt   time.Time
	controls dbo4askstage.ControlsDbo
	show     dbo4askstage.ShowDbo
	open     dbo4askstage.OpenDbo
	pages    map[int]closedPage
}

type closedPage struct {
	changedAt int
	ids       map[string]bool
}

// votable reports whether the copy shows q approved or presenting, not
// hidden, and the show not ended.
func (s *voteState) votable(q string) bool {
	if s.controls.Ended() || s.controls.Voting != dbo4askstage.VotingOpen ||
		s.show.State == dbo4askstage.ShowStateEnded || s.show.State == dbo4askstage.ShowStateCancelled {
		return false
	}
	if status, ok := s.open.StatusOf[q]; ok {
		return status == dbo4askstage.StatusOfPresenting
	}
	for _, e := range s.open.Entries {
		if e.ID == q {
			return !e.Hidden
		}
	}
	for _, p := range s.pages {
		if p.ids[q] {
			return true
		}
	}
	return false
}

type voteStateCache struct {
	mu    sync.Mutex
	shows map[dal4askstage.ShowRef]*voteState
}

func newVoteStateCache() *voteStateCache {
	return &voteStateCache{shows: map[dal4askstage.ShowRef]*voteState{}}
}

// voteState returns a copy of the show's state at most 5 s old, reading C, S
// and O again when it is older (one read-only transaction, shared by every
// vote waiting on it), and a closed page only when its pageChangedAt changed.
func (f *Facade) voteState(ctx context.Context, show dal4askstage.ShowRef) (*voteState, error) {
	f.votes.mu.Lock()
	defer f.votes.mu.Unlock()
	now := f.clock()
	old := f.votes.shows[show]
	if old != nil && now.Sub(old.readAt) <= voteStateMaxAge {
		return old, nil
	}
	fresh := &voteState{readAt: now, pages: map[int]closedPage{}}
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewControlsKey(show), &fresh.controls), ErrShowNotFound); err != nil {
			return err
		}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), &fresh.show), ErrShowNotFound); err != nil {
			return err
		}
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewOpenKey(show), &fresh.open), ErrShowNotFound); err != nil {
			return err
		}
		for k := range fresh.open.Page {
			changedAt := fresh.open.PageChangedAt[strconv.Itoa(k)]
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
		return nil, err
	}
	f.votes.shows[show] = fresh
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
// Deviation from the sheet's "1 read, 2 writes": the tally is read before it
// is written, because T0 does not create the tallies and the in-memory
// database cannot apply an increment without a read (see the PR).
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
	if !state.votable(req.QuestionID) {
		return nil, ErrNotVotable
	}
	if err := f.limiter.allow(caller.UserID, f.clock()); err != nil {
		return nil, err
	}
	result := new(VoteResult)
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		person, pRec, err := getPerson(ctx, tx, req.Show, caller.UserID, f.clock())
		if err != nil {
			return err
		}
		result.Votes = person.Votes
		if person.Votes[req.QuestionID] {
			result.AlreadyVoted = true
			return nil
		}
		n, err := f.randomInt(state.show.Settings.Counters)
		if err != nil {
			return err
		}
		tally := new(dbo4askstage.VoteCountDbo)
		tRec := record.NewRecordWithData(dal4askstage.NewVoteCountKey(req.Show, n), tally)
		if _, err := get(ctx, tx, tRec); err != nil {
			return err
		}
		if tally.Counts == nil {
			tally.Counts = map[string]int{}
		}
		tally.Counts[req.QuestionID]++
		tally.Total++
		person.Votes[req.QuestionID] = true
		return setAll(ctx, tx, pRec, tRec)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
