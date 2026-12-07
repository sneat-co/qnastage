package facade4qnastage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/slugs"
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

func TestTeamAskProvisioningUsesExistingAuthority(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	require.ErrorIs(t, e.f.ProvisionTeamAskPage(ctx, ""), ErrUnauthenticated)
	require.ErrorIs(t, e.f.ProvisionTeamAskPage(ctx, "missing"), ErrAskPageNotFound)
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	rootKey := dbo4spaceus.NewSpaceEntry(teamAskHandle).Key
	extKey := dal4qnastage.NewSpaceRecordKey(teamAskHandle)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, rootKey, set(dbmodels.StatusArchived, "status"))
	}))
	require.ErrorIs(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID), ErrAskPageNotFound)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := write(ctx, tx, rootKey, set(dbmodels.StatusActive, "status")); err != nil {
			return err
		}
		return tx.Delete(ctx, extKey)
	}))
	_, err := e.f.ReadAskPage(ctx, "foreign-handle", "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, rootKey, set(dbmodels.StatusArchived, "status"))
	}))
	_, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := write(ctx, tx, rootKey, set(dbmodels.StatusActive, "status")); err != nil {
			return err
		}
		return tx.Delete(ctx, extKey)
	}))
	_, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	require.ErrorIs(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID), ErrAskHandleTaken)
}

type askManagerReadFault struct{ dal.ReadTransaction }

func (askManagerReadFault) GetMulti(context.Context, []record.Record) error { return errFault }

func TestTeamAskStorageFaults(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	require.ErrorIs(t, askPageManager(ctx, askManagerReadFault{}, teamAskHandle, manager.UserID), errFault)
	for _, op := range []int{1, 2} {
		faulty := e.facade(&faultyDB{inner: e.db, failAt: op})
		require.ErrorIs(t, faulty.ProvisionTeamAskPage(ctx, manager.UserID), errFault, "provision operation %d", op)
	}
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	for _, op := range []int{1, 2, 3, 4} {
		faulty := e.facade(&faultyDB{inner: e.db, failAt: op})
		_, err := faulty.ReadAskPage(ctx, teamAskHandle, "")
		require.ErrorIs(t, err, errFault, "public read operation %d", op)
	}
	faulty := e.facade(&faultyDB{inner: e.db, failAt: 4})
	_, err := faulty.SubmitAskQuestion(ctx, manager, AskSubmission{
		Handle: teamAskHandle, RequestID: "a-saved-request-id", Text: "Will this be saved?", ConsentVersion: AskConsentVersion,
	})
	require.ErrorIs(t, err, errFault)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dbo4spaceus.NewSpaceEntry(teamAskHandle).Key)
	}))
	_, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
}

func TestTeamAskRefusesForeignClaim(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := slugs.Claim(ctx, tx, askNamespace(), teamAskHandle, "other", "space")
		return err
	}))
	_, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
}

