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

func (a *API) readAskShow(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	answer, err := service.PublicAskShow(r.Context(), r.PathValue("handle"), r.PathValue("slug"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	policy := publicText
	if answer.Target == f.AskShowTargetLive || answer.Target == f.AskShowTargetNext {
		policy = channelCache
	}
	writeJSON(w, http.StatusOK, policy, answer)
}

func (a *API) readAskQuestion(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	answer, err := service.PublicAskQuestionPage(r.Context(), r.PathValue("handle"), r.PathValue("slug"), r.PathValue("questionID"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, publicText, answer)
}

func (a *API) readStudioAskPage(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (f.StudioAskPageState, error) {
		return service.ReadStudioAskPage(r.Context(), a.full(r, c), r.URL.Query().Get("handle"))
	})
}

func (a *API) studioShowBySlug(w http.ResponseWriter, r *http.Request, service *f.Facade) {
	planGet(w, r, func(r *http.Request, c f.Caller) (ShowAnswer, error) {
		show, err := service.StudioShowBySlug(r.Context(), c, r.URL.Query().Get("handle"), r.URL.Query().Get("slug"))
		return ShowAnswer{Show: show}, err
	})
}
