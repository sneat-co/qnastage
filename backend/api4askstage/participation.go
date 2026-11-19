package api4askstage

import (
	"net/http"
	"net/url"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

func (a *API) myShowParticipation(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4askstage.Caller) (*facade4askstage.ShowParticipation, error) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q["code"]) != 1 || q.Get("code") == "" || len(q["after"]) > 1 {
			return nil, errBadBody
		}
		for key := range q {
			if key != "code" && key != "after" {
				return nil, errBadBody
			}
		}
		return f.MyShowParticipationByCode(r.Context(), c, q.Get("code"), q.Get("after"))
	})
}
