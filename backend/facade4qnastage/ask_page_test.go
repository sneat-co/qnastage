package facade4qnastage

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

func seedAskSpace(t *testing.T, e *env, spaceID coretypes.SpaceID, managerID string) Caller {
	t.Helper()
	root := dbo4spaceus.NewSpaceEntry(spaceID)
	root.Data.Status = dbmodels.StatusActive
	root.Data.UserIDs = []string{managerID}
	user := dbo4userus.NewUserEntry(managerID)
	user.Data.Status = dbmodels.StatusActive
	user.Data.SpaceIDs = []string{string(spaceID)}
	user.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{string(spaceID): {Roles: []string{SpaceRoleOwner}}}
	space := &dbo4qnastage.SpaceDbo{}
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		// Seed the existing platform records with the fields its Space manager
		// lookup reads. Their independent creation flow is outside this test.
		if err := dal.WithoutValidation(tx).InsertMulti(ctx, []record.Record{root.Record, user.Record}); err != nil {
			return err
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), space))
	}))
	return Caller{UserID: managerID, FullSignIn: true}
}

func TestTeamAskQuestionRequiresConsentAndSupportsWithdrawal(t *testing.T) {
	e := newEnv(t)
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	author := Caller{UserID: "reader-personal-id", FullSignIn: true}
	ctx := t.Context()
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))

	submission := AskSubmission{Handle: teamAskHandle, RequestID: "a-saved-request-id", Text: "How do you run a show?"}
	_, err := e.f.SubmitAskQuestion(ctx, author, submission)
	require.ErrorIs(t, err, ErrBadRequest)
	submission.ConsentVersion = AskConsentVersion
	id, err := e.f.SubmitAskQuestion(ctx, author, submission)
	require.NoError(t, err)
	retried, err := e.f.SubmitAskQuestion(ctx, author, submission)
	require.NoError(t, err)
	require.Equal(t, id, retried)

	page, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Empty(t, page.Questions)
	pending, err := e.f.ReadAskModeration(ctx, manager, teamAskHandle, "", askPending)
	require.NoError(t, err)
	require.Len(t, pending.Questions, 1)
	action := AskQuestionCommand{Handle: teamAskHandle, QuestionID: id, Action: "approve"}
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, author, action), ErrAskPageNotFound)
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, action))

	page, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Len(t, page.Questions, 1)
	raw, err := json.Marshal(page)
	require.NoError(t, err)
	require.NotContains(t, string(raw), author.UserID)
	require.NotContains(t, string(raw), "consentedAt")
	require.NotContains(t, string(raw), "mediaRef")
	action.Action = "withdraw"
	require.NoError(t, e.f.UpdateAskQuestion(ctx, author, action))
	require.NoError(t, e.f.UpdateAskQuestion(ctx, author, action))
	action.Action = "approve"
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, action), ErrInvalidState)
	page, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Empty(t, page.Questions)
}

func TestTeamAskModerationRejectsStaleHandleMapping(t *testing.T) {
	e := newEnv(t)
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	ctx := t.Context()
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	_, err := e.f.ReadAskModeration(ctx, manager, teamAskHandle, "", askPending)
	require.NoError(t, err)

	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, dal4qnastage.NewSpaceRecordKey(teamAskHandle), set("another-handle", "askPage", "handle"))
	}))
	_, err = e.f.ReadAskModeration(ctx, manager, teamAskHandle, "", askPending)
	require.ErrorIs(t, err, ErrAskPageNotFound)
}
