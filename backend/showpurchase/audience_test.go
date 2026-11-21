package showpurchase

import (
	"bytes"
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type authorityProbe struct {
	originalRef                  RenewalReference
	bindErr                      error
	evidence                     VerifiedAudience
	lookupErr, readErr, admitErr error
	existing                     AudienceOrder
	mutate                       func(*AudienceOrder)
	posted                       []Order
	resolves                     int
}

func (a *authorityProbe) ResolvePurchaseAudience(context.Context, Scope, ChannelLocator) (VerifiedAudience, error) {
	a.resolves++
	return a.evidence, a.lookupErr
}
func (a *authorityProbe) OriginalAudienceOrder(context.Context, Scope, string) (Order, bool, error) {
	return a.existing.Order, a.existing.ID != "", a.readErr
}
func (a *authorityProbe) AdmitAudienceOrder(_ context.Context, _ Scope, _ string, o AudienceOrder) (Order, error) {
	o.ID = "order"
	if a.mutate != nil {
		a.mutate(&o)
	}
	a.existing = o
	return o.Order, a.admitErr
}
func (a *authorityProbe) Checkout(_ context.Context, o Order) (string, error) {
	a.posted = append(a.posted, o)
	return "hosted", nil
}
func (a *authorityProbe) BindRenewalReference(_ context.Context, _ Order, proposed RenewalReference) (RenewalReference, error) {
	if a.originalRef == (RenewalReference{}) {
		a.originalRef = proposed
	}
	return a.originalRef, a.bindErr
}
func (a *authorityProbe) CheckoutReviewedSubscription(ctx context.Context, o Order, _ RenewalReference) (string, error) {
	return a.Checkout(ctx, o)
}
func audienceEnv(t *testing.T) (*AudienceCheckout, *authorityProbe, Scope, ChannelLocator) {
	t.Helper()
	a := &authorityProbe{evidence: VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: "@creator", Subscribers: 999, MeasuredAt: time.Now().UTC(), Source: "read"}}
	keys, err := NewQuoteKeys("local", map[string][]byte{"local": []byte(strings.Repeat("k", 32))})
	require.NoError(t, err)
	service, err := NewAudienceCheckout(a, a, a, time.Now, 10*time.Minute, keys)
	require.NoError(t, err)
	return service, a, Scope{"space", "payer"}, ChannelLocator{"youtube", "@creator"}
}
func TestPurchaseTimeAudienceGrowsAfterPayment(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	ctx := t.Context()
	q, err := c.Quote(ctx, scope, loc, "pack5", "A")
	require.NoError(t, err)
	require.Equal(t, 7500, q.AmountMinor)
	a.evidence.Subscribers = 998
	same, err := c.Quote(ctx, scope, loc, "pack5", "A")
	require.NoError(t, err)
	require.Equal(t, q.Revision, same.Revision)
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "A", consented)
	require.NoError(t, err)
	a.evidence.Subscribers = 1010
	oldReads := a.resolves
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "A", consented)
	require.NoError(t, err)
	require.Equal(t, oldReads, a.resolves)
	require.Equal(t, a.posted[0], a.posted[1])
	require.Equal(t, 1900, a.existing.Offer.SingleCents)
	newQuote, err := c.Quote(ctx, scope, loc, "pack5", "A")
	require.NoError(t, err)
	require.Equal(t, 12500, newQuote.AmountMinor)
	require.NotEqual(t, q.Revision, newQuote.Revision)
	a.existing = AudienceOrder{ConsentVersion: WithdrawalConsentVersion}
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "B", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Len(t, a.posted, 2)
}
func TestPurchaseTimeAudienceCannotSubstituteScopeOrChannel(t *testing.T) {
	for _, mode := range []string{"channel", "issuer", "payer", "space", "plan", "manual hidden", "unavailable", "original read", "admission fault", "changed result"} {
		t.Run(mode, func(t *testing.T) {
			c, a, scope, loc := audienceEnv(t)
			q, err := c.Quote(t.Context(), scope, loc, "pack10", "R")
			require.NoError(t, err)
			require.Equal(t, 11000, q.AmountMinor)
			want := ErrPurchaseQuoteChanged
			plan := "pack10"
			switch mode {
			case "channel":
				a.evidence.ChannelID = "UCbbbbbbbbbbbbbbbbbbbbbb"
			case "issuer":
				loc.Handle = "@another"
			case "payer":
				scope.PayerUserID = "different"
			case "space":
				scope.SpaceID = "different"
			case "plan":
				plan = "monthly"
			case "manual hidden":
				a.evidence.Source = "confirmed"
				want = ErrAudienceUnverified
			case "unavailable":
				want = errors.New("offline")
				a.lookupErr = want
			case "original read":
				want = errors.New("store")
				a.readErr = want
			case "admission fault":
				want = errors.New("store")
				a.admitErr = want
			case "changed result":
				a.mutate = func(o *AudienceOrder) { o.Offer.Tier = "2" }
			}
			_, err = c.Confirm(t.Context(), scope, loc, plan, q.Revision, "R", consented)
			require.ErrorIs(t, err, want)
			require.Empty(t, a.posted)
		})
	}
}
func TestAudienceAuthorityRejectsInvalidEvidence(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	_, err := NewAudienceCheckout(nil, a, a, time.Now, 10*time.Minute, c.keys)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Quote(t.Context(), Scope{}, loc, "weekly", "R")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Quote(t.Context(), scope, loc, "bad", "R")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Confirm(t.Context(), scope, loc, "weekly", "bad", "R", consented)
	require.ErrorIs(t, err, ErrInvalid)
	original := a.evidence
	for _, mutate := range []func(*VerifiedAudience){func(v *VerifiedAudience) { v.ChannelID = "" }, func(v *VerifiedAudience) { v.ChannelID = "@display-handle" }, func(v *VerifiedAudience) { v.MeasuredAt = time.Now().Add(time.Hour) }, func(v *VerifiedAudience) { v.Subscribers = -1 }, func(v *VerifiedAudience) { v.Platform = "other" }, func(v *VerifiedAudience) { v.Source = "guessed" }, func(v *VerifiedAudience) { v.OperatorID = "unexpected" }} {
		a.evidence = original
		mutate(&a.evidence)
		_, err = c.Quote(t.Context(), scope, loc, "weekly", "R")
		require.ErrorIs(t, err, ErrAudienceUnverified)
	}
	a.evidence = original
	a.evidence.Platform = "other"
	a.evidence.Source = "confirmed"
	a.evidence.OperatorID = "verified_operator"
	loc.Platform = "other"
	q, err := c.Quote(t.Context(), scope, loc, "monthly", "R")
	require.NoError(t, err)
	require.Equal(t, 9600, q.AmountMinor)
}

