package api4askstage

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// Publishing a free text show (Sheet 1c, P1–P3; docs/slice7-plan.md).

func levelBody(id, kind string) string {
	return `{"spaceID":"` + string(spaceID) + `","showID":"` + id + `","level":{"kind":"` + kind + `"}}`
}

// storedShow reads a show record of the test Space.
func (e *env) storedShow(id string) *dbo4askstage.ShowDbo {
	e.t.Helper()
	s := new(dbo4askstage.ShowDbo)
	if err := e.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(dal4askstage.ShowRef{SpaceID: spaceID, ShowID: id}), s))
	}); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// publishScenario calls publish_show as the planned page would, the level's
// edit, and Publish's refusals.
func publishScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	id, _ := e.plan(uidOwner, "rq-publish-golden-01")
	rec("error_publish_not_dated", e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(id)))
	rec("edit_show_level", e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video")))
	channelEnv := newEnv(t)
	channelID, _ := channelEnv.plan(uidOwner, "rq-publish-golden-01")
	channelEnv.must(http.MethodPost, PathEditShow, uidOwner, levelBody(channelID, "video"))
	channelEdit := strings.TrimSuffix(refBody(channelID), "}") + `,"channel":{"platform":"youtube","handle":"@second"}}`
	rec("edit_show_channel", channelEnv.must(http.MethodPost, PathEditShow, uidOwner, channelEdit))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	rec("error_video_not_available", e.do(http.MethodPost, PathPublishShow, uidAdmin, refBody(id)))
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "text"))
	rec("publish_show", e.must(http.MethodPost, PathPublishShow, uidAdmin, refBody(id)))
	rec("publish_show_repeat", e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id)))
	late, _ := e.plan(uidOwner, "rq-publish-golden-02")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(late, friSlot))
	e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC) // fri's start: no longer in the future
	rec("error_start_passed", e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(late)))
	return out
}

// publish_show × every identity × {a dated text plan, a dated video plan, a
// show never made}: everyone but the owner and admins gets the unknown
// show's 404 byte for byte, so a video plan and a text plan cannot be told
// apart, and nothing is written. Without the calendar port, owners and
// admins are told it is unavailable; everyone else still gets the 404.
func TestPublishShow_WhoMayAct(t *testing.T) {
	for _, wired := range []bool{true, false} {
		e := newEnv(t)
		text, _ := e.plan(uidOwner, "rq-publish-matrix-01")
		video, _ := e.plan(uidOwner, "rq-publish-matrix-02")
		e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(video, "video"))
		own := map[string]string{}
		for _, uid := range []string{uidAdmin, uidOwner} {
			own[uid], _ = e.plan(uidOwner, "rq-publish-matrix-"+uid)
		}
		for _, id := range []string{text, video, own[uidAdmin], own[uidOwner]} {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		}
		if !wired {
			o := options(e.clock, 3)
			o.ShowEntries = nil
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		}
		never := facade4askstage.ShowIDFor(spaceID, uidOwner, "rq-publish-never-01")
		shows := map[string]string{"text": text, "video": video, "never made": never}
		before := e.planState(text)
		var uids []string // everyone else first, then the owner and an admin
		for _, uid := range append(allUserIDs, "") {
			if uid != uidOwner && uid != uidAdmin {
				uids = append(uids, uid)
			}
		}
		for _, uid := range append(uids, uidAdmin, uidOwner) {
			staff := uid == uidOwner || uid == uidAdmin
			if staff { // each publishes a dated text plan of its own, still planning
				shows["text"] = own[uid]
			}
			for name, id := range shows {
				w := e.do(http.MethodPost, PathPublishShow, uid, refBody(id))
				if staff {
					want := map[string]int{"text": 200, "video": 409, "never made": 404}[name]
					if !wired {
						want = 503
					}
					if w.Code != want {
						t.Fatalf("wired %v, %s as %s: %d %s", wired, name, uid, w.Code, w.Body)
					}
					if name == "text" {
						if state := e.storedShow(id).State; state != map[bool]string{true: "scheduled", false: "planning"}[wired] {
							t.Fatalf("wired %v, published by %s: state %s", wired, uid, state)
						}
					}
					continue
				}
				if got, want := goldenOf(w), unknownCodeSignedIn(e); !bytes.Equal(got, want) {
					t.Fatalf("wired %v, %s as %q: got\n%s\nwant\n%s", wired, name, uid, got, want)
				}
			}
			if staff {
				continue
			}
			if after := e.planState(text); after != before {
				t.Fatalf("a refused publish wrote:\n%s\n%s", before, after)
			}
		}
	}
}

