package showpurchase

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type authorityProbe struct {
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
func (a *authorityProbe) OriginalAudienceOrder(context.Context, Scope, string) (AudienceOrder, bool, error) {
	return a.existing, a.existing.ID != "", a.readErr
}
func (a *authorityProbe) AdmitAudienceOrder(_ context.Context, _ Scope, _ string, o AudienceOrder) (AudienceOrder, error) {
	o.ID = "order"
	if a.mutate != nil {
		a.mutate(&o)
	}
	a.existing = o
	return o, a.admitErr
}
func (a *authorityProbe) Checkout(_ context.Context, o Order) (string, error) {
	a.posted = append(a.posted, o)
	return "hosted", nil
}
func audienceEnv(t *testing.T) (*AudienceCheckout, *authorityProbe, Scope, ChannelLocator) {
	t.Helper()
	a := &authorityProbe{evidence: VerifiedAudience{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: "@creator", Subscribers: 999, MeasuredAt: time.Now().UTC(), Source: "read"}}
	service, err := NewAudienceCheckout(a, a, a, time.Now, 10*time.Minute)
	require.NoError(t, err)
	return service, a, Scope{"space", "payer"}, ChannelLocator{"youtube", "@creator"}
}
func TestPurchaseTimeAudienceGrowsAfterPayment(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	ctx := t.Context()
	q, err := c.Quote(ctx, scope, loc, "pack5")
	require.NoError(t, err)
	require.Equal(t, 7500, q.AmountMinor)
	a.evidence.Subscribers = 998
	same, err := c.Quote(ctx, scope, loc, "pack5")
	require.NoError(t, err)
	require.Equal(t, q.Revision, same.Revision)
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "A")
	require.NoError(t, err)
	a.evidence.Subscribers = 1010
	oldReads := a.resolves
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "A")
	require.NoError(t, err)
	require.Equal(t, oldReads, a.resolves)
	require.Equal(t, a.posted[0], a.posted[1])
	require.Equal(t, 1900, a.existing.Offer.SingleCents)
	newQuote, err := c.Quote(ctx, scope, loc, "pack5")
	require.NoError(t, err)
	require.Equal(t, 12500, newQuote.AmountMinor)
	require.NotEqual(t, q.Revision, newQuote.Revision)
	a.existing = AudienceOrder{}
	_, err = c.Confirm(ctx, scope, loc, "pack5", q.Revision, "B")
	require.ErrorIs(t, err, ErrPurchaseQuoteChanged)
	require.Len(t, a.posted, 2)
}
func TestPurchaseTimeAudienceCannotSubstituteScopeOrChannel(t *testing.T) {
	for _, mode := range []string{"channel", "issuer", "payer", "space", "plan", "manual hidden", "unavailable", "original read", "admission fault", "changed result"} {
		t.Run(mode, func(t *testing.T) {
			c, a, scope, loc := audienceEnv(t)
			q, err := c.Quote(t.Context(), scope, loc, "pack10")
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
			_, err = c.Confirm(t.Context(), scope, loc, plan, q.Revision, "R")
			require.ErrorIs(t, err, want)
			require.Empty(t, a.posted)
		})
	}
}
func TestAudienceAuthorityRejectsInvalidEvidence(t *testing.T) {
	c, a, scope, loc := audienceEnv(t)
	_, err := NewAudienceCheckout(nil, a, a, time.Now, 10*time.Minute)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Quote(t.Context(), Scope{}, loc, "weekly")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Quote(t.Context(), scope, loc, "bad")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = c.Confirm(t.Context(), scope, loc, "weekly", "bad", "R")
	require.ErrorIs(t, err, ErrInvalid)
	original := a.evidence
	for _, mutate := range []func(*VerifiedAudience){func(v *VerifiedAudience) { v.ChannelID = "" }, func(v *VerifiedAudience) { v.ChannelID = "@display-handle" }, func(v *VerifiedAudience) { v.MeasuredAt = time.Now().Add(time.Hour) }, func(v *VerifiedAudience) { v.Subscribers = -1 }, func(v *VerifiedAudience) { v.Platform = "other" }, func(v *VerifiedAudience) { v.Source = "guessed" }, func(v *VerifiedAudience) { v.OperatorID = "unexpected" }} {
		a.evidence = original
		mutate(&a.evidence)
		_, err = c.Quote(t.Context(), scope, loc, "weekly")
		require.ErrorIs(t, err, ErrAudienceUnverified)
	}
	a.evidence = original
	a.evidence.Platform = "other"
	a.evidence.Source = "confirmed"
	a.evidence.OperatorID = "verified_operator"
	loc.Platform = "other"
	q, err := c.Quote(t.Context(), scope, loc, "monthly")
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
	q, err := c.Quote(t.Context(), scope, loc, "pack5")
	require.NoError(t, err)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "admitted")
	require.NoError(t, err)
	now = measured.Add(10 * time.Minute)
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "admitted")
	require.NoError(t, err)
	_, err = c.Quote(t.Context(), scope, loc, "pack5")
	require.ErrorIs(t, err, ErrAudienceUnverified)
	a.existing = AudienceOrder{}
	_, err = c.Confirm(t.Context(), scope, loc, "pack5", q.Revision, "new")
	require.ErrorIs(t, err, ErrAudienceUnverified)
	require.Len(t, a.posted, 2)
}
