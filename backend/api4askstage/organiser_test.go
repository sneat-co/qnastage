package api4askstage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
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

// hostEverywhere gives the host and the moderator their roles on every show
// of the Space, so a route that admitted a show's host or moderator would show.
type hostEverywhere struct{}

func (hostEverywhere) ParticipantRoles(_ context.Context, s coretypes.SpaceID, _, uid string) ([]string, error) {
	if s != spaceID {
		return nil, nil
	}
	switch uid {
	case uidHost:
		return []string{facade4askstage.ParticipantRoleHost}, nil
	case uidModerator:
		return []string{facade4askstage.ParticipantRoleModerator}, nil
	}
	return nil, nil
}

// withRolesOnEveryShow is newOrganiserShows with the host and the moderator
// holding their roles on all five shows.
func withRolesOnEveryShow(t *testing.T) *organiserShows {
	o := newOrganiserShows(t)
	opts := options(o.e.clock, 2)
	opts.Roles = hostEverywhere{}
	opts.ShowEntries, opts.Happenings = o.e.cal, o.e.cal
	o.e.api = New(func(context.Context) (dal.DB, error) { return o.e.db, nil }, opts)
	return o
}

func isStaff(uid string) bool { return uid == uidOwner || uid == uidAdmin }

// Everyone but the owner and admins (signed out, outsider, member, moderator
// and host with their roles on every show, viewers) gets, for a show in any
// state, the very bytes of an unknown code on both routes, so the answer
// never tells that a show exists. planning_shows answers such a caller as it
// did on main and as every staff route does: 404 show_not_found (the planner
// refusal), never 403 and never an empty 200. The ended show's code is the
// unknown code for the owner and an admin too.
func TestOrganiserRoutes_TheUnknownCodeForEveryoneElse(t *testing.T) {
	o := withRolesOnEveryShow(t)
	e := o.e
	codes := map[string]string{"dated": o.datedCode, "scheduled": o.scheduledCode, "live": o.liveCode, "cancelled": o.cancelledCode, "ended": o.endedCode}
	for _, uid := range append(allUserIDs, "") {
		unknown := e.do(http.MethodGet, PathShowByCode+"?code=zzzzzz", uid, "")
		if isStaff(uid) {
			for name, code := range codes {
				got := e.do(http.MethodGet, PathShowByCode+"?code="+code, uid, "")
				if name == "ended" && !bytes.Equal(goldenOf(got), goldenOf(unknown)) {
					t.Fatalf("ended as %q:\n%s\nwant\n%s", uid, goldenOf(got), goldenOf(unknown))
				}
				if name != "ended" && got.Code != http.StatusOK {
					t.Fatalf("%s as %q: %d %s", name, uid, got.Code, got.Body)
				}
			}
			continue
		}
		if unknown.Code != http.StatusNotFound && uid != "" {
			t.Fatalf("an unknown code as %q: %d", uid, unknown.Code)
		}
		for name, code := range codes {
			if got := e.do(http.MethodGet, PathShowByCode+"?code="+code, uid, ""); !bytes.Equal(goldenOf(got), goldenOf(unknown)) {
				t.Fatalf("%s as %q:\n%s\nwant the unknown code's\n%s", name, uid, goldenOf(got), goldenOf(unknown))
			}
		}
		list := e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uid, "")
		if !bytes.Equal(goldenOf(list), goldenOf(unknown)) {
			t.Fatalf("planning_shows as %q:\n%s\nwant the unknown code's\n%s", uid, goldenOf(list), goldenOf(unknown))
		}
		if uid != "" && list.Code != http.StatusNotFound {
			t.Fatalf("planning_shows as %q: %d", uid, list.Code)
		}
	}
}

// A Space roles lookup that fails answers the code of a show in any state
// exactly as an unknown code does, for every identity and every kind of failure.
func TestShowByCode_ARoleLookupFailureIsAnUnknownCodeInEveryState(t *testing.T) {
	for _, fault := range []error{errors.New("roles store down"), context.DeadlineExceeded, context.Canceled} {
		o := newOrganiserShows(t)
		e := o.e
		opts := options(e.clock, 3)
		opts.SpaceRoles = failingSpaceRoles{err: fault}
		opts.ShowEntries, opts.Happenings = e.cal, e.cal
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
		for _, code := range []string{o.datedCode, o.scheduledCode, o.liveCode, o.cancelledCode, o.endedCode} {
			for _, uid := range allUserIDs {
				got := e.do(http.MethodGet, PathShowByCode+"?code="+code, uid, "")
				want := e.do(http.MethodGet, PathShowByCode+"?code=zzzzzz", uid, "")
				if got.Code != http.StatusNotFound || !bytes.Equal(goldenOf(got), goldenOf(want)) {
					t.Fatalf("%v, %s as %q: %d\n%s\nwant\n%s", fault, code, uid, got.Code, got.Body, want.Body)
				}
			}
		}
	}
}
