package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/stretchr/testify/require"
)

func (c *fakeCalendar) ShowEntryForPayment(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return c.ShowEntryBrief(ctx, tx, show)
}

type paidBriefPort struct {
	ShowEntryPort
	brief *calendariusmodels.HappeningBrief
}

func (p paidBriefPort) ShowEntryForPayment(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	return p.brief, nil
}

func originalShowPayment(t *testing.T) (*paidShowFixture, SingleShowPayment) {
	t.Helper()
	v := newPaidPlan(t)
	s := v.readShow()
	s.Level.PriceMinor, s.Level.Currency = 1900, "EUR"
	s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_one", State: "checkout"}
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	return v, SingleShowPayment{ChargeID: "dc_one", EventID: "dc_one:1", Consumer: SingleShowChargeConsumer, Mode: "test", SpaceID: string(v.show.SpaceID), ProductKey: "show:" + string(v.show.SpaceID) + ":" + v.show.ShowID + ":pay", Currency: "EUR", Seq: 1, AmountMinor: 1900}
}

func TestSingleShowPaidPublishesOnlyOnce(t *testing.T) {
	v, e := originalShowPayment(t)
	v.clock.t = friStart.Add(23 * time.Hour)
	got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer)
	s := v.readShow()
	require.Equal(t, dbo4qnastage.ShowStateScheduled, s.State)
	require.NotEmpty(t, s.StampID)
	require.Equal(t, friStart.Add(24*time.Hour), s.SweepAt.UTC())
	require.Equal(t, "paid", s.Charge.State)
	require.Empty(t, v.booking().Book[0].Uses)
	require.Nil(t, s.Refund)
	v.clock.t = friStart.Add(25 * time.Hour)
	before := raw(t, v.db, dal4qnastage.NewShowKey(v.show))
	got, err = v.f.applyTestSingleShowPayment(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer)
	require.Equal(t, before, raw(t, v.db, dal4qnastage.NewShowKey(v.show)))
}

func TestSingleShowPaidCancellation(t *testing.T) {
	for _, reason := range []string{"no_start", "happening_deleted", "cancelled_before_live"} {
		t.Run(reason, func(t *testing.T) {
			v, e := originalShowPayment(t)
			switch reason {
			case "no_start":
				v.clock.t = friStart.Add(24 * time.Hour)
			case "happening_deleted":
				require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, entryKey(v.show)) }))
			default:
				v.f.showEntries = paidBriefPort{brief: &calendariusmodels.HappeningBrief{ID: v.show.ShowID, Canceled: true}}
			}
			got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			require.NoError(t, err)
			require.Equal(t, SingleShowPaidDecision{Answer: "refund_owed", CancelKey: "qnastage:cancel", Reason: reason}, got)
			s := v.readShow()
			require.Equal(t, dbo4qnastage.ShowStateCancelled, s.State)
			require.Empty(t, s.StampID)
			require.Equal(t, "toDeclare", s.Refund.State)
			require.Equal(t, reason, s.Refund.Reason)
			require.True(t, v.claims()[0].Tombstoned)
			before := raw(t, v.db, dal4qnastage.NewShowKey(v.show))
			replay, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			require.NoError(t, err)
			require.Equal(t, got, replay)
			require.Equal(t, before, raw(t, v.db, dal4qnastage.NewShowKey(v.show)))
		})
	}
}

