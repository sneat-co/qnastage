package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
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
	v.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, show dal4qnastage.ShowRef, uid string) (RoomMemberAccess, error) {
		if show != v.show || uid != organiser.UserID {
			return RoomMemberAccess{}, nil
		}
		return RoomMemberAccess{Member: true, ContactID: "current_admin", Admin: true}, nil
	})
	terms := dbo4qnastage.ShowTerms{Version: "terms-v1", RefundTerms: "full_before_live", By: "original_buyer", At: v.clock.now()}
	level := *v.stored().Level
	level.PriceMinor, level.Currency = 1900, "EUR"
	charge := dbo4qnastage.ShowCharge{ID: "dc_original", State: "paid", LastSeq: 1}
	require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return write(ctx, tx, dal4qnastage.NewShowKey(v.show), set(terms, "terms"), set(charge, "charge"), set(level, "level"))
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
	require.Equal(t, 3, a.checks) // pre-check, go-live, dispatch
	require.Equal(t, dbo4qnastage.ShowStateLive, v.stored().State)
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
						return write(ctx, tx, dal4qnastage.NewShowKey(v.show), set("another_original", "charge", "id"))
					})
				}
			case "funding lost before stream":
				a.intercept = func(check int) error {
					if check == 3 { // the dispatch, after the pre-check and go-live
						return p.ErrDirectChargeFundingRestricted
					}
					return nil
				}
			case "withdrawn authorization":
				a.intercept = func(int) error {
					v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
						return RoomMemberAccess{}, nil
					})
					return nil
				}
			}
			_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.Error(t, err)
			require.Empty(t, v.stream.starts)
			if mode != "funding lost before stream" {
				require.Equal(t, dbo4qnastage.ShowStateScheduled, v.stored().State)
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
	require.Equal(t, dbo4qnastage.ShowStateCancelled, s.State)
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
	require.Equal(t, p.DirectChargeCancelRequest{Key: "qnastage:cancel", Reason: CancelReasonCancelledBeforeLive}, d.saved[a.original.ChargeID])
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
			require.Equal(t, dbo4qnastage.ShowStateEnded, s.State)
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

func (m testIndividualMeasurement) SingleShowDelivery(_ context.Context, _ dal.ReadTransaction, _ dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) (SingleShowMeasurement, error) {
	fact := SingleShowMeasurement{Decision: m.decision, Intervals: []dbo4qnastage.StreamInterval{}, Quality: "complete"}
	if m.decision == SingleShowMeasurementIncomplete {
		fact.Quality = "incomplete"
	}
	if m.decision == SingleShowDelivered {
		end := s.LiveAt.Add(10 * time.Minute)
		fact.Intervals = []dbo4qnastage.StreamInterval{{Start: *s.LiveAt, Stop: &end}}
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
			_, err = v.f.sweepShow(ctx, v.show, dbo4qnastage.ShowStateEnded)
			require.ErrorIs(t, err, errFault)
			require.Nil(t, v.stored().Refund)
			v.clock.t = v.stored().SweepAt.Add(time.Second)
			month := v.clock.t.UTC().Format("2006-01")
			old := v.clock.t.UTC().AddDate(-2, 0, 0).Format("2006-01")
			key := dal4qnastage.NewSpaceRecordKey(v.show.SpaceID)
			v.setRecord(key, &dbo4qnastage.SpaceDbo{AutoRefunds: map[string]int{month: tc.previous, old: 1}})
			v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{decision: tc.decision}
			d.fail = tc.result == "declared"
			_, err = v.f.sweepShow(ctx, v.show, dbo4qnastage.ShowStateEnded)
			if d.fail {
				require.ErrorIs(t, err, errFault)
				require.Equal(t, "toDeclare", v.stored().Refund.State)
				at := v.stored().Refund.At
				v.clock.t = v.stored().SweepAt.Add(time.Second)
				d.fail = false
				_, err = v.f.sweepShow(ctx, v.show, dbo4qnastage.ShowStateEnded)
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
			saved := readRecord[dbo4qnastage.SpaceDbo](t, v.db, key).AutoRefunds
			require.Equal(t, tc.after, saved[month])
			if tc.result == "declared" {
				require.NotContains(t, saved, old)
				require.Equal(t, p.DirectChargeCancelRequest{Key: "qnastage:cancel", Reason: "not_delivered"}, d.saved[a.original.ChargeID])
			} else {
				require.Empty(t, d.saved)
			}
		})
	}
}

