package purchase4qnastage

import (
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"math"
)

func domainQuote(q *dbo4qnastage.PurchaseReturn) *s.Quote {
	if q == nil {
		return nil
	}
	return &s.Quote{Revision: q.Revision, RefundCents: q.RefundCents, Remaining: q.Remaining}
}
func storedQuote(q *s.Quote) *dbo4qnastage.PurchaseReturn {
	if q == nil {
		return nil
	}
	return &dbo4qnastage.PurchaseReturn{Revision: q.Revision, RefundCents: q.RefundCents, Remaining: q.Remaining}
}
func domainReferralHolds(hs []dbo4qnastage.PurchaseReferralHold) []s.ReferralHold {
	if len(hs) == 0 {
		return nil
	}
	out := make([]s.ReferralHold, len(hs))
	for i, h := range hs {
		out[i] = s.ReferralHold{EarningID: h.EarningID, BeneficiarySpaceID: h.BeneficiarySpaceID, ShowID: h.ShowID}
	}
	return out
}
func storedReferralHolds(hs []s.ReferralHold) []dbo4qnastage.PurchaseReferralHold {
	if len(hs) == 0 {
		return nil
	}
	out := make([]dbo4qnastage.PurchaseReferralHold, len(hs))
	for i, h := range hs {
		out[i] = dbo4qnastage.PurchaseReferralHold{EarningID: h.EarningID, BeneficiarySpaceID: h.BeneficiarySpaceID, ShowID: h.ShowID}
	}
	return out
}
func fromPurchase(p s.Purchase) *dbo4qnastage.PurchaseDbo {
	r := &dbo4qnastage.PurchaseDbo{RenewalReference: (*dbo4qnastage.PurchaseRenewalReference)(p.RenewalReference), NextRenewal: (*dbo4qnastage.PurchaseNextRenewal)(p.NextRenewal), PayerUserID: p.Scope.PayerUserID, PayingSpaceID: p.PayingSpaceID, OrderID: p.OrderID, PaymentID: p.PaymentID, Plan: p.Offer.Plan, OfferVersion: p.Offer.OfferVersion, Currency: p.Offer.Currency, Tier: p.Offer.Tier, Units: p.Offer.Units, PaidCents: p.AmountPaidCents(), SingleCents: p.Offer.SingleCents, DiscountCents: p.DiscountCents, DiscountCode: p.DiscountCode, PaidAt: p.PaidAt, PeriodStart: p.Start, PeriodEnd: p.End, Revision: int64(p.Revision), Restricted: p.Restricted, DisputeOpen: p.DisputeOpen, DisputeLost: p.DisputeLost, Closed: p.Closed, StoppedAt: p.StoppedAt, PendingReturn: storedQuote(p.Pending), ReturnReceipt: storedQuote(p.Receipt), ReferralHolds: storedReferralHolds(p.ReferralHolds), Uses: make([]dbo4qnastage.PurchaseUse, 0, len(p.Uses))}
	for _, u := range p.Uses {
		r.Uses = append(r.Uses, dbo4qnastage.PurchaseUse{ShowID: u.ShowID, Delivered: u.Delivered})
		if u.Delivered {
			r.Delivered++
		} else {
			r.Reserved++
		}
	}
	return r
}
func toPurchase(spaceID, id string, r *dbo4qnastage.PurchaseDbo) (s.Purchase, error) {
	// S6: paidCents is the amount paid; the offer's price is it plus the
	// stored discount.
	if !validID(id) || r.DiscountCents < 0 || r.Revision < 1 || r.Revision == math.MaxInt64 || r.Delivered < 0 || r.Reserved < 0 || r.Reserved+r.Delivered != len(r.Uses) || len(r.Uses) > r.Units {
		return s.Purchase{}, s.ErrInvalid
	}
	st := s.Settlement{OrderID: r.OrderID, ID: id, PaymentID: r.PaymentID, Scope: s.Scope{SpaceID: spaceID, PayerUserID: r.PayerUserID}, Offer: s.Offer{Plan: r.Plan, OfferVersion: r.OfferVersion, Currency: r.Currency, Tier: r.Tier, Units: r.Units, PaidCents: r.PaidCents + r.DiscountCents, SingleCents: r.SingleCents}, PaidAt: r.PaidAt, Start: r.PeriodStart, End: r.PeriodEnd, DiscountCents: r.DiscountCents, DiscountCode: r.DiscountCode}
	var b s.Book
	if err := b.ApplySettlement(st); err != nil {
		return s.Purchase{}, err
	}
	p := b[0]
	p.RenewalReference = (*s.RenewalReference)(r.RenewalReference)
	p.NextRenewal = (*s.NextRenewal)(r.NextRenewal)
	// Optional next-period data is validated by the renewal authority. Keep
	// the original paid entitlement readable for booking, returns and stopping.
	p.Revision = uint64(r.Revision)
	p.PayingSpaceID = r.PayingSpaceID
	p.Closed, p.Restricted, p.DisputeOpen, p.DisputeLost, p.StoppedAt = r.Closed, r.Restricted, r.DisputeOpen, r.DisputeLost, r.StoppedAt
	p.Receipt, p.Pending, p.ReferralHolds = domainQuote(r.ReturnReceipt), domainQuote(r.PendingReturn), domainReferralHolds(r.ReferralHolds)
	p.Renewing = p.Offer.Recurring() && !p.Closed && p.StoppedAt == nil
	if p.Closed != (p.Receipt != nil) || (p.Closed && p.Pending != nil) {
		return s.Purchase{}, s.ErrInvalid
	}
	delivered := 0
	seen := map[string]bool{}
	for _, u := range r.Uses {
		if !validID(u.ShowID) || seen[u.ShowID] {
			return s.Purchase{}, s.ErrInvalid
		}
		seen[u.ShowID] = true
		p.Uses = append(p.Uses, s.Use{ShowID: u.ShowID, Delivered: u.Delivered})
		if u.Delivered {
			delivered++
		}
	}
	if delivered != r.Delivered {
		return s.Purchase{}, s.ErrInvalid
	}
	return p, nil
}
