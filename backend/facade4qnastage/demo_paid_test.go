package facade4qnastage

import (
	"testing"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

// newPaidDemoCheckout is a dated demo plan with no channel and the direct
// checkout port, for an account whose free demo is used.
func newPaidDemoCheckout(t *testing.T, freeUsed bool) (*paidShowFixture, *directPrepareStub) {
	t.Helper()
	v := newPaidPlan(t)
	port := &directPrepareStub{db: v.db, result: p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: "awaiting_payment", URL: "https://checkout.stripe.com/c/pay/cs_test_original"}}
	demoTerms := unitSingleTerms()
	demoTerms.Version, demoTerms.RefundTerms = "test-demo-terms-l40", "test-demo-refund-unopened"
	demoTerms.RefundText = "LOCAL TEST ONLY. A demo is delivered once its room is opened; refunded in full only if never opened."
	v.f.singleShowCheckout = &SingleShowCheckoutConfig{Preparation: port, TaxCode: "txcd_10000000", Terms: unitSingleTerms(), DemoTerms: &demoTerms}
	v.f.singleShowAudience = singleTierEvidence{tier: "3"}
	v.f.staffGrants = &holdersFixture{staffFixture: &staffFixture{exists: true}, holders: map[string][]string{}}
	s := v.readShow()
	s.Code, s.Channel = "rc8zf4", nil
	s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	if freeUsed {
		seedClaim(t, v.db, organiser.UserID, v.clock.now().Add(-24*time.Hour), false)
	}
	return v, port
}

// AC paid-demo-when-no-free: the EUR 5 demo is offered only when no free one
// is; checkout charges exactly 500 cents EUR with the demo's description and
// a tier-0 return path; its claim at Go live is marked paid.
func TestAC_PaidDemoWhenNoFree(t *testing.T) {
	v, _ := newPaidDemoCheckout(t, false)
	_, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, ErrInvalidState) // a free demo is available
	_, err = v.f.QuoteSingleShow(t.Context(), organiser, testReq, "", singleTierEvidence{tier: "3"})
	require.ErrorIs(t, err, ErrInvalidState)

	v, port := newPaidDemoCheckout(t, true)
	offer, err := v.f.QuoteSingleShow(t.Context(), organiser, testReq, "", singleTierEvidence{tier: "3"})
	require.NoError(t, err)
	require.True(t, offer.Demo)
	require.Equal(t, showpurchase.DemoShowCents, offer.PriceCents)
	require.Empty(t, offer.Tier)
	_, err = v.f.QuoteSingleShow(t.Context(), organiser, testReq, "3", singleTierEvidence{tier: "3"}) // the tier is ignored
	require.NoError(t, err)
	quote, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.NoError(t, err)
	require.True(t, quote.Demo)
	require.Equal(t, 500, quote.PriceCents)
	req := OpenSingleShowCheckoutRequest{ShowRequest: testReq, Channel: quote.Channel, PriceCents: quote.PriceCents, Currency: quote.Currency, QuoteRevision: quote.QuoteRevision,
		Terms: SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms}}
	_, err = v.f.OpenSingleShowCheckout(t.Context(), organiser, req) // Demo must match the show
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	req.Demo = true
	out, err := v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.NoError(t, err)
	require.Contains(t, out.ReturnPath, "singleTier=0")
	require.Equal(t, int64(500), port.prepared.Original.Amount)
	require.Equal(t, "EUR", port.prepared.Original.Currency)
	require.Equal(t, DemoShowChargeDescription, port.prepared.Original.Description)
	require.Equal(t, SingleShowChargeConsumer, port.prepared.Original.Consumer)
	require.Equal(t, "show:"+string(testShow.SpaceID)+":"+testShow.ShowID+":pay", port.prepared.Original.ProductKey)
	s := v.readShow()
	require.Equal(t, int64(500), s.Level.PriceMinor)
	require.True(t, s.IsDemo())
	require.False(t, freeDemo(s))
	// a repeat with a charge open is not re-refused
	_, err = v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.NoError(t, err)
	require.Equal(t, 500, func() int { c, _ := showpurchase.SingleShowSelectionCents("", true); return c }())
	c, err := showpurchase.SingleShowSelectionCents("1", false)
	require.NoError(t, err)
	require.Equal(t, 2400, c)
	require.NoError(t, v.f.checkPaidDemo(t.Context(), v.db, organiser))
	require.Error(t, v.f.checkPaidDemo(t.Context(), faultySession{}, organiser))
}
