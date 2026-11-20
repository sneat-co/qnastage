package purchase4askstage

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/stretchr/testify/require"
)

type firstPurchasesProbe struct {
	err   error
	calls []string
}

func (p *firstPurchasesProbe) PrepareFirstPurchaseTx(_ context.Context, _ dal.ReadwriteTransaction, payer, code, chargeRef string, _ time.Time) (*f.FirstPurchaseStep, error) {
	p.calls = append(p.calls, payer+"|"+code+"|"+chargeRef)
	return nil, p.err
}

func TestPackSettlementRecordsTheFirstPurchase(t *testing.T) {
	c := newStoreCase(t)
	probe := &firstPurchasesProbe{err: errFundingUnavailable}
	require.Same(t, c.Store, c.WithFirstPurchases(probe))
	o := c.auth.original
	grant := func(b *s.Book) error { *b = append(*b, c.purchase); return nil }
	require.ErrorIs(t, c.ApplyPaid(t.Context(), o, c.paid, grant), errFundingUnavailable)
	book, err := c.Read(t.Context(), o.Scope)
	require.NoError(t, err)
	require.Empty(t, book) // the grant rolled back with it
	probe.err = nil
	require.NoError(t, c.ApplyPaid(t.Context(), o, c.paid, grant))
	require.NoError(t, c.ApplyPaid(t.Context(), o, c.paid, func(*s.Book) error { return nil })) // a replay grants nothing
	require.Equal(t, []string{"payerA||orderA", "payerA||orderA"}, probe.calls)
}

func TestDiscountedPackPurchaseRecordKeepsItsDiscount(t *testing.T) {
	c := newStoreCase(t)
	o := c.auth.original
	o.DiscountCents, o.DiscountCode = 1000, "ABCDEFGH"
	c.purchase.DiscountCents, c.purchase.DiscountCode = 1000, "ABCDEFGH"
	r := fromPurchase(c.purchase)
	require.Equal(t, 1000, r.DiscountCents)
	require.Equal(t, o.Offer.PaidCents-1000, r.PaidCents) // S6: paidCents stays the amount paid
	back, err := toPurchase("spacealpha", c.purchase.ID, r)
	require.NoError(t, err)
	require.Equal(t, c.purchase.Settlement, back.Settlement)
	require.Equal(t, o.Offer.PaidCents-1000, back.AmountPaidCents())
}

func TestAStoredNegativeDiscountIsInvalid(t *testing.T) {
	c := newStoreCase(t)
	r := fromPurchase(c.purchase)
	r.DiscountCents = -1
	_, err := toPurchase("spacealpha", c.purchase.ID, r)
	require.ErrorIs(t, err, s.ErrInvalid)
}

func TestASettledPurchaseMustKeepItsOrdersDiscount(t *testing.T) {
	c := newStoreCase(t)
	o := c.auth.original
	grant := func(b *s.Book) error {
		p := c.purchase
		p.DiscountCents, p.DiscountCode = 1000, "ABCDEFGH" // not the order's
		*b = append(*b, p)
		return nil
	}
	require.ErrorIs(t, c.ApplyPaid(t.Context(), o, c.paid, grant), s.ErrConflict)
}

// A creator pack settled with the first-purchase marker (discounts off)
// records the payer's first purchase once; a nil marker binds nothing.
func TestACreatorPackSettledUnderTheMarkerRecordsTheFirstPurchase(t *testing.T) {
	c := newStoreCase(t)
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: bytes.Repeat([]byte("k"), 32), Now: c.now})
	require.NoError(t, err)
	firstAt := func() *time.Time {
		var st *discount4invitus.FirstDiscountState
		require.NoError(t, c.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			var err error
			st, err = svc.ReadFirstDiscountTx(ctx, tx, f.DiscountProductID, "payerA", "")
			return err
		}))
		return st.User.FirstPurchaseAt
	}
	// The typed-nil hazard: a nil marker (NewFirstPurchaseMarker(nil)) or desk
	// is unbound, not a recorder.
	require.True(t, c.WithFirstPurchases(f.NewFirstPurchaseMarker(nil)).first == nil) // the interface itself is nil
	var desk FirstPurchases = (*f.FirstDiscountDesk)(nil)                             // a nil desk through an interface
	require.True(t, reflect.ValueOf(desk).Kind() == reflect.Pointer)                  // the interface is non-nil: it holds a pointer
	require.True(t, c.WithFirstPurchases(desk).first == nil)
	o := c.auth.original
	// Bound to nothing, a pack still settles.
	unbound := newStoreCase(t)
	require.True(t, unbound.WithFirstPurchases(desk).first == nil)
	require.NoError(t, unbound.ApplyPaid(t.Context(), unbound.auth.original, unbound.paid, func(b *s.Book) error { *b = append(*b, unbound.purchase); return nil }))
	c.WithFirstPurchases(f.NewFirstPurchaseMarker(svc))
	require.Nil(t, firstAt())
	require.NoError(t, c.ApplyPaid(t.Context(), o, c.paid, func(b *s.Book) error { *b = append(*b, c.purchase); return nil }))
	at := firstAt()
	require.NotNil(t, at)
	require.True(t, at.Equal(c.paid.PaidAt))
	// A later paid purchase leaves the first one as it is.
	require.NoError(t, c.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		step, err := c.first.PrepareFirstPurchaseTx(ctx, tx, "payerA", "", "orderB", c.paid.PaidAt.Add(48*time.Hour))
		if err != nil {
			return err
		}
		return step.Write(ctx, tx)
	}))
	require.True(t, firstAt().Equal(c.paid.PaidAt))
}
