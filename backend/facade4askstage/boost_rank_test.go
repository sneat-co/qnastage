package facade4askstage

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

func TestPublicCreditRankUsesOnlyVisibleOriginals(t *testing.T) {
	e := datingEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	_, err := e.vote(viewer2, ids[0])
	wantErr(t, err, nil)
	e.f.boostRankShows = []dal4askstage.ShowRef{testShow}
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
	e.f.boostRankShows = []dal4askstage.ShowRef{testShow}
	open := e.open()
	original := *open
	testOpen := func(o dbo4askstage.OpenDbo) *BoostRanking {
		e.setRecord(dal4askstage.NewOpenKey(testShow), &o)
		return live()
	}
	open.Page = 1
	if testOpen(*open).Available {
		t.Fatal("absent earlier page")
	}
	e.setRecord(dal4askstage.NewPageKey(testShow, 0), &dbo4askstage.PageDbo{Entries: []dbo4askstage.Entry{{ID: ids[1], Hidden: true}}})
	sums = []int64{9, 0}
	if !live().Available {
		t.Fatal("hidden earlier page")
	}
	open.Page = 33
	if testOpen(*open).Available {
		t.Fatal("unsupported earlier page count")
	}
	open.Page = 0
	for len(open.Entries) < 33 {
		open.Entries = append(open.Entries, original.Entries[0])
	}
	if testOpen(*open).Available {
		t.Fatal("partial eligible cohort")
	}
}