func TestIndividualOriginalAndSavedCancellation(t *testing.T) {
	v, a := individualVideo(t)
	require.NotEmpty(t, (&singleShowFundingNeeded{a.original}).Error())
	s := v.stored()
	_, err := v.f.savedIndividualCancellation(v.show, s)
	require.ErrorIs(t, err, ErrInvalidState)
	s.Refund = &dbo4qnastage.ShowRefund{At: v.clock.now(), Reason: CancelReasonNoStart, State: "toDeclare"}
	_, err = v.f.savedIndividualCancellation(v.show, s)
	require.ErrorIs(t, err, ErrInvalidState)
	s.State = dbo4qnastage.ShowStateCancelled
	d, err := v.f.savedIndividualCancellation(v.show, s)
	require.NoError(t, err)
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	c := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
	v.f.singleShowLifecycle.Cancellation = c
	s.Refund.Reason = "unknown"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.ErrorIs(t, v.f.declareIndividual(t.Context(), v.show, *d), ErrInvalidState)
	s.Refund.Reason = "happening_deleted"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.ErrorIs(t, v.f.declareIndividual(t.Context(), v.show, *d), ErrInvalidState)
	d, err = v.f.savedIndividualCancellation(v.show, s)
	require.NoError(t, err)
	require.NoError(t, v.f.declareIndividual(t.Context(), v.show, *d))
	require.NoError(t, v.f.declareIndividual(t.Context(), v.show, *d))
	changed := a.original
	changed.ChargeID = "different"
	_, err = v.f.cancelIndividual(t.Context(), nil, v.show, s, &changed, nil, "")
	require.ErrorIs(t, err, ErrInvalidState)
	s.Charge.State = "checkout"
	_, err = v.f.savedIndividualCancellation(v.show, s)
	require.ErrorIs(t, err, ErrVideoNotAvailable)
}

func TestIndividualPaidOrganizerCancellationTransactionFaults(t *testing.T) {
	// All debited financial and published product state is read through the
	// same fault-injected transaction coordinator. Only a committed product
	// decision can survive the failure of its separate declaration attempt.
	for op := 1; ; op++ {
		v, a := individualVideo(t)
		fault := &faultyDB{inner: v.db, failAt: op}
		a.db = fault
		v.f.singleShowLifecycle.Cancellation = &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
		_, err := v.f.CancelShow(t.Context(), organiser, v.req().ShowRequest)
		s := v.stored()
		if err == nil {
			require.Greater(t, op, fault.ops)
			break
		}
		require.ErrorIs(t, err, errFault)
		if s.State == dbo4qnastage.ShowStateCancelled {
			require.Equal(t, "toDeclare", s.Refund.State)
			require.NotNil(t, s.SweepAt)
			_, err = v.f.CancelShow(t.Context(), organiser, v.req().ShowRequest)
			require.NoError(t, err)
			require.Equal(t, "declared", v.stored().Refund.State)
		} else {
			require.Nil(t, s.Refund)
			require.Equal(t, dbo4qnastage.ShowStateScheduled, s.State)
		}
	}
}

