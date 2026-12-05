package facade4qnastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// A qualified sealed destination observer supplies one of these conclusions
// in the product's transaction. Missing or unverified observations return an
// error so that the existing scheduler can retry after usage is counted.
type SingleShowDelivery string

const (
	SingleShowDelivered             SingleShowDelivery = "delivered"
	SingleShowUndelivered           SingleShowDelivery = "not_delivered"
	SingleShowMeasurementIncomplete SingleShowDelivery = "incomplete"
)

// SingleShowMeasurement contains the approved D12 projection checked by the
// destination observer. Persist it with the decision so the organizer or
// operator sees the same evidence that determined the outcome.
type SingleShowMeasurement struct {
	Decision  SingleShowDelivery
	Intervals []dbo4qnastage.StreamInterval
	Quality   string
}

type SingleShowDeliveryReader interface {
	SingleShowDelivery(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) (SingleShowMeasurement, error)
}

func (f *Facade) resolveIndividualDelivery(ctx context.Context, show dal4qnastage.ShowRef) error {
	var pending *singleCancellation
	err := f.withShowFunding(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction, approved *p.DirectChargeFundingRequest) error {
		pending = nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		// A claimed demo is delivered whether it went live or not (L40).
		unstartedDemo := s.LiveAt == nil && s.IsDemo() && s.DemoClaimID != ""
		if s.State != dbo4qnastage.ShowStateEnded || s.Usage == nil || s.EndedAt == nil || s.EndedAt.After(f.clock()) ||
			(!unstartedDemo && (s.LiveAt == nil || s.LiveAt.IsZero() || s.EndedAt.Before(*s.LiveAt))) {
			return ErrInvalidState
		}
		// A terminal result already committed with the count.
		if s.SweepAt == nil || pendingLateStop(s) {
			return nil
		}
		if s.Refund != nil {
			pending, err = f.savedIndividualCancellation(show, s)
			return err
		}
		if s.Charge != nil && s.Charge.CancelEpisode > 0 {
			// Paymentus already reported a full return. Complete the usage count
			// without declaring another refund or consuming the Space allowance.
			return write(ctx, tx, dal4qnastage.NewShowKey(show), set(nil, dbo4qnastage.FieldSweepAt))
		}
		decision, byTime := deliveredByTime(s)
		// The destination observer is needed only when delivery is measured
		// on a destination (L39).
		if (!byTime && f.singleShowLifecycle.Delivery == nil) || f.singleShowLifecycle.Cancellation == nil {
			return ErrInvalidState
		}
		if err = f.singleShowFunding(show, s, approved); err != nil {
			return err
		}
		var writes []update.Update
		if !byTime {
			fact, err := f.singleShowLifecycle.Delivery.SingleShowDelivery(ctx, tx, show, s)
			if err != nil {
				return err
			}
			decision = fact.Decision
			writes = []update.Update{set(fact.Intervals, "stream", "intervals"), set(fact.Quality, "stream", "measurement")}
		}
		at := f.clock().UTC()
		state := "toOperator"
		switch decision {
		case SingleShowDelivered:
			return write(ctx, tx, dal4qnastage.NewShowKey(show), append(writes, set(nil, dbo4qnastage.FieldSweepAt))...)
		case SingleShowMeasurementIncomplete:
		case SingleShowUndelivered:
			state, err = allocateIndividualRefund(ctx, tx, show, at)
			if err != nil {
				return err
			}
		default:
			return ErrInvalidState
		}
		s.Refund = &dbo4qnastage.ShowRefund{Reason: "not_delivered", State: state, At: at}
		s.SweepAt = nil
		if state == "toDeclare" {
			s.SweepAt = &at
			// Already verified in this financial transaction. Use the same
			// original, key and reason the recovery path reads from the show.
			pending = &singleCancellation{original: *approved, request: p.DirectChargeCancelRequest{Key: singleShowCancelKey, Reason: s.Refund.Reason}}
		}
		return write(ctx, tx, dal4qnastage.NewShowKey(show), append(writes, set(s.Refund, "refund"), set(s.SweepAt, dbo4qnastage.FieldSweepAt))...)
	})
	if err != nil || pending == nil {
		return err
	}
	return f.declareIndividual(ctx, show, *pending)
}

// The allowance belongs to the Space at the UTC month of the first decision.
func allocateIndividualRefund(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, at time.Time) (string, error) {
	key := dal4qnastage.NewSpaceRecordKey(show.SpaceID)
	var space dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(key, &space)); err != nil {
		return "", err
	}
	month := at.Format("2006-01")
	first := time.Date(at.Year(), at.Month()-12, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	counts := map[string]int{}
	for m, n := range space.AutoRefunds {
		if _, err := time.Parse("2006-01", m); err != nil || n < 0 || n > 2 || m > month {
			return "", ErrInvalidState
		}
		if m >= first {
			counts[m] = n
		}
	}
	if counts[month] >= 2 {
		return "toOperator", nil
	}
	counts[month]++
	return "toDeclare", write(ctx, tx, key, set(counts, "autoRefunds"))
}

// Delivery without a destination measurement (L39, L40): a paid demo is
// delivered once its room was opened (its claim exists), live or not; a paid
// show with no stream after 10 minutes live on QnAStage's own clock (liveAt
// to endedAt). Host presence is not measured.
const NoStreamDeliveredAfter = 10 * time.Minute

// deliveredByTime decides an ended show's delivery when no destination
// observer is asked (byTime false: ask it).
func deliveredByTime(s *dbo4qnastage.ShowDbo) (decision SingleShowDelivery, byTime bool) {
	switch {
	case s.IsDemo():
		if s.DemoClaimID != "" {
			return SingleShowDelivered, true
		}
		return SingleShowUndelivered, true
	case s.StreamMode() != dbo4qnastage.StreamModeNone:
		return "", false
	}
	if s.LiveAt == nil || s.EndedAt == nil || s.EndedAt.Sub(*s.LiveAt) < NoStreamDeliveredAfter {
		return SingleShowUndelivered, true
	}
	return SingleShowDelivered, true
}
