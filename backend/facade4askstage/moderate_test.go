package facade4askstage

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

func qreq(q string) QuestionRequest { return QuestionRequest{Show: testShow, QuestionID: q} }

func TestApprove_AppendsEntryAndBumps(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "r", "Why?")
	e.approve(q)
	got := e.question(q)
	if got.Status != "approved" || got.Number == nil || *got.Number != 1 || got.Decided == nil || got.Decided.By != modUser.UserID || got.Decided.Action != "approve" {
		t.Fatalf("question = %+v", got)
	}
	p := e.person(viewer1.UserID)
	if _, waiting := p.Pending[q]; waiting || p.Mine[q] != "approved" {
		t.Fatalf("person = %+v", p)
	}
	o := e.open()
	if o.V != 1 || o.NextNumber != 2 || len(o.Entries) != 1 || o.Entries[0].ID != q || o.Entries[0].N != 1 ||
		o.Entries[0].Text != "Why?" || o.Entries[0].Name != "Viewer u_v1" || o.Entries[0].At == nil {
		t.Fatalf("open = %+v", o)
	}
	if b := e.stamp(); b.V != 1 || !b.At.Equal(e.clock.now()) || b.RemovedAt != 0 {
		t.Fatalf("stamp = %+v", b)
	}
	// Approving again answers the status and changes nothing.
	e.approve(q)
	if e.open().V != 1 {
		t.Fatal("a repeated approval bumped")
	}
}

func TestApprove_RollsTheNewest100IntoAClosedPage(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(100)
	o := e.open()
	if o.V != 100 || o.Page != 1 || len(o.Entries) != 0 || o.PageChangedAt["0"] != 100 || o.NextNumber != 101 {
		t.Fatalf("open after 100 approvals = v %d page %d entries %d pageChangedAt %v", o.V, o.Page, len(o.Entries), o.PageChangedAt)
	}
	p := e.page(0)
	if len(p.Entries) != 100 || p.ChangedAt != 100 || p.Entries[0].ID != ids[0] || p.Entries[99].N != 100 {
		t.Fatalf("page 0 = changedAt %d, %d entries", p.ChangedAt, len(p.Entries))
	}
	if b := e.stamp(); b.V != o.V {
		t.Fatalf("stamp v %d != open v %d", b.V, o.V)
	}
	e.approve(e.submitAs(viewer1, "r101", "One more?"))
	if o := e.open(); len(o.Entries) != 1 || o.Entries[0].N != 101 || o.Page != 1 {
		t.Fatalf("approval 101 = %+v", o.Entries)
	}
}

