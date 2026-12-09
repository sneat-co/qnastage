package showpurchase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

var errDiscountDesk = errors.New("discount desk failure")

// packDesk is a PackDiscounts in memory.
type packDesk struct {
	quote                         FirstDiscount
	quoteErr, reserveErr, release error
	quoted, reserved              []PackDiscountRequest
	released                      []Order
	proofs                        []ReleaseProof
	// until answers ReservePackDiscount: zero is the request's ExpiresAt.
	until time.Time
	// held answers HeldPackDiscountUntil: nil holds every order until
	// its reservation's expiry.
	held    func(Order) (time.Time, bool, error)
	heldFor []Order
}

func (d *packDesk) HeldPackDiscountUntil(_ context.Context, order Order) (time.Time, bool, error) {
	d.heldFor = append(d.heldFor, order)
	if d.held != nil {
		return d.held(order)
	}
	return d.reserved[len(d.reserved)-1].ExpiresAt, true, nil
}

func (d *packDesk) QuotePackDiscount(_ context.Context, req PackDiscountRequest) (FirstDiscount, error) {
	d.quoted = append(d.quoted, req)
	return d.quote, d.quoteErr
}
func (d *packDesk) ReservePackDiscount(_ context.Context, req PackDiscountRequest, want FirstDiscount) (time.Time, error) {
	d.reserved = append(d.reserved, req)
	if want != d.quote {
		return time.Time{}, ErrPurchaseQuoteChanged
	}
	if !d.until.IsZero() {
		return d.until, d.reserveErr
	}
	return req.ExpiresAt, d.reserveErr
}
func (d *packDesk) ReleasePackDiscount(_ context.Context, order Order, proof ReleaseProof) error {
	d.released = append(d.released, order)
	d.proofs = append(d.proofs, proof)
	return d.release
}

func code1000(list int) FirstDiscount {
	return FirstDiscount{Kind: "code", CodeID: "ABCDEFGH", ListCents: list, DiscountCents: 1000, PaidCents: list - 1000}
}

// discountedPacks is a pack checkout over the hosted rail with discounts.
func discountedPacks(t *testing.T) (*AudienceCheckout, *packRailFixture, *packDesk, Scope, ChannelLocator) {
	t.Helper()
	c, a, scope, loc := audienceEnv(t)
	now := a.evidence.MeasuredAt
	c.now = func() time.Time { return now }
	rail := &packRailFixture{createdAt: now}
	price := packPrices()["qnastage_pack5_0_v2"]
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{price.LookupKey: price})
	require.NoError(t, err)
	o, err := NewPackOrders(rail, catalog, c.now)
	require.NoError(t, err)
	c.orders, c.payments = o, o
	desk := &packDesk{quote: code1000(7500)}
	require.Same(t, c, c.WithDiscounts(desk))
	return c, rail, desk, scope, loc
}

