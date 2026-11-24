// Copyright 2026 Sneat.co
package api4amastage

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/stretchr/testify/require"
)

// httpStage is the Meetingus stage and its guest removal, in memory.
type httpStage struct {
	st      f.CallInTurnStage
	removed []string
}

func (s *httpStage) Read(context.Context, dal.ReadSession, dal4amastage.ShowRef) (f.CallInTurnStage, error) {
	st := s.st
	st.OnAir = slices.Clone(s.st.OnAir)
	return st, nil
}
func (s *httpStage) Prepare(_ context.Context, _ dal.ReadwriteTransaction, _ dal4amastage.ShowRef, rev int, _ string, next f.CallInTurnStage) (f.CallInStageWrite, error) {
	next.Rev = rev + 1
	return f.CallInStageWrite{Stage: next, Apply: func(context.Context) error { s.st = next; return nil }}, nil
}
func (s *httpStage) PrepareGuestRemovalInTx(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, _, uid string, rev int, next f.CallInTurnStage) (f.CallInStageWrite, error) {
	sw, _ := s.Prepare(ctx, tx, show, rev, "", next)
	apply := sw.Apply
	sw.Apply = func(ctx context.Context) error { s.removed = append(s.removed, uid); return apply(ctx) }
	return sw, nil
}

// httpConsent: the users who said yes to being broadcast.
type httpConsent map[string]bool

func (c httpConsent) ReadOwnConsent(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, uid string) (f.BroadcastConsentSnapshot, error) {
	if !c[uid] {
		return f.BroadcastConsentSnapshot{}, nil
	}
	return f.BroadcastConsentSnapshot{Present: true, Answer: "yes", At: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), Wording: f.CallerBroadcastNoticeID}, nil
}
func (httpConsent) PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, string) (f.BroadcastWithdrawalWrite, error) {
	panic("not used")
}

// guestAccess: viewer A is the guest (contact1); the owner and host may host.
type guestAccess struct{ f.CallInEntitlements }

func (guestAccess) Read(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, uid string) (f.CallInAccess, error) {
	switch uid {
	case uidViewerA:
		return f.CallInAccess{ContactID: "contact1", Roles: []string{f.ParticipantRoleGuest}}, nil
	case uidOwner, uidHost:
		return f.CallInAccess{ContactID: "c-" + uid, Roles: []string{f.ParticipantRoleHost}, CanHost: true}, nil
	}
	return f.CallInAccess{}, f.ErrForbidden
}