func TestApprove_Refusals(t *testing.T) {
	ctx := context.Background()
	t.Run("roles", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		_, err := e.f.ApproveQuestion(ctx, viewer2, qreq(q))
		wantErr(t, err, ErrForbidden)
		_, err = e.f.ApproveQuestion(ctx, modUser, QuestionRequest{Show: testShow})
		wantErr(t, err, ErrBadRequest)
		_, err = e.f.ApproveQuestion(ctx, modUser, QuestionRequest{Show: dal4askstage.ShowRef{SpaceID: "space1"}, QuestionID: q})
		wantErr(t, err, ErrBadRequest)
		e.clock.tick()
		_, err = e.f.ApproveQuestion(ctx, modUser, qreq("q_missing"))
		wantErr(t, err, ErrQuestionNotFound)
		q2 := e.submitAs(viewer2, "r", "Why not?")
		e.approve(q)
		// Within the same second: a retry answers the status, another question is too fast.
		if got, err := e.f.ApproveQuestion(ctx, modUser, qreq(q)); err != nil || got.Status != "approved" {
			t.Fatalf("retry = %+v, %v", got, err)
		}
		_, err = e.f.ApproveQuestion(ctx, modUser, qreq(q2))
		wantErr(t, err, ErrTooFast)
	})
	t.Run("owner of another Space", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		_, err := e.f.ApproveQuestion(ctx, Caller{UserID: "u_x", SpaceID: "space2", SpaceRoles: []string{SpaceRoleOwner}}, qreq(q))
		wantErr(t, err, ErrForbidden)
	})
	t.Run("ended", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		e.endShow()
		e.clock.tick()
		_, err := e.f.ApproveQuestion(ctx, modUser, qreq(q))
		wantErr(t, err, ErrShowEnded)
	})
	t.Run("list full", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		o := e.open()
		o.NextNumber = 5001
		e.setRecord(dal4askstage.NewOpenKey(testShow), o)
		e.clock.tick()
		_, err := e.f.ApproveQuestion(ctx, modUser, qreq(q))
		wantErr(t, err, ErrListFull)
	})
	t.Run("5,000th fits", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		o := e.open()
		o.NextNumber = 5000
		e.setRecord(dal4askstage.NewOpenKey(testShow), o)
		e.approve(q)
	})
	t.Run("controls missing", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := e.submitAs(viewer1, "r", "Why?")
		other := dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "other"}
		e.setRecord(dal4askstage.NewQuestionKey(other, q), e.question(q))
		e.clock.tick()
		_, err := e.f.ApproveQuestion(ctx, modUser, QuestionRequest{Show: other, QuestionID: q})
		wantErr(t, err, ErrShowNotFound)
	})
	t.Run("author record missing", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		q := "q_orphan"
		e.setRecord(questionKey(q), &dbo4askstage.QuestionDbo{Text: "Orphan?", Author: dbo4askstage.Author{UserID: "u_gone"}, Status: "pending"})
		e.clock.tick()
		_, err := e.f.ApproveQuestion(ctx, modUser, qreq(q))
		wantErr(t, err, errAuthorMissing)
		e.clock.tick()
		_, err = e.f.RejectQuestion(ctx, modUser, qreq(q))
		wantErr(t, err, errAuthorMissing)
		q2 := e.question(q)
		q2.Status = "approved"
		e.setRecord(questionKey(q), q2)
		e.clock.tick()
		_, err = e.f.HideQuestion(ctx, modUser, qreq(q))
		wantErr(t, err, errAuthorMissing)
	})
}

func TestReject_FreesTheWaitingPlaceWithoutBump(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "r", "Why?")
	e.clock.tick()
	got, err := e.f.RejectQuestion(context.Background(), modUser, qreq(q))
	if err != nil || got.Status != "rejected" || got.Decided.Action != "reject" {
		t.Fatalf("reject = %+v, %v", got, err)
	}
	if p := e.person(viewer1.UserID); len(p.Pending) != 0 || p.Mine[q] != "rejected" {
		t.Fatalf("person = %+v", p)
	}
	if o, b := e.open(), e.stamp(); o.V != 0 || b.V != 0 {
		t.Fatal("a rejection bumped")
	}
	e.clock.tick()
	if again, err := e.f.RejectQuestion(context.Background(), modUser, qreq(q)); err != nil || again.Status != "rejected" {
		t.Fatalf("repeat = %+v, %v", again, err)
	}
	_, err = e.f.RejectQuestion(context.Background(), viewer2, qreq(q))
	wantErr(t, err, ErrForbidden)
	e.endShow()
	q2 := e.question(q)
	q2.Status = dbo4askstage.QuestionPending
	e.setRecord(dal4askstage.NewQuestionKey(testShow, q), q2)
	e.clock.tick()
	_, err = e.f.RejectQuestion(context.Background(), modUser, qreq(q))
	wantErr(t, err, ErrShowEnded)
	e.clock.tick()
	_, err = e.f.RejectQuestion(context.Background(), modUser, qreq("q_missing"))
	wantErr(t, err, ErrQuestionNotFound)
}

