package purchase4qnastage

import (
	"context"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestPrivatePackOfferSettlementIsAccountBoundAndSingleUse(t *testing.T) {
	const offerID = "9a557ce7-641a-446e-9968-f9d593a75853"
	for plan, units := range map[string]int{"pack1": 1, "pack5": 5, "pack10": 10} {
		t.Run(plan, func(t *testing.T) {
			ctx := t.Context()
			c := newStoreCase(t)
			offers := NewPrivatePackOffers(c.db)
			order := c.auth.original
			payer := order.Scope.PayerUserID
			admin := payer
			offer := admin4qnastage.AssignedPrivatePackOffer{ID: offerID, Plan: plan, PaidMinor: 100}
			assigned, err := offers.Assign(ctx, payer, admin, offer, c.now())
			require.NoError(t, err)
			require.Equal(t, offer, assigned)
			_, err = offers.Assign(ctx, payer, admin, offer, c.now())
			require.NoError(t, err)
			_, _, err = offers.Read(ctx, "different-payer", offerID)
			require.ErrorIs(t, err, s.ErrPrivatePackOfferUnavailable)

			terms, _, err := offers.Read(ctx, payer, offerID)
			require.NoError(t, err)
			first := s.PrivatePackAttempt{SpaceID: order.Scope.SpaceID, OrderID: "expired", RequestID: "first-request"}
			require.NoError(t, offers.Bind(ctx, payer, terms, first))
			current := s.PrivatePackAttempt{SpaceID: order.Scope.SpaceID, OrderID: order.ID, RequestID: "second-request"}
			require.ErrorIs(t, offers.Bind(ctx, payer, terms, current), s.ErrPrivatePackOfferUnavailable)
			require.NoError(t, offers.ReleaseExpired(ctx, order.Scope, offerID, first.OrderID))
			require.NoError(t, offers.Bind(ctx, payer, terms, current))
			require.NoError(t, offers.Bind(ctx, payer, terms, current))
			require.NoError(t, offers.ReleaseExpired(ctx, order.Scope, offerID, first.OrderID))

			order.Offer, err = s.SelectOffer(plan, "0")
			require.NoError(t, err)
			order.DiscountCents = order.Offer.PaidCents - terms.PaidMinor
			order.DiscountCode = offerID
			order.PrivatePackOffer = true
			c.auth.original = order
			paid := c.paid
			paid.AmountCents = 100
			purchase := c.purchase
			purchase.Offer = order.Offer
			purchase.DiscountCents = order.DiscountCents
			purchase.DiscountCode = offerID
			firstPurchase := new(firstPurchasesProbe)
			c.WithFirstPurchases(firstPurchase)
			require.NoError(t, c.ApplyPaid(ctx, order, paid, func(b *s.Book) error {
				*b = append(*b, purchase)
				return nil
			}))
			require.Equal(t, []string{payer + "||" + order.ID}, firstPurchase.calls)
			require.NoError(t, offers.ReleaseExpired(ctx, order.Scope, offerID, current.OrderID))
			require.ErrorIs(t, offers.Bind(ctx, payer, terms, current), s.ErrPrivatePackOfferUnavailable)
			_, _, err = offers.Read(ctx, payer, offerID)
			require.ErrorIs(t, err, s.ErrPrivatePackOfferUnavailable)
			book, err := c.Read(ctx, order.Scope)
			require.NoError(t, err)
			require.Len(t, book, 1)
			require.Equal(t, units, book[0].Offer.Units)
			require.Equal(t, 100, book[0].AmountPaidCents())
		})
	}
}

type privateOfferFaultDB struct {
	dal.DB
	badRead  bool
	badWrite bool
}

type privateOfferFaultTx struct {
	dal.ReadwriteTransaction
	badRead  bool
	badWrite bool
}

func (d privateOfferFaultDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, privateOfferFaultTx{tx, d.badRead, d.badWrite})
	}, opts...)
}

func (tx privateOfferFaultTx) Get(ctx context.Context, rec record.Record) error {
	if tx.badRead && strings.Contains(rec.Key().String(), "/privatePackOffers/") {
		return errFundingUnavailable
	}
	return tx.ReadwriteTransaction.Get(ctx, rec)
}

