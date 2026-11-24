package api4qnastage

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
)

// Going live for a free text show (Sheet 1d, G1/C-5; docs/slice10-plan.md).

// startScenario calls start_show as the organiser's page would, a repeat, and
// each refusal class: a plan, a video show, a missing entry, a cancelled
// entry, too early, too late, a show never made, and without the calendar
// port.
func startScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}

	// Make every show first, while the clock is still before friStart.
	plan, _ := e.plan(uidOwner, "rq-start-golden-plan")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(plan, friSlot))

	video, _ := e.plan(uidOwner, "rq-start-golden-video")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(video, "video"))

	id, _ := e.plan(uidOwner, "rq-start-golden-01")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))

	noEntry, _ := e.plan(uidOwner, "rq-start-golden-noentry")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(noEntry, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(noEntry))
	e.cal.mu.Lock()
	delete(e.cal.entries, noEntry)
	delete(e.cal.titles, noEntry)
	e.cal.mu.Unlock()

	cancelledEntry, _ := e.plan(uidOwner, "rq-start-golden-cancelled-entry")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(cancelledEntry, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(cancelledEntry))
	e.cal.mu.Lock()
	e.cal.canceled[cancelledEntry] = "cancelled_before_live"
	e.cal.mu.Unlock()

	early, _ := e.plan(uidOwner, "rq-start-golden-early")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(early, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(early))

	late, _ := e.plan(uidOwner, "rq-start-golden-late")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(late, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(late))

	// The clock defaults to inside the window (the planned start), so each
	// refusal is reached for its own reason; only "too early" and "too late"
	// move it.
	e.noTick = true
	e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC) // friSlot's start, in the window

	// The calls, in the sheet's table order.
	rec("error_start_planning", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(plan)))
	rec("error_start_video", e.do(http.MethodPost, PathStartShow, uidAdmin, refBody(video)))

	rec("start_show", e.must(http.MethodPost, PathStartShow, uidAdmin, refBody(id)))
	rec("start_show_repeat", e.must(http.MethodPost, PathStartShow, uidOwner, refBody(id)))
	e.noTick = false

	rec("error_start_no_entry", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(noEntry)))
	rec("error_start_entry_cancelled", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(cancelledEntry)))

	e.noTick = true
	e.clock.t = time.Date(2026, 11, 21, 17, 29, 59, 0, time.UTC) // the window opens 30 minutes before the start
	rec("error_start_too_early", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(early)))
	e.noTick = false

	e.noTick = true
	e.clock.t = time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC) // the window closes at start + 24 h
	rec("error_start_too_late", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(late)))
	e.noTick = false

	// A show never made: 404 show_not_found.
	never := facade4qnastage.ShowIDFor(spaceID, uidOwner, "rq-start-golden-never")
	rec("error_start_not_found", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(never)))

	// Without the calendar port: unavailable, before any show read.
	o := options(e.clock, 3)
	o.ShowEntries = nil
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	rec("error_start_unavailable", e.do(http.MethodPost, PathStartShow, uidOwner, refBody(id)))

	return out
}

