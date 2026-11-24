package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// The review of slice 8 (agy-as22): one red test per finding, and the
// coordinator's ruling on staff steps after a cancel.

// approvedQ submits and approves a question of testShow as the organiser.
func (e *env) approvedQ(rid, text string) string {
	e.t.Helper()
	q := e.submitQ(viewer1, rid, text)
	e.clock.tick()
	if _, err := e.f.ApproveQuestion(context.Background(), organiser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		e.t.Fatal(err)
	}
	return q
}

// Finding 1: a question presented before the show went live is no longer
// on air once the show is cancelled: the list and the note clear current,
// as the count does after End, so no answer reports it.
func TestCancelShow_ClearsTheQuestionOnAir(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	q := e.approvedQ("rq-onair-1", "On air?")
	e.clock.tick()
	if _, err := e.f.PresentQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if e.stamp().Current == nil || e.open().Current == nil {
		t.Fatal("the question is not on air before the cancel")
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	if e.open().Current != nil || e.stamp().Current != nil {
		t.Fatalf("still on air: open %v, stamp %v", e.open().Current, e.stamp().Current)
	}
	live, err := e.f.LiveByCode(ctx, published.Code)
	if err != nil || live.Current != "" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	list, err := e.f.ListByCode(ctx, published.Code, 0)
	if err != nil || list.Current != "" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

// Finding 2 (and the Claude review's F1): only a free show is this route's.
// A charge, a refund (even without a charge) or a level other than text is
// refused in any state, cancelled included, and nothing is written. None of
// these can arise today (no paid flow is built); the tests pin the order.
func TestCancelShow_OnlyAFreeShowInAnyState(t *testing.T) {
	charge := update.ByFieldName("charge", map[string]any{"id": "dc_1", "state": "paid"})
	refund := update.ByFieldName("refund", map[string]any{"reason": "host_cancelled", "state": "requested", "at": time.Now()})
	video := update.ByFieldName("level", map[string]any{"kind": "video", "priceMinor": 500, "currency": "EUR"})
	for name, change := range map[string]update.Update{"charge": charge, "refund without a charge": refund, "video level": video} {
		for _, state := range []string{"scheduled", "cancelled"} {
			e := datingEnv(t)
			e.publishedShow()
			e.showUpdate(update.ByFieldName("state", state), change)
			before := e.state()
			_, err := e.cancelShow()
			if !errors.Is(err, ErrInvalidState) || e.state() != before {
				t.Fatalf("%s, %s: %v, or it wrote", name, state, err)
			}
		}
	}
}

// Finding 3: the cancelling instance forgets its copy of the show's state for
// votes, so a vote right after the cancel on that instance is refused and
// writes nothing (other instances keep T2's 5 s window).
func TestCancelShow_ThisInstanceRefusesVotesAtOnce(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	q := e.approvedQ("rq-vote-1", "Vote?")
	e.clock.tick()
	if _, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	e.users = append(e.users, "u_v3")
	before := e.state()
	e.clock.tick() // well within the 5 s of the copy the first vote read
	_, err := e.f.Vote(ctx, Caller{UserID: "u_v3"}, VoteRequest{Show: testShow, QuestionID: q})
	wantErr(t, err, ErrNotVotable)
	if e.state() != before {
		t.Fatal("a vote after the cancel wrote")
	}
}

// Finding 4: live for a cancelled show reads the show and its note only (2
// reads: Appendix P "from S alone", plus the note, which carries v and
// removedAt as every bump writes them with the list, rule S5).
func TestCancelShow_LiveReadsTheShowAndTheNoteOnly(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	q := e.approvedQ("rq-labels-1", "Labels?")
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, QuestionRequest{Show: testShow, QuestionID: q}); err != nil {
		t.Fatal(err) // a removal: removedAt is set, so the labels are not zero
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	counted := &faultyDB{inner: e.db}
	live, err := newFacade(counted, Options{Now: e.clock.now}).Live(ctx, testShow)
	o := e.open()
	if err != nil || counted.ops != 2 || live.V != o.V || live.RemovedAt != o.RemovedAt || live.V != 3 || o.RemovedAt == 0 || live.Header.Code != published.Code {
		t.Fatalf("live = %+v, %v; %d reads; open v %d removedAt %d", live, err, counted.ops, o.V, o.RemovedAt)
	}
}

// The coordinator's ruling (2026-11-15): staff steps on a cancelled show are
// refused with ErrInvalidState and write nothing: approve, reject, present,
// finish and set_submissions (End refuses a cancelled show already). An
// already-decided question still answers as it is (nothing written). Hide is
// left out: the owner's T4b, "a moderator can hide anything at any time"
// (2026-11-15), which already keeps hide working after End.
func TestCancelShow_StaffStepsAreRefused(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	pending := e.submitQ(viewer2, "rq-staff-1", "Waiting?")
	approved := e.approvedQ("rq-staff-2", "Approved?")
	onAir := e.approvedQ("rq-staff-3", "On air?")
	e.clock.tick()
	if _, err := e.f.PresentQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: onAir}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	rev := e.controls().Rev
	for name, step := range map[string]func() error{
		"approve": func() error {
			_, err := e.f.ApproveQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: pending})
			return err
		},
		"reject": func() error {
			_, err := e.f.RejectQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: pending})
			return err
		},
		"present": func() error {
			_, err := e.f.PresentQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: approved})
			return err
		},
		"finish": func() error {
			_, err := e.f.FinishQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: onAir})
			return err
		},
		"pause": func() error {
			_, err := e.f.SetSubmissions(ctx, organiser, SetSubmissionsRequest{Show: testShow, Rev: rev, Submissions: "paused"})
			return err
		},
		"close again": func() error {
			_, err := e.f.SetSubmissions(ctx, organiser, SetSubmissionsRequest{Show: testShow, Rev: rev, Submissions: "closed"})
			return err
		},
	} {
		before := e.state()
		e.clock.tick()
		if err := step(); !errors.Is(err, ErrInvalidState) || e.state() != before {
			t.Fatalf("%s on a cancelled show: %v, or it wrote", name, err)
		}
	}
	e.clock.tick()
	if q, err := e.f.HideQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: approved}); err != nil || q.Status != dbo4qnastage.QuestionHidden {
		t.Fatalf("hide on a cancelled show = %+v, %v", q, err)
	}
	if e.readShow().State != "cancelled" || raw(t, e.db, dal4qnastage.NewShowKey(testShow)) == "" {
		t.Fatal("the show changed")
	}
}

