package showpurchase

import (
	"context"
	"errors"
	"regexp"
)

var ErrPrivatePackOfferUnavailable = errors.New("private pack offer unavailable")

var privatePackOfferID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func ValidPrivatePackOfferID(id string) bool { return privatePackOfferID.MatchString(id) }

type PrivatePackOffer struct {
	ID        string `json:"id"`
	Plan      string `json:"plan"`
	PaidMinor int    `json:"paidMinor"`
}

func (p PrivatePackOffer) validFor(o Offer) bool {
	return ValidPrivatePackOfferID(p.ID) && isPack(o.Plan) && o.Plan == p.Plan &&
		p.PaidMinor >= 50 && p.PaidMinor < o.PaidCents
}

type PrivatePackAttempt struct {
	SpaceID   string
	RequestID string
	OrderID   string
}

// PrivatePackOffers reserves one order across all of a buyer's Spaces.
// ReleaseExpired is called only for an original order Paymentus has proven
// can no longer be paid. A paid order remains bound permanently.
type PrivatePackOffers interface {
	Read(ctx context.Context, payerID, offerID string) (PrivatePackOffer, PrivatePackAttempt, error)
	Bind(ctx context.Context, payerID string, offer PrivatePackOffer, attempt PrivatePackAttempt) error
	ReleaseExpired(ctx context.Context, scope Scope, offerID, orderID string) error
}

func (c *AudienceCheckout) WithPrivatePackOffers(offers PrivatePackOffers) *AudienceCheckout {
	c.privateOffers = offers
	return c
}

func (c *AudienceCheckout) QuotePrivatePack(ctx context.Context, scope Scope, locator ChannelLocator, plan, requestID, offerID string) (AudienceQuote, error) {
	return c.quote(ctx, scope, locator, plan, requestID, nil, offerID)
}

func (c *AudienceCheckout) privatePack(ctx context.Context, scope Scope, o Offer, offerID, requestID string) (PrivatePackOffer, string, error) {
	if _, ok := c.orders.(audienceOrderIDs); !ok || c.privateOffers == nil || !ValidPrivatePackOfferID(offerID) {
		return PrivatePackOffer{}, "", ErrPrivatePackOfferUnavailable
	}
	promo, held, err := c.privateOffers.Read(ctx, scope.PayerUserID, offerID)
	if err != nil {
		return PrivatePackOffer{}, "", err
	}
	if promo.ID != offerID || !promo.validFor(o) || (held.SpaceID != "" && held.SpaceID != scope.SpaceID) {
		return PrivatePackOffer{}, "", ErrPrivatePackOfferUnavailable
	}
	if held.RequestID != "" {
		requestID = held.RequestID
	}
	return promo, requestID, nil
}

func (c *AudienceCheckout) bindPrivatePack(ctx context.Context, want *AudienceOrder, requestID string, offer PrivatePackOffer) error {
	ids, ok := c.orders.(audienceOrderIDs)
	if !ok || c.privateOffers == nil || !offer.validFor(want.Offer) {
		return ErrPrivatePackOfferUnavailable
	}
	attempt := PrivatePackAttempt{
		SpaceID: want.Scope.SpaceID, RequestID: requestID,
		OrderID: ids.AudienceOrderID(want.Scope, requestID),
	}
	if err := c.privateOffers.Bind(ctx, want.Scope.PayerUserID, offer, attempt); err != nil {
		return err
	}
	want.PrivatePackOffer = true
	want.DiscountCode = offer.ID
	want.DiscountCents = want.Offer.PaidCents - offer.PaidMinor
	return nil
}

func matchesQuotedOrder(order Order, claims quoteClaims) bool {
	if p := claims.PrivatePackOffer; p != nil {
		return order.PrivatePackOffer && p.validFor(order.Offer) &&
			order.DiscountCode == p.ID && order.DiscountCents == order.Offer.PaidCents-p.PaidMinor
	}
	return !order.PrivatePackOffer && sameDiscount(order, claims.Discount)
}
