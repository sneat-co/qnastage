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
	PurchaseID string    `json:"purchaseID"`
	Plan       string    `json:"plan"`
	Renewing   bool      `json:"renewing"`
	PeriodEnd  time.Time `json:"periodEnd"`
}

func (s *Service) BillingSubscriptions(ctx context.Context, scope Scope) ([]BillingSubscription, error) {
	book, err := s.store.Read(ctx, scope)
	if err != nil {
		return nil, err
	}
	rows := make([]BillingSubscription, 0)
	byOrder := make(map[string]int)
	for _, purchase := range book {
		if purchase.Scope != scope {
			return nil, ErrConflict
		}
		if !purchase.Offer.Recurring() {
			continue
		}
		i, found := byOrder[purchase.OrderID]
		if !found {
			i = len(rows)
			byOrder[purchase.OrderID] = i
			rows = append(rows, BillingSubscription{Plan: purchase.Offer.Plan, Renewing: true})
		}
		row := &rows[i]
		if purchase.End.After(row.PeriodEnd) {
			row.PeriodEnd, row.PurchaseID = purchase.End, purchase.ID
		}
		// Expiry closes a paid period. Only an acknowledged provider stop
		// on this order establishes that the subscription stopped renewing.
		if purchase.StoppedAt != nil {
			row.Renewing = false
		}
	}
	slices.SortFunc(rows, func(a, b BillingSubscription) int { return strings.Compare(a.PurchaseID, b.PurchaseID) })
	return rows, nil
}
