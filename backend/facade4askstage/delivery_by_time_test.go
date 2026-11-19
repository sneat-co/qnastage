package facade4askstage

import (
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

// AC paid-none-show-delivered (askstage-video-without-stream): a paid show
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
		_, err = v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
		require.NoError(t, err)
		if tc.delivered {
			require.Nil(t, v.stored().Refund)
		} else {
			require.Equal(t, "not_delivered", v.stored().Refund.Reason)
		}
	}
}

// AC paid-demo-delivery and the delivery-by-time rule.
func TestAC_PaidDemoDelivery(t *testing.T) {
	at := time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)
	ended := func(d time.Duration) *time.Time { e := at.Add(d); return &e }
	demo := &dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}, LiveAt: &at, Stream: &dbo4askstage.ShowStream{Mode: dbo4askstage.StreamModeRTMP}}
	none := &dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}, LiveAt: &at, Stream: &dbo4askstage.ShowStream{Mode: dbo4askstage.StreamModeNone}}
	for _, tc := range []struct {
		s    *dbo4askstage.ShowDbo
		live time.Duration
		want SingleShowDelivery
	}{
		{demo, 2 * time.Minute, SingleShowDelivered}, {demo, 9*time.Minute + 55*time.Second, SingleShowDelivered},
		{demo, 119 * time.Second, SingleShowUndelivered}, {none, 10 * time.Minute, SingleShowDelivered}, {none, 6 * time.Minute, SingleShowUndelivered},
	} {
		tc.s.EndedAt = ended(tc.live)
		got, byTime := deliveredByTime(tc.s)
		require.True(t, byTime)
		require.Equal(t, tc.want, got, tc.live)
	}
	never := &dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}}
	got, _ := deliveredByTime(never)
	require.Equal(t, SingleShowUndelivered, got)
	_, byTime := deliveredByTime(&dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}, Stream: &dbo4askstage.ShowStream{Mode: dbo4askstage.StreamModeRTMP}})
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
