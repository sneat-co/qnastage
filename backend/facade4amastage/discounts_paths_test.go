package facade4amastage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
)

func TestDiscountDeskIsOffWithoutBothPorts(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	require.Nil(t, NewFirstDiscountDesk(nil, x.inv, x.ch, nil))
	require.Nil(t, NewFirstDiscountDesk(x.db, nil, x.ch, nil))
	require.Nil(t, NewFirstDiscountDesk(x.db, x.inv, nil, nil))
	d := NewFirstDiscountDesk(x.db, x.inv, x.ch, nil)
	require.WithinDuration(t, time.Now(), d.now(), time.Minute)

	var off *FirstDiscountDesk
	step, err := off.PrepareFirstPurchaseTx(x.ctx, nil, "u", "", "c", time.Now())
	require.NoError(t, err)
	require.Nil(t, step)
	step, err = off.PrepareReleaseTx(x.ctx, nil, showpurchase.ReleaseCheckoutExpired, "u", "ABCDEFGH", "c")
	require.NoError(t, err)
	require.Nil(t, step)
	require.NoError(t, step.Write(x.ctx, nil))
	step.AfterCommit(x.ctx)
	_, err = off.QuotePackDiscount(x.ctx, showpurchase.PackDiscountRequest{})
	require.ErrorIs(t, err, ErrDiscountsUnavailable)
	require.ErrorIs(t, onlyErr(off.ReservePackDiscount(x.ctx, showpurchase.PackDiscountRequest{}, showpurchase.FirstDiscount{})), ErrDiscountsUnavailable)
	require.ErrorIs(t, off.ReleasePackDiscount(x.ctx, showpurchase.Order{}, showpurchase.ReleaseHostedExpired), ErrDiscountsUnavailable)

	f := &Facade{}
	_, err = f.ListDiscounts(x.ctx, organiser)
	require.ErrorIs(t, err, ErrDiscountsUnavailable)
	require.Equal(t, DiscountReasonNotFound, reasonOf(errDiscountTest))
}

func TestStudioDiscounts(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	ann := Caller{UserID: "uAnn"}
	_, err := x.f.ListDiscounts(x.ctx, Caller{})
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = x.f.CreateVoucher(x.ctx, Caller{}, testRemote)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = x.f.CreateDiscountCode(x.ctx, Caller{}, "youtube", testRemote)
	require.ErrorIs(t, err, ErrUnauthenticated)
	require.ErrorIs(t, x.f.RevokeDiscount(x.ctx, Caller{}, "ABCDEFGH"), ErrUnauthenticated)

	v, err := x.f.CreateVoucher(x.ctx, ann, testRemote)
	require.NoError(t, err)
	require.Equal(t, discount4invitus.VoucherLeft, v.State)
	again, err := x.f.CreateVoucher(x.ctx, ann, testRemote)
	require.NoError(t, err)
	require.Equal(t, v, again)
	_, err = x.f.CreateDiscountCode(x.ctx, ann, "No Spaces", testRemote)
	require.ErrorIs(t, err, ErrBadRequest)
	code, err := x.f.CreateDiscountCode(x.ctx, ann, "youtube", testRemote)
	require.NoError(t, err)
	require.Equal(t, "youtube", code.Source)
	list, err := x.f.ListDiscounts(x.ctx, ann)
	require.NoError(t, err)
	require.Equal(t, v, list.Voucher)
	require.Len(t, list.Codes, 1)
	require.Equal(t, code.ID, list.Codes[0].ID)

	require.ErrorIs(t, x.f.RevokeDiscount(x.ctx, ann, "not-an-id"), ErrDiscountNotFound)
	require.ErrorIs(t, x.f.RevokeDiscount(x.ctx, organiser, code.ID), ErrDiscountNotFound) // not the creator
	require.NoError(t, x.f.RevokeDiscount(x.ctx, ann, code.ID))
	x.holdFor(t, "uDan", v.ID, "charge_1", discChannelID)
	require.ErrorIs(t, x.f.RevokeDiscount(x.ctx, ann, v.ID), ErrDiscountInUse)

	x.inv.mintErr = errDiscountTest
	_, err = x.f.CreateVoucher(x.ctx, ann, testRemote)
	require.ErrorIs(t, err, errDiscountTest)
	x.inv.mintErr, x.inv.listErr = nil, facade.ErrUnauthenticated
	_, err = x.f.CreateVoucher(x.ctx, ann, testRemote)
	require.ErrorIs(t, err, ErrUnauthenticated)
	x.inv.createErr = errDiscountTest
	_, err = x.f.CreateDiscountCode(x.ctx, ann, "youtube", testRemote)
	require.ErrorIs(t, err, errDiscountTest)
	require.NoError(t, discountError(nil))
}

