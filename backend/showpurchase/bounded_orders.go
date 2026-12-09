package showpurchase

import (
	"context"
	"time"
)

// BoundedOrderRail admits a verified first subscription period with immutable
// terms before any provider call. Concurrent admits keep the first reference.
// The owner authorizes the payer and verifies the original order on each read.
type BoundedOrderRail interface {
	ReadBoundedOrder(context.Context, Scope, string) (Order, bool, error)
	AdmitBoundedOrder(context.Context, Order, string) (Order, error)
	ReadBoundedReference(context.Context, Order) (string, error)
	OpenBoundedSetup(context.Context, string) (string, error)
}

// PackOrderRail adds one-off checkout on the same original order namespace.
type PackOrderRail interface {
	AdmitPackOrder(context.Context, Order) (Order, error)
	OpenPackCheckout(context.Context, string) (string, error)
}

// BoundedOrders connects audience-verified product checkout to a financial
// rail that can enforce one paid period and an independently approved successor.
type BoundedOrders struct {
	rail          BoundedOrderRail
	keys          *QuoteKeys
	mode, account string
	now           func() time.Time
	admission     AdmissionPolicy
}

func NewBoundedOrders(rail BoundedOrderRail, keys *QuoteKeys, mode, account string, now func() time.Time, admission ...AdmissionPolicy) (*BoundedOrders, error) {
	if rail == nil || keys == nil || (mode != "test" && mode != "live") || account == "" || now == nil {
		return nil, ErrInvalid
	}
	return &BoundedOrders{rail, keys, mode, account, now, admissionPolicy(admission)}, nil
}

func (b *BoundedOrders) packRail(plan string) (PackOrderRail, bool) {
	rail, ok := b.rail.(PackOrderRail)
	return rail, ok && isCheckoutPack(plan)
}

func (b *BoundedOrders) CheckCheckoutPlan(plan string) error {
	if _, ok := b.packRail(plan); ok {
		return nil
	}
	if !(Offer{Plan: plan}).Recurring() {
		return ErrCheckoutPlanUnavailable
	}
	if checker, ok := b.rail.(interface{ CheckCheckoutPlan(string) error }); ok {
		return checker.CheckCheckoutPlan(plan)
	}
	return nil
}

func boundedRequestOrder(scope Scope, request string) string {
	return "qnastage_" + commitment([]any{scope.SpaceID, scope.PayerUserID, request})
}

func (b *BoundedOrders) OriginalAudienceOrder(ctx context.Context, scope Scope, request string) (Order, bool, error) {
	if !ValidCheckoutRequestID(request) || scope.SpaceID == "" || scope.PayerUserID == "" {
		return Order{}, false, ErrInvalid
	}
	id := boundedRequestOrder(scope, request)
	o, found, err := b.rail.ReadBoundedOrder(ctx, scope, id)
	if err != nil {
		return Order{}, false, err
	}
	if !found {
		if o != (Order{}) {
			return Order{}, false, ErrConflict
		}
		return Order{}, false, nil
	}
	_, isPackOrder := b.packRail(o.Offer.Plan)
	if o.ID != id || o.Scope != scope || (!o.Offer.Recurring() && !isPackOrder) {
		return Order{}, false, ErrConflict
	}
	return o, true, nil
}

func (b *BoundedOrders) AdmitAudienceOrder(ctx context.Context, scope Scope, request string, want AudienceOrder) (Order, error) {
	if err := b.admission.Check(); err != nil {
		return Order{}, err
	}
	if !ValidCheckoutRequestID(request) || scope != want.Scope || b.CheckCheckoutPlan(want.Offer.Plan) != nil || !want.consented() {
		return Order{}, ErrInvalid
	}
	if !b.now().Before(want.AdmitBefore) {
		return Order{}, ErrPurchaseQuoteChanged
	}
	o := want.Order
	o.ID = boundedRequestOrder(scope, request)
	ctx = WithCheckoutConsent(ctx, want.ConsentVersion)
	if pack, ok := b.packRail(o.Offer.Plan); ok {
		got, err := pack.AdmitPackOrder(ctx, o)
		if err != nil {
			return Order{}, err
		}
		if got != o {
			return Order{}, ErrConflict
		}
		return got, nil
	}
	ref := ProviderRenewalReference{Channel: RenewalReference{Platform: want.Audience.Platform, ChannelID: want.Audience.ChannelID}}
	token, err := b.keys.SealRenewalReference(b.mode, b.account, o, ref)
	if err != nil {
		return Order{}, err
	}
	got, err := b.rail.AdmitBoundedOrder(ctx, o, token)
	if err != nil {
		return Order{}, err
	}
	if got != o {
		return Order{}, ErrConflict
	}
	return got, nil
}

func (b *BoundedOrders) BindRenewalReference(ctx context.Context, o Order, _ RenewalReference) (RenewalReference, error) {
	token, err := b.rail.ReadBoundedReference(ctx, o)
	if err != nil {
		return RenewalReference{}, err
	}
	ref, err := b.keys.OpenRenewalReference(b.mode, b.account, o, token)
	if err != nil {
		return RenewalReference{}, err
	}
	if ref.PreviousInvoice != "" {
		return RenewalReference{}, ErrConflict
	}
	return ref.Channel, nil
}

func (b *BoundedOrders) CheckoutReviewedSubscription(ctx context.Context, o Order, ref RenewalReference) (string, error) {
	if err := b.admission.Check(); err != nil {
		return "", err
	}
	original, err := b.BindRenewalReference(ctx, o, ref)
	if err != nil {
		return "", err
	}
	if original != ref {
		return "", ErrConflict
	}
	return b.rail.OpenBoundedSetup(ctx, o.ID)
}

// Checkout opens only one-off orders. Recurring orders use the bounded setup.
func (b *BoundedOrders) Checkout(ctx context.Context, order Order) (string, error) {
	if err := b.admission.Check(); err != nil {
		return "", err
	}
	rail, ok := b.packRail(order.Offer.Plan)
	if !ok {
		return "", ErrCheckoutPlanUnavailable
	}
	return rail.OpenPackCheckout(ctx, order.ID)
}
