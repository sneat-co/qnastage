package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

type testedServiceFunding struct {
	db        dal.TransactionCoordinator
	original  p.DirectChargeFundingRequest
	checks    int
	intercept func(int) error
}

func (a *testedServiceFunding) WithTestServiceFunding(ctx context.Context, q p.DirectChargeFundingRequest, use func(context.Context, dal.ReadwriteTransaction) error) error {
	if q != a.original {
		return p.ErrDirectChargeFundingUnavailable
	}
	a.checks++
	if a.intercept != nil {
		if err := a.intercept(a.checks); err != nil {
			return err
		}
	}
	return a.db.RunReadwriteTransaction(ctx, use)
}

func individualVideo(t *testing.T) (*videoEnv, *testedServiceFunding) {
	t.Helper()
	v := newVideoEnv(t)
	v.f.unpaidVideoSpaces = nil
	v.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, show dal4askstage.ShowRef, uid string) (RoomMemberAccess, error) {
		if show != v.show || uid != organiser.UserID {
			return RoomMemberAccess{}, nil
		}
		return RoomMemberAccess{Member: true, ContactID: "current_admin", Admin: true}, nil
	})
	terms := dbo4askstage.ShowTerms{Version: "terms-v1", RefundTerms: "full_before_live", By: "original_buyer", At: v.clock.now()}
	level := *v.stored().Level
	level.PriceMinor, level.Currency = 1900, "EUR"
	charge := dbo4askstage.ShowCharge{ID: "dc_original", State: "paid", LastSeq: 1}
	require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, dal4askstage.NewShowKey(v.show), set(terms, "terms"), set(charge, "charge"), set(level, "level"))
	}))
	a := &testedServiceFunding{db: v.db, original: p.DirectChargeFundingRequest{ChargeID: charge.ID, Consumer: SingleShowChargeConsumer, ProductKey: "show:" + string(v.show.SpaceID) + ":" + v.show.ShowID + ":pay", SpaceID: string(v.show.SpaceID), PayerUserID: terms.By, Currency: "EUR", Amount: 1900}}
	v.f.singleShowLifecycle = &TestSingleShowLifecycle{SpaceID: v.show.SpaceID, Funding: a}
	return v, a
}

func TestIndividualPaidShowStartsAndRechecksOriginalBeforeStreaming(t *testing.T) {
	v, a := individualVideo(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, Caller{UserID: "stranger"}, v.req())
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Zero(t, a.checks)
	_, err = v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	require.Equal(t, 2, a.checks)
	require.Equal(t, dbo4askstage.ShowStateLive, v.stored().State)
	require.Len(t, v.stream.starts, 1)
	a.intercept = func(int) error { return p.ErrDirectChargeFundingRestricted }
	err = v.f.SyncVideoStream(ctx, v.show)
	require.ErrorIs(t, err, p.ErrDirectChargeFundingRestricted)
	require.Equal(t, 1, v.stream.stops)
}

func TestIndividualPaidShowBlocksNewDispatchOnInvalidOrChangedFunding(t *testing.T) {
	for _, mode := range []string{"wrong space", "unknown payer", "funding changed", "funding lost before stream", "withdrawn authorization"} {
		t.Run(mode, func(t *testing.T) {
			v, a := individualVideo(t)
			switch mode {
			case "wrong space":
				v.f.singleShowLifecycle.SpaceID = "other"
			case "unknown payer":
				a.original.PayerUserID = "different"
			case "funding changed":
				a.intercept = func(int) error {
					return v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
						return write(ctx, tx, dal4askstage.NewShowKey(v.show), set("another_original", "charge", "id"))
					})
				}
			case "funding lost before stream":
				a.intercept = func(check int) error {
					if check == 2 {
						return p.ErrDirectChargeFundingRestricted
					}
					return nil
				}
			case "withdrawn authorization":
				a.intercept = func(int) error {
					v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
						return RoomMemberAccess{}, nil
					})
					return nil
				}
			}
			_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.Error(t, err)
			require.Empty(t, v.stream.starts)
			if mode != "funding lost before stream" {
				require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State)
			}
		})
	}
}

