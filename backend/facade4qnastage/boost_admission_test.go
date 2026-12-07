package facade4qnastage

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

func TestAudienceBoostOriginal(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	show := e.createShow()
	id := e.submitAs(viewer1, "boost-target", "What do we know?")
	target := p.CreditTarget{SpaceID: string(testShow.SpaceID), ServiceID: testShow.ShowID, SubjectID: id}
	enrolled := []dal4qnastage.ShowRef{testShow}
	if e.f.BoostEnrolled(target) {
		t.Fatal("enrolled without the host's list")
	}
	e.f.boostRankShows = enrolled
	if !e.f.BoostEnrolled(target) {
		t.Fatal("enrolled show refused")
	}
	check := func(viewer string, release bool, want error) {
		t.Helper()
		err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			return CheckBoostAdmission(ctx, tx, enrolled, viewer, target, release)
		})
		wantErr(t, err, want)
	}
	buyer := viewer2
	buyer.FullSignIn = true
	_, _, err := e.f.BoostTarget(ctx, buyer, "another", "X", id)
	wantErr(t, err, ErrBoostAccountRequired)
	_, _, err = e.f.BoostTarget(ctx, buyer, buyer.UserID, "X", "not-an-id")
	wantErr(t, err, ErrBadRequest)
	_, _, err = e.f.BoostTarget(ctx, buyer, buyer.UserID, "X", id)
	if err == nil {
		t.Fatal("missing original code")
	}
	b, actual, err := e.f.BoostTarget(ctx, buyer, buyer.UserID, show.Code, id)
	if err != nil || actual != target || b.ViewerID != buyer.UserID {
		t.Fatal(b, actual, err)
	}
	check("", false, ErrUnauthenticated)
	check(viewer2.UserID, false, ErrInvalidState)
	e.approve(id)
	check(viewer2.UserID, false, nil)
	check(viewer2.UserID, true, nil)
	// An unenrolled show admits no reservation, but a release still returns credits.
	enrolled = nil
	check(viewer2.UserID, false, ErrInvalidState)
	check(viewer2.UserID, true, nil)
	enrolled = []dal4qnastage.ShowRef{testShow}
	if err := e.present(hostUser, id); err != nil {
		t.Fatal(err)
	}
	check(viewer2.UserID, false, nil) // a free preview keeps the reservation window open
	check(viewer2.UserID, true, nil)
	e.clock.t = friStart
	if _, err := e.f.StartShow(ctx, organiser, testReq); err != nil {
		t.Fatal(err)
	}
	check(viewer2.UserID, true, nil)
	target.SubjectID = "invalid"
	check(viewer2.UserID, false, ErrBadRequest)
}

