package showpurchase

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type testBoundedRail struct {
	consent  string // CheckoutConsent seen by the last admission
	order    Order
	found    bool
	token    string
	fail     error
	sends    int
	mismatch bool
}

func (r *testBoundedRail) ReadBoundedOrder(context.Context, Scope, string) (Order, bool, error) {
	return r.order, r.found, r.fail
}
func (r *testBoundedRail) AdmitBoundedOrder(ctx context.Context, o Order, token string) (Order, error) {
	r.consent = CheckoutConsent(ctx)
	if r.fail != nil {
		return Order{}, r.fail
	}
	if r.mismatch {
		return Order{}, nil
	}
	if !r.found {
		r.order, r.token, r.found = o, token, true
	}
	return r.order, nil
}
func (r *testBoundedRail) ReadBoundedReference(context.Context, Order) (string, error) {
	return r.token, r.fail
}
func (r *testBoundedRail) OpenBoundedSetup(_ context.Context, id string) (string, error) {
	r.sends++
	return id, r.fail
}

func TestBoundedOriginalOrderAdmission(t *testing.T) {
	sc := Scope{SpaceID: "original", PayerUserID: "payer"}
	offer, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	at := time.Now().UTC()
	now := func() time.Time { return at }
	ch := RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
	want := AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Order: Order{Scope: sc, Offer: offer}, Audience: VerifiedAudience{Platform: ch.Platform, ChannelID: ch.ChannelID}, AdmitBefore: at.Add(time.Minute)}
	rail := &testBoundedRail{}
	keys, err := NewQuoteKeys("first", map[string][]byte{"first": bytes.Repeat([]byte{8}, 32)})
	require.NoError(t, err)
	ctx := t.Context()
	const acct = "acct_demo"
	_, err = NewBoundedOrders(nil, keys, "test", acct, now)
	require.ErrorIs(t, err, ErrInvalid)
	b, err := NewBoundedOrders(rail, keys, "test", acct, now)
	require.NoError(t, err)
	require.NoError(t, b.CheckCheckoutPlan("monthly"))
	require.ErrorIs(t, b.CheckCheckoutPlan("pack5"), ErrCheckoutPlanUnavailable)
	_, err = b.Checkout(ctx, Order{})
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	_, _, err = b.OriginalAudienceOrder(ctx, Scope{}, "req")
	require.ErrorIs(t, err, ErrInvalid)
	_, found, err := b.OriginalAudienceOrder(ctx, sc, "req")
	require.NoError(t, err)
	require.False(t, found)
	_, err = b.AdmitAudienceOrder(ctx, Scope{}, "req", want)
	require.ErrorIs(t, err, ErrInvalid)
	expired := want
	expired.AdmitBefore = at
	_, err = b.AdmitAudienceOrder(ctx, sc, "req", expired)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	incomplete := want
	incomplete.Audience = VerifiedAudience{}
	_, err = b.AdmitAudienceOrder(ctx, sc, "req", incomplete)
	require.Error(t, err)
	rail.fail = errors.New("funding offline")
	_, _, err = b.OriginalAudienceOrder(ctx, sc, "req")
	require.ErrorIs(t, err, rail.fail)
	_, err = b.AdmitAudienceOrder(ctx, sc, "req", want)
	require.ErrorIs(t, err, rail.fail)
	_, err = b.CheckoutReviewedSubscription(ctx, Order{}, ch)
	require.ErrorIs(t, err, rail.fail)
	rail.fail = nil
	rail.mismatch = true
	_, err = b.AdmitAudienceOrder(ctx, sc, "req", want)
	require.ErrorIs(t, err, ErrConflict)
	rail.mismatch = false
	o, err := b.AdmitAudienceOrder(ctx, sc, "req", want)
	require.NoError(t, err)
	replayed, found, err := b.OriginalAudienceOrder(ctx, sc, "req")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, o, replayed)
	_, _, err = b.OriginalAudienceOrder(ctx, Scope{"other", "payer"}, "req")
	require.ErrorIs(t, err, ErrConflict)
	rail.found = false
	_, _, err = b.OriginalAudienceOrder(ctx, sc, "req")
	require.ErrorIs(t, err, ErrConflict)
	rail.found = true
	got, err := b.BindRenewalReference(ctx, o, ch)
	require.NoError(t, err)
	require.Equal(t, ch, got)
	other := RenewalReference{Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}
	_, err = b.CheckoutReviewedSubscription(ctx, o, other)
	require.ErrorIs(t, err, ErrConflict)
	require.Zero(t, rail.sends)
	url, err := b.CheckoutReviewedSubscription(ctx, o, ch)
	require.NoError(t, err)
	require.Equal(t, o.ID, url)
	require.Equal(t, 1, rail.sends)
	rail.token, err = keys.SealRenewalReference("test", acct, o, ProviderRenewalReference{Channel: ch, PreviousInvoice: "in_other"})
	require.NoError(t, err)
	_, err = b.BindRenewalReference(ctx, o, ch)
	require.ErrorIs(t, err, ErrConflict)
	rail.token = "malformed"
	_, err = b.BindRenewalReference(ctx, o, ch)
	require.Error(t, err)
}