func TestHide_StripsTextInTheSameTransactionThatSetsRemovedAt(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(q)); err != nil {
		t.Fatal(err)
	}
	o, b := e.open(), e.stamp()
	if o.V != 2 || o.RemovedAt != 2 || b.V != 2 || b.RemovedAt != 2 || o.StatusOf[q] != "h" {
		t.Fatalf("open v %d removedAt %d statusOf %v; stamp v %d removedAt %d", o.V, o.RemovedAt, o.StatusOf, b.V, b.RemovedAt)
	}
	if o.Entries[0] != (dbo4askstage.Entry{ID: q, N: 1, Hidden: true}) {
		t.Fatalf("hidden entry kept text: %+v", o.Entries[0])
	}
	if got := e.question(q); got.Status != "hidden" || got.Text != "Question 0?" || got.Decided.Action != "hide" {
		t.Fatalf("question = %+v (the record keeps its text for moderation)", got)
	}
	if p := e.person("u_000"); p.Mine[q] != "hidden" {
		t.Fatalf("mine = %v", p.Mine)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(q)); err != nil || e.open().V != 2 {
		t.Fatalf("a repeated hide bumped or failed: %v", err)
	}
}

func TestHide_OnAClosedPage(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(101)
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[5])); err != nil {
		t.Fatal(err)
	}
	o, p, b := e.open(), e.page(0), e.stamp()
	if o.V != 102 || o.RemovedAt != 102 || o.PageChangedAt["0"] != 102 || p.ChangedAt != 102 || b.V != 102 || b.RemovedAt != 102 {
		t.Fatalf("open v %d removedAt %d pageChangedAt %v; page changedAt %d; stamp v %d", o.V, o.RemovedAt, o.PageChangedAt, p.ChangedAt, b.V)
	}
	if p.Entries[5] != (dbo4askstage.Entry{ID: ids[5], N: 6, Hidden: true}) {
		t.Fatalf("page entry kept text: %+v", p.Entries[5])
	}
}

func TestHide_Refusals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "r", "Why?")
	e.clock.tick()
	_, err := e.f.HideQuestion(ctx, modUser, qreq(q))
	wantErr(t, err, ErrInvalidState)
	e.clock.tick()
	_, err = e.f.HideQuestion(ctx, modUser, qreq("q_missing"))
	wantErr(t, err, ErrQuestionNotFound)
	_, err = e.f.HideQuestion(ctx, viewer2, qreq(q))
	wantErr(t, err, ErrForbidden)
	e.clock.tick()
	if _, err := e.f.RejectQuestion(ctx, modUser, qreq(q)); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	_, err = e.f.HideQuestion(ctx, modUser, qreq(q)) // a rejected question was never public
	wantErr(t, err, ErrInvalidState)
	// A waiting question is still not hideable after End.
	q2 := e.submitAs(viewer2, "r2", "Why not?")
	e.endShow()
	e.clock.tick()
	_, err = e.f.HideQuestion(ctx, modUser, qreq(q2))
	wantErr(t, err, ErrInvalidState)
}

