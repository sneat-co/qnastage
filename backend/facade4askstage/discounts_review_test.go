package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/stretchr/testify/require"
)

// A new attempt is a new charge: whoever opens it consents afresh, to the
// terms offered now, and is its payer. The lapsed attempt's consent ended
// with it.
func TestANewAttemptTakesItsOwnConsent(t *testing.T) {
	x, code := openDiscounted(t)
	x.lapse(t, code)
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
	req := x.req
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
	opened := x.clock.t
	// Just past the hold, within the skew margin: a changed quote, nothing
	// released.
	x.clock.t = opened.Add(SingleShowDiscountHold + time.Minute)
	_, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", []string{code})
	require.ErrorIs(t, err, ErrReleaseUnproven)
	require.Equal(t, "checkout", x.readShow().Charge.State)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	x.clock.t = opened.Add(SingleShowDiscountHold + ReleaseSkew + time.Minute)
	q, req := x.quote(t, code)
	require.True(t, q.Discount.Applies())
	s := x.readShow()
	require.Equal(t, "expired", s.Charge.State)
	st := x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.channelClaim().Status)

	x.reopenable()
	_, err = x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	s = x.readShow()
	require.Equal(t, &dbo4askstage.ShowCharge{ID: "dc_unit_original_1", State: "checkout", Attempt: 1, DiscountCents: 1000, DiscountCode: code}, s.Charge)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
	require.Equal(t, "dc_unit_original_1", x.channelClaim().ChargeRef)

	t.Run("a failing close is reported", func(t *testing.T) {
		y, ycode := openDiscounted(t)
		y.later(t)
		y.clock.t = y.clock.t.Add(SingleShowDiscountHold + ReleaseSkew + time.Minute)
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
	require.True(t, expires.Add(time.Second).Equal(y.state(t, organiser.UserID, voucher).User.DiscountClaim.ExpiresAt)) // DiscountEnd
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
	saved := func(ch *ChannelChoice) VideoStartRequest {
		return VideoStartRequest{Channel: ch, DestinationIDs: []string{"dest1"}}
	}
	require.NoError(t, gate(s, saved(paidOn)))
	require.NoError(t, gate(s, VideoStartRequest{}))                                      // no stream
	require.NoError(t, gate(s, VideoStartRequest{Channel: burner}))                       // a channel's background, no stream
	require.ErrorIs(t, gate(s, saved(burner)), ErrDiscountedChannel)                      // another linked channel
	require.ErrorIs(t, gate(s, VideoStartRequest{Target: &target}), ErrDiscountedChannel) // a pasted key, anywhere
	for name, req := range map[string]VideoStartRequest{
		"landscape": {Channel: paidOn, Target: &target},
		"second":    {Channel: paidOn, SecondTarget: &target},
		"vertical":  {Channel: paidOn, VerticalTarget: &target},
	} { // a pasted key beside the paid channel can point anywhere
		require.ErrorIs(t, gate(s, req), ErrDiscountedChannel, name)
	}
	require.ErrorIs(t, gate(s, saved(&ChannelChoice{Platform: "twitch", ChannelID: discChannelID})), ErrDiscountedChannel)
	require.ErrorIs(t, gate(s, saved(burner)), ErrBadRequest)

	full := *s
	full.Charge = &dbo4askstage.ShowCharge{ID: "dc_unit_original", State: "paid"}
	require.NoError(t, gate(&full, VideoStartRequest{Channel: paidOn, Target: &target})) // undiscounted
	noTerms := *s
	noTerms.Terms = nil
	require.ErrorIs(t, gate(&noTerms, saved(paidOn)), ErrInvalidState)
	gone := *s
	charge := *s.Charge
	charge.ID = "dc_other"
	gone.Charge = &charge
	require.NoError(t, gate(&gone, saved(burner))) // no claim names a channel
	x.inv.readErr = errDiscountTest
	require.ErrorIs(t, gate(s, saved(paidOn)), errDiscountTest)
	x.inv.readErr = nil
	desk := x.f.discounts
	x.f.discounts = nil
	require.ErrorIs(t, gate(s, saved(paidOn)), ErrDiscountsUnavailable)
	x.f.discounts = desk

	// Go-live with the paid channel beside a pasted key is refused too.
	_, err = x.f.StartVideoShow(x.ctx, organiser, VideoStartRequest{ShowRequest: testReq, Channel: paidOn, Target: &target})
	require.ErrorIs(t, err, ErrDiscountedChannel)

	// Go-live refuses before anything is opened or written.
	before := x.readShow()
	_, err = x.f.StartVideoShow(x.ctx, organiser, VideoStartRequest{ShowRequest: testReq, Target: &target})
	require.ErrorIs(t, err, ErrDiscountedChannel)
	require.Equal(t, before, x.readShow())
	require.Equal(t, code, before.Charge.DiscountCode)

	// The paid channel's saved destinations go live: the gate reads the
	// host's request, not the targets they resolve to.
	x.f.streamChannels = &fakeChannels{resolved: ResolvedChannelStream{Landscape: []StreamTarget{landA}, Background: bgURLs, Handle: "@studio_q"}, bg: bgURLs}
	x.f.streamer = pictureStreamer{x.stream}
	x.clock.t = friStart
	x.f.videoSpaces = nil
	x.f.singleShowLifecycle = &TestSingleShowLifecycle{SpaceID: x.show.SpaceID, Funding: &testedServiceFunding{db: x.db, original: p.DirectChargeFundingRequest{
		ChargeID: "dc_unit_original", Consumer: SingleShowChargeConsumer, ProductKey: singleShowChargeKey0(t, x), SpaceID: string(x.show.SpaceID),
		PayerUserID: organiser.UserID, Currency: "EUR", Amount: 900}}}
	live, err := x.f.StartVideoShow(x.ctx, organiser, VideoStartRequest{ShowRequest: testReq, Channel: paidOn, DestinationIDs: []string{"dest1"}})
	require.NoError(t, err)
	require.NotNil(t, live)
	require.Equal(t, dbo4askstage.ShowStateLive, x.readShow().State)
}

// onlyErr is a two-value call's error.
func onlyErr(_ time.Time, err error) error { return err }
