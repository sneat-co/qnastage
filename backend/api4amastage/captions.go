// Copyright 2026 Sneat.app

package api4amastage

import (
	"context"
	"net/http"

	"github.com/sneat-co/amastage/backend/facade4amastage"
)

// Tile caption routes (studio-show-design A8, R4b–R4f). A person reads and
// changes their own caption; the show's host, co-host or moderator reads the
// list and proposes or accepts anyone's (a moderator not a host's); only the
// person rejects, and only a host or co-host asks for a rejoin. Every change
// names the rev it was made from (a stale one answers 409 stale), so a retry
// is harmless; an action the caption's state does not allow answers 409
// invalid_state.
const (
	PathShowCaption   = "show_caption"
	PathShowCaptions  = "show_captions"
	PathSetCaption    = "set_caption"
	PathAcceptCaption = "accept_caption"
	PathRejectCaption = "reject_caption"
	// PathRequestCaptionRejoin is the host's "Apply now" for a person.
	PathRequestCaptionRejoin = "request_caption_rejoin"
)

// CaptionBody is the body of set_caption, accept_caption and reject_caption.
// An empty userID is the caller's own caption; line is set_caption's only.
type CaptionBody struct {
	Code   string `json:"code"`
	UserID string `json:"userID,omitempty"`
	Line   string `json:"line,omitempty"`
	Rev    *int   `json:"rev"`
}

// CaptionAnswer is one caption.
type CaptionAnswer struct {
	Caption *facade4amastage.Caption `json:"caption"`
}

// ShowCaptionAnswer is show_caption's: the caption with mine, onAir and
// onStream (facade4amastage.CaptionRow).
type ShowCaptionAnswer struct {
	Caption *facade4amastage.CaptionRow `json:"caption"`
}

// CaptionsAnswer is show_captions' list: each caption with mine, onAir and
// host (facade4amastage.CaptionRow).
type CaptionsAnswer struct {
	Captions []facade4amastage.CaptionRow `json:"captions"`
}

// The caption refusals. None wraps another facade error.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4amastage.ErrCaptionNotFound, apiError{http.StatusNotFound, "caption_not_found", "This person has no caption on this show yet.", 0, ""}},
		{facade4amastage.ErrCaptionsUnavailable, apiError{http.StatusServiceUnavailable, "unavailable", "The service is not available; try again later.", 0, ""}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}

func (a *API) captionRoutes(get, post func(string, func(http.ResponseWriter, *http.Request, *facade4amastage.Facade))) {
	get(PathShowCaption, func(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4amastage.Caller) (ShowCaptionAnswer, error) {
			q := r.URL.Query()
			caption, err := f.ShowCaption(r.Context(), c, facade4amastage.CaptionRequest{Code: q.Get("code"), UserID: q.Get("userID")})
			return ShowCaptionAnswer{Caption: caption}, err
		})
	})
	get(PathShowCaptions, func(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4amastage.Caller) (CaptionsAnswer, error) {
			list, err := f.ShowCaptionsByCode(r.Context(), c, r.URL.Query().Get("code"))
			return CaptionsAnswer{Captions: list}, err
		})
	})
	type captionStep = func(*facade4amastage.Facade, context.Context, facade4amastage.Caller, facade4amastage.CaptionRequest) (*facade4amastage.Caption, error)
	for path, step := range map[string]captionStep{
		PathSetCaption:           (*facade4amastage.Facade).SetShowCaption,
		PathAcceptCaption:        (*facade4amastage.Facade).AcceptShowCaption,
		PathRejectCaption:        (*facade4amastage.Facade).RejectShowCaption,
		PathRequestCaptionRejoin: (*facade4amastage.Facade).RequestCaptionRejoin,
	} {
		post(path, func(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
			signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b CaptionBody) (CaptionAnswer, error) {
				if b.Rev == nil {
					return CaptionAnswer{}, errBadBody
				}
				caption, err := step(f, r.Context(), c, facade4amastage.CaptionRequest{Code: b.Code, UserID: b.UserID, Line: b.Line, Rev: *b.Rev})
				return CaptionAnswer{Caption: caption}, err
			})
		})
	}
}

// PathSetStreamBanner is POST set_stream_banner: the Studio's featured-speaker
// lower third (A16): the featured person's agreed caption shown on the live
// stream, or hidden.
const PathSetStreamBanner = "set_stream_banner"

// StreamBannerBody is set_stream_banner's body: visible with the userID to
// feature, or visible false (no userID) to hide it.
type StreamBannerBody struct {
	Code    string `json:"code"`
	UserID  string `json:"userID,omitempty"`
	Visible bool   `json:"visible"`
}

func (a *API) streamBannerRoute(post func(string, func(http.ResponseWriter, *http.Request, *facade4amastage.Facade))) {
	post(PathSetStreamBanner, func(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b StreamBannerBody) (struct{}, error) {
			err := f.SetStreamBannerByCode(r.Context(), c, facade4amastage.StreamBannerRequest{Code: b.Code, UserID: b.UserID, Visible: b.Visible})
			if err != nil && classify(err) == unavailable {
				err = facade4amastage.ErrRoomUnavailable
			}
			return struct{}{}, err
		})
	})
}

// PathOnStream is the public GET board/{code}/on_stream: the agreed captions
// of the people on the live stream's picture (A8, the show page). Cloudflare
// keeps it OnStreamSeconds, so viewers' reads cost the origin one a show.
const PathOnStream = "board/{code}/on_stream"

// OnStreamSeconds is how long the CDN keeps on_stream.
const OnStreamSeconds = 15

func (a *API) onStream(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	answer, err := f.OnStreamByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, liveCache(OnStreamSeconds), answer)
}