func TestDiscountedPackQuoteReserveAdmitSettle(t *testing.T) {
	ctx := t.Context()
	c, rail, desk, scope, loc := discountedPacks(t)
	_, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"A", "B", "C"})
	require.ErrorIs(t, err, ErrInvalid)
	desk.quoteErr = errDiscountDesk
	_, err = c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
	require.ErrorIs(t, err, errDiscountDesk)
	desk.quoteErr = nil
	plain, err := c.Quote(ctx, scope, loc, "pack5", "req")
	require.NoError(t, err)
	require.Nil(t, plain.Discount)
	q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
	require.NoError(t, err)
	require.Equal(t, 7500, q.AmountMinor)
	require.Equal(t, &desk.quote, q.Discount)
	require.NotEqual(t, plain.Revision, q.Revision)
	require.Equal(t, ChannelIdentity{Platform: "youtube", ID: "UCaaaaaaaaaaaaaaaaaaaaaa"}, desk.quoted[1].Channel)

	desk.reserveErr = errDiscountDesk
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
	require.ErrorIs(t, err, errDiscountDesk)
	require.Zero(t, rail.admissions)
	desk.reserveErr = nil
	url, err := c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
	require.NoError(t, err)
	require.Equal(t, "hosted", url)
	require.Equal(t, boundedRequestOrder(scope, "req"), desk.reserved[1].OrderID)
	require.Equal(t, []string{"ABCDEFGH"}, desk.reserved[1].Codes)
	require.Equal(t, p.HostedDiscount{Kind: "code", CodeID: "ABCDEFGH", AmountOffMinor: 1000, ListMinor: 7500}, rail.row.Discount)
	require.Equal(t, int64(7500), rail.row.AmountMinor)

	// The undiscounted quote does not match the discounted order.
	_, err = c.Confirm(ctx, scope, loc, "pack5", plain.Revision, "req", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)

	order, found, err := c.orders.OriginalAudienceOrder(ctx, scope, "req")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, 1000, order.DiscountCents)
	require.Equal(t, "ABCDEFGH", order.DiscountCode)

	settlement := &checkoutFixture{order: order}
	service, err := NewService(settlement, settlement, c.now)
	require.NoError(t, err)
	paid := Invoice{OrderID: order.ID, ID: "in_pack", PaymentID: "pi_settled", Currency: "EUR", AmountCents: 7500, PaidAt: c.now()}
	require.ErrorIs(t, service.Settle(ctx, paid), ErrConflict) // the list price is not what was paid
	paid.AmountCents = 6500
	require.NoError(t, service.Settle(ctx, paid))
	require.Equal(t, 6500, settlement.book[0].AmountPaidCents())
	require.Equal(t, "ABCDEFGH", settlement.book[0].DiscountCode)
	facts, err := settlement.book[0].ReturnFacts(c.now())
	require.NoError(t, err)
	require.Equal(t, int64(6500), facts.PaidCents) // refunds use the amount paid

	// An expired unpaid checkout releases its claim.
	rail.openErr = p.ErrTestHostedExpired
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
	require.ErrorIs(t, err, ErrCheckoutExpiredUnpaid)
	require.Equal(t, []Order{order}, desk.released)
	require.Equal(t, []ReleaseProof{ReleaseHostedExpired}, desk.proofs)
}

func TestDiscountedPackRefusals(t *testing.T) {
	ctx := t.Context()
	t.Run("no reason to reserve", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		desk.quote = FirstDiscount{ListCents: 7500, PaidCents: 7500, Reason: "own_discount"}
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		require.Equal(t, "own_discount", q.Discount.Reason)
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.NoError(t, err)
		require.Empty(t, desk.reserved)
		require.Equal(t, p.HostedDiscount{}, rail.row.Discount)
	})
	t.Run("discounts withdrawn after the quote", func(t *testing.T) {
		c, rail, _, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		c.discounts = nil
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
		require.Zero(t, rail.admissions)
	})
	t.Run("no quote without an order ID", func(t *testing.T) {
		c, a, scope, loc := audienceEnv(t)
		desk := &packDesk{quote: code1000(7500)}
		c.WithDiscounts(desk)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		require.Nil(t, q.Discount)
		require.Empty(t, desk.quoted)
		_ = a
	})
	t.Run("expired without a discount", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.Quote(ctx, scope, loc, "pack5", "req")
		require.NoError(t, err)
		rail.openErr = p.ErrTestHostedExpired
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrCheckoutExpiredUnpaid)
		require.Empty(t, desk.released)
	})
	t.Run("a refused admission releases the claim", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		// The claim held cannot outlive a session admitted now: admission is
		// refused before the rail is asked.
		desk.until = c.now().Add(HostedSessionLife)
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrNotAdmitted)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
		require.Zero(t, rail.admissions)
		require.Equal(t, []Order{{ID: boundedRequestOrder(scope, "req"), Scope: scope, DiscountCents: 1000, DiscountCode: "ABCDEFGH"}}, desk.released)
		require.Equal(t, []ReleaseProof{ReleaseUnadmitted}, desk.proofs)
		require.Equal(t, c.now().Add(PackDiscountHold), desk.reserved[0].ExpiresAt) // 25 h: past the session's 24 h
	})
	t.Run("a failed rail admission keeps the claim", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		rail.admitErr = errDiscountDesk // a timeout or transport error: it may have committed
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, errDiscountDesk)
		require.NotErrorIs(t, err, ErrNotAdmitted)
		require.Empty(t, desk.released) // its hold expires by itself
	})
	t.Run("another open error keeps the claim", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		rail.openErr = errDiscountDesk
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, errDiscountDesk)
		require.Empty(t, desk.released) // a session may exist and be paid
	})
	t.Run("never opens without a claim past the session", func(t *testing.T) {
		for name, held := range map[string]func(Order) (time.Time, bool, error){
			"too short": func(o Order) (time.Time, bool, error) {
				return o.CreatedAt.Add(HostedSessionLife - time.Second), true, nil
			},
			"not held": func(Order) (time.Time, bool, error) { return time.Time{}, false, nil },
		} {
			c, rail, desk, scope, loc := discountedPacks(t)
			q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
			require.NoError(t, err)
			desk.held = held
			_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
			require.ErrorIs(t, err, ErrPurchaseQuoteChanged, name)
			require.Zero(t, rail.opens, name)
			require.Empty(t, desk.released, name)
		}
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		desk.held = func(Order) (time.Time, bool, error) { return time.Time{}, false, errDiscountDesk }
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, errDiscountDesk)
		require.Zero(t, rail.opens)
		// Discounts withdrawn: a discounted order is not opened.
		c.discounts = nil
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	})
	t.Run("admitted order lost its discount", func(t *testing.T) {
		c, rail, _, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		rail.row = p.HostedOrder{ID: boundedRequestOrder(scope, "req"), SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID}
		price := packPrices()["qnastage_pack5_0_v2"]
		rail.row.SKU, rail.row.PriceID, rail.row.AmountMinor = price.LookupKey, price.ID, price.AmountMinor
		rail.reported = new(bool) // a definitive miss, then Admit answers this undiscounted row
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrConflict)
	})
}

