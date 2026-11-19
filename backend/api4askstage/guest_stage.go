// Copyright 2026 Sneat.co
package api4askstage

import (
	"net/http"

	f "github.com/sneat-co/askstage/backend/facade4askstage"
)

// PathSetGuestStage puts an accepted guest on or off the live show's stage
// (M2). Host only; stale (rev) and full (6 on air) answer 409, a contact that
// is not the show's guest 404.
const PathSetGuestStage = "set_guest_stage"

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
