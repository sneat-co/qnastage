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
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type retryStream struct{ beforeFailure func() }

func (*retryStream) SetRoomClose(context.Context, dal4askstage.ShowRef, time.Time) error { return nil }
func (*retryStream) StopStream(context.Context, dal4askstage.ShowRef) error              { return nil }
func (p *retryStream) StartStream(_ context.Context, _ dal4askstage.ShowRef, s facade4askstage.VideoStream) error {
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
	f := facade4askstage.NewFacade(db, facade4askstage.Options{
		Now: c.now, Random: rand.Reader, Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{},
		UnpaidVideoSpaces: []coretypes.SpaceID{organiser.SpaceID}, ShowRoom: streamer, Streamer: streamer,
	})
	create := createReq("rq-emulator-stream-retry")
	kind := dbo4askstage.LevelVideo
	create.Level = &kind
	created, _, err := f.CreateShow(ctx, organiser, create)
	require.NoError(t, err)
	req := facade4askstage.ShowRequest{SpaceID: created.SpaceID, ShowID: created.ID}
	_, err = f.SetShowDate(ctx, organiser, facade4askstage.ShowDateRequest{ShowRequest: req, Schedule: friday})
	require.NoError(t, err)
	_, err = f.PublishShow(ctx, organiser, req)
	require.NoError(t, err)
	c.add(24 * time.Hour)
	goLive := facade4askstage.VideoStartRequest{ShowRequest: req, Target: &facade4askstage.StreamTarget{URL: "rtmps://video.example.test/live", Key: "test-only-secret"}}
	_, err = f.StartVideoShow(ctx, organiser, goLive)
	require.NoError(t, err)
	key := dal4askstage.NewShowKey(dal4askstage.ShowRef{SpaceID: req.SpaceID, ShowID: req.ShowID})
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
			require.Equal(t, facade4askstage.ErrStreamFailed, err)
			want := map[string]any{"lastError": facade4askstage.StreamErrorStart}
			if tc.name == "observations" {
				for k, v := range observed {
					want[k] = v
				}
			}
			require.Equal(t, want, (*read[map[string]any](t, db, key))["stream"])
		})
	}
}