// T4b extended (approved 2026-11-15): a moderator hides the question on
// air. In the same transaction and the same single bump it goes off air:
// C.current and O.current and the stamp's current are cleared and C.rev
// goes up, with the strip, statusOf h and removedAt.
func TestHide_TheQuestionOnAirGoesOffAir(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	cBefore, oBefore := e.controls(), e.open()
	e.clock.tick()
	got, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0]))
	if err != nil || got.Status != "hidden" || got.Decided.Action != "hide" || got.Decided.By != modUser.UserID {
		t.Fatalf("hide on air = %+v, %v", got, err)
	}
	c, o, b := e.controls(), e.open(), e.stamp()
	want := oBefore.V + 1
	if c.Current != nil || c.Rev != cBefore.Rev+1 || o.Current != nil || b.Current != nil {
		t.Fatalf("still on air: controls %+v, open current %v, stamp current %v", c, o.Current, b.Current)
	}
	if o.V != want || o.RemovedAt != want || b.V != want || b.RemovedAt != want || !b.At.Equal(e.clock.now()) || o.StatusOf[ids[0]] != "h" {
		t.Fatalf("open v %d removedAt %d statusOf %v; stamp %+v; want v %d", o.V, o.RemovedAt, o.StatusOf, b, want)
	}
	if o.Entries[0] != (dbo4askstage.Entry{ID: ids[0], N: 1, Hidden: true}) {
		t.Fatalf("hidden entry kept text: %+v", o.Entries[0])
	}
	if q := e.question(ids[0]); q.Text != "Question 0?" || q.PresentedAt == nil {
		t.Fatalf("question = %+v (keeps its text for moderation)", q)
	}
	if p := e.person("u_000"); p.Mine[ids[0]] != "hidden" {
		t.Fatalf("mine = %v", p.Mine)
	}
	for _, rec := range []string{raw(t, e.db, dal4askstage.NewControlsKey(testShow)), raw(t, e.db, dal4askstage.NewOpenKey(testShow)), raw(t, e.db, dal4askstage.NewStampKey(o.StampID))} {
		if !strings.Contains(rec, `"current":null`) {
			t.Fatalf("current is not stored as null: %s", rec)
		}
	}
	// Votes stop for the hidden question; the counts leave it out.
	e.clock.t = e.clock.t.Add(voteStateMaxAge + time.Second)
	_, err = e.vote(viewer2, ids[0])
	wantErr(t, err, ErrNotVotable)
	// T5 refuses a stale finish or present of the hidden question, writing nothing.
	before := e.snapshot()
	wantErr(t, e.finish(hostUser, ids[0]), ErrInvalidState)
	wantErr(t, e.present(hostUser, ids[0]), ErrInvalidState)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("a refused T5 on a hidden question wrote")
	}
	// The show goes on: the next question goes on air.
	if err := e.present(hostUser, ids[1]); err != nil || dbo4askstage.Value(e.controls().Current) != ids[1] {
		t.Fatalf("present after hiding the one on air: %v", err)
	}
	// A repeated hide answers the status and writes nothing.
	e.clock.tick()
	before = e.snapshot()
	if got, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); err != nil || got.Status != "hidden" || fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatalf("a repeated hide: %+v, %v, or it wrote", got, err)
	}
}

// T4b extended: an answered (finished) question is hidden like an approved
// one; nothing is on air, so controls are not written.
func TestHide_AFinishedQuestion(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.finish(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.present(hostUser, ids[1]); err != nil {
		t.Fatal(err)
	}
	cBefore, v := raw(t, e.db, dal4askstage.NewControlsKey(testShow)), e.open().V
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[0])); err != nil {
		t.Fatal(err)
	}
	o, b := e.open(), e.stamp()
	if o.StatusOf[ids[0]] != "h" || o.V != v+1 || o.RemovedAt != v+1 || b.RemovedAt != v+1 || dbo4askstage.Value(o.Current) != ids[1] || dbo4askstage.Value(b.Current) != ids[1] {
		t.Fatalf("open v %d removedAt %d statusOf %v current %v; stamp %+v", o.V, o.RemovedAt, o.StatusOf, o.Current, b)
	}
	if raw(t, e.db, dal4askstage.NewControlsKey(testShow)) != cBefore {
		t.Fatal("hiding a question not on air wrote controls")
	}
	if e.question(ids[0]).Status != "hidden" {
		t.Fatal("not hidden")
	}
}

// A presenting question that is not controls.current (state set by hand)
// is hidden without taking the one on air off air.
func TestHide_PresentingButNotOnAir(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	if err := e.present(hostUser, ids[0]); err != nil {
		t.Fatal(err)
	}
	q := e.question(ids[1])
	q.Status = "presenting"
	e.setRecord(questionKey(ids[1]), q)
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[1])); err != nil {
		t.Fatal(err)
	}
	if c, o := e.controls(), e.open(); dbo4askstage.Value(c.Current) != ids[0] || dbo4askstage.Value(o.Current) != ids[0] || c.Rev != 1 {
		t.Fatalf("controls %+v, open current %v", c, o.Current)
	}
}

