package showpurchase

import (
	"context"
	"slices"
	"strings"
	"time"
)

// BillingSubscription identifies the latest paid invoice for one provider
// subscription. Its purchaseID remains usable for cancellation after expiry.
type BillingSubscription struct {
	PurchaseID      string    `json:"purchaseID"`
	Plan            string    `json:"plan"`
	Renewing        bool      `json:"renewing"`
	RenewalDecision string    `json:"renewalDecision,omitempty"`
	PeriodEnd       time.Time `json:"periodEnd"`
}

// A repriced provider cycle has its own immutable financial order under the
// same subscription. Its predecessor was verified before granting it.
func (b Book) seriesRoots() map[string]string {
	parents := map[string]string{}
	for _, p := range b {
		if p.RenewalReference != nil && p.NextRenewal != nil && p.NextRenewal.Decision == RenewalAuthorized {
			parents[NextRenewalOrderID(p)] = p.OrderID
		}
	}
	roots := map[string]string{}
	for _, p := range b {
		root := p.OrderID
		for parents[root] != "" {
			root = parents[root]
		}
		roots[p.OrderID] = root
	}
	return roots
}

func (s *Service) BillingSubscriptions(ctx context.Context, scope Scope) ([]BillingSubscription, error) {
	book, err := s.store.Read(ctx, scope)
	if err != nil {
		return nil, err
	}
	rows := make([]BillingSubscription, 0)
	byOrder := make(map[string]int)
	roots := book.seriesRoots()
	for _, purchase := range book {
		if purchase.Scope != scope {
			return nil, ErrConflict
		}
		if !purchase.Offer.Recurring() {
			continue
		}
		group := roots[purchase.OrderID]
		i, found := byOrder[group]
		if !found {
			i = len(rows)
			byOrder[group] = i
			rows = append(rows, BillingSubscription{Plan: purchase.Offer.Plan, Renewing: true})
		}
		row := &rows[i]
		if purchase.End.After(row.PeriodEnd) {
			row.PeriodEnd, row.PurchaseID = purchase.End, purchase.ID
			if purchase.RenewalReference != nil {
				row.RenewalDecision = "review_due"
				if !purchase.ValidRenewalState() {
					row.RenewalDecision = "review_unavailable"
				} else if purchase.NextRenewal != nil {
					row.RenewalDecision = purchase.NextRenewal.Decision
				}
			}
		}
		// Expiry closes a paid period. Only an acknowledged provider stop
		// on this order establishes that the subscription stopped renewing.
		if purchase.StoppedAt != nil {
			row.Renewing = false
		}
	}
	// A bounded subscription with no authorized successor expires at the
	// end of its latest paid phase even when no webhook or runner responds.
	for i := range rows {
		row := &rows[i]
		if row.RenewalDecision != "" && !row.Renewing {
			row.RenewalDecision = "stopped"
		}
		if row.RenewalDecision != "" && !s.now().Before(row.PeriodEnd) {
			if row.Renewing && row.RenewalDecision == RenewalAuthorized {
				row.RenewalDecision = "payment_unconfirmed"
			}
			row.Renewing = false
		}
	}
	slices.SortFunc(rows, func(a, b BillingSubscription) int { return strings.Compare(a.PurchaseID, b.PurchaseID) })
	return rows, nil
}