// The coordinator's ruling N1: an author may still withdraw their own
// question from a cancelled show (withdraw_question, RemoveOwnQuestion): it
// is not a staff step, so the refusal above leaves it out.
func TestCancelShow_AnAuthorMayStillWithdraw(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	q := e.submitQ(viewer1, "rq-withdraw-1", "Mine?")
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	got, err := e.f.RemoveOwnQuestion(ctx, viewer1, QuestionRequest{Show: testShow, QuestionID: q})
	if err != nil || got.Status != dbo4qnastage.QuestionWithdrawn {
		t.Fatalf("withdraw = %+v, %v", got, err)
	}
	e.cancelledWhole()
}

// The Claude review's F3: the host board of a cancelled show matches live:
// no start, and the calendar is not read (a failing calendar is not asked).
func TestCancelShow_TheHostBoardHasNoStart(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	if board, err := e.f.HostBoardByCode(ctx, organiser, published.Code); err != nil || board.Header.Start.IsZero() {
		t.Fatalf("board before = %+v, %v", board, err)
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	reader := newFacade(e.db, Options{Now: e.clock.now, Roles: defaultRoles(), SpaceRoles: e.spaceRoles, Happenings: fakeHappenings{err: errFault}})
	board, err := reader.HostBoardByCode(ctx, organiser, published.Code)
	if err != nil || !board.Header.Start.IsZero() || board.State != "cancelled" || board.Header.Code != published.Code {
		t.Fatalf("board after = %+v, %v", board, err)
	}
}

// An ended show is refused on C alone, before the show is read for a cancel:
// the read the ruling adds is not paid after End.
func TestCancelShow_AnEndedShowIsRefusedBeforeTheShowRead(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(1)
	e.endShow()
	counted := &faultyDB{inner: e.db}
	e.clock.tick()
	_, err := e.facade(counted).PresentQuestion(context.Background(), hostUser, QuestionRequest{Show: testShow, QuestionID: ids[0]})
	wantErr(t, err, ErrShowEnded)
	if counted.ops != 1 {
		t.Fatalf("%d storage operations, want the controls read only", counted.ops)
	}
}

// The owner's answer of 2026-11-15 ("A": a cancelled show's page shows only
// "Cancelled", the title and the description): with approved questions on a
// closed page and on the list, one on air and one waiting, every public
// answer of the cancelled show holds no question, count or current; the
// cancel's version is a removal, so a page holding the old list drops its
// text at once (P1); the host board has no queue. The records stay.
func TestCancelShow_NoQuestionIsPublicAfterACancel(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	var ids []string
	for i := range const4qnastage.EntriesPerPage + 1 { // page 0 closes, 1 on the list
		ids = append(ids, e.approvedQ(fmt.Sprintf("rq-public-%03d", i), fmt.Sprintf("Question %d?", i)))
	}
	e.submitQ(viewer2, "rq-public-waiting", "Waiting?")
	e.clock.tick()
	if _, err := e.f.PresentQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: ids[len(ids)-1]}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	before := e.open()
	if before.Page != 1 || len(before.Entries) != 1 {
		t.Fatalf("open before = page %d, %d entries", before.Page, len(before.Entries))
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	o := e.open()
	if o.V != before.V+1 || o.RemovedAt != o.V || e.stamp().RemovedAt != o.V || len(o.Entries) != 1 {
		t.Fatalf("open after = v %d removedAt %d (before v %d), stamp removedAt %d", o.V, o.RemovedAt, before.V, e.stamp().RemovedAt)
	}
	live, err := e.f.LiveByCode(ctx, published.Code)
	if err != nil || len(live.Counts) != 0 || live.Current != "" || live.State != "cancelled" || live.Submissions != "closed" ||
		live.Header.Title != "Studio Q&A" || live.Header.Code != published.Code || live.V != o.V || live.RemovedAt != o.V {
		t.Fatalf("live = %+v, %v", live, err)
	}
	for _, v := range []int{0, before.V, o.V, o.V + 5} {
		future := v > o.V // "not yet", never cached, as for any show (S2, S3)
		list, err := e.f.ListByCode(ctx, published.Code, v)
		if err != nil || jsonOf(t, list) != jsonOf(t, ListAnswer{Labels: Labels{V: o.V, RemovedAt: o.V}, NotYet: future}) {
			t.Fatalf("list/%d = %+v, %v", v, list, err)
		}
		for _, k := range []int{0, 1} {
			page, err := e.f.PageByCode(ctx, published.Code, k, v)
			if err != nil || jsonOf(t, page) != jsonOf(t, PageAnswer{Labels: Labels{V: o.V, RemovedAt: o.V}, NotFound: !future, NotYet: future}) {
				t.Fatalf("page/%d/%d = %+v, %v", k, v, page, err)
			}
		}
	}
	board, err := e.f.HostBoardByCode(ctx, organiser, published.Code)
	if err != nil || len(board.Queue) != 0 || board.QueueMore || board.Current != "" || board.State != "cancelled" || board.V != o.V {
		t.Fatalf("board = %+v, %v", board, err)
	}
	// A hide after the cancel (still allowed) changes v; nothing becomes public.
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	if list, err := e.f.ListByCode(ctx, published.Code, o.V+1); err != nil || list.Entries != nil || list.V != o.V+1 {
		t.Fatalf("list after a hide = %+v, %v", list, err)
	}
	// So does an author's removal (also a removal: removedAt stays v).
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, QuestionRequest{Show: testShow, QuestionID: ids[1]}); err != nil {
		t.Fatal(err)
	}
	if o := e.open(); o.RemovedAt != o.V || o.V != before.V+3 {
		t.Fatalf("open after a removal: v %d, removedAt %d", o.V, o.RemovedAt)
	}
	if list, err := e.f.ListByCode(ctx, published.Code, 0); err != nil || list.Entries != nil {
		t.Fatalf("list after a removal = %+v, %v", list, err)
	}
}