// The owner, 2026-11-15 (sheet update pending): a host or moderator can
// hide any question of an ended show, before or after the count. The hide
// bumps and strips as during the show, so the public page drops the text
// within the same bound; the one on air at End goes off air. Nothing else
// changes: the show record, the stamp's state and submissions, and the
// controls' closed submissions and voting stay as End and the count left
// them.
func TestHide_AfterEnd(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	ids := e.countedShow() // ended; ids[0] on air at End, ids[2] approved
	s, cBefore, oBefore := raw(t, e.db, dal4askstage.NewShowKey(testShow)), e.controls(), e.open()
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); err != nil {
		t.Fatalf("hide on air after End: %v", err)
	}
	c, o, b := e.controls(), e.open(), e.stamp()
	if o.V != oBefore.V+1 || o.RemovedAt != o.V || b.V != o.V || b.RemovedAt != o.V || o.StatusOf[ids[0]] != "h" || o.Current != nil || b.Current != nil {
		t.Fatalf("open v %d removedAt %d statusOf %v current %v; stamp %+v", o.V, o.RemovedAt, o.StatusOf, o.Current, b)
	}
	if c.Current != nil || c.Rev != cBefore.Rev+1 || c.Submissions != "closed" || c.Voting != "closed" || c.EndedAt == nil || !c.EndedAt.Equal(*cBefore.EndedAt) {
		t.Fatalf("controls %+v", c)
	}
	if b.State != dbo4askstage.StampEnding || b.Submissions != "closed" {
		t.Fatalf("stamp %+v", b)
	}
	if raw(t, e.db, dal4askstage.NewShowKey(testShow)) != s {
		t.Fatal("a hide after End changed the show record")
	}
	// Hiding by a host also works; other staff steps stay refused.
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, hostUser, qreq(ids[2])); err != nil {
		t.Fatalf("a host hiding after End: %v", err)
	}
	wantErr(t, e.present(hostUser, ids[2]), ErrShowEnded)
	_, err := e.f.HideQuestion(ctx, viewer1, qreq(ids[2]))
	wantErr(t, err, ErrForbidden)
}

// The owner, 2026-11-15: the end-of-show numbers stay as counted. A hidden
// question still counts as asked and approved, and its votes still count,
// so hiding before the count, hiding after it, and not hiding give the same
// usage; a hide after the count does not touch usage or restart the count.
func TestHide_AfterEndLeavesTheCountAsIs(t *testing.T) {
	ctx := context.Background()
	count := func(e *env) *dbo4askstage.ShowUsage {
		e.t.Helper()
		e.clock.t = e.clock.t.Add(countWait)
		usage, err := e.f.CountUsage(ctx, testShow)
		if err != nil {
			e.t.Fatal(err)
		}
		return usage
	}
	hideAll := func(e *env, ids []string) {
		e.t.Helper()
		for _, q := range []string{ids[0], ids[2]} {
			e.clock.tick()
			if _, err := e.f.HideQuestion(ctx, modUser, qreq(q)); err != nil {
				e.t.Fatalf("hide %s: %v", q, err)
			}
		}
	}
	plain := newEnv(t)
	plain.countedShow()
	want := count(plain)

	before := newEnv(t)
	hideAll(before, before.countedShow())
	if got := count(before); *got != *want {
		t.Fatalf("hidden before the count: usage %+v, want %+v", got, want)
	}
	if b := before.stamp(); b.State != dbo4askstage.StampEnded {
		t.Fatalf("stamp after the count = %+v", b)
	}

	after := newEnv(t)
	ids := after.countedShow()
	if got := count(after); *got != *want {
		t.Fatalf("usage %+v, want %+v", got, want)
	}
	s, v := raw(t, after.db, dal4askstage.NewShowKey(testShow)), after.open().V
	db := &scanDB{inner: after.db}
	after.f = after.facade(db)
	hideAll(after, ids)
	if raw(t, after.db, dal4askstage.NewShowKey(testShow)) != s {
		t.Fatal("a hide after the count changed the show record (usage)")
	}
	if o, b := after.open(), after.stamp(); o.V != v+2 || b.State != dbo4askstage.StampEnded || o.Current != nil || b.Current != nil {
		t.Fatalf("open v %d -> %d; stamp %+v", v, o.V, b)
	}
	if live, err := after.f.Live(ctx, testShow); err != nil || live.State != "ended" {
		t.Fatalf("live after the hides = %+v, %v", live, err)
	}
	after.f.counts.wg.Wait()
	if db.queries.Load() != 0 {
		t.Fatalf("the hides or the next build restarted the count: %d scan queries", db.queries.Load())
	}
	if got, err := after.f.CountUsage(ctx, testShow); err != nil || *got != *want {
		t.Fatalf("the count after the hides = %+v, %v; want %+v", got, err, want)
	}
}

