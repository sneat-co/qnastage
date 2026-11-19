package api4askstage

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMyShowParticipationHTTP(t *testing.T) {
	e := newEnv(t)
	own := e.submit(uidViewerA, "own", "My own question")
	foreign := e.submit(uidViewerB, "theirs", "Separate private question")
	e.command(PathApproveQuestion, uidModerator, own)
	e.must(http.MethodPost, PathVote, uidViewerB, e.questionBody(own))
	path := PathMyShowParticipation + "?code=" + e.code
	a := e.must(http.MethodGet, path, uidViewerA, "")
	require.Contains(t, a.Body.String(), "My own question")
	require.NotContains(t, a.Body.String(), foreign)
	for _, privateKey := range []string{`"author"`, `"decidedBy"`, `"callIn"`, `"roomID"`, uidModerator} {
		require.NotContains(t, a.Body.String(), privateKey)
	}
	require.NotContains(t, a.Body.String(), uidViewerA)
	require.Contains(t, a.Header().Get("Cache-Control"), "private")
	require.Contains(t, a.Header().Get("Cache-Control"), "no-store")
	b := e.must(http.MethodGet, path, uidViewerB, "")
	require.Contains(t, b.Body.String(), foreign)
	require.Contains(t, b.Body.String(), own)
	require.NotContains(t, b.Body.String(), "My own question")
	require.Equal(t, 401, e.do(http.MethodGet, path, "", "").Code)
	for _, suffix := range []string{"?userID=other", "?code=x&code=y", "?code=one&after=x&after=y", "?code=bad%zz", "?code=" + e.code + "&userID=" + uidViewerA} {
		require.Equal(t, 400, e.do(http.MethodGet, PathMyShowParticipation+suffix, uidViewerB, "").Code, suffix)
	}
}
