// Package amastageext is the AMAStage.tv extension entry point that a Sneat
// host (sneat-go) wires in: it registers AMAStage's HTTP routes
// (api4amastage) and takes the host's ports as options. The host calls
// Shutdown when the server stops, so running counts finish or are cancelled.
package amastageext

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/sneat-co/amastage/backend/api4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/facade"
)

// Option sets one of the host's ports.
type Option func(*facade4amastage.Options)

// WithShowPurchases enables the signed-in organizer commerce routes.
func WithShowPurchases(p showpurchase.Commerce) Option {
	return func(o *facade4amastage.Options) { o.ShowPurchases = p }
}

// WithPurchasedShows binds verified booking and delivery for paid video.
func WithPurchasedShows(p facade4amastage.PurchasedShows) Option {
	return func(o *facade4amastage.Options) { o.PurchasedShows = p }
}

// WithRoomMemberAccess opts room entry into owning same-session member reads.
// It does not mount or construct a room runtime.
func WithRoomMemberAccess(p facade4amastage.RoomMemberAccessReader) Option {
	return func(o *facade4amastage.Options) { o.RoomMemberAccess = p }
}

// WithStaffGrants binds the owning same-transaction Calendar staff command.
func WithStaffGrants(p facade4amastage.StaffGrants) Option {
	return func(o *facade4amastage.Options) { o.StaffGrants = p }
}

// WithFullSignIn supplies the host's verified-account check for starting a
// prerecorded question. The checker must treat the original credential as
// read-only. Video storage must also be configured before uploads are available.
func WithFullSignIn(check api4amastage.FullSignIn) Option {
	return func(o *facade4amastage.Options) { o.FullSignIn = check }
}

// WithParticipantRoles sets the Calendarius participant roles port (host and
// moderator of a show). Without it only the Space's owner and admins pass the
// staff steps.
func WithParticipantRoles(r facade4amastage.ParticipantRoles) Option {
	return func(o *facade4amastage.Options) { o.Roles = r }
}

// WithSpaceRoles sets the port that answers a user's roles in a Space (the
// user record's copy). Without it a caller has no Space role: no organiser,
// no moderator.
func WithSpaceRoles(r facade4amastage.SpaceRoles) Option {
	return func(o *facade4amastage.Options) { o.SpaceRoles = r }
}

// WithHappenings sets the Calendarius happening port (the live header's title
// and start).
func WithHappenings(h facade4amastage.Happenings) Option {
	return func(o *facade4amastage.Options) { o.Happenings = h }
}

// WithShowEntries sets the Calendarius show entry port (Sheet 1b): the
// dating steps write a show's calendar entry through it, inside their own
// transaction. Without it the dating steps answer unavailable, and edit and
// delete skip the calendar.
func WithShowEntries(p facade4amastage.ShowEntryPort) Option {
	return func(o *facade4amastage.Options) { o.ShowEntries = p }
}

// WithCountFailed sets the hook told when a background count fails; without
// it the failure is logged.
func WithCountFailed(fn func(show dal4amastage.ShowRef, err error)) Option {
	return func(o *facade4amastage.Options) { o.CountFailed = fn }
}

// WithReferrals sets the referral port (facade4amastage.Referrals): the
// creator's first new show fixes their referrer. Without it create_show reads
// and writes nothing for referrals.
func WithReferrals(r facade4amastage.Referrals) Option {
	return func(o *facade4amastage.Options) { o.Referrals = r }
}

// current is the API of the last Extension call, for Shutdown.
var current atomic.Pointer[api4amastage.API]

// Extension returns the AMAStage.tv extension configuration. Its routes run on
// the host's database (facade.GetSneatDB), read when the first request comes.
func Extension(options ...Option) extension.Config {
	var o facade4amastage.Options
	for _, option := range options {
		option(&o)
	}
	runtime := NewRuntime(facade.GetSneatDB, o)
	current.Store(runtime.api)
	return runtime.Extension()
}

// errNoExtension is SweepShows before Extension: nothing is wired to sweep.
var errNoExtension = errors.New("amastage: the sweep ran before the extension was configured")

// SweepShows is AMAStage's background job (Sheet 1d, B: the no-start cancel,
// the forgotten End and the count that finishes an End), in the shape of the
// host's cron sweep, func(ctx, now) (summary, error), for the host to
// register under one name (for example "amastage-shows") on its cron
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
// (facade4amastage.Facade.Shutdown). Before Extension there is nothing to
// stop.
func Shutdown(ctx context.Context) error {
	if api := current.Load(); api != nil {
		return api.Shutdown(ctx)
	}
	return nil
}
