package showpurchase

import (
	"context"
	"errors"
	"time"

	"github.com/sneat-co/askstage/backend/const4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// HostedPackRail runs within one authenticated Paymentus merchant and mode.
// An original miss must be a verified absence for this buyer and Space.
type HostedPackRail interface {
	FindPackOrder(ctx context.Context, spaceID, payerID, orderID string) (p.HostedOrder, bool, error)
	Admit(context.Context, p.HostedOrder) (p.HostedOrder, error)
	Open(ctx context.Context, spaceID, payerID, orderID string) (string, error)
}

// PackOrders implements the one-off rail for the signed audience checkout.
type PackOrders struct {
	rail      HostedPackRail
	catalog   *PackCatalog
	now       func() time.Time
	admission AdmissionPolicy
}

func NewPackOrders(rail HostedPackRail, catalog *PackCatalog, now func() time.Time, admission ...AdmissionPolicy) (*PackOrders, error) {
	if rail == nil || catalog == nil || now == nil {
		return nil, ErrInvalid
	}
	return &PackOrders{rail, catalog, now, admissionPolicy(admission)}, nil
}

func (b *PackOrders) CheckCheckoutPlan(plan string) error {
	for offer := range b.catalog.active {
		if offer.Plan == plan {
			return nil
		}
	}
	return ErrCheckoutPlanUnavailable
}
func (b *PackOrders) CheckCheckoutOffer(o Offer) error { _, err := b.catalog.price(o); return err }
func (b *PackOrders) original(row p.HostedOrder, sc Scope, id string) (Order, error) {
	if row.ID != id || row.PayerUserID != sc.PayerUserID || row.SpaceID != sc.SpaceID {
		return Order{}, ErrConflict
	}
	offer, err := b.catalog.OriginalOffer(row)
	if err != nil {
		return Order{}, err
	}
	return Order{ID: id, Scope: sc, Offer: offer}, nil
}
func (b *PackOrders) OriginalAudienceOrder(ctx context.Context, sc Scope, request string) (Order, bool, error) {
	if !ValidCheckoutRequestID(request) || sc.PayerUserID == "" || sc.SpaceID == "" {
		return Order{}, false, ErrInvalid
	}
	return b.findOriginal(ctx, sc, boundedRequestOrder(sc, request))
}

func (b *PackOrders) findOriginal(ctx context.Context, sc Scope, id string) (Order, bool, error) {
	row, found, err := b.rail.FindPackOrder(ctx, sc.SpaceID, sc.PayerUserID, id)
	if err != nil {
		return Order{}, false, err
	}
	if !found {
		if row != (p.HostedOrder{}) {
			return Order{}, false, ErrConflict
		}
		return Order{}, false, nil
	}
	o, err := b.original(row, sc, id)
	return o, err == nil, err
}
func (b *PackOrders) AdmitAudienceOrder(ctx context.Context, sc Scope, request string, want AudienceOrder) (Order, error) {
	if err := b.admission.Check(); err != nil {
		return Order{}, err
	}
	if !ValidCheckoutRequestID(request) || sc.PayerUserID == "" || sc.SpaceID == "" || want.Scope != sc || !want.Locator.Valid() {
		return Order{}, ErrInvalid
	}
	now := b.now()
	if !now.Before(want.AdmitBefore) {
		return Order{}, ErrPurchaseQuoteChanged
	}
	if err := want.Audience.validate(want.Locator, now); err != nil {
		return Order{}, err
	}
	_, tier := const4askstage.AudienceBand(want.Audience.Subscribers)
	if want.Offer.Tier != tier || want.Revision != audienceRevision(sc, want.Locator, want.Audience, want.Offer) {
		return Order{}, ErrPurchaseQuoteChanged
	}
	price, err := b.catalog.price(want.Offer)
	if err != nil {
		return Order{}, err
	}
	id := boundedRequestOrder(sc, request)
	row, err := b.rail.Admit(ctx, p.HostedOrder{ID: id, SpaceID: sc.SpaceID, PayerUserID: sc.PayerUserID, SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor})
	if err != nil {
		return Order{}, err
	}
	o, err := b.original(row, sc, id)
	if err != nil {
		return Order{}, err
	}
	if o.Offer != want.Offer {
		return Order{}, ErrConflict
	}
	return o, nil
}
func (b *PackOrders) Checkout(ctx context.Context, order Order) (string, error) {
	if err := b.admission.Check(); err != nil {
		return "", err
	}
	if !isPack(order.Offer.Plan) || order.ID == "" || order.Scope.SpaceID == "" || order.Scope.PayerUserID == "" {
		return "", ErrInvalid
	}
	original, found, err := b.findOriginal(ctx, order.Scope, order.ID)
	if err != nil {
		return "", err
	}
	if !found || original != order {
		return "", ErrConflict
	}
	url, err := b.rail.Open(ctx, order.Scope.SpaceID, order.Scope.PayerUserID, order.ID)
	if errors.Is(err, p.ErrTestHostedExpired) {
		return "", ErrCheckoutExpiredUnpaid
	}
	return url, err
}
