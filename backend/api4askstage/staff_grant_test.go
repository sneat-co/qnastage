// Copyright 2026 Sneat.co
package api4askstage

import (
	"context"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"net/http"
	"strings"
	"testing"
)

type staffHTTPPort struct {
	actor string
	err   error
}

func (p *staffHTTPPort) CalendarState(context.Context, dal.ReadSession, dal4askstage.ShowRef) (bool, bool, error) {
	return true, false, nil
}
func (p *staffHTTPPort) Prepare(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, uid, _, _ string) (f.StaffGrantWrite, error) {
	p.actor = uid
	return p, p.err
}
func (p *staffHTTPPort) Apply(context.Context) error { return p.err }
func staffHTTPEnv(t *testing.T) (*env, *staffHTTPPort, string) {
	e := newEnv(t)
	p := new(staffHTTPPort)
	o := options(e.clock, 2)
	o.StaffGrants = p
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e, p, fmt.Sprintf(`{"code":%q,"contactID":"contact1","role":"host"}`, e.code)
}
func staffGrantScenario(t *testing.T) []recorded {
	e, _, b := staffHTTPEnv(t)
	return []recorded{{"grant_staff_role", e.must(http.MethodPost, PathGrantStaffRole, uidOwner, b)}}
}
func TestStaffGrantStrictHTTP(t *testing.T) {
	e, p, b := staffHTTPEnv(t)
	w := e.do(http.MethodPost, PathGrantStaffRole, uidOwner, b)
	if w.Code != 200 || p.actor != uidOwner || w.Body.String() != `{"contactID":"contact1","role":"host"}` {
		t.Fatal(w.Code, w.Body, p.actor)
	}
	for _, bad := range []string{"{}", "null", "[]", b + "{}", strings.Replace(b, `"role":"host"`, `"role":"host","role":"host"`, 1), strings.Replace(b, `"code"`, `"Code"`, 1), strings.Replace(b, `"role":"host"`, `"role":null`, 1), strings.Replace(b, `"role":"host"`, `"role":4`, 1), strings.Replace(b, `"role":"host"`, `"role":"speaker"`, 1), strings.TrimSuffix(b, "}") + `,"actorUID":"forged"}`, strings.TrimSuffix(b, "}") + `,"spaceID":"other"}`, strings.TrimSuffix(b, "}") + `,"userID":"other"}`} {
		w = e.do(http.MethodPost, PathGrantStaffRole, uidOwner, bad)
		if w.Code != 400 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(bad, w.Code, w.Body)
		}
	}
	w = e.do(http.MethodPost, PathGrantStaffRole, "", b)
	if w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
	w = e.do(http.MethodGet, PathGrantStaffRole, uidOwner, "")
	if w.Code != 405 {
		t.Fatal(w.Code, w.Body)
	}
	p.err = f.ErrForbidden
	w = e.do(http.MethodPost, PathGrantStaffRole, uidOwner, b)
	if w.Code != 503 || strings.Contains(w.Body.String(), "forbidden") {
		t.Fatal(w.Code, w.Body)
	}
	w = e.do(http.MethodPost, PathGrantStaffRole, uidOwner, strings.Repeat(" ", MaxBodyBytes)+b)
	if w.Code != 413 {
		t.Fatal(w.Code, w.Body)
	}
}
