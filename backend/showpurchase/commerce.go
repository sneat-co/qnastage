package showpurchase

import "context"

type Quote struct {
	RefundCents int64  `json:"refundCents"`
	Remaining   int64  `json:"remaining"`
	Revision    string `json:"revision"`
}

// Commerce is bound by the host only when its durable purchase store and
// Paymentus adapters are available. Every lookup and mutation MUST constrain
// both scope keys. Request IDs are idempotent within operation and payer.
type Commerce interface {
	OpenCheckout(context.Context, Scope, string, Offer) (string, error)
	Purchases(context.Context, Scope) ([]Summary, error)
	BillingSubscriptions(context.Context, Scope) ([]BillingSubscription, error)
	QuoteReturn(context.Context, Scope, string) (Quote, error)
	// ConfirmReturn verifies the quoted revision, checks eligibility under the
	// same transaction as bookings, and retires units only against a successful
	// nonzero Paymentus balance credit. A retry recovers the same result.
	ConfirmReturn(context.Context, Scope, string, string, string) (Quote, error)
	// StopRenewal disables the subsequent provider debit; it preserves all
	// grants in the settled period. Confirmation waits for provider acceptance.
	StopRenewal(context.Context, Scope, string, string) error
}
