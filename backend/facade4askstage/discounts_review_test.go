package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/stretchr/testify/require"
)

// A new attempt is a new charge: whoever opens it consents afresh, to the
// terms offered now, and is its payer. The lapsed attempt's consent ended
// with it.
func TestANewAttemptTakesItsOwnConsent(t *testing.T) {
	x, code := openDiscounted(t)
	x.lapse()
	_, req := x.quote(t, code)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	require.Equal(t, "expired", x.readShow().Charge.State)

	cara := Caller{UserID: "uCara", SpaceID: organiser.SpaceID, SpaceRoles: organiser.SpaceRoles}
	roles := defaultSpaceRoles()
	roles.roles[cara.UserID] = []string{SpaceRoleOwner}
	x.f.spaceRoles = roles
	x.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, user string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: user == organiser.UserID || user == cara.UserID, Owner: true, ContactID: "contact"}, nil
	})
	terms := unitSingleTerms()
	terms.Version = "terms-v2" // the offered terms changed meanwhile
	x.f.singleShowCheckout.Terms = terms
	x.reopenable()
	q, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, cara, testReq, "", []string{code})
	require.NoError(t, err)
	require.True(t, q.Discount.Applies())
	req = x.req
	req.Tier, req.PriceCents, req.QuoteRevision, req.Channel, req.DiscountCodes = q.Tier, q.PriceCents, q.QuoteRevision, q.Channel, []string{code}
	req.Terms.Version = terms.Version
	_, err = x.f.OpenSingleShowCheckout(x.ctx, cara, req)
	require.NoError(t, err)
	s := x.readShow()
	require.Equal(t, 1, s.Charge.Attempt)
	require.Equal(t, cara.UserID, s.Terms.By)
	require.Equal(t, "terms-v2", s.Terms.Version)
	require.Equal(t, cara.UserID, x.port.prepared.Original.OpenRequest.PayerUserID)
	require.Equal(t, cara.UserID, x.state(t, cara.UserID, code).User.DiscountClaim.PayerUserID)

	// The new attempt settles on its own payer's claim.
	key, err := SingleShowChargeKeyAt(x.show, 1)
	require.NoError(t, err)
	paid := SingleShowPayment{ChargeID: "dc_unit_original_1", EventID: "dc_unit_original_1:1", Consumer: SingleShowChargeConsumer, Mode: "test",
		SpaceID: string(x.show.SpaceID), ProductKey: key, Currency: "EUR", Seq: 1, AmountMinor: 900}
	_, err = x.f.applyTestSingleShowPayment(x.ctx, paid)
	require.NoError(t, err)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.state(t, cara.UserID, code).User.DiscountClaim.Status)
	require.NotNil(t, x.state(t, cara.UserID, code).User.FirstPurchaseAt)
	require.Nil(t, x.state(t, organiser.UserID, code).User.FirstPurchaseAt)
}

// An open discounted charge whose claim expired without its expiry event can
// never open again: the next quote closes it (releasing the claim) and
// quotes a new attempt, decided afresh.
// later moves the show a week later, so the clock can pass a claim's hold.
func (x *discountFixture) later(t *testing.T) {
	t.Helper()
	e := x.calendar.entry(x.ctx, x.show)
	day, err := time.Parse(time.DateOnly, e.Schedule.Date)
	require.NoError(t, err)
	next := e.Schedule
	next.Date = day.AddDate(0, 0, 7).Format(time.DateOnly)
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return x.calendar.UpdateShowEntrySchedule(ctx, tx, organiser.UserID, x.show, next)
	}))
}

