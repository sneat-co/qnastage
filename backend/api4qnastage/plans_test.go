package api4qnastage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// createBody is a create_show body for request rid in the test Space.
func createBody(rid string) string {
	return `{"spaceID":"` + string(spaceID) + `","requestID":"` + rid + `","title":"AMA: home studios","description":"We talk about home studios.",` +
		`"channel":{"platform":"youtube","handle":"@example-channel"},"settings":{"visibility":"unlisted","callerSeconds":120,"counters":10}}`
}

// plan creates a plan as uid and returns its show ID and code.
func (e *env) plan(uid, rid string) (string, string) {
	e.t.Helper()
	w := e.do(http.MethodPost, PathCreateShow, uid, createBody(rid))
	if w.Code != http.StatusCreated {
		e.t.Fatalf("create_show: %d %s", w.Code, w.Body)
	}
	return field(e.t, w, "id"), field(e.t, w, "code")
}

// field is a field of the answer's show.
func field(t *testing.T, w *httptest.ResponseRecorder, name string) string {
	t.Helper()
	var m struct{ Show map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || m.Show == nil {
		t.Fatalf("%s: %v", w.Body, err)
	}
	return fmt.Sprint(m.Show[name])
}

func refBody(id string) string {
	return `{"spaceID":"` + string(spaceID) + `","showID":"` + id + `"}`
}

// planScenario calls the five staff routes as the planned page and the staff
// screens would, and their refusals.
func planScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	w := rec("create_show", e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-plan-golden-0001")))
	id, code := field(t, w, "id"), field(t, w, "code")
	rec("create_show_repeat", e.must(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-plan-golden-0001")))
	rec("edit_show", e.must(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","title":"AMA: small rooms"}`))
	rec("show_by_code", e.must(http.MethodGet, PathShowByCode+"?code="+code, uidAdmin, ""))
	rec("planning_shows", e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidAdmin, ""))
	rec("ended_shows", e.must(http.MethodGet, PathEndedShows+"?spaceID="+string(spaceID), uidAdmin, ""))
	rec("delete_show", e.must(http.MethodPost, PathDeleteShow, uidOwner, refBody(id)))
	rec("error_plan_not_found", e.do(http.MethodGet, PathShowByCode+"?code="+code, uidMember, ""))
	rec("error_bad_request_plan", e.do(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","title":""}`))
	// The limits: 20 not started (the seeded show is one), then 50 a day.
	for n := range 19 {
		e.plan(uidOwner, fmt.Sprintf("rq-plan-golden-%04d", 100+n))
	}
	rec("error_limit_not_started", e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-plan-golden-0200")))
	for n := range 30 { // 21 created today so far (the seeded show too); 29 more make 50
		w := e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidOwner, "")
		var m struct{ Shows []map[string]any }
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		e.must(http.MethodPost, PathDeleteShow, uidOwner, refBody(fmt.Sprint(m.Shows[0]["id"])))
		if n < 29 {
			e.plan(uidOwner, fmt.Sprintf("rq-plan-golden-%04d", 300+n))
		}
	}
	rec("error_limit_per_day", e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-plan-golden-0400")))
	return out
}

// The staff routes' refusal for everyone but the Space's owner and admins is
// byte for byte the signed-in routes' unknown-code answer.
func unknownCodeSignedIn(e *env) []byte {
	return goldenOf(e.do(http.MethodGet, PathMyQuestions+"?code=zzzzzz", uidViewerA, ""))
}

// R5: the five staff routes, the three dating routes, publish and cancel × {anonymous,
// signed-in non-member, member, moderator, host, admin, owner}. Only the owner and admins are answered; everyone else gets
// the unknown show's 404, byte for byte, and nothing is written.
func TestPlanningRoutes_WhoMayAct(t *testing.T) {
	type route struct {
		name, method string
		request      func(e *env, id, code string) (string, string)
		ok           int
	}
	routes := []route{
		{"create_show", http.MethodPost, func(*env, string, string) (string, string) { return PathCreateShow, createBody("rq-matrix-create-01") }, 201},
		{"edit_show", http.MethodPost, func(_ *env, id, _ string) (string, string) {
			return PathEditShow, `{"spaceID":"` + string(spaceID) + `","showID":"` + id + `","description":"New agenda"}`
		}, 200},
		{"delete_show", http.MethodPost, func(_ *env, id, _ string) (string, string) { return PathDeleteShow, refBody(id) }, 200},
		{"planning_shows", http.MethodGet, func(*env, string, string) (string, string) {
			return PathPlanningShows + "?spaceID=" + string(spaceID), ""
		}, 200},
		{"ended_shows", http.MethodGet, func(*env, string, string) (string, string) {
			return PathEndedShows + "?spaceID=" + string(spaceID), ""
		}, 200},
		{"show_by_code", http.MethodGet, func(_ *env, _, code string) (string, string) { return PathShowByCode + "?code=" + code, "" }, 200},
		{"set_show_date", http.MethodPost, func(_ *env, id, _ string) (string, string) { return PathSetShowDate, dateBody(id, friSlot) }, 200},
		{"change_show_date", http.MethodPost, func(e *env, id, _ string) (string, string) {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
			return PathChangeShowDate, dateBody(id, satSlot)
		}, 200},
		{"remove_show_date", http.MethodPost, func(e *env, id, _ string) (string, string) {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
			return PathRemoveShowDate, refBody(id)
		}, 200},
		{"publish_show", http.MethodPost, func(e *env, id, _ string) (string, string) {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
			return PathPublishShow, refBody(id)
		}, 200},
		{"cancel_show", http.MethodPost, func(e *env, id, _ string) (string, string) {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
			e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
			return PathCancelShow, refBody(id)
		}, 200},
		{"start_show", http.MethodPost, func(e *env, id, _ string) (string, string) {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
			e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
			e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC) // the window
			return PathStartShow, refBody(id)
		}, 200},
	}
	for _, r := range routes {
		for _, id := range []identity{{"anonymous", ""}, {"signed-in non-member", uidOutsider}, {"Space member", uidMember},
			{"moderator", uidModerator}, {"host", uidHost}, {"admin", uidAdmin}, {"owner", uidOwner}} {
			t.Run(r.name+"/"+id.name, func(t *testing.T) {
				e := newEnv(t)
				showID, code := e.plan(uidOwner, "rq-matrix-plan-0001")
				path, body := r.request(e, showID, code)
				before := e.planState(showID)
				w := e.do(r.method, path, id.uid, body)
				if w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("CDN-Cache-Control") != "" {
					t.Fatalf("cache: %v", w.Header())
				}
				if id.uid == uidOwner || id.uid == uidAdmin {
					if w.Code != r.ok {
						t.Fatalf("%d %s", w.Code, w.Body)
					}
					return
				}
				if got, want := goldenOf(w), unknownCodeSignedIn(e); !bytes.Equal(got, want) {
					t.Fatalf("got\n%s\nwant\n%s", got, want)
				}
				if after := e.planState(showID); after != before {
					t.Fatalf("a refused call wrote:\n%s\n%s", before, after)
				}
			})
		}
	}
}

// planState is what the staff routes would change: the list of plans as
// their owner sees it, the show's stored record (in any state, so a
// published show's cancel counts) and its calendar entry.
func (e *env) planState(showID string) string {
	e.t.Helper()
	e.noTick = true
	defer func() { e.noTick = false }()
	shows := e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
	stored := map[string]any{}
	if err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: showID}), &stored))
		if record.IsNotFound(err) {
			return nil
		}
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	e.cal.mu.Lock()
	defer e.cal.mu.Unlock()
	return fmt.Sprint(shows, stored, e.cal.entries[showID], e.cal.titles[showID], e.cal.canceled[showID])
}

// R5: a plan's code and a never-claimed code answer byte-identically on every
// built by-code route, for every identity: status, body and cache headers.
// The plan's owner and admins included: they use show_by_code.
func TestByCodeRoutes_APlanIsAnUnknownCode(t *testing.T) {
	t.Run("undated", func(t *testing.T) {
		e := newEnv(t)
		_, plan := e.plan(uidOwner, "rq-bycode-plan-0001")
		byCodeMatrix(t, e, plan)
	})
	// Dated, and its entry has a host and a moderator: the participant roles
	// port answers them for this plan's ID. Still an unknown code for
	// everyone, and nothing is written.
	t.Run("dated with role holders", func(t *testing.T) {
		e := newEnv(t)
		id, plan := e.plan(uidOwner, "rq-bycode-plan-0002")
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		o := options(e.clock, 3)
		o.Happenings, o.ShowEntries = e.cal, e.cal // the entry just made
		o.Roles = showRoles{show: id, r: participantRoles{uidModerator: {facade4qnastage.ParticipantRoleModerator}, uidHost: {facade4qnastage.ParticipantRoleHost}}}
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		before, entry := e.planState(id), fmt.Sprint(e.cal.entries[id], e.cal.titles[id])
		if !strings.Contains(before, `"start":"2026-11-21T18:00:00Z"`) {
			t.Fatalf("the plan is not dated: %s", before)
		}
		byCodeMatrix(t, e, plan)
		if e.planState(id) != before || fmt.Sprint(e.cal.entries[id], e.cal.titles[id]) != entry {
			t.Fatal("a by-code route wrote for a dated plan")
		}
	})
}

// showRoles is a participant roles port that answers r for one show only.
type showRoles struct {
	show string
	r    participantRoles
}

func (s showRoles) ParticipantRoles(_ context.Context, sp coretypes.SpaceID, h, uid string) ([]string, error) {
	if sp != spaceID || h != s.show {
		return nil, nil
	}
	return s.r[uid], nil
}

// byCodeMatrix sends every built by-code route, as every identity, with
// plan's code and with a code never claimed: the answers must be the same
// bytes, and the plan stays a plan its owner still sees.
func byCodeMatrix(t *testing.T, e *env, plan string) {
	t.Helper()
	const never = "zzzzzz"
	q := `","questionID":"q_AAAAAAAAAAAAAAAAAA","requestID":"rq-1"}`
	routes := []struct {
		method string
		path   func(code string) string
		body   func(code string) string
	}{
		{http.MethodGet, func(c string) string { return "board/" + c + "/live" }, nil},
		{http.MethodGet, func(c string) string { return "board/" + c + "/list/0" }, nil},
		{http.MethodGet, func(c string) string { return "board/" + c + "/page/0/0" }, nil},
		{http.MethodGet, func(c string) string { return PathMyQuestions + "?code=" + c }, nil},
		{http.MethodGet, func(c string) string { return PathMyShowParticipation + "?code=" + c }, nil},
		{http.MethodGet, func(c string) string { return "host/" + c + "/board" }, nil},
		{http.MethodPost, func(string) string { return PathSubmitQuestion }, func(c string) string {
			return `{"code":"` + c + `","requestID":"rq-1","text":"Hi?","displayName":"V"}`
		}},
		{http.MethodPost, func(string) string { return PathVote }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathWithdrawQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathApproveQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathRejectQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathHideQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathPresentQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathFinishQuestion }, func(c string) string { return `{"code":"` + c + q }},
		{http.MethodPost, func(string) string { return PathSetSubmissions }, func(c string) string {
			return `{"code":"` + c + `","rev":0,"submissions":"paused"}`
		}},
		{http.MethodPost, func(string) string { return PathEndShow }, func(c string) string { return `{"code":"` + c + `"}` }},
	}
	ids := append([]string{""}, allUserIDs...)
	covered := 0
	for _, r := range routes {
		for _, uid := range ids {
			send := func(code string) []byte {
				body := ""
				if r.body != nil {
					body = r.body(code)
				}
				return goldenOf(e.do(r.method, r.path(code), uid, body))
			}
			got, want := send(plan), send(never)
			if !bytes.Equal(got, want) {
				t.Fatalf("%s as %q: a plan's code answered\n%s\nan unknown code\n%s", r.path(plan), uid, got, want)
			}
			if uid != "" && !bytes.Contains(want, []byte(`"show_not_found"`)) {
				t.Fatalf("%s as %q: %s", r.path(never), uid, want)
			}
			covered++
		}
	}
	if covered != len(routes)*len(ids) {
		t.Fatal("not every cell ran")
	}
	// Still a plan: nothing was made under it, and its owner still sees it.
	if w := e.must(http.MethodGet, PathShowByCode+"?code="+plan, uidOwner, ""); field(t, w, "state") != "planning" {
		t.Fatalf("show_by_code: %s", w.Body)
	}
}

// The planning routes' bodies: exact keys at every level, the settings
// required, the 40 KiB cap for create and edit, and the answers' statuses.
func TestPlanningBodies(t *testing.T) {
	e := newEnv(t)
	badRequest := func(path, body string) {
		t.Helper()
		if w := e.do(http.MethodPost, path, uidOwner, body); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"bad_request"`) {
			t.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body)
		}
	}
	good := createBody("rq-bodies-test-0001")
	for _, body := range []string{
		strings.Replace(good, `"platform"`, `"Platform"`, 1),
		strings.Replace(good, `"counters":10`, `"counters":10,"counters":10`, 1),
		strings.Replace(good, `"callerSeconds"`, `"callerseconds"`, 1),
		strings.Replace(good, `,"settings":{"visibility":"unlisted","callerSeconds":120,"counters":10}`, ``, 1),
		strings.Replace(good, `{"visibility":"unlisted","callerSeconds":120,"counters":10}`, `null`, 1),
		strings.Replace(good, `{"visibility":"unlisted","callerSeconds":120,"counters":10}`, `"x"`, 1),
		strings.Replace(good, `"requestID":"rq-bodies-test-0001"`, `"requestID":"short"`, 1),
		`{"spaceID":"Bad Space","requestID":"rq-bodies-test-0001","title":"T","settings":{"callerSeconds":1,"counters":10}}`,
		`{"spaceID":"` + string(spaceID) + `","showID":"sh_x","userID":"` + uidOwner + `"}`,
	} {
		badRequest(PathCreateShow, body)
	}
	// A null channel is no channel.
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, strings.Replace(good, `{"platform":"youtube","handle":"@example-channel"}`, `null`, 1)); w.Code != http.StatusCreated {
		t.Fatalf("null channel: %d %s", w.Code, w.Body)
	}
	// A channel with a platform channelID (as /start sends after YouTube claim) is accepted.
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner,
		strings.Replace(
			strings.Replace(good, `rq-bodies-test-0001`, `rq-bodies-test-0003`, 1),
			`"handle":"@example-channel"`, `"channelID":"UCexample123","handle":"@example-channel"`, 1)); w.Code != http.StatusCreated {
		t.Fatalf("channel with channelID: %d %s", w.Code, w.Body)
	}
	// The largest valid agenda, sent as escapes, fits; a body over the cap does not.
	agenda := strings.Repeat(`\`+"u003c", 5000) // 6 bytes for each byte of the agenda
	big := `{"spaceID":"` + string(spaceID) + `","requestID":"rq-bodies-test-0002","title":"T","description":"` + agenda + `","settings":{"callerSeconds":1,"counters":10}}`
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, big); w.Code != http.StatusCreated {
		t.Fatalf("largest agenda: %d %s", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, `{"title":"`+strings.Repeat("x", MaxPlanBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the cap: %d", w.Code)
	}
	if w := e.do(http.MethodPost, PathDeleteShow, uidOwner, `{"showID":"`+strings.Repeat("x", MaxBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("delete over its cap: %d", w.Code)
	}
	badRequest(PathEditShow, `{"spaceID":"`+string(spaceID)+`","showID":"sh_x","title":null,"extra":1}`)
	badRequest(PathDeleteShow, `[]`)
	if w := e.do(http.MethodGet, PathPlanningShows, uidOwner, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("planning_shows without spaceID: %d", w.Code)
	}
	// Unsigned, a missing show_by_code code: the unknown show's 404.
	for _, w := range []*httptest.ResponseRecorder{
		e.do(http.MethodPost, PathCreateShow, "", "not json"),
		e.do(http.MethodGet, PathShowByCode, uidOwner, ""),
	} {
		if got, want := goldenOf(w), unknownCodeSignedIn(e); !bytes.Equal(got, want) {
			t.Fatalf("got\n%s\nwant\n%s", got, want)
		}
	}
	// A refused token is not a sign-in: 404, not 401.
	r := httptest.NewRequest(http.MethodGet, RoutePrefix+PathPlanningShows+"?spaceID="+string(spaceID), nil)
	r.Header.Set("Authorization", "Bearer forged")
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("forged token: %d %s", w.Code, w.Body)
	}
	// No verifier: 503, as on the other signed-in routes (newEnv restores it).
	apicore.GetAuthTokenFromHttpRequest = nil
	if w := e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidOwner, ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("no verifier: %d", w.Code)
	}
}

