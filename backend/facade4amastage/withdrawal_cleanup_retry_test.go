package facade4amastage

import (
	"slices"
	"testing"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/stretchr/testify/require"
)

func TestMyBroadcastConsentReadsSavedAnswer(t *testing.T) {
	for _, consent := range []string{"absent", "yes", "withdrawn"} {
		t.Run(consent, func(t *testing.T) {
			_, fac, _, req := staffSeed(t)
			p := withdrawnFixture()
			if consent == "absent" {
				p.snapshot = BroadcastConsentSnapshot{}
			} else {
				p.snapshot.Answer = consent
			}
			fac.broadcastWithdrawal = p
			got, err := fac.MyBroadcastConsentByCode(t.Context(), organiser, req.Code)
			require.NoError(t, err)
			require.Equal(t, consent, got.Consent)
		})
	}
}

func TestBroadcastWithdrawalRemovesQueuedInvitation(t *testing.T) {
	for _, tc := range []struct {
		name, state                  string
		identityMissing, portMissing bool
	}{
		{"queued", "complete", false, false},
		{"identity unavailable", "pending", true, false},
		{"cleanup unavailable", "pending", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _, req := callerPromptEnv(t)
			_, err := e.f.PromptCallInByCode(t.Context(), hostUser, req)
			require.NoError(t, err)
			turns := e.f.callInTurns.(*turnFake)
			roles := e.f.callInEntitlements.(*entitlementFake)
			roles.unavailable = tc.identityMissing
			if !tc.portMissing {
				e.f.broadcastInvitationRemoval = queuedRemovalFake{roles}
			}
			turns.onAir = []string{"other", viewer1.UserID}
			e.f.broadcastWithdrawal = withdrawnFixture()
			answer, err := e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
			require.NoError(t, err)
			require.Equal(t, "withdrawn", answer.Consent)
			require.Equal(t, tc.state, answer.Cleanup.State)
			if tc.portMissing {
				require.NotNil(t, turns.p.st.Prompt)
				require.Contains(t, turns.onAir, viewer1.UserID)
			} else {
				require.Nil(t, turns.p.st.Prompt)
				require.Equal(t, []string{"other"}, turns.onAir)
			}
			require.Equal(t, tc.portMissing || tc.identityMissing, slices.Contains(roles.roles[viewer1.UserID], "caller"))
		})
	}
}

func TestWithdrawalCleanupCannotRetargetOnTransactionRetry(t *testing.T) {
	for _, change := range []string{"stage", "question"} {
		t.Run(change, func(t *testing.T) {
			e, turns, roles, req := acceptedEnv(t)
			consent := withdrawnFixture()
			e.f.broadcastWithdrawal = consent
			before, err := turns.Read(t.Context(), nil, testShow)
			require.NoError(t, err)
			// Restore the rolled-back writes in the external test ports, then
			// model the winning transaction that caused the retry.
			e.f.db = &retryOnceDB{inner: e.db, armed: true, between: func() {
				turns.p.st, turns.onAir, turns.turn = before.CallInStage, before.OnAir, before.Turn
				roles.roles[viewer1.UserID] = []string{"speaker"}
				if change == "stage" {
					turns.p.st.Rev++
				} else {
					person := e.person(viewer1.UserID)
					person.CallIn.QuestionID = "q_bbbbbbbbbbbbbbbbbbbb"
					e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), person)
				}
			}}
			state := e.f.cleanupWithdrawnTurn(t.Context(), testShow, viewer1, req.Code, consent.snapshot)
			require.Equal(t, "superseded", state)
			require.Equal(t, before.Turn, turns.turn)
			require.Contains(t, roles.roles[viewer1.UserID], "speaker")
		})
	}
}
