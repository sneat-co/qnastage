package purchase4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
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