type testCombinedRail struct{ testBoundedRail }

func (r *testCombinedRail) AdmitPackOrder(ctx context.Context, o Order) (Order, error) {
	return r.AdmitBoundedOrder(ctx, o, "")
}
func (r *testCombinedRail) OpenPackCheckout(ctx context.Context, id string) (string, error) {
	return r.OpenBoundedSetup(ctx, id)
}

func TestPackCheckoutSharesOriginalRequestWithSubscription(t *testing.T) {
	r := &testCombinedRail{}
	keys, err := NewQuoteKeys("k", map[string][]byte{"k": bytes.Repeat([]byte{1}, 32)})
	require.NoError(t, err)
	b, err := NewBoundedOrders(r, keys, "test", "acct_one", time.Now)
	require.NoError(t, err)
	require.NoError(t, b.CheckCheckoutPlan("pack10"))
	require.ErrorIs(t, b.CheckCheckoutPlan("single"), ErrCheckoutPlanUnavailable)
	scope := Scope{"space", "payer"}
	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	want := AudienceOrder{ConsentVersion: WithdrawalConsentVersion, Order: Order{Scope: scope, Offer: offer}, AdmitBefore: time.Now().Add(time.Minute)}
	for _, version := range []string{"", "qnastage-withdrawal-older"} {
		unconsented := want
		unconsented.ConsentVersion = version
		_, err = b.AdmitAudienceOrder(t.Context(), scope, "req", unconsented)
		require.ErrorIs(t, err, ErrInvalid)
	}
	require.False(t, r.found)
	r.fail = errors.New("offline")
	_, err = b.AdmitAudienceOrder(t.Context(), scope, "req", want)
	require.ErrorIs(t, err, r.fail)
	r.fail = nil
	r.mismatch = true
	_, err = b.AdmitAudienceOrder(t.Context(), scope, "req", want)
	require.ErrorIs(t, err, ErrConflict)
	r.mismatch = false
	o, err := b.AdmitAudienceOrder(t.Context(), scope, "req", want)
	require.NoError(t, err)
	require.Equal(t, WithdrawalConsentVersion, r.consent)
	got, found, err := b.OriginalAudienceOrder(t.Context(), scope, "req")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, o, got)
	url, err := b.Checkout(t.Context(), o)
	require.NoError(t, err)
	require.Equal(t, o.ID, url)
	weekly, _ := SelectOffer("weekly", "0")
	want.Offer = weekly
	want.Audience = VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
	_, err = b.AdmitAudienceOrder(t.Context(), scope, "req", want)
	require.ErrorIs(t, err, ErrConflict)
	require.Equal(t, o, r.order)
}