func TestPackOrderDiscountShapes(t *testing.T) {
	price := packPrices()["qnastage_pack5_0_v2"]
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{price.LookupKey: price})
	require.NoError(t, err)
	orders, err := NewPackOrders(&packRailFixture{}, catalog, time.Now)
	require.NoError(t, err)
	sc := Scope{"space", "buyer"}
	row := p.HostedOrder{ID: "o", SpaceID: "space", PayerUserID: "buyer", SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor}
	for i, d := range []p.HostedDiscount{
		{Kind: "code", CodeID: "ABCDEFGH", AmountOffMinor: 1000, ListMinor: 1},
		{Kind: "code", CodeID: "ABCDEFGH", AmountOffMinor: 0, ListMinor: 7500},
		{Kind: "code", CodeID: "ABCDEFGH", AmountOffMinor: 7500, ListMinor: 7500},
		{Kind: "code", AmountOffMinor: 1000, ListMinor: 7500},
	} {
		row.Discount = d
		_, err := orders.original(row, sc, "o")
		require.ErrorIs(t, err, ErrConflict, fmt.Sprint(i))
	}
	row.Discount = p.HostedDiscount{Kind: "voucher", CodeID: "ABCDEFGHJK", AmountOffMinor: 1500, ListMinor: 7500}
	o, err := orders.original(row, sc, "o")
	require.NoError(t, err)
	require.Equal(t, 1500, o.DiscountCents)
	require.Equal(t, boundedRequestOrder(sc, "r"), orders.AudienceOrderID(sc, "r"))
}

func TestFirstDiscountValues(t *testing.T) {
	none := FirstDiscount{ListCents: 1900, PaidCents: 1900}
	require.False(t, none.Applies())
	require.Nil(t, none.Paymentus(1))
	d := code1000(1900)
	require.Equal(t, &p.FirstPurchaseDiscount{Kind: p.FirstDiscountCode, CodeID: "ABCDEFGH", ListMinor: 1900, AmountOffMinor: 1000, Units: 1}, d.Paymentus(1))
	require.True(t, sameDiscount(Order{}, nil))
	require.False(t, sameDiscount(Order{DiscountCents: 1}, &none))
	require.True(t, sameDiscount(Order{DiscountCents: 1000, DiscountCode: "ABCDEFGH"}, &d))

	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	weekly, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	for _, s := range []Settlement{
		{Offer: offer, DiscountCents: -1, DiscountCode: "X"},
		{Offer: offer, DiscountCents: 1000},
		{Offer: offer, DiscountCode: "X"},
		{Offer: offer, DiscountCents: offer.PaidCents, DiscountCode: "X"},
		{Offer: weekly, DiscountCents: 1000, DiscountCode: "X"},
	} {
		require.False(t, s.validDiscount(), "%+v", s)
	}
	require.True(t, Settlement{Offer: offer, DiscountCents: 1000, DiscountCode: "X"}.validDiscount())
}