func TestIndividualDeliveryRequiresOriginalEndedCountAndValidAllowance(t *testing.T) {
	v, a := individualVideo(t)
	ctx := t.Context()
	require.ErrorIs(t, v.f.resolveIndividualDelivery(ctx, v.show), ErrInvalidState)
	absent := v.show
	absent.ShowID = "missing"
	require.ErrorIs(t, v.f.resolveIndividualDelivery(ctx, absent), ErrShowNotFound)
	s := v.stored()
	now := v.clock.now()
	live := now.Add(-time.Hour)
	s.State, s.LiveAt, s.EndedAt, s.Usage = dbo4qnastage.ShowStateEnded, &live, &now, new(dbo4qnastage.ShowUsage)
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.ErrorIs(t, v.f.resolveIndividualDelivery(ctx, v.show), ErrInvalidState)
	v.f.singleShowLifecycle.Cancellation = &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
	v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{decision: "unknown"}
	require.ErrorIs(t, v.f.resolveIndividualDelivery(ctx, v.show), ErrInvalidState)
	v.f.singleShowLifecycle.Delivery = testIndividualMeasurement{decision: SingleShowUndelivered}
	space := dal4qnastage.NewSpaceRecordKey(v.show.SpaceID)
	for _, counts := range []map[string]int{{"invalid": 0}, {now.Format("2006-01"): -1}, {now.Format("2006-01"): 3}, {now.AddDate(0, 1, 0).Format("2006-01"): 1}} {
		v.setRecord(space, &dbo4qnastage.SpaceDbo{AutoRefunds: counts})
		require.ErrorIs(t, v.f.resolveIndividualDelivery(ctx, v.show), ErrInvalidState)
		require.Nil(t, v.stored().Refund)
	}
	// Failure writing either the decision or the allowance must roll back both.
	for op := 1; ; op++ {
		v.setRecord(space, &dbo4qnastage.SpaceDbo{})
		v.setRecord(dal4qnastage.NewShowKey(v.show), s)
		fault := &faultyDB{inner: v.db, failAt: op}
		a.db = fault
		err := v.f.resolveIndividualDelivery(ctx, v.show)
		if err == nil {
			require.Greater(t, op, fault.ops)
			break
		}
		require.ErrorIs(t, err, errFault)
		if v.stored().Refund == nil {
			require.Empty(t, readRecord[dbo4qnastage.SpaceDbo](t, v.db, space).AutoRefunds)
		}
	}
}

type individualCalendarRead struct {
	ShowEntryPort
	entry *calendariusmodels.HappeningBrief
	err   error
}

func (c individualCalendarRead) ShowEntryForPayment(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return c.entry, c.err
}
func (c individualCalendarRead) ShowEntryBrief(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return c.entry, c.err
}

