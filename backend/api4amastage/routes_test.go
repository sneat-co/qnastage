package api4amastage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/slugs"
)

// No response of any route, success or refusal, carries a Space ID, a
// happening ID, an account ID or the code claim's target, in its body or
// its headers.
func TestNoInternalIDsInAnyResponse(t *testing.T) {
	forbidden := append([]string{string(spaceID), showID, "uid-asker-"}, allUserIDs...)
	responses := scenario(t)
	if len(responses) < 30 {
		t.Fatalf("only %d responses", len(responses))
	}
	routes := map[string]bool{}
	for _, r := range responses {
		var all bytes.Buffer
		all.Write(r.w.Body.Bytes())
		for k, vs := range r.w.Header() {
			fmt.Fprintf(&all, "\n%s: %s", k, strings.Join(vs, ","))
		}
		for _, id := range forbidden {
			if bytes.Contains(all.Bytes(), []byte(id)) {
				t.Errorf("%s carries %q:\n%s", r.name, id, all.String())
			}
		}
		// The controls revision is on the staff board only.
		if board := strings.HasPrefix(r.name, "host_board"); board != bytes.Contains(all.Bytes(), []byte(`"rev":`)) {
			t.Errorf("%s: rev on the staff board only:\n%s", r.name, all.String())
		}
		routes[strings.SplitN(r.name, "_", 2)[0]] = true
	}
	// Every route answered at least once: the scan covers them all.
	for _, name := range []string{"live", "list", "page", "submit", "vote", "withdraw", "my", "host", "approve", "reject", "hide", "present", "finish", "set", "end", "error"} {
		if !routes[name] {
			t.Errorf("no response of %s in the scan", name)
		}
	}
}

// identity of the auth matrix: a user ID, "" for anonymous.
type identity struct{ name, uid string }

var identities = []identity{
	{"anonymous", ""}, {"signed-in non-member", uidOutsider}, {"Space member", uidMember},
	{"moderator", uidModerator}, {"host", uidHost}, {"owner", uidOwner},
}

// The auth matrix: every route × every identity, each on a fresh database.
// Public reads answer everyone; the audience's actions need sign-in; the
// moderator steps need a moderator (a Space contributor with the show's
// moderator role), the host or an organiser; the host steps need the host or
// an organiser.
func TestAuthMatrix(t *testing.T) {
	const (
		public    = "public"
		audience  = "audience"
		moderator = "moderator"
		host      = "host"
	)
	want := map[string]map[string]int{
		public:    {"anonymous": 200, "signed-in non-member": 200, "Space member": 200, "moderator": 200, "host": 200, "owner": 200},
		audience:  {"anonymous": 401, "signed-in non-member": 200, "Space member": 200, "moderator": 200, "host": 200, "owner": 200},
		moderator: {"anonymous": 401, "signed-in non-member": 403, "Space member": 403, "moderator": 200, "host": 200, "owner": 200},
		host:      {"anonymous": 401, "signed-in non-member": 403, "Space member": 403, "moderator": 403, "host": 200, "owner": 200},
	}
	type route struct {
		name, kind, method string
		// request prepares the state and returns the path and body.
		request func(e *env, uid string) (string, string)
	}
	pending := func(e *env, _ string) (string, string) {
		return PathApproveQuestion, e.questionBody(e.submit(uidViewerA, "p1", "Waiting?"))
	}
	routes := []route{
		{"live", public, http.MethodGet, func(e *env, _ string) (string, string) { return e.path(PathLive), "" }},
		{"list", public, http.MethodGet, func(e *env, _ string) (string, string) { return e.path("board/{code}/list/0"), "" }},
		{"page", public, http.MethodGet, func(e *env, _ string) (string, string) { return e.path("board/{code}/page/0/99"), "" }},
		{"submit", audience, http.MethodPost, func(e *env, _ string) (string, string) {
			return PathSubmitQuestion, `{"code":"` + e.code + `","requestID":"r","text":"Mine?","displayName":"Me"}`
		}},
		{"vote", audience, http.MethodPost, func(e *env, _ string) (string, string) {
			q := e.approved("v1")
			e.clock.t = e.clock.t.Add(6 * time.Second)
			return PathVote, `{"code":"` + e.code + `","questionID":"` + q + `"}`
		}},
		{"withdraw", audience, http.MethodPost, func(e *env, uid string) (string, string) {
			author := uid
			if author == "" {
				author = uidViewerA
			}
			return PathWithdrawQuestion, e.questionBody(e.submit(author, "w1", "Mine?"))
		}},
		{"my_questions", audience, http.MethodGet, func(e *env, _ string) (string, string) { return PathMyQuestions + "?code=" + e.code, "" }},
		{"host_board", moderator, http.MethodGet, func(e *env, _ string) (string, string) { return e.path(PathHostBoard), "" }},
		{"approve", moderator, http.MethodPost, pending},
		{"reject", moderator, http.MethodPost, func(e *env, uid string) (string, string) {
			_, body := pending(e, uid)
			return PathRejectQuestion, body
		}},
		{"hide", moderator, http.MethodPost, func(e *env, _ string) (string, string) { return PathHideQuestion, e.questionBody(e.approved("h1")) }},
		{"present", host, http.MethodPost, func(e *env, _ string) (string, string) {
			return PathPresentQuestion, e.questionBody(e.approved("p1"))
		}},
		{"finish", host, http.MethodPost, func(e *env, _ string) (string, string) {
			q := e.approved("f1")
			e.command(PathPresentQuestion, uidHost, q)
			return PathFinishQuestion, e.questionBody(q)
		}},
		{"set_submissions", host, http.MethodPost, func(e *env, _ string) (string, string) {
			return PathSetSubmissions, e.submissionsBody("closed")
		}},
		{"set_stream_watch", host, http.MethodPost, func(e *env, _ string) (string, string) {
			e.videoLevel()
			return PathSetStreamWatch, `{"code":"` + e.code + `","requestID":"w","watch":[{"platform":"twitch","channel":"thecreator"}]}`
		}},
		{"end_show", host, http.MethodPost, func(e *env, _ string) (string, string) {
			e.goLive()
			return PathEndShow, `{"code":"` + e.code + `"}`
		}},
	}
	for _, r := range routes {
		for _, id := range identities {
			t.Run(r.name+"/"+id.name, func(t *testing.T) {
				e := newEnv(t)
				fx := e.populate()
				path, body := r.request(e, id.uid)
				w := e.do(r.method, path, id.uid, body)
				if w.Code != want[r.kind][id.name] {
					t.Fatalf("%d %s, want %d", w.Code, w.Body, want[r.kind][id.name])
				}
				if r.kind != public && w.Header().Get("Cache-Control") != "private, no-store" {
					t.Fatalf("Cache-Control %q", w.Header().Get("Cache-Control"))
				}
				// No cell answers what its caller may not see: rejected,
				// withdrawn and hidden text and the rejected and withdrawn
				// questions to nobody; waiting
				// text and IDs and the controls revision only on the staff
				// board, to staff.
				var all bytes.Buffer
				all.Write(w.Body.Bytes())
				for k, vs := range w.Header() {
					fmt.Fprintf(&all, "\n%s: %s", k, strings.Join(vs, ","))
				}
				forbidden := append([]string{rejectedText, withdrawnText, hiddenText, fx.rejected, fx.withdrawn, string(spaceID), showID}, allUserIDs...)
				staffBoard := r.name == "host_board" && w.Code == http.StatusOK
				if staffBoard {
					if !strings.Contains(all.String(), pendingText) || !strings.Contains(all.String(), `"rev":`) {
						t.Fatalf("the staff board lacks the queue or rev: %s", all.String())
					}
				} else {
					forbidden = append(forbidden, pendingText, fx.pending, `"rev"`)
				}
				for _, s := range forbidden {
					if strings.Contains(all.String(), s) {
						t.Fatalf("the answer carries %q:\n%s", s, all.String())
					}
				}
				if r.name == "list" && !strings.Contains(all.String(), approvedText) {
					t.Fatalf("the list lacks the approved question: %s", all.String())
				}
			})
		}
	}
	// A token the verifier refuses, or one without a user, is not a sign-in.
	e := newEnv(t)
	for _, auth := range []string{"Bearer forged", "Bearer tok."} {
		r := httptest.NewRequest(http.MethodGet, RoutePrefix+PathMyQuestions+"?code="+e.code, nil)
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: %d %s", auth, w.Code, w.Body)
		}
	}
}

