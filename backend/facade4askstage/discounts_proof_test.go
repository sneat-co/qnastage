package facade4askstage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/stretchr/testify/require"
)

// A quote never releases a payable checkout's claim: a channel unlinked or
// unverified after the checkout opened is a changed quote, and the claim
// stays held until a proof (its expiry, an exhausted checkout, its hold's
// end) releases it.
func TestAQuoteNeverReleasesAPayableCheckout(t *testing.T) {
	t.Run("unverified channel", func(t *testing.T) {
		x, code := openDiscounted(t)
		x.ch.unlinked = true
		_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
		require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
		require.Equal(t, "checkout", x.readShow().Charge.State)
		require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
		require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
	})
	t.Run("plan's channel unlinked", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		yt := dbo4askstage.SpaceChannel{Platform: "youtube", ChannelID: discChannelID}
		planOnLinked(t, x, "", yt)
		code := x.code(t, "uAnn")
		_, req := x.quote(t, code)
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.NoError(t, err)
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return UnlinkSpaceChannel(ctx, tx, x.show.SpaceID, yt)
		}))
		_, err = x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
		require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
		require.Equal(t, "checkout", x.readShow().Charge.State)
		require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
		// The old checkout is paid: it settles and consumes everything.
		_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
		require.NoError(t, err)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	})
	t.Run("the channel's read fails", func(t *testing.T) {
		x, code := openDiscounted(t)
		x.ch.readErr = errDiscountTest
		_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
		require.ErrorIs(t, err, errDiscountTest)
	})
	t.Run("the claim's read fails", func(t *testing.T) {
		x, code := openDiscounted(t)
		x.inv.readErr = errDiscountTest
		_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
		require.ErrorIs(t, err, errDiscountTest)
	})
}

// Only a proof releases.
func TestReleaseNeedsAProof(t *testing.T) {
	x, code := openDiscounted(t)
	d := x.f.discounts
	release := func(proof showpurchase.ReleaseProof) error {
		return inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			step, err := d.PrepareReleaseTx(ctx, tx, proof, organiser.UserID, code, "dc_unit_original")
			if err != nil {
				return err
			}
			return step.Write(ctx, tx)
		})
	}
	require.ErrorIs(t, release(""), ErrReleaseUnproven)
	require.ErrorIs(t, release(showpurchase.ReleaseHoldExpired), ErrReleaseUnproven) // still live
	require.ErrorIs(t, release(showpurchase.ReleaseHoldExpired), showpurchase.ErrPurchaseQuoteChanged)
	x.ch.readErr = errDiscountTest
	require.ErrorIs(t, release(showpurchase.ReleaseCheckoutExpired), errDiscountTest)
	x.ch.readErr = nil
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	require.ErrorIs(t, d.ReleasePackDiscount(x.ctx, showpurchase.Order{}, showpurchase.ReleaseHoldExpired), ErrReleaseUnproven)

	// A channel copy already consumed is never released.
	c := x.channelClaim()
	c.Status, c.ConsumedAt = dbo4invitus.DiscountClaimConsumed, &x.clock.t
	x.ch.claims["youtube/"+discChannelID] = c
	require.NoError(t, release(showpurchase.ReleaseCheckoutExpired))
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
}

// releasedThenPaid opens a discounted checkout, has Paymentus prove it
// expired (releasing the claim), and returns the late payment.
func releasedThenPaid(t *testing.T) (*discountFixture, string, SingleShowPayment) {
	t.Helper()
	x, code := openDiscounted(t)
	h, err := x.f.TestSingleShowFeedback(x.show.SpaceID)
	require.NoError(t, err)
	_, err = h.HandleDirectChargeEvent(x.ctx, expiryEvent(discountPaidEvent(x)))
	require.NoError(t, err)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	pay := x.payment(900)
	pay.Seq, pay.EventID = 2, "dc_unit_original:2"
	return x, code, pay
}

