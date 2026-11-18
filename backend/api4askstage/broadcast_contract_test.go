// Copyright (c) 2026 Sneat Co.
package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/stretchr/testify/require"
)

type contractConsent struct{ saved f.BroadcastConsentSnapshot }

func (c *contractConsent) ReadOwnConsent(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (f.BroadcastConsentSnapshot, error) {
	return c.saved, nil
}

func (c *contractConsent) PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string) (f.BroadcastWithdrawalWrite, error) {
	saved := c.saved
	if saved.Present {
		saved.Answer = "withdrawn"
	}
	return f.BroadcastWithdrawalWrite{Saved: saved, Apply: func(context.Context) error { c.saved = saved; return nil }}, nil
}

func broadcastJourney(t *testing.T) []recorded {
	e, _ := hostBroadcastEnv(t)
	status := e.must(http.MethodGet, PathHostBroadcastStatus+"?code="+e.code, uidHost, "")
	var gate f.HostBroadcastStatus
	require.NoError(t, json.Unmarshal(status.Body.Bytes(), &gate))
	entry := e.must(http.MethodPost, PathHostBroadcastEnter, uidHost, fmt.Sprintf(`{"code":%q,"wording":%q,"token":%q,"affirmative":true}`, e.code, gate.Wording, gate.Token))
	o := options(e.clock, 2)
	o.BroadcastConsentWithdrawal = &contractConsent{saved: f.BroadcastConsentSnapshot{Present: true, Answer: "yes", At: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC), Wording: "synthetic-v1"}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	withdraw := e.must(http.MethodPost, PathWithdrawBroadcastConsent, uidViewerA, fmt.Sprintf(`{"code":%q}`, e.code))
	read := e.must(http.MethodGet, PathMyBroadcastConsent+"?code="+e.code, uidViewerA, "")
	return []recorded{{PathHostBroadcastStatus, status}, {PathHostBroadcastEnter, entry}, {PathWithdrawBroadcastConsent, withdraw}, {PathMyBroadcastConsent, read}}
}

func TestBroadcastRoutesConcealUnpublishedPlan(t *testing.T) {
	e, _ := hostBroadcastEnv(t)
	o := e.api.options
	o.BroadcastConsentWithdrawal = &contractConsent{}
	e.api = New(e.api.db, o)
	_, code := e.plan(uidOwner, "rq-private-broadcast-plan")
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, PathHostBroadcastStatus + "?code=CODE", ""},
		{http.MethodPost, PathHostBroadcastEnter, fmt.Sprintf(`{"code":"CODE","affirmative":true,"wording":"synthetic-v1","token":"hb1-%s"}`, strings.Repeat("a", 64))},
		{http.MethodGet, PathMyBroadcastConsent + "?code=CODE", ""},
		{http.MethodPost, PathWithdrawBroadcastConsent, `{"code":"CODE"}`},
	} {
		unknown := e.do(tc.method, strings.ReplaceAll(tc.path, "CODE", "cccccc"), uidViewerA, strings.ReplaceAll(tc.body, "CODE", "cccccc"))
		require.Equal(t, http.StatusNotFound, unknown.Code, tc.path)
		plan := e.do(tc.method, strings.ReplaceAll(tc.path, "CODE", code), uidViewerA, strings.ReplaceAll(tc.body, "CODE", code))
		require.Equal(t, unknown.Code, plan.Code, tc.path)
		require.Equal(t, unknown.Body.String(), plan.Body.String(), tc.path)
		require.Equal(t, unknown.Header().Get("Cache-Control"), plan.Header().Get("Cache-Control"), tc.path)
	}
}
