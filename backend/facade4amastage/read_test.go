package facade4amastage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

func TestLive_CountsHeaderAndStampFields(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	ids := e.approvedQuestions(2)
	for _, c := range []Caller{viewer1, viewer2} {
		for _, q := range ids {
			if _, err := e.vote(c, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1])); err != nil {
		t.Fatal(err)
	}
	start := e.clock.now().Add(30 * time.Minute)
	f := newFacade(e.db, Options{Now: e.clock.now, Happenings: fakeHappenings{brief: &calendariusmodels.HappeningBrief{Title: "The calendar entry's title", Start: start}}})
	live, err := f.Live(ctx, testShow)
	if err != nil {
		t.Fatal(err)
	}
	o := e.open()
	if live.V != o.V || live.RemovedAt != o.RemovedAt || live.State != "scheduled" || live.Submissions != "open" ||
		live.Mode != "listen" || live.StampID != show.StampID || live.Header.Code != show.Code ||
		live.Header.Title != "Studio Q&A" || !live.Header.Start.Equal(start) || live.PollSeconds != 60 || !live.AsOf.Equal(e.clock.now()) {
		t.Fatalf("live = %+v", live)
	}
	if len(live.Counts) != 1 || live.Counts[ids[0]] != 2 {
		t.Fatalf("counts = %v, want only the visible question with 2", live.Counts)
	}
	raw, _ := json.Marshal(live)
	if strings.Contains(string(raw), "Question 0?") {
		t.Fatalf("live carries question text: %s", raw)
	}

	unknown := newFacade(e.db, Options{Now: e.clock.now, Happenings: fakeHappenings{}})
	if live, err := unknown.Live(ctx, testShow); err != nil || live.Header.Title != "Studio Q&A" || !live.Header.Start.IsZero() || live.Header.Code != show.Code {
		t.Fatalf("live without a happening = %+v, %v", live, err)
	}
	failing := newFacade(e.db, Options{Now: e.clock.now, Happenings: fakeHappenings{err: errFault}})
	_, err = failing.Live(ctx, testShow)
	wantErr(t, err, errFault)
	_, err = e.f.Live(ctx, dal4amastage.ShowRef{SpaceID: "space1", ShowID: "none"})
	wantErr(t, err, ErrShowNotFound)
	_, err = e.f.Live(ctx, dal4amastage.ShowRef{})
	wantErr(t, err, ErrBadRequest)
}

// Rule S5 names open as the source of every answer's labels. Every step
// writes the stamp's v and removedAt with open's, so in any state the steps
// can reach the two agree and no schedule tells them apart; this test makes
// them differ by hand to pin the source the sheet names.
func TestLive_LabelsComeFromOpenNotTheStamp(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	e.approvedQuestions(2)
	b := e.stamp()
	b.V, b.RemovedAt = 99, 98
	e.setRecord(dal4amastage.NewStampKey(e.open().StampID), b)
	live, err := e.f.Live(context.Background(), testShow)
	if err != nil {
		t.Fatal(err)
	}
	if live.V != 2 || live.RemovedAt != 0 {
		t.Fatalf("live labels = %+v, want open's 2 and 0", live.Labels)
	}
	if live.Current != "" {
		t.Fatalf("current = %q", live.Current)
	}
}

func TestPollSeconds(t *testing.T) {
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		state    string
		counters int
		start    time.Time
		want     int
	}{
		{"scheduled", 10, time.Time{}, 300},
		{"scheduled", 10, now.Add(2 * time.Hour), 300},
		{"scheduled", 10, now.Add(time.Hour), 60},
		{"live", 10, now, 5},
		{"ending", 200, now, 10},
		{"ended", 10, now, 0},
		{"cancelled", 10, now, 0},
	} {
		if got := pollSeconds(tc.state, tc.counters, tc.start, now); got != tc.want {
			t.Errorf("pollSeconds(%s, %d, %v) = %d, want %d", tc.state, tc.counters, tc.start, got, tc.want)
		}
	}
}

func TestList_VersionProtocol(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(3)
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1])); err != nil {
		t.Fatal(err)
	}
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	// v: 3 approvals, a hide (removedAt 4), a present.
	ahead, err := e.f.List(ctx, testShow, 6)
	if err != nil || !ahead.NotYet || ahead.V != 5 || ahead.RemovedAt != 4 || ahead.Entries != nil {
		t.Fatalf("list/6 = %+v, %v; want not yet, labelled 5 and 4", ahead, err)
	}
	list, err := e.f.List(ctx, testShow, 3) // older version asked: answers the newest read
	if err != nil || list.NotYet || list.V != 5 || list.RemovedAt != 4 || list.Current != ids[0] {
		t.Fatalf("list/3 = %+v, %v", list, err)
	}
	if len(list.Entries) != 2 || list.Entries[0].ID != ids[0] || list.Entries[1].ID != ids[2] {
		t.Fatalf("entries = %+v, want the two not hidden", list.Entries)
	}
	if list.StatusOf[ids[1]] != "h" || list.StatusOf[ids[0]] != "p" {
		t.Fatalf("statusOf = %v", list.StatusOf)
	}
	_, err = e.f.List(ctx, dal4amastage.ShowRef{SpaceID: "space1", ShowID: "none"}, 0)
	wantErr(t, err, ErrShowNotFound)
	_, err = e.f.List(ctx, dal4amastage.ShowRef{}, 0)
	wantErr(t, err, ErrBadRequest)
}

func TestPage_VersionProtocol(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(101)
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[3])); err != nil {
		t.Fatal(err)
	}
	// v 102 = removedAt; page 0 changed at 102.
	page, err := e.f.Page(ctx, testShow, 0, 102)
	if err != nil || page.NotYet || page.NotFound || page.V != 102 || page.RemovedAt != 102 || page.ChangedAt != 102 || len(page.Entries) != 99 {
		t.Fatalf("page/0/102 = v %d removedAt %d changedAt %d entries %d, %v", page.V, page.RemovedAt, page.ChangedAt, len(page.Entries), err)
	}
	for _, entry := range page.Entries {
		if entry.ID == ids[3] {
			t.Fatal("the hidden entry is listed")
		}
	}
	for _, tc := range []struct {
		k, v             int
		notYet, notFound bool
	}{
		{0, 103, true, false},
		{1, 102, false, true}, // page 1 is open, not closed
		{-1, 0, false, true},
	} {
		a, err := e.f.Page(ctx, testShow, tc.k, tc.v)
		if err != nil || a.NotYet != tc.notYet || a.NotFound != tc.notFound || a.V != 102 || a.RemovedAt != 102 || a.Entries != nil {
			t.Fatalf("page/%d/%d = %+v, %v", tc.k, tc.v, a, err)
		}
	}
	_, err = e.f.Page(ctx, dal4amastage.ShowRef{SpaceID: "space1", ShowID: "none"}, 0, 0)
	wantErr(t, err, ErrShowNotFound)
	_, err = e.f.Page(ctx, dal4amastage.ShowRef{}, 0, 0)
	wantErr(t, err, ErrBadRequest)
}

func TestReads_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	voted := func(e *env) {
		e.createShow()
		q := e.approvedQuestions(100)[0]
		if _, err := e.vote(viewer1, q); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, voted, func(e *env, f *Facade) error { _, err := f.Live(ctx, testShow); return err })
	everyFault(t, voted, func(e *env, f *Facade) error { _, err := f.List(ctx, testShow, 0); return err })
	everyFault(t, voted, func(e *env, f *Facade) error { _, err := f.Page(ctx, testShow, 0, 0); return err })
}