func TestRejectAndHide_OneASecond(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(1)
	a := e.submitAs(viewer1, "a", "A?")
	b := e.submitAs(viewer2, "b", "B?")
	e.clock.tick()
	if _, err := e.f.RejectQuestion(ctx, modUser, qreq(a)); err != nil {
		t.Fatal(err)
	}
	_, err := e.f.RejectQuestion(ctx, modUser, qreq(b))
	wantErr(t, err, ErrTooFast)
	_, err = e.f.HideQuestion(ctx, modUser, qreq(ids[0]))
	wantErr(t, err, ErrTooFast)
}

func TestHide_ApprovedQuestionWithoutAPublicEntry(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	q := e.approvedQuestions(1)[0]
	o := e.open()
	o.Entries = nil
	e.setRecord(dal4askstage.NewOpenKey(testShow), o)
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(q)); err == nil {
		t.Fatal("hiding an approved question with no public entry succeeded")
	}
}

func TestRemoveOwn_ReplacesTextEverywhereAndSetsRemovedAt(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(102)
	author := Caller{UserID: "u_101"}
	e.endShow() // also after End, which bumps to 103
	e.clock.tick()
	got, err := e.f.RemoveOwnQuestion(ctx, author, qreq(ids[101]))
	if err != nil || got.Text != dbo4askstage.RemovedText || got.Author.DisplayName != "" || got.Author.UserID != author.UserID {
		t.Fatalf("remove = %+v, %v", got, err)
	}
	o, b := e.open(), e.stamp()
	if o.V != 104 || o.RemovedAt != 104 || b.V != 104 || b.RemovedAt != 104 || b.State != dbo4askstage.StampEnding {
		t.Fatalf("open v %d removedAt %d; stamp v %d removedAt %d", o.V, o.RemovedAt, b.V, b.RemovedAt)
	}
	if e := o.Entries[1]; e.Text != dbo4askstage.RemovedText || e.Name != "" || e.N != 102 {
		t.Fatalf("open entry = %+v", e)
	}
	// On a closed page.
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_007"}, qreq(ids[7])); err != nil {
		t.Fatal(err)
	}
	p, o := e.page(0), e.open()
	if p.Entries[7].Text != dbo4askstage.RemovedText || p.Entries[7].Name != "" || p.ChangedAt != 105 || o.PageChangedAt["0"] != 105 || o.RemovedAt != 105 {
		t.Fatalf("page entry %+v changedAt %d; open pageChangedAt %v removedAt %d", p.Entries[7], p.ChangedAt, o.PageChangedAt, o.RemovedAt)
	}
	// A repeat changes nothing public: no bump, and no record changes at all
	// (the question is scrubbed again to the same values).
	for _, q := range []string{ids[7], ids[101]} {
		e.clock.tick()
		before := e.snapshot()
		author := Caller{UserID: e.question(q).Author.UserID}
		if _, err := e.f.RemoveOwnQuestion(ctx, author, qreq(q)); err != nil {
			t.Fatal(err)
		}
		if after := e.snapshot(); fmt.Sprint(after) != fmt.Sprint(before) {
			t.Fatalf("a repeated removal of %s changed stored records", q)
		}
	}
	// Not the author.
	e.clock.tick()
	_, err = e.f.RemoveOwnQuestion(ctx, viewer2, qreq(ids[3]))
	wantErr(t, err, ErrForbidden)
}