func TestSingleShowPaidFailuresLeaveOriginalUntouched(t *testing.T) {
	for _, name := range []string{"read outage", "ambiguous entry", "foreign calendar", "wrong currency", "amount", "other product", "other charge", "wrong space", "unrelated key", "event ID", "live mode", "failed cancellation"} {
		t.Run(name, func(t *testing.T) {
			v, e := originalShowPayment(t)
			switch name {
			case "read outage":
				v.calendar.failOn = "read"
			case "ambiguous entry":
				v.f.showEntries = paidBriefPort{}
			case "foreign calendar":
				v.f.showEntries = paidBriefPort{brief: &calendariusmodels.HappeningBrief{ID: "foreign", Start: friStart}}
			case "amount":
				e.AmountMinor++
			case "wrong currency":
				e.Currency = "USD"
			case "other product":
				e.Consumer = "other"
			case "other charge":
				e.ChargeID, e.EventID = "dc_other", "dc_other:1"
			case "wrong space":
				e.SpaceID = "other"
			case "unrelated key":
				e.ProductKey += ":extra"
			case "event ID":
				e.EventID = "dc_one:3"
			case "live mode":
				e.Mode = "live"
			case "failed cancellation":
				v.clock.t = friStart.Add(24 * time.Hour)
				v.calendar.failOn = "cancelBySystem"
			}
			before := raw(t, v.db, dal4qnastage.NewShowKey(v.show))
			got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			require.Error(t, err)
			require.Equal(t, "retry_later", got.Answer)
			require.Equal(t, before, raw(t, v.db, dal4qnastage.NewShowKey(v.show)))
		})
	}
}

func TestSingleShowPaidReadsCurrentBookingAndOriginalOutcome(t *testing.T) {
	for _, name := range []string{"scheduled", "moved", "missing sweep", "started", "ended", "missing live time", "inconsistent live time", "started no entry", "unknown state", "missing date", "cancelled before capture", "previous refund", "operator", "refund without cancellation", "after later refund", "cancelled charge non-cancelled show", "replay corrupt charge", "expired"} {
		t.Run(name, func(t *testing.T) {
			v, e := originalShowPayment(t)
			s := v.readShow()
			at := friStart.UTC()
			due := at.Add(24 * time.Hour)
			require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return v.f.scheduleShow(ctx, tx, v.show, s, at, v.clock.now())
			}))
			want := "accepted"
			switch name {
			case "moved":
				old := due.Add(-time.Hour)
				s.SweepAt = &old
			case "missing sweep":
				s.SweepAt = nil
				want = "retry_later"
			case "started", "ended", "started no entry":
				s.LiveAt = &at
				s.State = dbo4qnastage.ShowStateLive
				v.clock.t = at.Add(72 * time.Hour)
				if name == "ended" {
					s.State = dbo4qnastage.ShowStateEnded
				}
				if name == "started no entry" {
					require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, entryKey(v.show)) }))
					want = "retry_later"
				}
			case "missing live time":
				s.State = dbo4qnastage.ShowStateLive
				want = "retry_later"
			case "inconsistent live time":
				s.LiveAt = &at
				want = "retry_later"
			case "unknown state":
				s.State = "unknown"
				want = "retry_later"
			case "missing date":
				v.f.showEntries = paidBriefPort{brief: &calendariusmodels.HappeningBrief{ID: v.show.ShowID}}
				want = "retry_later"
			case "cancelled before capture", "previous refund", "operator":
				s.State = dbo4qnastage.ShowStateCancelled
				want = "refund_owed"
				if name != "cancelled before capture" {
					s.Refund = &dbo4qnastage.ShowRefund{Reason: "happening_deleted", State: "declared", At: at}
				}
				if name == "operator" {
					s.Refund.State = "toOperator"
					want = "retry_later"
				}
			case "refund without cancellation":
				s.Refund = &dbo4qnastage.ShowRefund{}
				want = "retry_later"
			case "after later refund":
				s.Charge.State = "paid"
				s.State = dbo4qnastage.ShowStateCancelled
				s.Refund = &dbo4qnastage.ShowRefund{Reason: CancelReasonNoStart, State: "declared", At: at}
			case "cancelled charge non-cancelled show":
				s.Charge.State = "cancelled"
				want = "retry_later"
			case "replay corrupt charge":
				s.Charge.State = "corrupt"
				want = "retry_later"
			case "expired":
				s.Charge.State = "expired"
			}
			if s.LiveAt != nil && (s.State == dbo4qnastage.ShowStateLive || s.State == dbo4qnastage.ShowStateEnded) {
				v.setRecord(dal4qnastage.NewStampKey(s.StampID), &dbo4qnastage.StampDbo{State: s.State})
			}
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
			got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			require.Equal(t, want, got.Answer)
			if want == "retry_later" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			current := v.readShow()
			switch name {
			case "moved":
				require.Equal(t, 1, current.Moves.Count)
				require.Equal(t, due, current.SweepAt.UTC())
			case "cancelled before capture":
				require.Equal(t, CancelReasonCancelledBeforeLive, got.Reason)
				require.Equal(t, got.Reason, current.Refund.Reason)
			case "previous refund":
				require.Equal(t, s.Refund, current.Refund)
			case "after later refund":
				require.Equal(t, s.Refund, current.Refund)
			}
		})
	}
}

