package api4askstage

import (
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// PathShowViewers is GET show_viewers?code=: a video show's viewers and
// their limit, for its host or a Space owner or admin (L35).
const PathShowViewers = "show_viewers"

func (a *API) showViewers(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4askstage.Caller) (*facade4askstage.ShowViewersAnswer, error) {
		return f.ShowViewersByCode(r.Context(), c, r.URL.Query().Get("code"))
	})
}

// PathShowContacts is GET show_contacts?code=&q=: the show's Space members
// and contacts matching q (2+ characters, at most 20), for picking viewers.
const PathShowContacts = "show_contacts"

func (a *API) showContacts(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4askstage.Caller) (*facade4askstage.ShowContactsAnswer, error) {
		q := r.URL.Query()
		return f.ShowContactsByCode(r.Context(), c, q.Get("code"), q.Get("q"))
	})
}
