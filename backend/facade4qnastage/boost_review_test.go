package facade4qnastage

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// liveTakeEnv is a live, boost-enrolled show whose host may take questions live.
func liveTakeEnv(t *testing.T) (*env, *dbo4qnastage.ShowDbo, *testQuestionSettlement) {
	t.Helper()
	e := datingEnv(t)
	show := e.createShow()
	e.clock.t = friStart
	_, err := e.f.StartShow(t.Context(), organiser, testReq)
	wantErr(t, err, nil)
	settlement := &testQuestionSettlement{shows: []dal4qnastage.ShowRef{testShow}}
	e.f.questionLiveTakes, e.f.takeSettlement = true, settlement
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	e.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "host", Roles: []string{ParticipantRoleHost}}, nil
	})
	return e, show, settlement
}

func TestSkewedClockNeverOrdersFinishOrEndBeforeTheTake(t *testing.T) {
	ctx := t.Context()
	e, show, settlement := liveTakeEnv(t)
	first, second := e.submitAs(viewer1, "skew-1", "First?"), e.submitAs(viewer2, "skew-2", "Second?")
	e.approve(first)
	e.approve(second)
	e.clock.tick()
	_, err := e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: first})
	wantErr(t, err, nil)
	took := e.question(first).LiveTake.At
	if c := e.controls(); c.AiredAt == nil || !c.AiredAt.Equal(took) {
		t.Fatal("take did not record the on-air time", c.AiredAt)
	}
	// Another instance whose clock runs an hour behind presents the next question
	// (finishing the first), then finishes it and ends the show.
	e.clock.t = took.Add(-time.Hour)
	e.f.limiter = newActionLimiter() // another instance
	wantErr(t, e.present(hostUser, second), nil)
	q1 := e.question(first)
	if q1.FinishedAt.Before(took) {
		t.Fatal("finish before the take", q1.FinishedAt, took)
	}
	wantErr(t, e.finish(hostUser, second), nil)
	q2 := e.question(second)
	if q2.FinishedAt.Before(*q2.PresentedAt) || q2.PresentedAt.Before(*q1.FinishedAt) {
		t.Fatal(q2.PresentedAt, q2.FinishedAt)
	}
	_, err = e.f.EndShow(ctx, organiser, testShow)
	wantErr(t, err, nil)
	if s := e.show(); s.EndedAt == nil || s.EndedAt.Before(*q2.FinishedAt) {
		t.Fatal("end before the last finish", s.EndedAt)
	}
	// The original remains settleable after End: recovery reads it without refusal.
	for _, id := range []string{first, second} {
		boostRead(t, e, testShow, id, nil)
	}
	settlement.targets = nil
	wantErr(t, e.f.RecoverQuestionTakes(ctx), nil)
	if len(settlement.targets) != 0 {
		t.Fatal("a settled take was settled again", settlement.targets)
	}
}

func TestSkewedTakeOfTheQuestionOnAir(t *testing.T) {
	ctx := t.Context()
	e, show, _ := liveTakeEnv(t)
	first, second := e.submitAs(viewer1, "skew-a", "A?"), e.submitAs(viewer2, "skew-b", "B?")
	e.approve(first)
	e.approve(second)
	wantErr(t, e.present(hostUser, first), nil)
	wantErr(t, e.present(hostUser, second), nil)
	aired := *e.controls().AiredAt
	// A take of the question already on air, from a clock behind the last
	// recorded on-air time but not behind the question's own presentation.
	e.setRecord(questionKey(second), func() *dbo4qnastage.QuestionDbo {
		q := e.question(second)
		earlier := aired.Add(-2 * time.Millisecond)
		q.PresentedAt = &earlier
		return q
	}())
	e.clock.t = aired.Add(-time.Millisecond)
	e.f.limiter = newActionLimiter()
	_, err := e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: second})
	wantErr(t, err, nil)
	q := e.question(second)
	if q.LiveTake == nil || q.LiveTake.At.Before(aired) || q.SettlementDue {
		t.Fatal(q.LiveTake, q.SettlementDue)
	}
	if c := e.controls(); !c.AiredAt.Equal(q.LiveTake.At) {
		t.Fatal(c.AiredAt)
	}
	e.clock.t = aired.Add(-time.Hour)
	e.f.limiter = newActionLimiter()
	_, err = e.f.EndShow(ctx, organiser, testShow)
	wantErr(t, err, nil)
	if s := e.show(); s.EndedAt.Before(q.LiveTake.At) {
		t.Fatal(s.EndedAt)
	}
	boostRead(t, e, testShow, second, nil)
}

