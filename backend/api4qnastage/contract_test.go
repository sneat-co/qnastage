package api4qnastage

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "rewrite the contract golden files")

// recorded is one named response of the scenario.
type recorded struct {
	name string
	w    *httptest.ResponseRecorder
}

// contractHeaders are the headers the contract pins.
var contractHeaders = []string{"Access-Control-Allow-Credentials", "Access-Control-Allow-Origin", "Access-Control-Expose-Headers", "Allow", "CDN-Cache-Control", "Cache-Control", "Content-Type", "ETag", "Retry-After", "Vary", AsOfHeader}

// golden is a response as its contract file holds it.
type golden struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    json.RawMessage   `json:"body"`
}

func goldenOf(w *httptest.ResponseRecorder) []byte {
	g := golden{Status: w.Code, Headers: map[string]string{}, Body: w.Body.Bytes()}
	for _, h := range contractHeaders {
		if v := w.Header().Get(h); v != "" {
			g.Headers[h] = v
		}
	}
	b, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

func jsonField(t *testing.T, body []byte, field string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return fmt.Sprint(m[field])
}

// scenario calls every route once or more, as the pages would, and returns
// every response by name: successes and the refusals the contract pins.
func scenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	q := func(id string) string { return e.questionBody(id) }

	rec("live_scheduled", e.must(http.MethodGet, e.path(PathLive), "", ""))
	q1 := jsonField(t, rec("submit_question", e.must(http.MethodPost, PathSubmitQuestion, uidViewerA,
		`{"code":"`+e.code+`","requestID":"rq-a1","text":"How do you light a small room?","displayName":"Viewer A"}`)).Body.Bytes(), "id")
	rec("my_questions", e.must(http.MethodGet, PathMyQuestions+"?code="+e.code, uidViewerA, ""))
	rec("my_show_participation", e.must(http.MethodGet, PathMyShowParticipation+"?code="+e.code, uidViewerA, ""))
	rec("host_board_moderator", e.must(http.MethodGet, e.path(PathHostBoard), uidModerator, ""))
	rec("approve_question", e.must(http.MethodPost, PathApproveQuestion, uidModerator, q(q1)))
	q2 := e.submit(uidViewerB, "rq-b1", "Is the replay free?")
	rec("reject_question", e.must(http.MethodPost, PathRejectQuestion, uidModerator, q(q2)))
	rec("list", e.must(http.MethodGet, e.path("board/{code}/list/1"), "", ""))
	rec("list_not_yet", e.must(http.MethodGet, e.path("board/{code}/list/99"), "", ""))
	rec("page_not_closed", e.do(http.MethodGet, e.path("board/{code}/page/0/1"), "", ""))
	rec("page_not_yet", e.must(http.MethodGet, e.path("board/{code}/page/0/99"), "", ""))
	rec("vote", e.must(http.MethodPost, PathVote, uidViewerB, `{"code":"`+e.code+`","questionID":"`+q1+`"}`))
	q4 := e.submit(uidViewerB, "rq-b2", "What is next season about?")
	e.command(PathApproveQuestion, uidModerator, q4)
	e.clock.t = e.clock.t.Add(5 * time.Second) // the vote copy of T2 is up to 5 s old
	e.must(http.MethodPost, PathVote, uidViewerA, `{"code":"`+e.code+`","questionID":"`+q4+`","requestID":"rq-v1"}`)
	q5 := e.submit(uidViewerB, "rq-b3", "Still waiting?")
	rec("present_question", e.must(http.MethodPost, PathPresentQuestion, uidHost, q(q1)))
	rec("finish_question", e.must(http.MethodPost, PathFinishQuestion, uidHost, q(q1)))
	rec("hide_question", e.must(http.MethodPost, PathHideQuestion, uidModerator, q(q1)))
	q3 := e.submit(uidViewerA, "rq-a2", "Which camera do you use?")
	rec("withdraw_question", e.must(http.MethodPost, PathWithdrawQuestion, uidViewerA, q(q3)))
	e.noTick = true // a read: the clock stays, so the later answers keep their times
	rec("my_questions_withdrawn", e.must(http.MethodGet, PathMyQuestions+"?code="+e.code, uidViewerA, ""))
	e.noTick = false
	rev := e.boardRev()
	rec("set_submissions", e.must(http.MethodPost, PathSetSubmissions, uidHost, `{"code":"`+e.code+`","rev":`+rev+`,"submissions":"paused","requestID":"rq-s1"}`))
	rec("error_stale", e.do(http.MethodPost, PathSetSubmissions, uidOwner, `{"code":"`+e.code+`","rev":`+rev+`,"submissions":"open","requestID":"rq-s2"}`))
	e.goLive()
	rec("live_live", e.must(http.MethodGet, e.path(PathLive), "", ""))
	rec("end_show", e.must(http.MethodPost, PathEndShow, uidOwner, `{"code":"`+e.code+`","requestID":"rq-e1"}`))
	rec("host_board_host", e.must(http.MethodGet, e.path(PathHostBoard), uidHost, ""))
	rec("live_ending", e.must(http.MethodGet, e.path(PathLive), "", ""))

	// Refusals.
	rec("error_unknown_code", e.do(http.MethodGet, "board/zzzzzz/live", "", ""))
	rec("error_unauthenticated", e.do(http.MethodPost, PathVote, "", q(q1)))
	rec("error_forbidden", e.do(http.MethodPost, PathPresentQuestion, uidModerator, q(q1)))
	rec("error_show_ended", e.do(http.MethodPost, PathApproveQuestion, uidModerator, q(q5)))
	rec("error_too_fast", func() *httptest.ResponseRecorder {
		e.do(http.MethodPost, PathHideQuestion, uidModerator, q(q4))
		e.noTick = true
		defer func() { e.noTick = false }()
		return e.do(http.MethodPost, PathRejectQuestion, uidModerator, q(q5)) // admitted before the End check
	}())
	rec("error_bad_request", e.do(http.MethodPost, PathVote, uidViewerB, `{"code":"`+e.code+`","questionID":"q_bad"}`))
	rec("error_unknown_field", e.do(http.MethodPost, PathVote, uidViewerB, `{"code":"`+e.code+`","questionID":"`+q1+`","userID":"`+uidOwner+`"}`))
	rec("error_body_too_large", e.do(http.MethodPost, PathVote, uidViewerB, `{"code":"`+strings.Repeat("x", MaxBodyBytes)+`"}`))
	rec("error_method_not_allowed", e.do(http.MethodPost, e.path(PathLive), "", "{}"))
	rec("error_no_route", e.do(http.MethodGet, "board/"+e.code+"/stamp", "", ""))
	return append(append(out, pageScenario(t)...), watchScenario(t)...)
}