type testedServiceCancellation struct {
	funding *testedServiceFunding
	fail    bool
	saved   map[string]p.DirectChargeCancelRequest
}

func (a *testedServiceCancellation) DeclareTestServiceCancellation(ctx context.Context, q p.DirectChargeFundingRequest, r p.DirectChargeCancelRequest, commit func(context.Context, dal.ReadwriteTransaction) error) error {
	if a.fail {
		return errFault
	}
	if q != a.funding.original {
		return p.ErrDirectChargeFundingUnavailable
	}
	if prior, ok := a.saved[q.ChargeID]; ok && prior != r {
		return ErrInvalidState
	}
	if err := a.funding.db.RunReadwriteTransaction(ctx, commit); err != nil {
		return err
	}
	a.saved[q.ChargeID] = r
	return nil
}

func TestIndividualPaidCancellationSurvivesOutageAndRetry(t *testing.T) {
	v, a := individualVideo(t)
	d := &testedServiceCancellation{funding: a, fail: true, saved: make(map[string]p.DirectChargeCancelRequest)}
	v.f.singleShowLifecycle.Cancellation = d
	ctx := t.Context()
	_, err := v.f.CancelShow(ctx, Caller{UserID: "stranger"}, v.req().ShowRequest)
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Empty(t, d.saved)
	require.Nil(t, v.stored().Refund)
	_, err = v.f.CancelShow(ctx, organiser, v.req().ShowRequest)
	require.ErrorIs(t, err, errFault)
	s := v.stored()
	require.Equal(t, dbo4askstage.ShowStateCancelled, s.State)
	require.Equal(t, "paid", s.Charge.State)
	require.NotNil(t, s.SweepAt)
	require.Equal(t, "toDeclare", s.Refund.State)
	require.Equal(t, CancelReasonCancelledBeforeLive, s.Refund.Reason)
	at := s.Refund.At
	d.fail = false
	_, err = v.f.sweepShow(ctx, v.show, s.State)
	require.NoError(t, err)
	require.Nil(t, v.stored().SweepAt)
	require.Equal(t, "declared", v.stored().Refund.State)
	require.Equal(t, at, v.stored().Refund.At)
	require.Equal(t, p.DirectChargeCancelRequest{Key: "askstage:cancel", Reason: CancelReasonCancelledBeforeLive}, d.saved[a.original.ChargeID])
	d.fail = true
	_, err = v.f.CancelShow(ctx, organiser, v.req().ShowRequest)
	require.NoError(t, err)
	require.Len(t, d.saved, 1)
}

func TestIndividualPaidDueShowCancelsOrEndsAndCounts(t *testing.T) {
	for _, live := range []bool{false, true} {
		t.Run(map[bool]string{false: "never started", true: "forgotten End"}[live], func(t *testing.T) {
			v, a := individualVideo(t)
			d := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
			v.f.singleShowLifecycle.Cancellation = d
			ctx := t.Context()
			if live {
				v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{decision: SingleShowDelivered}
				_, err := v.f.StartVideoShow(ctx, organiser, v.req())
				require.NoError(t, err)
				_, err = v.f.CancelShow(ctx, organiser, v.req().ShowRequest)
				require.ErrorIs(t, err, ErrInvalidState)
			}
			s := v.stored()
			v.clock.t = s.SweepAt.Add(time.Second)
			_, err := v.f.sweepShow(ctx, v.show, s.State)
			require.NoError(t, err)
			if !live {
				require.Equal(t, CancelReasonNoStart, v.stored().Refund.Reason)
				require.Len(t, d.saved, 1)
				return
			}
			s = v.stored()
			require.Equal(t, dbo4askstage.ShowStateEnded, s.State)
			require.Positive(t, v.stream.stops)
			v.clock.t = s.SweepAt.Add(time.Second)
			_, err = v.f.sweepShow(ctx, v.show, s.State)
			require.NoError(t, err)
			require.NotNil(t, v.stored().Usage)
			require.Empty(t, d.saved)
		})
	}
}

