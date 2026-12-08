package api4qnastage

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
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

	studioPage := e.must(http.MethodGet, "studio_ask_page?handle=alex", uidOwner, "")
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, "studio_ask_page?handle=missing", uidOwner, "").Code)

	// Create a show with explicit slug, verify duplicate slug 409, and studio_show_by_slug.
	created := e.do(http.MethodPost, PathCreateShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","requestID":"ask-show-req-0001","title":"Friday Q&A","slug":"2026-12-20","settings":{"visibility":"public","callerSeconds":60}}`)
	require.Equal(t, http.StatusCreated, created.Code)
	var createdAns ShowAnswer
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &createdAns))
	require.Equal(t, "2026-12-20", createdAns.Show.Slug)

	dupSlug := e.do(http.MethodPost, PathCreateShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","requestID":"ask-show-req-0002","title":"Dup Q&A","slug":"2026-12-20","settings":{"visibility":"public","callerSeconds":60}}`)
	require.Equal(t, http.StatusConflict, dupSlug.Code)

	studioBySlug := e.must(http.MethodGet, "studio_show_by_slug?handle=alex&slug=2026-12-20", uidOwner, "")
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, "studio_show_by_slug?handle=alex&slug=nope", uidOwner, "").Code)

	// Before live/scheduled: /ask/alex/live & /ask/alex/next return clean empty statuses; planning show is 404.
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, "ask/alex/2026-12-20", "", "").Code)
	noLive := e.must(http.MethodGet, "ask/alex/live", "", "")
	noNext := e.must(http.MethodGet, "ask/alex/next", "", "")
	require.Contains(t, noLive.Body.String(), `"no_live_show"`)
	require.Contains(t, noNext.Body.String(), `"no_upcoming_show"`)

	// Mark show live and seed one aired question; test /ask/alex/2026-12-20, /ask/alex/live, and /ask/alex/2026-12-20/q/{qid}.
	showRef := dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: createdAns.Show.ID}
	now := e.clock.now()
	qid := "q_0WLcqPGno4B2W39DJX"
	num := 1
	presented := now.Add(-1 * time.Minute)
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Update(ctx, dal4qnastage.NewShowKey(showRef), []update.Update{
			update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateLive),
			update.ByFieldName(dbo4qnastage.FieldLiveAt, &now),
		}); err != nil {
			return err
		}
		q := &dbo4qnastage.QuestionDbo{
			Text:        "How do CTA URLs work?",
			Status:      dbo4qnastage.QuestionFinished,
			PresentedAt: &presented,
			Number:      &num,
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewQuestionKey(showRef, qid), q))
	}))
	askShow := e.must(http.MethodGet, "ask/alex/2026-12-20", "", "")
	askLive := e.must(http.MethodGet, "ask/alex/live", "", "")
	askQuestion := e.must(http.MethodGet, "ask/alex/2026-12-20/q/"+qid, "", "")
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, "ask/alex/2026-12-20/q/bad-qid", "", "").Code)

	return []recorded{
		{"space_ask_page", readBack},
		{"claim_ask_page", claimed},
		{"set_space_channels", setChannels},
		{"studio_ask_page", studioPage},
		{"studio_show_by_slug", studioBySlug},
		{"ask_show", askShow},
		{"ask_show_live", askLive},
		{"ask_show_next_empty", noNext},
		{"ask_show_question", askQuestion},
		{"error_show_slug_unavailable", dupSlug},
	}
}