func TestSingleShowPaidRollsBackEveryCancellationWrite(t *testing.T) {
	for _, published := range []bool{false, true} {
		for failAt := 1; ; failAt++ {
			v, e := originalShowPayment(t)
			if published {
				s := v.readShow()
				require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return v.f.scheduleShow(ctx, tx, v.show, s, friStart, v.clock.now())
				}))
			}
			v.clock.t = friStart.Add(24 * time.Hour)
			before := v.state()
			db := &faultyDB{inner: v.db, failAt: failAt}
			v.f.db = db
			got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			if err == nil {
				require.Greater(t, failAt, db.ops)
				require.Equal(t, "refund_owed", got.Answer)
				if published {
					s := v.readShow()
					stamp := readRecord[dbo4qnastage.StampDbo](t, v.db, dal4qnastage.NewStampKey(s.StampID))
					require.Equal(t, dbo4qnastage.StampCancelled, stamp.State)
				}
				break
			}
			require.ErrorIs(t, err, errFault)
			require.Equal(t, "retry_later", got.Answer)
			require.Equal(t, before, v.state())
		}
	}
}

func TestSingleShowPaymentPublicationCollisions(t *testing.T) {
	v, e := originalShowPayment(t)
	v.setRecord(dal4qnastage.NewStampKey(stampIDOf(0)), &dbo4qnastage.StampDbo{})
	v.f.random = prefixReader(repeat(0, 100))
	got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
	require.ErrorIs(t, err, ErrTryAgain)
	require.Equal(t, "retry_later", got.Answer)
	require.Equal(t, dbo4qnastage.ShowStatePlanning, v.readShow().State)
	v.f.random = prefixReader(repeat(0, 20), repeat(1, 20))
	got, err = v.f.applyTestSingleShowPayment(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer)
	require.Equal(t, stampIDOf(1), v.readShow().StampID)
}

func TestSingleShowPaidReceiverBoundToOriginalSpaceAndPrice(t *testing.T) {
	v, e := originalShowPayment(t)
	callback, err := v.f.TestSingleShowPaidReceiver(v.show.SpaceID)
	require.NoError(t, err)
	other := e
	other.SpaceID = "spaceother"
	got, err := callback(t.Context(), other)
	require.Error(t, err)
	require.Equal(t, "retry_later", got.Answer)
	_, err = v.f.PublishShow(t.Context(), organiser, testReq)
	require.Error(t, err)
	require.Equal(t, dbo4qnastage.ShowStatePlanning, v.readShow().State)
	require.Empty(t, v.booking().Book[0].Uses)
	k := dbo4qnastage.LevelText
	_, err = v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: testReq, Level: &k})
	require.ErrorIs(t, err, ErrInvalidState)
	_, err = v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: testReq, Channel: &dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "another"}})
	require.ErrorIs(t, err, ErrInvalidState)
	require.ErrorIs(t, v.f.DeleteShow(t.Context(), organiser, testReq), ErrInvalidState)
	got, err = callback(t.Context(), e)
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer)
	require.Equal(t, int64(1900), v.readShow().Level.PriceMinor)
	v.f.showEntries = nil
	_, err = v.f.TestSingleShowPaidReceiver(v.show.SpaceID)
	require.Error(t, err)
}