func TestTeamAskRejectsInvalidOperationsAndReplays(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	visitor := Caller{}
	author := Caller{UserID: "question-author", FullSignIn: true}
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	submission := AskSubmission{
		Handle: teamAskHandle, RequestID: "a-saved-request-id", Text: "How does review work?", ConsentVersion: AskConsentVersion,
	}
	_, err := e.f.SubmitAskQuestion(ctx, visitor, submission)
	require.ErrorIs(t, err, ErrUnauthenticated)
	unavailable := submission
	unavailable.Handle = "missing"
	_, err = e.f.SubmitAskQuestion(ctx, author, unavailable)
	require.ErrorIs(t, err, ErrAskPageNotFound)
	e.clock.tick()
	id, err := e.f.SubmitAskQuestion(ctx, author, submission)
	require.NoError(t, err)
	another := submission
	another.RequestID = "another-request-id"
	_, err = e.f.SubmitAskQuestion(ctx, author, another)
	require.ErrorIs(t, err, ErrTooFast)
	changed := submission
	changed.Text = "A changed question"
	_, err = e.f.SubmitAskQuestion(ctx, author, changed)
	require.ErrorIs(t, err, ErrInvalidState)

	command := AskQuestionCommand{Handle: teamAskHandle, QuestionID: id, Action: "approve"}
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, visitor, command), ErrUnauthenticated)
	bad := command
	bad.Action = "reopen"
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, bad), ErrBadRequest)
	bad = command
	bad.Handle = "missing"
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, bad), ErrAskPageNotFound)
	bad = command
	bad.QuestionID = questionID("another-author", "a-saved-request-id")
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, bad), ErrQuestionNotFound)

	_, err = e.f.ReadAskModeration(ctx, visitor, teamAskHandle, "", askPending)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.ReadAskModeration(ctx, manager, teamAskHandle, "", askWithdrawn)
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.ReadAskModeration(ctx, author, teamAskHandle, "", askPending)
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.ReadAskPage(ctx, teamAskHandle, "invalid cursor")
	require.ErrorIs(t, err, ErrBadRequest)

	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, command))
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, command))
	command.Action = "reject"
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, command))
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, command))
	command.Action = "withdraw"
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, command), ErrQuestionNotFound)
	require.NoError(t, e.f.UpdateAskQuestion(ctx, author, command))
	command.Action = "reject"
	require.ErrorIs(t, e.f.UpdateAskQuestion(ctx, manager, command), ErrInvalidState)
	_, err = e.f.SubmitAskQuestion(ctx, author, submission)
	require.ErrorIs(t, err, ErrInvalidState)
}

func TestTeamAskPublicPageBoundsAndValidatesStorage(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))
	now := e.clock.now()
	approved := dbo4qnastage.AskQuestion{
		AuthorUserID: "private-author", Kind: askText, Text: "Question",
		State: askApproved, CreatedAt: now, ApprovedAt: now, ConsentVersion: AskConsentVersion, ConsentedAt: now,
	}
	for i := range askPageSize + 1 {
		id := questionID("private-author", fmt.Sprint(i))
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, askQuestionRecord(teamAskHandle, id, &approved))
		}))
	}
	first, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Len(t, first.Questions, askPageSize)
	require.Equal(t, first.Questions[askPageSize-1].ID, first.Next)
	second, err := e.f.ReadAskPage(ctx, teamAskHandle, first.Next)
	require.NoError(t, err)
	require.Len(t, second.Questions, 1)
	require.Empty(t, second.Next)

	invalid := approved
	invalid.ConsentVersion = "unrecognized"
	firstID := first.Questions[0].ID
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, askQuestionRecord(teamAskHandle, firstID, &invalid))
	}))
	page, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrInvalidState)
	require.Empty(t, page.Questions)
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, askQuestionRecord(teamAskHandle, firstID, &approved)); err != nil {
			return err
		}
		return tx.Insert(ctx, askQuestionRecord(teamAskHandle, "invalid-id", &approved))
	}))
	page, err = e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.ErrorIs(t, err, ErrInvalidState)
	require.Empty(t, page.Questions)
}

