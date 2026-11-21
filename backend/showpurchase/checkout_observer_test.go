package showpurchase

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestObservePriorCheckout(t *testing.T) {
	c, a, scope, ch := audienceEnv(t)
	ctx := t.Context()
	for _, plan := range []string{"weekly", "pack5"} {
		t.Run(plan, func(t *testing.T) {
			q, err := c.Quote(ctx, scope, ch, plan, "attempt")
			require.NoError(t, err)
			claims, err := c.keys.verify(q.Revision)
			require.NoError(t, err)
			claims.Expires = 1 // Original evidence remains readable after quote expiry.
			token := c.keys.sign(claims)
			result := "completed"
			var readErr error
			reads := 0
			read := func(_ context.Context, o Order, ref *RenewalReference) (string, error) {
				require.Equal(t, claims.Reference, ref)
				require.Equal(t, scope, o.Scope)
				reads++
				return result, readErr
			}
			_, err = NewCheckoutObserver(new(QuoteKeys), a, read)
			require.ErrorIs(t, err, ErrInvalid)
			observer, err := NewCheckoutObserver(c.keys, a, read)
			require.NoError(t, err)
			observe := func() (string, error) { return observer.Observe(ctx, scope, ch, plan, token, "attempt") }
			a.existing = AudienceOrder{ConsentVersion: WithdrawalConsentVersion}
			state, err := observe()
			require.NoError(t, err)
			require.Equal(t, "pending", state)
			require.Zero(t, reads)
			for _, bad := range []Scope{{}, {"foreign", scope.PayerUserID}, {scope.SpaceID, "other"}} {
				_, err = observer.Observe(ctx, bad, ch, plan, token, "attempt")
				require.Error(t, err)
			}
			_, err = observer.Observe(ctx, scope, ch, plan, "bad", "attempt")
			require.Error(t, err)
			a.readErr = ErrConflict
			_, err = observe()
			require.ErrorIs(t, err, ErrConflict)
			a.readErr = nil
			a.existing.Order = Order{ID: "other", Scope: scope, Offer: claims.Offer}
			_, err = observe()
			require.ErrorIs(t, err, ErrConflict)
			require.Zero(t, reads)
			a.existing.ID = boundedRequestOrder(scope, "attempt")
			for range 2 {
				state, err = observe()
				require.NoError(t, err)
				require.Equal(t, result, state)
			}
			readErr = ErrAudienceUnavailable
			_, err = observe()
			require.ErrorIs(t, err, readErr)
			readErr = nil
			result = "https://checkout.stripe.com/c/pay/invalid"
			_, err = observe()
			require.ErrorIs(t, err, ErrConflict)
			require.Empty(t, a.posted)
		})
	}
}