func TestSingleShowPaidPublicationRequiresItsOwnCode(t *testing.T) {
	for _, exists := range []bool{false, true} {
		v, e := originalShowPayment(t)
		s := v.readShow()
		s.Code = "2q7m9x"
		if exists {
			v.claim(s.Code, "foreign/show")
		}
		v.setRecord(dal4qnastage.NewShowKey(v.show), s)
		got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
		require.Error(t, err)
		require.Equal(t, "retry_later", got.Answer)
		require.Equal(t, dbo4qnastage.ShowStatePlanning, v.readShow().State)
	}
}

func TestSingleShowPaidUnwiredCalendar(t *testing.T) {
	v, e := originalShowPayment(t)
	v.f.showEntries = nil
	got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
	require.ErrorIs(t, err, ErrCalendarUnavailable)
	require.Equal(t, "retry_later", got.Answer)
}

func TestSingleShowPaidRequiresConsistentPublication(t *testing.T) {
	for _, name := range []string{"planning has stamp", "missing publication time", "absent controls", "absent list", "foreign controls", "missing stamp", "wrong stamp state", "live foreign code"} {
		t.Run(name, func(t *testing.T) {
			v, e := originalShowPayment(t)
			s := v.readShow()
			require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return v.f.scheduleShow(ctx, tx, v.show, s, friStart, v.clock.now())
			}))
			switch name {
			case "planning has stamp":
				s.State = dbo4qnastage.ShowStatePlanning
			case "missing publication time":
				s.PublishedAt = nil
			case "absent controls", "absent list", "missing stamp":
				key := dal4qnastage.NewControlsKey(v.show)
				if name == "absent list" {
					key = dal4qnastage.NewOpenKey(v.show)
				}
				if name == "missing stamp" {
					key = dal4qnastage.NewStampKey(s.StampID)
				}
				require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, key) }))
			case "foreign controls":
				v.setRecord(dal4qnastage.NewControlsKey(v.show), &dbo4qnastage.ControlsDbo{StampID: "foreign"})
			case "wrong stamp state":
				v.setRecord(dal4qnastage.NewStampKey(s.StampID), &dbo4qnastage.StampDbo{State: dbo4qnastage.StampEnded})
			case "live foreign code":
				at := friStart
				s.State = dbo4qnastage.ShowStateLive
				s.LiveAt = &at
				s.Code = "2q7m9x"
			}
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
			got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
			require.Error(t, err)
			require.Equal(t, "retry_later", got.Answer)
			require.Equal(t, "checkout", v.readShow().Charge.State)
		})
	}
}

func TestSingleShowPaidPublicationRollsBackEveryWrite(t *testing.T) {
	for failAt := 1; ; failAt++ {
		v, e := originalShowPayment(t)
		before := v.state()
		db := &faultyDB{inner: v.db, failAt: failAt}
		v.f.db = db
		got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
		if err == nil {
			require.Greater(t, failAt, db.ops)
			require.Equal(t, "accepted", got.Answer)
			break
		}
		require.ErrorIs(t, err, errFault)
		require.Equal(t, "retry_later", got.Answer)
		require.Equal(t, before, v.state())
	}
}

func TestPublishedTextCannotBeChangedToUnpaidVideo(t *testing.T) {
	v := newPaidPlan(t)
	level := dbo4qnastage.LevelText
	_, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: testReq, Level: &level})
	require.NoError(t, err)
	_, err = v.f.PublishShow(t.Context(), organiser, testReq)
	require.NoError(t, err)
	level = dbo4qnastage.LevelVideo
	_, err = v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: testReq, Level: &level})
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Equal(t, dbo4qnastage.LevelText, v.readShow().LevelKind())
}

func TestSingleShowPaidMalformedHappeningDoesNotRefund(t *testing.T) {
	v, e := originalShowPayment(t)
	entry := v.entryOf()
	entry.Ext = nil
	v.setRecord(entryKey(v.show), entry)
	got, err := v.f.applyTestSingleShowPayment(t.Context(), e)
	require.ErrorIs(t, err, errNotAShowEntry)
	require.Equal(t, "retry_later", got.Answer)
	require.Nil(t, v.readShow().Refund)
	require.Equal(t, "checkout", v.readShow().Charge.State)
}
