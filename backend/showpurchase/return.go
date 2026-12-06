package showpurchase

import "time"

// QuoteReturn computes AskStage's voluntary return quote for all remaining
// unused shows on a settled purchase at time at.
//
// Used shows are priced at Offer.SingleCents (the frozen regular single-show
// price at purchase time), so:
//
//	refund = max(0, AmountPaidCents - delivered*SingleCents)
//
// Reserved shows block a return (ErrConflict). A closed purchase returns its
// saved return receipt.
func (p Purchase) QuoteReturn(at time.Time) (Quote, error) {
	if p.Closed && p.Receipt != nil {
		return *p.Receipt, nil
	}
	facts, err := p.ReturnFacts(at)
	if err != nil {
		return Quote{}, err
	}
	return quoteReturnFacts(facts)
}

func quoteReturnFacts(t ReturnFacts) (Quote, error) {
	if t.Revision == "" || t.PaidCents <= 0 || t.SingleCents <= 0 || t.Units <= 0 ||
		t.Delivered < 0 || t.Delivered > t.Units || t.Reserved < 0 || t.Reserved > t.Units-t.Delivered {
		return Quote{}, ErrInvalid
	}
	// The amount paid cannot exceed the cost of all units at single-show price.
	if 1+(t.PaidCents-1)/t.SingleCents > t.Units {
		return Quote{}, ErrInvalid
	}
	if t.Reserved > 0 {
		return Quote{}, ErrConflict
	}
	q := Quote{Revision: t.Revision, Remaining: t.Units - t.Delivered}
	if t.Delivered <= t.PaidCents/t.SingleCents {
		q.RefundCents = t.PaidCents - t.Delivered*t.SingleCents
	}
	return q, nil
}

// ConsumedCents returns the value of shows already delivered on p, capped at
// AmountPaidCents. Used by G3 refund requests to ensure consumed shows are
// subtracted from card refunds.
func (p Purchase) ConsumedCents() int64 {
	paid := int64(p.AmountPaidCents())
	if paid <= 0 || p.Offer.SingleCents <= 0 {
		return paid
	}
	var delivered int64
	for _, u := range p.Uses {
		if u.Delivered {
			delivered++
		}
	}
	unit := int64(p.Offer.SingleCents)
	if delivered >= paid/unit && delivered*unit >= paid {
		return paid
	}
	return delivered * unit
}

func (p Purchase) refundEstimate(at time.Time) *int64 {
	if p.Pending != nil || p.Closed {
		return nil
	}
	q, err := p.QuoteReturn(at)
	if err != nil || q.Remaining <= 0 {
		return nil
	}
	return &q.RefundCents
}