// failingSpaceRoles is a SpaceRoles port whose every lookup fails.
type failingSpaceRoles struct{ err error }

func (r failingSpaceRoles) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	return nil, r.err
}

// show_by_code when the Space roles cannot be read: a plan's code answers
// exactly as a code nobody claimed, byte for byte with the same headers,
// for every signed-in caller and every kind of failure.
func TestShowByCode_ARoleLookupFailureIsAnUnknownCode(t *testing.T) {
	for _, fault := range []error{errors.New("roles store down"), context.DeadlineExceeded, context.Canceled} {
		e := newEnv(t)
		_, plan := e.plan(uidOwner, "rq-roles-fault-0001")
		o := options(e.clock, 3)
		o.SpaceRoles = failingSpaceRoles{err: fault}
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		for _, uid := range allUserIDs {
			got := e.do(http.MethodGet, PathShowByCode+"?code="+plan, uid, "")
			want := e.do(http.MethodGet, PathShowByCode+"?code=zzzzzz", uid, "")
			if got.Code != http.StatusNotFound || got.Code != want.Code || !bytes.Equal(got.Body.Bytes(), want.Body.Bytes()) ||
				fmt.Sprint(got.Header()) != fmt.Sprint(want.Header()) {
				t.Fatalf("%v as %q: a plan's code answered %d %v\n%s\nan unknown code %d %v\n%s",
					fault, uid, got.Code, got.Header(), got.Body, want.Code, want.Header(), want.Body)
			}
		}
	}
}

