// Copyright (c) 2026 Sneat.co
package askstageext

import (
	"context"
	"time"

	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
)

// Runtime owns one lazy API/facade for HTTP, trusted room callbacks and sweeps.
// Construct it once and retain its pointer. It does not replace the legacy
// global Extension instance, register tasks, mount routes or select a database.
type Runtime struct{ api *api4askstage.API }

// NewRuntime stores the existing host DB provider and ports without consulting
// the database. A failed first lookup can retry; shutdown forbids late access.
//
// A *facade4askstage.DelayedNarrowRetry in options.NarrowRetry is bound to
// this runtime's lazy Facade, so its delayed tasks run on a cold instance
// before any HTTP request (L68).
func NewRuntime(db api4askstage.DBProvider, options facade4askstage.Options) *Runtime {
	r := &Runtime{api: api4askstage.New(db, options)}
	if d, ok := options.NarrowRetry.(*facade4askstage.DelayedNarrowRetry); ok && d != nil {
		d.BindFacade(r.Facade)
	}
	return r
}

// Extension registers this runtime's HTTP handlers without changing any global.
func (r *Runtime) Extension() extension.Config {
	return extension.NewExtension(const4askstage.ExtensionID, extension.RegisterRoutes(r.api.RegisterHttpRoutes))
}

// Facade resolves this runtime's shared instance for a trusted operation. Do not
// cache it separately: access after Shutdown fails. Previously acquired calls
// are not forcibly revoked, and the owning facade retains count drain semantics.
func (r *Runtime) Facade(ctx context.Context) (*facade4askstage.Facade, error) {
	return r.api.Facade(ctx)
}

// SweepShows has the existing host cron callback shape on this runtime only.
func (r *Runtime) SweepShows(ctx context.Context, now time.Time) (any, error) {
	return r.api.SweepShows(ctx, now)
}

// Shutdown stops later access and drains/cancels existing counts as before.
func (r *Runtime) Shutdown(ctx context.Context) error { return r.api.Shutdown(ctx) }