func TestExplicitLiveHostTake(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	show := e.createShow()
	id := e.submitAs(viewer1, "boosted", "Please take this question")
	e.approve(id)
	req := QuestionByCodeRequest{Code: show.Code, QuestionID: id}
	take := func(c Caller) error { _, err := e.f.TakeQuestionLiveByCode(ctx, c, req); return err }
	wantErr(t, take(hostUser), ErrInvalidState)
	e.f.questionLiveTakes = true
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	e.f.roomMemberAccess = memberReadFunc(func(_ context.Context, tx dal.ReadSession, s dal4qnastage.ShowRef, uid string) (RoomMemberAccess, error) {
		if tx == nil || s != testShow {
			t.Fatal("host authority escaped original transaction")
		}
		if uid == organiser.UserID {
			return RoomMemberAccess{Member: true, Owner: true, ContactID: "owner"}, nil
		}
		return RoomMemberAccess{}, nil
	})
	var revoke bool
	e.f.roomStaffAccess = staffReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, uid string) (RoomStaffAccess, error) {
		if uid == hostUser.UserID && !revoke {
			return RoomStaffAccess{Outsider: true, ContactID: "host", Roles: []string{ParticipantRoleHost}}, nil
		}
		return RoomStaffAccess{}, nil
	})
	wantErr(t, take(hostUser), ErrInvalidState)
	if err := e.present(hostUser, id); err != nil {
		t.Fatal(err)
	}
	original := boostRead(t, e, testShow, id, nil)
	if original.LiveTake != nil || original.PresentedAt == nil {
		t.Fatal(original)
	}
	e.clock.t = friStart
	if _, err := e.f.StartShow(ctx, organiser, testReq); err != nil {
		t.Fatal(err)
	}
	if err := e.present(hostUser, id); err != nil {
		t.Fatal(err)
	}
	if q := boostRead(t, e, testShow, id, nil); q.LiveTake != nil {
		t.Fatal("delayed preview became a take")
	}
	for _, c := range []Caller{organiser, viewer1, modUser} {
		wantErr(t, take(c), ErrForbidden)
	}
	revoke = true
	wantErr(t, take(hostUser), ErrForbidden)
	revoke = false
	board, err := e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || !board.CanTakeLive || board.CurrentTakenLive {
		t.Fatal(board, err)
	}
	originalStaff := e.f.roomStaffAccess
	var reads int
	e.f.roomStaffAccess = staffReadFunc(func(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, uid string) (RoomStaffAccess, error) {
		reads++
		if reads == 1 {
			return originalStaff.ReadRoomStaffAccess(ctx, tx, show, uid)
		}
		return RoomStaffAccess{}, nil
	})
	e.f.db = &retryDB{inner: e.db}
	wantErr(t, take(hostUser), ErrForbidden)
	if reads != 2 || boostRead(t, e, testShow, id, nil).LiveTake != nil {
		t.Fatal("revoked retried transaction committed")
	}
	e.f.db = e.db
	e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, errFault
	})
	wantErr(t, take(hostUser), errFault)
	e.f.roomStaffAccess = originalStaff
	earlier := e.clock.t
	e.clock.t = original.PresentedAt.Add(-time.Minute)
	wantErr(t, take(hostUser), ErrInvalidState)
	e.clock.t = earlier
	q := e.question(id)
	saveText := q.Text
	q.Text = dbo4qnastage.RemovedText
	e.setRecord(questionKey(id), q)
	wantErr(t, take(hostUser), ErrInvalidState)
	q.Text = saveText
	e.setRecord(questionKey(id), q)
	// Fault the underlying original show read after the other required reads.
	for i := 1; i <= 10; i++ {
		fdb := &faultyDB{inner: e.db, failAt: i}
		e.f.db = fdb
		err = take(hostUser)
		if fdb.ops >= i {
			wantErr(t, err, errFault)
		}
		if err == nil {
			break
		}
	}
	e.f.db = e.db
	// An unenrolled show neither offers nor runs a paid take.
	e.f.boostRankShows = nil
	wantErr(t, take(hostUser), ErrInvalidState)
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || board.CanTakeLive || board.CurrentTakenLive {
		t.Fatal(board, err)
	}
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	wantErr(t, take(hostUser), nil)
	board, err = e.f.HostBoardByCode(ctx, hostUser, show.Code)
	if err != nil || !board.CanTakeLive || !board.CurrentTakenLive {
		t.Fatal(board, err)
	}
	malformed := e.question(id)
	savedTake := malformed.LiveTake
	malformed.LiveTake = &dbo4qnastage.QuestionLiveTake{At: savedTake.At, By: ""}
	e.setRecord(questionKey(id), malformed)
	boostRead(t, e, testShow, id, ErrInvalidState)
	malformed.LiveTake = savedTake
	e.setRecord(questionKey(id), malformed)
	first := boostRead(t, e, testShow, id, nil)
	if first.LiveTake == nil || first.LiveTake.By != hostUser.UserID || !first.LiveTake.At.Equal(e.clock.now()) || !first.PresentedAt.Equal(*original.PresentedAt) {
		t.Fatal(first)
	}
	e.clock.tick()
	wantErr(t, take(hostUser), nil)
	target := p.CreditTarget{SpaceID: string(testShow.SpaceID), ServiceID: testShow.ShowID, SubjectID: id}
	for _, release := range []bool{false, true} {
		err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			return CheckBoostAdmission(ctx, tx, []dal4qnastage.ShowRef{testShow}, viewer2.UserID, target, release)
		})
		wantErr(t, err, ErrInvalidState)
	}
	next := e.submitAs(viewer2, "next-live", "Second live take?")
	e.approve(next)
	req.QuestionID = next
	wantErr(t, take(hostUser), nil)
	second := boostRead(t, e, testShow, next, nil)
	if second.LiveTake == nil || !second.LiveTake.At.Equal(*second.PresentedAt) {
		t.Fatal(second)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(ctx, modUser, qreq(id)); err != nil {
		t.Fatal(err)
	}
	if q := boostRead(t, e, testShow, id, nil); q.LiveTake == nil || *q.LiveTake != *first.LiveTake {
		t.Fatalf("lost or replaced original take: %+v", q)
	}
}

