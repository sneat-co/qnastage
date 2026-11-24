// Copyright 2026 Sneat.co
package api4qnastage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type staffHTTPPort struct {
	actor string
	err   error
}

func (p *staffHTTPPort) CalendarState(context.Context, dal.ReadSession, dal4qnastage.ShowRef) (bool, bool, error) {
	return true, false, nil
}
func (p *staffHTTPPort) Prepare(_ context.Context, _ dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, uid, _, _ string) (f.StaffGrantWrite, error) {
	p.actor = uid
	return p, p.err
}
func (p *staffHTTPPort) PrepareRevoke(_ context.Context, _ dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, uid, _, _ string) (f.StaffGrantWrite, error) {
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
	// Viewers belong to video shows: make the seeded show one before removing.
	s := e.storedShow(showID)
	s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(testShow), s))
	}); err != nil {
		t.Fatal(err)
	}
	viewer := strings.Replace(b, `"role":"host"`, `"role":"viewer"`, 1)
	return []recorded{
		{"grant_staff_role", e.must(http.MethodPost, PathGrantStaffRole, uidOwner, b)},
		{"revoke_staff_role", e.must(http.MethodPost, PathRevokeStaffRole, uidOwner, viewer)},
	}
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

type planGrantState struct {
	staffHTTPPort
	calendar *calendar
	stateErr error
}

func (p *planGrantState) CalendarState(_ context.Context, _ dal.ReadSession, show dal4qnastage.ShowRef) (bool, bool, error) {
	p.calendar.mu.Lock()
	defer p.calendar.mu.Unlock()
	_, exists := p.calendar.entries[show.ShowID]
	return exists, p.calendar.canceled[show.ShowID] != "", p.stateErr
}

func (p *planGrantState) Prepare(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, actor, contact, role string) (f.StaffGrantWrite, error) {
	if actor != uidOwner && actor != uidAdmin && (actor != uidHost || role != "moderator") {
		return nil, f.ErrForbidden
	}
	return p.staffHTTPPort.Prepare(ctx, tx, show, actor, contact, role)
}

type failedPlanGrantRoles struct{}

func (failedPlanGrantRoles) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	return nil, errors.New("roles offline")
}

func TestPlanningStaffGrantConcealsPrivateFailures(t *testing.T) {
	e := newEnv(t)
	o := options(e.clock, 2)
	port := &planGrantState{calendar: e.cal}
	o.ShowEntries, o.Happenings = e.cal, e.cal
	o.StaffGrants = port
	mount := func() { e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o) }
	mount()
	id, code := e.plan(uidOwner, "rq-private-plan-staff")
	grant := func(uid, code, role string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"code":%q,"contactID":"contact1","role":%q}`, code, role)
		return e.do(http.MethodPost, PathGrantStaffRole, uid, body)
	}
	absent := grant(uidMember, "cccccc", "host")
	require.Equal(t, http.StatusNotFound, absent.Code)
	checkHidden := func(uid string) {
		t.Helper()
		answer := grant(uid, code, "host")
		require.Equal(t, absent.Code, answer.Code)
		require.Equal(t, absent.Body.String(), answer.Body.String())
		require.Equal(t, absent.Header().Get("Cache-Control"), answer.Header().Get("Cache-Control"))
	}
	checkHidden(uidViewerA)
	checkHidden(uidMember)
	for _, uid := range []string{uidOwner, uidAdmin} {
		answer := grant(uid, code, "host")
		require.Equal(t, http.StatusConflict, answer.Code)
		require.Contains(t, answer.Body.String(), `"no_calendar_entry"`)
	}
	port.stateErr = errors.New("calendar offline")
	checkHidden(uidMember)
	require.Equal(t, http.StatusServiceUnavailable, grant(uidOwner, code, "host").Code)
	port.stateErr = nil
	planners := o.SpaceRoles
	o.SpaceRoles = failedPlanGrantRoles{}
	mount()
	checkHidden(uidOwner)
	require.Empty(t, port.actor)
	o.SpaceRoles = planners
	mount()
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	// The owning Calendar authority still decides who may grant each role.
	checkHidden(uidViewerA)
	checkHidden(uidMember)
	port.err = f.ErrForbidden
	require.Equal(t, http.StatusServiceUnavailable, grant(uidOwner, code, "host").Code)
	port.err = nil
	require.Equal(t, http.StatusOK, grant(uidAdmin, code, "host").Code)
	require.Equal(t, uidAdmin, port.actor)
	require.Equal(t, http.StatusOK, grant(uidHost, code, "moderator").Code)
	require.Equal(t, uidHost, port.actor)
}
