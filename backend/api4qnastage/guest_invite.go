// Copyright 2026 Sneat.co
package api4qnastage

import (
	"net/http"

	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
)

// Guest invite routes (R7.1a, R7.4a). The guest's link is
// /show/{code}?invite={inviteID}&pin={pin}; the page calls these.
const (
	PathCreateGuestInvite         = "create_guest_invite"
	PathShowGuests                = "show_guests"
	PathRevokeGuestInvite         = "revoke_guest_invite"
	PathGuestInvite               = "guest_invite"
	PathAcceptGuestInvite         = "accept_guest_invite"
	PathDeclineGuestInvite        = "decline_guest_invite"
	PathGiveGuestBroadcastConsent = "give_guest_broadcast_consent"
)

type CreateGuestInviteBody struct {
	Code      string `json:"code"`
	RequestID string `json:"requestID"`
}

type GuestInviteBody struct {
	Code     string `json:"code"`
	InviteID string `json:"inviteID"`
	Pin      string `json:"pin"`
}

type GuestBroadcastConsentBody struct {
	Code    string `json:"code"`
	Wording string `json:"wording"`
}

type revokedGuestInvite struct {
	InviteID string `json:"inviteID"`
	Status   string `json:"status"`
}

func (a *API) createGuestInvite(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b CreateGuestInviteBody) (*f.GuestInviteAnswer, error) {
		return fac.CreateGuestInviteByCode(r.Context(), c, f.GuestInviteRequest{Code: b.Code, RequestID: b.RequestID})
	})
}

func (a *API) showGuests(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.ShowGuestsAnswer, error) {
		return fac.ShowGuestsByCode(r.Context(), c, r.URL.Query().Get("code"))
	})
}

func (a *API) revokeGuestInvite(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b GuestInviteBody) (*revokedGuestInvite, error) {
		if err := fac.RevokeGuestInviteByCode(r.Context(), c, f.GuestInviteRef{Code: b.Code, InviteID: b.InviteID}); err != nil {
			return nil, err
		}
		return &revokedGuestInvite{InviteID: b.InviteID, Status: f.GuestInviteRevoked}, nil
	})
}

// guestInvite is a POST so the PIN never sits in a URL or access log.
func (a *API) guestInvite(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b GuestInviteBody) (*f.GuestInviteView, error) {
		return fac.GuestInviteByCode(r.Context(), c, f.GuestInviteRef(b))
	})
}

func (a *API) acceptGuestInvite(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b GuestInviteBody) (*f.GuestInviteView, error) {
		return fac.AcceptGuestInviteByCode(r.Context(), a.full(r, c), f.GuestInviteRef(b)) // answering needs a full sign-in
	})
}

func (a *API) declineGuestInvite(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b GuestInviteBody) (*f.GuestInviteView, error) {
		return fac.DeclineGuestInviteByCode(r.Context(), a.full(r, c), f.GuestInviteRef(b)) // answering needs a full sign-in
	})
}

func (a *API) giveGuestBroadcastConsent(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b GuestBroadcastConsentBody) (*f.MyBroadcastConsentAnswer, error) {
		return fac.GuestBroadcastConsentByCode(r.Context(), c, b.Code, b.Wording)
	})
}
