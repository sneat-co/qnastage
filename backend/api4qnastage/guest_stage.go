// Copyright 2026 Sneat.co
package api4qnastage

import (
	"net/http"
	"net/url"

	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
)

// PathSetGuestStage puts an accepted guest on or off the live show's stage
// (M2). Host only; stale (rev) and full (6 on air) answer 409, a contact that
// is not the show's guest 404.
const PathSetGuestStage = "set_guest_stage"

// PathMyGuestStage answers the calling guest whether they are on the show's
// stage now (backstage#805 N7): the guest page polls it. Guest only (403).
const PathMyGuestStage = "my_guest_stage"

// SetGuestStageBody is set_guest_stage's body; rev is show_guests' stageRev
// (or the previous answer's rev) and is required.
type SetGuestStageBody struct {
	Code      string `json:"code"`
	ContactID string `json:"contactID"`
	OnStage   bool   `json:"onStage"`
	Rev       *int   `json:"rev"`
}

func (a *API) setGuestStage(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b SetGuestStageBody) (*f.GuestStageAnswer, error) {
		if b.Rev == nil {
			return nil, errBadBody
		}
		return fac.SetGuestStageByCode(r.Context(), c, f.GuestStageRequest{Code: b.Code, ContactID: b.ContactID, OnStage: b.OnStage, Rev: *b.Rev})
	})
}

func (a *API) myGuestStage(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.MyGuestStageAnswer, error) {
		values, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(values) != 1 || len(values["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.MyGuestStageByCode(r.Context(), c, values.Get("code"))
	})
}
