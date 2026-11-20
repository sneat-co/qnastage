package facade4askstage

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SingleShowFeedback is the TEST worker's handler for one enrolled Space.
type SingleShowFeedback struct {
	facade *Facade
	space  coretypes.SpaceID
}

var _ p.DirectChargeFeedbackHandler = (*SingleShowFeedback)(nil)
var _ p.DirectChargePaidDecisionHandler = (*SingleShowFeedback)(nil)

func (f *Facade) TestSingleShowFeedback(space coretypes.SpaceID) (*SingleShowFeedback, error) {
	if _, err := f.TestSingleShowPaidReceiver(space); err != nil {
		return nil, err
	}
	return &SingleShowFeedback{facade: f, space: space}, nil
}

func (h *SingleShowFeedback) payment(e p.DirectChargeFeedbackEvent) (SingleShowPayment, error) {
	r := e.Route
	payment := SingleShowPayment{ChargeID: r.ChargeID, EventID: e.ID, Consumer: r.Consumer, Mode: string(r.Mode), SpaceID: r.SpaceID, ProductKey: r.ProductKey, Seq: int64(r.Seq)}
	s := e.Summary
	if r.SpaceID != string(h.space) || s.Paid < 0 || s.Returned < 0 || s.Returned > s.Paid || s.Owed < 0 || s.Owed > s.Paid-s.Returned {
		return SingleShowPayment{}, ErrInvalidState
	}
	return payment, nil
}

func (h *SingleShowFeedback) DecideDirectChargePaid(ctx context.Context, e p.DirectChargeFeedbackEvent) (p.DirectChargePaidDecision, error) {
	retry := p.DirectChargePaidDecision{Answer: "retry_later"}
	paid, err := h.payment(e)
	var payload struct {
		P        int    `json:"p"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
	}
	decoder := json.NewDecoder(bytes.NewReader(e.Payload))
	decoder.DisallowUnknownFields()
	if err != nil || e.Kind != "paid" || e.Summary.State != "paid" || !json.Valid(e.Payload) || decoder.Decode(&payload) != nil || payload.P < 1 || payload.Amount <= 0 || payload.Amount > e.Summary.Paid || payload.Currency != "EUR" {
		return retry, ErrBadRequest
	}
	paid.Currency, paid.AmountMinor = payload.Currency, payload.Amount
	decision, err := h.facade.applyTestSingleShowPayment(ctx, paid)
	if err != nil {
		return retry, err
	}
	answer := p.DirectChargePaidDecision{Answer: decision.Answer}
	if decision.Answer == "refund_owed" {
		answer.Cancel = &p.DirectChargeCancelRequest{Key: decision.CancelKey, Reason: decision.Reason}
	}
	return answer, nil
}

// HandleDirectChargeEvent applies one immutable original TEST charge event.
// Only the typed paid callback may authorize publication.
func (h *SingleShowFeedback) HandleDirectChargeEvent(ctx context.Context, e p.DirectChargeFeedbackEvent) (string, error) {
	payment, err := h.payment(e)
	if err != nil {
		return "retry_later", err
	}
	if e.Kind == p.DirectChargeServiceCancelled || e.Kind == p.DirectChargeFullReturnReversed {
		if err = h.serviceLifecycle(ctx, e, payment); err != nil {
			return "retry_later", err
		}
		return "accepted", nil
	}
	var facts map[string]json.RawMessage
	if e.Kind != "checkout_expired" || (e.Summary.State != "lapsed" && e.Summary.State != "exhausted") || json.Unmarshal(e.Payload, &facts) != nil || facts == nil || len(facts) != 0 {
		return "retry_later", ErrBadRequest
	}
	show, err := payment.originalShow()
	if err != nil {
		return "retry_later", err
	}
	var release *FirstPurchaseStep
	err = h.facade.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		release = nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if supersededAttempt(s, payment) {
			// An earlier attempt's checkout lapsed: it is closed, and its
			// claim was released before the show moved to a new charge.
			return nil
		}
		if !originalFeedbackShow(s, payment) {
			return ErrInvalidState
		}
		charge := s.Charge
		if charge.LastSeq >= payment.Seq {
			return nil
		}
		if charge.LastSeq != payment.Seq-1 {
			return ErrInvalidState
		}
		key := dal4askstage.NewShowKey(show)
		seq := set(payment.Seq, "charge", "lastSeq")
		if s.State == dbo4askstage.ShowStateCancelled && charge.State == "cancelled" {
			return write(ctx, tx, key, seq)
		}
		if charge.State != "checkout" && charge.State != "expired" {
			return ErrInvalidState
		}
		// Paymentus proves the checkout expired unpaid: its discount claim is
		// released (read first). A late payment would still settle and
		// consume the discount again (PrepareFirstPurchaseTx).
		if s.Terms != nil {
			if release, err = h.facade.discounts.PrepareReleaseTx(ctx, tx, showpurchase.ReleaseCheckoutExpired, s.Terms.By, charge.DiscountCode, charge.ID); err != nil {
				return err
			}
		}
		if err = release.Write(ctx, tx); err != nil {
			return err
		}
		return write(ctx, tx, key, seq, set("expired", "charge", "state"))
	})
	if err != nil {
		return "retry_later", err
	}
	release.AfterCommit(ctx)
	return "accepted", nil
}

// supersededAttempt reports whether payment is of an earlier attempt's
// charge than the show's current one.
func supersededAttempt(s *dbo4askstage.ShowDbo, payment SingleShowPayment) bool {
	return s.Charge != nil && s.Charge.ID != payment.ChargeID && payment.Attempt < s.Charge.Attempt
}

func originalFeedbackShow(s *dbo4askstage.ShowDbo, payment SingleShowPayment) bool {
	return s.Kind == dbo4askstage.ShowKind && s.LevelKind() == dbo4askstage.LevelVideo && s.PurchaseID == "" && s.Charge != nil && s.Charge.ID == payment.ChargeID && s.Level.PriceMinor > 0 && s.Level.Currency == "EUR"
}
