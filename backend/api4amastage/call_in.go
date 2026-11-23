// Copyright (c) 2026 Sneat.co
package api4amastage

import (
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"net/http"
)

const (
	PathOfferCallIn  = "offer_call_in"
	PathMyCallIn     = "my_call_in"
	PathCallInOffers = "host/{code}/call_in_offers"
)

type OfferCallInBody struct {
	Code       string `json:"code"`
	QuestionID string `json:"questionID"`
	RequestID  string `json:"requestID"`
	Wording    string `json:"wording"`
}

func (a *API) offerCallIn(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b OfferCallInBody) (*facade4amastage.CallInStatus, error) {
		return f.OfferCallInByCode(r.Context(), c, facade4amastage.OfferCallInRequest{Code: b.Code, QuestionID: b.QuestionID, RequestID: b.RequestID, Wording: b.Wording})
	})
}
func (a *API) myCallIn(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4amastage.Caller) (*facade4amastage.MyCallInAnswer, error) {
		values := r.URL.Query()
		if len(values) != 1 || len(values["code"]) != 1 {
			return nil, errBadBody
		}
		return f.MyCallInByCode(r.Context(), c, values.Get("code"))
	})
}
func (a *API) callInOffers(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4amastage.Caller) (*facade4amastage.CallInOffersAnswer, error) {
		values := r.URL.Query()
		if len(values) > 1 || (len(values) == 1 && len(values["after"]) != 1) {
			return nil, errBadBody
		}
		return f.CallInOffersByCode(r.Context(), c, r.PathValue("code"), values.Get("after"))
	})
}