func (tx privateOfferFaultTx) Set(ctx context.Context, rec record.Record) error {
	if tx.badWrite && strings.Contains(rec.Key().String(), "/privatePackOffers/") {
		return errFundingUnavailable
	}
	return tx.ReadwriteTransaction.Set(ctx, rec)
}

func TestPrivatePackOfferStorageRefusesConflictsAndFaults(t *testing.T) {
	const id = "9a557ce7-641a-446e-9968-f9d593a75853"
	c := newStoreCase(t)
	ctx := t.Context()
	order := c.auth.original
	payer := order.Scope.PayerUserID
	offers := NewPrivatePackOffers(c.db)
	terms := s.PrivatePackOffer{ID: id, Plan: "pack5", PaidMinor: 100}
	request := admin4qnastage.AssignedPrivatePackOffer{ID: id, Plan: terms.Plan, PaidMinor: terms.PaidMinor}
	attempt := s.PrivatePackAttempt{SpaceID: order.Scope.SpaceID, OrderID: order.ID, RequestID: "request"}
	_, err := offers.Assign(ctx, "", payer, request, c.now())
	require.ErrorIs(t, err, admin4qnastage.ErrBadRequest)
	_, _, err = offers.Read(ctx, payer, "")
	require.ErrorIs(t, err, s.ErrPrivatePackOfferUnavailable)
	require.ErrorIs(t, offers.Bind(ctx, payer, terms, s.PrivatePackAttempt{}), s.ErrPrivatePackOfferUnavailable)
	require.ErrorIs(t, offers.Bind(ctx, payer, terms, attempt), s.ErrPrivatePackOfferUnavailable)
	require.ErrorIs(t, offers.ReleaseExpired(ctx, s.Scope{}, id, order.ID), s.ErrInvalid)
	require.NoError(t, offers.ReleaseExpired(ctx, order.Scope, id, order.ID))

	fault := NewPrivatePackOffers(privateOfferFaultDB{DB: c.db, badRead: true})
	_, err = fault.Assign(ctx, payer, payer, request, c.now())
	require.ErrorIs(t, err, errFundingUnavailable)
	require.ErrorIs(t, fault.Bind(ctx, payer, terms, attempt), errFundingUnavailable)
	require.ErrorIs(t, fault.ReleaseExpired(ctx, order.Scope, id, order.ID), errFundingUnavailable)

	_, err = offers.Assign(ctx, payer, payer, request, c.now())
	require.NoError(t, err)
	_, err = offers.Assign(ctx, payer, "other-admin", request, c.now())
	require.ErrorIs(t, err, admin4qnastage.ErrBadRequest)
	bad := terms
	bad.PaidMinor++
	require.ErrorIs(t, offers.Bind(ctx, payer, bad, attempt), s.ErrPrivatePackOfferUnavailable)
	require.NoError(t, offers.Bind(ctx, payer, terms, attempt))
	_, held, err := offers.Read(ctx, payer, id)
	require.NoError(t, err)
	require.Equal(t, attempt, held)

	order.PrivatePackOffer = true
	order.DiscountCents = order.Offer.PaidCents - 100
	c.paid.AmountCents = 100
	c.purchase.DiscountCents = order.DiscountCents
	grant := func(book *s.Book) error {
		*book = append(*book, c.purchase)
		return nil
	}
	settle := func(code string, want error) {
		order.DiscountCode = code
		c.purchase.DiscountCode = code
		c.auth.original = order
		require.ErrorIs(t, c.ApplyPaid(ctx, order, c.paid, grant), want)
	}
	settle("invalid", s.ErrConflict)
	settle("10f76064-5274-4c1e-8c93-4e7884e9ffc5", record.ErrRecordNotFound)
	c.paid.AmountCents = 99
	settle(id, s.ErrConflict)
	c.paid.AmountCents = 100
	c.db = privateOfferFaultDB{DB: c.db, badWrite: true}
	settle(id, errFundingUnavailable)
}