func TestDiscountedPackReviewGuards(t *testing.T) {
	ctx := t.Context()
	t.Run("an order without a creation time or a live hold never opens", func(t *testing.T) {
		c, rail, _, scope, loc := discountedPacks(t)
		rail.createdAt = time.Time{}
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "req", consented)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
		require.Zero(t, rail.opens)

		c, rail, desk, scope, _ := discountedPacks(t)
		start := c.now()
		desk.held = func(Order) (time.Time, bool, error) { return start.Add(HostedSessionLife), true, nil }
		c.now = func() time.Time { return start.Add(HostedSessionLife) } // the hold ends now
		order := Order{ID: boundedRequestOrder(scope, "req"), Scope: scope, DiscountCents: 1000, DiscountCode: "ABCDEFGH", CreatedAt: start}
		_, err = c.checkout(ctx, order)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
		require.Zero(t, rail.opens)
	})
	t.Run("a failed admission releases only a proven absent order", func(t *testing.T) {
		c, rail, desk, scope, loc := discountedPacks(t)
		q, err := c.QuoteDiscounted(ctx, scope, loc, "pack5", "req", []string{"ABCDEFGH"})
		require.NoError(t, err)
		// A concurrent confirmation admitted the order meanwhile.
		rail.admitErr = errDiscountDesk
		price := packPrices()["qnastage_pack5_0_v2"]
		rail.row = p.HostedOrder{ID: boundedRequestOrder(scope, "req"), SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID,
			SKU: price.LookupKey, PriceID: price.ID, AmountMinor: price.AmountMinor, CreatedAt: c.now(),
			Discount: p.HostedDiscount{Kind: "code", CodeID: "ABCDEFGH", AmountOffMinor: 1000, ListMinor: price.AmountMinor}}
		unseen := false
		rail.reported = &unseen // the first look misses it: admission is attempted
		want, err := c.verified(ctx, scope, loc, "pack5")
		require.NoError(t, err)
		want.Discount, want.DiscountCents, want.DiscountCode = &desk.quote, 1000, "ABCDEFGH"
		rail.reported = nil
		c.releaseUnadmitted(ctx, scope, "req", want, fmt.Errorf("%w: %w", ErrNotAdmitted, ErrInvalid))
		require.Empty(t, desk.released)
		// The order can not be looked up: kept too.
		rail.fail = errDiscountDesk
		c.releaseUnadmitted(ctx, scope, "req", want, fmt.Errorf("%w: %w", ErrNotAdmitted, ErrInvalid))
		require.Empty(t, desk.released)
		// Proven absent: released.
		rail.fail, rail.row = nil, p.HostedOrder{}
		c.releaseUnadmitted(ctx, scope, "req", want, fmt.Errorf("%w: %w", ErrNotAdmitted, ErrInvalid))
		require.Len(t, desk.released, 1)
		// Nothing reserved: nothing to release.
		c.releaseUnadmitted(ctx, scope, "req", AudienceOrder{ConsentVersion: WithdrawalConsentVersion}, fmt.Errorf("%w: %w", ErrNotAdmitted, ErrInvalid))
		require.Len(t, desk.released, 1)
		// An ambiguous failure: kept.
		c.releaseUnadmitted(ctx, scope, "req", want, errDiscountDesk)
		require.Len(t, desk.released, 1)
		require.NotEmpty(t, q.Revision)
	})
	t.Run("a discounted admission is due before the claim can not outlive the session", func(t *testing.T) {
		c, _, desk, scope, _ := discountedPacks(t)
		ids, _ := c.discountIDs()
		for _, admitIn := range []time.Duration{time.Minute, 3 * time.Hour} {
			want := AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Scope: scope, Offer: Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900}, AdmitBefore: c.now().Add(admitIn)}
			d := desk.quote
			require.NoError(t, c.reservePackDiscount(ctx, &want, "req", &d))
			latest := c.now().Add(PackDiscountHold - HostedSessionLife - ReleaseSkew)
			require.Equal(t, min(admitIn, PackDiscountHold-HostedSessionLife-ReleaseSkew), want.AdmitBefore.Sub(c.now()))
			require.False(t, want.AdmitBefore.After(latest))
			require.Equal(t, ids.AudienceOrderID(scope, "req"), desk.reserved[len(desk.reserved)-1].OrderID)
		}
	})
	t.Run("a retried confirm admits by the held claim's expiry", func(t *testing.T) {
		c, _, desk, scope, _ := discountedPacks(t)
		desk.until = c.now().Add(HostedSessionLife + 10*time.Minute) // the claim held by the first try
		want := AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Scope: scope, Offer: Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900}, AdmitBefore: c.now().Add(time.Hour)}
		d := desk.quote
		require.NoError(t, c.reservePackDiscount(ctx, &want, "req", &d))
		require.Equal(t, 10*time.Minute-ReleaseSkew, want.AdmitBefore.Sub(c.now())) // the session ends ReleaseSkew before the claim
	})
	t.Run("only proofs release", func(t *testing.T) {
		for _, p := range []ReleaseProof{ReleaseUnadmitted, ReleaseHostedExpired, ReleaseCheckoutExpired, ReleaseHoldExpired} {
			require.True(t, p.Valid(), p)
		}
		require.False(t, ReleaseProof("").Valid())
		require.False(t, ReleaseProof("quote").Valid())
		require.False(t, ReleaseProof("exhausted").Valid()) // a session may still be payable
	})
	t.Run("a subscription with discount IDs says why none applies", func(t *testing.T) {
		c, _, desk, _, _ := discountedPacks(t)
		d, err := c.packDiscount(ctx, AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Offer: Offer{Plan: "weekly", PaidCents: 2000}}, []string{"ABCDEFGH"})
		require.NoError(t, err)
		require.Equal(t, &FirstDiscount{ListCents: 2000, PaidCents: 2000, Reason: DiscountReasonNotAllowed}, d)
		require.Empty(t, desk.quoted)
	})
}