func TestTakeFromAClockBehindThePresentationIsClamped(t *testing.T) {
	ctx := t.Context()
	e, show, settlement := liveTakeEnv(t)
	id := e.submitAs(viewer1, "behind", "Behind?")
	e.approve(id)
	wantErr(t, e.present(hostUser, id), nil)
	presented := *e.question(id).PresentedAt
	// The instance's clock is behind the question's own presentation.
	e.clock.t = presented.Add(-time.Microsecond)
	e.f.limiter = newActionLimiter()
	_, err := e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	wantErr(t, err, nil)
	q := e.question(id)
	if q.LiveTake == nil || q.LiveTake.At.Before(presented) || len(settlement.targets) != 1 {
		t.Fatal(q.LiveTake, settlement.targets)
	}
}

func TestPlainPreviewAndPresentNeverSettle(t *testing.T) {
	ctx := t.Context()
	e, show, settlement := liveTakeEnv(t)
	id := e.submitAs(viewer1, "plain", "Plain?")
	e.approve(id)
	_, err := e.f.PresentQuestionByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	wantErr(t, err, nil)
	e.clock.tick()
	_, err = e.f.FinishQuestionByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	wantErr(t, err, nil)
	wantErr(t, e.f.RecoverQuestionTakes(ctx), nil)
	if q := e.question(id); len(settlement.targets) != 0 || q.LiveTake != nil || q.SettlementDue {
		t.Fatal("a plain present reached settlement", settlement.targets)
	}
}

// flipReadDB runs each read-only transaction twice, changing the data in
// between, as a retried attempt would see it.
type flipReadDB struct {
	dal.DB
	between func()
}

func (d *flipReadDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if err := d.DB.RunReadonlyTransaction(ctx, f, options...); err != nil {
		return err
	}
	d.between()
	return d.DB.RunReadonlyTransaction(ctx, f, options...)
}

func TestHostBoardTakeFlagsPerAttempt(t *testing.T) {
	ctx := t.Context()
	e, show, _ := liveTakeEnv(t)
	id := e.submitAs(viewer1, "flags", "Flags?")
	e.approve(id)
	waiting := e.submitAs(viewer2, "waiting", "Waiting?")
	wantErr(t, e.present(hostUser, id), nil)
	board, err := e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || !board.CanTakeLive || !board.CurrentCanTakeLive || board.CurrentTakenLive {
		t.Fatal(board, err)
	}
	_, err = e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	wantErr(t, err, nil)
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || !board.CanTakeLive || board.CurrentCanTakeLive || !board.CurrentTakenLive {
		t.Fatal(board, err)
	}
	// The second attempt sees the show ended: its answer keeps no flag (or queue
	// entry) from the first attempt.
	e.f.db = &flipReadDB{DB: e.db, between: func() {
		s := e.show()
		s.State = dbo4qnastage.ShowStateEnded
		e.setRecord(dal4qnastage.NewShowKey(testShow), s)
	}}
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || board.CanTakeLive || board.CurrentTakenLive || len(board.Queue) != 1 || board.Queue[0].ID != waiting {
		t.Fatal(board, err)
	}
	e.f.db = e.db
	s := e.show()
	s.State = dbo4qnastage.ShowStateLive
	e.setRecord(dal4qnastage.NewShowKey(testShow), s)
	// The author removes the next question while it is on air: its own take is
	// withheld, while the board keeps paid takes for every other question.
	next := e.submitAs(viewer2, "flags-next", "Next?")
	e.approve(next)
	wantErr(t, e.present(hostUser, next), nil)
	e.clock.tick()
	_, err = e.f.RemoveOwnQuestion(ctx, viewer2, qreq(next))
	wantErr(t, err, nil)
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || !board.CanTakeLive || board.CurrentCanTakeLive || board.CurrentTakenLive || board.Current != next {
		t.Fatal(board, err)
	}
	// A failed read of the question on air withholds only its own take.
	q := e.question(next)
	e.f.db = &faultyDB{inner: e.db, failAt: 5}
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	e.f.db = e.db
	if q.Status != dbo4qnastage.QuestionPresenting || err != nil || !board.CanTakeLive || board.CurrentCanTakeLive {
		t.Fatal(board, err)
	}
}

