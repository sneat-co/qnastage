package facade4amastage

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/stretchr/testify/require"
)

// captureIncidents records every incident's message.
func captureIncidents(t *testing.T) *[]string {
	t.Helper()
	got, was := new([]string), incident
	incident = func(_ context.Context, format string, args ...any) { *got = append(*got, fmt.Sprintf(format, args...)) }
	t.Cleanup(func() { incident = was })
	return got
}

// firstPurchaseAt reads user's firstPurchaseAt from a real Invitus service.
func firstPurchaseAt(t *testing.T, db dal.DB, svc *discount4invitus.Service, user string) *time.Time {
	t.Helper()
	var st *discount4invitus.FirstDiscountState
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		st, err = svc.ReadFirstDiscountTx(ctx, tx, DiscountProductID, user, "")
		return err
	}))
	return st.User.FirstPurchaseAt
}

func newInvitus(t *testing.T, now func() time.Time) *discount4invitus.Service {
	t.Helper()
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: bytes.Repeat([]byte("k"), 32), Now: now})
	require.NoError(t, err)
	return svc
}

// #154: an unreadable invite's incident says what happened to the channel's
// discount, in each of consumeChannelTx's outcomes.
func TestAnUnreadableInviteReportsTheChannelOutcome(t *testing.T) {
	key := "youtube/" + discChannelID
	for _, c := range []struct {
		name, want string
		setup      func(x *discountFixture)
	}{
		{"its own claim", "consumed", func(*discountFixture) {}},
		{"already consumed", "already consumed", func(x *discountFixture) {
			c, at := x.channelClaim(), x.clock.t
			c.Status, c.ConsumedAt = dbo4invitus.DiscountClaimConsumed, &at
			x.ch.claims[key] = c
		}},
		{"another charge holds it", "not touched: another charge holds it", func(x *discountFixture) {
			c := x.channelClaim()
			c.ChargeRef, c.ExpiresAt = "dc_other", x.clock.t.Add(time.Hour)
			x.ch.claims[key] = c
		}},
		{"free", "re-asserted as consumed", func(x *discountFixture) { delete(x.ch.claims, key) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			x, code := openDiscounted(t)
			x.inv.invalid = code
			c.setup(x)
			got := captureIncidents(t)
			_, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
			require.NoError(t, err)
			require.NotEmpty(t, *got)
			require.Equal(t, fmt.Sprintf("charge dc_unit_original was paid with discount %s, whose invite can not be read (%v); settled, the voucher or code left as it is, the channel's discount %s",
				code, readRefusal(t, x, code), c.want), (*got)[len(*got)-1])
		})
	}
	t.Run("the payer holds no claim", func(t *testing.T) {
		x := newDiscountCheckout(t, "0")
		code := x.code(t, "uAnn")
		x.inv.invalid = code
		got := captureIncidents(t)
		require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			step, err := x.f.discounts.PrepareFirstPurchaseTx(ctx, tx, organiser.UserID, code, "dc_none", x.clock.t)
			if err != nil {
				return err
			}
			return step.Write(ctx, tx)
		}))
		require.Len(t, *got, 1)
		require.Contains(t, (*got)[0], "the channel's discount not touched: the payer holds no claim of it")
	})
}

// readRefusal is the refusal the spy answers for an invalid invite.
func readRefusal(t *testing.T, x *discountFixture, code string) error {
	t.Helper()
	var refusal error
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		_, refusal, err = x.f.discounts.readPayerTx(ctx, tx, organiser.UserID, code)
		return err
	}))
	require.Error(t, refusal)
	return refusal
}

