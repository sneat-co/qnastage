package facade4askstage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

func serviceEvent(q p.DirectChargeFundingRequest, seq, episode int, kind string, cancelInForce bool) p.DirectChargeFeedbackEvent {
	e := p.DirectChargeFeedbackEvent{ID: fmt.Sprintf("%s:%d", q.ChargeID, seq), Kind: kind,
		Route: p.DirectChargeFeedbackRoute{ChargeID: q.ChargeID, Consumer: q.Consumer, Mode: p.DirectChargeTestMode, ProductKey: q.ProductKey, SpaceID: q.SpaceID, Seq: seq}}
	e.Summary.State, e.Summary.Paid = "paid", q.Amount
	if kind == p.DirectChargeFullReturnReversed {
		e.Payload = []byte(fmt.Sprintf(`{"p":1,"episode":%d,"cancelInForce":%t}`, episode, cancelInForce))
	} else {
		e.Summary.Returned = q.Amount
		e.Payload = []byte(fmt.Sprintf(`{"p":1,"episode":%d,"byRefunds":0,"byDisputes":%d}`, episode, q.Amount))
	}
	return e
}

func TestOriginalServiceLifecycleBeforeLiveAndOperatorReversal(t *testing.T) {
	for _, cancelInForce := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelInForce), func(t *testing.T) {
			v, a := individualVideo(t)
			h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
			require.NoError(t, err)
			e := serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false)
			require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State)
			for range 2 {
				answer, err := h.HandleDirectChargeEvent(t.Context(), e)
				require.NoError(t, err)
				require.Equal(t, "accepted", answer)
				require.Equal(t, dbo4askstage.ShowStateCancelled, v.stored().State)
				require.Equal(t, int64(1), v.stored().Charge.CancelEpisode)
			}
			require.True(t, v.claims()[0].Tombstoned)
			require.Nil(t, v.stored().Refund)
			c := readRecord[dbo4askstage.ControlsDbo](t, v.db, dal4askstage.NewControlsKey(v.show))
			require.Equal(t, dbo4askstage.SubmissionsClosed, c.Submissions)
			for _, event := range []p.DirectChargeFeedbackEvent{serviceEvent(a.original, 3, 1, p.DirectChargeFullReturnReversed, cancelInForce), e, serviceEvent(a.original, 4, 2, p.DirectChargeServiceCancelled, false)} {
				answer, err := h.HandleDirectChargeEvent(t.Context(), event)
				require.NoError(t, err)
				require.Equal(t, "accepted", answer)
			}
			require.Equal(t, int64(4), v.stored().Charge.LastSeq)
			require.Equal(t, int64(2), v.stored().Charge.CancelEpisode)
			_, err = v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.Error(t, err)
			require.Empty(t, v.stream.starts)
		})
	}
}

func TestOriginalServiceLifecycleEndsRunningShowAndRecordsAfterEnd(t *testing.T) {
	for _, alreadyEnded := range []bool{false, true} {
		t.Run(fmt.Sprint(alreadyEnded), func(t *testing.T) {
			v, a := individualVideo(t)
			ctx := t.Context()
			h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
			require.NoError(t, err)
			_, err = v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			v.clock.tick()
			if alreadyEnded {
				_, err = v.f.EndShow(ctx, organiser, v.show)
				require.NoError(t, err)
			}
			obs := v.stored().EndedAt
			e := serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false)
			for range 2 {
				answer, err := h.HandleDirectChargeEvent(ctx, e)
				require.NoError(t, err)
				require.Equal(t, "accepted", answer)
			}
			s := v.stored()
			require.Equal(t, dbo4askstage.ShowStateEnded, s.State)
			require.NotNil(t, s.EndedAt)
			if alreadyEnded {
				require.Equal(t, obs, s.EndedAt)
			}
			require.Equal(t, 1, v.stream.stops)
			require.Equal(t, 1, v.room.terminalCalls)
			require.Nil(t, s.Refund)
			v.clock.t = v.clock.t.Add(countWait + time.Second)
			out, err := v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
			require.NoError(t, err)
			require.Equal(t, sweepCounted, out)
			require.NotNil(t, v.stored().Usage)
			require.Nil(t, v.stored().SweepAt)
			require.Nil(t, v.stored().Refund)
			require.Equal(t, 3, a.checks) // Only the start (pre-check, go-live, dispatch) checked funding.
		})
	}
}

