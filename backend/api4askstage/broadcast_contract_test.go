// Copyright (c) 2026 Sneat Co.
package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	saved := f.BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC), Wording: "synthetic-v1"}
	return f.BroadcastWithdrawalWrite{Saved: saved, Apply: func(context.Context) error { c.saved = saved; return nil }}, nil
}

func broadcastJourney(t *testing.T) []recorded {
	e, _ := hostBroadcastEnv(t)
	status := e.must(http.MethodGet, PathHostBroadcastStatus+"?code="+e.code, uidHost, "")
	var gate f.HostBroadcastStatus
	require.NoError(t, json.Unmarshal(status.Body.Bytes(), &gate))
	entry := e.must(http.MethodPost, PathHostBroadcastEnter, uidHost, fmt.Sprintf(`{"code":%q,"wording":%q,"token":%q,"affirmative":true}`, e.code, gate.Wording, gate.Token))
	o := options(e.clock, 2)
	o.BroadcastConsentWithdrawal = &contractConsent{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	withdraw := e.must(http.MethodPost, PathWithdrawBroadcastConsent, uidViewerA, fmt.Sprintf(`{"code":%q}`, e.code))
	read := e.must(http.MethodGet, PathMyBroadcastConsent+"?code="+e.code, uidViewerA, "")
	return []recorded{{PathHostBroadcastStatus, status}, {PathHostBroadcastEnter, entry}, {PathWithdrawBroadcastConsent, withdraw}, {PathMyBroadcastConsent, read}}
}
