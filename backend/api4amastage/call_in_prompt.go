// Copyright (c) 2026 Sneat.co
package api4amastage

import (
	"context"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"net/http"
)

const (
	PathPromptCallIn       = "prompt_call_in"
	PathExtendCallInPrompt = "extend_call_in_prompt"
	PathMyCallInPrompt     = "my_call_in_prompt"
	PathHostCallInPrompt   = "host/{code}/call_in_prompt"
)

type CallInPromptBody struct {
	Code       string `json:"code"`
	QuestionID string `json:"questionID"`
	PromptID   string `json:"promptID"`
	Rev        *int   `json:"rev"`
}

func (a *API) promptCallIn(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	callInPromptPost(w, r, fac.PromptCallInByCode)
}
func (a *API) extendCallInPrompt(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	callInPromptPost(w, r, fac.ExtendCallInPromptByCode)
}

func callInPromptPost(w http.ResponseWriter, r *http.Request, fn func(context.Context, f.Caller, f.CallInPromptRequest) (*f.CallInPromptAnswer, error)) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b CallInPromptBody) (*f.CallInPromptAnswer, error) {
		if b.Rev == nil {
			return nil, errBadBody
		}
		return fn(r.Context(), c, f.CallInPromptRequest{Code: b.Code, QuestionID: b.QuestionID, PromptID: b.PromptID, Rev: *b.Rev})
	})
}
func (a *API) myCallInPrompt(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.CallInPromptAnswer, error) {
		q := r.URL.Query()
		if len(q) != 1 || len(q["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.MyCallInPromptByCode(r.Context(), c, q.Get("code"))
	})
}
func (a *API) hostCallInPrompt(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.CallInPromptAnswer, error) {
		if len(r.URL.Query()) != 0 {
			return nil, errBadBody
		}
		return fac.HostCallInPromptByCode(r.Context(), c, r.PathValue("code"))
	})
}
