// Copyright (c) 2026 Sneat.co
package api4amastage

import (
	"context"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"net/http"
)

const (
	PathAcceptCallIn   = "accept_call_in"
	PathStopCallIn     = "stop_call_in"
	PathLeaveCallIn    = "leave_call_in"
	PathMyCallInTurn   = "my_call_in_turn"
	PathHostCallInTurn = "host/{code}/call_in_turn"
)

func (a *API) acceptCallIn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	callInTurnPost(w, r, fac.AcceptCallInByCode)
}
func (a *API) stopCallIn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	callInTurnPost(w, r, fac.HostStopCallInByCode)
}
func (a *API) leaveCallIn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	callInTurnPost(w, r, fac.LeaveCallInByCode)
}
func callInTurnPost(w http.ResponseWriter, r *http.Request, fn func(context.Context, f.Caller, f.CallInPromptRequest) (*f.CallInTurnAnswer, error)) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b CallInPromptBody) (*f.CallInTurnAnswer, error) {
		if b.Rev == nil {
			return nil, errBadBody
		}
		return fn(r.Context(), c, f.CallInPromptRequest{Code: b.Code, QuestionID: b.QuestionID, PromptID: b.PromptID, Rev: *b.Rev})
	})
}
func (a *API) myCallInTurn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.CallInTurnAnswer, error) {
		q := r.URL.Query()
		if len(q) != 1 || len(q["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.MyCallInTurnByCode(r.Context(), c, q.Get("code"))
	})
}
func (a *API) hostCallInTurn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.CallInTurnAnswer, error) {
		if len(r.URL.Query()) != 0 {
			return nil, errBadBody
		}
		return fac.HostCallInTurnByCode(r.Context(), c, r.PathValue("code"))
	})
}