func TestClaimedAskPageUsesItsSpaceAuthority(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	const handle, spaceID = "café-studio", coretypes.SpaceID("space_other")
	for _, malformed := range []string{"", "CAFÉ-STUDIO", "café/studio"} {
		_, err := e.f.ReadAskPage(ctx, malformed, "")
		require.ErrorIs(t, err, ErrAskPageNotFound, "handle %q", malformed)
	}
	manager := seedAskSpace(t, e, spaceID, "studio-owner")
	team := seedAskSpace(t, e, teamAskHandle, "team-owner")
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, team.UserID))
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if _, err := slugs.Claim(ctx, tx, askNamespace(), handle, string(spaceID), "space"); err != nil {
			return err
		}
		return write(ctx, tx, dal4qnastage.NewSpaceRecordKey(spaceID),
			set(&dbo4qnastage.AskPage{Handle: handle, PublishedAt: e.clock.now()}, "askPage"))
	}))
	author := Caller{UserID: "studio-visitor", FullSignIn: true}
	id, err := e.f.SubmitAskQuestion(ctx, author, AskSubmission{
		Handle: handle, RequestID: "studio-visitor-request", Text: "What is next?",
		ConsentVersion: AskConsentVersion,
	})
	require.NoError(t, err)
	public, err := e.f.ReadAskPage(ctx, handle, "")
	require.NoError(t, err)
	require.Equal(t, handle, public.Handle)
	require.Empty(t, public.Questions)
	_, err = e.f.ReadAskModeration(ctx, team, handle, "", askPending)
	require.ErrorIs(t, err, ErrAskPageNotFound)
	pending, err := e.f.ReadAskModeration(ctx, manager, handle, "", askPending)
	require.NoError(t, err)
	require.Len(t, pending.Questions, 1)
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, AskQuestionCommand{Handle: handle, QuestionID: id, Action: "approve"}))
	public, err = e.f.ReadAskPage(ctx, handle, "")
	require.NoError(t, err)
	require.Len(t, public.Questions, 1)
	require.Equal(t, id, public.Questions[0].ID)
	project, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Empty(t, project.Questions)
	require.NoError(t, e.f.UpdateAskQuestion(ctx, author, AskQuestionCommand{Handle: handle, QuestionID: id, Action: "withdraw"}))
	public, err = e.f.ReadAskPage(ctx, handle, "")
	require.NoError(t, err)
	require.Empty(t, public.Questions)
}

func TestCanonicalAskStageHandleResolvesOperatorSpace(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	manager := seedAskSpace(t, e, teamAskHandle, "team-owner")
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, manager.UserID))

	author := Caller{UserID: "reader-personal-id", FullSignIn: true}
	id, err := e.f.SubmitAskQuestion(ctx, author, AskSubmission{
		Handle: canonicalTeamAskHandle, RequestID: "askstage-saved-request-id", Text: "When is the next AskStage show?", ConsentVersion: AskConsentVersion,
	})
	require.NoError(t, err)
	require.NoError(t, e.f.UpdateAskQuestion(ctx, manager, AskQuestionCommand{Handle: canonicalTeamAskHandle, QuestionID: id, Action: "approve"}))

	viaCanonical, err := e.f.ReadAskPage(ctx, canonicalTeamAskHandle, "")
	require.NoError(t, err)
	require.Equal(t, canonicalTeamAskHandle, viaCanonical.Handle)
	require.Len(t, viaCanonical.Questions, 1)

	viaLegacy, err := e.f.ReadAskPage(ctx, teamAskHandle, "")
	require.NoError(t, err)
	require.Equal(t, teamAskHandle, viaLegacy.Handle)
	require.Len(t, viaLegacy.Questions, 1)

	// Other spaces must never hijack the canonical "askstage" handle.
	const otherSpace = coretypes.SpaceID("space_hijack")
	seedAskSpace(t, e, otherSpace, "other-owner")
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if _, err := slugs.Claim(ctx, tx, askNamespace(), canonicalTeamAskHandle, string(otherSpace), "space"); err != nil {
			return err
		}
		return write(ctx, tx, dal4qnastage.NewSpaceRecordKey(otherSpace), set(&dbo4qnastage.AskPage{Handle: canonicalTeamAskHandle, PublishedAt: e.clock.now()}, "askPage"))
	}))
	_, err = e.f.ReadAskPage(ctx, canonicalTeamAskHandle, "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
}

