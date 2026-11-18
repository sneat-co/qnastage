package showpurchase

import (
	"time"

	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// PaymentusTerms exposes frozen purchase terms and current delivery facts to
// Paymentus. It also works for a previously authorized pending return.
func (p Purchase) PaymentusTerms(at time.Time) (paymentus.PurchaseReturnTerms, error) {
	facts, err := p.ReturnFacts(at)
	if err != nil {
		return paymentus.PurchaseReturnTerms{}, err
	}
	kind := paymentus.PurchaseReturnPack
	if facts.Recurring {
		kind = paymentus.PurchaseReturnPeriod
	}
	return paymentus.PurchaseReturnTerms{Kind: kind, Currency: "EUR", Revision: facts.Revision, PaidMinor: facts.PaidCents, UnitMinor: facts.SingleCents, Units: facts.Units, Used: facts.Delivered, Reserved: facts.Reserved}, nil
}

func (p Purchase) refundEstimate(at time.Time) *int64 {
	if p.Pending != nil {
		return nil
	}
	terms, err := p.PaymentusTerms(at)
	if err != nil || terms.Units <= terms.Used {
		return nil
	}
	ref := paymentus.PurchaseReturnRef{ProductID: "askstage", SpaceID: p.Scope.SpaceID, PayerUserID: p.Scope.PayerUserID, PurchaseID: p.ID}
	q, err := paymentus.QuotePurchaseReturn(ref, terms)
	if err != nil {
		return nil
	}
	return &q.AmountMinor
}
