package api4askstage

import (
	"net/http"
	"strings"
	"testing"
)

// The counted usage is on the host board for the host and the organiser,
// and in no answer the audience, a moderator or an anonymous caller gets.
func TestUsage_StaffOnly(t *testing.T) {
	e := newEnv(t)
	e.goLive()
	e.must(http.MethodPost, PathEndShow, uidOwner, `{"code":"`+e.code+`","requestID":"rq-e1"}`)
	e.countUsage()
	for _, uid := range []string{uidHost, uidOwner} {
		if b := e.must(http.MethodGet, e.path(PathHostBoard), uid, "").Body.String(); !strings.Contains(b, `"usage"`) {
			t.Errorf("%s: no usage on the host board: %s", uid, b)
		}
	}
	if b := e.must(http.MethodGet, e.path(PathHostBoard), uidModerator, "").Body.String(); strings.Contains(b, "usage") {
		t.Errorf("a moderator sees usage: %s", b)
	}
	for _, uid := range []string{"", uidViewerA} {
		for _, p := range []string{PathLive, "board/{code}/list/0", "board/{code}/page/0/0"} {
			if w := e.do(http.MethodGet, e.path(p), uid, ""); strings.Contains(w.Body.String(), "usage") {
				t.Errorf("%q %s shows usage: %s", uid, p, w.Body.String())
			}
		}
		if w := e.do(http.MethodGet, e.path(PathHostBoard), uid, ""); w.Code == http.StatusOK || strings.Contains(w.Body.String(), "usage") {
			t.Errorf("%q host board: %d %s", uid, w.Code, w.Body.String())
		}
	}
}
