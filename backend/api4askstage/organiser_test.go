package api4askstage

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Slice 9: the organiser's list and page also answer published shows
// (docs/slice9-plan.md).

// organiserShows is a Space with a dated plan, an undated plan, a scheduled
// show, a live one (the seeded show), a cancelled one and an ended one: by ID
// and code.
type organiserShows struct {
	e                                                 *env
	dated, undated, scheduled, live, cancelled, ended string
	datedCode, undatedCode, scheduledCode, liveCode   string
	cancelledCode, endedCode                          string
}

func stateUpdate(state string) update.Update {
	return update.ByFieldName(dbo4askstage.FieldState, state)
}

// showsOf is the shows of a planning_shows answer.
func showsOf(t *testing.T, w *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	var m struct{ Shows []map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("%s: %v", w.Body, err)
	}
	return m.Shows
}

func newOrganiserShows(t *testing.T) *organiserShows {
	e := newEnv(t)
	o := &organiserShows{e: e, live: showID, liveCode: e.code}
	published := func(rid string, slot string) (string, string) {
		id, code := e.plan(uidOwner, rid)
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, slot))
		e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
		return id, code
	}
	o.ended, o.endedCode = published("rq-org-ended-000001", friSlot)
	e.update(dal4askstage.NewShowKey(dal4askstage.ShowRef{SpaceID: spaceID, ShowID: o.ended}), stateUpdate(dbo4askstage.ShowStateEnded))
	o.cancelled, o.cancelledCode = published("rq-org-cancelled-001", friSlot)
	e.must(http.MethodPost, PathCancelShow, uidOwner, refBody(o.cancelled))
	o.scheduled, o.scheduledCode = published("rq-org-scheduled-001", satSlot)
	o.undated, o.undatedCode = e.plan(uidOwner, "rq-org-undated-00001")
	o.dated, o.datedCode = e.plan(uidOwner, "rq-org-dated-0000001")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(o.dated, friSlot))
	e.goLive() // the seeded show
	return o
}

// organiserScenario records the organiser's list and page for every kind of show.
func organiserScenario(t *testing.T) []recorded {
	o := newOrganiserShows(t)
	e := o.e
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) {
		out = append(out, recorded{name, w})
	}
	rec("planning_shows_mixed", e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidAdmin, ""))
	rec("show_by_code_scheduled", e.must(http.MethodGet, PathShowByCode+"?code="+o.scheduledCode, uidAdmin, ""))
	rec("show_by_code_live", e.must(http.MethodGet, PathShowByCode+"?code="+o.liveCode, uidOwner, ""))
	rec("show_by_code_cancelled", e.must(http.MethodGet, PathShowByCode+"?code="+o.cancelledCode, uidOwner, ""))
	rec("error_show_by_code_ended", e.do(http.MethodGet, PathShowByCode+"?code="+o.endedCode, uidOwner, ""))
	rec("error_show_by_code_non_member", e.do(http.MethodGet, PathShowByCode+"?code="+o.scheduledCode, uidOutsider, ""))
	return out
}

// planning_shows lists the plans, the scheduled and the live shows, one list,
// newest first, each with its state; the cancelled and the ended are not in it.
func TestPlanningShows_Mixed(t *testing.T) {
	o := newOrganiserShows(t)
	for _, uid := range []string{uidOwner, uidAdmin} {
		w := o.e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uid, "")
		var got []string
		for _, s := range showsOf(t, w) {
			got = append(got, s["state"].(string)+":"+s["id"].(string))
		}
		want := []string{"planning:" + o.dated, "planning:" + o.undated, "scheduled:" + o.scheduled, "live:" + o.live}
		if len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
			t.Fatalf("%s: list = %v, want %v", uid, got, want)
		}
	}
}

// Everyone but the owner and admins gets, for a show in any state, the very
// bytes of an unknown code, so the answer never tells that a show exists; the
// ended show's code answers the same for the owner.
func TestShowByCode_TheUnknownCodeForEveryoneElse(t *testing.T) {
	o := newOrganiserShows(t)
	e := o.e
	for _, uid := range append(allUserIDs, "") {
		unknown := goldenOf(e.do(http.MethodGet, PathShowByCode+"?code=zzzzzz", uid, ""))
		for _, code := range []string{o.datedCode, o.scheduledCode, o.liveCode, o.cancelledCode, o.endedCode} {
			if uid == uidOwner || uid == uidAdmin {
				continue
			}
			if got := goldenOf(e.do(http.MethodGet, PathShowByCode+"?code="+code, uid, "")); !bytes.Equal(got, unknown) {
				t.Fatalf("%q, %s:\n%s\nwant the unknown code's\n%s", uid, code, got, unknown)
			}
		}
		if uid != uidOwner && uid != uidAdmin {
			list := goldenOf(e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uid, ""))
			if uid != "" && !bytes.Equal(list, goldenOf(e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidOutsider, ""))) {
				t.Fatalf("list as %q differs from a non-member's", uid)
			}
		}
	}
	// The owner's ended code and an unknown code are the same bytes.
	if got, want := goldenOf(e.do(http.MethodGet, PathShowByCode+"?code="+o.endedCode, uidOwner, "")), goldenOf(e.do(http.MethodGet, PathShowByCode+"?code=zzzzzz", uidOwner, "")); !bytes.Equal(got, want) {
		t.Fatalf("ended:\n%s\nunknown:\n%s", got, want)
	}
}