type testQuestionSettlement struct {
	shows              []dal4qnastage.ShowRef
	targets            []p.CreditTarget
	listErr, settleErr error
}

func (s *testQuestionSettlement) Shows(context.Context) ([]dal4qnastage.ShowRef, error) {
	return s.shows, s.listErr
}
func (s *testQuestionSettlement) Settle(_ context.Context, target p.CreditTarget) error {
	s.targets = append(s.targets, target)
	return s.settleErr
}

func TestRecoverOriginalLiveTake(t *testing.T) {
	ctx := t.Context()
	e := datingEnv(t)
	show := e.createShow()
	id := e.submitAs(viewer1, "first-live", "First live?")
	e.approve(id)
	e.clock.t = friStart
	_, err := e.f.StartShow(ctx, organiser, testReq)
	wantErr(t, err, nil)
	e.f.questionLiveTakes = true
	e.f.boostRankShows = []dal4qnastage.ShowRef{testShow}
	e.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "host", Roles: []string{ParticipantRoleHost}}, nil
	})
	settlement := &testQuestionSettlement{shows: []dal4qnastage.ShowRef{testShow}, settleErr: errFault}
	e.f.takeSettlement = settlement
	_, err = e.f.TakeQuestionLiveByCode(ctx, hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: id})
	// The take is committed: a settlement failure is logged, not the host's.
	wantErr(t, err, nil)
	if len(settlement.targets) != 1 {
		t.Fatal(settlement.targets)
	}
	first := boostRead(t, e, testShow, id, nil).LiveTake
	if first == nil || first.By != hostUser.UserID {
		t.Fatal(first)
	}
	// Isolated worker restart, a later Hide and End leave the original recoverable.
	e.clock.tick()
	_, err = e.f.HideQuestion(ctx, modUser, qreq(id))
	wantErr(t, err, nil)
	_, err = e.f.EndShow(ctx, organiser, testShow)
	wantErr(t, err, nil)
	for n := 0; n < 2*takeQuestionPageSize; n++ {
		qid := questionID("different", strconv.Itoa(n))
		// A due marker without a take is read (a full page) and skipped.
		e.setRecord(questionKey(qid), &dbo4qnastage.QuestionDbo{Text: "Ordinary?", Status: dbo4qnastage.QuestionApproved, SettlementDue: n%2 == 0})
	}
	foreign := testShow
	foreign.SpaceID = "other"
	e.setRecord(dal4qnastage.NewQuestionKey(foreign, id), &dbo4qnastage.QuestionDbo{Text: "Original?", LiveTake: first, SettlementDue: true})
	if q := e.question(id); !q.SettlementDue {
		t.Fatal("a failed settlement cleared the due marker")
	}
	worker := e.facade(e.db)
	wantErr(t, worker.RecoverQuestionTakes(ctx), nil)
	worker.takeSettlement = settlement
	// An unenrolled show is not swept, even if the settlement port lists it.
	wantErr(t, worker.RecoverQuestionTakes(ctx), nil)
	if len(settlement.targets) != 1 {
		t.Fatal("unenrolled show settled", settlement.targets)
	}
	worker.boostRankShows = []dal4qnastage.ShowRef{testShow, foreign}
	settlement.settleErr = nil
	// A marker write that fails after Settle leaves the take due: settled again, idempotently.
	worker.db = &faultyDB{inner: e.db, failAt: 2}
	wantErr(t, worker.RecoverQuestionTakes(ctx), errFault)
	worker.db = e.db
	for i := 0; i < 3; i++ {
		wantErr(t, worker.RecoverQuestionTakes(ctx), nil)
	}
	// The first successful settlement clears the marker: later sweeps never settle it again.
	if len(settlement.targets) != 3 || e.question(id).SettlementDue {
		t.Fatal(settlement.targets)
	}
	for _, q := range settlement.targets {
		if q != creditTarget(testShow, id) {
			t.Fatal(q)
		}
	}
	invalid := dal4qnastage.ShowRef{}
	due := e.question(id)
	due.SettlementDue = true
	e.setRecord(questionKey(id), due)
	settlement.shows = []dal4qnastage.ShowRef{invalid, testShow}
	wantErr(t, worker.RecoverQuestionTakes(ctx), ErrBadRequest)
	if len(settlement.targets) != 4 {
		t.Fatal("valid show dropped", settlement.targets)
	}
	settlement.shows = []dal4qnastage.ShowRef{testShow}
	e.setRecord(dal4qnastage.NewQuestionKey(testShow, "bad-old-key"), &dbo4qnastage.QuestionDbo{Text: "Original?", LiveTake: first, SettlementDue: true})
	wantErr(t, worker.RecoverQuestionTakes(ctx), ErrInvalidState)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	wantErr(t, worker.RecoverQuestionTakes(canceled), context.Canceled)
	settlement.listErr = errFault
	wantErr(t, worker.RecoverQuestionTakes(ctx), errFault)
	settlement.listErr = nil
	worker.db = &faultyDB{inner: e.db, failAt: 1}
	wantErr(t, worker.RecoverQuestionTakes(ctx), errFault)
}

