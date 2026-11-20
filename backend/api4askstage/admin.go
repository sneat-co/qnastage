package api4askstage

import (
	"context"
	"net/http"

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

func (a *API) adminRoutes(get, post func(string, func(http.ResponseWriter, *http.Request, *f.Facade))) {
	if a.options.PlatformAdmin == nil {
		return
	}
	read := func(path string, h adminHandler) { get(path, a.admin(h)) }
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
	read(PathAdminLookup, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4askstage.Service) (any, error) {
		q := r.URL.Query()
		if email := q.Get("email"); email != "" {
			return s.LookupEmail(ctx, email)
		}
		return s.LookupChannel(ctx, admin4askstage.ChannelRef{Platform: q.Get("platform"), ChannelID: q.Get("channelID")})
	})
	post(PathAdminDisableDiscount, a.admin(func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4askstage.Service) (any, error) {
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

// admin checks the platform admin, then runs h on the admin service.
func (a *API) admin(h adminHandler) func(http.ResponseWriter, *http.Request, *f.Facade) {
	return func(w http.ResponseWriter, r *http.Request, _ *f.Facade) {
		if err := a.options.PlatformAdmin(r); err != nil {
			writeError(w, r, adminRefusal(err), perUser)
			return
		}
		db, err := a.db(r.Context())
		if err != nil || db == nil {
			writeError(w, r, errDatabaseUnavailable, perUser)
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

// adminRefusal keeps the check's sign-in answer and turns anything else into
// the admin-only refusal, so no failure of the check opens a route.
func adminRefusal(err error) error {
	if classify(err).Status == http.StatusUnauthorized {
		return err
	}
	return f.ErrNotPlatformAdmin
}
