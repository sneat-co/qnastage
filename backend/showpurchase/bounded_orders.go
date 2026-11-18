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

// BoundedOrders connects audience-verified product checkout to a financial
// rail that can enforce one paid period and an independently approved successor.
type BoundedOrders struct {
	rail          BoundedOrderRail
	keys          *QuoteKeys
	mode, account string
	now           func() time.Time
}

func NewBoundedOrders(rail BoundedOrderRail, keys *QuoteKeys, mode, account string, now func() time.Time) (*BoundedOrders, error) {
	if rail == nil || keys == nil || mode != "test" || account == "" || now == nil {
		return nil, ErrInvalid
	}
	return &BoundedOrders{rail, keys, mode, account, now}, nil
}

func (*BoundedOrders) CheckCheckoutPlan(plan string) error {
	if !(Offer{Plan: plan}).Recurring() {
		return ErrCheckoutPlanUnavailable
	}
	return nil
}

func boundedRequestOrder(scope Scope, request string) string {
	return "askstage_" + commitment([]any{scope.SpaceID, scope.PayerUserID, request})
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
	if o.ID != id || o.Scope != scope || !o.Offer.Recurring() {
		return Order{}, false, ErrConflict
	}
	return o, true, nil
}

func (b *BoundedOrders) AdmitAudienceOrder(ctx context.Context, scope Scope, request string, want AudienceOrder) (Order, error) {
	if !ValidCheckoutRequestID(request) || scope != want.Scope || !want.Offer.Recurring() {
		return Order{}, ErrInvalid
	}
	if !b.now().Before(want.AdmitBefore) {
		return Order{}, ErrPurchaseQuoteChanged
	}
	o := want.Order
	o.ID = boundedRequestOrder(scope, request)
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
	original, err := b.BindRenewalReference(ctx, o, ref)
	if err != nil {
		return "", err
	}
	if original != ref {
		return "", ErrConflict
	}
	return b.rail.OpenBoundedSetup(ctx, o.ID)
}

// These orders only support the bounded recurring checkout. Pack checkout is
// provided by the existing one-off authority.
func (*BoundedOrders) Checkout(context.Context, Order) (string, error) {
	return "", ErrCheckoutPlanUnavailable
}
