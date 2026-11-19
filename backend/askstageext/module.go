// Package askstageext is the AskStage.tv extension entry point that a Sneat
// host (sneat-go) wires in: it registers AskStage's HTTP routes
// (api4askstage) and takes the host's ports as options. The host calls
// Shutdown when the server stops, so running counts finish or are cancelled.
package askstageext

import (
	"context"
	"sync/atomic"

	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
)

// Option sets one of the host's ports.
type Option func(*facade4askstage.Options)

// WithFullSignIn supplies the host's verified-account check for starting a
// prerecorded question. The checker must treat the original credential as
// read-only. Video storage must also be configured before uploads are available.
func WithFullSignIn(check api4askstage.FullSignIn) Option {
	return func(o *facade4askstage.Options) { o.FullSignIn = check }
}

// WithParticipantRoles sets the Calendarius participant roles port (host and
// moderator of a show). Without it only the Space's owner and admins pass the
// staff steps.
func WithParticipantRoles(r facade4askstage.ParticipantRoles) Option {
	return func(o *facade4askstage.Options) { o.Roles = r }
}

// WithSpaceRoles sets the port that answers a user's roles in a Space (the
// user record's copy). Without it a caller has no Space role: no organiser,
// no moderator.
func WithSpaceRoles(r facade4askstage.SpaceRoles) Option {
	return func(o *facade4askstage.Options) { o.SpaceRoles = r }
}

// WithHappenings sets the Calendarius happening port (the live header's title
// and start).
func WithHappenings(h facade4askstage.Happenings) Option {
	return func(o *facade4askstage.Options) { o.Happenings = h }
}

// WithShowEntries sets the Calendarius show entry port (Sheet 1b): the
// dating steps write a show's calendar entry through it, inside their own
// transaction. Without it the dating steps answer unavailable, and edit and
// delete skip the calendar.
func WithShowEntries(p facade4askstage.ShowEntryPort) Option {
	return func(o *facade4askstage.Options) { o.ShowEntries = p }
}

// WithCountFailed sets the hook told when a background count fails; without
// it the failure is logged.
func WithCountFailed(fn func(show dal4askstage.ShowRef, err error)) Option {
	return func(o *facade4askstage.Options) { o.CountFailed = fn }
}

// current is the API of the last Extension call, for Shutdown.
var current atomic.Pointer[api4askstage.API]

// Extension returns the AskStage.tv extension configuration. Its routes run on
// the host's database (facade.GetSneatDB), read when the first request comes.
func Extension(options ...Option) extension.Config {
	var o facade4askstage.Options
	for _, option := range options {
		option(&o)
	}
	api := api4askstage.New(facade.GetSneatDB, o)
	current.Store(api)
	return extension.NewExtension(const4askstage.ExtensionID, extension.RegisterRoutes(api.RegisterHttpRoutes))
}

// Shutdown stops new counts and waits for the running ones, until ctx ends
// (facade4askstage.Facade.Shutdown). Before Extension there is nothing to
// stop.
func Shutdown(ctx context.Context) error {
	if api := current.Load(); api != nil {
		return api.Shutdown(ctx)
	}
	return nil
}
