// Copyright (c) 2026 Sneat.co
package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
)

type syntheticPromptPort struct {
	st    f.CallInStage
	clock *clock
}

func (p *syntheticPromptPort) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (f.CallInStage, error) {
	return p.st, nil
}
func (p *syntheticPromptPort) Prompt(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, pr f.CallInRoomPrompt) (f.CallInStage, error) {
	pr.ExpiresAt = p.clock.now().Add(30 * time.Second)
	p.st = f.CallInStage{Rev: rev + 1, Prompt: &pr}
	return p.st, nil
}
func (p *syntheticPromptPort) Extend(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, _ f.CallInRoomPrompt) (f.CallInStage, error) {
	pr := *p.st.Prompt
	now := p.clock.now()
	pr.ExpiresAt = pr.ExpiresAt.Add(30 * time.Second)
	pr.ExtendedAt = &now
	p.st = f.CallInStage{Rev: rev + 1, Prompt: &pr}
	return p.st, nil
}
func promptAPIEnv(t *testing.T) (*env, string) {
	e, offer := callInAPIEnv(t)
	res := e.must(http.MethodPost, PathOfferCallIn, uidViewerA, offer)
	qid := jsonField(t, res.Body.Bytes(), "questionID")
	o := options(e.clock, 2)
	o.CallerBroadcastWording = f.CallerBroadcastNoticeID
	o.CallInConsents = syntheticCallInConsent{}
	p := &syntheticPromptPort{clock: e.clock}
	o.CallInPrompts = p
	o.CallInTurns = &syntheticTurns{p: p}
	o.CallInEntitlements = &syntheticEntitlements{roles: map[string][]string{}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e, fmt.Sprintf(`{"code":%q,"questionID":%q,"promptID":"prompt-one","rev":0}`, e.code, qid)
}
func promptScenario(t *testing.T) []recorded {
	e, body := promptAPIEnv(t)
	var out []recorded
	out = append(out, recorded{"prompt_call_in", e.must(http.MethodPost, PathPromptCallIn, uidHost, body)})
	out = append(out, recorded{"my_call_in_prompt", e.must(http.MethodGet, PathMyCallInPrompt+"?code="+e.code, uidViewerA, "")})
	out = append(out, recorded{"extend_call_in_prompt", e.must(http.MethodPost, PathExtendCallInPrompt, uidViewerA, strings.Replace(body, `"rev":0`, `"rev":1`, 1))})
	out = append(out, recorded{"call_in_prompt", e.must(http.MethodGet, e.path(PathHostCallInPrompt), uidHost, "")})
	return out
}
func TestCallInPromptHTTP(t *testing.T) {
	for _, r := range promptScenario(t) {
		for _, s := range []string{uidViewerA, uidHost, `"userID"`, `"extendedAt"`, `"consents"`} {
			if strings.Contains(r.w.Body.String(), s) {
				t.Fatal("private port fact leaked", r.name, s)
			}
		}
	}
	e, body := promptAPIEnv(t)
	for _, tc := range []struct {
		method, path, user, body string
		status                   int
	}{
		{http.MethodPost, PathPromptCallIn, "", body, 401},
		{http.MethodPost, PathPromptCallIn, uidModerator, body, 403},
		{http.MethodPost, PathPromptCallIn, uidViewerA, body, 403},
		{http.MethodPost, PathPromptCallIn, uidHost, strings.Replace(body, `,"rev":0`, "", 1), 400},
		{http.MethodPost, PathPromptCallIn, uidHost, strings.TrimSuffix(body, "}") + `,"expiresAt":"2099-01-01T00:00:00Z"}`, 400},
		{http.MethodPost, PathExtendCallInPrompt, uidViewerB, body, 404},
		{http.MethodGet, PathMyCallInPrompt, uidViewerA, "", 400},
		{http.MethodGet, PathMyCallInPrompt + "?code=" + e.code + "&code=" + e.code, uidViewerA, "", 400},
		{http.MethodGet, e.path(PathHostCallInPrompt) + "?x=1", uidHost, "", 400},
		{http.MethodGet, e.path(PathHostCallInPrompt), uidViewerA, "", 403},
	} {
		w := e.do(tc.method, tc.path, tc.user, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
