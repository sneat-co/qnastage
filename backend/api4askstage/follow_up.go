package api4askstage

import (
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"net/http"
	"net/url"
)

const PathFollowUpThanks = "follow_up_thanks"

type followUpAck struct {
	OK bool `json:"ok"`
}

func (a *API) followUpThanks(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b f.FollowUpThanksRequest) (followUpAck, error) {
		err := fac.SetFollowUpThanks(r.Context(), c, b)
		return followUpAck{err == nil}, err
	})
}

const PathFollowUpStatus = "follow_up_status"
const PathFollowUpTransfer = "follow_up_transfer"

func (a *API) followUpStatus(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.FollowUpStatus, error) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q) != 1 || len(q["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.FollowUpStatusByCode(r.Context(), c, q.Get("code"))
	})
}
func (a *API) followUpTransfer(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b f.FollowUpTransfer) (f.FollowUpDestination, error) {
		return fac.TransferFollowUp(r.Context(), c, b)
	})
}

const PathFollowUpEnter = "follow_up_enter"
const PathFollowUpLeave = "follow_up_leave"

func (a *API) followUpEnter(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b f.FollowUpEnterRequest) (RoomEnterAnswer, error) {
		pass, err := fac.EnterFollowUpByCode(r.Context(), c, b)
		if err != nil {
			return RoomEnterAnswer{}, err
		}
		return roomPassAnswer(pass), nil
	})
}
func (a *API) followUpLeave(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b f.FollowUpLeaveRequest) (followUpAck, error) {
		err := fac.LeaveFollowUpByCode(r.Context(), c, b)
		return followUpAck{err == nil}, err
	})
}
