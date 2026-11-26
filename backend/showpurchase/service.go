package showpurchase

import (
	"context"
	"strings"
	"time"
)

// Order is the owner's immutable checkout selection. The store compares the
// immutable request on replay and refuses re-use with a different selection.
type Order struct {
	ID    string
	Scope Scope
	Offer Offer
	// DiscountCents and DiscountCode are the pending pack order's frozen
	// first-purchase discount (S6): it pays Offer.PaidCents - DiscountCents.
	DiscountCents    int
	DiscountCode     string
	PrivatePackOffer bool
	// CreatedAt is when Paymentus admitted the order: its one hosted session
	// is payable until CreatedAt + HostedSessionLife.
	CreatedAt time.Time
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
	// Read retains billing history independently of current spendability.
	Read(context.Context, Scope) (Book, error)
	// ReadAvailability verifies spendable purchases against their original
	// funding. Implementations that keep both facts together can read one book.
	ReadAvailability(context.Context, Scope, time.Time) (Book, error)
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
	store     Store
	payments  Payments
	now       func() time.Time
	admission AdmissionPolicy
}

func NewService(s Store, p Payments, now func() time.Time, admission ...AdmissionPolicy) (*Service, error) {
	if s == nil || p == nil || now == nil {
		return nil, ErrInvalid
	}
	return &Service{s, p, now, admissionPolicy(admission)}, nil
}
func (s *Service) OpenCheckout(ctx context.Context, scope Scope, requestID string, offer Offer) (string, error) {
	if err := s.admission.Check(); err != nil {
		return "", err
	}
	if scope.SpaceID == "" || scope.PayerUserID == "" || requestID == "" {
		return "", ErrInvalid
	}
	current, err := SelectOffer(offer.Plan, offer.Tier)
	if err != nil || current != offer {
		return "", ErrInvalid
	}
	if offer.Recurring() {
		return "", ErrCheckoutPlanUnavailable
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
func (s *Service) Settle(ctx context.Context, paid Invoice) error { return s.settle(ctx, paid, nil) }

// SettleReviewed consumes a verified native, bounded subscription payment.
// The host verifies the original merchant, signature, period, price and funding
// from Stripe and opens its signed reference before calling this operation.
func (s *Service) SettleReviewed(ctx context.Context, paid Invoice, ref ProviderRenewalReference) error {
	if !ref.Channel.Valid() {
		return ErrInvalid
	}
	return s.settle(ctx, paid, &ref)
}

// Only the historical payment owner can attest the original unbounded rail.
type legacyRecurringStore interface {
	ApplyLegacyRecurringPayment(context.Context, Order, Invoice, func(*Book) error) error
}
type reviewedSettlementStore interface {
	ApplyReviewedPayment(context.Context, Order, Invoice, ProviderRenewalReference, func(*Book) error) error
}

func (s *Service) settle(ctx context.Context, paid Invoice, ref *ProviderRenewalReference) error {
	if paid.Currency != "EUR" || paid.OrderID == "" || paid.ID == "" || paid.PaymentID == "" || paid.PaidAt.IsZero() {
		return ErrInvalid
	}
	order, err := s.store.Order(ctx, paid.OrderID)
	if err != nil {
		return err
	}
	if strings.HasPrefix(order.ID, "qnastage_cycle_") != (ref != nil && ref.PreviousInvoice != "") {
		return ErrConflict
	}
	// The paid amount is the stored order's price less its stored discount,
	// never a client's figure.
	if order.ID != paid.OrderID || paid.AmountCents != order.Offer.PaidCents-order.DiscountCents {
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
	apply := func(b *Book) error {
		before := len(*b)
		for _, p := range *b {
			if p.RenewalReference != nil && (ref == nil || p.ID != paid.ID || *p.RenewalReference != ref.Channel) {
				return ErrConflict
			}
			if p.ID == paid.ID && ref != nil && p.RenewalReference == nil {
				return ErrConflict
			}
		}
		err := b.ApplySettlement(Settlement{OrderID: order.ID, ID: paid.ID, PaymentID: paid.PaymentID, Scope: order.Scope, Offer: order.Offer, PaidAt: paid.PaidAt, Start: paid.Start, End: paid.End, DiscountCents: order.DiscountCents, DiscountCode: order.DiscountCode})
		if err == nil && ref != nil && len(*b) > before {
			(*b)[before].RenewalReference = &ref.Channel
		}
		return err
	}
	if ref != nil {
		store, ok := s.store.(reviewedSettlementStore)
		if !ok || !order.Offer.Recurring() {
			return ErrRenewalUnavailable
		}
		return store.ApplyReviewedPayment(ctx, order, paid, *ref, apply)
	}
	if order.Offer.Recurring() {
		legacy, ok := s.store.(legacyRecurringStore)
		if !ok {
			return ErrConflict
		}
		return legacy.ApplyLegacyRecurringPayment(ctx, order, paid, apply)
	}
	return s.store.ApplyPaid(ctx, order, paid, apply)
}

func (s *Service) Purchases(ctx context.Context, scope Scope) ([]Summary, error) {
	now := s.now()
	book, err := s.store.ReadAvailability(ctx, scope, now)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(book))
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