// watchScenario sets a video show's watch links (stream.watch) and reads
// them back on the public live answer, in an env of its own so the main
// scenario's answers stay as they are.
func watchScenario(t *testing.T) []recorded {
	e := newEnv(t)
	e.videoLevel()
	set := e.must(http.MethodPost, PathSetStreamWatch, uidHost, `{"code":"`+e.code+`","requestID":"rq-w1","watch":[{"platform":"youtube","videoID":"dQw4w9WgXcQ"},{"platform":"twitch","channel":"thecreator"}]}`)
	vis := e.must(http.MethodPost, PathSetShowVisibilityByCode, uidOwner, `{"code":"`+e.code+`","visibility":"public"}`)
	return []recorded{
		{"set_show_visibility_by_code", vis},
		{"set_stream_watch", set},
		{"live_watch", e.must(http.MethodGet, e.path(PathLive), "", "")},
	}
}

// pageScenario fills a closed page (100 approvals) and reads it.
func pageScenario(t *testing.T) []recorded {
	e := newEnv(t)
	for i := range 100 {
		uid := fmt.Sprintf("uid-asker-%03d", i)
		q := e.submit(uid, "rq", fmt.Sprintf("Question %d?", i))
		e.command(PathApproveQuestion, uidModerator, q)
	}
	return []recorded{
		{"page", e.must(http.MethodGet, e.path("board/{code}/page/0/100"), "", "")},
		{"list_after_rollover", e.must(http.MethodGet, e.path("board/{code}/list/100"), "", "")},
	}
}