// guestStageScenario: an accepted guest put on stage, listed, refused when
// stale or unknown, and removed for good.
func guestStageScenario(t *testing.T) []recorded {
	e, p := guestHTTPEnv(t)
	e.must(http.MethodPost, PathCreateGuestInvite, uidOwner, fmt.Sprintf(`{"code":%q,"requestID":"rq-guest-1"}`, e.code))
	e.must(http.MethodPost, PathAcceptGuestInvite, uidViewerA, fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"pin1"}`, e.code))
	e.goLive()
	p.stage.st = f.CallInTurnStage{CallInStage: f.CallInStage{Rev: 1}, OnAir: []string{uidHost}}
	body := func(on bool, rev int) string {
		return fmt.Sprintf(`{"code":%q,"contactID":"contact1","onStage":%t,"rev":%d}`, e.code, on, rev)
	}
	out := []recorded{{"set_guest_stage", e.must(http.MethodPost, PathSetGuestStage, uidOwner, body(true, 1))}}
	out = append(out, recorded{"show_guests_on_stage", e.must(http.MethodGet, PathShowGuests+"?code="+e.code, uidOwner, "")})
	out = append(out, recorded{"live_on_air", e.must(http.MethodGet, e.path(PathLive), "", "")})
	out = append(out, recorded{"my_guest_stage", e.must(http.MethodGet, PathMyGuestStage+"?code="+e.code, uidViewerA, "")})
	out = append(out, recorded{"error_set_guest_stage_stale", e.do(http.MethodPost, PathSetGuestStage, uidOwner, body(false, 1))})
	out = append(out, recorded{"error_guest_not_found", e.do(http.MethodPost, PathSetGuestStage, uidOwner,
		fmt.Sprintf(`{"code":%q,"contactID":"contact9","onStage":true,"rev":2}`, e.code))})
	p.stage.st.OnAir = []string{uidHost, "a", "b", "c", "d", "e"}
	out = append(out, recorded{"error_stage_full", e.do(http.MethodPost, PathSetGuestStage, uidOwner, body(true, 2))})
	return out
}

func TestGuestStageRoutes(t *testing.T) {
	rs := guestStageScenario(t)
	codes := map[string]int{}
	for _, r := range rs {
		codes[r.name] = r.w.Code
		if r.name != "live_on_air" {
			require.Contains(t, r.w.Header().Get("Cache-Control"), "no-store", r.name)
		}
		require.NotContains(t, r.w.Body.String(), uidViewerA, r.name) // no user IDs leak
	}
	require.Contains(t, rs[2].w.Body.String(), `"onAir":true`)
	require.Equal(t, map[string]int{"live_on_air": 200, "my_guest_stage": 200, "set_guest_stage": 200, "show_guests_on_stage": 200, "error_set_guest_stage_stale": 409, "error_guest_not_found": 404, "error_stage_full": 409}, codes)
	require.Contains(t, rs[6].w.Body.String(), `"code":"stage_full"`)
	require.JSONEq(t, `{"contactID":"contact1","onStage":true,"rev":2,"broadcast":"yes"}`, rs[0].w.Body.String())
	require.JSONEq(t, `{"onStage":true}`, rs[3].w.Body.String())
	require.Contains(t, rs[5].w.Body.String(), `"code":"guest_not_found"`)

	e, p := guestHTTPEnv(t)
	e.goLive()
	ok := fmt.Sprintf(`{"code":%q,"contactID":"contact1","onStage":true,"rev":0}`, e.code)
	for _, tc := range []struct {
		uid, body string
		status    int
	}{
		{"", ok, 401},
		{uidOwner, fmt.Sprintf(`{"code":%q,"contactID":"contact1","onStage":true}`, e.code), 400}, // rev required
		{uidOwner, fmt.Sprintf(`{"code":%q,"contactID":"contact1","onStage":true,"rev":0,"x":1}`, e.code), 400},
		{uidMember, ok, 403},
		{uidOwner, ok, 404}, // not accepted yet: not a guest
	} {
		w := e.do(http.MethodPost, PathSetGuestStage, tc.uid, tc.body)
		require.Equal(t, tc.status, w.Code, w.Body.String())
	}
	require.Equal(t, http.StatusMethodNotAllowed, e.do(http.MethodGet, PathSetGuestStage, uidOwner, "").Code)
	// my_guest_stage: the guest reads their own stage; nobody else may
	mine := PathMyGuestStage + "?code=" + e.code
	require.JSONEq(t, `{"onStage":false}`, e.must(http.MethodGet, mine, uidViewerA, "").Body.String())
	p.stage.st.OnAir = []string{uidViewerA}
	w := e.must(http.MethodGet, mine, uidViewerA, "")
	require.JSONEq(t, `{"onStage":true}`, w.Body.String())
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	for _, tc := range []struct {
		uid, path string
		status    int
	}{
		{"", mine, 401},
		{uidOwner, mine, 403},
		{uidViewerA, PathMyGuestStage, 400},
		{uidViewerA, mine + "&x=1", 400},
		{uidViewerA, PathMyGuestStage + "?code=%zz", 400},
	} {
		w := e.do(http.MethodGet, tc.path, tc.uid, "")
		require.Equal(t, tc.status, w.Code, tc.path+" "+w.Body.String())
	}
	require.Equal(t, http.StatusMethodNotAllowed, e.do(http.MethodPost, mine, uidViewerA, "{}").Code)
	p.stage.st.OnAir = nil
	// full stage: 409
	e.must(http.MethodPost, PathCreateGuestInvite, uidOwner, fmt.Sprintf(`{"code":%q,"requestID":"rq-guest-1"}`, e.code))
	e.must(http.MethodPost, PathAcceptGuestInvite, uidViewerA, fmt.Sprintf(`{"code":%q,"inviteID":"inv1","pin":"pin1"}`, e.code))
	p.stage.st.OnAir = []string{"a", "b", "c", "d", "e", "f"}
	w = e.do(http.MethodPost, PathSetGuestStage, uidOwner, ok)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), `"code":"stage_full"`)
	// removal takes the guest off stage and bans them
	p.stage.st.OnAir = []string{uidViewerA}
	e.must(http.MethodPost, PathRevokeStaffRole, uidOwner, fmt.Sprintf(`{"code":%q,"contactID":"contact1","role":"guest"}`, e.code))
	require.Equal(t, []string{uidViewerA}, p.stage.removed)
	require.Empty(t, p.stage.st.OnAir)
}