type audienceTrip func(*http.Request) (*http.Response, error)

func (f audienceTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestYouTubePurchaseAudience(t *testing.T) {
	const id = "UCaaaaaaaaaaaaaaaaaaaaaa"
	valid := `{"items":[{"id":"` + id + `","snippet":{"customUrl":"@creator"},"statistics":{"subscriberCount":"1000","hiddenSubscriberCount":false}}]}`
	type scenario struct {
		name, locator, body string
		httpCode            int
		want                error
	}
	for _, tc := range []scenario{
		{"handle", "@creator", valid, 200, nil}, {"id", id, valid, 200, nil}, {"label fallback", id, strings.Replace(valid, "@creator", "", 1), 200, nil},
		{"hidden", id, strings.Replace(valid, "false", "true", 1), 200, ErrAudienceUnverified}, {"absent", id, `{"items":[]}`, 200, ErrAudienceUnverified}, {"no count", id, strings.Replace(valid, "1000", "", 1), 200, ErrAudienceUnverified}, {"malformed", id, `{}`, 200, ErrAudienceUnavailable}, {"bad count", id, strings.Replace(valid, "1000", "negative", 1), 200, ErrAudienceUnavailable}, {"wrong id", "UCbbbbbbbbbbbbbbbbbbbbbb", valid, 200, ErrAudienceUnavailable}, {"bad id", id, strings.Replace(valid, id, "wrong", 1), 200, ErrAudienceUnavailable}, {"quota", id, "", 403, ErrAudienceUnavailable}, {"timeout", id, "", 0, ErrAudienceUnavailable}, {"oversize", id, strings.Repeat("x", 65537), 200, ErrAudienceUnavailable}, {"invalid locator", "@bad/path", valid, 200, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			y := YouTubePurchaseAudience{Now: time.Now, Transport: audienceTrip(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, "https://www.googleapis.com/youtube/v3/channels", r.URL.Scheme+"://"+r.URL.Host+r.URL.Path)
				if strings.HasPrefix(tc.locator, "@") {
					require.Equal(t, tc.locator, r.URL.Query().Get("forHandle"))
				} else {
					require.Equal(t, tc.locator, r.URL.Query().Get("id"))
				}
				if tc.httpCode == 0 {
					return nil, errors.New("timeout")
				}
				return &http.Response{StatusCode: tc.httpCode, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			a, err := y.ResolvePurchaseAudience(t.Context(), Scope{}, ChannelLocator{"youtube", tc.locator})
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				return
			}
			require.NoError(t, err)
			require.Equal(t, id, a.ChannelID)
			require.Equal(t, int64(1000), a.Subscribers)
		})
	}
	y := YouTubePurchaseAudience{}
	_, err := y.ResolvePurchaseAudience(t.Context(), Scope{}, ChannelLocator{})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = y.ResolvePurchaseAudience(t.Context(), Scope{}, ChannelLocator{"other", "@a"})
	require.ErrorIs(t, err, ErrAudienceUnverified)
	_, err = y.ResolvePurchaseAudience(t.Context(), Scope{}, ChannelLocator{"youtube", "@a"})
	require.ErrorIs(t, err, ErrAudienceUnavailable)
}

func TestManualPurchaseAudienceExpiresOnlyForNewAdmissions(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	measured := a.evidence.MeasuredAt
	now := measured.Add(time.Minute)
	c.now = func() time.Time { return now }
	c.maxEvidenceAge = 10 * time.Minute
	a.evidence.Source = "confirmed"
	a.evidence.OperatorID = "verified_operator"
	q, err := c.Quote(t.Context(), scope, loc, "pack5", "admitted")
	require.NoError(t, err)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "admitted", consented)
	require.NoError(t, err)
	now = measured.Add(10 * time.Minute)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "admitted", consented)
	require.NoError(t, err)
	_, err = c.Quote(t.Context(), scope, loc, "pack5", "admitted")
	require.ErrorIs(t, err, ErrAudienceUnverified)
	a.existing = AudienceOrder{ConsentVersion: WithdrawalConsentVersion}
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "admitted", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Len(t, a.posted, 2)
}

