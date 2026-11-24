package facade4amastage

import (
	"context"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
)

// plant writes a field no struct knows onto every existing record the
// snapshot reads, and returns the keys it planted on.
func (e *env) plant() []*record.Key {
	e.t.Helper()
	var keys []*record.Key
	for _, k := range e.snapshotKeys() {
		if !exists(e.t, e.db, k) {
			continue
		}
		if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, k, []update.Update{update.ByFieldName("zzFuture", "keep me")})
		}); err != nil {
			e.t.Fatalf("plant on %s: %v", k, err)
		}
		keys = append(keys, k)
	}
	return keys
}

// Every step changes only the fields it owns: a field it does not know, on
// any record, is still there byte for byte afterwards. A field update turned
// back into a whole-record write would drop it.
func TestEveryStepPreservesFieldsItDoesNotKnow(t *testing.T) {
	ctx := context.Background()
	var ids []string
	var waiting string
	setup := func(e *env) {
		e.createShow()
		ids = e.approvedQuestions(4)
		waiting = e.submitAs(viewer1, "w", "Waiting?")
		e.submitAs(viewer2, "w2", "Also waiting?")
		if _, err := e.vote(viewer2, ids[0]); err != nil {
			e.t.Fatal(err)
		}
		if err := e.present(hostUser, ids[1]); err != nil {
			e.t.Fatal(err)
		}
	}
	for _, step := range []struct {
		name string
		run  func(e *env) error
	}{
		{"T1 submit, existing person", func(e *env) error {
			_, err := e.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{Show: testShow, RequestID: "x", Text: "More?", DisplayName: "V"})
			return err
		}},
		{"T2 vote, existing person and tally", func(e *env) error {
			_, err := e.f.Vote(ctx, viewer2, VoteRequest{Show: testShow, QuestionID: ids[2]})
			return err
		}},
		{"T3 approve", func(e *env) error { _, err := e.f.ApproveQuestion(ctx, modUser, qreq(waiting)); return err }},
		{"T4 reject", func(e *env) error { _, err := e.f.RejectQuestion(ctx, modUser, qreq(waiting)); return err }},
		{"T4b hide", func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[2])); return err }},
		{"T4c remove, public", func(e *env) error {
			_, err := e.f.RemoveOwnQuestion(ctx, Caller{UserID: "u_003"}, qreq(ids[3]))
			return err
		}},
		{"T4c remove, waiting", func(e *env) error { _, err := e.f.RemoveOwnQuestion(ctx, viewer1, qreq(waiting)); return err }},
		{"T4b hide on air", func(e *env) error { _, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1])); return err }},
		{"T5 present over the question on air", func(e *env) error { _, err := e.f.PresentQuestion(ctx, hostUser, qreq(ids[2])); return err }},
		{"T5 reopen", func(e *env) error {
			if _, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"}); err != nil {
				return err
			}
			e.clock.tick()
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "open"})
			return err
		}},
		{"T5 finish", func(e *env) error { _, err := e.f.FinishQuestion(ctx, hostUser, qreq(ids[1])); return err }},
		{"T5 pause", func(e *env) error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "paused"})
			return err
		}},
		{"T5 close", func(e *env) error {
			_, err := e.f.SetSubmissions(ctx, hostUser, SetSubmissionsRequest{Show: testShow, Rev: e.rev(), Submissions: "closed"})
			return err
		}},
		{"T4b hide on air after End", func(e *env) error {
			e.goLive()
			if _, err := e.f.EndShow(ctx, hostUser, testShow); err != nil {
				return err
			}
			e.clock.tick()
			_, err := e.f.HideQuestion(ctx, modUser, qreq(ids[1]))
			return err
		}},
		{"T7 end, then the count", func(e *env) error {
			e.goLive()
			if _, err := e.f.EndShow(ctx, hostUser, testShow); err != nil {
				return err
			}
			e.clock.t = e.clock.t.Add(countWait)
			_, err := e.f.CountUsage(ctx, testShow)
			return err
		}},
	} {
		t.Run(step.name, func(t *testing.T) {
			e := newEnv(t)
			setup(e)
			keys := e.plant()
			if len(keys) < 10 {
				t.Fatalf("planted on %d records only", len(keys))
			}
			e.clock.tick()
			if err := step.run(e); err != nil {
				t.Fatal(err)
			}
			for _, k := range keys {
				if got := raw(t, e.db, k); !strings.Contains(got, `"zzFuture":"keep me"`) {
					t.Fatalf("%s lost a field it does not know: %s", k, got)
				}
			}
		})
	}
	// Present, on a show with nothing on air.
	t.Run("T5 present", func(t *testing.T) {
		e := newEnv(t)
		e.createShow()
		ids := e.approvedQuestions(1)
		keys := e.plant()
		if err := e.present(hostUser, ids[0]); err != nil {
			t.Fatal(err)
		}
		for _, k := range keys {
			if got := raw(t, e.db, k); !strings.Contains(got, `"zzFuture":"keep me"`) {
				t.Fatalf("%s lost a field it does not know: %s", k, got)
			}
		}
	})
}
