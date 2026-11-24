// Copyright (c) 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
)

func TestPreparedCallInExpiryBoundaries(t *testing.T) {
	for _, mode := range []string{"nil-tx", "invalid-show", "nil-turn", "invalid-user", "invalid-prompt", "zero-time", "zero-deadline", "early", "unconfigured", "missing-show", "stale-stage", "read-error", "proof-forged", "proof-read-error", "proof-stale", "prepare-error", "apply-error", "role-error", "nil-role", "bad-stage", "stage-error", "success", "identity-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			e, turns, roles, _ := acceptedEnv(t)
			e.clock.t = turns.turn.EndsAt
			expected, _ := turns.Read(t.Context(), e.db, testShow)
			ref := testShow
			at := e.clock.t
			switch mode {
			case "invalid-show":
				ref.SpaceID = ""
			case "nil-turn":
				expected.Turn = nil
			case "invalid-user":
				expected = cloneCallInTurnStage(expected)
				expected.Turn.UserID = "/bad"
			case "invalid-prompt":
				expected = cloneCallInTurnStage(expected)
				expected.Turn.PromptID = "/bad"
			case "zero-time":
				at = time.Time{}
			case "zero-deadline":
				expected = cloneCallInTurnStage(expected)
				expected.Turn.EndsAt = time.Time{}
			case "early":
				at = at.Add(-time.Nanosecond)
			case "unconfigured":
				e.f.callInTurns = nil
			case "missing-show":
				ref.ShowID = "missing"
			case "stale-stage":
				expected.By = "changed"
			case "read-error":
				turns.p.readErr = errFault
			case "proof-forged":
				roles.forgedProof = true
			case "proof-read-error":
				roles.beforeProof = func() { turns.p.readErr = errFault }
			case "proof-stale":
				roles.beforeProof = func() { turns.onAir = append(turns.onAir, "other") }
			case "prepare-error":
				roles.prepareErr = errFault
			case "apply-error":
				turns.applyErr = errFault
			case "role-error":
				roles.applyErr = errFault
			case "nil-role":
				roles.nilWrite = true
			case "bad-stage":
				turns.bad = true
			case "stage-error":
				turns.prepareErr = errFault
			case "identity-unavailable":
				roles.unavailable = true
			}
			var prepared CallInExpiryWrite
			err := e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if mode == "nil-tx" {
					tx = nil
				}
				var err error
				prepared, err = e.f.PrepareCallInTurnExpiryInTx(ctx, tx, ref, expected, at)
				if err != nil {
					return err
				}
				original := cloneCallInTurnStage(prepared.Stage)
				if len(prepared.Stage.OnAir) > 0 {
					prepared.Stage.OnAir[0] = "changed-result"
				}
				first := prepared.Apply(ctx)
				second := prepared.Apply(ctx)
				if !errors.Is(second, first) {
					t.Fatal("apply result changed", first, second)
				}
				if first == nil && (!reflect.DeepEqual(turns.onAir, original.OnAir) || turns.turn != nil) {
					t.Fatal("result mutation escaped into write")
				}
				return first
			})
			wantSuccess := mode == "success" || mode == "identity-unavailable"
			if (err == nil) != wantSuccess {
				t.Fatal(mode, err)
			}
			if wantSuccess && prepared.CleanupPending != (mode == "identity-unavailable") {
				t.Fatal(prepared)
			}
		})
	}
}

func TestCloneCallInExpiryStage(t *testing.T) {
	at := time.Now()
	st := CallInTurnStage{CallInStage: CallInStage{Prompt: &CallInRoomPrompt{ExtendedAt: &at}}, OnAir: []string{"one"}, Turn: &CallInRoomTurn{UserID: "one"}}
	cp := cloneCallInTurnStage(st)
	cp.OnAir[0] = "two"
	cp.Prompt.ExtendedAt = &time.Time{}
	cp.Turn.UserID = "two"
	if st.OnAir[0] != "one" || st.Turn.UserID != "one" || !st.Prompt.ExtendedAt.Equal(at) {
		t.Fatal("not detached")
	}
}
