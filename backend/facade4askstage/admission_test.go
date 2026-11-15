package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

var errDiscardAttempt = errors.New("attempt discarded, as a contention retry would")

// retryOnceDB runs the first read-write transaction's worker, discards that
// attempt as Firestore does when a record it read changed, calls between, and
// then runs the worker again: the transaction's own retry. Later
// transactions pass straight through.
type retryOnceDB struct {
	inner   dal.TransactionCoordinator
	armed   bool
	between func()
}

func (d *retryOnceDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	if !d.armed {
		return d.inner.RunReadwriteTransaction(ctx, f, options...)
	}
	d.armed = false
	err := d.inner.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := f(ctx, tx); err != nil {
			return err
		}
		return errDiscardAttempt
	}, options...)
	if !errors.Is(err, errDiscardAttempt) {
		return err
	}
	d.between()
	return d.inner.RunReadwriteTransaction(ctx, f, options...)
}

func (d *retryOnceDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, f, options...)
}

// TestAdmission_TransactionRetryIsNotRefused is the slice 1 review's case,
// for every step that keeps the one-a-second limit: call A is admitted, the
// same person's other action is admitted 1.1 s later, and A's transaction
// is retried at 1.2 s. A was admitted, so its retry must not be "too fast";
// every other check runs again on the retry.
func TestAdmission_TransactionRetryIsNotRefused(t *testing.T) {
	ctx := context.Background()
	otherShow := dal4askstage.ShowRef{SpaceID: testShow.SpaceID, HappeningID: "hpOther"}
	var ids []string
	approved := func(n int) func(e *env) {
		return func(e *env) { e.createShow(); ids = e.approvedQuestions(n) }
	}
	waiting := func(e *env) {
		e.createShow()
		ids = []string{e.submitAs(viewer1, "r1", "One?"), e.submitAs(viewer2, "r2", "Two?")}
	}
	onAir := func(e *env) {
		approved(2)(e)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	hideOffAir := func(f *Facade) error {
		_, err := f.HideQuestion(ctx, hostUser, qreq(ids[0]))
		return err
	}
	pause := func(f *Facade) error {
		_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: revOf(f), Submissions: "paused"})
		return err
	}
	for _, row := range []struct {
		step  string
		setup func(e *env)
		call  func(f *Facade) error // A
		other func(f *Facade) error // the same person's action admitted in between
	}{
		{"T0 create", func(e *env) {}, func(f *Facade) error {
			_, err := f.CreateShow(ctx, organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 120})
			return err
		}, func(f *Facade) error {
			_, err := f.CreateShow(ctx, organiser, CreateShowRequest{Show: otherShow, Counters: 10, CallerSeconds: 120})
			return err
		}},
		{"T1 submit", func(e *env) { e.createShow() }, func(f *Facade) error {
			_, err := f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "a", Text: "A?", DisplayName: "V"})
			return err
		}, func(f *Facade) error {
			_, err := f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "b", Text: "B?", DisplayName: "V"})
			return err
		}},
		{"T2 vote", approved(2), func(f *Facade) error {
			_, err := f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[0]})
			return err
		}, func(f *Facade) error {
			_, err := f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[1]})
			return err
		}},
		{"T3 approve", waiting, func(f *Facade) error {
			_, err := f.ApproveQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, func(f *Facade) error {
			_, err := f.ApproveQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
		{"T4 reject", waiting, func(f *Facade) error {
			_, err := f.RejectQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, func(f *Facade) error {
			_, err := f.RejectQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
		{"T4b hide", approved(2), func(f *Facade) error {
			_, err := f.HideQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, func(f *Facade) error {
			_, err := f.HideQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
		{"T4c remove, the same question removed again in between", approved(1), func(f *Facade) error {
			_, err := f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
			return err
		}, func(f *Facade) error {
			_, err := f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
			return err
		}},
		{"T5 present", approved(2), func(f *Facade) error {
			_, err := f.PresentQuestion(ctx, hostUser, qreq(ids[0]))
			return err
		}, pause},
		{"T5 finish", onAir, func(f *Facade) error {
			_, err := f.FinishQuestion(ctx, hostUser, qreq(ids[0]))
			return err
		}, pause},
		// The other action leaves the controls revision alone (a hide off
		// air): one that moves it refuses the retry as stale, by design.
		{"T5 pause", approved(1), pause, hideOffAir},
		{"T5 reopen", func(e *env) {
			approved(1)(e)
			if err := e.submissions(hostUser, "paused"); err != nil {
				e.t.Fatal(err)
			}
		}, func(f *Facade) error {
			_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: revOf(f), Submissions: "open"})
			return err
		}, hideOffAir},
		{"T5 present over the question on air", onAir, func(f *Facade) error {
			_, err := f.PresentQuestion(ctx, hostUser, qreq(ids[1]))
			return err
		}, pause},
		{"T4b hide on air", onAir, func(f *Facade) error {
			_, err := f.HideQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, func(f *Facade) error {
			_, err := f.HideQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
		{"T7 end", func(e *env) { approved(1)(e); e.goLive() }, func(f *Facade) error {
			_, err := f.EndShow(ctx, hostUser, testShow)
			return err
		}, func(f *Facade) error {
			_, err := f.PresentQuestion(ctx, hostUser, qreq(ids[0]))
			return err
		}},
	} {
		t.Run(row.step, func(t *testing.T) {
			e := newEnv(t)
			row.setup(e)
			e.clock.tick()
			db := &retryOnceDB{inner: e.db, armed: true}
			f := e.facade(db)
			db.between = func() {
				e.clock.t = e.clock.t.Add(1100 * time.Millisecond)
				if err := row.other(f); err != nil {
					t.Fatalf("the other action: %v", err)
				}
				e.clock.t = e.clock.t.Add(100 * time.Millisecond)
			}
			if err := row.call(f); err != nil {
				t.Fatalf("the retried call: %v", err)
			}
			if db.armed {
				t.Fatal("the call ran no read-write transaction")
			}
		})
	}
}

// TestAdmission_ASecondCallIsStillLimited: remembering an admission is per
// call. A second call within the second is still refused.
func TestAdmission_ASecondCallIsStillLimited(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	ids := e.approvedQuestions(2)
	e.clock.tick()
	if _, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[0])); err != nil {
		t.Fatal(err)
	}
	_, err := e.f.HideQuestion(context.Background(), modUser, qreq(ids[1]))
	wantErr(t, err, ErrTooFast)
}

// countingRoles answers like defaultRoles and counts the checks.
type countingRoles struct {
	fakeRoles
	checks int
}

func (r *countingRoles) ParticipantRoles(ctx context.Context, space coretypes.SpaceID, happening, userID string) ([]string, error) {
	r.checks++
	return r.fakeRoles.ParticipantRoles(ctx, space, happening, userID)
}

// The review of askstage#5: remembering the admission skips only the limit.
// A Calendarius role removed between two attempts of a staff step's
// transaction refuses the retry (ErrForbidden), and nothing is written.
// (Space roles come with the caller and cannot change within a call.)
func TestAdmission_ARoleRemovedBetweenAttemptsRefusesTheRetry(t *testing.T) {
	ctx := context.Background()
	var ids []string
	approved := func(n int) func(e *env) {
		return func(e *env) { e.createShow(); ids = e.approvedQuestions(n) }
	}
	waiting := func(e *env) {
		e.createShow()
		ids = []string{e.submitAs(viewer1, "r1", "One?")}
	}
	onAir := func(e *env) {
		approved(1)(e)
		if err := e.present(hostUser, ids[0]); err != nil {
			e.t.Fatal(err)
		}
	}
	for _, row := range []struct {
		step  string
		user  Caller
		setup func(e *env)
		call  func(f *Facade) error
	}{
		{"T3 approve", modUser, waiting, func(f *Facade) error { _, err := f.ApproveQuestion(ctx, modUser, qreq(ids[0])); return err }},
		{"T4 reject", modUser, waiting, func(f *Facade) error { _, err := f.RejectQuestion(ctx, modUser, qreq(ids[0])); return err }},
		{"T4b hide", modUser, approved(1), func(f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }},
		{"T5 present", hostUser, approved(1), func(f *Facade) error { _, err := f.PresentQuestion(ctx, hostUser, qreq(ids[0])); return err }},
		{"T5 finish", hostUser, onAir, func(f *Facade) error { _, err := f.FinishQuestion(ctx, hostUser, qreq(ids[0])); return err }},
		{"T5 pause", hostUser, approved(1), func(f *Facade) error {
			_, err := f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: revOf(f), Submissions: "paused"})
			return err
		}},
		{"T4b hide on air", modUser, onAir, func(f *Facade) error { _, err := f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }},
		{"T7 end", hostUser, func(e *env) { approved(1)(e); e.goLive() }, func(f *Facade) error { _, err := f.EndShow(ctx, hostUser, testShow); return err }},
	} {
		t.Run(row.step, func(t *testing.T) {
			e := newEnv(t)
			row.setup(e)
			e.clock.tick()
			before := e.snapshot()
			db := &retryOnceDB{inner: e.db, armed: true}
			f := e.facade(db)
			roles := &countingRoles{fakeRoles: defaultRoles()}
			f.roles = roles
			db.between = func() { delete(roles.roles, row.user.UserID) }
			wantErr(t, row.call(f), ErrForbidden)
			if roles.checks != 2 {
				t.Fatalf("%d role checks; want 2 (before the transaction, and on the retry)", roles.checks)
			}
			after := e.snapshot()
			for k, v := range before {
				if after[k] != v {
					t.Fatalf("the refused retry wrote %s", k)
				}
			}
		})
	}
}

// A4, a surviving mutant of askstage#5: the retry's role check uses the
// step's own level. A host who is also a contributor of the Space is
// demoted to moderator between two attempts: every host step refuses the
// retry and writes nothing; a moderator step still finishes.
func TestAdmission_AHostDemotedToModeratorBetweenAttempts(t *testing.T) {
	ctx := context.Background()
	host := Caller{UserID: "u_host2", SpaceID: testShow.SpaceID, SpaceRoles: []string{SpaceRoleContributor}}
	var ids []string
	approved := func(n int) func(e *env) {
		return func(e *env) { e.createShow(); ids = e.approvedQuestions(n) }
	}
	onAir := func(e *env) {
		approved(2)(e)
		if _, err := e.f.PresentQuestion(ctx, organiser, qreq(ids[0])); err != nil {
			e.t.Fatal(err)
		}
	}
	paused := func(e *env) {
		approved(1)(e)
		e.clock.tick()
		if _, err := e.f.SetSubmissions(ctx, organiser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"}); err != nil {
			e.t.Fatal(err)
		}
	}
	submissions := func(state string) func(f *Facade) error {
		return func(f *Facade) error {
			_, err := f.SetSubmissions(ctx, host, SetSubmissionsRequest{Show: testShow, Rev: revOf(f), Submissions: state})
			return err
		}
	}
	for _, row := range []struct {
		step    string
		setup   func(e *env)
		call    func(f *Facade) error
		refused bool
	}{
		{"T5 present", approved(1), func(f *Facade) error { _, err := f.PresentQuestion(ctx, host, qreq(ids[0])); return err }, true},
		{"T5 present over the question on air", onAir, func(f *Facade) error { _, err := f.PresentQuestion(ctx, host, qreq(ids[1])); return err }, true},
		{"T5 finish", onAir, func(f *Facade) error { _, err := f.FinishQuestion(ctx, host, qreq(ids[0])); return err }, true},
		{"T5 pause", approved(1), submissions("paused"), true},
		{"T5 reopen", paused, submissions("open"), true},
		{"T5 close", approved(1), submissions("closed"), true},
		{"T7 end", func(e *env) { approved(1)(e); e.goLive() }, func(f *Facade) error { _, err := f.EndShow(ctx, host, testShow); return err }, true},
		{"T4b hide, a moderator step", onAir, func(f *Facade) error { _, err := f.HideQuestion(ctx, host, qreq(ids[0])); return err }, false},
	} {
		t.Run(row.step, func(t *testing.T) {
			e := newEnv(t)
			row.setup(e)
			e.clock.tick()
			before := e.snapshot()
			db := &retryOnceDB{inner: e.db, armed: true}
			f := e.facade(db)
			roles := &countingRoles{fakeRoles: fakeRoles{roles: map[string][]string{host.UserID: {ParticipantRoleHost}}}}
			f.roles = roles
			db.between = func() { roles.roles[host.UserID] = []string{ParticipantRoleModerator} }
			err := row.call(f)
			if roles.checks != 2 {
				t.Fatalf("%d role checks; want 2", roles.checks)
			}
			if !row.refused {
				if err != nil {
					t.Fatalf("a moderator step after the demotion: %v", err)
				}
				return
			}
			wantErr(t, err, ErrForbidden)
			if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
				t.Fatal("the refused retry wrote")
			}
		})
	}
}
