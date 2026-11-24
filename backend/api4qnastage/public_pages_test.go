package api4qnastage

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
)

type apiHandles struct{ err error }

func (h apiHandles) ResolveHandle(context.Context, string, string) (facade4qnastage.ChannelHandle, error) {
	return facade4qnastage.ChannelHandle{Platform: "youtube", ChannelID: "UCa1", Handle: "@TheCreator", Title: "The Creator",
		SpaceIDs: []string{string(spaceID)}}, h.err
}

func publicEnv(t *testing.T, h facade4qnastage.ChannelHandles) *env {
	t.Helper()
	e := newEnv(t)
	o := options(e.clock, 2)
	o.ChannelHandles = h
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e
}

func (e *env) publicLive() {
	e.t.Helper()
	e.goLive()
	e.update(dal4qnastage.NewShowKey(testShow),
		update.ByFieldName("settings.visibility", dbo4qnastage.ShowVisibilityPublic),
		update.ByFieldName("channel", &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: "UCa1", Handle: "@TheCreator"}))
}

func TestChannelHTTP(t *testing.T) {
	e := publicEnv(t, apiHandles{})
	w := e.must(http.MethodGet, "channel/youtube/TheCreator", "", "")
	require.Equal(t, "*", w.Header().Get("Access-Control-Allow-Origin"))
	require.JSONEq(t, `{"platform":"youtube","channelID":"UCa1","handle":"@TheCreator","title":"The Creator"}`, w.Body.String())
	e.publicLive()
	w = e.must(http.MethodGet, "channel/youtube/TheCreator", "", "")
	require.JSONEq(t, `{"platform":"youtube","channelID":"UCa1","handle":"@TheCreator","title":"The Creator","liveCode":"`+e.code+`"}`, w.Body.String())

	w = e.do(http.MethodGet, "channel/youtube/x", "", "")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), `"channel_not_found"`)

	unbound := newEnv(t)
	require.Equal(t, http.StatusServiceUnavailable, unbound.do(http.MethodGet, "channel/youtube/TheCreator", "", "").Code)
}

func TestPublicPageHTTP(t *testing.T) {
	e := newEnv(t)
	w := e.must(http.MethodGet, "public_page/"+e.code, "", "")
	var a facade4qnastage.PublicPageAnswer
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
	require.Equal(t, "Studio questions", a.Show.Title)
	require.Equal(t, "unlisted", a.Show.Visibility)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, "public_page/zzzzzz", "", "").Code)
}

func TestPublicQuestionHTTP(t *testing.T) {
	e := newEnv(t)
	e.publicLive()
	q := e.approved("rq-public-1")
	e.command(PathPresentQuestion, uidHost, q)
	// Before the show streams, no clip; after the watch entry is stored, a clip.
	path := "public_page/" + e.code + "/q/" + q
	w := e.must(http.MethodGet, path, "", "")
	var a facade4qnastage.PublicPageAnswer
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
	require.Equal(t, q, a.Question.ID)
	require.Equal(t, "/show/"+e.code+"/q/"+q+"/question-rq-public-1", a.Question.Path)
	require.Nil(t, a.Question.Clip)
	require.NotContains(t, w.Body.String(), "Viewer rq-public-1", "the asker's name is never on a public question page")

	e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("stream", &dbo4qnastage.ShowStream{
		Intervals: []dbo4qnastage.StreamInterval{{Start: a.Question.PresentedAt.Add(-time.Minute)}},
		Watch:     []dbo4qnastage.StreamWatch{{Platform: "youtube", VideoID: "dQw4w9WgXcQ", Source: "host"}}}))
	w = e.must(http.MethodGet, path, "", "")
	a = facade4qnastage.PublicPageAnswer{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
	require.Equal(t, &facade4qnastage.QuestionClip{Platform: "youtube", VideoID: "dQw4w9WgXcQ", Start: 55}, a.Question.Clip)

	// Case-sensitive: the route passes the ID as it came.
	w = e.do(http.MethodGet, "public_page/"+e.code+"/q/"+swapCase(q), "", "")
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), `"question_not_found"`)
}

func swapCase(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 32
		case r >= 'A' && r <= 'Z':
			return r + 32
		}
		return r
	}, s)
}

func TestSetShowVisibilityHTTP(t *testing.T) {
	e := newEnv(t)
	body := `{"spaceID":"` + string(spaceID) + `","showID":"` + showID + `","visibility":"public"}`
	w := e.must(http.MethodPost, PathSetShowVisibility, uidOwner, body)
	require.Equal(t, "public", field(t, w, "visibility"))
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathSetShowVisibility, uidViewerA, body).Code)
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathSetShowVisibility, uidOwner, strings.Replace(body, "public", "secret", 1)).Code)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathSetShowVisibility, "", body).Code) // as every staff route: no hint the show exists
	require.Equal(t, http.StatusOK, e.do(http.MethodGet, "public_page/"+e.code, "", "").Code)
}

// publicPagesScenario records the public page routes for the contract
// goldens (names the TS client's api-errors spec expects).
func publicPagesScenario(t *testing.T) []recorded {
	e := publicEnv(t, apiHandles{})
	vis := e.must(http.MethodPost, PathSetShowVisibility, uidOwner,
		`{"spaceID":"`+string(spaceID)+`","showID":"`+showID+`","visibility":"public"}`)
	e.publicLive()
	q := e.approved("rq-contract-1")
	e.command(PathPresentQuestion, uidHost, q)
	e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("stream", &dbo4qnastage.ShowStream{
		Intervals: []dbo4qnastage.StreamInterval{{Start: start}},
		Watch:     []dbo4qnastage.StreamWatch{{Platform: "youtube", VideoID: "dQw4w9WgXcQ", OffsetSec: 4, Source: "host"}}}))
	return []recorded{
		{"set_show_visibility", vis},
		{"channel", e.must(http.MethodGet, "channel/youtube/TheCreator", "", "")},
		{"public_page", e.must(http.MethodGet, "public_page/"+e.code, "", "")},
		{"public_page_question", e.must(http.MethodGet, "public_page/"+e.code+"/q/"+q, "", "")},
	}
}
