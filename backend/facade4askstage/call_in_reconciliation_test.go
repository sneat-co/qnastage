package facade4askstage

import (
	"context"
	"testing"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/stretchr/testify/require"
)

func TestAcceptReconcilesExpiredPriorTurn(t *testing.T) {
	for _, mode := range []string{"accept queued caller", "missing prior identity", "failed prior cleanup", "replacement after cleanup"} {
		t.Run(mode, func(t *testing.T) {
			e, turns, roles, prior := acceptedEnv(t)
			e.clock.t = turns.turn.EndsAt
			qid := e.submitAs(viewer2, "second-question", "Next caller?")
			e.approve(qid)
			e.clock.tick()
			_, err := e.f.OfferCallInByCode(t.Context(), viewer2, OfferCallInRequest{Code: prior.Code, QuestionID: qid, RequestID: "second-offer", Wording: e.f.callInWording})
			require.NoError(t, err)
			e.clock.tick()
			req := CallInPromptRequest{Code: prior.Code, PromptID: "next-prompt", QuestionID: qid, Rev: turns.p.st.Rev}
			prompt, err := e.f.PromptCallInByCode(t.Context(), hostUser, req)
			require.NoError(t, err)
			req.Rev = prompt.StageRev
			e.clock.tick()
			switch mode {
			case "missing prior identity":
				roles.unavailable = true
			case "failed prior cleanup":
				roles.prepareErr = errFault
			case "replacement after cleanup":
				// A concurrent stage observation at the revision returned by
				// cleanup must not trigger a second automatic reconciliation.
				e.f.videoInvalidated = func(context.Context, dal4askstage.ShowRef) {
					turns.turn = &CallInRoomTurn{UserID: "replacement", PromptID: "replacement-prompt", EndsAt: e.clock.t}
				}
			}
			answer, err := e.f.AcceptCallInByCode(t.Context(), viewer2, req)
			switch mode {
			case "failed prior cleanup":
				require.ErrorIs(t, err, errFault)
				require.Equal(t, viewer1.UserID, turns.turn.UserID)
			case "replacement after cleanup":
				require.ErrorIs(t, err, ErrStale)
				require.Equal(t, "replacement", turns.turn.UserID)
			case "missing prior identity":
				require.NoError(t, err)
				require.True(t, answer.RolesCleanupPending)
				require.Nil(t, turns.turn)
				require.Contains(t, roles.roles[viewer1.UserID], "speaker")
			default:
				require.NoError(t, err)
				require.False(t, answer.RolesCleanupPending)
				require.Equal(t, viewer2.UserID, turns.turn.UserID)
				require.Equal(t, []string{viewer2.UserID}, turns.onAir)
				require.NotContains(t, roles.roles[viewer1.UserID], "speaker")
				require.Contains(t, roles.roles[viewer2.UserID], "speaker")
			}
		})
	}
}
