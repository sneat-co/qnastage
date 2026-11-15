package api4askstage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	_ "time/tzdata" // the schedule's IANA zones, whatever the machine has

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// Two starts after the test clock (2026-11-20 18:00 UTC).
const (
	friSlot = `"date":"2026-11-21","time":"18:00","timeZone":"Europe/Dublin","utcOffset":"+00:00","durationMinutes":60`
	satSlot = `"date":"2026-11-22","time":"21:30","timeZone":"Europe/Paris","utcOffset":"+01:00","durationMinutes":45`
)

func dateBody(id, slot string) string {
	return `{"spaceID":"` + string(spaceID) + `","showID":"` + id + `",` + slot + `}`
}

// datingScenario calls the three dating routes as the date screen would, the
// planned page and the list of a dated plan, and their refusals.
func datingScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	id, code := e.plan(uidOwner, "rq-date-golden-0001")
	rec("error_no_calendar_entry", e.do(http.MethodPost, PathChangeShowDate, uidOwner, dateBody(id, friSlot)))
	rec("set_show_date", e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot)))
	rec("error_already_dated", e.do(http.MethodPost, PathSetShowDate, uidAdmin, dateBody(id, satSlot)))
	rec("change_show_date", e.must(http.MethodPost, PathChangeShowDate, uidAdmin, dateBody(id, satSlot)))
	rec("show_by_code_dated", e.must(http.MethodGet, PathShowByCode+"?code="+code, uidAdmin, ""))
	rec("planning_shows_dated", e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID), uidOwner, ""))
	rec("remove_show_date", e.must(http.MethodPost, PathRemoveShowDate, uidOwner, refBody(id)))
	rec("error_bad_request_date", e.do(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, strings.Replace(friSlot, "2026-11-21", "2026-11-20", 1))))
	// The seeded show is published (scheduled): two moves, then refused; once live, frozen.
	e.update(dal4askstage.NewShowKey(testShow), update.ByFieldPath([]string{dbo4askstage.FieldMoves, dbo4askstage.FieldCount}, 2))
	rec("error_limit_moves", e.do(http.MethodPost, PathChangeShowDate, uidOwner, dateBody(showID, friSlot)))
	e.goLive()
	rec("error_date_frozen", e.do(http.MethodPost, PathChangeShowDate, uidOwner, dateBody(showID, friSlot)))
	// A host without the calendar port.
	o := options(e.clock, 3)
	o.ShowEntries = nil
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	rec("error_calendar_unavailable", e.do(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot)))
	return out
}

// R5 for the dating routes, and an unwired calendar: everyone but the owner
// and admins gets the unknown show's 404 byte for byte, and a host without the
// calendar gives it to them too, before saying it is unavailable to staff.
func TestDatingRoutes_TheUnwiredCalendar(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-date-unwired-0001")
	o := options(e.clock, 3)
	o.ShowEntries = nil
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	for _, uid := range allUserIDs {
		for _, path := range []string{PathSetShowDate, PathChangeShowDate, PathRemoveShowDate} {
			w := e.do(http.MethodPost, path, uid, dateBody(id, friSlot))
			if path == PathRemoveShowDate {
				w = e.do(http.MethodPost, path, uid, refBody(id))
			}
			if uid == uidOwner || uid == uidAdmin {
				if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"unavailable"`) {
					t.Fatalf("%s as %s: %d %s", path, uid, w.Code, w.Body)
				}
				continue
			}
			if got, want := goldenOf(w), unknownCodeSignedIn(e); !bytes.Equal(got, want) {
				t.Fatalf("%s as %s: got\n%s\nwant\n%s", path, uid, got, want)
			}
		}
	}
	// Planning without a date still works.
	e.must(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","title":"Renamed"}`)
	e.must(http.MethodPost, PathDeleteShow, uidOwner, refBody(id))
}

// The dating routes when the Space roles cannot be read: the answer for a
// dated plan and for a show that never existed is the same, byte for byte.
func TestDatingRoutes_ARoleLookupFailureRevealsNothing(t *testing.T) {
	for _, fault := range []error{errors.New("roles store down"), context.DeadlineExceeded, context.Canceled} {
		e := newEnv(t)
		id, _ := e.plan(uidOwner, "rq-date-roles-0001")
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		never := facade4askstage.ShowIDFor(spaceID, uidOwner, "rq-date-never-made1")
		o := options(e.clock, 3)
		o.SpaceRoles = failingSpaceRoles{err: fault}
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		routes := map[string]func(string) string{
			PathSetShowDate:    func(s string) string { return dateBody(s, satSlot) },
			PathChangeShowDate: func(s string) string { return dateBody(s, satSlot) },
			PathRemoveShowDate: refBody,
		}
		for _, uid := range allUserIDs {
			for path, body := range routes {
				got, want := e.do(http.MethodPost, path, uid, body(id)), e.do(http.MethodPost, path, uid, body(never))
				if !bytes.Equal(goldenOf(got), goldenOf(want)) || got.Code < 400 {
					t.Fatalf("%v %s as %s: a dated plan\n%s\nnever made\n%s", fault, path, uid, goldenOf(got), goldenOf(want))
				}
			}
		}
	}
}

// The dating bodies: exact keys, the 6 KiB cap, and a failing calendar.
func TestDatingBodies(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-date-bodies-0001")
	for _, body := range []string{
		strings.Replace(dateBody(id, friSlot), `"utcOffset"`, `"utcoffset"`, 1),
		strings.Replace(dateBody(id, friSlot), `,"durationMinutes":60`, ``, 1),
		strings.Replace(dateBody(id, friSlot), `60`, `"60"`, 1),
		strings.Replace(dateBody(id, friSlot), `}`, `,"start":"2026-11-21T18:00:00Z"}`, 1),
	} {
		if w := e.do(http.MethodPost, PathSetShowDate, uidOwner, body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := e.do(http.MethodPost, PathRemoveShowDate, uidOwner, dateBody(id, friSlot)); w.Code != http.StatusBadRequest {
		t.Fatalf("remove with a date: %d", w.Code)
	}
	if w := e.do(http.MethodPost, PathChangeShowDate, uidOwner, `{"showID":"`+strings.Repeat("x", MaxBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the cap: %d", w.Code)
	}
	// A calendar fault is logged and answered unavailable; nothing is dated.
	e.cal.fail = errors.New("calendar down")
	if w := e.do(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot)); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("calendar down: %d %s", w.Code, w.Body)
	}
	e.cal.fail = nil
	if w := e.must(http.MethodPost, PathRemoveShowDate, uidOwner, refBody(id)); strings.Contains(w.Body.String(), `"start"`) {
		t.Fatalf("remove of an undated plan: %s", w.Body)
	}
}

// Slice 5's leftover: create A, create B, then A again within the same
// second: the repeat is a retry of A, so 200 with A, not 429.
func TestCreateShow_ARepeatAfterAnotherCreateWithinTheSecond(t *testing.T) {
	e := newEnv(t)
	a, _ := e.plan(uidOwner, "rq-repeat-after-000A")
	b, _ := e.plan(uidOwner, "rq-repeat-after-000B")
	e.noTick = true
	w := e.do(http.MethodPost, PathCreateShow, uidOwner, createBody("rq-repeat-after-000A"))
	if w.Code != http.StatusOK || field(t, w, "id") != a || a == b {
		t.Fatalf("repeat of A: %d %s", w.Code, w.Body)
	}
}
