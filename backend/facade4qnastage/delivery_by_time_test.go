package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/stretchr/testify/require"
)

// AC paid-none-show-delivered (qnastage-video-without-stream): a paid show
// with no stream is delivered after 10 minutes live, without asking the
// destination observer; after 6 minutes it is not delivered.
func TestAC_PaidNoneShowDelivered(t *testing.T) {
	for _, tc := range []struct {
		live      time.Duration
		delivered bool
	}{{15 * time.Minute, true}, {6 * time.Minute, false}} {
		v, a := individualVideo(t)
		d := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
		v.f.singleShowLifecycle.Cancellation = d
		v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{err: errFault} // never asked
		ctx := t.Context()
		req := v.req()
		req.Target = nil
		_, err := v.f.StartVideoShow(ctx, organiser, req)
		require.NoError(t, err)
		v.clock.t = v.clock.t.Add(tc.live)
		_, err = v.f.EndShow(ctx, organiser, v.show)
		require.NoError(t, err)
		v.clock.t = v.stored().SweepAt.Add(time.Second)
		_, err = v.f.sweepShow(ctx, v.show, dbo4qnastage.ShowStateEnded)
		require.NoError(t, err)
		if tc.delivered {
			require.Nil(t, v.stored().Refund)
		} else {
			require.Equal(t, "not_delivered", v.stored().Refund.Reason)
		}
	}
}

// AC paid-demo-delivery and the delivery rule without a destination: a
// demo is delivered once its room was opened (its claim), live or not; a
// no-stream show after 10 minutes live.
func TestAC_PaidDemoDelivery(t *testing.T) {
	at := time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)
	ended := func(d time.Duration) *time.Time { e := at.Add(d); return &e }
	level := &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}
	none := &dbo4qnastage.ShowDbo{Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}, LiveAt: &at, Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeNone}}
	for _, tc := range []struct {
		s    *dbo4qnastage.ShowDbo
		want SingleShowDelivery
	}{
		{&dbo4qnastage.ShowDbo{Level: level, DemoClaimID: "c", LiveAt: &at, EndedAt: ended(time.Minute)}, SingleShowDelivered},
		{&dbo4qnastage.ShowDbo{Level: level, DemoClaimID: "c", EndedAt: ended(0)}, SingleShowDelivered}, // opened, never live
		{&dbo4qnastage.ShowDbo{Level: level}, SingleShowUndelivered},                                    // never opened
	} {
		got, byTime := deliveredByTime(tc.s)
		require.True(t, byTime)
		require.Equal(t, tc.want, got)
	}
	for live, want := range map[time.Duration]SingleShowDelivery{10 * time.Minute: SingleShowDelivered, 6 * time.Minute: SingleShowUndelivered} {
		none.EndedAt = ended(live)
		got, _ := deliveredByTime(none)
		require.Equal(t, want, got, live)
	}
	_, byTime := deliveredByTime(&dbo4qnastage.ShowDbo{Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}, Stream: &dbo4qnastage.ShowStream{Mode: dbo4qnastage.StreamModeRTMP}})
	require.False(t, byTime)
}

// Pack and subscription credits follow the same rule (L39): a pack-funded
// show without a stream is delivered by its live time; the store's
// destination evidence is not read.
func TestPackNoneShowDeliveredByTime(t *testing.T) {
	for _, tc := range []struct {
		live      time.Duration
		delivered bool
	}{{12 * time.Minute, true}, {3 * time.Minute, false}} {
		v := newPaidPlan(t)
		v.publish()
		v.clock.t = friStart
		req := v.req()
		req.Target = nil
		_, err := v.f.StartVideoShow(t.Context(), organiser, req)
		require.NoError(t, err)
		v.store.evidenceErr = errFault
		v.clock.t = v.clock.t.Add(tc.live)
		_, err = v.f.EndShow(t.Context(), organiser, v.show)
		require.NoError(t, err)
		b := v.booking()
		require.Equal(t, !tc.delivered, b.Released)
		require.Zero(t, v.store.evidenceReads)
	}
}

