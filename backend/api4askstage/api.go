// Package api4askstage is AskStage's HTTP layer (docs/slice4-plan.md): the
// public board reads of Appendix P, the signed-in audience's actions, and the
// staff board and commands, each a thin handler over a by-code facade step.
// A show is named by its public code only: no route, body or answer carries a
// Space ID, a happening ID or an account ID.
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
	"sync"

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

var errShutDown = errors.New("askstage: the API was shut down before its first request")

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
	a := &API{db: db, options: options}
	a.mux = a.routes()
	return a
}

func logCountFailure(show dal4askstage.ShowRef, err error) {
	logus.Errorf(context.Background(), "askstage: the count of %s/%s failed: %v", show.SpaceID, show.HappeningID, err)
}

// RegisterHttpRoutes registers the API with the host: one catch-all per
// method the routes use.
func (a *API) RegisterHttpRoutes(handle extension.HTTPHandleFunc) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		handle(method, RoutePrefix+"*path", a.ServeHTTP)
	}
}

// ServeHTTP checks the origin (the host does too; the check is idempotent)
// and dispatches by path.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !httpserver.AccessControlAllowOrigin(w, r) {
		return
	}
	a.mux.ServeHTTP(w, r)
}

// getFacade returns the instance's facade, building it on first use. A
// database that is not ready is an error for this request only.
func (a *API) getFacade(ctx context.Context) (*facade4askstage.Facade, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.facade != nil {
		return a.facade, nil
	}
	if a.shutDown {
		return nil, errShutDown
	}
	db, err := a.db(ctx)
	if err != nil {
		return nil, err
	}
	a.facade = facade4askstage.NewFacade(db, a.options)
	return a.facade, nil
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