// Read costs (the owner: reads cost money). list and page read the show only
// when open's removedAt equals its v (right after a removal, or a cancelled
// show): otherwise list reads open alone (1) and page open and the page (2).
// A staff step reads the show only when submissions are closed.
func TestCancelShow_ReadCounts(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	published := e.publishedShow()
	var ids []string
	for i := range const4qnastage.EntriesPerPage + 2 {
		ids = append(ids, e.approvedQ(fmt.Sprintf("rq-reads-%03d", i), fmt.Sprintf("Question %d?", i)))
	}
	reads := func(read func(f *Facade) error) int {
		t.Helper()
		counted := &faultyDB{inner: e.db}
		if err := read(e.facade(counted)); err != nil {
			t.Fatal(err)
		}
		return counted.ops
	}
	list := func(f *Facade) error { _, err := f.List(ctx, testShow, 0); return err }
	page := func(f *Facade) error { _, err := f.Page(ctx, testShow, 0, 0); return err }
	if l, p := reads(list), reads(page); l != 1 || p != 2 {
		t.Fatalf("a scheduled show: list %d reads, page %d, want 1 and 2", l, p)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: ids[0]}); err != nil {
		t.Fatal(err)
	}
	if l, p := reads(list), reads(page); l != 2 || p != 3 {
		t.Fatalf("right after a hide: list %d reads, page %d, want 2 and 3", l, p)
	}
	// Slice 9: the cheap checks (not yet; a page out of range) come before the
	// show's read, so those answers never pay for it, even right after a removal.
	notYet := func(f *Facade) error { _, err := f.List(ctx, testShow, e.open().V+1); return err }
	pageNotYet := func(f *Facade) error { _, err := f.Page(ctx, testShow, 0, e.open().V+1); return err }
	pastLast := func(f *Facade) error { _, err := f.Page(ctx, testShow, e.open().Page, 0); return err }
	negative := func(f *Facade) error { _, err := f.Page(ctx, testShow, -1, 0); return err }
	if a, b, c, d := reads(notYet), reads(pageNotYet), reads(pastLast), reads(negative); a != 1 || b != 1 || c != 1 || d != 1 {
		t.Fatalf("right after a hide: list not yet %d reads, page not yet %d, page past the last %d, page -1 %d; want 1 each", a, b, c, d)
	}
	waiting := e.submitQ(viewer2, "rq-reads-waiting", "Waiting?")
	waiting2 := e.submitQ(viewer2, "rq-reads-waiting-2", "Waiting too?")
	waiting3 := e.submitQ(viewer2, "rq-reads-waiting-3", "Waiting as well?")
	waiting4 := e.submitQ(viewer1, "rq-reads-waiting-4", "Waiting still?")
	approve := func(q string) func(f *Facade) error {
		return func(f *Facade) error {
			e.clock.tick()
			_, err := f.ApproveQuestion(ctx, organiser, QuestionRequest{Show: testShow, QuestionID: q})
			return err
		}
	}
	open := reads(approve(waiting))
	if l := reads(list); l != 1 {
		t.Fatalf("after an approval: list %d reads, want 1", l)
	}
	for _, state := range []string{"paused", "closed"} {
		e.clock.tick()
		if _, err := e.f.SetSubmissions(ctx, organiser, SetSubmissionsRequest{Show: testShow, Rev: e.controls().Rev, Submissions: state}); err != nil {
			t.Fatal(err)
		}
		if state == "paused" {
			if paused := reads(approve(waiting3)); paused != open {
				t.Fatalf("an approval: %d reads with submissions open, %d paused", open, paused)
			}
		}
	}
	if closed := reads(approve(waiting2)); closed != open+1 {
		t.Fatalf("an approval: %d reads with submissions open, %d closed; want 1 more when closed", open, closed)
	}
	// Each read of an approval with closed submissions failing, the show's
	// included: the approval fails and the question stays waiting.
	for failAt := 1; failAt <= open+1; failAt++ {
		faulty := &faultyDB{inner: e.db, failAt: failAt}
		if err := approve(waiting4)(e.facade(faulty)); err == nil || e.question(waiting4).Status != dbo4qnastage.QuestionPending {
			t.Fatalf("read %d failing: %v", failAt, err)
		}
	}
	if _, err := e.cancelShow(); err != nil {
		t.Fatal(err)
	}
	if l, p := reads(list), reads(page); l != 2 || p != 2 {
		t.Fatalf("a cancelled show: list %d reads, page %d, want 2 and 2", l, p)
	}
	// A cancelled show too: the cheap answers do not read the show.
	if a, b, c, d := reads(notYet), reads(pageNotYet), reads(pastLast), reads(negative); a != 1 || b != 1 || c != 1 || d != 1 {
		t.Fatalf("a cancelled show: list not yet %d reads, page not yet %d, page past the last %d, page -1 %d; want 1 each", a, b, c, d)
	}
	for name, read := range map[string]func(f *Facade) error{"list": list, "page": page} {
		faulty := &faultyDB{inner: e.db, failAt: 2} // the show's read
		if err := read(e.facade(faulty)); !errors.Is(err, errFault) {
			t.Fatalf("%s with the show's read failing: %v", name, err)
		}
	}
	if l, p := reads(func(f *Facade) error { _, err := f.ListByCode(ctx, published.Code, 0); return err }), reads(list); l != p+2 {
		t.Fatalf("by code: %d reads, %d without the code (want the claim and the show more, once per 60 s)", l, p)
	}
}
