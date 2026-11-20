package api4askstage

import (
	"context"
	"net/http"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/admin4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
)

// The platform admin's routes (/admin). Each asks the host's PlatformAdmin
// check first, on every request: the page's client guard is a convenience,
// never the gate. Mounted only when the host binds the check. Answers are
// private and never cached (perUser).
const (
	PathAdminCreators        = "admin/creators"
	PathAdminPurchases       = "admin/purchases"
	PathAdminDiscounts       = "admin/discounts"
	PathAdminDisableDiscount = "admin/disable_discount"
	PathAdminProblems        = "admin/problems"
	PathAdminLookup          = "admin/lookup"
	PathAdminSwitches        = "admin/switches"
)

type adminHandler func(context.Context, http.ResponseWriter, *http.Request, *admin4askstage.Service) (any, error)

func (a *API) adminRoutes(mux *http.ServeMux) {
	if a.options.PlatformAdmin == nil {
		return
	}
	read := func(path string, h adminHandler) { mux.HandleFunc(RoutePrefix+path, a.admin(http.MethodGet, h)) }
	read(PathAdminCreators, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4askstage.Service) (any, error) {
		return s.RecentCreators(ctx)
	})
	read(PathAdminPurchases, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4askstage.Service) (any, error) {
		return s.RecentPurchases(ctx)
	})
	read(PathAdminDiscounts, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4askstage.Service) (any, error) {
		return s.ListDiscounts(ctx)
	})
	read(PathAdminProblems, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4askstage.Service) (any, error) {
		return s.Problems(ctx)
	})
	read(PathAdminSwitches, func(_ context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4askstage.Service) (any, error) {
		return s.GetSwitches(), nil
	})
	read(PathAdminLookup, func(ctx context.Context, _ http.ResponseWriter, r *http.Request, s *admin4askstage.Service) (any, error) {
		q := r.URL.Query()
		if email := q.Get("email"); email != "" {
			return s.LookupEmail(ctx, email)
		}
		return s.LookupChannel(ctx, admin4askstage.ChannelRef{Platform: q.Get("platform"), ChannelID: q.Get("channelID")})
	})
	mux.HandleFunc(RoutePrefix+PathAdminDisableDiscount, a.admin(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4askstage.Service) (any, error) {
		var body revokeDiscountBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		if err := s.DisableDiscount(ctx, body.ID); err != nil {
			return nil, err
		}
		return revokedDiscount{ID: body.ID, Revoked: true}, nil
	}))
}

// admin answers one admin route: the origin check, the method, then the
// host's PlatformAdmin check, before anything else (no database is touched
// for a refused request), then h on the admin service.
func (a *API) admin(method string, h adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkedOrigin(w, r) {
			return
		}
		if r.Method != method {
			writeError(w, r, methodNotAllowed{allow: method}, perUser)
			return
		}
		if err := a.options.PlatformAdmin(r); err != nil {
			writeError(w, r, adminRefusal(err), perUser)
			return
		}
		a.mu.Lock()
		shutDown := a.shutDown
		a.mu.Unlock()
		if shutDown {
			writeError(w, r, ErrShutDown, perUser)
			return
		}
		db, err := a.dbOrNil(r.Context())
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		answer, err := h(r.Context(), w, r, admin4askstage.NewService(db, a.options.Admin))
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		writeJSON(w, http.StatusOK, perUser, answer)
	}
}

// dbOrNil is the host's database, errDatabaseUnavailable when there is none.
func (a *API) dbOrNil(ctx context.Context) (dal.DB, error) {
	if a.db == nil {
		return nil, errDatabaseUnavailable
	}
	db, err := a.db(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return nil, errDatabaseUnavailable
	}
	return db, nil
}

// adminRefusal keeps the check's sign-in answer and turns anything else into
// the admin-only refusal, so no failure of the check opens a route.
func adminRefusal(err error) error {
	if classify(err).Status == http.StatusUnauthorized {
		return err
	}
	return f.ErrNotPlatformAdmin
}
