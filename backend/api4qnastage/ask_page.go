package api4qnastage

import (
	"net/http"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SpaceAskPageAnswer is space_ask_page's and claim_ask_page's answer.
type SpaceAskPageAnswer struct {
	AskPage  *dbo4qnastage.AskPage      `json:"askPage"`
	Channels []dbo4qnastage.PageChannel `json:"channels,omitempty"`
}

// SpaceChannelsAnswer is set_space_channels's answer.
type SpaceChannelsAnswer struct {
	Channels []dbo4qnastage.PageChannel `json:"channels"`
}

func (a *API) readSpaceAskPage(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (SpaceAskPageAnswer, error) {
		state, err := service.ReadSpaceAskPage(r.Context(), a.full(r, c), coretypes.SpaceID(r.URL.Query().Get("spaceID")))
		return SpaceAskPageAnswer{AskPage: state.AskPage, Channels: state.Channels}, err
	})
}

func (a *API) claimAskPage(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, request f.ClaimAskPageRequest) (SpaceAskPageAnswer, error) {
		askPage, err := service.ClaimAskPage(r.Context(), a.full(r, c), request.SpaceID, request.Handle)
		return SpaceAskPageAnswer{AskPage: askPage}, err
	})
}

func (a *API) setSpaceChannels(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, request f.SetSpaceChannelsRequest) (SpaceChannelsAnswer, error) {
		channels, err := service.SetSpaceChannels(r.Context(), a.full(r, c), request.SpaceID, request.Channels)
		return SpaceChannelsAnswer{Channels: channels}, err
	})
}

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
