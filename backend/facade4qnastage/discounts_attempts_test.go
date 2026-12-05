package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/stretchr/testify/require"
)

// exhaust makes the next open answer that the charge's one checkout is used
// up (Paymentus: exhausted, checkout_limit).
func (x *discountFixture) exhaust() {
	// A session it may have started is still payable for an hour.
	x.port.result, x.port.openErr = p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: SingleShowChargeExhausted, CheckoutExpiresAt: x.clock.t.Add(time.Hour)}, errDiscountTest
}

// lapse has the open discounted checkout answer exhausted, which proves
// nothing (a session may still be payable) and releases nothing, then has
// Paymentus prove it expired (checkout_expired), which closes the charge
// and releases its claim.
func (x *discountFixture) lapse(t *testing.T, code string) {
	t.Helper()
	x.exhaust()
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Equal(t, "checkout", x.readShow().Charge.State)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	h, err := x.f.TestSingleShowFeedback(x.show.SpaceID)
	require.NoError(t, err)
	e := expiryEvent(discountPaidEvent(x))
	e.Summary.State = "exhausted"
	_, err = h.HandleDirectChargeEvent(x.ctx, e)
	require.NoError(t, err)
	require.Equal(t, "expired", x.readShow().Charge.State)
}

func (x *discountFixture) reopenable() {
	x.port.result, x.port.openErr = p.DirectChargeOpenResult{ChargeID: "dc_unit_original_1", State: "awaiting_payment", URL: "https://checkout.stripe.com/c/pay/cs_test_attempt"}, nil
}

func TestDiscountedCheckoutLapsesAndTheNextIsANewCharge(t *testing.T) {
	x, code := openDiscounted(t)
	x.lapse(t, code)
	require.Equal(t, "expired", x.readShow().Charge.State) // the lapsed charge stays closed
	st := x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.CodeClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.channelClaim().Status)
	require.NoError(t, x.f.lapseSingleShowCharge(x.ctx, x.show, "dc_unit_original", showpurchase.ReleaseCheckoutExpired)) // already closed: nothing to do

	// The next checkout is quoted afresh and prepared as a new charge.
	x.reopenable()
	q, req := x.quote(t, code)
	require.True(t, q.Discount.Applies())
	out, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, "dc_unit_original_1", out.ChargeID)
	require.Equal(t, &dbo4qnastage.ShowCharge{ID: "dc_unit_original_1", State: "checkout", Attempt: 1, DiscountCents: 1000, DiscountCode: code}, x.readShow().Charge)
	key, err := SingleShowChargeKeyAt(x.show, 1)
	require.NoError(t, err)
	require.Equal(t, key, x.port.prepared.Original.ProductKey)
	require.Equal(t, singleShowChargeKey0(t, x)+":1", key)

	// The first attempt's late expiry changes nothing.
	h, err := x.f.TestSingleShowFeedback(x.show.SpaceID)
	require.NoError(t, err)
	got, err := h.HandleDirectChargeEvent(x.ctx, expiryEvent(discountPaidEvent(x)))
	require.NoError(t, err)
	require.Equal(t, "accepted", got)
	require.Equal(t, "checkout", x.readShow().Charge.State)

	// The new attempt settles and consumes the claim.
	paid := SingleShowPayment{ChargeID: "dc_unit_original_1", EventID: "dc_unit_original_1:1", Consumer: SingleShowChargeConsumer, Mode: "test",
		SpaceID: string(x.show.SpaceID), ProductKey: key, Currency: "EUR", Seq: 1, AmountMinor: 900}
	decision, err := x.f.applyTestSingleShowPayment(x.ctx, paid)
	require.NoError(t, err)
	require.Equal(t, "accepted", decision.Answer)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	funding, err := (&Facade{singleShowLifecycle: &TestSingleShowLifecycle{Funding: fundingStub{}, SpaceID: x.show.SpaceID}, roomMemberAccess: x.f.roomMemberAccess, now: x.clock.now}).singleShowOriginal(x.show, x.readShow())
	require.NoError(t, err)
	require.Equal(t, key, funding.ProductKey)
}

func singleShowChargeKey0(t *testing.T, x *discountFixture) string {
	t.Helper()
	key, err := SingleShowChargeKey(x.show)
	require.NoError(t, err)
	return key
}

func TestFullPriceRetryAfterADiscountedLapseIsANewCharge(t *testing.T) {
	x, code := openDiscounted(t)
	x.lapse(t, code)
	x.reopenable()
	q, req := x.quote(t)
	require.Nil(t, q.Discount)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, &dbo4qnastage.ShowCharge{ID: "dc_unit_original_1", State: "checkout", Attempt: 1}, x.readShow().Charge)
	require.Nil(t, x.port.prepared.Original.Discount)
}

// A discount-window refusal proves nothing about an earlier checkout, which
// may be payable until the hold ends: nothing is closed or released.
func TestDiscountWindowRefusalReleasesNothing(t *testing.T) {
	x, code := openDiscounted(t)
	x.port.result, x.port.openErr = p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: "lapsed"}, p.ErrDirectChargeDiscountWindow
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Equal(t, "checkout", x.readShow().Charge.State)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
}

