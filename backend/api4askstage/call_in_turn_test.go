// Copyright (c) 2026 Sneat.co
package api4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"net/http"
	"strings"
	"testing"
	"time"
)

// HTTP-only synthetic ports; actual transaction composition is tested in host.
type syntheticTurns struct {
	p     *syntheticPromptPort
	onAir []string
	turn  *f.CallInRoomTurn
}

func (p *syntheticTurns) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (f.CallInTurnStage, error) {
	return f.CallInTurnStage{CallInStage: p.p.st, OnAir: p.onAir, Turn: p.turn}, nil
}
func (p *syntheticTurns) Prepare(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, next f.CallInTurnStage) (f.CallInStageWrite, error) {
	next.Rev = rev + 1
	if next.Prompt != nil && (p.p.st.Prompt == nil || p.p.st.Prompt.PromptID != next.Prompt.PromptID) {
		v := *next.Prompt
		v.ExpiresAt = p.p.clock.now().Add(30 * time.Second)
		next.Prompt = &v
	}
	return f.CallInStageWrite{Stage: next, Apply: func(context.Context) error {
		p.p.st = next.CallInStage
		p.onAir = next.OnAir
		p.turn = next.Turn
		return nil
	}}, nil
}

type syntheticRoleWrite func(context.Context) error

func (p syntheticRoleWrite) Apply(ctx context.Context) error { return p(ctx) }

type syntheticEntitlements struct{ roles map[string][]string }

func (p *syntheticEntitlements) Read(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, uid string) (f.CallInAccess, error) {
	return f.CallInAccess{ContactID: "synthetic-contact", Roles: p.roles[uid], CanHost: uid == uidHost}, nil
}
func (p *syntheticEntitlements) PrepareCaller(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, _, uid string) (f.CallInRoleWrite, error) {
	return syntheticRoleWrite(func(context.Context) error { p.roles[uid] = []string{"caller"}; return nil }), nil
}
func (p *syntheticEntitlements) PrepareAccept(ctx context.Context, tx dal.ReadwriteTransaction, s dal4askstage.ShowRef, uid string, proof f.CallInProof) (f.CallInRoleWrite, error) {
	if err := proof(ctx, tx, s, uid); err != nil {
		return nil, err
	}
	return syntheticRoleWrite(func(context.Context) error { p.roles[uid] = []string{"speaker"}; return nil }), nil
}
func (p *syntheticEntitlements) PrepareEnd(ctx context.Context, tx dal.ReadwriteTransaction, s dal4askstage.ShowRef, uid string, proof f.CallInProof) (f.CallInEndRoles, error) {
	if err := proof(ctx, tx, s, uid); err != nil {
		return f.CallInEndRoles{}, err
	}
	return f.CallInEndRoles{Write: syntheticRoleWrite(func(context.Context) error { p.roles[uid] = nil; return nil })}, nil
}
func turnScenario(t *testing.T) []recorded {
	e, body := promptAPIEnv(t)
	e.must(http.MethodPost, PathPromptCallIn, uidHost, body)
	body = strings.Replace(body, `"rev":0`, `"rev":1`, 1)
	out := []recorded{{"accept_call_in", e.must(http.MethodPost, PathAcceptCallIn, uidViewerA, body)}, {"my_call_in_turn", e.must(http.MethodGet, PathMyCallInTurn+"?code="+e.code, uidViewerA, "")}, {"call_in_turn", e.must(http.MethodGet, e.path(PathHostCallInTurn), uidHost, "")}}
	body = strings.Replace(body, `"rev":1`, `"rev":2`, 1)
	out = append(out, recorded{"leave_call_in", e.must(http.MethodPost, PathLeaveCallIn, uidViewerA, body)})
	e, body = promptAPIEnv(t)
	e.must(http.MethodPost, PathPromptCallIn, uidHost, body)
	body = strings.Replace(body, `"rev":0`, `"rev":1`, 1)
	e.must(http.MethodPost, PathAcceptCallIn, uidViewerA, body)
	body = strings.Replace(body, `"rev":1`, `"rev":2`, 1)
	out = append(out, recorded{"stop_call_in", e.must(http.MethodPost, PathStopCallIn, uidHost, body)})
	return out
}
func TestCallInTurnHTTP(t *testing.T) {
	for _, r := range turnScenario(t) {
		if !strings.Contains(r.w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(r.name, r.w.Header())
		}
		for _, s := range []string{uidViewerA, uidHost, `"userID"`, `"roles"`, `"contactID"`, `"consents"`} {
			if strings.Contains(r.w.Body.String(), s) {
				t.Fatal("leaked internal fact", r.name, s)
			}
		}
	}
	e, body := promptAPIEnv(t)
	for _, path := range []string{PathAcceptCallIn, PathLeaveCallIn, PathStopCallIn} {
		for _, tc := range []struct {
			uid, body string
			status    int
		}{{"", body, 401}, {uidViewerA, strings.Replace(body, `,"rev":0`, "", 1), 400}, {uidViewerA, strings.TrimSuffix(body, "}") + `,"userID":"other"}`, 400}, {uidViewerA, strings.TrimSuffix(body, "}") + `,"rev":0}`, 400}} {
			w := e.do(http.MethodPost, path, tc.uid, tc.body)
			if w.Code != tc.status {
				t.Fatal(path, w.Code, w.Body.String())
			}
		}
	}
	for _, path := range []string{PathMyCallInTurn, PathMyCallInTurn + "?code=" + e.code + "&code=" + e.code, e.path(PathHostCallInTurn) + "?extra=1"} {
		w := e.do(http.MethodGet, path, uidHost, "")
		if w.Code != 400 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
}
