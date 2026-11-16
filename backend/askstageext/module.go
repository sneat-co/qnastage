// Package askstageext is the AskStage.tv extension entry point that a Sneat
// host (sneat-go) wires in: it registers AskStage's HTTP routes
// (api4askstage) and takes the host's ports as options. The host calls
// Shutdown when the server stops, so running counts finish or are cancelled.
package askstageext

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
)

// SpaceRegistrationProfile declares what registering an AskStage team Space
// means (sneat-specs decision 0006, unified space registration; owner answer
// O-24: the creator's first "New show" registers it). The client posts
// POST /v0/spaces/register_space {extensionID: "askstage", title, requestID}
// and the platform does the rest from this row:
//
//   - `company`: the team (hosts and moderators) are members, the audience is
//     the public and never joins the Space (decision 0006 rule 1, the same
//     choice CommittedMe's workforce profile makes).
//   - No SlugKind: a team has no public address. Show codes are claimed per
//     show in their own namespace (const4askstage.ShowSlugKind).
//   - No CreatorRoles: the creator is made member, creator, owner and
//     contributor, and an owner already plans shows (Sheet 1a, R5).
//
// What marks the Space as AskStage's is the extension id in SpaceDbo.Modules,
// which register_space writes; nothing here adds a stored field.
var SpaceRegistrationProfile = extension.SpaceRegistrationProfile{
	SpaceType: coretypes.SpaceTypeCompany,
}

// Option sets one of the host's ports.
type Option func(*facade4askstage.Options)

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
	return extension.NewExtension(const4askstage.ExtensionID,
		extension.RegisterRoutes(api.RegisterHttpRoutes),
		extension.RegisterSpaceProfile(SpaceRegistrationProfile),
	)
}

// errNoExtension is SweepShows before Extension: nothing is wired to sweep.
var errNoExtension = errors.New("askstage: the sweep ran before the extension was configured")

// SweepShows is AskStage's background job (Sheet 1d, B: the no-start cancel,
// the forgotten End and the count that finishes an End), in the shape of the
// host's cron sweep, func(ctx, now) (summary, error), for the host to
// register under one name (for example "askstage-shows") on its cron
// dispatcher. It runs on the facade of the last Extension call. Its error is
// only a failed query (or no database); a failing show is counted in the
// summary and logged. Register it only after the index kind + sweepAt on the
// collection group shows is deployed, or every tick fails.
func SweepShows(ctx context.Context, now time.Time) (any, error) {
	api := current.Load()
	if api == nil {
		return nil, errNoExtension
	}
	return api.SweepShows(ctx, now)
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