// start_show × every identity × {a published show, a dated plan, a show
// never made}: everyone but the owner and admins gets the unknown show's 404
// byte for byte, and nothing is written. Without the calendar port, owners
// and admins are told it is unavailable; everyone else still gets the 404.
func TestStartShow_WhoMayAct(t *testing.T) {
	for _, wired := range []bool{true, false} {
		e := newEnv(t)
		published, _ := e.plan(uidOwner, "rq-start-matrix-01")
		plan, _ := e.plan(uidOwner, "rq-start-matrix-02")
		own := map[string]string{}
		for _, uid := range []string{uidAdmin, uidOwner} {
			own[uid], _ = e.plan(uidOwner, "rq-start-matrix-"+uid)
		}
		for _, id := range []string{published, plan, own[uidAdmin], own[uidOwner]} {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		}
		for _, id := range []string{published, own[uidAdmin], own[uidOwner]} {
			e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
		}
		e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
		if !wired {
			o := options(e.clock, 3)
			o.ShowEntries = nil
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		}
		never := facade4qnastage.ShowIDFor(spaceID, uidOwner, "rq-start-never-01")
		shows := map[string]string{"published": published, "plan": plan, "never made": never}
		before := e.storedShow(published).State + e.planState(plan)
		var uids []string // everyone else first, then the owner and an admin
		for _, uid := range append(allUserIDs, "") {
			if uid != uidOwner && uid != uidAdmin {
				uids = append(uids, uid)
			}
		}
		for _, uid := range append(uids, uidAdmin, uidOwner) {
			staff := uid == uidOwner || uid == uidAdmin
			if staff { // each starts a published show of its own
				shows["published"] = own[uid]
			}
			for name, id := range shows {
				w := e.do(http.MethodPost, PathStartShow, uid, refBody(id))
				if staff {
					want := map[string]int{"published": 200, "plan": 409, "never made": 404}[name]
					if !wired {
						want = 503
					}
					if w.Code != want {
						t.Fatalf("wired %v, %s as %s: %d %s", wired, name, uid, w.Code, w.Body)
					}
					if name == "published" {
						if state := e.storedShow(id).State; state != map[bool]string{true: dbo4qnastage.ShowStateLive, false: dbo4qnastage.ShowStateScheduled}[wired] {
							t.Fatalf("wired %v, started by %s: state %s", wired, uid, state)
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
			if after := e.storedShow(published).State + e.planState(plan); after != before {
				t.Fatalf("a refused start wrote:\n%s\n%s", before, after)
			}
		}
	}
}

// The unknown show's 404 for a non-admin is byte-identical whether or not
// the calendar port is wired: the role is resolved before the port is
// checked, so the answer never reveals the show or the wiring.
func TestStartShow_NonAdmin404IsByteIdenticalWithAndWithoutCalendar(t *testing.T) {
	for _, wired := range []bool{true, false} {
		e := newEnv(t)
		published, _ := e.plan(uidOwner, "rq-start-404-0001")
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(published, friSlot))
		e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(published))
		if !wired {
			o := options(e.clock, 3)
			o.ShowEntries = nil
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		}
		got := goldenOf(e.do(http.MethodPost, PathStartShow, uidMember, refBody(published)))
		if want := unknownCodeSignedIn(e); !bytes.Equal(got, want) {
			t.Fatalf("wired %v: got\n%s\nwant\n%s", wired, got, want)
		}
	}
}

// start_show's address and body: the literal path "start_show" starts a show,
// an unknown body field is refused 400, and the body cap is MaxBodyBytes
// (6 KiB), not create_show's 40 KiB.
func TestStartShow_AddressAndBody(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-start-bodies-01")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)

	// An unknown field is refused 400, before any show read.
	if w := e.do(http.MethodPost, "start_show", uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","userID":"`+uidOwner+`"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("an unknown field: %d %s", w.Code, w.Body)
	}
	// The body cap is MaxBodyBytes, not create_show's MaxPlanBodyBytes.
	if w := e.do(http.MethodPost, "start_show", uidOwner, `{"showID":"`+strings.Repeat("x", MaxBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the cap: %d", w.Code)
	}
	// The literal path starts the show.
	if w := e.must(http.MethodPost, "start_show", uidOwner, refBody(id)); field(t, w, "state") != dbo4qnastage.ShowStateLive {
		t.Fatalf("start_show: %s", w.Body)
	}
}

// One flow over HTTP: start_show goes live, the public live answer says
// "live", and end_show then succeeds.
func TestStartShow_AFlowLiveThenEnd(t *testing.T) {
	e := newEnv(t)
	id, code := e.plan(uidOwner, "rq-start-flow-01")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)

	if w := e.do(http.MethodPost, "start_show", uidOwner, refBody(id)); w.Code != http.StatusOK || field(t, w, "state") != dbo4qnastage.ShowStateLive {
		t.Fatalf("start_show: %d %s", w.Code, w.Body)
	}
	if w := e.must(http.MethodGet, "board/"+code+"/live", "", ""); jsonField(t, w.Body.Bytes(), "state") != dbo4qnastage.ShowStateLive {
		t.Fatalf("the public live answer: %s", w.Body)
	}
	if w := e.do(http.MethodPost, PathEndShow, uidOwner, `{"code":"`+code+`","requestID":"rq-start-flow-end"}`); w.Code != http.StatusOK {
		t.Fatalf("end_show: %d %s", w.Code, w.Body)
	}
}
