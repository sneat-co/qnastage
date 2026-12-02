package facade4qnastage

import (
	"context"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/stretchr/testify/require"
)

func workerPaid(t *testing.T) (*paidShowFixture, *SingleShowFeedback, p.DirectChargeFeedbackEvent) {
	t.Helper()
	v, original := originalShowPayment(t)
	h, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
	require.NoError(t, err)
	e := p.DirectChargeFeedbackEvent{ID: original.EventID, Kind: "paid", Route: p.DirectChargeFeedbackRoute{ChargeID: original.ChargeID, Consumer: original.Consumer, SpaceID: original.SpaceID, ProductKey: original.ProductKey, Mode: p.DirectChargeTestMode, Seq: 1}, Payload: []byte(`{"p":1,"amount":1900,"currency":"EUR"}`)}
	e.Summary.State, e.Summary.Paid = "paid", 1900
	return v, h, e
}

func expiryEvent(e p.DirectChargeFeedbackEvent) p.DirectChargeFeedbackEvent {
	e.Kind, e.Payload = "checkout_expired", []byte("{}")
	e.Summary.State, e.Summary.Paid = "lapsed", 0
	return e
}

func TestSingleShowFeedbackExpiryThenPayment(t *testing.T) {
	v, h, e := workerPaid(t)
	expiry := expiryEvent(e)
	for range 2 {
		got, err := h.HandleDirectChargeEvent(t.Context(), expiry)
		require.NoError(t, err)
		require.Equal(t, "accepted", got)
		require.Equal(t, "expired", v.readShow().Charge.State)
		require.Equal(t, int64(1), v.readShow().Charge.LastSeq)
	}
	e.Route.Seq = 2
	e.ID = fmt.Sprintf("%s:2", e.Route.ChargeID)
	got, err := h.DecideDirectChargePaid(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, p.DirectChargePaidDecision{Answer: "accepted"}, got)
	done := v.readShow()
	require.Equal(t, dbo4qnastage.ShowStateScheduled, done.State)
	require.Equal(t, int64(2), done.Charge.LastSeq)
	_, err = h.HandleDirectChargeEvent(t.Context(), expiry)
	require.NoError(t, err)
	require.Equal(t, done.Charge, v.readShow().Charge)
	expiry.Route.Seq = 3
	expiry.ID = expiry.Route.ChargeID + ":3"
	_, err = h.HandleDirectChargeEvent(t.Context(), expiry)
	require.Error(t, err)
}

func TestSingleShowFeedbackFrozenPayment(t *testing.T) {
	v, h, e := workerPaid(t)
	v.clock.t = friStart.Add(24 * time.Hour)
	for range 2 {
		result, err := h.DecideDirectChargePaid(t.Context(), e)
		require.NoError(t, err)
		require.Equal(t, p.DirectChargePaidDecision{Answer: "refund_owed", Cancel: &p.DirectChargeCancelRequest{Key: "qnastage:cancel", Reason: "no_start"}}, result)
	}
}