func TestDiscountedCheckoutRefusals(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{"ABCDEFGH", "ABCDEFGJ", "ABCDEFGK"})
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{"lower"})
	require.ErrorIs(t, err, ErrBadRequest)
	code := x.code(t, "uAnn")
	x.ch.readErr = errDiscountTest
	_, err = x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
	require.ErrorIs(t, err, errDiscountTest)
	x.ch.readErr, x.inv.readErr = nil, errDiscountTest
	_, err = x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
	require.ErrorIs(t, err, errDiscountTest)
	x.inv.readErr = nil

	// The channel is used by another charge between the quote and prepare.
	_, req := x.quote(t, code)
	x.port.beforePrepare = func() { x.holdFor(t, "uDan", x.code(t, "uCara"), "other", discChannelID) }
	_, err = x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Nil(t, x.readShow().Charge)
	// The code is revoked between the quote and prepare: the recheck refuses.
	y := newDiscountCheckout(t, "0")
	code = y.code(t, "uAnn")
	_, req = y.quote(t, code)
	y.port.beforePrepare = func() {
		_, err := y.inv.Service.RevokeDiscount(y.as("uAnn"), DiscountProductID, code)
		require.NoError(t, err)
	}
	_, err = y.f.OpenSingleShowCheckout(y.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Nil(t, y.readShow().Charge)
}

func TestDiscountedCheckoutReserveFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(x *discountFixture)
		want error
	}{
		"lost":    {func(x *discountFixture) { x.inv.reserveErr = discount4invitus.ErrVoucherUsed }, showpurchase.ErrPurchaseQuoteChanged},
		"invitus": {func(x *discountFixture) { x.inv.reserveErr = errDiscountTest }, ErrTryAgain},
		"channel": {func(x *discountFixture) { x.ch.writeErr = errDiscountTest }, ErrTryAgain},
	} {
		t.Run(name, func(t *testing.T) {
			x := newDiscountCheckout(t, "0")
			_, req := x.quote(t, x.code(t, "uAnn"))
			tc.set(x)
			_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, x.readShow().Charge)
		})
	}
	t.Run("retry", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		_, req := x.quote(t, x.code(t, "uAnn"))
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.NoError(t, err)
		x.inv.reserveErr = errDiscountTest
		x.ch.claims = map[string]ChannelDiscountClaim{} // the channel lost the claim: re-reserve
		_, err = x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.ErrorIs(t, err, ErrTryAgain)
	})
}

func TestDiscountedCheckoutFrozenOnTheCharge(t *testing.T) {
	t.Run("lost after reservation", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		_, req := x.quote(t, x.code(t, "uAnn"))
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.NoError(t, err)
		x.markFirst(t, organiser.UserID) // another purchase settled first
		_, err = x.f.QuoteSingleShowCheckout(x.ctx, organiser, testReq, "")
		require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
		x.inv.readErr = errDiscountTest
		_, err = x.f.QuoteSingleShowCheckout(x.ctx, organiser, testReq, "")
		require.ErrorIs(t, err, errDiscountTest)
	})
	t.Run("open without a discount", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		q, req := x.quote(t)
		require.Nil(t, q.Discount)
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.NoError(t, err)
		q, err = x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{x.code(t, "uAnn")})
		require.NoError(t, err)
		require.Equal(t, &showpurchase.FirstDiscount{ListCents: 1900, PaidCents: 1900, Reason: DiscountReasonCheckoutOpen}, q.Discount)
		q, err = x.f.QuoteSingleShowCheckout(x.ctx, organiser, testReq, "")
		require.NoError(t, err)
		require.Nil(t, q.Discount)
	})
}

// openDiscounted opens a discounted checkout for a code of uAnn.
func openDiscounted(t *testing.T) (*discountFixture, string) {
	t.Helper()
	x := newDiscountCheckout(t, "0")
	code := x.code(t, "uAnn")
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	return x, code
}

