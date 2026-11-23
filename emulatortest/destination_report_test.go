//go:build emulator

package emulatortest

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	d "github.com/sneat-co/amastage/backend/dbo4amastage"
	p "github.com/sneat-co/amastage/backend/purchase4amastage"
	"github.com/stretchr/testify/require"
)

func TestSealedDestinationReportOnFirestore(t *testing.T) {
	db, ctx := emulatorDB(t), t.Context()
	ref := dal4amastage.ShowRef{SpaceID: "space1", ShowID: "verified"}
	key := dal4amastage.NewShowKey(ref)
	start := time.Date(2026, 11, 15, 14, 2, 1, 123000000, time.UTC)
	end := start.Add(12 * time.Minute)
	show := &d.ShowDbo{StampID: "stamp", State: d.ShowStateEnded, LiveAt: &start, EndedAt: &end, Level: &d.ShowLevel{Kind: d.LevelVideo}, Stream: &d.ShowStream{
		Measurement: "complete", ProviderStreamID: new("stream"), Destinations: []d.StreamDestination{{Label: "private-event"}},
	}}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, show))
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, key, []update.Update{update.ByFieldPath([]string{"stream", "futureFact"}, true)})
	}))
	output := p.DestinationReceipt{Label: "private-event", Complete: true, OriginalID: "bound", ReceiverID: "bound"}
	destination := p.FinalDestinationReader(func(_ context.Context, tx dal.ReadTransaction, requested dal4amastage.ShowRef) (p.FinalDestinationReport, error) {
		require.NotNil(t, tx)
		require.Equal(t, ref, requested)
		return p.FinalDestinationReport{Show: ref, StampID: "stamp", ProviderStreamID: "stream", Sealed: true, LiveAt: start, EndedAt: end, Destinations: []p.DestinationReceipt{output}}, nil
	})
	for _, length := range []time.Duration{0, 10 * time.Minute} {
		if length > 0 {
			output.Received = []p.ReceivedSpan{{Start: start, End: start.Add(length)}}
		}
		// Each iteration starts from an unmeasured show.
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, key, []update.Update{update.ByFieldPath([]string{"stream", "intervals"}, nil)})
		}))
		for range 2 {
			require.NoError(t, destination.Project(ctx, db, ref))
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			got, err := (p.RecordedShowEvidence{VerifyFinalMeasurement: destination.VerifyFinalMeasurement}).Delivered(ctx, tx, ref)
			require.Equal(t, length >= 10*time.Minute, got)
			return err
		}))
		raw := (*read[map[string]any](t, db, key))["stream"].(map[string]any)
		require.Equal(t, true, raw["futureFact"])
		require.NotNil(t, raw["intervals"])
	}
}
