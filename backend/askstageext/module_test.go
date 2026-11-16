package askstageext

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/api4askstage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"

	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/extension"
)

type ports struct{}

func (ports) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	return nil, nil
}

func (ports) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	return nil, nil
}

func (ports) HappeningBrief(context.Context, coretypes.SpaceID, string) (*calendariusmodels.HappeningBrief, error) {
	return nil, nil
}

// entries is a ShowEntryPort that is only wired, never called.
type entries struct{ facade4askstage.ShowEntryPort }

func TestExtension(t *testing.T) {
	current.Store(nil)
	if err := Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown before Extension: %v", err)
	}
	extension.AssertExtension(t, Extension(), extension.Expected{
		ExtID:         const4askstage.ExtensionID,
		HandlersCount: 2, // GET and POST catch-alls under /v0/askstage/
		DelayersCount: 0,
	})
	var paths []string
	Extension().Register(extension.NewModuleRegistrationArgs(func(method, path string, _ http.HandlerFunc) {
		paths = append(paths, method+" "+path)
	}, nil))
	if len(paths) != 2 || paths[0] != "GET /v0/askstage/*path" || paths[1] != "POST /v0/askstage/*path" {
		t.Fatalf("routes %v", paths)
	}
	if err := Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestOptions(t *testing.T) {
	var o facade4askstage.Options
	failed := func(dal4askstage.ShowRef, error) {}
	for _, option := range []Option{WithParticipantRoles(ports{}), WithSpaceRoles(ports{}), WithHappenings(ports{}), WithShowEntries(entries{}), WithCountFailed(failed)} {
		option(&o)
	}
	if o.Roles == nil || o.SpaceRoles == nil || o.Happenings == nil || o.ShowEntries == nil || o.CountFailed == nil {
		t.Fatalf("options %+v", o)
	}
	Extension(WithParticipantRoles(ports{}))
}

// SweepShows, the host's cron sweep, runs on the last Extension's facade;
// before Extension there is nothing to sweep.
func TestSweepShows(t *testing.T) {
	current.Store(nil)
	if _, err := SweepShows(context.Background(), time.Now()); !errors.Is(err, errNoExtension) {
		t.Fatalf("before Extension: %v", err)
	}
	api := api4askstage.New(func(context.Context) (dal.DB, error) { return sneatcoretesting.NewMemoryDB(), nil }, facade4askstage.Options{})
	current.Store(api)
	defer current.Store(nil)
	sum, err := SweepShows(context.Background(), time.Now())
	if err != nil || sum != (facade4askstage.SweepSummary{}) {
		t.Fatalf("SweepShows = %+v, %v", sum, err)
	}
}