// A verified payment always settles; where its discount can not be
// consumed again, the incident is logged and the payment stands.
func TestALatePaymentSettlesWhateverHappenedToItsDiscount(t *testing.T) {
	t.Run("a code revoked meanwhile is still consumed by its payment", func(t *testing.T) {
		x, code, pay := releasedThenPaid(t)
		_, err := x.inv.Service.RevokeDiscount(x.as("uAnn"), DiscountProductID, code)
		require.NoError(t, err)
		_, err = x.f.applyTestSingleShowPayment(x.ctx, pay)
		require.NoError(t, err)
		st := x.state(t, organiser.UserID, code)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.User.DiscountClaim.Status)
		require.NotNil(t, st.User.FirstPurchaseAt)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	})
	t.Run("another charge holds the channel", func(t *testing.T) {
		x, code, pay := releasedThenPaid(t)
		other := x.channelClaim()
		other.ChargeRef, other.Status, other.ReleasedAt, other.ExpiresAt = "dc_other", dbo4invitus.DiscountClaimReserved, nil, x.clock.t.Add(time.Hour)
		x.ch.claims["youtube/"+discChannelID] = other
		_, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
		require.NoError(t, err)
		require.Equal(t, "dc_other", x.channelClaim().ChargeRef)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	})
	for _, refusal := range []error{discount4invitus.ErrDiscountClaimTaken, discount4invitus.ErrClaimNotFound, discount4invitus.ErrClaimConsumed} {
		t.Run("another claim holds a copy: "+refusal.Error(), func(t *testing.T) {
			x, _, pay := releasedThenPaid(t)
			x.inv.consumeErr = fmt.Errorf("refused: %w", refusal)
			_, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
			require.NoError(t, err) // settled, the incident logged
		})
	}
	t.Run("its invite reads as invalid", func(t *testing.T) {
		x, code := openDiscounted(t)
		x.inv.invalid = code
		incidents := countIncidents(t)
		_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
		require.NoError(t, err)         // settled
		require.Equal(t, 1, *incidents) // logged once
		// The channel's discount is still consumed: it can not be used again.
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
		// The paid show still goes live to its channel's saved destinations.
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return x.f.paidChannelGate(ctx, tx, x.readShow(), VideoStartRequest{Channel: &ChannelChoice{Platform: "youtube", ChannelID: discChannelID}, DestinationIDs: []string{"dest1"}})
		}))
		// Another channel is still refused.
		require.ErrorIs(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return x.f.paidChannelGate(ctx, tx, x.readShow(), VideoStartRequest{Channel: &ChannelChoice{Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}, DestinationIDs: []string{"dest1"}})
		}), ErrDiscountedChannel)
		x.inv.invalid = ""
		st := x.state(t, organiser.UserID, code)
		require.NotNil(t, st.User.FirstPurchaseAt)
		require.Equal(t, dbo4invitus.DiscountClaimReserved, st.User.DiscountClaim.Status) // Invitus could not consume it
	})
	t.Run("a claim that does not match", func(t *testing.T) {
		x, _, pay := releasedThenPaid(t)
		x.inv.consumeErr = fmt.Errorf("refused: %w", discount4invitus.ErrClaimMismatch)
		_, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
		require.NoError(t, err)
	})
	t.Run("consuming fails", func(t *testing.T) {
		x, _, pay := releasedThenPaid(t)
		x.inv.consumeErr = errDiscountTest
		_, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
		require.ErrorIs(t, err, errDiscountTest)
	})
	t.Run("the channel's read fails", func(t *testing.T) {
		x, _, pay := releasedThenPaid(t)
		x.ch.readErr = errDiscountTest
		_, err := x.f.applyTestSingleShowPayment(x.ctx, pay)
		require.ErrorIs(t, err, errDiscountTest)
	})
	t.Run("the payer holds no claim of it", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		code := x.code(t, "uAnn")
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			step, err := x.f.discounts.PrepareFirstPurchaseTx(ctx, tx, organiser.UserID, code, "dc_none", x.clock.t)
			if err != nil {
				return err
			}
			return step.Write(ctx, tx)
		}))
		require.NotNil(t, x.state(t, organiser.UserID, code).User.FirstPurchaseAt)
	})
}

// A payment of an earlier attempt, after the show moved to a new charge,
// never funds the show twice: it is refunded in full.
func TestAnEarlierAttemptsPaymentIsRefunded(t *testing.T) {
	x, code := openDiscounted(t)
	x.lapse(t, code)
	x.reopenable()
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, 1, x.readShow().Charge.Attempt)
	for range 2 { // a replay answers the same
		got, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
		require.NoError(t, err)
		require.Equal(t, SingleShowPaidDecision{Answer: "refund_owed", CancelKey: singleShowCancelKey, Reason: CancelReasonSupersededAttempt}, got)
	}
	require.Equal(t, "checkout", x.readShow().Charge.State) // the current attempt is untouched

	// Paymentus refunds it and then reports its lifecycle: acknowledged.
	h, err := x.f.TestSingleShowFeedback(x.show.SpaceID)
	require.NoError(t, err)
	old := p.DirectChargeFundingRequest{ChargeID: "dc_unit_original", Consumer: SingleShowChargeConsumer, SpaceID: string(x.show.SpaceID), ProductKey: singleShowChargeKey0(t, x), Amount: 900}
	for seq, kind := range map[int]string{2: p.DirectChargeServiceCancelled, 3: p.DirectChargeFullReturnReversed} {
		answer, err := h.HandleDirectChargeEvent(x.ctx, serviceEvent(old, seq, 1, kind, false))
		require.NoError(t, err, kind)
		require.Equal(t, "accepted", answer, kind)
	}
	require.Equal(t, "checkout", x.readShow().Charge.State)
}

