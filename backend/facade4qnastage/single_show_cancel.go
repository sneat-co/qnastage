package facade4qnastage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/slugs"
)

type singleCancellation struct {
	original p.DirectChargeFundingRequest
	request  p.DirectChargeCancelRequest
}

func (f *Facade) savedIndividualCancellation(show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) (*singleCancellation, error) {
	q, err := f.singleShowOriginal(show, s)
	if err != nil {
		return nil, err
	}
	if s.Refund == nil || s.Refund.At.IsZero() {
		return nil, ErrInvalidState
	}
	ended := s.State == dbo4qnastage.ShowStateEnded && s.LiveAt != nil && s.Usage != nil && s.Refund.Reason == "not_delivered"
	unstarted := s.State == dbo4qnastage.ShowStateCancelled && s.LiveAt == nil && s.Refund.Reason != "not_delivered"
	if !ended && !unstarted {
		return nil, ErrInvalidState
	}
	decision, err := storedCancelDecision(s.Refund)
	if err != nil {
		return nil, err
	}
	return &singleCancellation{original: q, request: p.DirectChargeCancelRequest{Key: decision.CancelKey, Reason: decision.Reason}}, nil
}

// The authenticated organizer (or the no-start sweep) commits the public
// cancellation, calendar change and immutable refund decision together. A
// financial outage leaves that decision discoverable by the normal sweep.
func (f *Facade) cancelIndividual(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, approved *p.DirectChargeFundingRequest, cancelEntry func() error, reason string) (*singleCancellation, error) {
	if f.singleShowLifecycle.Cancellation == nil {
		return nil, ErrInvalidState
	}
	if s.State == dbo4qnastage.ShowStateCancelled {
		saved, err := f.savedIndividualCancellation(show, s)
		if err == nil && approved != nil && *approved != saved.original {
			return nil, ErrInvalidState
		}
		if err == nil && s.Refund.State == "declared" {
			return nil, nil
		}
		return saved, err
	}
	if s.State != dbo4qnastage.ShowStateScheduled || s.LiveAt != nil || s.Refund != nil {
		return nil, ErrInvalidState
	}
	if err := f.singleShowFunding(show, s, approved); err != nil {
		return nil, err
	}
	if err := verifyPaidShowCode(ctx, tx, show, s); err != nil {
		return nil, err
	}
	if err := cancelScheduled(ctx, tx, show, s, f.clock, cancelEntry); err != nil {
		return nil, err
	}
	if err := slugs.Release(ctx, tx, showSlugNamespace(), s.Code); err != nil {
		return nil, err
	}
	at := f.clock().UTC()
	s.Refund = &dbo4qnastage.ShowRefund{Reason: reason, State: "toDeclare", At: at}
	s.SweepAt = &at
	if err := write(ctx, tx, dal4qnastage.NewShowKey(show), set(s.Refund, "refund"), set(at, dbo4qnastage.FieldSweepAt)); err != nil {
		return nil, err
	}
	return f.savedIndividualCancellation(show, s)
}

func (f *Facade) declareIndividual(ctx context.Context, show dal4qnastage.ShowRef, decision singleCancellation) error {
	return f.singleShowLifecycle.Cancellation.DeclareTestServiceCancellation(ctx, decision.original, decision.request, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		current, err := f.savedIndividualCancellation(show, s)
		if err != nil {
			return err
		}
		if *current != decision {
			return ErrInvalidState
		}
		if s.Refund.State == "declared" {
			return nil
		}
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set("declared", "refund", "state"), retireVideoSweep(s))
	})
}