// Every command repeated answers the same body: the staff steps, the vote,
// the submit and End by their state, within the same second; the withdrawal
// after a second (its limiter token names the call).
func TestReplays(t *testing.T) {
	e := newEnv(t)
	q1 := e.approved("a1")
	q2 := e.submit(uidViewerB, "b1", "Second?")
	q3 := e.submit(uidViewerA, "a2", "Third?")
	e.clock.t = e.clock.t.Add(6 * time.Second)
	submit := `{"code":"` + e.code + `","requestID":"b2","text":"Fourth?","displayName":"Viewer B"}`
	steps := []struct{ path, uid, body string }{
		{PathSubmitQuestion, uidViewerB, submit},
		{PathApproveQuestion, uidModerator, e.questionBody(q1)},
		{PathVote, uidViewerB, `{"code":"` + e.code + `","questionID":"` + q1 + `","requestID":"v"}`},
		{PathRejectQuestion, uidModerator, e.questionBody(q2)},
		{PathPresentQuestion, uidHost, e.questionBody(q1)},
		{PathFinishQuestion, uidHost, e.questionBody(q1)},
		{PathHideQuestion, uidModerator, e.questionBody(q1)},
		{PathSetSubmissions, uidHost, ""}, // from the revision the board shows then
	}
	for _, s := range steps {
		if s.path == PathSetSubmissions {
			s.body = e.submissionsBody("paused")
		}
		first := e.must(http.MethodPost, s.path, s.uid, s.body)
		e.noTick = true
		again := e.must(http.MethodPost, s.path, s.uid, s.body)
		e.noTick = false
		if !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) {
			t.Fatalf("%s: %s then %s", s.path, first.Body, again.Body)
		}
	}
	first := e.must(http.MethodPost, PathWithdrawQuestion, uidViewerA, e.questionBody(q3))
	e.noTick = true
	if w := e.do(http.MethodPost, PathWithdrawQuestion, uidViewerA, e.questionBody(q3)); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("a withdrawal repeated in the second: %d %s", w.Code, w.Body)
	}
	e.noTick = false
	if again := e.must(http.MethodPost, PathWithdrawQuestion, uidViewerA, e.questionBody(q3)); !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) {
		t.Fatalf("withdraw: %s then %s", first.Body, again.Body)
	}
	e.goLive()
	end := `{"code":"` + e.code + `"}`
	first = e.must(http.MethodPost, PathEndShow, uidHost, end)
	e.noTick = true
	if again := e.must(http.MethodPost, PathEndShow, uidHost, end); !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) {
		t.Fatalf("end: %s then %s", first.Body, again.Body)
	}
	// After the count, End answers "ended".
	e.clock.t = e.clock.t.Add(time.Minute)
	e.must(http.MethodGet, e.path(PathLive), "", "") // starts the count in the background
	// Drain counts only: shutting down the API now correctly rejects later HTTP.
	f, err := e.api.Facade(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w := e.must(http.MethodPost, PathEndShow, uidHost, end); jsonField(t, w.Body.Bytes(), "state") != dbo4amastage.StampEnded {
		t.Fatalf("end after the count: %s", w.Body)
	}
}