func TestALapsedHoldClosesTheOpenCharge(t *testing.T) {
	x, code := openDiscounted(t)
	x.later(t)
	x.clock.t = x.clock.t.Add(SingleShowDiscountHold + time.Minute)
	q, req := x.quote(t, code)
	require.True(t, q.Discount.Applies())
	s := x.readShow()
	require.Equal(t, "expired", s.Charge.State)
	st := x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.channelClaim().Status)

	x.reopenable()
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	s = x.readShow()
	require.Equal(t, &dbo4askstage.ShowCharge{ID: "dc_unit_original_1", State: "checkout", Attempt: 1, DiscountCents: 1000, DiscountCode: code}, s.Charge)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
	require.Equal(t, "dc_unit_original_1", x.channelClaim().ChargeRef)

	t.Run("a failing close is reported", func(t *testing.T) {
		y, ycode := openDiscounted(t)
		y.later(t)
		y.clock.t = y.clock.t.Add(SingleShowDiscountHold + time.Minute)
		y.inv.releaseErr = errDiscountTest
		_, err := y.f.QuoteSingleShowCheckoutDiscounted(y.ctx, organiser, testReq, "", []string{ycode})
		require.ErrorIs(t, err, errDiscountTest)
		require.Equal(t, "checkout", y.readShow().Charge.State)
	})
	require.Contains(t, lapsedChargeError{chargeID: "dc_x"}.Error(), "dc_x")
	require.ErrorIs(t, lapsedChargeError{}, showpurchase.ErrPurchaseQuoteChanged)
}

// A reopened full-price checkout presented with discount IDs reopens at full
// price: its pass-through decision rechecks as unchanged.
func TestAnOpenFullPriceCheckoutReopensWithCodesPresented(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, req := x.quote(t)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	code := x.code(t, "uAnn")
	q, req := x.quote(t, code)
	require.Equal(t, DiscountReasonCheckoutOpen, q.Discount.Reason)
	_, err = x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, &dbo4askstage.ShowCharge{ID: "dc_unit_original", State: "checkout"}, x.readShow().Charge)
}

func TestPackDiscountRetriesAndCaps(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	d := x.f.discounts
	code := x.code(t, "uAnn")
	offer := showpurchase.Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900}
	req := showpurchase.PackDiscountRequest{Scope: showpurchase.Scope{SpaceID: string(x.show.SpaceID), PayerUserID: organiser.UserID},
		Channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: discChannelID}, Codes: []string{code}, Offer: offer, OrderID: "order_1"}
	want, err := d.QuotePackDiscount(x.ctx, req)
	require.NoError(t, err)
	require.True(t, want.Applies())

	t.Run("bad codes", func(t *testing.T) {
		bad := req
		bad.Codes = []string{"bad"}
		require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, bad, want)), showpurchase.ErrInvalid)
	})

	req.ExpiresAt = x.clock.t.Add(showpurchase.PackDiscountHold)
	require.NoError(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)))
	require.Equal(t, 1, x.ch.writes)

	// A held claim names its channel: it is not held for another one.
	other := req
	other.Channel.ID = "UCbbbbbbbbbbbbbbbbbbbbbb"
	require.ErrorIs(t, onlyErr(d.ReservePackDiscount(x.ctx, other, want)), showpurchase.ErrPurchaseQuoteChanged)

	// Past its hold the claim is free: a retry for the same order reserves
	// it from scratch, the channel's copy included.
	x.clock.t = x.clock.t.Add(showpurchase.PackDiscountHold + time.Minute)
	req.ExpiresAt = x.clock.t.Add(showpurchase.PackDiscountHold)
	require.NoError(t, onlyErr(d.ReservePackDiscount(x.ctx, req, want)))
	require.Equal(t, 2, x.ch.writes)
	live := x.channelClaim()
	require.True(t, live.IsLive(x.clock.t))
	require.True(t, x.channelClaim().ExpiresAt.Equal(x.state(t, organiser.UserID, code).User.DiscountClaim.ExpiresAt))

	// A voucher holds no longer than it is valid.
	y := newDiscountCheckout(t, "0")
	voucher := y.voucher(t, "uAnn")
	expires := y.clock.t.Add(showpurchase.PackDiscountHold + 30*time.Minute).UTC().Truncate(time.Second)
	y.editInvite(t, voucher, func(i *dbo4invitus.InviteDbo) { i.Expires = expires })
	vreq := req
	vreq.Codes, vreq.ExpiresAt = []string{voucher}, y.clock.t.Add(showpurchase.PackDiscountHold+time.Hour)
	vwant, err := y.f.discounts.QuotePackDiscount(y.ctx, vreq)
	require.NoError(t, err)
	require.True(t, vwant.Applies())
	require.NoError(t, onlyErr(y.f.discounts.ReservePackDiscount(y.ctx, vreq, vwant)))
	require.True(t, expires.Equal(y.state(t, organiser.UserID, voucher).User.DiscountClaim.ExpiresAt))
}