// A nil desk pointer binds no discounts: codes are ignored, never refused by
// a desk that can not answer.
func TestANilDeskBindsNoDiscounts(t *testing.T) {
	c, _, _, scope, loc := discountedPacks(t)
	var typedNil PackDiscounts = (*packDesk)(nil)                        // a non-nil interface holding a nil pointer
	require.True(t, reflect.ValueOf(typedNil).Kind() == reflect.Pointer) // the interface is non-nil: it holds a pointer
	require.Same(t, c, c.WithDiscounts(typedNil))
	require.True(t, c.discounts == nil) // the interface itself, not its pointer
	// Codes are then ignored: the quote carries no discount and calls no desk
	// (a nil *packDesk would panic).
	q, err := c.QuoteDiscounted(t.Context(), scope, loc, "pack5", "req", []string{"ABCDEFGH"})
	require.NoError(t, err)
	require.Nil(t, q.Discount)
	require.Same(t, c, c.WithDiscounts(nil))
	require.True(t, c.discounts == nil)
	// A real desk stays bound.
	desk := &packDesk{quote: code1000(7500)}
	c.WithDiscounts(desk)
	require.True(t, c.discounts == PackDiscounts(desk))
}

type foundingPackDeskFixture struct {
	quote FirstDiscount
	err   error
	calls int
}

func (f *foundingPackDeskFixture) QuoteFoundingPackDiscount(_ context.Context, _ Scope, offer Offer) (FirstDiscount, error) {
	f.calls++
	if f.err != nil {
		return FirstDiscount{}, f.err
	}
	if f.quote.ListCents != 0 && f.quote.ListCents != offer.PaidCents {
		return FirstDiscount{}, nil
	}
	return f.quote, nil
}