// A repeat of a request returns the first show, whatever content it now
// carries, even content a new show would refuse (no title, no settings).
func TestCreateShow_ARepeatWithRefusableContentReturnsTheFirstShow(t *testing.T) {
	e := newEnv(t)
	id, code := e.plan(uidOwner, "rq-repeat-empty-0001")
	for _, body := range []string{
		`{"spaceID":"` + string(spaceID) + `","requestID":"rq-repeat-empty-0001","title":"","settings":{"callerSeconds":120,"counters":10}}`,
		`{"spaceID":"` + string(spaceID) + `","requestID":"rq-repeat-empty-0001","title":""}`,
	} {
		w := e.must(http.MethodPost, PathCreateShow, uidOwner, body)
		if field(t, w, "id") != id || field(t, w, "code") != code || field(t, w, "title") != "AMA: home studios" {
			t.Fatalf("repeat: %s", w.Body)
		}
	}
	// The same content under a new request ID is refused.
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner,
		`{"spaceID":"`+string(spaceID)+`","requestID":"rq-repeat-empty-0002","title":""}`); w.Code != http.StatusBadRequest {
		t.Fatalf("a new show without a title: %d %s", w.Code, w.Body)
	}
}

// A repeat within the same second is a retry, not a second action: it
// answers 200 with the first show, not 429.
func TestCreateShow_ARepeatWithinTheSecondIsNotLimited(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-repeat-second-0001")
	e.noTick = true
	w := e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-repeat-second-0001"))
	if w.Code != http.StatusOK || field(t, w, "id") != id {
		t.Fatalf("a repeat within the second: %d %s", w.Code, w.Body)
	}
	// A new request within the same second is a second action.
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-repeat-second-0002")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("a new create within the second: %d %s", w.Code, w.Body)
	}
}

