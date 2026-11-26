package api4qnastage

import (
	"context"
	"net/http"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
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
	PathAdminAssignPackOffer = "admin/assign_pack_offer"
	PathAdminFreeShows       = "admin/free_shows"
	PathAdminCreateFreeShows = "admin/create_free_shows"
	PathAdminRevokeFreeShows = "admin/revoke_free_shows"
	// PathClaimFreeShows is the claimant's (signed in, not the admin's).
	PathClaimFreeShows = "claim_free_shows"
)

type idBody struct {
	ID string `json:"id"`
}

type adminHandler func(context.Context, http.ResponseWriter, *http.Request, *admin4qnastage.Service) (any, error)

func (a *API) adminRoutes(mux *http.ServeMux) {
	if a.options.PlatformAdmin == nil {
		return
	}
	read := func(path string, h adminHandler) { mux.HandleFunc(RoutePrefix+path, a.admin(http.MethodGet, h)) }
	read(PathAdminCreators, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.RecentCreators(ctx)
	})
	read(PathAdminPurchases, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.RecentPurchases(ctx)
	})
	read(PathAdminDiscounts, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.ListDiscounts(ctx)
	})
	read(PathAdminProblems, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.Problems(ctx)
	})
	read(PathAdminSwitches, func(_ context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.GetSwitches(), nil
	})
	read(PathAdminLookup, func(ctx context.Context, _ http.ResponseWriter, r *http.Request, s *admin4qnastage.Service) (any, error) {
		q := r.URL.Query()
		if email := q.Get("email"); email != "" {
			return s.LookupEmail(ctx, email)
		}
		return s.LookupChannel(ctx, admin4qnastage.ChannelRef{Platform: q.Get("platform"), ChannelID: q.Get("channelID")})
	})
	read(PathAdminFreeShows, func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, s *admin4qnastage.Service) (any, error) {
		return s.ListFreeShows(ctx)
	})
	mux.HandleFunc(RoutePrefix+PathAdminAssignPackOffer, a.admin(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4qnastage.Service) (any, error) {
		r, c, err := caller(w, r)
		if err != nil {
			return nil, err
		}
		var body admin4qnastage.AssignPrivatePackOfferRequest
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		return s.AssignPrivatePackOffer(ctx, c.UserID, body)
	}))
	mux.HandleFunc(RoutePrefix+PathAdminCreateFreeShows, a.admin(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4qnastage.Service) (any, error) {
		r, c, err := caller(w, r) // the admin's own user ID: the code's creator
		if err != nil {
			return nil, err
		}
		var body admin4qnastage.CreateFreeShowsRequest
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		remote := apicore.GetRemoteClientInfo(r)
		return s.CreateFreeShows(ctx, c.UserID, body, func() dbmodels.RemoteClientInfo { return remote })
	}))
	mux.HandleFunc(RoutePrefix+PathAdminRevokeFreeShows, a.admin(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4qnastage.Service) (any, error) {
		var body idBody
		if err := decodeBody(w, r, &body); err != nil {
			return nil, err
		}
		if err := s.RevokeFreeShows(ctx, body.ID); err != nil {
			return nil, err
		}
		return revokedDiscount{ID: body.ID, Revoked: true}, nil
	}))
	mux.HandleFunc(RoutePrefix+PathAdminDisableDiscount, a.admin(http.MethodPost, func(ctx context.Context, w http.ResponseWriter, r *http.Request, s *admin4qnastage.Service) (any, error) {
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

// claimRoutes mounts the claimant's route when the host binds the free-show
// port; without the claimant's email port only channel codes can be claimed.
func (a *API) claimRoutes(post func(string, func(http.ResponseWriter, *http.Request, *f.Facade))) {
	if a.options.FreeShows == nil {
		return
	}
	post(PathClaimFreeShows, func(w http.ResponseWriter, r *http.Request, fac *f.Facade) {
		signedInPost(w, r, func(r *http.Request, c f.Caller, body f.ClaimFreeShowsRequest) (f.FreeShowsClaimed, error) {
			return fac.ClaimFreeShows(r.Context(), c, body)
		})
	})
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
		answer, err := h(r.Context(), w, r, admin4qnastage.NewService(db, a.adminConfig()))
		if err != nil {
			writeError(w, r, err, perUser)
			return
		}
		writeJSON(w, http.StatusOK, perUser, answer)
	}
}

// adminConfig is the host's admin binding with the switches QnAStage reads
// from its own composed options (section 7): whether live video is composed
// and for which Spaces, the unpaid video Spaces, the checkout admission stop,
// whether discounts are on, and each rail's mode. The host adds only what
// QnAStage can not see: LivePayments (QNASTAGE_LIVE_PACK_CONFIG set), and a
// rail's mode when it sets one.
func (a *API) adminConfig() admin4qnastage.Config {
	o := a.options
	cfg := o.Admin
	sw := &cfg.Switches
	sw.LiveVideo = o.ShowRoom != nil && o.Streamer != nil
	sw.LiveVideoAllSpaces, sw.LiveVideoSpaceIDs = sw.LiveVideo, nil
	if o.VideoSpaces != nil {
		sw.LiveVideoAllSpaces = sw.LiveVideo && o.VideoSpaces.All
		for _, id := range o.VideoSpaces.IDs {
			sw.LiveVideoSpaceIDs = append(sw.LiveVideoSpaceIDs, string(id))
		}
	}
	sw.UnpaidVideoSpaceIDs = nil
	for _, id := range o.UnpaidVideoSpaces {
		sw.UnpaidVideoSpaceIDs = append(sw.UnpaidVideoSpaceIDs, string(id))
	}
	sw.CheckoutAdmissionStopped = o.PurchaseAdmission.Stopped
	sw.Discounts = o.FirstDiscounts != nil && o.ChannelDiscounts != nil
	sw.PrivatePackOffers = o.Admin.PrivatePackOffers != nil && !sw.CheckoutAdmissionStopped
	if sw.PackMode == "" && o.ShowPurchases != nil {
		sw.PackMode = "test"
		if sw.LivePayments {
			sw.PackMode = "live"
		}
	}
	if sw.SingleShowMode == "" && o.SingleShowCheckout != nil {
		sw.SingleShowMode = "test" // the only single-show rail wired is TEST
	}
	return cfg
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
