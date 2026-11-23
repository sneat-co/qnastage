// Copyright (c) 2026 Sneat.co.
package api4amastage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/stretchr/testify/require"
	"net/http"
	"strings"
	"testing"
)

type hostHTTPAuthority struct{}

func (hostHTTPAuthority) ReadRoomMemberAccess(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, uid string) (f.RoomMemberAccess, error) {
	a := f.RoomMemberAccess{Member: true, ContactID: "contact1"}
	if uid == uidHost {
		a.Roles = []string{"host"}
	} else {
		a.Owner = true
	}
	return a, nil
}
func (hostHTTPAuthority) ReadRoomStaffAccess(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (f.RoomStaffAccess, error) {
	return f.RoomStaffAccess{}, nil
}

type hostHTTPRoom struct {
	turns *syntheticTurns
	err   error
}

func (p *hostHTTPRoom) Gate(context.Context, dal.ReadTransaction, dal4amastage.ShowRef, string) (f.HostBroadcastGate, error) {
	return f.HostBroadcastGate{Epoch: 1, ContactID: "contact1"}, p.err
}
func (p *hostHTTPRoom) Prepare(ctx context.Context, tx dal.ReadwriteTransaction, s dal4amastage.ShowRef, uid, _ string, rev int, next f.CallInTurnStage) (f.CallInStageWrite, error) {
	return p.turns.Prepare(ctx, tx, s, rev, uid, next)
}

type hostHTTPConsent struct{}

func (hostHTTPConsent) ReadOwnConsent(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (f.BroadcastConsentSnapshot, error) {
	return f.BroadcastConsentSnapshot{}, nil
}
func (hostHTTPConsent) PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, string) (f.BroadcastWithdrawalWrite, error) {
	panic("not withdrawal")
}
func hostBroadcastEnv(t *testing.T) (*env, *hostHTTPRoom) {
	e, _ := callInAPIEnv(t)
	p := &hostHTTPRoom{turns: &syntheticTurns{p: &syntheticPromptPort{clock: e.clock}}}
	o := options(e.clock, 2)
	o.HostBroadcastRoom = p
	o.RoomMemberAccess = hostHTTPAuthority{}
	o.RoomStaffAccess = hostHTTPAuthority{}
	o.CallInConsents = syntheticCallInConsent{}
	o.CallInWording = "synthetic-v1"
	o.CallInTurns = p.turns
	o.BroadcastConsentWithdrawal = hostHTTPConsent{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e, p
}

func TestHostBroadcastHTTPContract(t *testing.T) {
	e, p := hostBroadcastEnv(t)
	path := PathHostBroadcastStatus + "?code=" + e.code
	w := e.must(http.MethodGet, path, uidHost, "")
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	var status f.HostBroadcastStatus
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &status))
	require.Equal(t, "absent", status.Consent)
	require.False(t, status.Selected)
	require.Len(t, status.Token, 68)
	body := fmt.Sprintf(`{"code":%q,"wording":%q,"token":%q,"affirmative":true}`, e.code, status.Wording, status.Token)
	for _, tc := range []struct {
		method, path, uid, body string
		want                    int
	}{
		{http.MethodGet, path, "", "", 401}, {http.MethodGet, path, uidOwner, "", 403},
		{http.MethodGet, PathHostBroadcastStatus, uidHost, "", 400}, {http.MethodGet, path + "&code=x", uidHost, "", 400}, {http.MethodGet, path + "&uid=x", uidHost, "", 400}, {http.MethodGet, path + "&x=%zz", uidHost, "", 400},
		{http.MethodPost, path, uidHost, body, 405}, {http.MethodGet, PathHostBroadcastEnter, uidHost, "", 405},
		{http.MethodPost, PathHostBroadcastEnter, "", body, 401}, {http.MethodPost, PathHostBroadcastEnter, uidOwner, body, 403},
		{http.MethodPost, PathHostBroadcastEnter, uidHost, strings.TrimSuffix(body, "}") + `,"userID":"other"}`, 400},
		{http.MethodPost, PathHostBroadcastEnter, uidHost, strings.Replace(body, `"affirmative":true`, `"affirmative":false`, 1), 400},
		{http.MethodPost, PathHostBroadcastEnter, uidHost, strings.Replace(body, `"affirmative":true`, `"affirmative":null`, 1), 400},
		{http.MethodPost, PathHostBroadcastEnter, uidHost, body + body, 400},
	} {
		got := e.do(tc.method, tc.path, tc.uid, tc.body)
		require.Equal(t, tc.want, got.Code, got.Body.String())
		require.Contains(t, got.Header().Get("Cache-Control"), "no-store")
	}
	w = e.must(http.MethodPost, PathHostBroadcastEnter, uidHost, body)
	require.JSONEq(t, `{"consent":"yes","selected":true}`, w.Body.String())
	w = e.do(http.MethodPost, PathHostBroadcastEnter, uidHost, body)
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "host_broadcast_stale")
	p.err = f.ErrHostBroadcastNotReady
	w = e.do(http.MethodGet, path, uidHost, "")
	require.Equal(t, 409, w.Code)
	require.Contains(t, w.Body.String(), "host_broadcast_not_ready")
}