func TestSpaceAskPageClaimAndRename(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	// Auth and input validation guards.
	_, err := e.f.ReadSpaceAskPage(ctx, Caller{}, "sp_valid1")
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.ReadSpaceAskPage(ctx, Caller{UserID: "u1", FullSignIn: true}, "bad space")
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.ClaimAskPage(ctx, Caller{}, "sp_valid1", "alex")
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.ClaimAskPage(ctx, Caller{UserID: "u1", FullSignIn: true}, "bad space", "alex")
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.ClaimAskPage(ctx, Caller{UserID: "u1", FullSignIn: true}, "sp_valid1", "x")
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.ClaimAskPage(ctx, Caller{UserID: "u1", FullSignIn: true}, "sp_valid1", strings.Repeat("a", maxAskHandleBytes+1))
	require.ErrorIs(t, err, ErrBadRequest)

	// Non-manager is refused; team Space handle cannot be mutated through ClaimAskPage.
	const spaceA = coretypes.SpaceID("sp_creator_a")
	const spaceB = coretypes.SpaceID("sp_creator_b")
	managerA := seedAskSpace(t, e, spaceA, "owner-a")
	managerB := seedAskSpace(t, e, spaceB, "owner-b")
	teamMgr := seedAskSpace(t, e, teamAskHandle, "team-owner")
	_, err = e.f.ReadSpaceAskPage(ctx, managerB, spaceA)
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.ClaimAskPage(ctx, managerB, spaceA, "alex")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.ClaimAskPage(ctx, teamMgr, teamAskHandle, "alex")
	require.ErrorIs(t, err, ErrAskHandleTaken)

	// Initial read before claiming returns nil AskPage and empty Channels.
	initial, err := e.f.ReadSpaceAskPage(ctx, managerA, spaceA)
	require.NoError(t, err)
	require.Nil(t, initial.AskPage)
	require.Empty(t, initial.Channels)

	// Reserved handles cannot be claimed by creator spaces.
	for _, reserved := range []string{"askstage", "qnastage"} {
		_, err = e.f.ClaimAskPage(ctx, managerA, spaceA, reserved)
		require.ErrorIs(t, err, ErrAskHandleTaken)
	}

	// Claim a handle on a Space whose extension record does not exist yet (!exists branch).
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4qnastage.NewSpaceRecordKey(spaceA))
	}))
	claimed, err := e.f.ClaimAskPage(ctx, managerA, spaceA, "  Alex Studio! ")
	require.NoError(t, err)
	require.Equal(t, "alex-studio", claimed.Handle)

	// Re-reading returns the claimed AskPage; reclaiming same handle is idempotent.
	readBack, err := e.f.ReadSpaceAskPage(ctx, managerA, spaceA)
	require.NoError(t, err)
	require.Equal(t, claimed, readBack.AskPage)
	same, err := e.f.ClaimAskPage(ctx, managerA, spaceA, "alex-studio")
	require.NoError(t, err)
	require.Equal(t, "alex-studio", same.Handle)

	// Another Space cannot take "alex-studio".
	_, err = e.f.ClaimAskPage(ctx, managerB, spaceB, "alex-studio")
	require.ErrorIs(t, err, ErrAskHandleTaken)

	// Storage fault propagation inside transactions.
	_, err = e.facade(&faultyDB{inner: e.db, failAt: 1}).ReadSpaceAskPage(ctx, managerA, spaceA)
	require.ErrorIs(t, err, errFault)
	for _, op := range []int{1, 2, 3} {
		_, err = e.facade(&faultyDB{inner: e.db, failAt: op}).ClaimAskPage(ctx, managerA, spaceA, "alex-two")
		require.ErrorIs(t, err, errFault)
	}
	for _, op := range []int{1, 2, 3} {
		_, err = e.facade(&faultyDB{inner: e.db, failAt: op}).ClaimAskPage(ctx, managerB, spaceB, "bob-fresh")
		require.ErrorIs(t, err, errFault)
	}

	// Rename existing AskPage; old handle stops resolving, new handle resolves, and old tombstone stays unavailable.
	_, err = e.f.ClaimAskPage(ctx, managerB, spaceB, "bob-studio")
	require.NoError(t, err)
	_, err = e.f.ClaimAskPage(ctx, managerA, spaceA, "bob-studio")
	require.ErrorIs(t, err, ErrAskHandleTaken)
	renamed, err := e.f.ClaimAskPage(ctx, managerA, spaceA, "alex")
	require.NoError(t, err)
	require.Equal(t, "alex", renamed.Handle)
	require.Equal(t, claimed.PublishedAt, renamed.PublishedAt)

	_, err = e.f.ReadAskPage(ctx, "alex-studio", "")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.ClaimAskPage(ctx, managerB, spaceB, "alex-studio")
	require.ErrorIs(t, err, ErrAskHandleTaken)
	pub, err := e.f.ReadAskPage(ctx, "alex", "")
	require.NoError(t, err)
	require.Equal(t, "alex", pub.Handle)
}