func TestSingleShowFeedbackInvalidPackets(t *testing.T) {
	v, h, base := workerPaid(t)
	before := raw(t, v.db, dal4qnastage.NewShowKey(v.show))
	for _, change := range []func(*p.DirectChargeFeedbackEvent){
		func(e *p.DirectChargeFeedbackEvent) { e.Kind = "resync" }, func(e *p.DirectChargeFeedbackEvent) { e.Route.Mode = "live" },
		func(e *p.DirectChargeFeedbackEvent) { e.Route.SpaceID = "somewhere" }, func(e *p.DirectChargeFeedbackEvent) { e.Route.ProductKey += "x" },
		func(e *p.DirectChargeFeedbackEvent) { e.Summary.Returned = 3000 }, func(e *p.DirectChargeFeedbackEvent) { e.Summary.Owed = -1 },
		func(e *p.DirectChargeFeedbackEvent) { e.Summary.Paid = 1899 }, func(e *p.DirectChargeFeedbackEvent) { e.Summary.State = "lapsed" },
		func(e *p.DirectChargeFeedbackEvent) { e.Payload = []byte(`{"amount":1900,"p":0,"currency":"EUR"}`) },
		func(e *p.DirectChargeFeedbackEvent) { e.Payload = []byte(`{"amount":1900,"p":1,"currency":"USD"}`) },
		func(e *p.DirectChargeFeedbackEvent) {
			e.Payload = []byte(`{"amount":1900,"p":1,"currency":"EUR","surprise":true}`)
		},
		func(e *p.DirectChargeFeedbackEvent) { e.Payload = []byte(`{} {}`) },
	} {
		e := base
		change(&e)
		r, err := h.DecideDirectChargePaid(t.Context(), e)
		require.Error(t, err)
		require.Equal(t, "retry_later", r.Answer)
	}
	for _, change := range []func(*p.DirectChargeFeedbackEvent){
		func(e *p.DirectChargeFeedbackEvent) { e.Kind = "paid" }, func(e *p.DirectChargeFeedbackEvent) { e.Kind = "resync" },
		func(e *p.DirectChargeFeedbackEvent) { e.Kind = "service_cancelled" }, func(e *p.DirectChargeFeedbackEvent) { e.Kind = "full_return_reversed" },
		func(e *p.DirectChargeFeedbackEvent) { e.Summary.State = "paid" }, func(e *p.DirectChargeFeedbackEvent) { e.Payload = []byte("null") },
		func(e *p.DirectChargeFeedbackEvent) { e.Payload = []byte(`{"p":1}`) }, func(e *p.DirectChargeFeedbackEvent) { e.Route.Seq = 0 },
		func(e *p.DirectChargeFeedbackEvent) { e.Route.Seq = 2; e.ID = e.Route.ChargeID + ":2" },
		func(e *p.DirectChargeFeedbackEvent) { e.Route.ChargeID = "other"; e.ID = "other:1" },
		func(e *p.DirectChargeFeedbackEvent) { e.Route.ProductKey = "show:" + e.Route.SpaceID + ":missing:pay" },
	} {
		e := expiryEvent(base)
		change(&e)
		r, err := h.HandleDirectChargeEvent(t.Context(), e)
		require.Error(t, err)
		require.Equal(t, "retry_later", r)
	}
	require.Equal(t, before, raw(t, v.db, dal4qnastage.NewShowKey(v.show)))
	require.Nil(t, h.facade.singleShowCheckout)
	v.f.showEntries = nil
	_, err := v.f.TestSingleShowFeedback(v.show.SpaceID)
	require.Error(t, err)
}

func TestSingleShowExpiryDoesNotReopenCancelledShow(t *testing.T) {
	v, h, e := workerPaid(t)
	s := v.readShow()
	s.State = dbo4qnastage.ShowStateCancelled
	s.Charge.State = "cancelled"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	expiry := expiryEvent(e)
	expiry.Summary.State = "exhausted"
	result, err := h.HandleDirectChargeEvent(t.Context(), expiry)
	require.NoError(t, err)
	require.Equal(t, "accepted", result)
	got := v.readShow()
	require.Equal(t, s.State, got.State)
	require.Equal(t, s.Charge.State, got.Charge.State)
	require.Equal(t, int64(1), got.Charge.LastSeq)
}

// An expired provider session cannot acknowledge an original whose product
// document has disappeared. The native worker retains the event for retry.
func TestSingleShowExpiryMissingOriginal(t *testing.T) {
	v, h, base := workerPaid(t)
	err := v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4qnastage.NewShowKey(v.show))
	})
	require.NoError(t, err)
	answer, err := h.HandleDirectChargeEvent(t.Context(), expiryEvent(base))
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Equal(t, "retry_later", answer)
}

func TestPaidFeedbackRejectsForeignSpaceWithoutConsumingSequence(t *testing.T) {
	v, handler, event := workerPaid(t)
	foreign, err := v.f.TestSingleShowFeedback("spaceother")
	require.NoError(t, err)
	answer, err := foreign.DecideDirectChargePaid(t.Context(), event)
	require.Error(t, err)
	require.Equal(t, "retry_later", answer.Answer)
	require.Zero(t, v.readShow().Charge.LastSeq)

	for range 2 {
		answer, err = handler.DecideDirectChargePaid(t.Context(), event)
		require.NoError(t, err)
		require.Equal(t, "accepted", answer.Answer)
		require.Equal(t, int64(1), v.readShow().Charge.LastSeq)
	}
}
