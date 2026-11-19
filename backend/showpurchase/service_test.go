package showpurchase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Fixture for exercising the product service with an independently frozen order.
type checkoutFixture struct {
	Payments
	book                Book
	order               Order
	storeErr            error
	openKey, checkoutID string
	quote               Quote
}

func (f *checkoutFixture) OpenOrder(_ context.Context, _ Scope, key string, _ Offer) (Order, error) {
	f.openKey = key
	return f.order, f.storeErr
}
func (f *checkoutFixture) Order(context.Context, string) (Order, error) { return f.order, f.storeErr }
func (f *checkoutFixture) ApplyPaid(_ context.Context, _ Order, _ Invoice, apply func(*Book) error) error {
	return apply(&f.book)
}
func (f *checkoutFixture) Read(context.Context, Scope) (Book, error) { return f.book, f.storeErr }
func (f *checkoutFixture) ReadAvailability(ctx context.Context, scope Scope, _ time.Time) (Book, error) {
	return f.Read(ctx, scope)
}
func (f *checkoutFixture) Checkout(_ context.Context, o Order) (string, error) {
	f.checkoutID = o.ID
	return "hosted checkout", nil
}
func (f *checkoutFixture) Quote(_ context.Context, scope Scope, id string) (Quote, error) {
	if scope != f.order.Scope || id != "invoice" {
		return Quote{}, ErrConflict
	}
	return f.quote, nil
}
func (f *checkoutFixture) Confirm(ctx context.Context, scope Scope, id, key, revision string) (Quote, error) {
	if key != "confirm" || revision != f.quote.Revision {
		return Quote{}, ErrConflict
	}
	return f.Quote(ctx, scope, id)
}

func TestCheckoutAndSettlementUseFrozenOrder(t *testing.T) {
	ctx := t.Context()
	start := time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
	scope := Scope{"space", "buyer"}
	pack, err := SelectOffer("pack5", "2")
	require.NoError(t, err)
	f := &checkoutFixture{order: Order{ID: "order", Scope: scope, Offer: pack}, quote: Quote{Revision: "1", RefundCents: int64(pack.PaidCents), Remaining: 5}}
	service, err := NewService(f, f, func() time.Time { return start })
	require.NoError(t, err)
	_, err = NewService(f, nil, time.Now)
	require.ErrorIs(t, err, ErrInvalid)
	for _, bad := range []struct {
		scope Scope
		key   string
		offer Offer
	}{
		{Scope{}, "open", pack}, {scope, "", pack}, {scope, "open", Offer{Plan: "pack5", Tier: "2", PaidCents: 1}},
	} {
		_, err = service.OpenCheckout(ctx, bad.scope, bad.key, bad.offer)
		require.ErrorIs(t, err, ErrInvalid)
	}
	require.Empty(t, f.openKey)
	f.storeErr = errors.New("order storage unavailable")
	_, err = service.OpenCheckout(ctx, scope, "open", pack)
	require.ErrorIs(t, err, f.storeErr)
	f.storeErr = nil
	f.order.Scope.PayerUserID = "other"
	_, err = service.OpenCheckout(ctx, scope, "open", pack)
	require.ErrorIs(t, err, ErrConflict)
	require.Empty(t, f.checkoutID)
	f.order.Scope = scope
	url, err := service.OpenCheckout(ctx, scope, "open", pack)
	require.NoError(t, err)
	require.Equal(t, "hosted checkout", url)
	require.Equal(t, "open", f.openKey)
	require.Equal(t, "order", f.checkoutID)
	paid := Invoice{OrderID: "order", ID: "invoice", PaymentID: "payment", Currency: "EUR", PaidAt: start, AmountCents: pack.PaidCents}
	require.ErrorIs(t, service.Settle(ctx, Invoice{}), ErrInvalid)
	f.storeErr = errors.New("order lookup unavailable")
	require.ErrorIs(t, service.Settle(ctx, paid), f.storeErr)
	f.storeErr = nil
	paid.AmountCents--
	require.ErrorIs(t, service.Settle(ctx, paid), ErrConflict)
	paid.AmountCents++
	paid.Start = start
	require.ErrorIs(t, service.Settle(ctx, paid), ErrInvalid)
	paid.Start = time.Time{}
	require.Empty(t, f.book)
	require.NoError(t, service.Settle(ctx, paid))
	require.NoError(t, service.Settle(ctx, paid))
	require.Len(t, f.book, 1)
	require.Equal(t, time.Date(2025, 2, 28, 12, 0, 0, 0, time.UTC), f.book[0].End)
	q, err := service.QuoteReturn(ctx, scope, "invoice")
	require.NoError(t, err)
	require.Equal(t, f.quote, q)
	q, err = service.ConfirmReturn(ctx, scope, "invoice", "confirm", "1")
	require.NoError(t, err)
	require.Equal(t, f.quote, q)
	require.ErrorIs(t, service.StopRenewal(ctx, scope, "invoice", "stop"), ErrConflict)
	_, err = service.Purchases(ctx, Scope{"other", "buyer"})
	require.ErrorIs(t, err, ErrConflict)
	f.storeErr = errors.New("purchase read unavailable")
	_, err = service.Purchases(ctx, scope)
	require.ErrorIs(t, err, f.storeErr)
	_, err = service.BillingSubscriptions(ctx, scope)
	require.ErrorIs(t, err, f.storeErr)
	require.ErrorIs(t, service.StopRenewal(ctx, scope, "invoice", "stop"), f.storeErr)
}

// An independent ledger can be unavailable even when the product's own
// purchase history can still be read for cancellation.
type unavailableLedger struct {
	*checkoutFixture
	wantScope Scope
	wantAt    time.Time
	err       error
}

func (f unavailableLedger) ReadAvailability(_ context.Context, scope Scope, at time.Time) (Book, error) {
	if scope != f.wantScope || !at.Equal(f.wantAt) {
		return nil, ErrInvalid
	}
	return nil, f.err
}

func TestPurchaseListDoesNotFallBackToUnverifiedHistory(t *testing.T) {
	now := time.Now()
	store := unavailableLedger{checkoutFixture: new(checkoutFixture), wantScope: Scope{"space", "buyer"}, wantAt: now, err: errors.New("funding unavailable")}
	svc, err := NewService(store, store, func() time.Time { return now })
	require.NoError(t, err)
	rows, err := svc.Purchases(t.Context(), store.wantScope)
	require.ErrorIs(t, err, store.err)
	require.Nil(t, rows)
	history, err := svc.BillingSubscriptions(t.Context(), store.wantScope)
	require.NoError(t, err)
	require.Empty(t, history)
}