// After Publish every by-code route resolves the show at once on this
// instance (the code memory never keeps a plan), and the public routes answer
// everyone as for slices 1–4's scheduled show.
func TestPublishShow_TheCodeAnswersAtOnce(t *testing.T) {
	e := newEnv(t)
	id, code := e.plan(uidOwner, "rq-publish-flip-0001")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	if w := e.do(http.MethodGet, "board/"+code+"/live", "", ""); w.Code != http.StatusNotFound {
		t.Fatalf("a plan's live: %d %s", w.Code, w.Body)
	}
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	for _, uid := range append(allUserIDs, "") {
		live := e.must(http.MethodGet, "board/"+code+"/live", uid, "")
		if got := jsonField(t, live.Body.Bytes(), "state"); got != dbo4askstage.StampScheduled {
			t.Fatalf("live as %q: state %s", uid, got)
		}
		if live.Header().Get("Cache-Control") != "public, max-age=0" {
			t.Fatalf("live headers: %v", live.Header())
		}
		e.must(http.MethodGet, "board/"+code+"/list/0", uid, "")
	}
	e.must(http.MethodGet, "host/"+code+"/board", uidOwner, "")
	// The plan is no longer a plan: the organiser's page answers it as scheduled (slice 9);
	// the plan-only staff steps give the 404.
	if w := e.must(http.MethodGet, PathShowByCode+"?code="+code, uidOwner, ""); field(t, w, "state") != "scheduled" {
		t.Fatalf("show_by_code after Publish: %d %s", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video")); w.Code != http.StatusNotFound {
		t.Fatalf("a level change after Publish: %d %s", w.Code, w.Body)
	}
	if e.storedShow(id).LevelKind() != dbo4askstage.LevelText {
		t.Fatal("the level changed after Publish")
	}
}

// The create and edit bodies' level and audience choice (P1, P3).
func TestCreateShow_LevelAndCounters(t *testing.T) {
	e := newEnv(t)
	body := func(rid, settings, level string) string {
		b := `{"spaceID":"` + string(spaceID) + `","requestID":"` + rid + `","title":"AMA","settings":` + settings
		if level != "" {
			b += `,"level":` + level
		}
		return b + `}`
	}
	for _, tc := range []struct {
		rid, settings, level string
		counters             int
		kind                 string
	}{
		{"rq-level-default-01", `{"callerSeconds":120}`, "", 10, "text"},
		{"rq-level-default-02", `{"callerSeconds":120,"counters":200}`, `null`, 200, "text"},
		{"rq-level-video-0001", `{"callerSeconds":120,"counters":10}`, `{"kind":"video"}`, 10, "video"},
		{"rq-level-text-00001", `{"callerSeconds":120}`, `{"kind":"text"}`, 10, "text"},
	} {
		w := e.do(http.MethodPost, PathCreateShow, uidOwner, body(tc.rid, tc.settings, tc.level))
		if w.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", tc.rid, w.Code, w.Body)
		}
		var m struct {
			Show struct{ Level struct{ Kind string } }
		}
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		s := e.storedShow(field(t, w, "id"))
		if s.Settings.Counters != tc.counters || s.LevelKind() != tc.kind || m.Show.Level.Kind != tc.kind {
			t.Fatalf("%s: stored %+v %+v, answered %+v", tc.rid, s.Settings, s.Level, m.Show.Level)
		}
	}
	for _, tc := range []struct{ settings, level string }{
		{`{"callerSeconds":120,"counters":0}`, ""},
		{`{"callerSeconds":120,"counters":5}`, ""},
		{`{"counters":10}`, ""},
		{`{"callerSeconds":120}`, `{"kind":"audio"}`},
		{`{"callerSeconds":120}`, `{}`},
		{`{"callerSeconds":120}`, `{"kind":"video","price":1}`},
		{`{"callerSeconds":120}`, `"video"`},
	} {
		if w := e.do(http.MethodPost, PathCreateShow, uidOwner, body("rq-level-refused-01", tc.settings, tc.level)); w.Code != http.StatusBadRequest {
			t.Fatalf("%s %s: %d %s", tc.settings, tc.level, w.Code, w.Body)
		}
	}
	id, _ := e.plan(uidOwner, "rq-level-edit-00001")
	for _, b := range []string{levelBody(id, "audio"), levelBody(id, ""), strings.Replace(levelBody(id, "video"), `}}`, `,"x":1}}`, 1)} {
		if w := e.do(http.MethodPost, PathEditShow, uidOwner, b); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", b, w.Code, w.Body)
		}
	}
	if w := e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video")); !strings.Contains(w.Body.String(), `"level":{"kind":"video"}`) {
		t.Fatalf("edit to video: %s", w.Body)
	}
}