func TestAPackReserveOfNothingHoldsNothing(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	offer := showpurchase.Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900}
	req := showpurchase.PackDiscountRequest{Scope: showpurchase.Scope{SpaceID: string(x.show.SpaceID), PayerUserID: organiser.UserID},
		Channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: discChannelID}, Offer: offer, OrderID: "order_1", ExpiresAt: x.clock.t.Add(time.Hour)}
	_, err := x.f.discounts.ReservePackDiscount(x.ctx, req, showpurchase.FirstDiscount{ListCents: 7500, PaidCents: 7500})
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
}

// The discount's creator becomes the buyer's referrer at the first paid
// purchase; a refusal to fix it is logged, a storage failure retried.
func TestAFirstPaidPurchaseFixesTheReferrerFromItsDiscount(t *testing.T) {
	x, code := openDiscounted(t)
	_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
	require.NoError(t, err)
	st := x.state(t, organiser.UserID, code)
	require.NotNil(t, st.User.Fixed)
	require.Equal(t, "uAnn", st.User.Fixed.ReferrerID)
	_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(900)) // a replay
	require.NoError(t, err)

	y, _ := openDiscounted(t)
	y.inv.fixErr = fmt.Errorf("refused: %w", discount4invitus.ErrClaimMismatch)
	_, err = y.f.applyTestSingleShowPayment(y.ctx, y.payment(900))
	require.NoError(t, err)

	z, _ := openDiscounted(t)
	z.inv.fixErr = errDiscountTest
	_, err = z.f.applyTestSingleShowPayment(z.ctx, z.payment(900))
	require.ErrorIs(t, err, errDiscountTest)
}

// An exhausted discounted charge is closed, and its claim released, once
// every session it may have started expired more than ReleaseSkew ago
// (Paymentus CheckoutExpiresAt; zero: none was started), whatever the error.
func TestAnExhaustedChargeReleasesOnceItsSessionsExpired(t *testing.T) {
	for name, tc := range map[string]struct {
		expires  func(now time.Time) time.Time
		err      error
		released bool
	}{
		"still payable":         {func(now time.Time) time.Time { return now.Add(time.Hour) }, errDiscountTest, false},
		"within the skew":       {func(now time.Time) time.Time { return now.Add(-ReleaseSkew) }, errDiscountTest, false},
		"expired past the skew": {func(now time.Time) time.Time { return now.Add(-ReleaseSkew - time.Second) }, errDiscountTest, true},
		"no session ever":       {func(time.Time) time.Time { return time.Time{} }, errDiscountTest, true},
		"a paused worker's nil": {func(now time.Time) time.Time { return now.Add(-ReleaseSkew - time.Minute) }, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			x, code := openDiscounted(t)
			x.port.result, x.port.openErr = p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: SingleShowChargeExhausted, CheckoutExpiresAt: tc.expires(x.clock.t)}, tc.err
			_, req := x.quote(t, code)
			_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
			require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
			status, state := dbo4invitus.DiscountClaimReserved, "checkout"
			if tc.released {
				status, state = dbo4invitus.DiscountClaimReleased, "expired"
			}
			require.Equal(t, state, x.readShow().Charge.State)
			require.Equal(t, status, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
			require.Equal(t, status, x.channelClaim().Status)
		})
	}
	t.Run("a failing close is reported", func(t *testing.T) {
		x, code := openDiscounted(t)
		x.port.result, x.port.openErr = p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: SingleShowChargeExhausted}, errDiscountTest
		_, req := x.quote(t, code)
		x.port.duringOpen = func() { x.inv.releaseErr = errDiscountTest }
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.ErrorIs(t, err, ErrTryAgain)
		require.Equal(t, "checkout", x.readShow().Charge.State)
	})
}

// countIncidents counts the discount incidents logged during the test.
func countIncidents(t *testing.T) *int {
	t.Helper()
	n, was := new(int), incident
	incident = func(context.Context, string, ...any) { *n++ }
	t.Cleanup(func() { incident = was })
	return n
}

