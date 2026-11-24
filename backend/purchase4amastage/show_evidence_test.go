package purchase4amastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	d "github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestRecordedAudienceBandsAndSources(t *testing.T) {
	at := time.Now().UTC()
	level := &d.ShowLevel{Kind: d.LevelVideo, Source: "read", ReadAt: at}
	show := &d.ShowDbo{Level: level, Channel: &d.ShowChannel{Platform: "youtube", Handle: "@pilot"}}
	read := func() (string, error) {
		return (RecordedShowEvidence{MaxAudienceAge: time.Hour}).AudienceTier(t.Context(), nil, dal4amastage.ShowRef{}, show)
	}
	audienceBands := [...]struct {
		minimum int64
		label   string
		tier    string
	}{
		{0, "up to 999", "0"},
		{1_000, "1,000–9,999", "1"},
		{10_000, "10,000–99,999", "2"},
		{100_000, "100,000–999,999", "3"},
		{1_000_000, "1,000,000–9,999,999", "4"},
		{10_000_000, "10,000,000+", "5"},
	}

	for i, band := range audienceBands {
		counts := []int64{band.minimum}
		if i+1 < len(audienceBands) {
			counts = append(counts, audienceBands[i+1].minimum-1)
		}
		for _, n := range counts {
			level.Subscribers, level.Band = &n, band.label
			tier, err := read()
			require.NoError(t, err)
			require.Equal(t, band.tier, tier)
		}
	}
	level.Subscribers = nil
	_, err := read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	level.Subscribers = new(int64(10_000_000))
	actor := "operator"
	show.Channel.Platform = "twitch"
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	level.Source = "confirmed"
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	level.ConfirmedAt, level.ConfirmedBy = &at, &actor
	_, err = read()
	require.NoError(t, err)
	level.Band = "up to 999"
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	level.Subscribers = new(int64(-1))
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	level.Source = ""
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
	show.Channel = nil
	_, err = read()
	require.ErrorIs(t, err, ErrShowEvidencePending)
}

func TestDeliveryUsesOnlyConfirmedBroadcastTime(t *testing.T) {
	start := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	at := func(m int) *time.Time { v := start.Add(time.Duration(m) * time.Minute); return &v }
	closed := func(from, to int) d.StreamInterval { return d.StreamInterval{Start: *at(from), Stop: at(to)} }
	for _, tc := range []struct {
		name               string
		intervals          []d.StreamInterval
		measurement        string
		delivered, pending bool
	}{
		{"overlap on two destinations", []d.StreamInterval{closed(4, 9), closed(0, 6)}, "complete", false, false},
		{"out of order restart at threshold", []d.StreamInterval{closed(20, 25), closed(0, 5)}, "complete", true, false},
		{"missing stop ends at last confirmation", []d.StreamInterval{{Start: start, ConfirmedAt: at(9)}}, "complete", false, false},
		{"short incomplete reading", []d.StreamInterval{closed(0, 9)}, "incomplete", false, true},
		{"enough confirmed despite later gaps", []d.StreamInterval{closed(0, 10)}, "incomplete", true, false},
		{"open without confirmation", []d.StreamInterval{{Start: start}}, "complete", false, true},
		{"impossible confirmation", []d.StreamInterval{{Start: start, Stop: at(2), ConfirmedAt: at(3)}}, "complete", false, true},
		{"after end", []d.StreamInterval{closed(0, 40)}, "complete", false, true},
		{"before start", []d.StreamInterval{closed(-1, 10)}, "complete", false, true},
		{"reversed", []d.StreamInterval{closed(3, 1)}, "complete", false, true},
		{"absent readings", nil, "complete", false, true},
		{"no observed delivery", []d.StreamInterval{}, "complete", false, false},
		{"too many intervals", make([]d.StreamInterval, 51), "complete", false, true},
		{"malformed later interval", []d.StreamInterval{closed(0, 10), closed(9, 8)}, "complete", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			show := &d.ShowDbo{Level: &d.ShowLevel{Kind: d.LevelVideo}, State: d.ShowStateEnded, LiveAt: &start, EndedAt: at(30), Stream: &d.ShowStream{Intervals: tc.intervals, Measurement: tc.measurement}}
			got, err := measuredDelivery(show)
			if tc.pending {
				require.ErrorIs(t, err, ErrShowEvidencePending)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.delivered, got)
		})
	}
}