// Every answer that sends Retry-After lets the browser read it
// cross-origin (Access-Control-Expose-Headers), public or signed in; an
// answer without Retry-After names no exposed header.
func TestRetryAfter_IsExposedToTheBrowser(t *testing.T) {
	e := newEnv(t)
	e.api = New(func(context.Context) (dal.DB, error) { return nil, context.DeadlineExceeded }, options(e.clock, 3))
	for _, w := range []*httptest.ResponseRecorder{
		e.do(http.MethodGet, e.path(PathLive), "", ""),
		e.do(http.MethodPost, PathVote, uidViewerA, `{"code":"`+e.code+`","questionID":"q_1"}`),
		e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(showID)),
	} {
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "2" || w.Header().Get("Access-Control-Expose-Headers") != "Retry-After" {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	}
	e = newEnv(t)
	for _, w := range []*httptest.ResponseRecorder{
		e.do(http.MethodGet, "board/zzzzzz/live", "", ""),
		e.do(http.MethodGet, e.path(PathLive), "", ""),
		e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(showID)),
	} {
		if w.Header().Get("Retry-After") != "" || w.Header().Get("Access-Control-Expose-Headers") != "" {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	}
}

// The free text show end to end, through the real routes only: create a plan
// (text by default, "small" by default), date it, publish it, and run its
// questions: submit, approve, vote, present, finish. End answers 409
// show_not_started: no step takes a show live yet (Start is not built), and
// before the start a show is cancelled, not ended (revision 14, T7).
func TestFreeTextShow_EndToEnd(t *testing.T) {
	e := newEnv(t)
	w := e.do(http.MethodPost, PathCreateShow, uidAdmin,
		`{"spaceID":"`+string(spaceID)+`","requestID":"rq-end-to-end-00001","title":"Free AMA","settings":{"callerSeconds":120}}`)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"level":{"kind":"text"}`) {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	id, code := field(t, w, "id"), field(t, w, "code")
	e.must(http.MethodPost, PathSetShowDate, uidAdmin, dateBody(id, friSlot))
	pub := e.must(http.MethodPost, PathPublishShow, uidAdmin, refBody(id))
	if field(t, pub, "state") != dbo4askstage.ShowStateScheduled || field(t, pub, "start") != "2026-11-21T18:00:00Z" {
		t.Fatalf("publish: %s", pub.Body)
	}
	e.code = code
	q := e.submit(uidViewerA, "rq-e2e-q1", "What mic do you use?")
	if s := e.command(PathApproveQuestion, uidOwner, q); s != dbo4askstage.QuestionApproved {
		t.Fatalf("approve: %s", s)
	}
	e.must(http.MethodPost, PathVote, uidViewerB, `{"code":"`+code+`","questionID":"`+q+`"}`)
	if s := e.command(PathPresentQuestion, uidOwner, q); s != dbo4askstage.QuestionPresenting {
		t.Fatalf("present: %s", s)
	}
	if s := e.command(PathFinishQuestion, uidOwner, q); s != dbo4askstage.QuestionFinished {
		t.Fatalf("finish: %s", s)
	}
	list := e.must(http.MethodGet, "board/"+code+"/list/3", "", "")
	if !strings.Contains(list.Body.String(), "What mic do you use?") {
		t.Fatalf("list: %s", list.Body)
	}
	end := e.do(http.MethodPost, PathEndShow, uidOwner, `{"code":"`+code+`"}`)
	if end.Code != http.StatusConflict || !strings.Contains(end.Body.String(), `"show_not_started"`) {
		t.Fatalf("end: %d %s", end.Code, end.Body)
	}
	// The show is a free text show throughout: no charge, scheduled, sweepAt
	// at its start + 24 h.
	s := e.storedShow(id)
	if s.Charge != nil || s.Refund != nil || s.Terms != nil || s.State != dbo4askstage.ShowStateScheduled ||
		s.SweepAt == nil || !s.SweepAt.Equal(time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("stored show: %+v", s)
	}
}