func TestRemoveOwn_HiddenAndRejectedQuestionsDoNotBump(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	hidden := e.approvedQuestions(1)[0]
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(hidden)); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(hidden)); err != nil {
		t.Fatal(err)
	}
	if o := e.open(); o.Entries[0] != (dbo4askstage.Entry{ID: hidden, N: 1, Hidden: true}) || o.V != 2 || o.RemovedAt != 2 {
		t.Fatalf("open = %+v", o)
	}
	if got := e.question(hidden); got.Text != dbo4askstage.RemovedText || got.Author.DisplayName != "" || got.Status != "hidden" {
		t.Fatalf("question = %+v", got)
	}
	rejected := e.submitAs(viewer1, "w", "Rejected?")
	e.clock.tick()
	if _, err := e.f.RejectQuestion(ctx, modUser, qreq(rejected)); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(rejected)); err != nil {
		t.Fatal(err)
	}
	if got, o := e.question(rejected), e.open(); got.Text != dbo4askstage.RemovedText || got.Status != "rejected" || got.Decided.By != modUser.UserID || o.V != 2 {
		t.Fatalf("question %+v; open v %d", got, o.V)
	}
}

// The reviewers' schedule: an author removes a waiting question. Nothing
// public changed, so there is no bump and no removedAt; the question leaves
// the queue, cannot be approved, and frees its waiting place. Its waiting
// text is erased from the person record in the same transaction (the owner,
// 2026-11-15: "yes" to erasing at once); mine.q keeps only the fact.
func TestRemoveOwn_WaitingQuestion(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	var waiting []string
	for i := range 3 {
		waiting = append(waiting, e.submitAs(viewer1, fmt.Sprint(i), fmt.Sprintf("Waiting %d?", i)))
	}
	e.clock.tick()
	got, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(waiting[0]))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "withdrawn" || got.Decided == nil || got.Decided.By != viewer1.UserID || got.Decided.Action != "reject" || got.Text != dbo4askstage.RemovedText || got.Author.DisplayName != "" {
		t.Fatalf("result = %+v", got)
	}
	if stored := e.question(waiting[0]); stored.Status != "withdrawn" || stored.Text != dbo4askstage.RemovedText || stored.Author.DisplayName != "" || stored.Author.UserID != viewer1.UserID {
		t.Fatalf("question = %+v", stored)
	}
	if o, b := e.open(), e.stamp(); o.V != 0 || o.RemovedAt != 0 || b.V != 0 || b.RemovedAt != 0 {
		t.Fatalf("a waiting removal bumped: open v %d removedAt %d, stamp v %d removedAt %d", o.V, o.RemovedAt, b.V, b.RemovedAt)
	}
	if p := e.person(viewer1.UserID); p.Mine[waiting[0]] != "withdrawn" || len(p.Pending) != 2 {
		t.Fatalf("person = %+v", p)
	}
	if pRaw := raw(t, e.db, dal4askstage.NewPersonKey(testShow, viewer1.UserID)); strings.Contains(pRaw, "Waiting 0?") {
		t.Fatalf("the withdrawn text is still stored: %s", pRaw)
	}
	// The own list shows the entry, without its text.
	mine, err := e.f.MyQuestions(ctx, viewer1, testShow)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mine.Questions {
		if m.ID == waiting[0] && (m.Status != "withdrawn" || m.Text != "") {
			t.Fatalf("own list entry = %+v", m)
		}
	}
	// Not approvable: the approval answers its status and writes nothing.
	e.clock.tick()
	before := e.snapshot()
	if got, err := e.f.ApproveQuestion(ctx, modUser, qreq(waiting[0])); err != nil || got.Status != "withdrawn" {
		t.Fatalf("approve after removal = %+v, %v", got, err)
	}
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("approving a removed question wrote")
	}
	// The place is free: a fourth submit fits, a fifth does not.
	e.submitAs(viewer1, "3", "Fourth?")
	e.clock.tick()
	_, err = e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "4", Text: "Fifth?", DisplayName: "V"})
	wantErr(t, err, ErrTooManyWaiting)
}