func TestIndividualPaidCurrentCalendarAndCleanup(t *testing.T) {
	for _, name := range []string{"missing owning reader", "unavailable", "unknown", "foreign", "zero date", "rescheduled", "deleted", "cancelled", "unknown charge", "wrong state", "declaration failed", "no declaration authority", "charge removed during funding"} {
		t.Run(name, func(t *testing.T) {
			v, a := individualVideo(t)
			ctx := t.Context()
			s := v.stored()
			v.clock.t = s.SweepAt.Add(time.Second)
			c := individualCalendarRead{ShowEntryPort: v.f.showEntries, entry: &calendariusmodels.HappeningBrief{ID: v.show.ShowID, Start: friStart}}
			d := &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
			v.f.singleShowLifecycle.Cancellation = d
			v.f.showEntries = c
			switch name {
			case "missing owning reader":
				v.f.showEntries = nil
			case "unavailable":
				c.err = errFault
				v.f.showEntries = c
			case "unknown":
				c.entry = nil
				v.f.showEntries = c
			case "foreign":
				c.entry.ID = "other"
			case "zero date":
				c.entry.Start = time.Time{}
			case "rescheduled":
				c.entry.Start = v.clock.now().Add(time.Hour)
			case "deleted":
				c.entry, c.err = nil, ErrShowEntryNotFound
				v.f.showEntries = c
			case "cancelled":
				c.entry.Canceled = true
			case "declaration failed":
				d.fail = true
			case "no declaration authority":
				s.State = dbo4qnastage.ShowStateCancelled
				v.setRecord(dal4qnastage.NewShowKey(v.show), s)
				v.f.singleShowLifecycle.Cancellation = nil
			case "wrong state":
				s.State = dbo4qnastage.ShowStatePlanning
				v.setRecord(dal4qnastage.NewShowKey(v.show), s)
			case "unknown charge":
				s.Charge.State = "checkout"
				v.setRecord(dal4qnastage.NewShowKey(v.show), s)
			case "charge removed during funding":
				a.intercept = func(int) error { s.Charge = nil; v.setRecord(dal4qnastage.NewShowKey(v.show), s); return nil }
			}
			_, err := v.f.sweepShow(ctx, v.show, s.State)
			switch name {
			case "rescheduled":
				require.NoError(t, err)
				require.Equal(t, c.entry.Start.Add(24*time.Hour), *v.stored().SweepAt)
				require.Nil(t, v.stored().Refund)
			case "deleted", "cancelled":
				require.NoError(t, err)
				require.Equal(t, map[string]string{"deleted": "happening_deleted", "cancelled": CancelReasonCancelledBeforeLive}[name], v.stored().Refund.Reason)
			case "declaration failed":
				require.ErrorIs(t, err, errFault)
				require.Equal(t, "toDeclare", v.stored().Refund.State)
			default:
				require.Error(t, err)
				require.Empty(t, d.saved)
			}
		})
	}
	v, _ := individualVideo(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, err)
	v.clock.t = v.stored().SweepAt.Add(time.Second)
	v.room.err = errFault
	_, err = v.f.sweepShow(t.Context(), v.show, dbo4qnastage.ShowStateLive)
	require.ErrorIs(t, err, errFault)
	require.Equal(t, dbo4qnastage.ShowStateEnded, v.stored().State)
	require.NotNil(t, v.stored().SweepAt)
}

func TestIndividualPaidOrganizerRechecksCurrentObjects(t *testing.T) {
	for _, name := range []string{"calendar before start", "calendar before stream", "calendar before sync", "organizer revoked", "charge replaced", "no cancellation port"} {
		t.Run(name, func(t *testing.T) {
			v, a := individualVideo(t)
			ctx := t.Context()
			v.f.singleShowLifecycle.Cancellation = &testedServiceCancellation{funding: a, saved: make(map[string]p.DirectChargeCancelRequest)}
			if name == "calendar before sync" {
				_, err := v.f.StartVideoShow(ctx, organiser, v.req())
				require.NoError(t, err)
			}
			a.intercept = func(i int) error {
				if name == "calendar before stream" && i != 3 { // the dispatch
					return nil
				}
				switch name {
				case "calendar before start", "calendar before stream", "calendar before sync":
					v.f.showEntries = individualCalendarRead{ShowEntryPort: v.f.showEntries, entry: &calendariusmodels.HappeningBrief{ID: "other_show", Start: friStart}}
				case "organizer revoked":
					v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
						return RoomMemberAccess{}, nil
					})
				case "charge replaced":
					s := v.stored()
					s.Charge = nil
					v.setRecord(dal4qnastage.NewShowKey(v.show), s)
				}
				return nil
			}
			var err error
			switch name {
			case "calendar before start", "calendar before stream":
				_, err = v.f.StartVideoShow(ctx, organiser, v.req())
				require.Empty(t, v.stream.starts)
			case "calendar before sync":
				err = v.f.SyncVideoStream(ctx, v.show)
			default:
				if name == "no cancellation port" {
					v.f.singleShowLifecycle.Cancellation = nil
				}
				_, err = v.f.CancelShow(ctx, organiser, v.req().ShowRequest)
				require.Nil(t, v.stored().Refund)
			}
			require.Error(t, err)
		})
	}
}
