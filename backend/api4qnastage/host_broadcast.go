// Copyright (c) 2026 Sneat.co.
package api4qnastage

import (
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"net/http"
	"net/url"
)

const PathHostBroadcastStatus = "host_broadcast_status"
const PathHostBroadcastEnter = "host_broadcast_enter"

func (a *API) hostBroadcastStatus(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInGet(w, r, func(r *http.Request, c f.Caller) (*f.HostBroadcastStatus, error) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q) != 1 || len(q["code"]) != 1 {
			return nil, errBadBody
		}
		return fac.HostBroadcastStatusByCode(r.Context(), c, q.Get("code"))
	})
}
func (a *API) hostBroadcastEnter(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
	signedInPost(w, r, func(r *http.Request, c f.Caller, b f.HostBroadcastEnterRequest) (*f.HostBroadcastEnterAnswer, error) {
		return fac.HostBroadcastEnterByCode(r.Context(), c, b)
	})
}