func TestAFullPriceExhaustedChargeIsNotLapsed(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, req := x.quote(t)
	x.exhaust()
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, ErrTryAgain)
	require.Equal(t, "checkout", x.readShow().Charge.State)
}

func TestLapseFailures(t *testing.T) {
	t.Run("release", func(t *testing.T) {
		x, _ := openDiscounted(t)
		x.inv.releaseErr = errDiscountTest
		require.ErrorIs(t, x.f.lapseSingleShowCharge(x.ctx, x.show, "dc_unit_original", showpurchase.ReleaseCheckoutExpired), errDiscountTest)
		require.Equal(t, "checkout", x.readShow().Charge.State)
	})
	t.Run("no show", func(t *testing.T) {
		x, _ := openDiscounted(t)
		require.Error(t, x.f.lapseSingleShowCharge(x.ctx, dal4qnastage.ShowRef{SpaceID: x.show.SpaceID, ShowID: "nosuchshow"}, "dc_unit_original", showpurchase.ReleaseCheckoutExpired))
	})
	t.Run("no consent recorded", func(t *testing.T) {
		x, _ := openDiscounted(t)
		s := x.readShow()
		s.Terms = nil
		x.setRecord(dal4qnastage.NewShowKey(x.show), s)
		require.NoError(t, x.f.lapseSingleShowCharge(x.ctx, x.show, "dc_unit_original", showpurchase.ReleaseCheckoutExpired))
		require.Equal(t, "expired", x.readShow().Charge.State)
	})
}

func TestABadStoredAttemptRefusesTheQuote(t *testing.T) {
	x, code := openDiscounted(t)
	s := x.readShow()
	s.Charge.Attempt = -1
	x.setRecord(dal4qnastage.NewShowKey(x.show), s)
	_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = SingleShowChargeKeyAt(dal4qnastage.ShowRef{}, 0)
	require.ErrorIs(t, err, ErrBadRequest)
}

func TestAVoucherValidTooBrieflyIsExpired(t *testing.T) {
	x := newDiscountCheckout(t, "1")
	voucher := x.voucher(t, "uAnn")
	x.editInvite(t, voucher, func(i *dbo4invitus.InviteDbo) { i.Expires = x.clock.t.Add(SingleShowDiscountMinHold - time.Minute) })
	q, _ := x.quote(t, voucher)
	require.Equal(t, &showpurchase.FirstDiscount{ListCents: 2400, PaidCents: 2400, Reason: DiscountReasonExpired}, q.Discount)
}

func TestAHeldDiscountOfItsOwnPayerIsRefusedAsOwn(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	code := x.code(t, "uAnn")
	x.holdFor(t, organiser.UserID, code, "dc_held", discChannelID)
	x.editInvite(t, code, func(i *dbo4invitus.InviteDbo) {
		i.FromUserID, i.From.UserID, i.TargetIDs[0] = organiser.UserID, organiser.UserID, organiser.UserID
	})
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := x.f.discounts.decideTx(ctx, tx, discountInput{payer: organiser.UserID, spaceID: "space", chargeRef: "dc_held",
			channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: discChannelID}, codes: []string{code}, listCents: 2900, units: 1})
		require.NoError(t, err)
		require.Equal(t, DiscountReasonOwnDiscount, plan.discount.Reason)
		require.False(t, plan.discount.Applies())
		return nil
	}))
}

func TestRecheckOfAnInvalidRequestIsABadRequest(t *testing.T) {
	require.ErrorIs(t, recheck(showpurchase.FirstDiscount{}, &discountPlan{}), ErrBadRequest)
}

func TestAReservedClaimIsBuiltOncePerCharge(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	code := x.code(t, "uAnn")
	var memo *dbo4invitus.DiscountClaim
	errRetry := errors.New("retry")
	reserve := func(fail error) error {
		return inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			plan, err := x.f.discounts.decideTx(ctx, tx, discountInput{payer: organiser.UserID, spaceID: "space", chargeRef: "dc_memo",
				channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: discChannelID}, codes: []string{code}, listCents: 2900, units: 1})
			require.NoError(t, err)
			if err = x.f.discounts.reserveTx(ctx, tx, plan, dbo4invitus.DiscountRailDirect, "dc_memo", x.clock.t.Add(time.Hour), &memo); err != nil {
				return err
			}
			return fail
		})
	}
	require.ErrorIs(t, reserve(errRetry), errRetry)
	first := *memo
	x.clock.t = x.clock.t.Add(time.Second) // a retry runs later; the claim does not change
	require.NoError(t, reserve(nil))
	require.Equal(t, first, *memo)
	require.True(t, first.ReservedAt.Equal(x.state(t, organiser.UserID, code).User.DiscountClaim.ReservedAt))
}

func TestAPrepareWindowRefusalReleasesNothing(t *testing.T) {
	x, code := openDiscounted(t)
	x.port.prepareErr = p.ErrDirectChargeDiscountWindow
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Equal(t, "checkout", x.readShow().Charge.State)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)

	// A first checkout refused so has nothing to close either.
	y := newDiscountCheckout(t, "0")
	code = y.code(t, "uAnn")
	y.port.prepareErr = p.ErrDirectChargeDiscountWindow
	_, req = y.quote(t, code)
	_, err = y.f.OpenSingleShowCheckout(y.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Nil(t, y.readShow().Charge)
}
