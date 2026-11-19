package purchase4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/stretchr/testify/require"
)

func TestSealedDestinationProjection(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	ctx, start := t.Context(), e.now()
	end := start.Add(time.Hour)
	minute := func(n int) time.Time { return start.Add(time.Duration(n) * time.Minute) }
	ref := dal4askstage.ShowRef{SpaceID: "spaceabc", ShowID: "concert"}
	show := &d.ShowDbo{StampID: "stamp", State: d.ShowStateEnded, LiveAt: &start, EndedAt: &end, Level: &d.ShowLevel{Kind: d.LevelVideo}, Stream: &d.ShowStream{
		ProviderStreamID: new("instance"), Destinations: []d.StreamDestination{{Label: "one"}, {Label: "two"}}, LastError: "start_failed",
	}}
	key := dal4askstage.NewShowKey(ref)
	store := func() {
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(key, show))
		}))
	}
	report := FinalDestinationReport{Show: ref, StampID: "stamp", ProviderStreamID: "instance", LiveAt: start, EndedAt: end, Sealed: true, Destinations: []DestinationReceipt{
		{Label: "one", OriginalID: "event-a", ReceiverID: "event-a", Complete: true, Received: []ReceivedSpan{{minute(1), minute(5)}, {minute(0), minute(2)}, {minute(12), minute(14)}}},
		{Label: "two", OriginalID: "event-b", ReceiverID: "event-b", Complete: true, Received: []ReceivedSpan{{minute(3), minute(8)}, {minute(1), minute(2)}}},
	}}
	var sourceError error
	read := FinalDestinationReader(func(_ context.Context, tx dal.ReadTransaction, got dal4askstage.ShowRef) (FinalDestinationReport, error) {
		require.NotNil(t, tx)
		require.Equal(t, ref, got)
		return report, sourceError
	})
	assertSingle := func(want f.SingleShowDelivery, failure error) {
		t.Helper()
		err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			fact, err := read.SingleShowDelivery(ctx, tx, ref, show)
			if err != nil {
				return err
			}
			require.Equal(t, want, fact.Decision)
			require.NotNil(t, fact.Intervals)
			return nil
		})
		require.ErrorIs(t, err, failure)
	}
	decision := func() (delivered bool, err error) {
		err = e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			delivered, err = (RecordedShowEvidence{VerifyFinalMeasurement: read.VerifyFinalMeasurement}).Delivered(ctx, tx, ref)
			return err
		})
		return
	}
	require.Error(t, read.Project(ctx, e.db, ref))
	store()
	for range 2 {
		require.NoError(t, read.Project(ctx, e.db, ref))
	}
	delivered, err := decision()
	require.NoError(t, err)
	require.True(t, delivered)
	assertSingle(f.SingleShowDelivered, nil)
	require.NoError(t, e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, show))
	}))
	require.Equal(t, "start_failed", show.Stream.LastError)
	require.Len(t, show.Stream.Intervals, 2)
	require.Equal(t, minute(8), *show.Stream.Intervals[0].Stop)
	// A newly observed gap, even just one microsecond, blocks an old positive.
	report.Destinations[1].Received[0].End = minute(8).Add(-time.Microsecond)
	_, err = decision()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	require.NoError(t, read.Project(ctx, e.db, ref))
	delivered, err = decision()
	require.NoError(t, err)
	require.False(t, delivered)
	assertSingle(f.SingleShowUndelivered, nil)
	report.Destinations[1].Complete = false
	assertSingle(f.SingleShowMeasurementIncomplete, nil)
	require.NoError(t, read.Project(ctx, e.db, ref))
	_, err = decision()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	report.Destinations[1].Received[0].End = minute(8)
	require.NoError(t, read.Project(ctx, e.db, ref))
	delivered, err = decision()
	require.NoError(t, err)
	require.True(t, delivered)
	report.Sealed = false
	assertSingle("", ErrShowEvidencePending)
	_, err = decision()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	report.Sealed = true
	sourceError = errors.New("reader unavailable")
	require.ErrorIs(t, read.Project(ctx, e.db, ref), sourceError)
	_, err = decision()
	require.ErrorIs(t, err, sourceError)
	require.ErrorIs(t, FinalDestinationReader(nil).Project(ctx, e.db, ref), ErrShowEvidencePending)
	require.ErrorIs(t, read.VerifyFinalMeasurement(ctx, nil, ref, show), ErrShowEvidencePending)
	sourceError = nil
	report.Destinations[1].ReceiverID = "wrong"
	require.ErrorIs(t, read.Project(ctx, e.db, ref), ErrShowEvidencePending)
	report.Destinations[1].ReceiverID = "event-b"
	report.Destinations[1].Received[0].End = minute(8).Add(time.Nanosecond)
	require.ErrorIs(t, read.Project(ctx, e.db, ref), ErrShowEvidencePending)
	report.Destinations[1].Received = nil
	report.Destinations[0].Received = nil
	for i := 0; i < 51; i++ {
		a := start.Add(time.Duration(i) * 2 * time.Second)
		report.Destinations[0].Received = append(report.Destinations[0].Received, ReceivedSpan{a, a.Add(time.Second)})
	}
	report.Destinations[1].Complete = true
	require.NoError(t, read.Project(ctx, e.db, ref))
	require.NoError(t, e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, show))
	}))
	require.Len(t, show.Stream.Intervals, 50)
	require.Equal(t, "incomplete", show.Stream.Measurement)
	_, err = decision()
	require.ErrorIs(t, err, ErrShowEvidencePending)
}

