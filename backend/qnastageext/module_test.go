package qnastageext

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"

	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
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
type entries struct{ facade4qnastage.ShowEntryPort }

func TestExtension(t *testing.T) {
	current.Store(nil)
	if err := Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown before Extension: %v", err)
	}
	extension.AssertExtension(t, Extension(), extension.Expected{
		ExtID:         const4qnastage.ExtensionID,
		HandlersCount: 2, // GET and POST catch-alls under /v0/qnastage/
		DelayersCount: 0,
	})
	var paths []string
	Extension().Register(extension.NewModuleRegistrationArgs(func(method, path string, _ http.HandlerFunc) {
		paths = append(paths, method+" "+path)
	}, nil))
	if len(paths) != 2 || paths[0] != "GET /v0/qnastage/*path" || paths[1] != "POST /v0/qnastage/*path" {
		t.Fatalf("routes %v", paths)
	}
	if err := Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestOptions(t *testing.T) {
	var o facade4qnastage.Options
	failed := func(dal4qnastage.ShowRef, error) {}
	for _, option := range []Option{WithParticipantRoles(ports{}), WithSpaceRoles(ports{}), WithHappenings(ports{}), WithShowEntries(entries{}), WithCountFailed(failed), WithReferrals(referrals{}), WithFullSignIn(func(*sneatauth.Token) bool { return true })} {
		option(&o)
	}
	if o.Roles == nil || o.SpaceRoles == nil || o.Happenings == nil || o.ShowEntries == nil || o.CountFailed == nil || o.Referrals == nil || o.FullSignIn == nil {
		t.Fatalf("options %+v", o)
	}
	Extension(WithParticipantRoles(ports{}))
}

// SweepShows, the host's cron sweep, runs on the last Extension's facade
// over the host's database, with the tick's now; before Extension there is
// nothing to sweep.
func TestSweepShows(t *testing.T) {
	current.Store(nil)
	if _, err := SweepShows(context.Background(), time.Now()); !errors.Is(err, errNoExtension) {
		t.Fatalf("before Extension: %v", err)
	}
	db := sneatcoretesting.NewMemoryDB()
	due := time.Now().Add(-time.Hour).UTC()
	key := dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: "space1", ShowID: "sh_due"})
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateCancelled, SweepAt: &due}))
	}); err != nil {
		t.Fatal(err)
	}
	Extension()
	defer current.Store(nil)
	ctx := facade.WithSneatDB(context.Background(), db)
	if sum, err := SweepShows(ctx, due.Add(-time.Second)); err != nil || sum != (facade4qnastage.SweepSummary{}) {
		t.Fatalf("before due = %+v, %v", sum, err)
	}
	if sum, err := SweepShows(ctx, due); err != nil || sum != (facade4qnastage.SweepSummary{Cleared: 1}) {
		t.Fatalf("at due = %+v, %v", sum, err)
	}
}

// referrals is a Referrals port that fixes nothing.
type referrals struct{}

func (referrals) PrepareFirstShowReferral(context.Context, dal.ReadSession, string, facade4qnastage.ReferralCodes, time.Time) (facade4qnastage.ReferralWriter, error) {
	return nil, nil
}
