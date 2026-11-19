package api4askstage

import (
	"net/http"
	"strings"
	"testing"
)

// level.demo (contract item 2): a video demo is answered with level.demo and
// a top-level demo; a text demo is a bad request.
func TestEditShowDemoLevel(t *testing.T) {
	e := newEnv(t)
	id, _ := e.plan(uidOwner, "rq-demo-level-0001")
	body := `{"spaceID":"` + string(spaceID) + `","showID":"` + id + `","level":{"kind":"text","demo":true}}`
	if w := e.do(http.MethodPost, PathEditShow, uidOwner, body); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body)
	}
	body = strings.Replace(body, `"text"`, `"video"`, 1)
	w := e.must(http.MethodPost, PathEditShow, uidOwner, body)
	if !strings.Contains(w.Body.String(), `"level":{"kind":"video","demo":true}`) || !strings.Contains(w.Body.String(), `,"demo":true}`) {
		t.Fatal(w.Body)
	}
	if s := e.storedShow(id); !s.IsDemo() {
		t.Fatalf("%+v", s.Level)
	}
}

// A demo selection must match the show (contract item 4).
func TestSingleShowDemoSelectionMustMatch(t *testing.T) {
	e, _, id, _ := singleCheckoutHTTP(t)
	w := e.do(http.MethodPost, PathSingleShowOffer, uidOwner, `{"spaceID":"`+string(spaceID)+`","showID":"`+id+`","demo":true}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "purchase_quote_changed") {
		t.Fatal(w.Code, w.Body)
	}
}