func referralBody(requestID, observations string) string {
	return strings.TrimSuffix(createBody(requestID), "}") + `,"referralCodes":` + observations + "}"
}

// CreateShow accepts structurally valid observations for Invitus to evaluate
// and rejects ambiguous or malformed JSON before calling the facade.
func TestCreateShow_ReferralCodesInTheBody(t *testing.T) {
	e := newEnv(t)
	code := "mi_" + strings.Repeat("a", 32)
	good := referralBody("rq-referral-ok-0001", `[{"code":"mi_short"},{"code":"`+code+`","source":"x","at":"2026-11-18T09:00:00Z"}]`)
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, good); w.Code != http.StatusCreated {
		t.Fatalf("referral codes: %d %s", w.Code, w.Body)
	}
	invalid := `{"code":"` + code + `","at":"not a timestamp"}`
	invalidTimestamp := referralBody("rq-referral-bad-date-001", "["+invalid+"]")
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, invalidTimestamp); w.Code != http.StatusCreated {
		t.Errorf("an invalid optional timestamp blocked show creation: %d %s", w.Code, w.Body)
	}
	for i, observations := range []string{
		`[{"code":"` + code + `","pin":"4821","at":"2026-11-18T09:00:00Z"}]`,
		`[{"code":"` + code + `","at":123}]`,
		`[{"code":"` + code + `","source":"x","source":"y","at":"2026-11-18T09:00:00Z"}]`,
		`{"code":"` + code + `"}`,
		`[false]`,
		`[{"code":"` + code + `","at":]`,
		"[" + strings.Repeat(invalid+",", facade4qnastage.MaxReferralCodes) + invalid + "]",
	} {
		body := referralBody(fmt.Sprintf("rq-referral-bad-%03d", i), observations)
		if w := e.do(http.MethodPost, PathCreateShow, uidOwner, body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
}

type recordedReferrals struct {
	calls int
	codes facade4qnastage.ReferralCodes
}

func (r *recordedReferrals) PrepareFirstShowReferral(_ context.Context, _ dal.ReadSession, _ string, codes facade4qnastage.ReferralCodes, _ time.Time) (facade4qnastage.ReferralWriter, error) {
	r.calls++
	r.codes = codes
	return nil, nil
}

func TestCreateShow_ReferralTimestampsPreserveValidObservations(t *testing.T) {
	e := newEnv(t)
	port := &recordedReferrals{}
	opts := options(e.clock, 2)
	opts.Referrals = port
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)

	first, last := "mi_"+strings.Repeat("a", 32), "mi_"+strings.Repeat("b", 32)
	body := referralBody("rq-referral-mixed-dates", `[
		{"code":"`+first+`","source":"one","at":"2026-11-18T09:00:00.123Z"},
		{"code":"mi_short","at":"not a timestamp"},
		{"code":"`+last+`","source":"two","at":"2026-11-18T09:01:00Z"}
	]`)
	if w := e.do(http.MethodPost, PathCreateShow, uidOwner, body); w.Code != http.StatusCreated {
		t.Fatalf("mixed timestamps: %d %s", w.Code, w.Body)
	}
	want := facade4qnastage.ReferralCodes{
		{Code: first, Source: "one", At: time.Date(2026, 11, 18, 9, 0, 0, 123_000_000, time.UTC)},
		{Code: last, Source: "two", At: time.Date(2026, 11, 18, 9, 1, 0, 0, time.UTC)},
	}
	if port.calls != 1 || !slices.Equal(port.codes, want) {
		t.Fatalf("referral port called %d times with %v, want one call with %v", port.calls, port.codes, want)
	}
}
