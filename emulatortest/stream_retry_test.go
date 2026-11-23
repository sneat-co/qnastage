//go:build emulator

package emulatortest

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type retryStream struct{ beforeFailure func() }

func (*retryStream) SetRoomClose(context.Context, dal4amastage.ShowRef, time.Time) error { return nil }
func (*retryStream) StopStream(context.Context, dal4amastage.ShowRef) error              { return nil }
func (p *retryStream) StartStream(_ context.Context, _ dal4amastage.ShowRef, s facade4amastage.VideoStream) error {
	if p.beforeFailure == nil {
		return nil
	}
	p.beforeFailure()
	return errors.New(s.Target.Key)
}

func TestFailedStreamRetryPreservesFirestoreFields(t *testing.T) {
	ctx := t.Context()
	db := emulatorDB(t)
	c := start()
	streamer := new(retryStream)
	f := facade4amastage.NewFacade(db, facade4amastage.Options{
		Now: c.now, Random: rand.Reader, Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{},
		UnpaidVideoSpaces: []coretypes.SpaceID{organiser.SpaceID}, ShowRoom: streamer, Streamer: streamer,
	})
	create := createReq("rq-emulator-stream-retry")
	kind := dbo4amastage.LevelVideo
	create.Level = &kind
	created, _, err := f.CreateShow(ctx, organiser, create)
	require.NoError(t, err)
	req := facade4amastage.ShowRequest{SpaceID: created.SpaceID, ShowID: created.ID}
	_, err = f.SetShowDate(ctx, organiser, facade4amastage.ShowDateRequest{ShowRequest: req, Schedule: friday})
	require.NoError(t, err)
	_, err = f.PublishShow(ctx, organiser, req)
	require.NoError(t, err)
	c.add(24 * time.Hour)
	goLive := facade4amastage.VideoStartRequest{ShowRequest: req, Target: &facade4amastage.StreamTarget{URL: "rtmps://video.example.test/live", Key: "test-only-secret"}}
	_, err = f.StartVideoShow(ctx, organiser, goLive)
	require.NoError(t, err)
	key := dal4amastage.NewShowKey(dal4amastage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID})
	// Reproduce storage changes that arrive after the retry's dispatch snapshot.
	observed := map[string]any{"measurement": "incomplete", "futureDeliveryField": map[string]any{"version": "next"}}
	for _, tc := range []struct {
		name   string
		change update.Update
	}{
		{"missing", update.DeleteByFieldPath("stream")},
		{"null", update.ByFieldName("stream", nil)},
		{"observations", update.ByFieldName("stream", observed)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			streamer.beforeFailure = func() {
				require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Update(ctx, key, []update.Update{tc.change})
				}))
			}
			_, err := f.StartVideoShow(ctx, organiser, goLive)
			require.Equal(t, facade4amastage.ErrStreamFailed, err)
			want := map[string]any{"lastError": facade4amastage.StreamErrorStart}
			if tc.name == "observations" {
				for k, v := range observed {
					want[k] = v
				}
			}
			require.Equal(t, want, (*read[map[string]any](t, db, key))["stream"])
		})
	}
}
