//go:build emulator

package emulatortest

import (
	"context"
	"fmt"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func TestTeamAskFirestore(t *testing.T) {
	const team, manager = "qnastage", "team-owner"
	db := emulatorDB(t)
	ctx := t.Context()
	service := newFacade(db, start(), seededReader())
	space := dbo4spaceus.NewSpaceEntry(team)
	space.Data.Status, space.Data.UserIDs = dbmodels.StatusActive, []string{manager}
	user := dbo4userus.NewUserEntry(manager)
	user.Data.Status, user.Data.SpaceIDs = dbmodels.StatusActive, []string{team}
	user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{team: {Roles: []string{f.SpaceRoleOwner}}}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal.WithoutValidation(tx).InsertMulti(ctx, []record.Record{space.Record, user.Record})
	}))
	require.NoError(t, service.ProvisionTeamAskPage(ctx, manager))
	require.NoError(t, service.ProvisionTeamAskPage(ctx, manager))

	managerCaller := f.Caller{UserID: manager, FullSignIn: true}
	for i := range 26 {
		author := f.Caller{UserID: fmt.Sprintf("writer-%d", i), FullSignIn: true}
		submission := f.AskSubmission{Handle: team, Text: "Question for the team", RequestID: "question-request", ConsentVersion: f.AskConsentVersion}
		id, err := service.SubmitAskQuestion(ctx, author, submission)
		require.NoError(t, err)
		retry, err := service.SubmitAskQuestion(ctx, author, submission)
		require.NoError(t, err)
		require.Equal(t, id, retry)
		require.NoError(t, service.UpdateAskQuestion(ctx, managerCaller, f.AskQuestionCommand{Handle: team, QuestionID: id, Action: "approve"}))
	}
	first, err := service.ReadAskPage(ctx, team, "")
	require.NoError(t, err)
	require.Len(t, first.Questions, 25)
	require.Equal(t, first.Questions[24].ID, first.Next)
	second, err := service.ReadAskPage(ctx, team, first.Next)
	require.NoError(t, err)
	require.Len(t, second.Questions, 1)
	require.Greater(t, second.Questions[0].ID, first.Next)
	require.Empty(t, second.Next)
}
