package api4qnastage

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

func teamAskScenario(t *testing.T) []recorded {
	t.Helper()
	e := newEnv(t)
	const team, author = "qnastage", uidViewerA
	const public = "ask/" + team
	const moderation = "ask_moderation?handle=" + team + "&state=pending"
	const text = "When is the next show?"
	options := options(e.clock, 2)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, public, "", "").Code)
	options.EnableAskPages = true
	options.FullSignIn = func(tok *sneatauth.Token) bool { return tok.UID != uidOutsider }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, options)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, public, "", "").Code)

	space := dbo4spaceus.NewSpaceEntry(team)
	space.Data.Status = dbmodels.StatusActive
	space.Data.UserIDs = []string{uidOwner}
	owner := dbo4userus.NewUserEntry(uidOwner)
	owner.Data.Status = dbmodels.StatusActive
	owner.Data.SpaceIDs = []string{team}
	owner.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{team: {Roles: []string{f.SpaceRoleOwner}}}
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal.WithoutValidation(tx).InsertMulti(ctx, []record.Record{space.Record, owner.Record})
	}))
	service, err := e.api.Facade(t.Context())
	require.NoError(t, err)
	require.ErrorIs(t, service.ProvisionTeamAskPage(t.Context(), author), f.ErrAskPageNotFound)
	require.NoError(t, service.ProvisionTeamAskPage(t.Context(), uidOwner))
	require.NoError(t, service.ProvisionTeamAskPage(t.Context(), uidOwner))

	submission := f.AskSubmission{Handle: team, RequestID: "stable-team-request", Text: text}
	encode := func(value any) string {
		payload, err := json.Marshal(value)
		require.NoError(t, err)
		return string(payload)
	}
	const submit = "submit_ask_question"
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, submit, author, encode(submission)).Code)
	submission.ConsentVersion = f.AskConsentVersion
	for _, uid := range []string{"", uidOutsider} {
		require.Equal(t, http.StatusUnauthorized, e.do(http.MethodPost, submit, uid, encode(submission)).Code)
	}
	first := e.must(http.MethodPost, submit, author, encode(submission))
	retry := e.must(http.MethodPost, submit, author, encode(submission))
	require.JSONEq(t, first.Body.String(), retry.Body.String())
	var receipt SubmitQuestionAnswer
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &receipt))
	pending := e.must(http.MethodGet, public, "", "")
	require.Contains(t, pending.Header().Get("Cache-Control"), "no-store")
	require.NotContains(t, pending.Body.String(), text)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, moderation, author, "").Code)

	queue := e.must(http.MethodGet, moderation, uidOwner, "")
	require.Contains(t, queue.Header().Get("Cache-Control"), "no-store")
	var rows f.AskQuestionsPage
	require.NoError(t, json.Unmarshal(queue.Body.Bytes(), &rows))
	require.Len(t, rows.Questions, 1)
	require.Equal(t, receipt.ID, rows.Questions[0].ID)
	command := f.AskQuestionCommand{Handle: team, QuestionID: receipt.ID, Action: "approve"}
	const update = "update_ask_question"
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, update, author, encode(command)).Code)
	approved := e.must(http.MethodPost, update, uidOwner, encode(command))
	published := e.must(http.MethodGet, public, "", "")
	require.Contains(t, published.Body.String(), text)
	for _, field := range []string{"authorUserId", "createdAt", "consentedAt", "mediaRef", "state"} {
		require.NotContains(t, published.Body.String(), field)
	}
	command.Action = "reject"
	e.must(http.MethodPost, update, uidOwner, encode(command))
	require.NotContains(t, e.must(http.MethodGet, public, "", "").Body.String(), text)
	command.Action = "withdraw"
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, update, uidOwner, encode(command)).Code)
	e.must(http.MethodPost, update, author, encode(command))
	e.must(http.MethodPost, update, author, encode(command))
	return []recorded{
		{"ask", published},
		{"ask_moderation", queue},
		{submit, first},
		{update, approved},
	}
}

func spaceAskScenario(t *testing.T) []recorded {
	t.Helper()
	e := newEnv(t)
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Status = dbmodels.StatusActive
	space.Data.UserIDs = []string{uidOwner}
	owner := dbo4userus.NewUserEntry(uidOwner)
	owner.Data.Status = dbmodels.StatusActive
	owner.Data.SpaceIDs = []string{string(spaceID)}
	owner.Data.Spaces = map[string]*dbo4userus.UserSpaceBrief{string(spaceID): {Roles: []string{f.SpaceRoleOwner}}}
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal.WithoutValidation(tx).InsertMulti(ctx, []record.Record{space.Record, owner.Record})
	}))
	options := options(e.clock, 2)
	options.EnableAskPages = true
	options.FullSignIn = func(tok *sneatauth.Token) bool { return tok.UID != uidOutsider }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, options)

	emptyRead := e.do(http.MethodGet, "space_ask_page?spaceID="+string(spaceID), uidOwner, "")
	require.Equal(t, http.StatusOK, emptyRead.Code)
	var got SpaceAskPageAnswer
	require.NoError(t, json.Unmarshal(emptyRead.Body.Bytes(), &got))
	require.Nil(t, got.AskPage)

	claimed := e.do(http.MethodPost, "claim_ask_page", uidOwner, `{"spaceID":"`+string(spaceID)+`","handle":"alex"}`)
	require.Equal(t, http.StatusOK, claimed.Code)
	require.NoError(t, json.Unmarshal(claimed.Body.Bytes(), &got))
	require.NotNil(t, got.AskPage)
	require.Equal(t, "alex", got.AskPage.Handle)

	setChannels := e.must(http.MethodPost, "set_space_channels", uidOwner, `{"spaceID":"`+string(spaceID)+`","channels":[{"platform":"youtube","handle":"@AlexGotQuestions","url":"https://www.youtube.com/@AlexGotQuestions"},{"platform":"twitch","handle":"alexlive","url":"https://www.twitch.tv/alexlive"}]}`)
	var chGot SpaceChannelsAnswer
	require.NoError(t, json.Unmarshal(setChannels.Body.Bytes(), &chGot))
	require.Len(t, chGot.Channels, 2)

	readBack := e.must(http.MethodGet, "space_ask_page?spaceID="+string(spaceID), uidOwner, "")
	w := e.do(http.MethodPost, "claim_ask_page", uidOwner, `{"spaceID":"`+string(spaceID)+`","handle":"askstage"}`)
	require.Equal(t, http.StatusConflict, w.Code)
	return []recorded{
		{"space_ask_page", readBack},
		{"claim_ask_page", claimed},
		{"set_space_channels", setChannels},
	}
}
