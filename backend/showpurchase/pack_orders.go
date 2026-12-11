package showpurchase

import (
	"context"
	"errors"
	"fmt"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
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
	// The audience checkout quotes EUR. USD registrations may coexist for
	// catalog checks but cannot open the same plan on this rail.
	for offer := range b.catalog.active {
		if offer.Plan == plan && offer.EffectiveCurrency() == packCurrency {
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
	o := Order{ID: id, Scope: sc, Offer: offer, CreatedAt: row.CreatedAt}
	if d := row.Discount; d != (p.HostedDiscount{}) {
		// S5 keeps the list price on the order; the pending order pays less.
		if offer.Recurring() || d.ListMinor != row.AmountMinor || d.AmountOffMinor <= 0 || d.AmountOffMinor >= d.ListMinor || d.CodeID == "" {
			return Order{}, ErrConflict
		}
		o.DiscountCents, o.DiscountCode = int(d.AmountOffMinor), d.CodeID
		o.PrivatePackOffer = d.Kind == p.HostedPrivateDiscount
	}
	return o, nil
}

// notAdmitted is a refusal made before the rail is asked to admit: it
// proves this call admitted nothing (ErrNotAdmitted).
func notAdmitted(err error) error { return fmt.Errorf("%w: %w", ErrNotAdmitted, err) }

// AudienceOrderID is the order an admission of request creates, so its
// first-purchase discount is reserved for that order before admission.
func (b *PackOrders) AudienceOrderID(sc Scope, request string) string {
	return boundedRequestOrder(sc, request)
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
		return Order{}, notAdmitted(err)
	}
	if !ValidCheckoutRequestID(request) || sc.PayerUserID == "" || sc.SpaceID == "" || want.Scope != sc || !want.Locator.Valid() || !want.consented() {
		return Order{}, notAdmitted(ErrInvalid)
	}
	now := b.now()
	if !now.Before(want.AdmitBefore) {
		return Order{}, notAdmitted(ErrPurchaseQuoteChanged)
	}
	if err := want.Audience.validate(want.Locator, now); err != nil {
		return Order{}, notAdmitted(err)
	}
	_, tier := const4qnastage.AudienceBand(want.Audience.Subscribers)
	if (want.Offer.OfferVersion == "" && want.Offer.Tier != tier) ||
		(want.Offer.OfferVersion != "" && want.Offer.Tier != "") ||
		want.Revision != audienceRevision(sc, want.Locator, want.Audience, want.Offer) {
		return Order{}, notAdmitted(ErrPurchaseQuoteChanged)
	}
	price, err := b.catalog.price(want.Offer)
	if err != nil {
		return Order{}, notAdmitted(err)
	}
	id := boundedRequestOrder(sc, request)
	order := p.HostedOrder{ID: id, SpaceID: sc.SpaceID, PayerUserID: sc.PayerUserID, SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor}
	if want.PrivatePackOffer {
		order.Discount = p.HostedDiscount{Kind: p.HostedPrivateDiscount, CodeID: want.DiscountCode,
			ListMinor: price.AmountMinor, AmountOffMinor: int64(want.DiscountCents)}
	} else if want.Discount != nil {
		if want.Discount.Kind == p.HostedFoundingDiscount {
			order.Discount = p.HostedDiscount{Kind: p.HostedFoundingDiscount, CodeID: want.Discount.CodeID,
				ListMinor: price.AmountMinor, AmountOffMinor: int64(want.Discount.DiscountCents)}
		} else {
			order.Discount = p.NewHostedDiscount(want.Discount.Paymentus(want.Offer.Units))
		}
	}
	order.Consent = p.HostedConsent{Version: want.ConsentVersion}
	row, err := b.rail.Admit(ctx, order)
	if err != nil {
		return Order{}, err
	}
	o, err := b.original(row, sc, id)
	if err != nil {
		return Order{}, err
	}
	if o.Offer != want.Offer || o.PrivatePackOffer != want.PrivatePackOffer ||
		(want.PrivatePackOffer && (o.DiscountCode != want.DiscountCode || o.DiscountCents != want.DiscountCents)) ||
		(!want.PrivatePackOffer && !sameDiscount(o, want.Discount)) {
		return Order{}, ErrConflict
	}
	return o, nil
}
func (b *PackOrders) Checkout(ctx context.Context, order Order) (string, error) {
	if err := b.admission.Check(); err != nil {
		return "", err
	}
	if !isCheckoutPack(order.Offer.Plan) || order.ID == "" || order.Scope.SpaceID == "" || order.Scope.PayerUserID == "" {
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
