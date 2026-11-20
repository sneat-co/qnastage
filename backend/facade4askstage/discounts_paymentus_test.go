package facade4askstage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/directcharge"
	"github.com/sneat-co/paymentus/backend/directcharge/dcport"
	"github.com/sneat-co/paymentus/backend/firstdiscount"
	"github.com/sneat-co/paymentus/backend/paymentustest"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/stretchr/testify/require"
)

type acceptAll struct{}

func (acceptAll) HandleDirectChargeEvent(context.Context, directcharge.FeedbackEvent) (string, error) {
	return "accepted", nil
}

// realDirectCharges replaces the fixture's Preparation stub with Paymentus
// v0.87.0's own directcharge consumer (#235) on the fixture's database, over
// paymentustest's provider fake: the facade then sees Paymentus's real
// states and CheckoutExpiresAt, not canned answers.
func realDirectCharges(t *testing.T, x *discountFixture) (*paymentustest.DirectChargeFake, directcharge.DalgoStore) {
	t.Helper()
	fake := paymentustest.NewDirectChargeFake(dcport.Test, x.clock.t)
	rule := firstdiscount.AskStageRule()
	store := directcharge.DalgoStore{DB: x.db}
	n := 0
	svc, err := directcharge.New(directcharge.Config{DB: "sneat-eur3-1/(default)", Store: store, Now: x.clock.now,
		Providers: map[dcport.Mode]dcport.Provider{dcport.Test: fake},
		Registrations: []directcharge.Registration{{Tag: SingleShowChargeConsumer, DisplayName: "AskStage show", TaxCode: x.f.singleShowCheckout.TaxCode,
			SuccessURL: "https://askstage.invalid/paid", CancelURL: "https://askstage.invalid/cancel", Currency: "EUR", MaxAmount: 5900,
			CheckoutLife: DirectCheckoutLife, Modes: []dcport.Mode{dcport.Test}, Handler: acceptAll{}, FirstDiscountRule: &rule, FirstDiscountUnits: 1}},
		Token: func() string { n++; return fmt.Sprintf("token-%d", n) }})
	require.NoError(t, err)
	c, err := svc.Handle(SingleShowChargeConsumer)
	require.NoError(t, err)
	var _ p.DirectChargePreparation = c
	x.f.singleShowCheckout.Preparation = c
	return fake, store
}

// Pinned against Paymentus #235 itself: a successful first discounted open
// answers awaiting_payment, its one generation storing a non-zero expiry no
// later than Until; the claim stays reserved, on a re-open too.
func TestAgainstPaymentusAFirstDiscountedOpenAwaitsPayment(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	_, store := realDirectCharges(t, x)
	code := x.code(t, "uAnn")
	_, req := x.quote(t, code)
	out, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.NotEmpty(t, out.URL)
	charge := x.readShow().Charge.ID
	r, err := store.Get(x.ctx, charge)
	require.NoError(t, err)
	require.Equal(t, directcharge.StateAwaitingPayment, r.State)
	require.Len(t, r.Checkouts, 1)
	expires := r.Checkouts[0].ExpiresAt
	require.False(t, expires.IsZero())
	require.Equal(t, x.clock.t.Add(DirectCheckoutLife), expires) // the full life fits under Until (#3)
	require.True(t, r.Discount.ClaimExpiresAt.After(expires))
	// #3: at open, Until leaves more than Paymentus's minimum discount
	// window, with margin: the full hold less ReleaseSkew.
	until := r.Discount.ClaimExpiresAt // the Until Paymentus stored
	require.Equal(t, SingleShowDiscountHold-ReleaseSkew, until.Sub(x.clock.t).Truncate(time.Second))
	require.GreaterOrEqual(t, until.Sub(x.clock.t), directcharge.MinCheckoutLife+discountWindowMargin)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	again, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, out.URL, again.URL)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
}

// Pinned against Paymentus #235: when the provider definitively rejects the
// discounted charge's one generation, no session exists; Paymentus answers
// exhausted with a zero CheckoutExpiresAt and the claim is released at once.
func TestAgainstPaymentusARejectedDiscountedOpenReleasesItsClaim(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	fake, store := realDirectCharges(t, x)
	code := x.code(t, "uAnn")
	_, req := x.quote(t, code)
	fake.SaveNextRejection()
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	r, err := store.Get(x.ctx, directcharge.ChargeID(dcport.Test, SingleShowChargeConsumer, "show:"+string(x.show.SpaceID)+":"+x.show.ShowID+":pay"))
	require.NoError(t, err)
	require.Equal(t, directcharge.StateExhausted, r.State)
	require.Equal(t, directcharge.GenRejected, r.Checkouts[0].State)
	require.Equal(t, dbo4invitus.DiscountClaimReleased, x.state(t, organiser.UserID, code).User.DiscountClaim.Status)
}
