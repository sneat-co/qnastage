package showpurchase

import "context"

// ReturnIntent is the positive Paymentus quote locked to its original purchase.
// The store durably pins it before an external renewal change.
type ReturnIntent struct {
	Quote       Quote
	OrderID     string
	StopRenewal bool
	Completed   bool
}

type ReturnAuthority interface {
	// Prepare validates the original payer, current payment eligibility and exact
	// revision. It atomically locks the quote against bookings or returns its
	// original receipt on replay. Zero and stale quotes do not acquire a lock.
	Prepare(context.Context, Scope, string, string) (ReturnIntent, error)
	// StopOrder acknowledges the exact provider subscription, idempotently.
	StopOrder(context.Context, Scope, string) error
	// Settle rechecks payment eligibility and the locked quote, then credits the
	// shared wallet and retires the entitlements in the same transaction.
	SettleReturn(context.Context, Scope, string, Quote) error
}

// ConfirmPurchaseReturn can resume a durable accepted intent after interruption
// between provider cancellation and the wallet transaction. A nonzero return
// is complete only once both steps have succeeded.
func ConfirmPurchaseReturn(ctx context.Context, authority ReturnAuthority, scope Scope, id, revision string) (Quote, error) {
	intent, err := authority.Prepare(ctx, scope, id, revision)
	if err != nil {
		return Quote{}, err
	}
	if intent.OrderID == "" || intent.Quote.RefundCents <= 0 || intent.Quote.Revision != revision {
		return Quote{}, ErrConflict
	}
	if !intent.Completed {
		if intent.StopRenewal {
			if err := authority.StopOrder(ctx, scope, intent.OrderID); err != nil {
				return Quote{}, err
			}
		}
		if err := authority.SettleReturn(ctx, scope, id, intent.Quote); err != nil {
			return Quote{}, err
		}
	}
	return intent.Quote, nil
}