func TestDiscountedSettlementFailures(t *testing.T) {
	for name, tc := range map[string]func(x *discountFixture){
		"read":    func(x *discountFixture) { x.inv.readErr = errDiscountTest },
		"channel": func(x *discountFixture) { x.ch.readErr = errDiscountTest },
		"consume": func(x *discountFixture) { x.inv.consumeErr = errDiscountTest },
		"write":   func(x *discountFixture) { x.ch.writeErr = errDiscountTest },
		"mark":    func(x *discountFixture) { x.inv.markErr = errDiscountTest },
	} {
		t.Run(name, func(t *testing.T) {
			x, _ := openDiscounted(t)
			tc(x)
			_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
			require.ErrorIs(t, err, errDiscountTest)
			require.Equal(t, "checkout", x.readShow().Charge.State)
		})
	}
}

func TestDiscountedExpiryReleasesAndALatePaymentStillSettles(t *testing.T) {
	x, code := openDiscounted(t)
	h, err := x.f.TestSingleShowFeedback(x.show.SpaceID)
	require.NoError(t, err)
	e := expiryEvent(discountPaidEvent(x))
	for name, set := range map[string]func(){
		"read":    func() { x.inv.readErr = errDiscountTest },
		"release": func() { x.inv.releaseErr = errDiscountTest },
		"channel": func() { x.ch.writeErr = errDiscountTest },
	} {
		set()
		_, err = h.HandleDirectChargeEvent(x.ctx, e)
		require.ErrorIs(t, err, errDiscountTest, name)
		x.inv.readErr, x.inv.releaseErr, x.ch.writeErr = nil, nil, nil
	}
	got, err := h.HandleDirectChargeEvent(x.ctx, e)
	require.NoError(t, err)
	require.Equal(t, "accepted", got)
	st := x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.CodeClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.channelClaim().Status)

	// A payment after the proven expiry should be impossible (Paymentus caps
	// the checkout at the hold); defensively it settles and consumes the
	// discount again, so the voucher, code and channel are never left free.
	pay := x.payment(900)
	pay.Seq, pay.EventID = 2, "dc_unit_original:2"
	answer, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
	require.NoError(t, err)
	require.Equal(t, "accepted", answer.Answer)
	st = x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.CodeClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	require.NotNil(t, st.User.FirstPurchaseAt)
}

func discountPaidEvent(x *discountFixture) (e p.DirectChargeFeedbackEvent) {
	e.ID, e.Kind = "dc_unit_original:1", "paid"
	e.Route.ChargeID, e.Route.Consumer, e.Route.SpaceID = "dc_unit_original", SingleShowChargeConsumer, string(x.show.SpaceID)
	e.Route.ProductKey, e.Route.Mode, e.Route.Seq = "show:"+string(x.show.SpaceID)+":"+x.show.ShowID+":pay", p.DirectChargeTestMode, 1
	return e
}

func TestUndiscountedSettlementMarksTheFirstPurchase(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, req := x.quote(t)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(1900))
	require.NoError(t, err)
	require.NotNil(t, x.state(t, organiser.UserID, "").User.FirstPurchaseAt)
	// The payer's next first-purchase discount is refused.
	x2 := x.code(t, "uAnn")
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := x.f.discounts.decideTx(ctx, tx, discountInput{payer: organiser.UserID, channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: "UCbbbbbbbbbbbbbbbbbbbbbb"}, codes: []string{x2}, listCents: 2900, units: 1})
		require.NoError(t, err)
		require.Equal(t, DiscountReasonAlreadyPurchase, plan.discount.Reason)
		return nil
	}))
}