// The reviewers' schedule: a question whose text is exactly the removal
// phrase is still removed: the name leaves every record and the list bumps.
func TestRemoveOwn_TextEqualToThePhrase(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	q := e.submitAs(viewer1, "r", dbo4askstage.RemovedText)
	e.approve(q)
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(q)); err != nil {
		t.Fatal(err)
	}
	o, b := e.open(), e.stamp()
	if o.V != 2 || o.RemovedAt != 2 || b.RemovedAt != 2 || o.Entries[0].Name != "" {
		t.Fatalf("open v %d removedAt %d entry %+v; stamp removedAt %d", o.V, o.RemovedAt, o.Entries[0], b.RemovedAt)
	}
	if got := e.question(q); got.Author.DisplayName != "" {
		t.Fatalf("question kept the name: %+v", got)
	}
}

func TestRemoveOwn_Refusals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.createShow()
	_, err := e.f.RemoveOwnQuestion(ctx, Caller{}, qreq("q_x"))
	wantErr(t, err, ErrUnauthenticated)
	_, err = e.f.RemoveOwnQuestion(ctx, viewer1, QuestionRequest{Show: testShow})
	wantErr(t, err, ErrBadRequest)
	_, err = e.f.RemoveOwnQuestion(ctx, viewer1, qreq("q_x"))
	wantErr(t, err, ErrQuestionNotFound)
	a := e.submitAs(viewer1, "a", "A?")
	e.clock.tick()
	b := e.submitAs(viewer1, "b", "B?")
	// b's submit was this second's action.
	_, err = e.f.RemoveOwnQuestion(ctx, viewer1, qreq(a))
	wantErr(t, err, ErrTooFast)
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(b)); err != nil {
		t.Fatal(err)
	}
	// The same removal again in the same second is a second action: too fast.
	_, err = e.f.RemoveOwnQuestion(ctx, viewer1, qreq(b))
	wantErr(t, err, ErrTooFast)
	_, err = e.f.RemoveOwnQuestion(ctx, viewer2, qreq(b))
	wantErr(t, err, ErrForbidden)
}

func TestModeration_EveryStorageFault(t *testing.T) {
	ctx := context.Background()
	var ids []string
	pending := func(e *env) { e.createShow(); ids = []string{e.submitAs(viewer1, "r", "Why?")} }
	approved := func(n int) func(e *env) {
		return func(e *env) { e.createShow(); ids = e.approvedQuestions(n) }
	}
	waitingAfter := func(n int) func(e *env) {
		return func(e *env) { approved(n)(e); ids = append(ids, e.submitAs(viewer1, "r", "Why?")) }
	}
	last := func() string { return ids[len(ids)-1] }
	everyFault(t, pending, func(e *env, f *Facade) error { _, err := f.ApproveQuestion(ctx, modUser, qreq(last())); return err })
	everyFault(t, waitingAfter(99), func(e *env, f *Facade) error { _, err := f.ApproveQuestion(ctx, modUser, qreq(last())); return err })
	everyFault(t, pending, func(e *env, f *Facade) error { _, err := f.RejectQuestion(ctx, modUser, qreq(last())); return err })
	everyFault(t, approved(1), func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
	everyFault(t, approved(101), func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
	everyFault(t, approved(1), func(e *env, f *Facade) error {
		_, err := f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
		return err
	})
	everyFault(t, approved(101), func(e *env, f *Facade) error {
		_, err := f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
		return err
	})
	everyFault(t, pending, func(e *env, f *Facade) error { _, err := f.RemoveOwnQuestion(ctx, viewer1, qreq(last())); return err })
	// Hide after End (the owner, 2026-11-15): on air at End, and after the count.
	ended := func(e *env) { ids = e.countedShow() }
	everyFault(t, ended, func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err })
	counted := func(e *env) {
		ids = e.countedShow()
		e.clock.t = e.clock.t.Add(countWait)
		if _, err := e.f.CountUsage(ctx, testShow); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, counted, func(e *env, f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[2])); return err })
	onAir := func(e *env) {
		approved(1)(e)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	everyFault(t, onAir, func(e *env, f *Facade) error {
		_, err := f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
		return err
	})
}
