package api4askstage

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// createBodyIn is createBody with a languages field (raw JSON).
func createBodyIn(rid, languages string) string {
	return strings.TrimSuffix(createBody(rid), "}") + `,"languages":` + languages + `}`
}

// languagesOf is the answer's show's languages.
func languagesOf(t *testing.T, w *httptest.ResponseRecorder) []string {
	t.Helper()
	var m struct {
		Show struct {
			Languages []string `json:"languages"`
		} `json:"show"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || m.Show.Languages == nil {
		t.Fatalf("%s: %v", w.Body, err)
	}
	return m.Show.Languages
}

// languageScenario records the show languages' answers (the owner,
// 2026-11-16): a create and an edit with languages, the filtered list with
// and without a match, and the two refusals.
func languageScenario(t *testing.T) []recorded {
	e := newEnv(t)
	var out []recorded
	rec := func(name string, w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
		out = append(out, recorded{name, w})
		return w
	}
	w := rec("create_show_languages", e.created(createBodyIn("rq-lang-golden-0001", `["de","EN","de"]`)))
	id := field(t, w, "id")
	rec("edit_show_languages", e.must(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","languages":["de","pt"]}`))
	rec("planning_shows_language", e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID)+"&language=pt", uidAdmin, ""))
	rec("planning_shows_language_none", e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID)+"&language=fr", uidAdmin, ""))
	rec("error_bad_request_languages", e.do(http.MethodPost, PathCreateShow, uidOwner, createBodyIn("rq-lang-golden-0002", `["en","xx"]`)))
	rec("error_bad_request_language_filter", e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID)+"&language=xx", uidAdmin, ""))
	return out
}

// Through the routes: every rule refused with the one bad_request, the
// default for an old client, normalising, the edit round trip and the filter.
func TestRoutes_Languages(t *testing.T) {
	e := newEnv(t)
	badRequest := goldenOf(e.do(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+showID+`","title":""}`))
	// Left out (an old client): ["en"].
	w := e.created(createBody("rq-lang-route-0001"))
	if got := languagesOf(t, w); !reflect.DeepEqual(got, []string{"en"}) {
		t.Fatalf("default = %v", got)
	}
	en := field(t, w, "id")
	for name, langs := range map[string]string{
		"empty":        `[]`,
		"unknown code": `["en","xx"]`,
		"too many":     `["en","de","fr","es","it","pt"]`,
		"region":       `["pt-BR"]`,
		"not a string": `[1]`,
		"null entry":   `[null]`,
	} {
		w := e.do(http.MethodPost, PathCreateShow, uidOwner, createBodyIn("rq-lang-route-0002", langs))
		if w.Code != http.StatusBadRequest || (name != "not a string" && string(goldenOf(w)) != string(badRequest)) {
			t.Fatalf("create %s: %d %s", name, w.Code, w.Body)
		}
		if w.Code == http.StatusBadRequest && strings.Contains(w.Body.String(), "xx") {
			t.Fatalf("create %s echoes the value: %s", name, w.Body)
		}
		w = e.do(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+en+`","languages":`+langs+`}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("edit %s: %d %s", name, w.Code, w.Body)
		}
	}
	// Upper case and repeats are normalised, order kept.
	w = e.created(createBodyIn("rq-lang-route-0003", `["PT","en","pt","EN"]`))
	pt := field(t, w, "id")
	if got := languagesOf(t, w); !reflect.DeepEqual(got, []string{"pt", "en"}) {
		t.Fatalf("normalised = %v", got)
	}
	// The edit round trip: the planned page reads what the edit wrote.
	code := field(t, w, "code")
	e.must(http.MethodPost, PathEditShow, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+pt+`","languages":["pt","DE"]}`)
	if got := languagesOf(t, e.must(http.MethodGet, PathShowByCode+"?code="+code, uidOwner, "")); !reflect.DeepEqual(got, []string{"pt", "de"}) {
		t.Fatalf("after edit = %v", got)
	}
	// The filter, any case; the seeded (published) show is English too.
	for lang, want := range map[string][]string{"en": {en, showID}, "EN": {en, showID}, "de": {pt}, "fr": {}, "": {pt, en, showID}} {
		var got []string
		for _, s := range showsOf(t, e.must(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID)+"&language="+lang, uidOwner, "")) {
			got = append(got, fmt.Sprint(s["id"]))
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("language %q: %v, want %v", lang, got, want)
		}
	}
	// A stranger gets the unknown show's 404 before the filter is checked.
	if w := e.do(http.MethodGet, PathPlanningShows+"?spaceID="+string(spaceID)+"&language=xx", uidMember, ""); w.Code != http.StatusNotFound {
		t.Fatalf("stranger: %d", w.Code)
	}
}

// created posts a create_show body as the owner and wants 201.
func (e *env) created(body string) *httptest.ResponseRecorder {
	e.t.Helper()
	w := e.do(http.MethodPost, PathCreateShow, uidOwner, body)
	if w.Code != http.StatusCreated {
		e.t.Fatalf("create_show: %d %s", w.Code, w.Body)
	}
	return w
}