type portableOrders struct {
	mu                 sync.Mutex
	original           Order
	admissions, opened int
}

func (p *portableOrders) OriginalAudienceOrder(context.Context, Scope, string) (Order, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.original, p.original.ID != "", nil
}
func (p *portableOrders) AdmitAudienceOrder(_ context.Context, _ Scope, _ string, want AudienceOrder) (Order, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.original.ID == "" {
		p.admissions++
		p.original = want.Order
		p.original.ID = "paid-owner-order"
	}
	return p.original, nil
}
func (p *portableOrders) Checkout(_ context.Context, o Order) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o != p.original {
		return "", ErrConflict
	}
	p.opened++
	return "hosted-session-for-" + o.ID, nil
}

type portableReader struct{ now time.Time }

func (r portableReader) ResolvePurchaseAudience(_ context.Context, _ Scope, locator ChannelLocator) (VerifiedAudience, error) {
	channel := "UCaaaaaaaaaaaaaaaaaaaaaa"
	if locator.Handle == "@two" {
		channel = "UCbbbbbbbbbbbbbbbbbbbbbb"
	}
	return VerifiedAudience{Platform: "youtube", Handle: locator.Handle, ChannelID: channel, Subscribers: 190, MeasuredAt: r.now, Source: "read"}, nil
}
func TestPortablePackTwoEqualPricedQuotesRecoverTheSameOriginalFinancialOrder(t *testing.T) {
	now := time.Now().UTC()
	scope := Scope{"space", "payer"}
	const key = "one-admission"
	one, two := ChannelLocator{"youtube", "@one"}, ChannelLocator{"youtube", "@two"}
	secret := bytes.Repeat([]byte{'x'}, 32)
	keys, err := NewQuoteKeys("old", map[string][]byte{"old": secret})
	require.NoError(t, err)
	orders := new(portableOrders)
	c, err := NewAudienceCheckout(portableReader{now}, orders, orders, func() time.Time { return now }, time.Minute, keys)
	require.NoError(t, err)
	q1, err := c.Quote(t.Context(), scope, one, "pack5", key)
	require.NoError(t, err)
	q2, err := c.Quote(t.Context(), scope, two, "pack5", key)
	require.NoError(t, err)
	require.NotEqual(t, q1.Revision, q2.Revision)
	results := make(chan error, 2)
	for _, v := range []struct {
		loc ChannelLocator
		q   AudienceQuote
	}{{one, q1}, {two, q2}} {
		go func() {
			_, e := c.Confirm(t.Context(), scope, v.loc, "pack5", v.q.Revision, key, consented)
			results <- e
		}()
	}
	require.NoError(t, <-results)
	require.NoError(t, <-results)
	require.Equal(t, 1, orders.admissions)
	// Restart after expiry, rotate the active signer and keep the old verification key.
	now = now.Add(time.Hour)
	rotated, err := NewQuoteKeys("new", map[string][]byte{"old": secret, "new": bytes.Repeat([]byte{'y'}, 32)})
	require.NoError(t, err)
	restarted, err := NewAudienceCheckout(portableReader{}, orders, orders, func() time.Time { return now }, time.Minute, rotated)
	require.NoError(t, err)
	url, err := restarted.Confirm(t.Context(), scope, one, "pack5", q1.Revision, key, consented)
	require.NoError(t, err)
	require.Equal(t, "hosted-session-for-paid-owner-order", url)
	require.Equal(t, 1, orders.admissions)
	_, err = restarted.Confirm(t.Context(), scope, one, "pack5", q2.Revision, key, consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	orders.original.Offer.PaidCents++
	_, err = restarted.Confirm(t.Context(), scope, one, "pack5", q1.Revision, key, consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Equal(t, 3, orders.opened)
}
func TestQuoteTokenRejectsForgeryAndUnknownKey(t *testing.T) {
	for _, m := range []map[string][]byte{{}, {"current": []byte("short")}, {"bad.key": bytes.Repeat([]byte{'x'}, 32)}} {
		_, err := NewQuoteKeys("current", m)
		require.ErrorIs(t, err, ErrInvalid)
	}
	c, _, scope, loc := audienceEnv(t)
	_, err := c.Quote(t.Context(), scope, loc, "pack5", "")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", "", "", consented)
	require.ErrorIs(t, err, ErrInvalid)
	q, err := c.Quote(t.Context(), scope, loc, "pack5", "nonce")
	require.NoError(t, err)
	parts := strings.Split(q.Revision, ".")
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", "other."+parts[1]+"."+parts[2], "nonce", consented)
	require.ErrorIs(t, err, ErrQuoteKeyUnavailable)
	for _, tok := range []string{parts[0] + "." + parts[1] + ".bad", parts[0] + "." + parts[1] + "x." + parts[2]} {
		_, err = c.Confirm(t.Context(), scope, loc, "pack5", tok, "nonce", consented)
		require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	}
	for _, payload := range []string{"%%%%", "bnVsbHh4"} {
		payload = "local." + payload
		tok := payload + "." + tokenEncoding.EncodeToString(quoteMAC(c.keys.secrets["local"], payload))
		_, err = c.keys.verify(tok)
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, err = c.keys.verify(strings.Repeat("x", 2049))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "another", consented)
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
}

type packOnlyTest struct{ *authorityProbe }

func (p packOnlyTest) CheckCheckoutPlan(plan string) error {
	if plan == "pack5" {
		return nil
	}
	return ErrCheckoutPlanUnavailable
}
func TestOnlySupportedPlansCanReachTheAudienceReader(t *testing.T) {
	c, a, scope, locator := audienceEnv(t)
	c.orders = packOnlyTest{a}
	_, err := c.Quote(t.Context(), scope, locator, "weekly", "one")
	require.ErrorIs(t, err, ErrCheckoutPlanUnavailable)
	require.Zero(t, a.resolves)
	_, err = c.Quote(t.Context(), scope, locator, "pack5", strings.Repeat("a", 128))
	require.NoError(t, err)
	require.False(t, ValidCheckoutRequestID("__reserved__"))
}

func TestMissingManualAudienceBlocksNewCheckoutAndPreviouslyAcceptedRenewal(t *testing.T) {
	for _, platform := range []string{"youtube", "other-platform"} {
		t.Run(platform, func(t *testing.T) {
			c, authority, scope, locator := audienceEnv(t)
			ctx := t.Context()
			at := authority.evidence.MeasuredAt
			locator.Platform = platform
			authority.evidence.Platform = platform
			authority.evidence.Source = "confirmed"
			authority.evidence.OperatorID = "test_operator"
			authority.evidence.Subscribers = 1000
			offer, err := SelectOffer("weekly", "0")
			require.NoError(t, err)
			paid := &reviewReceipt{paid: Purchase{Settlement: Settlement{ID: "period", OrderID: "original", Scope: scope, Offer: offer, Start: at.Add(-time.Hour), End: at.Add(5 * time.Minute)}, Renewing: true, RenewalReference: &RenewalReference{Platform: platform, ChannelID: authority.evidence.ChannelID}}}
			renewals, err := NewRenewals(paid, authority, func() time.Time { return at }, 10*time.Minute)
			require.NoError(t, err)
			decision, err := renewals.Review(ctx, scope, paid.paid.ID)
			require.NoError(t, err)
			_, err = renewals.Accept(ctx, scope, paid.paid.ID, decision.Revision)
			require.NoError(t, err)
			require.Equal(t, RenewalAccepted, paid.paid.NextRenewal.Decision)
			quote, err := c.Quote(ctx, scope, locator, "pack5", "attempt")
			require.NoError(t, err)
			// A prior reviewed price cannot provide the next reading. Use the actual
			// product reader with a hidden count and no manual channel evidence.
			reads := 0
			reader := YouTubePurchaseAudience{Now: func() time.Time { return at }, Transport: audienceTrip(func(r *http.Request) (*http.Response, error) {
				reads++
				require.Equal(t, "youtube", platform)
				body := `{"items":[{"id":"UCaaaaaaaaaaaaaaaaaaaaaa","statistics":{"hiddenSubscriberCount":true,"subscriberCount":"0"}}]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			c.resolver, renewals.resolver = reader, reader
			_, err = c.Quote(ctx, scope, locator, "pack5", "attempt")
			require.ErrorIs(t, err, ErrAudienceUnverified)
			_, err = c.Confirm(ctx, scope, locator, "pack5", quote.Revision, "attempt", consented)
			require.ErrorIs(t, err, ErrAudienceUnverified)
			require.Empty(t, authority.existing.ID)
			require.Empty(t, authority.posted)
			_, err = renewals.Review(ctx, scope, paid.paid.ID)
			require.ErrorIs(t, err, ErrAudienceUnverified)
			permit, err := renewals.Authorize(ctx, scope, paid.paid.ID)
			require.ErrorIs(t, err, ErrAudienceUnverified)
			require.False(t, permit.FirstSend)
			require.Equal(t, RenewalAccepted, paid.paid.NextRenewal.Decision)
			if platform == "youtube" {
				require.Equal(t, 4, reads)
			} else {
				require.Zero(t, reads)
			}
		})
	}
}
