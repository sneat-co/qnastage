package facade4qnastage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/slugs"
)

// T13 applies a Paymentus primary-payment episode to the original show. Keep
// the paid callback's original answer and any organizer refund declaration.
// A reversal advances the sequence and never grants, reopens or republishes.
func (h *SingleShowFeedback) serviceLifecycle(ctx context.Context, event p.DirectChargeFeedbackEvent, payment SingleShowPayment) error {
	show, err := payment.originalShow()
	if err != nil {
		return err
	}
	facts, err := event.ServiceLifecycle()
	if err != nil || event.Summary.State != "paid" {
		return ErrBadRequest
	}
	f := h.facade
	unlock, err := f.videoOps.acquire(ctx, show)
	if err != nil {
		return err
	}
	defer unlock()
	var ended *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ended = nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if supersededAttempt(s, payment) {
			// An earlier attempt's charge, refunded as superseded_attempt: its
			// lifecycle events change nothing on the show and are acknowledged.
			return nil
		}
		if !originalFeedbackShow(s, payment) || event.Summary.Paid < s.PaidMinor() {
			return ErrInvalidState
		}
		ch := s.Charge
		if ch.LastSeq >= payment.Seq {
			return nil
		}
		if ch.LastSeq < 1 || payment.Seq != ch.LastSeq+1 || (ch.State != "paid" && ch.State != "cancelled") {
			return ErrInvalidState
		}
		episode := int64(facts.Episode)
		key := dal4qnastage.NewShowKey(show)
		seq := set(payment.Seq, "charge", "lastSeq")
		if event.Kind == p.DirectChargeFullReturnReversed {
			if ch.CancelEpisode != episode {
				return ErrInvalidState
			}
			return write(ctx, tx, key, seq)
		}
		if episode != ch.CancelEpisode+1 || facts.ByRefunds+facts.ByDisputes < s.PaidMinor() || event.Summary.Returned < facts.ByRefunds+facts.ByDisputes {
			return ErrInvalidState
		}
		if episode == 1 {
			switch s.State {
			case dbo4qnastage.ShowStateScheduled:
				if s.LiveAt != nil {
					return ErrInvalidState
				}
				if err = verifyPaidShowCode(ctx, tx, show, s); err != nil {
					return err
				}
				if err = cancelScheduled(ctx, tx, show, s, f.clock, func() error { return nil }); err != nil {
					return err
				}
				if err = slugs.Release(ctx, tx, showSlugNamespace(), s.Code); err != nil {
					return err
				}
			case dbo4qnastage.ShowStateLive:
				if s.LiveAt == nil {
					return ErrInvalidState
				}
				if err = endLive(ctx, tx, show, s, f.clock, nil); err != nil {
					return err
				}
				if s.State != dbo4qnastage.ShowStateEnded {
					return ErrInvalidState
				}
				ended = s
			case dbo4qnastage.ShowStateCancelled, dbo4qnastage.ShowStateEnded:
				// An organizer or the normal sweep already closed the show.
			default:
				return ErrInvalidState
			}
		}
		return write(ctx, tx, key, seq, set(episode, "charge", "cancelEpisode"))
	})
	if err != nil {
		return err
	}
	f.votes.forget(show)
	if ended != nil {
		// The committed End also schedules the ordinary terminal cleanup and count
		// after restart. Keep provider calls outside the product transaction.
		failures := f.endVideo(ctx, show, ended)
		unlock()
		if f.videoFailed != nil {
			for _, failure := range failures {
				f.videoFailed(show, failure)
			}
		}
	}
	return nil
}