func TestPackDiscountDesk(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	d := x.f.discounts
	code := x.code(t, "uAnn")
	pack, err := showpurchase.SelectOffer("pack5", "0")
	require.NoError(t, err)
	req := showpurchase.PackDiscountRequest{Scope: showpurchase.Scope{SpaceID: string(x.show.SpaceID), PayerUserID: organiser.UserID},
		Channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: discChannelID}, Codes: []string{code}, Offer: pack}

	_, err = d.QuotePackDiscount(x.ctx, showpurchase.PackDiscountRequest{Offer: showpurchase.Offer{Plan: "weekly"}})
	require.ErrorIs(t, err, ErrDiscountsUnavailable)
	_, err = d.QuotePackDiscount(x.ctx, showpurchase.PackDiscountRequest{Codes: []string{"bad"}})
	require.ErrorIs(t, err, showpurchase.ErrInvalid)
	bad := req
	bad.Offer.PaidCents = 0
	_, err = d.QuotePackDiscount(x.ctx, bad)
	require.ErrorIs(t, err, ErrBadRequest)
	plain := req
	plain.Codes = nil
	nothing, err := d.QuotePackDiscount(x.ctx, plain)
	require.NoError(t, err)
	require.Equal(t, showpurchase.FirstDiscount{ListCents: pack.PaidCents, PaidCents: pack.PaidCents}, nothing)
	want, err := d.QuotePackDiscount(x.ctx, req)
	require.NoError(t, err)
	require.Equal(t, showpurchase.FirstDiscount{Kind: "code", CodeID: code, ListCents: pack.PaidCents, DiscountCents: 1000, PaidCents: pack.PaidCents - 1000}, want)

	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)), ErrDiscountsUnavailable) // no order yet
	req.OrderID, req.ExpiresAt = "amastage_order", x.clock.t.Add(showpurchase.PackDiscountHold)
	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, bad, want)), ErrDiscountsUnavailable)
	bad.OrderID = req.OrderID
	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, bad, want)), ErrBadRequest)
	changed := want
	changed.DiscountCents, changed.PaidCents = 1500, pack.PaidCents-1500
	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, req, changed)), showpurchase.ErrPurchaseQuoteChanged)
	require.NoError(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)))
	require.Equal(t, dbo4invitus.DiscountRailHosted, x.state(t, organiser.UserID, code).User.DiscountClaim.Rail)
	require.NoError(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want))) // held: a replay

	order := showpurchase.Order{ID: req.OrderID, Scope: req.Scope, Offer: pack, DiscountCents: 1000, DiscountCode: code}
	until, held, err := d.HeldPackDiscountUntil(x.ctx, order)
	require.NoError(t, err)
	require.True(t, held)
	require.True(t, req.ExpiresAt.UTC().Truncate(time.Microsecond).Equal(until))
	other := order
	other.ID = "amastage_other"
	_, held, err = d.HeldPackDiscountUntil(x.ctx, other)
	require.NoError(t, err)
	require.False(t, held)
	x.inv.readErr = errDiscountTest
	_, _, err = d.HeldPackDiscountUntil(x.ctx, order)
	require.ErrorIs(t, err, errDiscountTest)
	x.inv.readErr = nil
	_, _, err = (*FirstDiscountDesk)(nil).HeldPackDiscountUntil(x.ctx, order)
	require.ErrorIs(t, err, ErrDiscountsUnavailable)
	x.inv.releaseErr = errDiscountTest
	require.ErrorIs(t, d.ReleasePackDiscount(x.ctx, order, showpurchase.ReleaseHostedExpired), errDiscountTest)
	x.inv.releaseErr, x.inv.readErr = nil, errDiscountTest
	require.ErrorIs(t, d.ReleasePackDiscount(x.ctx, order, showpurchase.ReleaseHostedExpired), errDiscountTest)
	x.inv.readErr = nil
	require.NoError(t, d.ReleasePackDiscount(x.ctx, order, showpurchase.ReleaseHostedExpired))
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.channelClaim().Status)
	require.NoError(t, d.ReleasePackDiscount(x.ctx, order, showpurchase.ReleaseHostedExpired)) // nothing held any more

	// A released order's claim is never armed again: a new order is needed.
	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)), showpurchase.ErrPurchaseQuoteChanged)
	req.OrderID = "amastage_order_2"

	// A pack settlement consumes the claim it holds.
	require.NoError(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)))
	var step *FirstPurchaseStep
	for range 2 { // a replayed settlement changes nothing
		require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			var err error
			if step, err = d.PrepareFirstPurchaseTx(ctx, tx, organiser.UserID, code, req.OrderID, x.clock.t); err != nil {
				return err
			}
			return step.Write(ctx, tx)
		}))
		step.AfterCommit(x.ctx)
	}
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	// Gap 4: a host-delivered hosted-expiry for the paid order (a late or
	// replayed callback) releases nothing: a paid claim is never released.
	paid := order
	paid.ID = req.OrderID
	for range 2 {
		require.NoError(t, d.ReleasePackDiscount(x.ctx, paid, showpurchase.ReleaseHostedExpired))
	}
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	// An undiscounted order's expiry has nothing to release.
	undiscounted := paid
	undiscounted.DiscountCents, undiscounted.DiscountCode = 0, ""
	require.NoError(t, d.ReleasePackDiscount(x.ctx, undiscounted, showpurchase.ReleaseHostedExpired))
	none, err := d.PrepareFirstPurchaseTx(x.ctx, nil, "", code, req.OrderID, x.clock.t)
	require.NoError(t, err)
	require.Nil(t, none)
}