func TestFractionalCreditRank(t *testing.T) {
	e := datingEnv(t)
	e.createShow()
	ids := e.approvedQuestions(3)
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	// Two and three credits; one free vote with no credit. Nothing is a perfect square.
	_, err := e.vote(viewer2, ids[2])
	wantErr(t, err, nil)
	e.f.boostRanking = func(_ context.Context, _ dal.ReadTransaction, q []p.CreditTarget) ([]int64, error) {
		return []int64{2, 3, 0}, nil
	}
	r, err := e.f.Live(t.Context(), testShow)
	wantErr(t, err, nil)
	s := r.BoostRanking.Scores
	if !r.BoostRanking.Available || s[ids[0]] != math.Sqrt(2) || s[ids[1]] != math.Sqrt(3) || s[ids[2]] != 1 {
		t.Fatal(s)
	}
	// The fractional difference is kept: 3 credits outrank 2, and both outrank one vote.
	if !(s[ids[1]] > s[ids[0]] && s[ids[0]] > s[ids[2]]) {
		t.Fatal("fraction lost", s)
	}
}

func TestSkewedEndFollowsSubmissionsAndPublication(t *testing.T) {
	ctx := t.Context()
	e, show, _ := liveTakeEnv(t)
	first := e.submitAs(viewer1, "end-1", "Aired?")
	e.approve(first)
	_, err := e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: first})
	wantErr(t, err, nil)
	// Submitted after the last on-air time, approved, never put on air.
	later := e.submitAs(viewer2, "end-2", "Never aired?")
	e.approve(later)
	submitted := e.question(later).SubmittedAt
	e.clock.t = submitted.Add(-time.Hour)
	e.f.limiter = newActionLimiter()
	_, err = e.f.EndShow(ctx, organiser, testShow)
	wantErr(t, err, nil)
	if end := e.show().EndedAt; end.Before(submitted) {
		t.Fatal("End before the last submission", end)
	}
	// Its reserved credits can still be released: the original is readable.
	boostRead(t, e, testShow, later, nil)
	err = e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return CheckBoostAdmission(ctx, tx, e.f.boostRankShows, viewer2.UserID, creditTarget(testShow, later), true)
	})
	wantErr(t, err, nil)
}

func TestSkewedEndOfAShowWithNoQuestions(t *testing.T) {
	e, _, _ := liveTakeEnv(t)
	published := *e.show().PublishedAt
	e.clock.t = published.Add(-time.Hour)
	_, err := e.f.EndShow(t.Context(), organiser, testShow)
	wantErr(t, err, nil)
	if end := e.show().EndedAt; end.Before(published) {
		t.Fatal("End before publication", end)
	}
}

