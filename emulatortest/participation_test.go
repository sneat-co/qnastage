//go:build emulator

package emulatortest

import (
	"fmt"
	"testing"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/stretchr/testify/require"
)

// The production Firestore adapter must run the author-filtered query inside
// the one show's collection, including document-ID pagination.
func TestPhysicalOwnShowParticipation(t *testing.T) {
	db := emulatorDB(t)
	clock := start()
	f := newFacade(db, clock, seededReader())
	ctx := t.Context()
	_, show := publish(t, ctx, f, db, "rq-own-participation-emu", friday)
	owner := facade4amastage.Caller{UserID: "u_requester"}
	other := facade4amastage.Caller{UserID: "u_other"}
	submit := func(c facade4amastage.Caller, id, text string) string {
		t.Helper()
		clock.tick()
		result, err := f.SubmitQuestionByCode(ctx, c, facade4amastage.SubmitByCodeRequest{Code: show.Code, RequestID: id, Text: text, DisplayName: "Synthetic"})
		require.NoError(t, err)
		return result.ID
	}
	approve := func(id string) {
		t.Helper()
		clock.tick()
		_, err := f.ApproveQuestionByCode(ctx, organiser, facade4amastage.QuestionByCodeRequest{Code: show.Code, QuestionID: id})
		require.NoError(t, err)
	}
	foreign := submit(other, "other", "Unrelated person's own question")
	approve(foreign)
	for i := range 51 {
		approve(submit(owner, fmt.Sprintf("mine-%d", i), "My submitted question"))
	}
	clock.tick()
	_, err := f.VoteByCode(ctx, owner, facade4amastage.VoteByCodeRequest{Code: show.Code, QuestionID: foreign})
	require.NoError(t, err)
	first, err := f.MyShowParticipationByCode(ctx, owner, show.Code, "")
	require.NoError(t, err)
	require.Len(t, first.Questions, 50)
	require.NotEmpty(t, first.Next)
	require.Equal(t, []string{foreign}, first.Votes)
	second, err := f.MyShowParticipationByCode(ctx, owner, show.Code, first.Next)
	require.NoError(t, err)
	require.Len(t, second.Questions, 1)
	require.Empty(t, second.Next)
	distinct := map[string]bool{}
	for _, q := range append(first.Questions, second.Questions...) {
		require.False(t, distinct[q.ID])
		distinct[q.ID] = true
		require.NotEqual(t, foreign, q.ID)
		require.Equal(t, "My submitted question", q.Text)
	}
	theirs, err := f.MyShowParticipationByCode(ctx, other, show.Code, "")
	require.NoError(t, err)
	require.Len(t, theirs.Questions, 1)
	require.Equal(t, foreign, theirs.Questions[0].ID)
	require.Empty(t, theirs.Votes)
}
