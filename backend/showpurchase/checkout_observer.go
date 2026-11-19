package showpurchase

import "context"

// OriginalCheckoutOrders reads the exact previously admitted order.
type OriginalCheckoutOrders interface {
	OriginalAudienceOrder(context.Context, Scope, string) (Order, bool, error)
}

// CheckoutObservation reads the original financial session without acquiring a
// checkout or schedule creation right. For subscriptions, the reader must match
// the reference against the one retained on the original financial order.
type CheckoutObservation func(context.Context, Order, *RenewalReference) (string, error)

type CheckoutObserver struct {
	keys    *QuoteKeys
	orders  OriginalCheckoutOrders
	observe CheckoutObservation
}

func NewCheckoutObserver(keys *QuoteKeys, orders OriginalCheckoutOrders, observe CheckoutObservation) (*CheckoutObserver, error) {
	if keys == nil || len(keys.secrets[keys.active]) < 32 || orders == nil || observe == nil {
		return nil, ErrInvalid
	}
	return &CheckoutObserver{keys, orders, observe}, nil
}

func (c *CheckoutObserver) Observe(ctx context.Context, scope Scope, channel ChannelLocator, plan, revision, request string) (string, error) {
	if scope.SpaceID == "" || scope.PayerUserID == "" || !channel.Valid() || !ValidCheckoutRequestID(request) {
		return "", ErrInvalid
	}
	claims, err := c.keys.verify(revision)
	if err != nil {
		return "", err
	}
	if claims.Binding != requestBinding(scope, channel, plan, request) || claims.Offer.Plan != plan || claims.Offer.Recurring() != (claims.Reference != nil) || (claims.Reference != nil && !claims.Reference.Valid()) {
		return "", ErrPurchaseQuoteChanged
	}
	order, found, err := c.orders.OriginalAudienceOrder(ctx, scope, request)
	if err != nil {
		return "", err
	}
	if !found {
		return "pending", nil
	}
	if order.ID != boundedRequestOrder(scope, request) || order.Scope != scope || order.Offer != claims.Offer {
		return "", ErrConflict
	}
	state, err := c.observe(ctx, order, claims.Reference)
	if err != nil {
		return "", err
	}
	switch state {
	case "open", "pending", "completed", "expired":
		return state, nil
	default:
		return "", ErrConflict
	}
}