// TestContract pins every route's answer: the status, the cache headers and
// the body, one golden file each under testdata/contract. A change of shape
// fails here until the files are rewritten (go test ./api4qnastage -update),
// so it shows in review and the TS client is aligned in the same change.
func TestContract(t *testing.T) {
	responses := append(append(append(append(append(append(scenario(t), planScenario(t)...), datingScenario(t)...), publishScenario(t)...), cancelScenario(t)...), startScenario(t)...), organiserScenario(t)...)
	entry, _ := admittedRoomEntry(t)
	responses = append(responses, recorded{name: "room_enter", w: entry})
	// Record the production video Start handler with synthetic ports and an
	// authorized unpaid-pilot owner; the golden must pin its actual HTTP reply.
	video, ports, _, _, body := videoStartEnv(t)
	started := video.must(http.MethodPost, PathStartVideoShow, uidOwner, body)
	if len(ports.closes) != 1 || len(ports.starts) != 1 {
		t.Fatal("video Start contract did not exercise both provider ports")
	}
	responses = append(responses, recorded{name: "start_video_show", w: started})
	// checkout_plans: the closed answer production gives today.
	plans := newEnv(t)
	responses = append(responses, recorded{name: PathCheckoutPlans, w: plans.must(http.MethodGet, PathCheckoutPlans, "", "")})
	responses = append(responses, streamChannelsScenario(t)...)
	responses = append(responses, captionScenario(t)...)
	responses = append(responses, bannerScenario(t)...)
	responses = append(responses, streamLayoutScenario(t)...)
	responses = append(responses, recordedQuestionScenario(t)...)
	responses = append(responses, teamAskScenario(t)...)
	responses = append(responses, spaceAskScenario(t)...)
	responses = append(responses, callInScenario(t)...)
	responses = append(responses, promptScenario(t)...)
	responses = append(responses, turnScenario(t)...)
	responses = append(responses, staffGrantScenario(t)...)
	responses = append(responses, broadcastJourney(t)...)
	responses = append(responses, followUpJourney(t)...)
	responses = append(responses, purchaseScenario(t)...)
	responses = append(responses, checkoutObservationScenario(t)...)
	responses = append(responses, singleShowScenario(t))
	responses = append(responses, demoSlotsScenario(t)...)
	responses = append(responses, showViewersScenario(t)...)
	responses = append(responses, guestStageScenario(t)...)
	responses = append(responses, guestScenario(t)...)
	responses = append(responses, showContactsScenario(t)...)
	responses = append(responses, paidCheckoutAndReturnScenario(t)...)
	responses = append(responses, renewalScenario(t)...)
	responses = append(responses, customerCardScenario(t)...)
	responses = append(responses, takeScenario(t)...)
	responses = append(responses, boostHiddenScenario(t)...)
	responses = append(responses, publicPagesScenario(t)...)
	responses = append(responses, discountsScenario(t)...)
	responses = append(responses, adminScenario(t)...)
	dir := filepath.Join("testdata", "contract")
	var names []string
	for _, r := range responses {
		names = append(names, r.name+".json")
		path := filepath.Join(dir, r.name+".json")
		got := goldenOf(r.w)
		if *updateGolden {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (run with -update to write it)", r.name, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the answer changed\ngot:\n%s\nwant:\n%s", r.name, got, want)
		}
	}
	// No golden file is left without a response.
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !slices.Contains(names, f.Name()) {
			t.Errorf("golden file %s has no response", f.Name())
		}
	}
}
