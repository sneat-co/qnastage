package showpurchase

import (
	"context"
	"testing"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

type privatePackFixture struct {
	payer      string
	offer      PrivatePackOffer
	held       PrivatePackAttempt
	releaseErr error
}

func (f *privatePackFixture) Read(_ context.Context, payer, id string) (PrivatePackOffer, PrivatePackAttempt, error) {
	if payer != f.payer || id != f.offer.ID {
		return PrivatePackOffer{}, PrivatePackAttempt{}, ErrPrivatePackOfferUnavailable
	}
	return f.offer, f.held, nil
}

func (f *privatePackFixture) Bind(_ context.Context, payer string, offer PrivatePackOffer, attempt PrivatePackAttempt) error {
	if payer != f.payer || offer != f.offer || (f.held != (PrivatePackAttempt{}) && f.held != attempt) {
		return ErrPrivatePackOfferUnavailable
	}
	f.held = attempt
	return nil
}

func (f *privatePackFixture) ReleaseExpired(_ context.Context, _ Scope, _, order string) error {
	if f.releaseErr != nil {
		return f.releaseErr
	}
	if f.held.OrderID == order {
		f.held = PrivatePackAttempt{}
	}
	return nil
}

func TestPrivatePackOfferSignedCheckout(t *testing.T) {
	const id = "9a557ce7-641a-446e-9968-f9d593a75853"
	ctx := t.Context()
	c, rail, firstDiscount, scope, locator := discountedPacks(t)
	offers := &privatePackFixture{payer: scope.PayerUserID, offer: PrivatePackOffer{ID: id, Plan: "pack5", PaidMinor: 100}}
	c.WithPrivatePackOffers(offers)
	otherPayer := Scope{SpaceID: scope.SpaceID, PayerUserID: "other"}
	_, err := c.QuotePrivatePack(ctx, otherPayer, locator, "pack5", "first", id)
	require.ErrorIs(t, err, ErrPrivatePackOfferUnavailable)
	quote, err := c.QuotePrivatePack(ctx, scope, locator, "pack5", "first", id)
	require.NoError(t, err)
	require.Equal(t, &offers.offer, quote.PrivatePackOffer)
	require.Nil(t, quote.Discount)
	require.Empty(t, firstDiscount.quoted)
	_, err = c.Confirm(ctx, otherPayer, locator, "pack5", quote.Revision, "first", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	_, err = c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "other-request", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Zero(t, rail.admissions)

	url, err := c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "first", consented)
	require.NoError(t, err)
	require.Equal(t, "hosted", url)
	require.Equal(t, p.HostedPrivateDiscount, rail.row.Discount.Kind)
	require.Equal(t, int64(100), rail.row.PaidMinor())
	require.Equal(t, 1, rail.admissions)
	reissued, err := c.QuotePrivatePack(ctx, scope, locator, "pack5", "another-browser", id)
	require.NoError(t, err)
	require.Equal(t, "first", reissued.RequestID)
	require.NoError(t, err)
	_, err = c.Confirm(ctx, scope, locator, "pack5", reissued.Revision, reissued.RequestID, consented)
	require.NoError(t, err)
	require.Equal(t, 1, rail.admissions)
}

func TestPrivatePackOfferFailClosedAndReleaseOnlyProvenExpiry(t *testing.T) {
	const id = "9a557ce7-641a-446e-9968-f9d593a75853"
	ctx := t.Context()
	c, rail, _, scope, locator := discountedPacks(t)
	_, err := c.QuotePrivatePack(ctx, scope, locator, "pack5", "original", id)
	require.ErrorIs(t, err, ErrPrivatePackOfferUnavailable)
	require.ErrorIs(t, c.bindPrivatePack(ctx, new(AudienceOrder), "original", PrivatePackOffer{}), ErrPrivatePackOfferUnavailable)
	_, err = c.checkout(ctx, Order{PrivatePackOffer: true})
	require.ErrorIs(t, err, ErrPrivatePackOfferUnavailable)

	offers := &privatePackFixture{payer: scope.PayerUserID, offer: PrivatePackOffer{ID: id, Plan: "pack5", PaidMinor: 100}}
	c.WithPrivatePackOffers(offers)
	quote, err := c.QuotePrivatePack(ctx, scope, locator, "pack5", "original", id)
	require.NoError(t, err)
	offers.held = PrivatePackAttempt{SpaceID: "other-space", RequestID: "other", OrderID: "other"}
	_, err = c.QuotePrivatePack(ctx, scope, locator, "pack5", "original", id)
	require.ErrorIs(t, err, ErrPrivatePackOfferUnavailable)
	_, err = c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "original", consented)
	require.ErrorIs(t, err, ErrPrivatePackOfferUnavailable)

	offers.held = PrivatePackAttempt{}
	rail.openErr = p.ErrTestHostedExpired
	offers.releaseErr = ErrConflict
	_, err = c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "original", consented)
	require.ErrorIs(t, err, ErrConflict)
	require.NotEmpty(t, offers.held)
	offers.releaseErr = nil
	_, err = c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "original", consented)
	require.ErrorIs(t, err, ErrCheckoutExpiredUnpaid)
	require.Empty(t, offers.held)
}
