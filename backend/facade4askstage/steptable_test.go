package facade4askstage

import (
	"context"
	"testing"
)

// TestStepTable checks Appendix T's step table ("Bumps?"), one subtest per
// row this slice builds: a bump raises open.v by one and writes the stamp's
// v to the same number (S1); a hide or removal also sets removedAt to it; a
// row that does not bump leaves both versions alone.
//
// Rows not built, so not tested here: T8-T11, T12, T13, T14, T15, T16 and
// going live (docs/slice2-plan.md, section 2).
func TestStepTable(t *testing.T) {
	ctx := context.Background()
	var ids []string
	showOnly := func(e *env) { e.createShow() }
	pending := func(e *env) { e.createShow(); ids = []string{e.submitAs(viewer1, "r", "Why?")} }
	approved := func(n int) func(e *env) {
		return func(e *env) { e.createShow(); ids = e.approvedQuestions(n) }
	}
	approvedThenWaiting := func(n int) func(e *env) {
		return func(e *env) { approved(n)(e); ids = append(ids, e.submitAs(viewer1, "r", "Why?")) }
	}
	last := func() string { return ids[len(ids)-1] }
	onAir := func(n int) func(e *env) {
		return func(e *env) {
			approved(n)(e)
			if err := e.present(hostUser, ids[0]); err != nil {
				e.t.Fatal(err)
			}
		}
	}

	for _, row := range []struct {
		step    string
		setup   func(e *env)
		run     func(e *env) error
		bumps   bool
		removal bool
	}{
		{"T1 submit", showOnly, func(e *env) error {
			_, err := e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "r", Text: "Why?", DisplayName: "V"})
			return err
		}, false, false},
		{"T2 vote", approved(1), func(e *env) error { _, err := e.vote(viewer2, ids[0]); return err }, false, false},
		{"T3 approve", pending, func(e *env) error { _, err := e.f.ApproveQuestion(ctx, modUser, qreq(last())); return err }, true, false},
		{"T3 approve with page rollover", approvedThenWaiting(99), func(e *env) error { _, err := e.f.ApproveQuestion(ctx, modUser, qreq(last())); return err }, true, false},
		{"T4 reject", pending, func(e *env) error { _, err := e.f.RejectQuestion(ctx, modUser, qreq(last())); return err }, false, false},
		{"T4b hide", approved(1), func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }, true, true},
		{"T4b hide on a closed page", approved(101), func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }, true, true},
		{"T4c remove at the author's request", approved(1), func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
			return err
		}, true, true},
		{"T4c remove a waiting question", pending, func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(last()))
			return err
		}, false, false},
		{"T4c repeated on a withdrawn question", func(e *env) {
			pending(e)
			e.withdraw(viewer1, last())
		}, func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(last()))
			return err
		}, false, false},
		{"T4b hide on air", onAir(2), func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }, true, true},
		{"T4b hide on air, on a closed page", onAir(101), func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }, true, true},
		{"T4b hide an answered question", func(e *env) {
			onAir(2)(e)
			if err := e.finish(hostUser, ids[0]); err != nil {
				e.t.Fatal(err)
			}
		}, func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0])); return err }, true, true},
		{"T5 present", approved(1), func(e *env) error { _, err := e.f.PresentQuestion(ctx, hostUser, qreq(ids[0])); return err }, true, false},
		{"T5 present over the question on air: one bump", onAir(2), func(e *env) error {
			_, err := e.f.PresentQuestion(ctx, hostUser, qreq(ids[1]))
			return err
		}, true, false},
		{"T5 reopen", func(e *env) {
			e.createShow()
			if err := e.submissions(hostUser, "paused"); err != nil {
				e.t.Fatal(err)
			}
		}, func(e *env) error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "open"})
			return err
		}, true, false},
		{"T5 finish", func(e *env) {
			approved(1)(e)
			if err := e.present(hostUser, ids[0]); err != nil {
				e.t.Fatal(err)
			}
		}, func(e *env) error {
			_, err := e.f.FinishQuestion(ctx, hostUser, qreq(ids[0]))
			return err
		}, true, false},
		{"T5 pause", showOnly, func(e *env) error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"})
			return err
		}, true, false},
		{"T5 close", showOnly, func(e *env) error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "closed"})
			return err
		}, true, false},
		{"T7 end", func(e *env) { approved(1)(e); e.goLive() }, func(e *env) error { _, err := e.f.EndShow(ctx, hostUser, testShow); return err }, true, false},
		{"the count", func(e *env) { approved(1)(e); e.endShow(); e.clock.t = e.clock.t.Add(countWait) }, func(e *env) error {
			_, err := e.f.CountUsage(ctx, testShow)
			return err
		}, true, false},
		{"T6 live from 60 s after End: the count, in the background", func(e *env) { approved(1)(e); e.endShow(); e.clock.t = e.clock.t.Add(countWait) }, func(e *env) error {
			_, err := e.f.Live(ctx, testShow)
			e.f.counts.wg.Wait()
			return err
		}, true, false},
		{"T4c remove after End", func(e *env) { approved(1)(e); e.endShow() }, func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
			return err
		}, true, true},
		{"T4c remove after the count", func(e *env) {
			approved(1)(e)
			e.endShow()
			e.clock.t = e.clock.t.Add(countWait)
			if _, err := e.f.CountUsage(ctx, testShow); err != nil {
				e.t.Fatal(err)
			}
		}, func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_000"}, qreq(ids[0]))
			return err
		}, true, true},
		{"T4b hide after End (the owner, 2026-11-15)", func(e *env) { approved(1)(e); e.endShow() }, func(e *env) error {
			_, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, true, true},
		{"T4b hide after the count", func(e *env) {
			approved(1)(e)
			e.endShow()
			e.clock.t = e.clock.t.Add(countWait)
			if _, err := e.f.CountUsage(ctx, testShow); err != nil {
				e.t.Fatal(err)
			}
		}, func(e *env) error {
			_, err := e.f.HideQuestion(ctx, modUser, qreq(ids[0]))
			return err
		}, true, true},
		{"T7 repeated", func(e *env) { approved(1)(e); e.endShow() }, func(e *env) error { _, err := e.f.EndShow(ctx, hostUser, testShow); return err }, false, false},
		{"T6 live", approved(1), func(e *env) error { _, err := e.f.Live(ctx, testShow); return err }, false, false},
		{"T6b list", approved(1), func(e *env) error { _, err := e.f.List(ctx, testShow, 0); return err }, false, false},
		{"T6c page", approved(100), func(e *env) error { _, err := e.f.Page(ctx, testShow, 0, 0); return err }, false, false},
	} {
		t.Run(row.step, func(t *testing.T) {
			e := newEnv(t)
			row.setup(e)
			before, stampBefore := e.open(), e.stamp()
			if stampBefore.V != before.V {
				t.Fatalf("before: stamp v %d != open v %d", stampBefore.V, before.V)
			}
			e.clock.tick()
			if err := row.run(e); err != nil {
				t.Fatal(err)
			}
			after, stampAfter := e.open(), e.stamp()
			want := before.V
			if row.bumps {
				want++
			}
			if after.V != want || stampAfter.V != want {
				t.Fatalf("open v %d -> %d, stamp v %d -> %d; want %d (bumps: %v)", before.V, after.V, stampBefore.V, stampAfter.V, want, row.bumps)
			}
			wantRemovedAt := before.RemovedAt
			if row.removal {
				wantRemovedAt = want
			}
			if after.RemovedAt != wantRemovedAt || stampAfter.RemovedAt != wantRemovedAt {
				t.Fatalf("removedAt: open %d, stamp %d; want %d", after.RemovedAt, stampAfter.RemovedAt, wantRemovedAt)
			}
		})
	}

	t.Run("T0 create", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		if o, b := e.open(), e.stamp(); o.V != 0 || b.V != 0 || o.RemovedAt != 0 || b.RemovedAt != 0 {
			t.Fatalf("T0 created open v %d, stamp v %d; want both at 0", o.V, b.V)
		}
	})
}
