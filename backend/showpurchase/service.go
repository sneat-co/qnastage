package showpurchase

import (
	"context"
	"time"
)

// Order is the owner's immutable checkout selection. The store compares the
// immutable request on replay and refuses re-use with a different selection.
type Order struct {
	ID    string
	Scope Scope
	Offer Offer
}

// Invoice is supplied exclusively by verified Paymentus ingress; order ID and
// invoice identity must come from the provider binding established at Open.
type Invoice struct {
	ID, PaymentID, OrderID, Currency string
	AmountCents                      int
	PaidAt, Start, End               time.Time
}
type Store interface {
	OpenOrder(context.Context, Scope, string, Offer) (Order, error)
	Order(context.Context, string) (Order, error)
	// ApplyPaid must serialize against all other mutations including
	// Paymentus returns and bookings. Replays of a settlement identify the same
	// paid invoice in its original scope. Exceptions roll back every write.
	ApplyPaid(context.Context, Order, Invoice, func(*Book) error) error
	Read(context.Context, Scope) (Book, error)
}
type Payments interface {
	Checkout(context.Context, Order) (string, error)
	Quote(context.Context, Scope, string) (Quote, error)
	// Confirm acts on the exact authenticated snapshot, returning its saved
	// receipt on replay. The host's Paymentus store credits the shared wallet,
	// applies Purchase.ApplyReturn and records cancellation of future renewal.
	Confirm(context.Context, Scope, string, string, string) (Quote, error)
	// Stop targets the original order across all its invoices. The billing owner
	// verifies the original payer, acknowledges provider stop, then records it.
	Stop(context.Context, Scope, string, string) error
}
type Service struct {
	store    Store
	payments Payments
	now      func() time.Time
}

func NewService(s Store, p Payments, now func() time.Time) (*Service, error) {
	if s == nil || p == nil || now == nil {
		return nil, ErrInvalid
	}
	return &Service{s, p, now}, nil
}
func (s *Service) OpenCheckout(ctx context.Context, scope Scope, requestID string, offer Offer) (string, error) {
	if scope.SpaceID == "" || scope.PayerUserID == "" || requestID == "" {
		return "", ErrInvalid
	}
	current, err := SelectOffer(offer.Plan, offer.Tier)
	if err != nil || current != offer {
		return "", ErrInvalid
	}
	order, err := s.store.OpenOrder(ctx, scope, requestID, offer)
	if err != nil {
		return "", err
	}
	if order.ID == "" || order.Scope != scope || order.Offer.Plan != offer.Plan || order.Offer.Tier != offer.Tier {
		return "", ErrConflict
	}
	return s.payments.Checkout(ctx, order)
}
func (s *Service) Settle(ctx context.Context, paid Invoice) error {
	if paid.Currency != "EUR" || paid.OrderID == "" || paid.ID == "" || paid.PaymentID == "" || paid.PaidAt.IsZero() {
		return ErrInvalid
	}
	order, err := s.store.Order(ctx, paid.OrderID)
	if err != nil {
		return err
	}
	if order.ID != paid.OrderID || paid.AmountCents != order.Offer.PaidCents {
		return ErrConflict
	}
	if !order.Offer.Recurring() {
		// Pack validity starts at the verified payment time, never a client date.
		if !paid.Start.IsZero() || !paid.End.IsZero() {
			return ErrInvalid
		}
		paid.Start = paid.PaidAt.UTC()
		paid.End = anniversary(paid.Start, 12)
	}
	return s.store.ApplyPaid(ctx, order, paid, func(b *Book) error {
		return b.ApplySettlement(Settlement{OrderID: order.ID, ID: paid.ID, PaymentID: paid.PaymentID, Scope: order.Scope, Offer: order.Offer, PaidAt: paid.PaidAt, Start: paid.Start, End: paid.End})
	})
}
func (s *Service) Purchases(ctx context.Context, scope Scope) ([]Summary, error) {
	book, err := s.store.Read(ctx, scope)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(book))
	now := s.now()
	for _, p := range book {
		if p.Scope != scope {
			return nil, ErrConflict
		}
		summary := p.Summary(now)
		summary.RefundEstimateCents = p.refundEstimate(now)
		out = append(out, summary)
	}
	return out, nil
}
func (s *Service) QuoteReturn(ctx context.Context, scope Scope, id string) (Quote, error) {
	return s.payments.Quote(ctx, scope, id)
}
func (s *Service) ConfirmReturn(ctx context.Context, scope Scope, id, key, rev string) (Quote, error) {
	return s.payments.Confirm(ctx, scope, id, key, rev)
}
func (s *Service) StopRenewal(ctx context.Context, scope Scope, id, key string) error {
	book, err := s.store.Read(ctx, scope)
	if err != nil {
		return err
	}
	purchase, err := book.Find(scope, id)
	if err != nil {
		return err
	}
	if !purchase.Offer.Recurring() {
		return ErrConflict
	}
	return s.payments.Stop(ctx, scope, purchase.OrderID, key)
}