func TestBodies(t *testing.T) {
	e := newEnv(t)
	q := e.approved("a1")
	cases := []struct {
		name, path, body string
		status           int
		code             string
	}{
		{"unknown field", PathVote, `{"code":"` + e.code + `","questionID":"` + q + `","as":"x"}`, 400, "bad_request"},
		{"two objects", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open"} {}`, 400, "bad_request"},
		{"trailing data", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open"}x`, 400, "bad_request"},
		{"trailing value", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open"} 7`, 400, "bad_request"},
		{"malformed", PathVote, `{"code":`, 400, "bad_request"},
		{"empty", PathVote, ``, 400, "bad_request"},
		{"null", PathVote, `null`, 400, "bad_request"},
		{"wrong type", PathVote, `{"code":7}`, 400, "bad_request"},
		{"trailing space is fine", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open"}` + " \n", 200, ""},
		{"over the cap", PathVote, `{"code":"` + strings.Repeat("x", MaxBodyBytes) + `"}`, 413, "body_too_large"},
		{"a long vote request ID", PathVote, `{"code":"` + e.code + `","questionID":"` + q + `","requestID":"` + strings.Repeat("r", 129) + `"}`, 400, "bad_request"},
		{"a long command request ID", PathHideQuestion, `{"code":"` + e.code + `","questionID":"` + q + `","requestID":"` + strings.Repeat("r", 129) + `"}`, 400, "bad_request"},
		{"a long submissions request ID", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open","requestID":"` + strings.Repeat("r", 129) + `"}`, 400, "bad_request"},
		{"a long End request ID", PathEndShow, `{"code":"` + e.code + `","requestID":"` + strings.Repeat("r", 129) + `"}`, 400, "bad_request"},
		{"no rev", PathSetSubmissions, `{"code":"` + e.code + `","submissions":"paused"}`, 400, "bad_request"},
		{"a negative rev", PathSetSubmissions, `{"code":"` + e.code + `","rev":-1,"submissions":"paused"}`, 400, "bad_request"},
		{"rev not a number", PathSetSubmissions, `{"code":"` + e.code + `","rev":"0","submissions":"paused"}`, 400, "bad_request"},
		{"a key twice", PathSetSubmissions, `{"code":"zzzzzz","code":"` + e.code + `","rev":0,"submissions":"open"}`, 400, "bad_request"},
		{"a key twice in another case", PathSetSubmissions, `{"code":"` + e.code + `","Code":"zzzzzz","rev":0,"submissions":"open"}`, 400, "bad_request"},
		{"a field in another case", PathSetSubmissions, `{"Code":"` + e.code + `","rev":0,"submissions":"open"}`, 400, "bad_request"},
		{"a key that folds to a field", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open","\u017Fubmissions":"closed"}`, 400, "bad_request"},
		{"a key that folds to a field, raw", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open","ſubmissions":"closed"}`, 400, "bad_request"},
		{"a nested object", PathSetSubmissions, `{"code":"` + e.code + `","rev":{"a":1},"submissions":"open"}`, 400, "bad_request"},
		{"a nested value skipped whole", PathSetSubmissions, `{"x":[{"code":1}],"code":"` + e.code + `","rev":0,"submissions":"open"}`, 400, "bad_request"},
		{"an array", PathSetSubmissions, `[{"code":"` + e.code + `"}]`, 400, "bad_request"},
		{"a number", PathSetSubmissions, `7`, 400, "bad_request"},
		{"a string", PathSetSubmissions, `"code"`, 400, "bad_request"},
		{"cut in a key", PathSetSubmissions, `{"code":"` + e.code + `","re`, 400, "bad_request"},
		{"cut after a key", PathSetSubmissions, `{"code":`, 400, "bad_request"},
		{"cut in an array", PathSetSubmissions, `{"x":[1,`, 400, "bad_request"},
		{"an object closed as an array", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"open"]`, 400, "bad_request"},
		{"cut before the end", PathSetSubmissions, `{"code":"` + e.code + `"`, 400, "bad_request"},
		{"a key not a string", PathSetSubmissions, `{1:2}`, 400, "bad_request"},
		{"unknown submissions", PathSetSubmissions, `{"code":"` + e.code + `","rev":0,"submissions":"later"}`, 400, "bad_request"},
		{"a question too long", PathSubmitQuestion, `{"code":"` + e.code + `","requestID":"r","text":"` + strings.Repeat("é", 301) + `","displayName":"V"}`, 400, "bad_request"},
		{"End before live", PathEndShow, `{"code":"` + e.code + `"}`, 409, "show_not_started"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := e.do(http.MethodPost, c.path, uidOwner, c.body)
			if w.Code != c.status || (c.code != "" && !strings.Contains(w.Body.String(), `"code":"`+c.code+`"`)) {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		})
	}
	// A body without a length is capped while it is read.
	r := httptest.NewRequest(http.MethodPost, RoutePrefix+PathVote, strings.NewReader(`{"code":"`+strings.Repeat("x", MaxBodyBytes)+`"}`))
	r.ContentLength = -1
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token(uidOwner))
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked over the cap: %d %s", w.Code, w.Body)
	}
	// A declared length over the cap is refused before anything is read,
	// even when the body sent is small.
	r = httptest.NewRequest(http.MethodPost, RoutePrefix+PathSetSubmissions, strings.NewReader(`{"code":"`+e.code+`","rev":0,"submissions":"open"}`))
	r.ContentLength = MaxBodyBytes + 1
	r.Header.Set("Authorization", "Bearer "+token(uidOwner))
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("declared over the cap: %d %s", w.Code, w.Body)
	}
	// The largest valid question fits: 300 four-byte characters as escapes,
	// a 40-character name the same way.
	e.clock.t = e.clock.t.Add(time.Second)
	text := strings.Repeat(`\ud83d\ude00`, 300)
	name := strings.Repeat(`\ud83d\ude00`, 40)
	w = e.do(http.MethodPost, PathSubmitQuestion, uidViewerB, `{"code":"`+e.code+`","requestID":"`+strings.Repeat("r", 128)+`","text":"`+text+`","displayName":"`+name+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("the largest question: %d %s", w.Code, w.Body)
	}
	// my_questions needs its code.
	if w := e.do(http.MethodGet, PathMyQuestions, uidViewerB, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("my_questions without a code: %d", w.Code)
	}
}

func TestMethodsAndPaths(t *testing.T) {
	e := newEnv(t)
	gets := []string{e.path(PathLive), e.path("board/{code}/list/0"), e.path("board/{code}/page/0/0"), PathMyQuestions, e.path(PathHostBoard)}
	gets = append(gets, PathPlanningShows+"?spaceID="+string(spaceID), PathShowByCode)
	posts := []string{PathSubmitQuestion, PathVote, PathWithdrawQuestion, PathApproveQuestion, PathRejectQuestion, PathHideQuestion,
		PathPresentQuestion, PathFinishQuestion, PathSetSubmissions, PathEndShow,
		PathCreateShow, PathEditShow, PathDeleteShow, PathSetShowDate, PathChangeShowDate, PathRemoveShowDate, PathPublishShow, PathCancelShow, PathStartShow, PathStartVideoShow}
	for _, p := range gets {
		for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodHead} {
			if w := e.do(m, p, uidOwner, "{}"); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("%s %s: %d %v", m, p, w.Code, w.Header())
			}
		}
	}
	for _, p := range posts {
		if w := e.do(http.MethodGet, p, uidOwner, ""); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodPost {
			t.Fatalf("GET %s: %d %v", p, w.Code, w.Header())
		}
	}
	for _, p := range []string{"", "board", "board/" + e.code, "board/" + e.code + "/live/", "board/" + e.code + "/list", "nope",
		"board/" + e.code + "/list/01", "board/" + e.code + "/list/-1", "board/" + e.code + "/list/abc", "board/" + e.code + "/list/1234567890",
		"board/" + e.code + "/page/01/0", "board/" + e.code + "/page/x/0", "board/" + e.code + "/page/0/x"} {
		w := e.do(http.MethodGet, p, "", "")
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"not_found"`) || w.Header().Get("CDN-Cache-Control") != "" {
			t.Fatalf("GET %q: %d %s %v", p, w.Code, w.Body, w.Header())
		}
	}
}

// Unknown, malformed and retired codes answer the same bytes on every public
// route, and per-user routes the same refusal without the 60 s copy.
func TestNotFoundIsTheSameForEveryUnknownCode(t *testing.T) {
	e := newEnv(t)
	retired := e.code
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return slugs.Release(ctx, tx, slugs.Namespace{ExtensionID: const4amastage.ExtensionID, Kind: const4amastage.ShowSlugKind}, retired)
	}); err != nil {
		t.Fatal(err)
	}
	var want string
	for _, code := range []string{"zzzzzz", "ab", "ZZZZZZ", retired} {
		for _, p := range []string{"board/" + code + "/live", "board/" + code + "/list/0", "board/" + code + "/page/0/0"} {
			got := string(goldenOf(e.do(http.MethodGet, p, "", "")))
			if want == "" {
				want = got
			}
			if got != want || !strings.Contains(got, `"status": 404`) || !strings.Contains(got, "max-age=60") {
				t.Fatalf("%s:\n%s\nwant\n%s", p, got, want)
			}
		}
		w := e.do(http.MethodGet, PathMyQuestions+"?code="+code, uidViewerA, "")
		if w.Code != http.StatusNotFound || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("CDN-Cache-Control") != "" {
			t.Fatalf("my_questions %s: %d %v", code, w.Code, w.Header())
		}
	}
}

func TestLiveCacheAndTag(t *testing.T) {
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		state string
		start time.Time
		want  int
	}{
		{dbo4amastage.StampLive, time.Time{}, 5},
		{dbo4amastage.StampEnding, time.Time{}, 5},
		{dbo4amastage.StampScheduled, time.Time{}, 300},
		{dbo4amastage.StampScheduled, at.Add(time.Hour + time.Second), 300},
		{dbo4amastage.StampScheduled, at.Add(time.Hour), 60},
		{dbo4amastage.StampScheduled, at.Add(-time.Hour), 60},
		{dbo4amastage.StampEnded, time.Time{}, 300},
		{dbo4amastage.StampCancelled, time.Time{}, 300},
	} {
		a := &facade4amastage.LiveAnswer{State: c.state, AsOf: at, Header: facade4amastage.LiveHeader{Start: c.start}}
		if got := liveSeconds(a); got != c.want {
			t.Errorf("%s, start %v: %d, want %d", c.state, c.start, got, c.want)
		}
	}
	// The tag leaves asOf out: two builds of the same content share it, a
	// change of content changes it, and asOf goes in its own header.
	e := newEnv(t)
	w1 := e.must(http.MethodGet, e.path(PathLive), "", "")
	w2 := e.must(http.MethodGet, e.path(PathLive), "", "")
	if w1.Header().Get("ETag") != w2.Header().Get("ETag") || w1.Header().Get(AsOfHeader) == w2.Header().Get(AsOfHeader) ||
		jsonField(t, w2.Body.Bytes(), "asOf") != strings.TrimSuffix(w2.Header().Get(AsOfHeader), "") {
		t.Fatalf("tags %v / %v", w1.Header(), w2.Header())
	}
	e.approved("a1")
	if w3 := e.must(http.MethodGet, e.path(PathLive), "", ""); w3.Header().Get("ETag") == w1.Header().Get("ETag") {
		t.Fatal("a change of content kept the tag")
	}
}

func TestErrorTable(t *testing.T) {
	cases := []struct {
		err        error
		status     int
		code       string
		retryAfter string
		limit      string
	}{
		{facade4amastage.ErrNotStartedLimit, 409, "limit_reached", "", "notStarted"},
		{facade4amastage.ErrPerDayLimit, 409, "limit_reached", "", "perDay"},
		{facade4amastage.ErrMovesLimit, 409, "limit_reached", "", "moves"},
		{facade4amastage.ErrShowEntryExists, 409, "already_dated", "", ""},
		{facade4amastage.ErrShowEntryNotFound, 409, "no_calendar_entry", "", ""},
		{facade4amastage.ErrCalendarUnavailable, 503, "unavailable", "", ""},
		{fmt.Errorf("%w: the calendar entry has no start", facade4amastage.ErrCalendarUnavailable), 503, "unavailable", "", ""},
		{facade4amastage.ErrVideoNotAvailable, 409, "video_not_available", "", ""},
		{facade4amastage.ErrStartPassed, 409, "start_passed", "", ""},
		{facade4amastage.ErrUnauthenticated, 401, "unauthenticated", "", ""},
		{fmt.Errorf("%w: x", facade.ErrUnauthorized), 401, "unauthenticated", "", ""},
		{facade4amastage.ErrForbidden, 403, "forbidden", "", ""},
		{facade4amastage.ErrShowNotFound, 404, "show_not_found", "", ""},
		{facade4amastage.ErrQuestionNotFound, 404, "question_not_found", "", ""},
		{facade4amastage.ErrGuestInviteInvalid, 404, "guest_invite_invalid", "", ""},
		{facade4amastage.ErrGuestInviteClosed, 410, "guest_invite_closed", "", ""},
		{facade4amastage.ErrGuestInviteNeedsAccount, 403, "full_sign_in_required", "", ""},
		{facade4amastage.ErrGuestInviteNotYet, 409, "guest_invite_not_yet", "", ""},
		{facade4amastage.ErrGuestInviteLimit, 409, "limit_reached", "", "guestInvites"},
		{facade4amastage.ErrGuestInvitesUnavailable, 503, "guest_invites_unavailable", "", ""},
		{errNoRoute, 404, "not_found", "", ""},
		{errors.Join(facade4amastage.ErrBadRequest, errors.New("spaceID x")), 400, "bad_request", "", ""},
		{errBadBody, 400, "bad_request", "", ""},
		{errBodyTooLarge, 413, "body_too_large", "", ""},
		{facade4amastage.ErrTooFast, 429, "too_fast", "1", ""},
		{errors.Join(facade4amastage.ErrTryAgain, errors.New("read")), 503, "try_again", "2", ""},
		{facade4amastage.ErrNoFreeCode, 503, "try_again", "2", ""},
		{context.Canceled, 503, "try_again", "2", ""},
		{fmt.Errorf("tx: %w", context.DeadlineExceeded), 503, "try_again", "2", ""},
		{facade4amastage.ErrShowEnded, 409, "show_ended", "", ""},
		{facade4amastage.ErrShowNotStarted, 409, "show_not_started", "", ""},
		{facade4amastage.ErrSubmissionsClosed, 409, "submissions_closed", "", ""},
		{facade4amastage.ErrTooManyWaiting, 409, "too_many_waiting", "", ""},
		{facade4amastage.ErrListFull, 409, "list_full", "", ""},
		{facade4amastage.ErrNotVotable, 409, "not_votable", "", ""},
		{facade4amastage.ErrCountNotDue, 409, "count_not_due", "", ""},
		{facade4amastage.ErrStale, 409, "stale", "", ""},
		{fmt.Errorf("%w: the question on air, q_1, is approved", facade4amastage.ErrInvalidState), 409, "invalid_state", "", ""},
		{errNoVerifier, 503, "unavailable", "", ""},
		{errShutDown, 503, "unavailable", "", ""},
		{methodNotAllowed{allow: "GET"}, 405, "method_not_allowed", "", ""},
		{errors.New("firestore: deadline at spaces/" + string(spaceID)), 503, "unavailable", "", ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		writeError(w, httptest.NewRequest(http.MethodGet, "/", nil), c.err, perUser)
		want := map[string]any{"code": c.code, "message": classify(c.err).Message}
		if c.limit != "" {
			want["limit"] = c.limit
		}
		if w.Code != c.status || jsonField(t, w.Body.Bytes(), "error") != fmt.Sprint(want) ||
			w.Header().Get("Retry-After") != c.retryAfter {
			t.Errorf("%v: %d %s %q", c.err, w.Code, w.Body, w.Header().Get("Retry-After"))
		}
		if strings.Contains(w.Body.String(), "spaces/") || strings.Contains(w.Body.String(), "amastage:") {
			t.Errorf("%v: the facade's text reached the body: %s", c.err, w.Body)
		}
	}
	if (methodNotAllowed{}).Error() == "" {
		t.Error("the method refusal has no text for the log")
	}
	// Every exported facade error is in the table (none falls to "unavailable").
	for _, err := range []error{facade4amastage.ErrBadRequest, facade4amastage.ErrUnauthenticated, facade4amastage.ErrForbidden,
		facade4amastage.ErrTooFast, facade4amastage.ErrTryAgain, facade4amastage.ErrShowNotFound,
		facade4amastage.ErrQuestionNotFound, facade4amastage.ErrShowEnded, facade4amastage.ErrSubmissionsClosed, facade4amastage.ErrTooManyWaiting,
		facade4amastage.ErrListFull, facade4amastage.ErrNotVotable, facade4amastage.ErrInvalidState,
		facade4amastage.ErrNoFreeCode, facade4amastage.ErrCountNotDue, facade4amastage.ErrShowNotStarted, facade4amastage.ErrStale,
		facade4amastage.ErrNotStartedLimit, facade4amastage.ErrPerDayLimit,
		facade4amastage.ErrMovesLimit, facade4amastage.ErrShowEntryExists, facade4amastage.ErrShowEntryNotFound,
		facade4amastage.ErrVideoNotAvailable, facade4amastage.ErrStartPassed,
		facade4amastage.ErrGuestInviteInvalid, facade4amastage.ErrGuestInviteClosed, facade4amastage.ErrGuestInviteLimit,
		facade4amastage.ErrGuestInviteNeedsAccount, facade4amastage.ErrGuestInviteNotYet} {
		if classify(err) == unavailable {
			t.Errorf("%v is not in the table", err)
		}
	}
}

// failingRoles fails every role read: the staff routes answer 503.
type failingRoles struct{}

func (failingRoles) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	return nil, errors.New("calendarius unavailable")
}

func TestLifecycle(t *testing.T) {
	e := newEnv(t)
	var registered []string
	e.api.RegisterHttpRoutes(func(method, path string, _ http.HandlerFunc) { registered = append(registered, method+" "+path) })
	if fmt.Sprint(registered) != "[GET /v0/amastage/*path POST /v0/amastage/*path]" {
		t.Fatalf("registered %v", registered)
	}
	// A database not ready answers 503 for that request; the next one builds the facade.
	ready := false
	e.api = New(func(context.Context) (dal.DB, error) {
		if !ready {
			return nil, errors.New("not ready")
		}
		return e.db, nil
	}, options(e.clock, 3))
	w := e.do(http.MethodGet, e.path(PathLive), "", "")
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("CDN-Cache-Control") != "" {
		t.Fatalf("not ready: %d %v", w.Code, w.Header())
	}
	ready = true
	e.must(http.MethodGet, e.path(PathLive), "", "")
	if err := e.api.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Shut down before the first request: nothing to stop, and no facade afterwards.
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, facade4amastage.Options{Now: e.clock.now})
	if err := e.api.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w := e.do(http.MethodGet, e.path(PathLive), "", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("after shutdown: %d", w.Code)
	}
	// A port that fails answers 503 "unavailable", without its text.
	o := options(e.clock, 4)
	o.Roles = failingRoles{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	if w := e.do(http.MethodGet, e.path(PathHostBoard), uidHost, ""); w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "calendarius") {
		t.Fatalf("failing port: %d %s", w.Code, w.Body)
	}
	// No sign-in verifier: the signed-in routes answer 503, the public ones work.
	apicore.GetAuthTokenFromHttpRequest = nil
	if w := e.do(http.MethodGet, PathMyQuestions+"?code="+e.code, uidViewerA, ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("no verifier: %d", w.Code)
	}
	e.must(http.MethodGet, e.path(PathLive), "", "")
	// On a signed-in route, an origin the platform does not know is refused
	// before anything runs; a known one is echoed, with Vary: Origin.
	r := httptest.NewRequest(http.MethodGet, RoutePrefix+PathMyQuestions+"?code="+e.code, nil)
	r.Header.Set("Origin", foreignOrigin)
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || w.Header().Get("Vary") != "Origin" {
		t.Fatalf("unknown origin: %d %v", w.Code, w.Header())
	}
	r.Header.Set("Origin", allowedOrigin)
	w = httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	if w.Header().Get("Access-Control-Allow-Origin") != allowedOrigin || w.Header().Get("Vary") != "Origin" {
		t.Fatalf("known origin: %d %v", w.Code, w.Header())
	}
	// The default count failure hook logs and returns.
	logCountFailure(testShow, errors.New("x"))
}

// The edge itself refuses a verified token without a user ID: it never
// hands the facade an empty caller.
func TestCallerNeedsAUserID(t *testing.T) {
	useFakeVerifier(t)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer tok.")
	if _, c, err := caller(httptest.NewRecorder(), r); !errors.Is(err, facade4amastage.ErrUnauthenticated) || c.UserID != "" {
		t.Fatalf("%+v %v", c, err)
	}
	r.Header.Set("Authorization", "Bearer "+token(uidViewerA))
	if _, c, err := caller(httptest.NewRecorder(), r); err != nil || c.UserID != uidViewerA {
		t.Fatalf("%+v %v", c, err)
	}
}

// Every body must be sent as JSON; the platform's own errors aside, a body
// of another type is refused before it is read.
func TestBodiesMustBeJSON(t *testing.T) {
	e := newEnv(t)
	body := `{"code":"` + e.code + `","rev":0,"submissions":"open"}`
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded", "application/jsonx", "application/json; charset"} {
		r := httptest.NewRequest(http.MethodPost, RoutePrefix+PathSetSubmissions, strings.NewReader(body))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		r.Header.Set("Authorization", "Bearer "+token(uidOwner))
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"bad_request"`) {
			t.Fatalf("%q: %d %s", ct, w.Code, w.Body)
		}
	}
	for _, ct := range []string{"application/json", "application/json; charset=utf-8", "Application/JSON"} {
		e.clock.tick()
		r := httptest.NewRequest(http.MethodPost, RoutePrefix+PathSetSubmissions, strings.NewReader(body))
		r.Header.Set("Content-Type", ct)
		r.Header.Set("Authorization", "Bearer "+token(uidOwner))
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%q: %d %s", ct, w.Code, w.Body)
		}
	}
}

// A staff command repeated late, after another staff decision, never undoes
// it. set_submissions carries the revision seen and answers 409 "stale"; the
// question commands are one-way or conditional on the question's state, so a
// late repeat answers the current status, or 409 invalid_state, and changes
// nothing public (the board's v stays).
func TestDelayedReplays(t *testing.T) {
	e := newEnv(t)
	v := func() string { return jsonField(t, e.must(http.MethodGet, e.path(PathLive), "", "").Body.Bytes(), "v") }
	unchanged := func(name string, before string) {
		t.Helper()
		if after := v(); after != before {
			t.Fatalf("%s: the late repeat changed the show (v %s to %s)", name, before, after)
		}
	}
	// set_submissions: A pauses (its answer lost), B reopens, A's repeat.
	a := e.submissionsBody("paused")
	e.must(http.MethodPost, PathSetSubmissions, uidHost, a)
	e.must(http.MethodPost, PathSetSubmissions, uidOwner, e.submissionsBody("open"))
	before := v()
	w := e.do(http.MethodPost, PathSetSubmissions, uidHost, a)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"code":"stale"`) {
		t.Fatalf("A's late pause: %d %s", w.Code, w.Body)
	}
	unchanged("set_submissions", before)
	// An exact repeat of B's reopen, with its old revision, is a success.
	e.must(http.MethodPost, PathSetSubmissions, uidOwner, strings.Replace(a, `"paused"`, `"open"`, 1))
	unchanged("an exact repeat", before)
	// Present, finish and a hide on air move the revision.
	q1, q2 := e.approved("d1"), e.approved("d2")
	for _, step := range []struct{ path, uid, q string }{
		{PathPresentQuestion, uidHost, q1}, {PathFinishQuestion, uidHost, q1},
		{PathPresentQuestion, uidHost, q2}, {PathHideQuestion, uidModerator, q2},
	} {
		old := e.submissionsBody("paused")
		e.command(step.path, step.uid, step.q)
		if w := e.do(http.MethodPost, PathSetSubmissions, uidHost, old); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"stale"`) {
			t.Fatalf("pause from before %s: %d %s", step.path, w.Code, w.Body)
		}
	}
	// approve after hide: the current status, nothing changes.
	before = v()
	if s := e.command(PathApproveQuestion, uidModerator, q2); s != dbo4amastage.QuestionHidden {
		t.Fatalf("approve after hide: %s", s)
	}
	unchanged("approve after hide", before)
	// reject after approve: the current status.
	q3 := e.approved("d3")
	before = v()
	if s := e.command(PathRejectQuestion, uidModerator, q3); s != dbo4amastage.QuestionApproved {
		t.Fatalf("reject after approve: %s", s)
	}
	unchanged("reject after approve", before)
	// present after finish: refused, the finished question stays finished.
	before = v()
	if w := e.do(http.MethodPost, PathPresentQuestion, uidHost, e.questionBody(q1)); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"invalid_state"`) {
		t.Fatalf("present after finish: %d %s", w.Code, w.Body)
	}
	unchanged("present after finish", before)
	// finish after the next question went on air: a no-op, the next stays on air.
	q4 := e.approved("d4")
	e.command(PathPresentQuestion, uidHost, q3)
	e.command(PathPresentQuestion, uidHost, q4) // finishes q3
	before = v()
	if s := e.command(PathFinishQuestion, uidHost, q3); s != dbo4amastage.QuestionFinished {
		t.Fatalf("finish after present over: %s", s)
	}
	unchanged("finish after present over", before)
	if cur := jsonField(t, e.must(http.MethodGet, e.path(PathLive), "", "").Body.Bytes(), "current"); cur != q4 {
		t.Fatalf("the question on air is %s, want %s", cur, q4)
	}
	// hide after hide: a no-op.
	before = v()
	e.command(PathHideQuestion, uidModerator, q2)
	unchanged("hide after hide", before)
	// End after End: one-way, a no-op.
	e.goLive()
	end := `{"code":"` + e.code + `"}`
	e.must(http.MethodPost, PathEndShow, uidHost, end)
	before = v()
	e.must(http.MethodPost, PathEndShow, uidOwner, end)
	unchanged("end after end", before)
}

// failingBody fails while the body is read.
type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// An empty JSON body, or a body that cannot be read, is a bad request.
func TestBodiesEmptyOrUnreadable(t *testing.T) {
	e := newEnv(t)
	for name, body := range map[string]io.Reader{"empty": strings.NewReader(""), "a close bracket": strings.NewReader("}"), "unreadable": failingBody{}} {
		r := httptest.NewRequest(http.MethodPost, RoutePrefix+PathEndShow, body)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token(uidOwner))
		w := httptest.NewRecorder()
		e.api.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "reset") {
			t.Fatalf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

const (
	allowedOrigin = "http://localhost:4200"
	foreignOrigin = "https://unknown.example"
)

// The public reads and every JSON not-found answer the same headers and
// bytes whatever the request's Origin: none, a known one, a foreign one, and
// the host's echo set before the handler (httphost.WrapWith) replaced.
// Never an echo, never credentials.
func TestPublicReadsSameForEveryOrigin(t *testing.T) {
	e := newEnv(t)
	e.populate()
	e.noTick = true // the same moment, so the same asOf
	paths := []string{e.path(PathLive), e.path("board/{code}/list/0"), e.path("board/{code}/page/0/0"), e.path("board/{code}/page/0/99"),
		"board/zzzzzz/live", "board/" + e.code + "/list/x", "nope", "board//" + e.code + "/live", "board/./" + e.code + "/live",
		"board/" + e.code + "/../" + e.code + "/live", "board/" + e.code + "/live/."}
	for _, p := range paths {
		var want string
		for _, origin := range []string{"", allowedOrigin, foreignOrigin} {
			r := httptest.NewRequest(http.MethodGet, RoutePrefix+p, nil)
			w := httptest.NewRecorder()
			if origin != "" {
				r.Header.Set("Origin", origin)
				w.Header().Set("Access-Control-Allow-Origin", origin) // the host's echo
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			e.api.ServeHTTP(w, r)
			got := fmt.Sprint(w.Code, w.Header(), w.Body.String())
			if w.Header().Get("Access-Control-Allow-Origin") != "*" || w.Header().Get("Access-Control-Allow-Credentials") != "" ||
				w.Code == http.StatusForbidden || w.Code == http.StatusMovedPermanently || w.Code == http.StatusTemporaryRedirect {
				t.Fatalf("%s from %q: %s", p, origin, got)
			}
			if want == "" {
				want = got
			} else if got != want {
				t.Fatalf("%s from %q:\n%s\nwant\n%s", p, origin, got, want)
			}
		}
	}
	// A path that is not clean is the JSON not-found, never a redirect.
	for _, p := range []string{"board//" + e.code + "/live", "board/./" + e.code + "/live", "board/x/../" + e.code + "/live", "/" + PathSubmitQuestion} {
		w := e.do(http.MethodGet, p, uidOwner, "")
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"not_found"`) || w.Header().Get("Location") != "" {
			t.Fatalf("%s: %d %v %s", p, w.Code, w.Header(), w.Body)
		}
	}
}

// set_stream_watch: the stored list comes back, the live answer carries it,
// a bad list is 400, and an empty list clears it.
func TestSetStreamWatch(t *testing.T) {
	e := newEnv(t)
	// A text show has no watch links.
	text := `{"code":"` + e.code + `","requestID":"t","watch":[]}`
	if w := e.do(http.MethodPost, PathSetStreamWatch, uidHost, text); w.Code != http.StatusConflict {
		t.Fatalf("text show: %d %s", w.Code, w.Body)
	}
	e.videoLevel()
	body := func(watch string) string {
		return `{"code":"` + e.code + `","requestID":"w","watch":` + watch + `}`
	}
	w := e.must(http.MethodPost, PathSetStreamWatch, uidHost, body(`[{"platform":"youtube","videoID":"dQw4w9WgXcQ"},{"platform":"twitch","channel":"thecreator","source":"viewer"}]`))
	want := `{"watch":[{"platform":"youtube","videoID":"dQw4w9WgXcQ","source":"host"},{"platform":"twitch","channel":"thecreator","source":"host"}]}`
	if strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("answer %s", w.Body)
	}
	live := e.must(http.MethodGet, e.path(PathLive), "", "")
	if !strings.Contains(live.Body.String(), `"watch":[{"platform":"youtube","videoID":"dQw4w9WgXcQ","source":"host"}`) {
		t.Fatalf("live %s", live.Body)
	}
	for _, bad := range []string{`[{"platform":"vimeo"}]`, `[{"platform":"youtube","videoID":"short"}]`} {
		if w := e.do(http.MethodPost, PathSetStreamWatch, uidHost, body(bad)); w.Code != 400 || !strings.Contains(w.Body.String(), "bad_request") {
			t.Fatalf("%s: %d %s", bad, w.Code, w.Body)
		}
	}
	if w := e.do(http.MethodPost, PathSetStreamWatch, uidHost, `{"code":"`+e.code+`","watch":[]}`); w.Code != 400 {
		t.Fatalf("no request ID: %d %s", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, PathSetStreamWatch, uidHost, body(`[{"platform":"twitch","channel":"thecreator","extra":1}]`)); w.Code != 400 {
		t.Fatalf("an unknown field: %d %s", w.Code, w.Body)
	}
	w = e.must(http.MethodPost, PathSetStreamWatch, uidHost, body(`[]`))
	if strings.TrimSpace(w.Body.String()) != `{"watch":[]}` {
		t.Fatalf("clear %s", w.Body)
	}
}

// videoLevel makes the test show a video show (watch links are a video show's).
func (e *env) videoLevel() {
	e.update(dal4amastage.NewShowKey(testShow), update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}))
}
