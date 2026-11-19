// Copyright 2026 Sneat.app

package api4askstage

import (
	"context"
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// Tile caption routes (studio-show-design A8, R4b–R4e). A person reads and
// changes their own caption; the show's host, co-host or moderator reads the
// list and proposes, accepts or rejects anyone's. Every change names the rev
// it was made from (a stale one answers 409 stale), so a retry is harmless.
const (
	PathShowCaption   = "show_caption"
	PathShowCaptions  = "show_captions"
	PathSetCaption    = "set_caption"
	PathAcceptCaption = "accept_caption"
	PathRejectCaption = "reject_caption"
	// PathRequestCaptionRejoin is the staff's "Apply now" for a person.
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
	Caption *facade4askstage.Caption `json:"caption"`
}

// CaptionsAnswer is show_captions' list.
type CaptionsAnswer struct {
	Captions []facade4askstage.Caption `json:"captions"`
}

// The caption refusals. None wraps another facade error.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4askstage.ErrCaptionNotFound, apiError{http.StatusNotFound, "caption_not_found", "This person has no caption on this show yet.", 0, ""}},
		{facade4askstage.ErrCaptionsUnavailable, apiError{http.StatusServiceUnavailable, "unavailable", "The service is not available; try again later.", 0, ""}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}

func (a *API) captionRoutes(get, post func(string, func(http.ResponseWriter, *http.Request, *facade4askstage.Facade))) {
	get(PathShowCaption, func(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4askstage.Caller) (CaptionAnswer, error) {
			q := r.URL.Query()
			caption, err := f.ShowCaption(r.Context(), c, facade4askstage.CaptionRequest{Code: q.Get("code"), UserID: q.Get("userID")})
			return CaptionAnswer{Caption: caption}, err
		})
	})
	get(PathShowCaptions, func(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
		signedInGet(w, r, func(r *http.Request, c facade4askstage.Caller) (CaptionsAnswer, error) {
			list, err := f.ShowCaptionsByCode(r.Context(), c, r.URL.Query().Get("code"))
			return CaptionsAnswer{Captions: list}, err
		})
	})
	type captionStep = func(*facade4askstage.Facade, context.Context, facade4askstage.Caller, facade4askstage.CaptionRequest) (*facade4askstage.Caption, error)
	for path, step := range map[string]captionStep{
		PathSetCaption:           (*facade4askstage.Facade).SetShowCaption,
		PathAcceptCaption:        (*facade4askstage.Facade).AcceptShowCaption,
		PathRejectCaption:        (*facade4askstage.Facade).RejectShowCaption,
		PathRequestCaptionRejoin: (*facade4askstage.Facade).RequestCaptionRejoin,
	} {
		post(path, func(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
			signedInPost(w, r, func(r *http.Request, c facade4askstage.Caller, b CaptionBody) (CaptionAnswer, error) {
				if b.Rev == nil {
					return CaptionAnswer{}, errBadBody
				}
				caption, err := step(f, r.Context(), c, facade4askstage.CaptionRequest{Code: b.Code, UserID: b.UserID, Line: b.Line, Rev: *b.Rev})
				return CaptionAnswer{Caption: caption}, err
			})
		})
	}
}

// PathSetStreamBanner is POST set_stream_banner: the Studio's featured-speaker
// lower third (A16), shown or hidden on the live stream.
const PathSetStreamBanner = "set_stream_banner"

// StreamBannerBody is set_stream_banner's body; visible false hides it.
type StreamBannerBody struct {
	Code     string `json:"code"`
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	Visible  bool   `json:"visible"`
}

func (a *API) streamBannerRoute(post func(string, func(http.ResponseWriter, *http.Request, *facade4askstage.Facade))) {
	post(PathSetStreamBanner, func(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4askstage.Caller, b StreamBannerBody) (struct{}, error) {
			err := f.SetStreamBannerByCode(r.Context(), c, facade4askstage.StreamBannerRequest{Code: b.Code,
				StreamBanner: facade4askstage.StreamBanner{Title: b.Title, Subtitle: b.Subtitle, Visible: b.Visible}})
			if err != nil && classify(err) == unavailable {
				err = facade4askstage.ErrRoomUnavailable
			}
			return struct{}{}, err
		})
	})
}