func TestFoundingPackDiscountNonStackingAndConfirmRevalidation(t *testing.T) {
	ctx := t.Context()
	c, a, scope, loc := audienceEnv(t)
	now := a.evidence.MeasuredAt
	c.now = func() time.Time { return now }
	rail := &packRailFixture{createdAt: now}
	soloPack5Price := p.HostedPrice{
		ID: "price_solo_pack5", LookupKey: "qnastage_solo_pack5_v1", ProductID: "prod_solo",
		ProductMarker: "qnastage", TaxCode: "txcd_fixture", AmountMinor: 5700,
	}
	catalog, err := NewPackCatalog(map[string]p.HostedPrice{soloPack5Price.LookupKey: soloPack5Price})
	require.NoError(t, err)
	orders, err := NewPackOrders(rail, catalog, c.now)
	require.NoError(t, err)
	c.orders, c.payments = orders, orders

	require.Contains(t, c.OpenPlans(), "solo-pack5")

	// Founding 50% off solo-pack5 (single-show base 6000 -> 3000 => 2700 discount off 5700).
	fDesk := &foundingPackDeskFixture{
		quote: FirstDiscount{
			Kind: p.HostedFoundingDiscount, CodeID: DiscountCodeFounding,
			ListCents: 5700, DiscountCents: 2700, PaidCents: 3000,
		},
	}
	c.WithFoundingPackDiscounts(fDesk)

	// Standalone Quote applies Founding discount even with no promo code / no Invitus desk.
	q, err := c.Quote(ctx, scope, loc, "solo-pack5", "req-fnd-1")
	require.NoError(t, err)
	require.Equal(t, 5700, q.AmountMinor)
	require.Equal(t, &fDesk.quote, q.Discount)

	checkoutURL, err := c.Confirm(ctx, scope, loc, "solo-pack5", q.Revision, "req-fnd-1", consented)
	require.NoError(t, err)
	require.NotEmpty(t, checkoutURL)
	require.Equal(t, p.HostedFoundingDiscount, rail.row.Discount.Kind)
	require.Equal(t, DiscountCodeFounding, rail.row.Discount.CodeID)
	require.Equal(t, int64(2700), rail.row.Discount.AmountOffMinor)
	require.Equal(t, int64(5700), rail.row.Discount.ListMinor)

	// AC-15 non-stacking: 1000 promo discount < 2700 Founding discount => Founding wins.
	promoDesk := &packDesk{quote: code1000(5700)}
	c.WithDiscounts(promoDesk)
	qBestFounding, err := c.QuoteDiscounted(ctx, scope, loc, "solo-pack5", "req-fnd-2", []string{"ABCDEFGH"})
	require.NoError(t, err)
	require.Equal(t, &fDesk.quote, qBestFounding.Discount)

	// AC-15 non-stacking: 1000 promo discount > 900 Backer Founding discount => Promo wins.
	fDesk.quote = FirstDiscount{
		Kind: p.HostedFoundingDiscount, CodeID: DiscountCodeFounding,
		ListCents: 5700, DiscountCents: 900, PaidCents: 4800,
	}
	qBestPromo, err := c.QuoteDiscounted(ctx, scope, loc, "solo-pack5", "req-fnd-3", []string{"ABCDEFGH"})
	require.NoError(t, err)
	require.Equal(t, &promoDesk.quote, qBestPromo.Discount)

	// Confirm rejects quote if Founding discount is revoked between Quote and Confirm.
	fDesk.quote = FirstDiscount{
		Kind: p.HostedFoundingDiscount, CodeID: DiscountCodeFounding,
		ListCents: 5700, DiscountCents: 2700, PaidCents: 3000,
	}
	qRevoke, err := c.Quote(ctx, scope, loc, "solo-pack5", "req-fnd-4")
	require.NoError(t, err)
	require.NotNil(t, qRevoke.Discount)
	fDesk.quote = FirstDiscount{} // simulated voluntary refund terminating membership
	_, err = c.Confirm(ctx, scope, loc, "solo-pack5", qRevoke.Revision, "req-fnd-4", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)

	// Founding quote error propagation, missing desk on Confirm, releaseUnadmitted without PackOrders, and Settlement.validDiscount.
	soloPack5Offer, err := VersionedOffer(OfferSoloV1, "pack5")
	require.NoError(t, err)
	dFounding := &FirstDiscount{Kind: p.HostedFoundingDiscount, CodeID: DiscountCodeFounding, ListCents: 5700, DiscountCents: 2700, PaidCents: 3000}
	fDesk.err = errDiscountDesk
	_, err = c.Quote(ctx, scope, loc, "solo-pack5", "req-fnd-err")
	require.ErrorIs(t, err, errDiscountDesk)
	require.ErrorIs(t, c.reservePackDiscount(ctx, &AudienceOrder{Offer: soloPack5Offer}, "k", dFounding), errDiscountDesk)
	fDesk.err = nil

	c.foundingDiscounts = nil
	require.ErrorIs(t, c.reservePackDiscount(ctx, &AudienceOrder{Offer: soloPack5Offer}, "k", dFounding), ErrPurchaseQuoteChanged)

	c.orders = nil
	c.discounts = nil
	c.releaseUnadmitted(ctx, scope, "k", AudienceOrder{Discount: &FirstDiscount{Kind: "code"}}, ErrNotAdmitted)

	soloMonthly, err := VersionedOffer(OfferSoloV1, "monthly")
	require.NoError(t, err)
	require.True(t, (Settlement{Offer: soloMonthly, DiscountCode: DiscountCodeFounding, DiscountCents: 200}).validDiscount())
}
