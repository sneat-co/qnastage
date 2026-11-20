package showpurchase

import (
	"context"
	"time"
)

// RenewalSuccessor carries one commercially authorized period into the financial
// authority. Its signed reference binds the immutable original channel and invoice.
// Only Paymentus can claim a provider write or confirm a paid successor.
type RenewalSuccessor struct {
	PreviousOrderID string
	PreviousInvoice string
	Order           Order
	StartsAt        time.Time
	Revision        string
	Reference       string
}

// PrepareSuccessor remeasures the channel and builds the immutable successor in
// the same product transaction that records authorization. Repeated preparation
// yields the same order ID. Preparation alone never submits a provider request.
// mode ("test" or "live") and account are the provider rail the successor is
// admitted on: the reference is sealed for them, so only that rail opens it.
func (r *Renewals) PrepareSuccessor(ctx context.Context, scope Scope, invoice string, keys *QuoteKeys, mode, account string) (RenewalSuccessor, error) {
	child, _, err := r.PrepareReviewedSuccessor(ctx, scope, invoice, keys, mode, account)
	return child, err
}

// PrepareReviewedSuccessor also returns the committed commercial quote when a
// changed price needs the original buyer's approval. No second audience read
// is needed to notify them about that exact revision.
func (r *Renewals) PrepareReviewedSuccessor(ctx context.Context, scope Scope, invoice string, keys *QuoteKeys, mode, account string) (RenewalSuccessor, RenewalQuote, error) {
	if err := r.admission.Check(); err != nil {
		return RenewalSuccessor{}, RenewalQuote{}, err
	}
	if keys == nil {
		return RenewalSuccessor{}, RenewalQuote{}, ErrInvalid
	}
	var child RenewalSuccessor
	quote, err := r.authorize(ctx, scope, invoice, func(p Purchase, offer Offer, _ bool) error {
		o := Order{ID: NextRenewalOrderID(p), Scope: p.Scope, Offer: offer}
		ref := ProviderRenewalReference{Channel: *p.RenewalReference, PreviousInvoice: p.ID}
		token, err := keys.SealRenewalReference(mode, account, o, ref)
		if err != nil {
			return err
		}
		child = RenewalSuccessor{PreviousOrderID: p.OrderID, PreviousInvoice: p.ID, Order: o, StartsAt: p.End, Revision: p.NextRenewal.QuotedRevision, Reference: token}
		return nil
	})
	if err != nil {
		return RenewalSuccessor{}, quote, err
	}
	return child, quote, nil
}
