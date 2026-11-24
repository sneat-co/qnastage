package api4amastage

// The video question routes (backstage docs/amastage/VIDEO_QUESTIONS_SHEET.md,
// Appendix VT; routes approved 2026-11-16): the viewer's video_choose,
// video_discard, video_check and video_send, the staff's
// reject_all_from_person, and the clip gate's two reads. Every write goes
// through these routes; the phone writes only the two files its write links
// name.

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/sneatauth"
)

// Video route paths, after RoutePrefix.
const (
	PathVideoChoose         = "video_choose"
	PathVideoDiscard        = "video_discard"
	PathVideoCheck          = "video_check"
	PathVideoSend           = "video_send"
	PathRejectAllFromPerson = "reject_all_from_person"
	// PathPublicClip is the public gate: c/{code}/{questionID}/{pub}.mp4 or
	// .jpg, answered only while the question holds that public name (G1).
	PathPublicClip = "c/{code}/{questionID}/{name}"
	// PathPrivateClip is the private gate: clip/{code}/{questionID or
	// draft}.mp4 or .jpg, for the author and the show's moderators (G5).
	PathPrivateClip = "clip/{code}/{name}"
)

// PublicClipCDNSeconds is how long Cloudflare may keep a public clip: the
// gate's 60 s bound (G2).
const PublicClipCDNSeconds = 60

// FullSignIn tells a full account's verified token from an anonymous or
// guest one. The host sets it (amastageext.WithFullSignIn); unset, no
// caller may record a video question (fail closed).
type FullSignIn func(token *sneatauth.Token) bool

func (a *API) videoRoutes(mux *http.ServeMux, post func(string, func(http.ResponseWriter, *http.Request, *facade4amastage.Facade))) {
	post(PathVideoChoose, a.videoChoose)
	post(PathVideoDiscard, a.videoDiscard)
	post(PathVideoCheck, a.videoCheck)
	post(PathVideoSend, a.videoSend)
	post(PathRejectAllFromPerson, a.rejectAllFromPerson)
	mux.HandleFunc(RoutePrefix+PathPublicClip, a.route(http.MethodGet, a.publicClip, publicNoStore, true))
	mux.HandleFunc(RoutePrefix+PathPrivateClip, a.route(http.MethodGet, a.privateClip, perUser, false))
}

// full marks the caller's sign-in as full when the host's check says so.
func (a *API) full(r *http.Request, c facade4amastage.Caller) facade4amastage.Caller {
	if a.options.FullSignIn != nil {
		// caller has already verified the token and bound c.UserID. Give the
		// classifier a snapshot so it cannot change the request's principal.
		token := *sneatauth.AuthTokenFromContext(r.Context())
		c.FullSignIn = a.options.FullSignIn(&token)
	}
	return c
}

// VideoBody is the viewer's video routes' body.
type VideoBody struct {
	UploadID    string `json:"uploadID,omitempty"`
	CheckID     string `json:"checkID,omitempty"`
	Code        string `json:"code"`
	RequestID   string `json:"requestID,omitempty"`
	Text        string `json:"text,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
}

func (b VideoBody) request() facade4amastage.VideoByCodeRequest {
	return facade4amastage.VideoByCodeRequest{Code: b.Code, UploadID: b.UploadID, CheckID: b.CheckID, RequestID: b.RequestID, Text: b.Text, DisplayName: b.DisplayName}
}

func (a *API) videoChoose(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b VideoBody) (*facade4amastage.ChooseResult, error) {
		return f.VideoChooseByCode(r.Context(), a.full(r, c), b.request())
	})
}

// DoneAnswer is a step's answer when it has nothing else to say.
type DoneAnswer struct {
	Done bool `json:"done"`
}

func (a *API) videoDiscard(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b VideoBody) (DoneAnswer, error) {
		return DoneAnswer{Done: true}, f.VideoDiscardByCode(r.Context(), c, b.request())
	})
}

func (a *API) videoCheck(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b VideoBody) (*facade4amastage.CheckResult, error) {
		return f.VideoCheckByCode(r.Context(), c, b.request())
	})
}

func (a *API) videoSend(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b VideoBody) (SubmitQuestionAnswer, error) {
		q, err := f.VideoSendByCode(r.Context(), c, b.request())
		if err != nil {
			return SubmitQuestionAnswer{}, err
		}
		return SubmitQuestionAnswer{ID: q.ID}, nil
	})
}

// RejectedAnswer is reject_all_from_person's answer: how many it rejected.
type RejectedAnswer struct {
	Rejected int `json:"rejected"`
}

func (a *API) rejectAllFromPerson(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4amastage.Caller, b QuestionCommandBody) (RejectedAnswer, error) {
		if err := checkRequestID(b.RequestID); err != nil {
			return RejectedAnswer{}, err
		}
		n, err := f.RejectAllFromPersonByCode(r.Context(), c, facade4amastage.QuestionByCodeRequest{Code: b.Code, QuestionID: b.QuestionID})
		return RejectedAnswer{Rejected: n}, err
	})
}

// splitName splits "{id}.mp4" or "{id}.jpg".
func splitName(name string) (string, string, error) {
	id, ext, ok := strings.Cut(name, ".")
	if !ok || id == "" || (ext != facade4amastage.ClipFileVideo && ext != facade4amastage.ClipFileStill) {
		return "", "", errNoRoute
	}
	return id, ext, nil
}

// serveClip answers the file with byte ranges (iOS needs them; G4), its tag
// as the ETag, and the given caching.
func serveClip(w http.ResponseWriter, r *http.Request, file *facade4amastage.ClipFile, cache cachePolicy) {
	h := w.Header()
	h.Set("Content-Type", file.ContentType)
	h.Set("Cache-Control", cache.browser)
	if cache.cdnSeconds > 0 {
		h.Set("CDN-Cache-Control", "public, max-age="+strconv.Itoa(cache.cdnSeconds))
	}
	h.Set("ETag", file.Tag)
	h.Set("Access-Control-Expose-Headers", "ETag")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.Bytes))
}

// publicClip is GET c/{code}/{questionID}/{pub}.{mp4|jpg} (public, G1).
// Browsers keep nothing; Cloudflare keeps a whole file at most 60 s (G2).
func (a *API) publicClip(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	pub, ext, err := splitName(r.PathValue("name"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	file, err := f.PublicClipByCode(r.Context(), r.PathValue("code"), r.PathValue("questionID"), pub, ext)
	if err != nil {
		writeError(w, r, err, publicNoStore)
		return
	}
	serveClip(w, r, file, cachePolicy{browser: "no-store", cdnSeconds: PublicClipCDNSeconds})
}

// privateClip is GET clip/{code}/{questionID or draft}.{mp4|jpg} (signed
// in, G5): never cached (private, no-store).
func (a *API) privateClip(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	target, ext, err := splitName(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	file, err := f.PrivateClipByCode(r.Context(), c, r.PathValue("code"), target, ext)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	serveClip(w, r, file, perUser)
}