// paidDemo is an individually paid demo, published, its room not opened.
func paidDemo(t *testing.T) (*videoEnv, *testedServiceCancellation) {
	t.Helper()
	v, a := individualVideo(t)
	d := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
	v.f.singleShowLifecycle.Cancellation = d
	v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{err: errFault} // never asked for a demo
	v.f.staffGrants = &holdersFixture{staffFixture: &staffFixture{exists: true}, holders: map[string][]string{}}
	s := v.stored()
	s.Level.Demo = true
	due := friStart.Add(10 * time.Minute)
	s.SweepAt = &due
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	return v, d
}

// AC paid-demo-delivery, end to end: opened and never live is delivered at
// its deadline and never refunded; never opened is refunded when cancelled
// or at its deadline.
func TestAC_PaidDemoDeliveryLifecycle(t *testing.T) {
	ctx := t.Context()
	v, d := paidDemo(t)
	v.clock.t = friStart.Add(-9 * time.Minute)
	require.NoError(t, v.f.openDemoRoom(ctx, Caller{UserID: organiser.UserID, FullSignIn: true}, v.show))
	require.True(t, claimOf(t, v).Paid)
	_, err := v.f.CancelShow(ctx, organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}) // ends, no refund
	require.NoError(t, err)
	require.Equal(t, dbo4qnastage.ShowStateEnded, v.stored().State)
	v.clock.t = v.stored().SweepAt.Add(time.Second)
	_, err = v.f.sweepShow(ctx, v.show, dbo4qnastage.ShowStateEnded)
	require.NoError(t, err)
	require.Nil(t, v.stored().Refund)
	require.Empty(t, d.saved)

	for _, cancel := range []bool{true, false} {
		w, wd := paidDemo(t)
		if cancel {
			_, err = w.f.CancelShow(ctx, organiser, ShowRequest{SpaceID: w.show.SpaceID, ShowID: w.show.ShowID})
		} else {
			w.clock.t = friStart.Add(10 * time.Minute)
			_, err = w.f.sweepShow(ctx, w.show, dbo4qnastage.ShowStateScheduled)
		}
		require.NoError(t, err)
		require.NotNil(t, w.stored().Refund, cancel)
		require.NotEmpty(t, wd.saved, cancel)
	}
}

// Publishing a pack-funded show needs no streamer: it may stream nowhere.
func TestCheckPurchaseCheckoutNeedsNoStreamer(t *testing.T) {
	v := newPaidPlan(t)
	v.f.streamer = nil
	require.NoError(t, v.f.CheckPurchaseCheckout(testShow.SpaceID))
}

// A paid demo whose charge no longer funds it is not opened; a claimed paid
// demo is never refunded by any sweep branch, even with its entry cancelled
// or deleted.
func TestPaidDemoClaimFundingAndNoRefund(t *testing.T) {
	ctx := t.Context()
	v, _ := paidDemo(t)
	v.clock.t = friStart.Add(-5 * time.Minute)
	s := v.stored()
	s.Charge.State = "cancelled"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.Error(t, v.f.openDemoRoom(ctx, Caller{UserID: organiser.UserID, FullSignIn: true}, v.show))
	require.Empty(t, v.stored().DemoClaimID)
	for _, entryGone := range []bool{false, true} {
		w, d := paidDemo(t)
		w.clock.t = friStart.Add(-5 * time.Minute)
		require.NoError(t, w.f.openDemoRoom(ctx, Caller{UserID: organiser.UserID, FullSignIn: true}, w.show))
		if entryGone {
			require.NoError(t, w.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return w.f.showEntries.CancelShowEntryBySystem(ctx, tx, w.show, CancelReasonNoStart)
			}))
		}
		w.clock.t = friStart.Add(10 * time.Minute)
		_, err := w.f.sweepShow(ctx, w.show, dbo4qnastage.ShowStateScheduled)
		require.NoError(t, err)
		require.Equal(t, dbo4qnastage.ShowStateEnded, w.stored().State)
		w.clock.t = w.stored().SweepAt.Add(time.Second)
		_, err = w.f.sweepShow(ctx, w.show, dbo4qnastage.ShowStateEnded)
		require.NoError(t, err)
		require.Nil(t, w.stored().Refund)
		require.Empty(t, d.saved)
		require.NotNil(t, w.stored().Usage)
	}
}