func TestRecordedDeliverySettlesPartiallyUsedPack(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	// Simulate the independent destination observer completing after End.
	final := false
	observerErr := errors.New("destination has not finalized")
	evidence := RecordedShowEvidence{Now: func() time.Time { return e.now().Add(30 * time.Minute) }, MaxAudienceAge: time.Hour, VerifyFinalMeasurement: func(_ context.Context, tx dal.ReadTransaction, ref dal4amastage.ShowRef, snapshot *d.ShowDbo) error {
		require.Equal(t, d.ShowStateEnded, snapshot.State)
		require.Len(t, snapshot.Stream.Intervals, 1)
		require.NotNil(t, tx)
		require.Equal(t, "spaceabc", string(ref.SpaceID))
		if !final {
			return observerErr
		}
		return nil
	}}
	bookings, err := e.ShowReservations(evidence)
	require.NoError(t, err)
	ctx := t.Context()
	start := e.now()
	end := start.Add(30 * time.Minute)
	minutes := func(n int) *time.Time { v := start.Add(time.Duration(n) * time.Minute); return &v }
	ref := dal4amastage.ShowRef{SpaceID: "spaceabc"}
	caller := f.Caller{UserID: e.lot.Scope.PayerUserID}
	var show *d.ShowDbo
	save := func() {
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(ref), show))
		}))
	}
	for _, id := range []string{"one", "two", "three", "short"} {
		ref.ShowID = id
		show = &d.ShowDbo{State: d.ShowStatePlanning, Level: &d.ShowLevel{Kind: d.LevelVideo, Source: "read", ReadAt: start, Band: "Up to 999", Subscribers: new(int64(250))}, Channel: &d.ShowChannel{Platform: "youtube", Handle: "@channel-" + id}}
		save()
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			rec := record.NewRecordWithData(dal4amastage.NewShowKey(ref), new(d.ShowDbo))
			if err := tx.Get(ctx, rec); err != nil {
				return err
			}
			return bookings.Reserve(ctx, tx, ref, caller, rec.Data().(*d.ShowDbo), start, start)
		}))
		require.NoError(t, e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(ref), show))
		}))
		require.Equal(t, e.lot.ID, show.PurchaseID)
		show.State, show.LiveAt, show.EndedAt = d.ShowStateEnded, &start, &end
		save()
		require.ErrorIs(t, bookings.ResolveEnded(ctx, ref), ErrShowEvidencePending)
		n := 10
		if id == "short" {
			n = 9
		}
		show.Stream = &d.ShowStream{Measurement: "complete", Intervals: []d.StreamInterval{{Start: start, Stop: minutes(n)}}}
		save()
		final = false
		require.ErrorIs(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := (RecordedShowEvidence{}).Delivered(ctx, tx, ref)
			return err
		}), ErrShowEvidencePending)
		require.ErrorIs(t, bookings.ResolveEnded(ctx, ref), observerErr)
		final = true
		require.NoError(t, bookings.ResolveEnded(ctx, ref))
		require.NoError(t, bookings.ResolveEnded(ctx, ref))
	}
	quote, err := e.Quote(ctx, e.lot.Scope, e.lot.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1800, quote.RefundCents)
	for range 2 {
		_, err = e.Confirm(ctx, e.lot.Scope, e.lot.ID, "return", quote.Revision)
		require.NoError(t, err)
	}
	require.EqualValues(t, 1800, e.wallet)
	ref.ShowID = "absent"
	err = e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, e := (RecordedShowEvidence{}).Delivered(ctx, tx, ref)
		return e
	})
	require.True(t, record.IsNotFound(err))
}

func TestRecordedEvidenceRejectsFutureFacts(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	now := e.now()
	ahead := now.Add(time.Second)
	r := RecordedShowEvidence{MaxAudienceAge: time.Hour, Now: func() time.Time { return now }}
	show := &d.ShowDbo{State: d.ShowStateEnded, LiveAt: &now, EndedAt: &ahead, Channel: &d.ShowChannel{Platform: "youtube", Handle: "@pilot"}, Level: &d.ShowLevel{Kind: d.LevelVideo, Source: "read", Subscribers: new(int64(999)), Band: "Up to 999", ReadAt: ahead}}
	ref := dal4amastage.ShowRef{SpaceID: "spaceabc", ShowID: "future"}
	_, err := r.AudienceTier(t.Context(), nil, ref, show)
	require.ErrorIs(t, err, ErrShowEvidencePending)
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(ref), show))
	}))
	err = e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := r.Delivered(ctx, tx, ref)
		return err
	})
	require.ErrorIs(t, err, ErrShowEvidencePending)
}

func TestMeasurementRequiresEndedVideo(t *testing.T) {
	_, err := measuredDelivery(&d.ShowDbo{})
	require.ErrorIs(t, err, ErrShowEvidencePending)
}

func TestUnverifiedRedemptionPreservesAllPurchasedShows(t *testing.T) {
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	stamp := at.Add(-time.Hour)
	level := &d.ShowLevel{Kind: d.LevelVideo, Source: "confirmed", ConfirmedBy: new("operator"), ConfirmedAt: &stamp, Band: "up to 999", Subscribers: new(int64(10))}
	show := &d.ShowDbo{Level: level, Channel: &d.ShowChannel{Platform: "youtube", Handle: "@pilot"}}
	c := newStoreCase(t)
	e := RecordedShowEvidence{Now: func() time.Time { return at }, MaxAudienceAge: time.Hour}
	b := bookings{c.Store, e}
	_, err := b.ReadForPublish(t.Context(), nil, dal4amastage.ShowRef{SpaceID: "spacealpha", ShowID: "show"}, f.Caller{UserID: "payerA"}, show)
	require.ErrorIs(t, err, ErrShowEvidencePending)
	require.ErrorIs(t, err, s.ErrRedemptionAudienceUnverified)
}