func TestSpacePageChannels(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	// Auth and validation guards.
	_, err := e.f.SetSpaceChannels(ctx, Caller{}, "sp_valid1", nil)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.SetSpaceChannels(ctx, Caller{UserID: "u1", FullSignIn: true}, "bad space", nil)
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.SetSpaceChannels(ctx, Caller{UserID: "u1", FullSignIn: true}, "sp_valid1", make([]dbo4qnastage.PageChannel, dbo4qnastage.MaxSpaceChannels+1))
	require.ErrorIs(t, err, ErrBadRequest)
	for _, bad := range []dbo4qnastage.PageChannel{
		{Platform: "unknown", Handle: "@alex"},
		{Platform: "youtube", Handle: "   "},
		{Platform: "youtube", Handle: strings.Repeat("a", maxPageChannelHandleBytes+1)},
		{Platform: "youtube", Handle: "@alex", URL: "ftp://example.com"},
		{Platform: "youtube", Handle: "@alex", URL: "https://example.com/" + strings.Repeat("a", maxPageChannelURLBytes)},
	} {
		_, err = e.f.SetSpaceChannels(ctx, Caller{UserID: "u1", FullSignIn: true}, "sp_valid1", []dbo4qnastage.PageChannel{bad})
		require.ErrorIs(t, err, ErrBadRequest)
	}

	const spaceA = coretypes.SpaceID("sp_chan_a")
	const spaceB = coretypes.SpaceID("sp_chan_b")
	managerA := seedAskSpace(t, e, spaceA, "owner-a")
	managerB := seedAskSpace(t, e, spaceB, "owner-b")

	// Non-manager refused.
	_, err = e.f.SetSpaceChannels(ctx, managerB, spaceA, []dbo4qnastage.PageChannel{{Platform: "twitch", Handle: "alexlive"}})
	require.ErrorIs(t, err, ErrAskPageNotFound)

	// Insert path (!exists) when SpaceDbo is absent, with normalization and deduplication.
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4qnastage.NewSpaceRecordKey(spaceA))
	}))
	saved, err := e.f.SetSpaceChannels(ctx, managerA, spaceA, []dbo4qnastage.PageChannel{
		{Platform: " YouTube ", Handle: " @AlexGotQuestions ", URL: " https://www.youtube.com/@AlexGotQuestions "},
		{Platform: "youtube", Handle: "@alexgotquestions"},
		{Platform: "TWITCH", Handle: "alexlive", URL: "https://www.twitch.tv/alexlive"},
	})
	require.NoError(t, err)
	require.Equal(t, []dbo4qnastage.PageChannel{
		{Platform: "youtube", Handle: "@AlexGotQuestions", URL: "https://www.youtube.com/@AlexGotQuestions"},
		{Platform: "twitch", Handle: "alexlive", URL: "https://www.twitch.tv/alexlive"},
	}, saved)

	// Read back through ReadSpaceAskPage.
	state, err := e.f.ReadSpaceAskPage(ctx, managerA, spaceA)
	require.NoError(t, err)
	require.Equal(t, saved, state.Channels)

	// Update existing SpaceDbo (exists == true) including clearing all channels.
	updated, err := e.f.SetSpaceChannels(ctx, managerA, spaceA, []dbo4qnastage.PageChannel{})
	require.NoError(t, err)
	require.Empty(t, updated)
	state, err = e.f.ReadSpaceAskPage(ctx, managerA, spaceA)
	require.NoError(t, err)
	require.Empty(t, state.Channels)

	// Storage fault propagation.
	for _, op := range []int{1, 2} {
		_, err = e.facade(&faultyDB{inner: e.db, failAt: op}).SetSpaceChannels(ctx, managerA, spaceA, []dbo4qnastage.PageChannel{{Platform: "twitch", Handle: "alexlive"}})
		require.ErrorIs(t, err, errFault)
	}
}
