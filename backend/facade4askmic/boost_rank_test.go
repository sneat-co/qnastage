package facade4askmic

import (
	"context"
	"strconv"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askmic/backend/dal4askmic"
	"github.com/sneat-co/askmic/backend/dbo4askmic"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

func TestPublicCreditRankUsesOnlyVisibleOriginals(t *testing.T) {
	e := datingEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	_, err := e.vote(viewer2, ids[0])
	wantErr(t, err, nil)
	e.f.boostRankShows = []dal4askmic.ShowRef{testShow}
	var sums = []int64{9, 16}
	var fail error
	e.f.boostRanking = func(_ context.Context, tx dal.ReadTransaction, q []p.CreditTarget) ([]int64, error) {
		if tx == nil || len(q) != 2 || q[0] != creditTarget(testShow, ids[0]) || q[1] != creditTarget(testShow, ids[1]) {
			t.Fatalf("unexpected ranking scope %+v", q)
		}
		return sums, fail
	}
	live := func() *BoostRanking {
		r, err := e.f.Live(t.Context(), testShow)
		wantErr(t, err, nil)
		return r.BoostRanking
	}
	result := live()
	if result == nil || !result.Available || result.Scores[ids[0]] != 4 || result.Scores[ids[1]] != 4 {
		t.Fatal(result)
	}
	sums = []int64{9, 0}
	if live().Scores[ids[1]] != 0 {
		t.Fatal("released boost survived refresh")
	}
	fail = errFault
	if r := live(); r.Available || r.Scores != nil {
		t.Fatal(r)
	}
	fail = nil
	sums = []int64{-1, 0}
	if r := live(); r.Available || r.Scores != nil {
		t.Fatal(r)
	}
	e.f.boostRankShows = nil
	if live() != nil {
		t.Fatal("foreign unenrolled ranking")
	}
	e.f.boostRankShows = []dal4askmic.ShowRef{testShow}
	open := e.open()
	original := *open
	testOpen := func(o dbo4askmic.OpenDbo) *BoostRanking {
		e.setRecord(dal4askmic.NewOpenKey(testShow), &o)
		return live()
	}
	open.Page = 1
	if testOpen(*open).Available {
		t.Fatal("absent earlier page")
	}
	e.setRecord(dal4askmic.NewPageKey(testShow, 0), &dbo4askmic.PageDbo{Entries: []dbo4askmic.Entry{{ID: ids[1], Hidden: true}}})
	sums = []int64{9, 0}
	if !live().Available {
		t.Fatal("hidden earlier page")
	}
	open.Page = -1
	if testOpen(*open).Available {
		t.Fatal("invalid page number")
	}
	// Old public pages and the newest page share one voting and funding snapshot.
	entries := make([]dbo4askmic.Entry, 0, 70)
	for n := 0; n < 70; n++ {
		entries = append(entries, dbo4askmic.Entry{ID: questionID("viewer", strconv.Itoa(n)), N: n + 1, Text: "Another question?"})
	}
	open = &original
	open.Page = 34
	for k := 0; k < open.Page; k++ {
		e.setRecord(dal4askmic.NewPageKey(testShow, k), &dbo4askmic.PageDbo{Entries: entries[k : k+1]})
	}
	open.Entries = entries[34:]
	var readTx dal.ReadTransaction
	calls := 0
	e.f.boostRanking = func(_ context.Context, tx dal.ReadTransaction, batch []p.CreditTarget) ([]int64, error) {
		if len(batch) > 32 {
			t.Fatal("unbounded read")
		}
		if readTx == nil {
			readTx = tx
		} else if readTx != tx {
			t.Fatal("inconsistent ranking snapshot")
		}
		calls++
		n := make([]int64, len(batch))
		for i, b := range batch {
			if b.SubjectID == entries[69].ID {
				n[i] = 81
			}
		}
		return n, nil
	}
	result = testOpen(*open)
	if !result.Available || len(result.Scores) != 70 || result.Scores[entries[69].ID] != 9 || calls != 3 {
		t.Fatal(result, calls)
	}
	calls = 0
	e.f.boostRanking = func(_ context.Context, tx dal.ReadTransaction, batch []p.CreditTarget) ([]int64, error) {
		calls++
		if calls == 3 {
			return nil, errFault
		}
		return make([]int64, len(batch)), nil
	}
	if r := live(); r.Available || r.Scores != nil {
		t.Fatal("partial cohort exposed", r)
	}
}