// A paid claim is never released.
func TestAConsumedClaimIsNotReleased(t *testing.T) {
	x, code := openDiscounted(t)
	_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
	require.NoError(t, err)
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		step, err := x.f.discounts.PrepareReleaseTx(ctx, tx, showpurchase.ReleaseCheckoutExpired, organiser.UserID, code, "dc_unit_original")
		require.Nil(t, step)
		return err
	}))
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
}

// A discounted show streams only on the channel its discount was claimed
// for; going live without a stream is allowed.
func TestPaidChannelGate(t *testing.T) {
	x, code := openDiscounted(t)
	_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
	require.NoError(t, err)
	paidOn := &ChannelChoice{Platform: "youtube", ChannelID: discChannelID}
	burner := &ChannelChoice{Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}
	gate := func(s *dbo4askstage.ShowDbo, req VideoStartRequest) error {
		return inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return x.f.paidChannelGate(ctx, tx, s, req)
		})
	}
	s := x.readShow()
	require.NoError(t, gate(s, VideoStartRequest{Channel: paidOn}))
	require.NoError(t, gate(s, VideoStartRequest{}))                                      // no stream
	require.ErrorIs(t, gate(s, VideoStartRequest{Channel: burner}), ErrDiscountedChannel) // another linked channel
	require.ErrorIs(t, gate(s, VideoStartRequest{Target: &target}), ErrDiscountedChannel) // a pasted key, anywhere
	require.ErrorIs(t, gate(s, VideoStartRequest{Channel: &ChannelChoice{Platform: "twitch", ChannelID: discChannelID}}), ErrDiscountedChannel)
	require.ErrorIs(t, gate(s, VideoStartRequest{Channel: burner}), ErrBadRequest)

	full := *s
	full.Charge = &dbo4askstage.ShowCharge{ID: "dc_unit_original", State: "paid"}
	require.NoError(t, gate(&full, VideoStartRequest{Channel: burner})) // undiscounted
	noTerms := *s
	noTerms.Terms = nil
	require.ErrorIs(t, gate(&noTerms, VideoStartRequest{Channel: paidOn}), ErrInvalidState)
	gone := *s
	charge := *s.Charge
	charge.ID = "dc_other"
	gone.Charge = &charge
	require.NoError(t, gate(&gone, VideoStartRequest{Channel: burner})) // no claim names a channel
	x.inv.readErr = errDiscountTest
	require.ErrorIs(t, gate(s, VideoStartRequest{Channel: paidOn}), errDiscountTest)
	x.inv.readErr = nil
	desk := x.f.discounts
	x.f.discounts = nil
	require.ErrorIs(t, gate(s, VideoStartRequest{Channel: paidOn}), ErrDiscountsUnavailable)
	x.f.discounts = desk

	// Go-live refuses before anything is opened or written.
	before := x.readShow()
	_, err = x.f.StartVideoShow(x.ctx, organiser, VideoStartRequest{ShowRequest: testReq, Target: &target})
	require.ErrorIs(t, err, ErrDiscountedChannel)
	require.Equal(t, before, x.readShow())
	require.Equal(t, code, before.Charge.DiscountCode)
}

// onlyErr is a two-value call's error.
func onlyErr(_ time.Time, err error) error { return err }
