package api4qnastage

import (
	"net/http"

	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
)

func (a *API) readAskPage(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	page, err := service.ReadAskPage(r.Context(), r.PathValue("handle"), r.URL.Query().Get("after"))
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	writeJSON(w, http.StatusOK, publicNoStore, page)
}

func (a *API) readAskModeration(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (f.AskQuestionsPage, error) {
		query := r.URL.Query()
		return service.ReadAskModeration(r.Context(), a.full(r, c), query.Get("handle"), query.Get("after"), query.Get("state"))
	})
}

func (a *API) submitAskQuestion(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, request f.AskSubmission) (SubmitQuestionAnswer, error) {
		id, err := service.SubmitAskQuestion(r.Context(), a.full(r, c), request)
		return SubmitQuestionAnswer{ID: id}, err
	})
}

func (a *API) updateAskQuestion(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, request f.AskQuestionCommand) (struct{}, error) {
		return struct{}{}, service.UpdateAskQuestion(r.Context(), a.full(r, c), request)
	})
}