type testIndividualMeasurement struct {
	decision SingleShowDelivery
	err      error
}

func (m testIndividualMeasurement) SingleShowDelivery(_ context.Context, _ dal.ReadTransaction, _ dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) (SingleShowMeasurement, error) {
	fact := SingleShowMeasurement{Decision: m.decision, Intervals: []dbo4askstage.StreamInterval{}, Quality: "complete"}
	if m.decision == SingleShowMeasurementIncomplete {
		fact.Quality = "incomplete"
	}
	if m.decision == SingleShowDelivered {
		end := s.LiveAt.Add(10 * time.Minute)
		fact.Intervals = []dbo4askstage.StreamInterval{{Start: *s.LiveAt, Stop: &end}}
	}
	return fact, m.err
}

func TestIndividualPaidEndedDeliveryResolvesCountAndRefundOnce(t *testing.T) {
	for _, tc := range []struct {
		name     string
		previous int
		decision SingleShowDelivery
		result   string
		after    int
	}{
		{"ten minutes", 0, SingleShowDelivered, "", 0},
		{"first in space", 0, SingleShowUndelivered, "declared", 1},
		{"last allowance", 1, SingleShowUndelivered, "declared", 2},
		{"above cap", 2, SingleShowUndelivered, "toOperator", 2},
		{"incomplete", 0, SingleShowMeasurementIncomplete, "toOperator", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, a := individualVideo(t)
			d := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
			v.f.singleShowLifecycle.Cancellation = d
			v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{err: errFault}
			ctx := t.Context()
			_, err := v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			v.clock.t = v.clock.t.Add(12 * time.Minute)
			_, err = v.f.EndShow(ctx, organiser, v.show)
			require.NoError(t, err)
			v.clock.t = v.stored().SweepAt.Add(time.Second)
			// A public count can race the worker; it must preserve the monetary work.
			_, err = v.f.CountUsage(ctx, v.show)
			require.NoError(t, err)
			require.NotNil(t, v.stored().SweepAt)
			_, err = v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
			require.ErrorIs(t, err, errFault)
			require.Nil(t, v.stored().Refund)
			v.clock.t = v.stored().SweepAt.Add(time.Second)
			month := v.clock.t.UTC().Format("2006-01")
			old := v.clock.t.UTC().AddDate(-2, 0, 0).Format("2006-01")
			key := dal4askstage.NewSpaceRecordKey(v.show.SpaceID)
			v.setRecord(key, &dbo4askstage.SpaceDbo{AutoRefunds: map[string]int{month: tc.previous, old: 1}})
			v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{decision: tc.decision}
			d.fail = tc.result == "declared"
			_, err = v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
			if d.fail {
				require.ErrorIs(t, err, errFault)
				require.Equal(t, "toDeclare", v.stored().Refund.State)
				at := v.stored().Refund.At
				v.clock.t = v.stored().SweepAt.Add(time.Second)
				d.fail = false
				_, err = v.f.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
				require.NoError(t, err)
				require.Equal(t, at, v.stored().Refund.At)
			} else {
				require.NoError(t, err)
			}
			require.Nil(t, v.stored().SweepAt)
			require.NotNil(t, v.stored().Usage)
			if tc.result == "" {
				require.Nil(t, v.stored().Refund)
			} else {
				require.Equal(t, tc.result, v.stored().Refund.State)
				require.Equal(t, "not_delivered", v.stored().Refund.Reason)
			}
			require.NoError(t, v.f.resolveIndividualDelivery(ctx, v.show))
			saved := readRecord[dbo4askstage.SpaceDbo](t, v.db, key).AutoRefunds
			require.Equal(t, tc.after, saved[month])
			if tc.result == "declared" {
				require.NotContains(t, saved, old)
				require.Equal(t, p.DirectChargeCancelRequest{Key: "askstage:cancel", Reason: "not_delivered"}, d.saved[a.original.ChargeID])
			} else {
				require.Empty(t, d.saved)
			}
		})
	}
}