func TestConcurrentFirstHostTake(t *testing.T) {
	e := datingEnv(t)
	show := e.createShow()
	id := e.submitAs(viewer1, "concurrent", "Two live hosts?")
	e.approve(id)
	e.clock.t = friStart
	_, err := e.f.StartShow(t.Context(), organiser, testReq)
	wantErr(t, err, nil)
	d := newMeetingDB(e.db, questionKey(id))
	fs := e.raceFacades(d)
	callers := []Caller{hostUser, organiser}
	var errs [2]error
	var wg sync.WaitGroup
	for i, f := range fs {
		f.questionLiveTakes = true
		f.boostRankShows = []dal4qnastage.ShowRef{testShow}
		f.roles = defaultRoles()
		f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
			return RoomMemberAccess{}, nil
		})
		f.roomStaffAccess = staffReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, uid string) (RoomStaffAccess, error) {
			return RoomStaffAccess{Outsider: true, ContactID: uid, Roles: []string{ParticipantRoleHost}}, nil
		})
		wg.Go(func() {
			_, errs[i] = f.TakeQuestionLiveByCode(t.Context(), callers[i], QuestionByCodeRequest{Code: show.Code, QuestionID: id})
		})
	}
	wg.Wait()
	for _, err := range errs {
		wantErr(t, err, nil)
	}
	q := boostRead(t, e, testShow, id, nil)
	if q.LiveTake == nil || (q.LiveTake.By != hostUser.UserID && q.LiveTake.By != organiser.UserID) || !q.LiveTake.At.Equal(*q.PresentedAt) || d.attempts.Load() < 3 || d.timedOut.Load() {
		t.Fatalf("take=%+v attempts=%d", q.LiveTake, d.attempts.Load())
	}
}