// Discounts off (no key): every eligible non-demo paid settlement still
// records the payer's first purchase, so it counts once discounts are on.
func TestFirstPurchaseIsRecordedWithDiscountsOff(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, req := x.quote(t)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	x.f.discounts, x.f.firstPurchases = nil, NewFirstPurchaseMarker(x.inv)
	incidents := countIncidents(t)
	_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(1900))
	require.NoError(t, err)
	require.NotNil(t, x.state(t, organiser.UserID, "").User.FirstPurchaseAt)
	require.Zero(t, *incidents)

	// A charge that took a discount before they were switched off settles
	// too, marking the first purchase and logging the unconsumed discount.
	y, _ := openDiscounted(t)
	y.f.discounts, y.f.firstPurchases = nil, NewFirstPurchaseMarker(y.inv)
	_, err = y.f.applyTestSingleShowPayment(y.ctx, y.payment(900))
	require.NoError(t, err)
	require.NotNil(t, y.state(t, organiser.UserID, "").User.FirstPurchaseAt)
	require.Equal(t, 1, *incidents)

	// A failing read is retried.
	z := newDiscountCheckout(t, "0")
	_, req = z.quote(t)
	_, err = z.f.OpenSingleShowCheckout(z.ctx, organiser, req)
	require.NoError(t, err)
	z.f.discounts, z.f.firstPurchases = nil, NewFirstPurchaseMarker(z.inv)
	z.inv.readErr = errDiscountTest
	_, err = z.f.applyTestSingleShowPayment(z.ctx, z.payment(1900))
	require.ErrorIs(t, err, errDiscountTest)

	// No recorder, no marker; nil prepares nothing.
	require.Nil(t, NewFirstPurchaseMarker(nil))
	step, err := (*FirstPurchaseMarker)(nil).PrepareFirstPurchaseTx(x.ctx, nil, organiser.UserID, "", "c", x.clock.t)
	require.NoError(t, err)
	require.Nil(t, step)
	step.AfterCommit(x.ctx)
	(&FirstPurchaseStep{}).AfterCommit(x.ctx) // a marker's step enqueues nothing
}

func TestTheFirstPurchaseRecorderIsAlwaysBound(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	off := newFacade(x.db, Options{FirstPurchases: x.inv})
	require.Nil(t, off.discounts)
	require.NotNil(t, off.firstPurchases)
	on := newFacade(x.db, Options{FirstDiscounts: x.inv, ChannelDiscounts: x.ch})
	require.NotNil(t, on.discounts)
	require.NotNil(t, on.firstPurchases) // FirstDiscounts serves it
	none := newFacade(x.db, Options{})
	require.Nil(t, none.firstPurchases)
}

// The 3-D Secure example (founder): the hold ends 12:00, so the checkout's
// Until is 11:45 and the claim can not be released before 12:15. A payment
// confirmed at 12:06 settles on P's still-held claim, consumed normally,
// with no incident; a hold-expired release at 12:10 is refused, at 12:16 it
// succeeds.
func TestASlowConfirmationInsideTheSkewSettlesNormally(t *testing.T) {
	open := func(t *testing.T) (*discountFixture, string, time.Time) {
		t.Helper()
		x := newDiscountCheckout(t, "0")
		x.later(t)
		code := x.code(t, "uAnn")
		_, req := x.quote(t, code)
		_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
		require.NoError(t, err)
		noon := x.state(t, organiser.UserID, code).User.DiscountClaim.ExpiresAt // 12:00
		require.True(t, noon.Equal(x.clock.t.Add(SingleShowDiscountHold)))
		require.True(t, x.port.prepared.Original.OpenRequest.Discount.Until.Equal(noon.Add(-15*time.Minute))) // 11:45
		require.Equal(t, 15*time.Minute, ReleaseSkew)
		return x, code, noon
	}
	t.Run("paid at 12:06", func(t *testing.T) {
		x, code, noon := open(t)
		incidents := countIncidents(t)
		x.clock.t = noon.Add(6 * time.Minute)
		_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
		require.NoError(t, err)
		st := x.state(t, organiser.UserID, code)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.User.DiscountClaim.Status)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.CodeClaim.Status)
		require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
		require.Zero(t, *incidents)
	})
	t.Run("released only after 12:15", func(t *testing.T) {
		x, code, noon := open(t)
		release := func(at time.Time) error {
			x.clock.t = at
			return inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				step, err := x.f.discounts.PrepareReleaseTx(ctx, tx, showpurchase.ReleaseHoldExpired, organiser.UserID, code, "dc_unit_original")
				if err != nil {
					return err
				}
				return step.Write(ctx, tx)
			})
		}
		require.ErrorIs(t, release(noon.Add(10*time.Minute)), ErrReleaseUnproven)
		require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
		require.NoError(t, release(noon.Add(16*time.Minute)))
		require.Equal(t, dbo4invitus.DiscountClaimReleased, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	})
}
