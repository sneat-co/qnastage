package api4askstage

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// A question its author withdrew while it waited answers "withdrawn" to its
// author (the withdrawal, its repeat a second later, my_questions) and is
// treated as a rejected one by every other route: approve and reject answer
// its status, hide, present and finish answer 409 invalid_state, the vote
// 409 not_votable. No answer to anyone else carries its ID or its text.
func TestWithdrawnQuestion(t *testing.T) {
	e := newEnv(t)
	const text = "Withdraw this secret?"
	q := e.submit(uidAuthor, "w1", text)
	first := e.must(http.MethodPost, PathWithdrawQuestion, uidAuthor, e.questionBody(q))
	if strings.TrimSpace(first.Body.String()) != `{"status":"withdrawn"}` {
		t.Fatalf("withdraw: %q", first.Body)
	}
	if again := e.must(http.MethodPost, PathWithdrawQuestion, uidAuthor, e.questionBody(q)); !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) {
		t.Fatalf("withdraw repeated: %s then %s", first.Body, again.Body)
	}
	mine := e.must(http.MethodGet, PathMyQuestions+"?code="+e.code, uidAuthor, "")
	if !strings.Contains(mine.Body.String(), `{"id":"`+q+`","status":"withdrawn"}`) || strings.Contains(mine.Body.String(), text) {
		t.Fatalf("my_questions: %s", mine.Body)
	}
	cases := []struct {
		path, uid string
		status    int
		answer    string
	}{
		{PathApproveQuestion, uidModerator, 200, `"status":"withdrawn"`},
		{PathRejectQuestion, uidModerator, 200, `"status":"withdrawn"`},
		{PathHideQuestion, uidModerator, 409, `"code":"invalid_state"`},
		{PathPresentQuestion, uidHost, 409, `"code":"invalid_state"`},
		{PathFinishQuestion, uidHost, 409, `"code":"invalid_state"`},
		{PathVote, uidViewerB, 409, `"code":"not_votable"`},
	}
	var others []*bytes.Buffer
	for _, c := range cases {
		w := e.do(http.MethodPost, c.path, c.uid, e.questionBody(q))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Fatalf("%s: %d %s", c.path, w.Code, w.Body)
		}
		others = append(others, w.Body)
	}
	for _, p := range []string{e.path(PathHostBoard), e.path(PathLive), e.path("board/{code}/list/0"), e.path("board/{code}/page/0/99")} {
		others = append(others, e.must(http.MethodGet, p, uidHost, "").Body)
	}
	others = append(others, e.must(http.MethodGet, PathMyQuestions+"?code="+e.code, uidViewerB, "").Body)
	for i, b := range others {
		// The staff commands answer only a status, never the ID sent.
		if strings.Contains(b.String(), q) || strings.Contains(b.String(), text) || strings.Contains(b.String(), "Viewer w1") {
			t.Fatalf("answer %d carries the withdrawn question: %s", i, b)
		}
	}
}
