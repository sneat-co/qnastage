package api4askstage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// The organiser's cancel before live of an unpaid show (the owner,
// 2026-11-15; docs/slice8-plan.md).

// cancelScenario calls cancel_show as the staff page would, its refusal of
// a plan, and the public live answer of the cancelled show.
func cancelScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	id, code := e.plan(uidOwner, "rq-cancel-golden-01")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	rec("error_cancel_planning", e.do(http.MethodPost, PathCancelShow, uidOwner, refBody(id)))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	rec("cancel_show", e.must(http.MethodPost, PathCancelShow, uidAdmin, refBody(id)))
	rec("cancel_show_repeat", e.must(http.MethodPost, PathCancelShow, uidOwner, refBody(id)))
	rec("live_cancelled", e.must(http.MethodGet, "board/"+code+"/live", "", ""))
	return out
}

// cancel_show × every identity × {a published show, a dated plan, a show
// never made}: everyone but the owner and admins gets the unknown show's 404
// byte for byte, and nothing is written. Without the calendar port, owners
// and admins are told it is unavailable; everyone else still gets the 404.
func TestCancelShow_WhoMayAct(t *testing.T) {
	for _, wired := range []bool{true, false} {
		e := newEnv(t)
		published, _ := e.plan(uidOwner, "rq-cancel-matrix-01")
		plan, _ := e.plan(uidOwner, "rq-cancel-matrix-02")
		own := map[string]string{}
		for _, uid := range []string{uidAdmin, uidOwner} {
			own[uid], _ = e.plan(uidOwner, "rq-cancel-matrix-"+uid)
		}
		for _, id := range []string{published, plan, own[uidAdmin], own[uidOwner]} {
			e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
		}
		for _, id := range []string{published, own[uidAdmin], own[uidOwner]} {
			e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
		}
		if !wired {
			o := options(e.clock, 3)
			o.ShowEntries = nil
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		}
		never := facade4askstage.ShowIDFor(spaceID, uidOwner, "rq-cancel-never-01")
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
			if staff { // each cancels a published show of its own
				shows["published"] = own[uid]
			}
			for name, id := range shows {
				w := e.do(http.MethodPost, PathCancelShow, uid, refBody(id))
				if staff {
					want := map[string]int{"published": 200, "plan": 409, "never made": 404}[name]
					if !wired {
						want = 503
					}
					if w.Code != want {
						t.Fatalf("wired %v, %s as %s: %d %s", wired, name, uid, w.Code, w.Body)
					}
					if name == "published" {
						if state := e.storedShow(id).State; state != map[bool]string{true: "cancelled", false: "scheduled"}[wired] {
							t.Fatalf("wired %v, cancelled by %s: state %s", wired, uid, state)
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
				t.Fatalf("a refused cancel wrote:\n%s\n%s", before, after)
			}
		}
	}
}

// The free text show cancelled end to end, through the real routes only:
// create, date, publish, a question approved and voted, cancel; the public
// page then reads cancelled (title, no counts, never asked again, kept 5
// minutes), a new question is refused at once and a vote once T2's copy is
// refreshed, and the code still answers.
func TestCancelShow_EndToEnd(t *testing.T) {
	e := newEnv(t)
	w := e.do(http.MethodPost, PathCreateShow, uidAdmin,
		`{"spaceID":"`+string(spaceID)+`","requestID":"rq-cancel-e2e-00001","title":"Thursday AMA","settings":{"callerSeconds":120}}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	id, code := field(t, w, "id"), field(t, w, "code")
	e.must(http.MethodPost, PathSetShowDate, uidAdmin, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidAdmin, refBody(id))
	e.code = code
	q := e.submit(uidViewerA, "rq-cancel-e2e-q1", "What mic do you use?")
	e.command(PathApproveQuestion, uidOwner, q)
	e.must(http.MethodPost, PathVote, uidViewerB, `{"code":"`+code+`","questionID":"`+q+`"}`)
	cancel := e.must(http.MethodPost, PathCancelShow, uidOwner, refBody(id))
	if field(t, cancel, "state") != dbo4askstage.ShowStateCancelled || strings.Contains(cancel.Body.String(), `"start"`) {
		t.Fatalf("cancel: %s", cancel.Body)
	}
	for _, uid := range append(allUserIDs, "") {
		live := e.must(http.MethodGet, "board/"+code+"/live", uid, "")
		body := live.Body.String()
		if jsonField(t, live.Body.Bytes(), "state") != dbo4askstage.StampCancelled || !strings.Contains(body, `"title":"Thursday AMA"`) ||
			!strings.Contains(body, `"counts":{}`) || !strings.Contains(body, `"pollSeconds":0`) || strings.Contains(body, `"start"`) ||
			live.Header().Get("CDN-Cache-Control") != "public, max-age=300" {
			t.Fatalf("live as %q: %s %v", uid, body, live.Header())
		}
	}
	submit := e.do(http.MethodPost, PathSubmitQuestion, uidViewerB,
		`{"code":"`+code+`","requestID":"rq-cancel-e2e-q2","text":"Is it still on?","displayName":"Viewer B"}`)
	if submit.Code != http.StatusConflict || !strings.Contains(submit.Body.String(), `"submissions_closed"`) {
		t.Fatalf("submit: %d %s", submit.Code, submit.Body)
	}
	e.clock.t = e.clock.t.Add(6 * time.Second) // past T2's 5 s copy
	vote := e.do(http.MethodPost, PathVote, uidViewerA, `{"code":"`+code+`","questionID":"`+q+`"}`)
	if vote.Code != http.StatusConflict || !strings.Contains(vote.Body.String(), `"not_votable"`) {
		t.Fatalf("vote: %d %s", vote.Code, vote.Body)
	}
	s := e.storedShow(id)
	if s.State != dbo4askstage.ShowStateCancelled || s.Charge != nil || s.Refund != nil || s.SweepAt == nil {
		t.Fatalf("stored show: %+v", s)
	}
	// End is refused: a cancelled show is not ended.
	if end := e.do(http.MethodPost, PathEndShow, uidOwner, `{"code":"`+code+`"}`); end.Code != http.StatusConflict {
		t.Fatalf("end: %d %s", end.Code, end.Body)
	}
}

// The route's address is cancel_show (the client's host-source.ts names it),
// its body is exactly {spaceID, showID} under the 6 KiB cap, and a calendar
// fault answers unavailable with nothing cancelled.
func TestCancelShow_AddressAndBody(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-cancel-bodies-01")
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	for _, body := range []string{
		dateBody(id, friSlot),
		strings.Replace(refBody(id), `}`, `,"requestID":"rq-1"}`, 1),
		`{"spaceID":"` + string(spaceID) + `","showID":` + `1}`,
		`[]`,
	} {
		if w := e.do(http.MethodPost, "cancel_show", uidOwner, body); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := e.do(http.MethodPost, "cancel_show", uidOwner, `{"showID":"`+strings.Repeat("x", MaxBodyBytes)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the cap: %d", w.Code)
	}
	e.cal.fail = errors.New("calendar down")
	if w := e.do(http.MethodPost, "cancel_show", uidOwner, refBody(id)); w.Code != http.StatusServiceUnavailable || e.storedShow(id).State != dbo4askstage.ShowStateScheduled {
		t.Fatalf("calendar down: %d %s", w.Code, w.Body)
	}
	e.cal.fail = nil
	if w := e.must(http.MethodPost, "cancel_show", uidOwner, refBody(id)); field(t, w, "state") != dbo4askstage.ShowStateCancelled {
		t.Fatalf("cancel: %s", w.Body)
	}
}
