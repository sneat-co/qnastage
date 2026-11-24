package api4qnastage

import (
	"net/http"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Public page routes (A10, A11, AP-6d; studio packet qnastage#128).
const (
	PathChannel           = "channel/{platform}/{handle}"
	PathPublicPage        = "public_page/{code}"
	PathPublicQuestion    = "public_page/{code}/q/{questionID}"
	PathSetShowVisibility = "set_show_visibility"
	// PathSetShowVisibilityByCode is Studio's switch: {code, visibility} → {visibility}.
	PathSetShowVisibilityByCode = "set_show_visibility_by_code"
)

// channelCache keeps a channel answer 30 s at Cloudflare: a QR scan burst
// costs one lookup, and a show going live shows within half a minute.
var channelCache = cachePolicy{browser: "no-store", cdnSeconds: 30}

// channel is GET channel/{platform}/{handle} (public): the channel link's
// dispatch answer (/youtube/@{handle}).
func (a *API) channel(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	answer, err := f.ChannelDispatch(r.Context(), r.PathValue("platform"), r.PathValue("handle"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, channelCache, answer)
}

// publicPage is GET public_page/{code} (public): a show page's head data.
func (a *API) publicPage(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	answer, err := f.PublicPage(r.Context(), r.PathValue("code"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, publicText, answer)
}

// publicQuestion is GET public_page/{code}/q/{questionID} (public): an aired
// question of a public show. The question ID is passed as it came:
// case-sensitive.
func (a *API) publicQuestion(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	answer, err := f.PublicQuestionPage(r.Context(), r.PathValue("code"), r.PathValue("questionID"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, publicText, answer)
}

// SetShowVisibilityBody is POST set_show_visibility's body.
type SetShowVisibilityBody struct {
	SpaceID    string `json:"spaceID"`
	ShowID     string `json:"showID"`
	Visibility string `json:"visibility"`
}

// setShowVisibility is POST set_show_visibility (owner or admin): 200 with
// the show.
func (a *API) setShowVisibility(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b SetShowVisibilityBody) (int, any, error) {
		show, err := f.SetShowVisibility(r.Context(), c, facade4qnastage.SetShowVisibilityRequest{
			ShowRequest: facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID}, Visibility: b.Visibility})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}

// SetShowVisibilityByCodeBody is POST set_show_visibility_by_code's body.
type SetShowVisibilityByCodeBody struct {
	Code       string `json:"code"`
	Visibility string `json:"visibility"`
}

// VisibilityAnswer is the visibility after the step.
type VisibilityAnswer struct {
	Visibility string `json:"visibility"`
}

// setShowVisibilityByCode is POST set_show_visibility_by_code (owner or
// admin), for Studio, which knows the show by its code only.
func (a *API) setShowVisibilityByCode(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b SetShowVisibilityByCodeBody) (VisibilityAnswer, error) {
		v, err := f.SetShowVisibilityByCode(r.Context(), c, b.Code, b.Visibility)
		return VisibilityAnswer{Visibility: v}, err
	})
}