func TestRemovedQuestionRanksByItsVotesInTheSameSnapshot(t *testing.T) {
	e := datingEnv(t)
	e.createShow()
	ids := e.approvedQuestions(3)
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	_, err := e.vote(viewer2, ids[2])
	wantErr(t, err, nil)
	open := e.open()
	for i := range open.Entries {
		if open.Entries[i].ID == ids[2] {
			open.Entries[i].Text = dbo4qnastage.RemovedText
		}
	}
	e.setRecord(dal4qnastage.NewOpenKey(testShow), open)
	e.f.boostRanking = func(_ context.Context, _ dal.ReadTransaction, q []p.CreditTarget) ([]int64, error) {
		if len(q) != 2 {
			t.Fatal("a removed question reached finance", q)
		}
		return []int64{4, 0}, nil
	}
	r, err := e.f.Live(t.Context(), testShow)
	wantErr(t, err, nil)
	s := r.BoostRanking.Scores
	if !r.BoostRanking.Available || len(s) != 3 || s[ids[0]] != 2 || s[ids[1]] != 0 || s[ids[2]] != 1 {
		t.Fatal(s)
	}
}

func TestScheduledPreviewNeverSettles(t *testing.T) {
	ctx := t.Context()
	e := datingEnv(t)
	show := e.createShow()
	settlement := &testQuestionSettlement{shows: []dal4qnastage.ShowRef{testShow}}
	e.f.questionLiveTakes, e.f.takeSettlement = true, settlement
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	id := e.submitAs(viewer1, "preview", "Preview?")
	e.approve(id)
	wantErr(t, e.present(hostUser, id), nil)
	_, err := e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	if err == nil {
		t.Fatal("a scheduled preview was taken live")
	}
	wantErr(t, e.f.RecoverQuestionTakes(ctx), nil)
	if q := e.question(id); len(settlement.targets) != 0 || q.LiveTake != nil || q.SettlementDue {
		t.Fatal("a scheduled preview reached settlement", settlement.targets)
	}
}

func TestBoostHiddenQuestions(t *testing.T) {
	ctx := t.Context()
	e, show, _ := liveTakeEnv(t)
	first, second := e.submitAs(viewer1, "hid-1", "One?"), e.submitAs(viewer2, "hid-2", "Two?")
	e.approve(first)
	e.approve(second)
	e.clock.tick()
	e.f.limiter = newActionLimiter()
	_, err := e.f.HideQuestion(ctx, modUser, qreq(first))
	wantErr(t, err, nil)
	// A hidden question on a closed page is listed as well.
	o := e.open()
	o.Page = 1
	e.setRecord(dal4qnastage.NewOpenKey(testShow), o)
	e.setRecord(dal4qnastage.NewPageKey(testShow, 0), &dbo4qnastage.PageDbo{Entries: []dbo4qnastage.Entry{{ID: "qpage", N: 9, Hidden: true}, {ID: "qshown", N: 8, Text: "Shown?"}}})
	buyer := viewer1
	buyer.FullSignIn = true
	b, hidden, err := e.f.BoostHiddenQuestions(ctx, buyer, buyer.UserID, show.Code)
	wantErr(t, err, nil)
	if b.ViewerID != buyer.UserID || len(hidden) != 2 || hidden[0].ID != first || hidden[1].ID != "qpage" || hidden[1].N != 9 ||
		hidden[1].Target != creditTarget(testShow, "qpage") {
		t.Fatal(b, hidden)
	}
	_, _, err = e.f.BoostHiddenQuestions(ctx, viewer1, viewer1.UserID, show.Code)
	wantErr(t, err, ErrBoostAccountRequired)
	_, _, err = e.f.BoostHiddenQuestions(ctx, buyer, "another", show.Code)
	wantErr(t, err, ErrBoostAccountRequired)
	if _, _, err = e.f.BoostHiddenQuestions(ctx, buyer, buyer.UserID, "X"); err == nil {
		t.Fatal("missing code")
	}
	// Every storage failure is returned, never swallowed.
	for n := 1; ; n++ {
		db := &faultyDB{inner: e.db, failAt: n}
		_, _, err := e.facade(db).BoostHiddenQuestions(ctx, buyer, buyer.UserID, show.Code)
		if db.ops < n {
			wantErr(t, err, nil)
			if n < 4 {
				t.Fatal("too few storage reads", n)
			}
			break
		}
		wantErr(t, err, errFault)
	}
}
