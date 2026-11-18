package showpurchase

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type returnFixture struct {
	t          *testing.T
	intent     ReturnIntent
	failedStep string
	actions    []string
}

var errAuthorityFailure = errors.New("injected authority failure")

func (f *returnFixture) step(name string) error {
	f.actions = append(f.actions, name)
	if f.failedStep == name {
		return errAuthorityFailure
	}
	return nil
}
func (f *returnFixture) Prepare(_ context.Context, scope Scope, id, revision string) (ReturnIntent, error) {
	require.Equal(f.t, Scope{"space", "buyer"}, scope)
	require.Equal(f.t, "invoice", id)
	require.Equal(f.t, "3", revision)
	return f.intent, f.step("prepare")
}
func (f *returnFixture) StopOrder(_ context.Context, scope Scope, orderID string) error {
	require.Equal(f.t, Scope{"space", "buyer"}, scope)
	require.Equal(f.t, "order", orderID)
	return f.step("stop")
}
func (f *returnFixture) SettleReturn(_ context.Context, scope Scope, id string, q Quote) error {
	require.Equal(f.t, Scope{"space", "buyer"}, scope)
	require.Equal(f.t, "invoice", id)
	require.Equal(f.t, f.intent.Quote, q)
	return f.step("credit")
}
func TestReturnAuthoritySequencing(t *testing.T) {
	quote := Quote{Revision: "3", RefundCents: 1700, Remaining: 3}
	for _, tc := range []struct {
		name        string
		intent      ReturnIntent
		fail        string
		expectedErr error
		actions     []string
	}{
		{"new pack", ReturnIntent{Quote: quote, OrderID: "order"}, "", nil, []string{"prepare", "credit"}},
		{"already completed", ReturnIntent{Quote: quote, OrderID: "order", StopRenewal: true, Completed: true}, "", nil, []string{"prepare"}},
		{"current subscription", ReturnIntent{Quote: quote, OrderID: "order", StopRenewal: true}, "", nil, []string{"prepare", "stop", "credit"}},
		{"prepare failed", ReturnIntent{}, "prepare", errAuthorityFailure, []string{"prepare"}},
		{"stale quote", ReturnIntent{OrderID: "order", Quote: Quote{Revision: "2", RefundCents: 1700}}, "", ErrConflict, []string{"prepare"}},
		{"stop failed", ReturnIntent{Quote: quote, OrderID: "order", StopRenewal: true}, "stop", errAuthorityFailure, []string{"prepare", "stop"}},
		{"credit failed", ReturnIntent{Quote: quote, OrderID: "order", StopRenewal: true}, "credit", errAuthorityFailure, []string{"prepare", "stop", "credit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &returnFixture{t: t, intent: tc.intent, failedStep: tc.fail}
			got, err := ConfirmPurchaseReturn(t.Context(), f, Scope{"space", "buyer"}, "invoice", "3")
			require.ErrorIs(t, err, tc.expectedErr)
			require.Equal(t, tc.actions, f.actions)
			if err == nil {
				require.Equal(t, quote, got)
			} else {
				require.Zero(t, got)
			}
		})
	}
}
