package purchase4qnastage

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

type availabilityFunding struct {
	FundingAuthority
	check func(s.Scope, string, string, string) error
}

func (a availabilityFunding) CheckFunding(_ context.Context, _ dal.ReadTransaction, scope s.Scope, order, invoice, payment string) error {
	return a.check(scope, order, invoice, payment)
}

func TestListUsesEachPurchasesOriginalFunding(t *testing.T) {
	for _, plan := range []string{"pack5", "weekly", "monthly"} {
		t.Run(plan, func(t *testing.T) {
			e := newPaymentSetup(t, plan)
			original := e.lot
			original.Uses = []s.Use{{ShowID: "delivered", Delivered: true}}
			e.lot = original
			e.save(t)
			second := original
			second.Uses = nil
			second.ID, second.OrderID, second.PaymentID = "in_2", "second", "pi_2"
			e.lot = second
			e.save(t)
			var fundingErr = fmt.Errorf("original payment: %w", s.ErrFundingRestricted)
			e.funding = availabilityFunding{e.a, func(scope s.Scope, order, invoice, payment string) error {
				require.Equal(t, original.Scope, scope)
				if invoice == original.ID {
					require.Equal(t, original.OrderID, order)
					require.Equal(t, original.PaymentID, payment)
					return fundingErr
				}
				require.Equal(t, second.ID, invoice)
				require.Equal(t, second.OrderID, order)
				require.Equal(t, second.PaymentID, payment)
				return nil
			}}
			service, err := s.NewService(e.Store, e.payments, e.now)
			require.NoError(t, err)
			list := func() map[string]s.Summary {
				rows, readErr := service.Purchases(t.Context(), original.Scope)
				require.NoError(t, readErr)
				require.Len(t, rows, 2)
				return map[string]s.Summary{rows[0].PurchaseID: rows[0], rows[1].PurchaseID: rows[1]}
			}
			rows := list()
			held, healthy := rows[original.ID], rows[second.ID]
			require.True(t, held.Restricted)
			require.Equal(t, 1, held.Delivered)
			require.Zero(t, held.Available)
			require.Empty(t, held.ScheduledGrants)
			require.Nil(t, held.RefundEstimateCents)
			require.False(t, healthy.Restricted)
			require.Positive(t, healthy.Available)
			require.NotNil(t, healthy.RefundEstimateCents)

			fundingErr = errors.New("funding read temporarily unavailable")
			unverified, err := service.Purchases(t.Context(), original.Scope)
			require.ErrorIs(t, err, fundingErr)
			require.Empty(t, unverified)
			_, err = service.BillingSubscriptions(t.Context(), original.Scope)
			require.NoError(t, err)
			history, err := e.Read(t.Context(), original.Scope)
			require.NoError(t, err)
			for _, item := range history {
				require.False(t, item.Restricted)
			}
			fundingErr = nil
			recovered := list()[original.ID]
			require.False(t, recovered.Restricted)
			require.Equal(t, original.Summary(e.now()).Available, recovered.Available)
		})
	}
}

func TestListKeepsHistoricalAndPendingReturns(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	_, err := e.ReadAvailability(t.Context(), s.Scope{}, e.now())
	require.ErrorIs(t, err, s.ErrInvalid)
	original := e.lot
	quote, err := e.Quote(t.Context(), original.Scope, original.ID)
	require.NoError(t, err)
	require.NoError(t, e.lot.PrepareReturn(quote, e.now()))
	e.save(t)
	pending := e.lot
	require.NoError(t, e.lot.ApplyReturn(quote, e.now()))
	e.lot.ID, e.lot.PaymentID, e.lot.OrderID = "in_closed", "pi_closed", "closed"
	e.save(t)
	e.lot = original
	e.lot.ID, e.lot.PaymentID, e.lot.OrderID = "in_expired", "pi_expired", "expired"
	e.save(t)
	e.funding = availabilityFunding{e.a, func(_ s.Scope, _, id, _ string) error {
		require.Equal(t, pending.ID, id)
		return s.ErrFundingRestricted
	}}
	rows, err := e.ReadAvailability(t.Context(), original.Scope, original.End.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 3)
	for _, row := range rows {
		switch row.ID {
		case pending.ID:
			require.True(t, row.Restricted)
			require.Equal(t, pending.Pending, row.Pending)
		case "in_closed":
			require.True(t, row.Closed)
			require.NotNil(t, row.Receipt)
		case "in_expired":
			require.False(t, row.Restricted)
		default:
			t.Fatalf("unexpected purchase %q", row.ID)
		}
	}
}