// Gap 3 under the marker: a purchase made while discounts are off is set
// once, and once discounts are back on the payer's discount is refused.
func TestAPurchaseWithDiscountsOffCountsOnceTheyAreBackOn(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, req := x.quote(t)
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	desk := x.f.discounts
	x.f.discounts, x.f.firstPurchases = nil, NewFirstPurchaseMarker(x.inv)
	_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(1900))
	require.NoError(t, err)
	at := x.state(t, organiser.UserID, "").User.FirstPurchaseAt
	require.NotNil(t, at)
	first := *at

	// A later eligible purchase leaves firstPurchaseAt as it is.
	x.clock.t = x.clock.t.Add(48 * time.Hour)
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		step, err := x.f.firstPurchases.PrepareFirstPurchaseTx(ctx, tx, organiser.UserID, "", "dc_later", x.clock.t)
		if err != nil {
			return err
		}
		return step.Write(ctx, tx)
	}))
	require.True(t, x.state(t, organiser.UserID, "").User.FirstPurchaseAt.Equal(first))

	// Discounts back on: the payer's first-purchase discount is refused.
	x.f.discounts = desk
	code := x.code(t, "uAnn")
	require.NoError(t, inTx(t, x.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := x.f.discounts.decideTx(ctx, tx, discountInput{payer: organiser.UserID, channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: "UCbbbbbbbbbbbbbbbbbbbbbb"}, codes: []string{code}, listCents: 2900, units: 1})
		require.NoError(t, err)
		require.Equal(t, DiscountReasonAlreadyPurchase, plan.discount.Reason)
		return nil
	}))
}

// A paid demo never counts as the first purchase, under the marker too.
func TestAPaidDemoLeavesTheFirstPurchaseUnsetUnderTheMarker(t *testing.T) {
	v, _ := newPaidDemoCheckout(t, true)
	svc := newInvitus(t, v.clock.now)
	v.f.firstPurchases = NewFirstPurchaseMarker(svc)
	ctx := facade.WithSneatDB(t.Context(), v.db)
	require.NoError(t, inTx(t, v.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := slugs.Claim(ctx, tx, showSlugNamespace(), v.readShow().Code, string(v.show.SpaceID)+"/"+v.show.ShowID, "show")
		return err
	}))
	quote, err := v.f.QuoteSingleShowCheckout(ctx, organiser, testReq, "")
	require.NoError(t, err)
	_, err = v.f.OpenSingleShowCheckout(ctx, organiser, OpenSingleShowCheckoutRequest{ShowRequest: testReq, Channel: quote.Channel, PriceCents: quote.PriceCents, Currency: quote.Currency, QuoteRevision: quote.QuoteRevision, Demo: true,
		Terms: SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms}})
	require.NoError(t, err)
	got, err := v.f.applyTestSingleShowPayment(ctx, SingleShowPayment{ChargeID: "dc_unit_original", EventID: "dc_unit_original:1", Consumer: SingleShowChargeConsumer, Mode: "test", SpaceID: string(v.show.SpaceID),
		ProductKey: "show:" + string(v.show.SpaceID) + ":" + v.show.ShowID + ":pay", Currency: "EUR", Seq: 1, AmountMinor: 500})
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer) // settled
	require.Equal(t, int64(500), v.readShow().PaidMinor())
	require.Nil(t, firstPurchaseAt(t, v.db, svc, organiser.UserID))
}

// A boost take settles in Paymentus's wallet (QuestionTakeSettlement), never
// through a first-purchase recorder: with the marker bound, nobody's first
// purchase is recorded.
func TestABoostTakeNeverRecordsAFirstPurchase(t *testing.T) {
	e, show, settlement := liveTakeEnv(t)
	svc := newInvitus(t, e.clock.now)
	e.f.firstPurchases = NewFirstPurchaseMarker(svc)
	q := e.submitAs(viewer1, "boost-1", "First?")
	e.approve(q)
	e.clock.tick()
	_, err := e.f.TakeQuestionLiveByCode(t.Context(), hostUser, QuestionByCodeRequest{Code: show.Code, QuestionID: q})
	require.NoError(t, err)
	require.NotEmpty(t, settlement.targets) // the take settled
	for _, user := range []string{organiser.UserID, hostUser.UserID, viewer1.UserID} {
		require.Nil(t, firstPurchaseAt(t, e.db, svc, user), user)
	}
}

