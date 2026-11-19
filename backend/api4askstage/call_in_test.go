// Copyright (c) 2026 Sneat.co
package api4askstage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
)

type syntheticCallInConsent struct{}

func (syntheticCallInConsent) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (f.CallInConsentState, error) {
	return f.CallInConsentState{Yes: true, Wording: f.CallerBroadcastNoticeID}, nil
}
func (syntheticCallInConsent) PrepareYes(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string, string) (f.CallInConsentState, func(context.Context, dal.ReadwriteTransaction) error, error) {
	return f.CallInConsentState{}, func(context.Context, dal.ReadwriteTransaction) error { return nil }, nil
}
func callInAPIEnv(t *testing.T) (*env, string) {
	e := newEnv(t)
	q := e.submit(uidViewerA, "offer-question", "Can I call in?")
	e.command(PathApproveQuestion, uidHost, q)
	err := e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4askstage.NewShowKey(testShow), []update.Update{update.ByFieldPath([]string{"level"}, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}), update.ByFieldPath([]string{"state"}, dbo4askstage.ShowStateLive)})
	})
	if err != nil {
		t.Fatal(err)
	}
	o := options(e.clock, 2)
	o.CallerBroadcastWording = f.CallerBroadcastNoticeID
	o.CallInConsents = syntheticCallInConsent{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e, fmt.Sprintf(`{"code":%q,"questionID":%q,"requestID":"offer-one","wording":%q}`, e.code, q, f.CallerBroadcastNoticeID)
}
func callInScenario(t *testing.T) []recorded {
	e, body := callInAPIEnv(t)
	return []recorded{{"offer_call_in", e.must(http.MethodPost, PathOfferCallIn, uidViewerA, body)}, {"my_call_in", e.must(http.MethodGet, PathMyCallIn+"?code="+e.code, uidViewerA, "")}, {"call_in_offers", e.must(http.MethodGet, e.path(PathCallInOffers), uidHost, "")}}
}
func TestCallInHTTPValidationAndPrivacy(t *testing.T) {
	e, body := callInAPIEnv(t)
	for _, tc := range []struct {
		method, path, user, body string
		status                   int
	}{
		{http.MethodPost, PathOfferCallIn, "", body, 401},
		{http.MethodPost, PathOfferCallIn, uidViewerB, body, 404},
		{http.MethodPost, PathOfferCallIn, uidViewerA, strings.TrimSuffix(body, "}") + `,"userID":"other"}`, 400},
		{http.MethodGet, PathMyCallIn, "", "", 401},
		{http.MethodGet, PathMyCallIn, uidViewerA, "", 400},
		{http.MethodGet, PathMyCallIn + "?code=" + e.code + "&code=" + e.code, uidViewerA, "", 400},
		{http.MethodGet, e.path(PathCallInOffers) + "?after=a&after=b", uidHost, "", 400},
		{http.MethodGet, e.path(PathCallInOffers) + "?other=a", uidHost, "", 400},
		{http.MethodGet, e.path(PathCallInOffers), uidViewerA, "", 403},
	} {
		w := e.do(tc.method, tc.path, tc.user, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
	for _, r := range callInScenario(t) {
		if strings.Contains(r.w.Body.String(), uidViewerA) || strings.Contains(r.w.Body.String(), "consents") {
			t.Fatal("private identity/consent leaked", r.name)
		}
	}
}