// emptyIntervalRead reproduces the Firestore fork's typed empty-array decoding.
type emptyIntervalRead struct {
	dal.ReadTransaction
	stream map[string]any
	fault  error
}

func (r emptyIntervalRead) Get(_ context.Context, rec record.Record) error {
	switch dst := rec.Data().(type) {
	case *d.ShowDbo:
		dst.Stream = &d.ShowStream{}
	case *map[string]any:
		if r.fault != nil {
			return r.fault
		}
		*dst = map[string]any{"stream": r.stream}
	}
	return nil
}
func TestExplicitEmptyIntervalList(t *testing.T) {
	ref := dal4askstage.ShowRef{SpaceID: "spaceabc", ShowID: "show"}
	for _, tc := range []struct {
		name     string
		raw      map[string]any
		measured bool
	}{
		{"stored empty list", map[string]any{"intervals": []any{}}, true},
		{"missing stream", nil, false},
		{"missing intervals", map[string]any{}, false},
		{"stored null", map[string]any{"intervals": nil}, false},
		{"typed null", map[string]any{"intervals": []any(nil)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			show, err := readMeasuredShow(t.Context(), emptyIntervalRead{stream: tc.raw}, ref)
			require.NoError(t, err)
			require.Equal(t, tc.measured, show.Stream.Intervals != nil)
		})
	}
	_, err := readMeasuredShow(t.Context(), emptyIntervalRead{fault: errRail}, ref)
	require.ErrorIs(t, err, errRail)
}

func TestEndReconcilesSealedDeliveryOnce(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	ctx := t.Context()
	start := e.now()
	end := start.Add(10 * time.Minute)
	ref := dal4askstage.ShowRef{SpaceID: "spaceabc", ShowID: "streamed"}
	key := dal4askstage.NewShowKey(ref)
	show := &d.ShowDbo{State: d.ShowStatePlanning, StampID: "stamp", Level: &d.ShowLevel{Kind: d.LevelVideo, Source: "read", Subscribers: new(int64(100)), Band: "up to 999", ReadAt: start}, Channel: &d.ShowChannel{Platform: "youtube", Handle: "@pilot"}}
	setShow := func() {
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(key, show))
		}))
	}
	setShow()
	readerErr := errRail
	observer := FinalDestinationReader(func(context.Context, dal.ReadTransaction, dal4askstage.ShowRef) (FinalDestinationReport, error) {
		return FinalDestinationReport{Show: ref, StampID: "stamp", ProviderStreamID: "instance", LiveAt: start, EndedAt: end, Sealed: true, Destinations: []DestinationReceipt{{Label: "one", OriginalID: "private-event", ReceiverID: "private-event", Complete: true, Received: []ReceivedSpan{{start, end}}}}}, readerErr
	})
	_, err := e.DestinationReservations(nil, time.Hour)
	require.ErrorIs(t, err, ErrShowEvidencePending)
	_, err = e.DestinationReservations(observer, 0)
	require.ErrorIs(t, err, ErrShowEvidencePending)
	_, err = (&Store{}).DestinationReservations(observer, time.Hour)
	require.Error(t, err)
	e.now = func() time.Time { return end }
	bookings, err := e.DestinationReservations(observer, time.Hour)
	require.NoError(t, err)
	show.Level.ReadAt = end.Add(-time.Hour)
	setShow()
	require.ErrorIs(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bookings.Reserve(ctx, tx, ref, f.Caller{UserID: e.lot.Scope.PayerUserID}, show, start, start)
	}), ErrShowEvidencePending)
	show.Level.ReadAt = start
	setShow()
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return bookings.Reserve(ctx, tx, ref, f.Caller{UserID: e.lot.Scope.PayerUserID}, show, start, start)
	}))
	show.PurchaseID = e.lot.ID
	show.LiveAt, show.EndedAt, show.State = &start, &end, d.ShowStateEnded
	show.Stream = &d.ShowStream{ProviderStreamID: new("instance"), Destinations: []d.StreamDestination{{Label: "one"}}, Measurement: "complete"}
	setShow()
	require.ErrorIs(t, bookings.ResolveEnded(ctx, ref), errRail)
	_, err = e.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.Error(t, err)
	readerErr = nil
	require.NoError(t, bookings.ResolveEnded(ctx, ref))
	readerErr = errRail // An already delivered show needs no new provider read.
	require.NoError(t, bookings.ResolveEnded(ctx, ref))
	quote, err := e.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.NoError(t, err)
	require.EqualValues(t, 5600, quote.RefundCents)
}