// paymentusMinCheckoutLife is Paymentus's minimum discount window
// (directcharge.MinCheckoutLife in paymentus backend/v0.87.0: 30m +
// DispatchWindow 1m + 1m). The architecture check keeps directcharge out of
// backend/, so emulatortest/discount_window_test.go pins this copy to it.
const paymentusMinCheckoutLife = 32 * time.Minute

// discountWindowMargin is the least slack Until must leave above
// paymentusMinCheckoutLife at open: prepare-to-open latency and retries.
const discountWindowMargin = 30 * time.Minute

// #3: SingleShowDiscountHold is 25h (Invitus's 26h maximum hold less an
// hour). Until = claim expiry − ReleaseSkew, so even a voucher capped to the
// least hold the desk accepts (SingleShowDiscountMinHold, 2h) leaves 1h45m
// at open: above Paymentus's 32m minimum discount window with margin, and
// the session's full DirectCheckoutLife (1h) fits, so it is never shortened.
func TestTheDiscountHoldOutlivesPaymentusMinimumWindow(t *testing.T) {
	require.Equal(t, 25*time.Hour, SingleShowDiscountHold)
	require.Equal(t, 2*time.Hour, SingleShowDiscountMinHold)
	for _, hold := range []time.Duration{SingleShowDiscountHold, SingleShowDiscountMinHold} {
		require.GreaterOrEqual(t, hold-ReleaseSkew, paymentusMinCheckoutLife+discountWindowMargin, hold)
		require.GreaterOrEqual(t, hold-ReleaseSkew, DirectCheckoutLife, hold)
	}
}

// The typed-nil hazard: a nil pointer port binds nothing, never a desk or
// marker whose every call panics.
func TestANilPointerPortIsUnbound(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	nilSvc := (*discount4invitus.Service)(nil)
	require.Nil(t, NewFirstPurchaseMarker(nilSvc))
	require.Nil(t, NewFirstDiscountDesk(x.db, nilSvc, x.ch, nil))
	require.Nil(t, NewFirstDiscountDesk(x.db, x.inv, (*channelFake)(nil), nil))
	off := newFacade(x.db, Options{FirstDiscounts: nilSvc, ChannelDiscounts: x.ch})
	require.Nil(t, off.discounts)
	require.Nil(t, off.firstPurchases)
	marked := newFacade(x.db, Options{FirstDiscounts: nilSvc, FirstPurchases: x.inv})
	require.NotNil(t, marked.firstPurchases)
	require.Same(t, x.inv, marked.firstPurchases.recorder)
	// A nil-pointer recorder falls back to the bound discount service.
	fallback := newFacade(x.db, Options{FirstDiscounts: x.inv, ChannelDiscounts: x.ch, FirstPurchases: nilSvc})
	require.NotNil(t, fallback.firstPurchases)
	require.Same(t, x.inv, fallback.firstPurchases.recorder)
	// A nil-pointer database binds no desk.
	require.Nil(t, NewFirstDiscountDesk((*nilCoordinator)(nil), x.inv, x.ch, nil))
	require.NotNil(t, NewFirstDiscountDesk(x.db, x.inv, x.ch, nil))
}

type nilCoordinator struct{ dal.TransactionCoordinator }

// The marker logs, with discounts off, a charge that still names a
// discount, and settles it without consuming it.
func TestTheMarkerLogsADiscountItCanNotConsume(t *testing.T) {
	y, code := openDiscounted(t)
	y.f.discounts, y.f.firstPurchases = nil, NewFirstPurchaseMarker(y.inv)
	got := captureIncidents(t)
	_, err := y.f.applyTestSingleShowPayment(y.ctx, y.payment(900))
	require.NoError(t, err)
	require.Equal(t, []string{"charge dc_unit_original was paid with discount " + code + " while discounts are off; settled without consuming it, its voucher or code and channel left reserved until their holds lapse (do not turn discounts off once live)"}, *got)
	st := y.state(t, organiser.UserID, code)
	require.NotNil(t, st.User.FirstPurchaseAt)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, st.User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, y.channelClaim().Status)
}