func TestOriginalServiceLifecycleRejectsForeignOrOutOfOrder(t *testing.T) {
	for _, name := range []string{"text", "pack", "foreign charge", "wrong space", "sequence gap", "episode gap", "reversal first", "wrong amount", "malformed", "wrong state", "missing show", "cancelled context", "underpaid", "no paid sequence", "unpublished", "already live clock", "missing claim", "wrong returned", "unknown charge"} {
		t.Run(name, func(t *testing.T) {
			v, a := individualVideo(t)
			h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
			require.NoError(t, err)
			e := serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false)
			s := v.stored()
			ctx := t.Context()
			switch name {
			case "text":
				s.Level.Kind = dbo4askstage.LevelText
			case "pack":
				s.PurchaseID = "pack_invoice"
			case "foreign charge":
				s.Charge.ID = "dc_unrelated"
			case "wrong space":
				e.Route.SpaceID = "another"
			case "sequence gap":
				e = serviceEvent(a.original, 3, 1, e.Kind, false)
			case "episode gap":
				e = serviceEvent(a.original, 2, 2, e.Kind, false)
			case "reversal first":
				e = serviceEvent(a.original, 2, 1, p.DirectChargeFullReturnReversed, false)
			case "wrong amount":
				e.Payload = []byte(`{"p":1,"episode":1,"byRefunds":1899,"byDisputes":0}`)
			case "malformed":
				e.Payload = []byte(`{"p":1}`)
			case "wrong state":
				e.Summary.State = "lapsed"
			case "missing show":
				e.Route.ProductKey = "show:" + a.original.SpaceID + ":missing:pay"
			case "cancelled context":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "underpaid":
				e.Summary.Paid--
				e.Summary.Returned--
			case "no paid sequence":
				s.Charge.LastSeq = 0
				e = serviceEvent(a.original, 1, 1, e.Kind, false)
			case "unpublished":
				s.State = dbo4askstage.ShowStatePlanning
			case "already live clock":
				s.LiveAt = &v.clock.t
			case "missing claim":
				s.Code = "unknown"
			case "wrong returned":
				e.Summary.Returned--
			case "unknown charge":
				s.Charge.State = "checkout"
			}
			v.setRecord(dal4askstage.NewShowKey(v.show), s)
			before := raw(t, v.db, dal4askstage.NewShowKey(v.show))
			answer, err := h.HandleDirectChargeEvent(ctx, e)
			require.Error(t, err)
			require.Equal(t, "retry_later", answer)
			require.Equal(t, before, raw(t, v.db, dal4askstage.NewShowKey(v.show)))
		})
	}
}

func TestOriginalLifecycleLateAfterLocalRefundDecision(t *testing.T) {
	v, h, original := workerPaid(t)
	v.clock.t = friStart.Add(24 * time.Hour)
	got, err := h.DecideDirectChargePaid(t.Context(), original)
	require.NoError(t, err)
	require.Equal(t, "refund_owed", got.Answer)
	before := v.readShow()
	e := serviceEvent(p.DirectChargeFundingRequest{ChargeID: original.Route.ChargeID, Consumer: original.Route.Consumer, SpaceID: original.Route.SpaceID, ProductKey: original.Route.ProductKey, Amount: 1900}, 2, 1, p.DirectChargeServiceCancelled, false)
	answer, err := h.HandleDirectChargeEvent(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, "accepted", answer)
	require.Equal(t, before.Refund, v.readShow().Refund)
	got, err = h.DecideDirectChargePaid(t.Context(), original)
	require.NoError(t, err)
	require.Equal(t, "refund_owed", got.Answer)
}

func TestOriginalLifecycleRejectsBrokenPublicClosure(t *testing.T) {
	v, a := individualVideo(t)
	h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
	require.NoError(t, err)
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, err)
	key := dal4askstage.NewControlsKey(v.show)
	require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, key) }))
	_, err = h.HandleDirectChargeEvent(t.Context(), serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false))
	require.Error(t, err)
	require.Equal(t, int64(1), v.stored().Charge.LastSeq)
	require.Zero(t, v.stream.stops)
}

func TestOriginalLifecycleAtomicRollbackAtEveryStoreOperation(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(fmt.Sprint(live), func(t *testing.T) {
			for op := 1; ; op++ {
				v, a := individualVideo(t)
				if live {
					_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
					require.NoError(t, err)
				}
				h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
				require.NoError(t, err)
				k := dal4askstage.NewShowKey(v.show)
				before := raw(t, v.db, k)
				c := dal4askstage.NewControlsKey(v.show)
				control := raw(t, v.db, c)
				fault := &faultyDB{inner: v.db, failAt: op}
				v.f.db = fault
				answer, err := h.HandleDirectChargeEvent(t.Context(), serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false))
				if err == nil {
					require.Greater(t, op, fault.ops)
					require.Equal(t, "accepted", answer)
					break
				}
				require.ErrorIs(t, err, errFault, "operation %d", op)
				require.Equal(t, "retry_later", answer)
				require.Equal(t, before, raw(t, v.db, k))
				require.Equal(t, control, raw(t, v.db, c))
				require.False(t, v.claims()[0].Tombstoned)
				require.Zero(t, v.stream.stops)
			}
		})
	}
}

func TestOriginalLifecycleRejectsBrokenLiveStateAndRetriesTerminalMedia(t *testing.T) {
	for _, problem := range []string{"missing live time", "ended controls", "stream unavailable", "bad event id"} {
		t.Run(problem, func(t *testing.T) {
			v, a := individualVideo(t)
			ctx := t.Context()
			h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
			require.NoError(t, err)
			_, err = v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			e := serviceEvent(a.original, 2, 1, p.DirectChargeServiceCancelled, false)
			switch problem {
			case "missing live time":
				s := v.stored()
				s.LiveAt = nil
				v.setRecord(dal4askstage.NewShowKey(v.show), s)
			case "ended controls":
				k := dal4askstage.NewControlsKey(v.show)
				c := readRecord[dbo4askstage.ControlsDbo](t, v.db, k)
				c.EndedAt = &v.clock.t
				v.setRecord(k, c)
			case "stream unavailable":
				v.stream.err = errFault
			case "bad event id":
				e.ID = "another:2"
			}
			answer, err := h.HandleDirectChargeEvent(ctx, e)
			if problem != "stream unavailable" {
				require.Error(t, err)
				require.Equal(t, "retry_later", answer)
				require.Equal(t, int64(1), v.stored().Charge.LastSeq)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "accepted", answer)
			require.Equal(t, []error{errFault}, v.failed)
			v.clock.t = v.clock.t.Add(countWait + time.Second)
			v.stream.err = nil
			_, err = v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
			require.NoError(t, err)
			require.Equal(t, 2, v.stream.stops)
			require.Nil(t, v.stored().SweepAt)
		})
	}
}
