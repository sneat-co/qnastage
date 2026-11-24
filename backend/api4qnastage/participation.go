package api4qnastage

import (
	"net/http"
	"net/url"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
)

func (a *API) myShowParticipation(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (*facade4qnastage.ShowParticipation, error) {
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
