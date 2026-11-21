// Package api4askstage is AskStage's HTTP layer (docs/slice4-plan.md): the
// public board reads of Appendix P, the signed-in audience's actions, and the
// staff board and commands, each a thin handler over a by-code facade step.
// On these a show is named by its public code only: no route, body or answer
// carries a Space ID, a show ID or an account ID. The five planning routes
// (plans.go) are the exception: the Space's owner and admins name a plan by
// its Space and show ID, and only they are answered.
//
// The host mounts it through askstageext (extension.RegisterRoutes): one
// catch-all per method under /v0/askstage/, matched again here by a Go
// ServeMux, as sneat-go's eventius module does. Sign-in is the platform's:
// apicore.VerifyRequest with the host's token verifier; the user ID is the
// verified token's, never one from a body.
package api4askstage

import (
	"context"
	"errors"
	"net/http"
	"path"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/httpserver"
	"github.com/strongo/logus"
)

// RoutePrefix is the path every AskStage route starts with (the standard
// Sneat /v0/{extensionID}/ shape the SneatApiService client calls).
const RoutePrefix = "/v0/askstage/"

// DBProvider gives the database the facade runs on; the host's is
// facade.GetSneatDB.
type DBProvider = func(ctx context.Context) (dal.DB, error)

// ErrShutDown refuses new HTTP, sweep and trusted access after shutdown.
var ErrShutDown = errors.New("askstage: the API was shut down")

var errShutDown = ErrShutDown // existing HTTP error mapping

var errDatabaseUnavailable = errors.New("askstage: database unavailable")

// API serves AskStage's routes over one facade per instance: the facade keeps
// the one-a-second limiter, the 60 s code memory, the vote copy and the count
// flights in this instance's memory, so every request shares it.
type API struct {
	db      DBProvider
	options facade4askstage.Options
	mux     *http.ServeMux

	mu       sync.Mutex
	facade   *facade4askstage.Facade
	shutDown bool
}

// New builds the API. The facade is built on the first request, when the
// host's database is ready (as sneat-go builds Bookius' handler). A nil
// CountFailed logs the failure.
func New(db DBProvider, options facade4askstage.Options) *API {
	if options.CountFailed == nil {
		options.CountFailed = logCountFailure
	}
	if options.PurchasedShows == nil {
		// A free-show grant funds a show only through the purchase
		// reservation (PublishShow). Without one, a claim would spend the
		// code and the first purchase on shows that can never be published,
		// so no code is created, listed or claimed.
		options.FreeShows, options.Admin.FreeShows = nil, nil
	}
	a := &API{db: db, options: options}
	a.mux = a.routes()
	return a
}

func logCountFailure(show dal4askstage.ShowRef, err error) {
	logus.Errorf(context.Background(), "askstage: the count of %s/%s failed: %v", show.SpaceID, show.ShowID, err)
}

// RegisterHttpRoutes registers the API with the host: one catch-all per
// method the routes use.
func (a *API) RegisterHttpRoutes(handle extension.HTTPHandleFunc) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		handle(method, RoutePrefix+"*path", a.ServeHTTP)
	}
}

// ServeHTTP dispatches by path. A path that is not clean ("//", "/./",
// "/../") answers the JSON not-found here, before the mux could answer it
// with a redirect. The origin is each route's (route): the public reads
// answer any origin, the signed-in routes check it.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !cleanPath(r.URL.Path) {
		anyOrigin(w)
		writeError(w, r, errNoRoute, publicNoStore)
		return
	}
	a.mux.ServeHTTP(w, r)
}

// cleanPath reports whether p is already in its clean form (path.Clean).
func cleanPath(p string) bool {
	return path.Clean(p) == p
}

// anyOrigin is the CORS answer of the public reads: they carry no
// credentials, so any origin may read them, and the answer must not depend
// on the request's Origin, or a shared cache would keep one origin's header
// for everyone. The host's echo (httphost.WrapWith, set before the handler)
// is replaced, never kept.
func anyOrigin(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Del("Access-Control-Allow-Credentials")
}

// checkedOrigin is the CORS answer of the signed-in routes: the platform's
// origin check and echo (a refused origin answers 403), and Vary: Origin so
// no cache serves one origin's answer to another.
func checkedOrigin(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Add("Vary", "Origin")
	return httpserver.AccessControlAllowOrigin(w, r)
}

// getFacade returns the instance's facade, building it on first use. A
// database that is not ready is an error for this request only.
func (a *API) getFacade(ctx context.Context) (*facade4askstage.Facade, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.shutDown {
		return nil, ErrShutDown
	}
	if a.facade != nil {
		return a.facade, nil
	}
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
	a.facade = facade4askstage.NewFacade(db, a.options)
	return a.facade, nil
}

// Facade gives trusted host callbacks the same lazy instance as HTTP and sweeps.
// Call it per operation, not as a replacement cache. Shutdown rejects subsequent
// access; operations that already acquired the facade retain their semantics.
func (a *API) Facade(ctx context.Context) (*facade4askstage.Facade, error) {
	return a.getFacade(ctx)
}

// Shutdown stops new counts and waits for the running ones
// (facade4askstage.Facade.Shutdown). Before the first request there is
// nothing to stop, and no facade is built afterwards.
func (a *API) Shutdown(ctx context.Context) error {
	a.mu.Lock()
	f := a.facade
	a.shutDown = true
	a.mu.Unlock()
	if f == nil {
		return nil
	}
	return f.Shutdown(ctx)
}

// SweepShows runs the facade's sweep job (facade4askstage.Facade.SweepShows;
// Sheet 1d, B) on the instance's facade, building it on first use, so the
// job shares the vote copy and the count flights with the routes.
func (a *API) SweepShows(ctx context.Context, now time.Time) (facade4askstage.SweepSummary, error) {
	f, err := a.getFacade(ctx)
	if err != nil {
		return facade4askstage.SweepSummary{}, err
	}
	sum, err := f.SweepShows(ctx, now)
	for _, worker := range []func(context.Context) error{a.options.RecoverImmediateCardReturns, a.options.ProcessDueRenewals, f.RecoverQuestionTakes} {
		if worker == nil {
			continue
		}
		if ctx.Err() != nil {
			return sum, errors.Join(err, ctx.Err())
		}
		err = errors.Join(err, worker(ctx))
	}
	return sum, err
}
