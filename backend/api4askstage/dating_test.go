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
		for path, body := range map[string]string{PathSetShowDate: dateBody(id, friSlot), PathChangeShowDate: dateBody(id, friSlot), PathRemoveShowDate: refBody(id)} {
			w := e.do(http.MethodPost, path, uid, body)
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
	for _, tc := range []struct {
		fault      error
		code       string
		retryAfter string
	}{
		{errors.New("roles store down"), "unavailable", ""},
		{context.DeadlineExceeded, "try_again", "2"},
		{context.Canceled, "try_again", "2"},
	} {
		e := newEnv(t)
		id, _ := e.plan(uidOwner, "rq-date-roles-0001")
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		never := facade4askstage.ShowIDFor(spaceID, uidOwner, "rq-date-never-made1")
		o := options(e.clock, 3)
		o.SpaceRoles = failingSpaceRoles{err: tc.fault}
		o.Happenings, o.ShowEntries = e.cal, e.cal // the plan stays dated
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		routes := map[string]func(string) string{
			PathSetShowDate:    func(s string) string { return dateBody(s, satSlot) },
			PathChangeShowDate: func(s string) string { return dateBody(s, satSlot) },
			PathRemoveShowDate: refBody,
			PathEditShow: func(s string) string {
				return `{"spaceID":"` + string(spaceID) + `","showID":"` + s + `","title":"New"}`
			},
			PathDeleteShow:  refBody,
			PathPublishShow: refBody,
			PathCancelShow:  refBody,
		}
		wantBody := `{"error":{"code":"` + tc.code + `","message":"` + classify(tc.fault).Message + `"}}`
		for _, uid := range allUserIDs {
			for path, body := range routes {
				for name, show := range map[string]string{"a dated plan": id, "a show never made": never} {
					w := e.do(http.MethodPost, path, uid, body(show))
					if w.Code != http.StatusServiceUnavailable || w.Body.String() != wantBody || w.Header().Get("Retry-After") != tc.retryAfter ||
						w.Header().Get("Cache-Control") != "private, no-store" {
						t.Fatalf("%v %s as %s, %s: %d %q %v; want 503 %s", tc.fault, path, uid, name, w.Code, w.Body, w.Header(), wantBody)
					}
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

// A title the calendar would refuse is a 400 at create and at a dated plan's
// rename, never a 503 at dating.
func TestPlanTitles_TheCalendarWouldRefuseAreBadRequests(t *testing.T) {
	e := newEnv(t)
	w := e.do(http.MethodPost, PathCreateShow, uidOwner, strings.Replace(createBody("rq-title-pad-0001"), `"AMA: home studios"`, `"AMA: home studios "`, 1))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"bad_request"`) {
		t.Fatalf("create with a padded title: %d %s", w.Code, w.Body)
	}
	id, _ := e.plan(uidOwner, "rq-title-pad-0002")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	w = e.do(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","title":" Renamed"}`)
	if w.Code != http.StatusBadRequest || e.cal.titles[id] != "AMA: home studios" {
		t.Fatalf("rename to a padded title: %d %s, entry title %q", w.Code, w.Body, e.cal.titles[id])
	}
}
