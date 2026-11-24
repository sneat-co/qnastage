package purchase4qnastage

import (
	"context"

	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

// RequestOrderReader resolves the same immutable Paymentus order ID used by
// OpenOrder for this payer, Space and request. Only a verified missing order
// returns found=false. Malformed bindings and unavailable reads return errors.
type RequestOrderReader interface {
	FindRequestOrder(context.Context, s.Scope, string) (s.Order, bool, error)
}

// PackOrders uses the existing financial order as the entire durable pack
// admission. The signed confirmation token carries the original verified terms.
// This adapter cannot authorize a subscription with an unattended renewal.
type PackOrders struct {
	store  *Store
	reader RequestOrderReader
}

func (store *Store) PackOrders(reader RequestOrderReader) (*PackOrders, error) {
	if reader == nil {
		return nil, s.ErrInvalid
	}
	return &PackOrders{store: store, reader: reader}, nil
}
func (p *PackOrders) CheckCheckoutPlan(plan string) error {
	if plan != "pack1" && plan != "pack5" && plan != "pack10" {
		return s.ErrCheckoutPlanUnavailable
	}
	return nil
}

func (p *PackOrders) OriginalAudienceOrder(ctx context.Context, scope s.Scope, request string) (s.Order, bool, error) {
	if !validScope(scope) || !validID(request) {
		return s.Order{}, false, s.ErrInvalid
	}
	o, found, err := p.reader.FindRequestOrder(ctx, scope, request)
	if err != nil {
		return s.Order{}, false, err
	}
	if !found {
		if o != (s.Order{}) {
			return s.Order{}, false, s.ErrConflict
		}
		return s.Order{}, false, nil
	}
	if o.Scope != scope || o.ID == "" || o.Offer.Recurring() {
		return s.Order{}, false, s.ErrConflict
	}
	return o, true, nil
}
func (p *PackOrders) AdmitAudienceOrder(ctx context.Context, scope s.Scope, request string, want s.AudienceOrder) (s.Order, error) {
	if !validID(request) || !validScope(scope) || scope != want.Scope || p.CheckCheckoutPlan(want.Offer.Plan) != nil {
		return s.Order{}, s.ErrInvalid
	}
	if !p.store.now().Before(want.AdmitBefore) {
		return s.Order{}, s.ErrPurchaseQuoteChanged
	}
	return p.store.OpenOrder(ctx, scope, request, want.Offer)
}
