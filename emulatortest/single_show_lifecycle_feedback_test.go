//go:build emulator && directcharge_preparation

package emulatortest

import (
	"context"
	"fmt"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/stretchr/testify/require"
)

type lifecycleCalendar struct{ prepCalendar }

func (c lifecycleCalendar) ShowEntryForPayment(ctx context.Context, tx dal.ReadwriteTransaction, ref dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return c.ShowEntryBrief(ctx, tx, ref)
}

// The synthetic worker supplies prequalified Paymentus events. The organizer,
// original charge preparation, publications, receipt, and cold restarts use
// the real registered product entry and the Firestore transaction adapter.
func TestPhysicalOriginalCancellationAndReversalAfterRestart(t *testing.T) {
	x := newPrepFixture(t)
	q := x.quote()
	r := x.call("open_single_show_checkout", prepBearer, prepBody(q))
	require.Equal(t, 200, r.Code, r.Body.String())
	ctx := t.Context()
	receiver := func() *f.SingleShowFeedback {
		client := x.newClient()
		ck := &prepObservedDB{DB: dalgo2firestore.NewDatabase(prepProject, client), client: client, charge: x.charge}
		options := x.options
		options.ShowEntries = lifecycleCalendar{prepCalendar{db: ck}}
		rt := f.NewFacade(ck, options)
		h, err := rt.TestSingleShowFeedback(prepSpace)
		require.NoError(t, err)
		return h
	}
	e := p.DirectChargeFeedbackEvent{ID: x.charge + ":1", Kind: "paid", Route: p.DirectChargeFeedbackRoute{Mode: p.DirectChargeTestMode, Consumer: f.SingleShowChargeConsumer, ChargeID: x.charge, SpaceID: string(prepSpace), ProductKey: "show:" + string(prepSpace) + ":" + x.show.ShowID + ":pay", Seq: 1}}
	e.Summary.Paid, e.Summary.State = int64(q.PriceCents), "paid"
	e.Payload = []byte(fmt.Sprintf(`{"p":1,"amount":%d,"currency":"EUR"}`, q.PriceCents))
	decision, err := receiver().DecideDirectChargePaid(ctx, e)
	require.NoError(t, err)
	require.Equal(t, "accepted", decision.Answer)
	require.Equal(t, dbo4qnastage.ShowStateScheduled, x.readShow().State)
	e.Kind, e.ID, e.Route.Seq = p.DirectChargeServiceCancelled, x.charge+":2", 2
	e.Summary.Returned = e.Summary.Paid
	e.Payload = []byte(fmt.Sprintf(`{"p":1,"episode":1,"byRefunds":%d,"byDisputes":0}`, q.PriceCents))
	for range 2 {
		answer, err := receiver().HandleDirectChargeEvent(ctx, e)
		require.NoError(t, err)
		require.Equal(t, "accepted", answer)
		s := x.readShow()
		require.Equal(t, dbo4qnastage.ShowStateCancelled, s.State)
		require.Equal(t, int64(2), s.Charge.LastSeq)
		require.Equal(t, int64(1), s.Charge.CancelEpisode)
		require.Nil(t, s.Refund)
	}
	e.Kind, e.ID, e.Route.Seq = p.DirectChargeFullReturnReversed, x.charge+":3", 3
	e.Summary.Returned = 0
	e.Payload = []byte(`{"p":1,"episode":1,"cancelInForce":false}`)
	answer, err := receiver().HandleDirectChargeEvent(ctx, e)
	require.NoError(t, err)
	require.Equal(t, "accepted", answer)
	s := x.readShow()
	require.Equal(t, dbo4qnastage.ShowStateCancelled, s.State)
	require.Equal(t, int64(3), s.Charge.LastSeq)
	require.Equal(t, int64(1), s.Charge.CancelEpisode)
	require.Nil(t, s.Refund)
	require.Equal(t, 1, x.wire.count())
}
