package purchase4askstage

import (
	"context"
	"testing"
	"time"

	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type requestOrderCase struct {
	original s.Order
	found    bool
	err      error
}

func (r *requestOrderCase) FindRequestOrder(context.Context, s.Scope, string) (s.Order, bool, error) {
	return r.original, r.found, r.err
}

func TestPackUsesExistingOrderWithoutStoringAudience(t *testing.T) {
	ctx := t.Context()
	c := newStoreCase(t)
	r := &requestOrderCase{}
	_, err := c.PackOrders(nil)
	require.ErrorIs(t, err, s.ErrInvalid)
	orders, err := c.PackOrders(r)
	require.NoError(t, err)
	want := s.AudienceOrder{ConsentVersion: s.WithdrawalConsentVersion, Order: c.auth.original, AdmitBefore: c.now().Add(time.Minute)}
	scope := want.Scope
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, "")
	require.ErrorIs(t, err, s.ErrInvalid)
	o, found, err := orders.OriginalAudienceOrder(ctx, scope, "one")
	require.NoError(t, err)
	require.False(t, found)
	require.Zero(t, o)
	o, err = orders.AdmitAudienceOrder(ctx, scope, "one", want)
	require.NoError(t, err)
	require.Equal(t, want.Order, o)
	r.original = o
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, "one")
	require.ErrorIs(t, err, s.ErrConflict)
	r.found = true
	got, found, err := orders.OriginalAudienceOrder(ctx, scope, "one")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, o, got)
	want.AdmitBefore = c.now()
	_, err = orders.AdmitAudienceOrder(ctx, scope, "one", want)
	require.ErrorIs(t, err, s.ErrPurchaseQuoteChanged)
	r.original.Offer.Plan = "weekly"
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, "one")
	require.ErrorIs(t, err, s.ErrConflict)
	want.Offer.Plan = "weekly"
	_, err = orders.AdmitAudienceOrder(ctx, scope, "one", want)
	require.ErrorIs(t, err, s.ErrInvalid)
	r.err = errFundingUnavailable
	_, _, err = orders.OriginalAudienceOrder(ctx, scope, "one")
	require.ErrorIs(t, err, errFundingUnavailable)
}
