// Copyright (c) 2026 Sneat Co.
package api4qnastage

import (
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"net/http"
	"net/url"
)

const PathWithdrawBroadcastConsent = "withdraw_broadcast_consent"

type WithdrawBroadcastConsentBody struct {
	Code string `json:"code"`
}

func (a *API) withdrawBroadcastConsent(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b WithdrawBroadcastConsentBody) (*f.BroadcastWithdrawalAnswer, error) {
		return fac.WithdrawBroadcastConsentByCode(r.Context(), c, b.Code)
	})
}

const PathMyBroadcastConsent = "my_broadcast_consent"

func (a *API) myBroadcastConsent(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.MyBroadcastConsentAnswer, error) {
		values, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(values) != 1 || len(values["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.MyBroadcastConsentByCode(r.Context(), c, values.Get("code"))
	})
}
