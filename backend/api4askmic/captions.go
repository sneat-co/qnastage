// Copyright 2026 Sneat.app

package api4askmic

import (
	"context"
	"net/http"

	"github.com/sneat-co/askmic/backend/facade4askmic"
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
	Caption *facade4askmic.Caption `json:"caption"`
}

// ShowCaptionAnswer is show_caption's: the caption with mine, onAir and
// onStream (facade4askmic.CaptionRow).
type ShowCaptionAnswer struct {
	Caption *facade4askmic.CaptionRow `json:"caption"`
}

// CaptionsAnswer is show_captions' list: each caption with mine, onAir and
// host (facade4askmic.CaptionRow).
type CaptionsAnswer struct {
	Captions []facade4askmic.CaptionRow `json:"captions"`
}

// The caption refusals. None wraps another facade error.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4askmic.ErrCaptionNotFound, apiError{http.StatusNotFound, "caption_not_found", "This person has no caption on this show yet.", 0, ""}},
		{facade4askmic.ErrCaptionsUnavailable, apiError{http.StatusServiceUnavailable, "unavailable", "The service is not available; try again later.", 0, ""}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}

func (a *API) captionRoutes(get, post func(string, func(http.ResponseWriter, *http.Request, *facade4askmic.Facade))) {
	get(PathShowCaption, func(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4askmic.Caller) (ShowCaptionAnswer, error) {
			q := r.URL.Query()
			caption, err := f.ShowCaption(r.Context(), c, facade4askmic.CaptionRequest{Code: q.Get("code"), UserID: q.Get("userID")})
			return ShowCaptionAnswer{Caption: caption}, err
		})
	})
	get(PathShowCaptions, func(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4askmic.Caller) (CaptionsAnswer, error) {
			list, err := f.ShowCaptionsByCode(r.Context(), c, r.URL.Query().Get("code"))
			return CaptionsAnswer{Captions: list}, err
		})
	})
	type captionStep = func(*facade4askmic.Facade, context.Context, facade4askmic.Caller, facade4askmic.CaptionRequest) (*facade4askmic.Caption, error)
	for path, step := range map[string]captionStep{
		PathSetCaption:           (*facade4askmic.Facade).SetShowCaption,
		PathAcceptCaption:        (*facade4askmic.Facade).AcceptShowCaption,
		PathRejectCaption:        (*facade4askmic.Facade).RejectShowCaption,
		PathRequestCaptionRejoin: (*facade4askmic.Facade).RequestCaptionRejoin,
	} {
		post(path, func(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
			signedInPost(w, r, func(r *http.Request, c facade4askmic.Caller, b CaptionBody) (CaptionAnswer, error) {
				if b.Rev == nil {
					return CaptionAnswer{}, errBadBody
				}
				caption, err := step(f, r.Context(), c, facade4askmic.CaptionRequest{Code: b.Code, UserID: b.UserID, Line: b.Line, Rev: *b.Rev})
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

func (a *API) streamBannerRoute(post func(string, func(http.ResponseWriter, *http.Request, *facade4askmic.Facade))) {
	post(PathSetStreamBanner, func(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4askmic.Caller, b StreamBannerBody) (struct{}, error) {
			err := f.SetStreamBannerByCode(r.Context(), c, facade4askmic.StreamBannerRequest{Code: b.Code, UserID: b.UserID, Visible: b.Visible})
			if err != nil && classify(err) == unavailable {
				err = facade4askmic.ErrRoomUnavailable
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

func (a *API) onStream(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
	answer, err := f.OnStreamByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, liveCache(OnStreamSeconds), answer)
}
