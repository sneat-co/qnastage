package askstageext

import (
	"context"
	"net/http"
	"testing"

	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/extension"
	"github.com/sneat-co/sneat-go-core/sneatauth"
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
	for _, option := range []Option{WithParticipantRoles(ports{}), WithSpaceRoles(ports{}), WithHappenings(ports{}), WithShowEntries(entries{}), WithCountFailed(failed), WithFullSignIn(func(*sneatauth.Token) bool { return true })} {
		option(&o)
	}
	if o.Roles == nil || o.SpaceRoles == nil || o.Happenings == nil || o.ShowEntries == nil || o.CountFailed == nil || o.FullSignIn == nil {
		t.Fatalf("options %+v", o)
	}
	Extension(WithParticipantRoles(ports{}))
}