// planOnLinked makes the fixture's show a plan (no channel ID until go-live)
// and links chs to its Space, the stream channel port listing them with the
// handles given (handle "" = the show's own, written with its "@").
func planOnLinked(t *testing.T, x *discountFixture, handle string, chs ...dbo4amastage.SpaceChannel) *fakeChannels {
	t.Helper()
	s := x.readShow()
	s.Channel.ChannelID = "" // a plan: its channel ID is set at go-live
	x.setRecord(dal4amastage.NewShowKey(x.show), s)
	port := &fakeChannels{}
	if handle == "" {
		handle = "@" + strings.ToUpper(s.Channel.Handle)
	}
	for _, ch := range chs {
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return LinkSpaceChannel(ctx, tx, x.show.SpaceID, ch)
		}))
		port.channels = append(port.channels, StreamChannel{Platform: ch.Platform, ChannelID: ch.ChannelID, Handle: handle})
	}
	x.f.streamChannels = port
	return port
}

func TestDiscountedCheckoutResolvesThePlansLinkedChannel(t *testing.T) {
	yt := dbo4amastage.SpaceChannel{Platform: "youtube", ChannelID: discChannelID}
	for name, tc := range map[string]struct {
		linked []dbo4amastage.SpaceChannel
		handle string
		want   string // the discount's reason, "" when it applies
	}{
		"none":           {nil, "", DiscountReasonLinkChannel},
		"other platform": {[]dbo4amastage.SpaceChannel{{Platform: "twitch", ChannelID: "tw1"}}, "", DiscountReasonLinkChannel},
		"one":            {[]dbo4amastage.SpaceChannel{{Platform: "twitch", ChannelID: "tw1"}, yt}, "", ""},
		"two":            {[]dbo4amastage.SpaceChannel{yt, {Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}}, "", DiscountReasonLinkChannel},
		// The Space's one linked channel is another than the plan's handle
		// names: not provably the show's channel, so no discount.
		"another handle": {[]dbo4amastage.SpaceChannel{yt}, "@someone_else", DiscountReasonLinkChannel},
	} {
		t.Run(name, func(t *testing.T) {
			x := newDiscountCheckout(t, "0")
			planOnLinked(t, x, tc.handle, tc.linked...)
			code := x.code(t, "uAnn")
			q, req := x.quote(t, code)
			require.Equal(t, tc.want, q.Discount.Reason)
			if tc.want != "" {
				return
			}
			require.True(t, q.Discount.Applies())
			_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
			require.NoError(t, err)
			require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
			require.Equal(t, discChannelID, x.state(t, organiser.UserID, code).User.DiscountClaim.Channel.ChannelID)
			require.Empty(t, x.readShow().Channel.ChannelID) // the show is not rewritten
		})
	}
	t.Run("port off or failing", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		port := planOnLinked(t, x, "", yt)
		code := x.code(t, "uAnn")
		port.listErr = ErrChannelForbidden
		_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
		require.ErrorIs(t, err, ErrChannelForbidden)
		x.f.streamChannels = nil
		q, _ := x.quote(t, code)
		require.Equal(t, DiscountReasonLinkChannel, q.Discount.Reason)
	})
	t.Run("the quote is bound to the resolved channel", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		port := planOnLinked(t, x, "", yt)
		code := x.code(t, "uAnn")
		q, req := x.quote(t, code)
		require.True(t, q.Discount.Applies())
		// The Space swaps its linked channel (same handle) after the quote.
		other := dbo4amastage.SpaceChannel{Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return UnlinkSpaceChannel(ctx, tx, x.show.SpaceID, yt)
		}))
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return LinkSpaceChannel(ctx, tx, x.show.SpaceID, other)
		}))
		port.channels[0].ChannelID = other.ChannelID
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
		require.Zero(t, x.ch.writes)
	})
	t.Run("read failure", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		require.ErrorIs(t, inTx(t, &faultyDB{inner: x.db, failAt: 1}, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := x.f.linkedChannelID(ctx, tx, organiser, x.show.SpaceID, dbo4amastage.ShowChannel{Platform: "youtube"})
			return err
		}), errFault)
		s := x.readShow()
		s.Channel.ChannelID = ""
		x.setRecord(dal4amastage.NewShowKey(x.show), s)
		require.Error(t, inTx(t, &faultyDB{inner: x.db, failAt: 1}, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := x.f.singleShowDiscount(ctx, tx, organiser, x.show, s, s.Charge, 1900, []string{"ABCDEFGH"}, false)
			return err
		}))
	})
}

func TestSameHandle(t *testing.T) {
	require.True(t, sameHandle("@Alex", " alex"))
	require.False(t, sameHandle("@", ""))
	require.False(t, sameHandle("alex", "bob"))
}
