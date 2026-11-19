package showpurchase

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The store exposes persisted invoices in receipt order, which may differ from
// billing-period order. Stop records the provider acknowledgement on the order.
type subscriptionHistory struct {
	Store
	Payments
	book    Book
	stopped string
	ack     time.Time
}

func (h *subscriptionHistory) Read(context.Context, Scope) (Book, error) { return h.book, nil }
func (h *subscriptionHistory) ReadAvailability(ctx context.Context, scope Scope, _ time.Time) (Book, error) {
	return h.Read(ctx, scope)
}
func (h *subscriptionHistory) Stop(_ context.Context, scope Scope, orderID, key string) error {
	h.stopped = orderID
	return h.book.StopOrder(scope, orderID, h.ack)
}

func TestBillingSubscriptionAcrossInvoiceGapAndStop(t *testing.T) {
	ctx := t.Context()
	scope := Scope{"space", "payer"}
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	weekly, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	first := Settlement{OrderID: "order", ID: "one", PaymentID: "cash1", Scope: scope, Offer: weekly, PaidAt: start, Start: start, End: start.AddDate(0, 0, 28)}
	second := first
	second.ID, second.PaymentID = "two", "cash2"
	second.Start, second.PaidAt, second.End = first.End, first.End, first.End.AddDate(0, 0, 28)
	history := &subscriptionHistory{ack: second.End.Add(time.Hour)}
	svc, err := NewService(history, history, func() time.Time { return history.ack })
	require.NoError(t, err)
	check := func(id string, end time.Time, renewing bool) {
		t.Helper()
		got, err := svc.BillingSubscriptions(ctx, scope)
		require.NoError(t, err)
		require.Equal(t, []BillingSubscription{{PurchaseID: id, Plan: "weekly", Renewing: renewing, PeriodEnd: end}}, got)
	}
	require.NoError(t, history.book.ApplySettlement(first))
	check("one", first.End, true)
	require.NoError(t, history.book.ApplySettlement(second))
	history.book[0], history.book[1] = history.book[1], history.book[0]
	check("two", second.End, true)
	require.ErrorIs(t, svc.StopRenewal(ctx, Scope{"space", "another"}, "two", "bad"), ErrConflict)
	require.Empty(t, history.stopped)
	// A previously displayed invoice still cancels the right order after a late
	// renewal notification has changed which invoice the list displays.
	require.NoError(t, svc.StopRenewal(ctx, scope, "one", "stop"))
	require.Equal(t, "order", history.stopped)
	check("two", second.End, false)
	for _, inv := range history.book {
		require.Equal(t, &history.ack, inv.StoppedAt)
	}
	purchases, err := svc.Purchases(ctx, scope)
	require.NoError(t, err)
	require.Len(t, purchases, 2)
	require.True(t, purchases[0].Expired && purchases[1].Expired)
	require.NoError(t, history.book.ApplySettlement(second))
	check("two", second.End, false)
}

func TestBillingListGroupsEachOrderAndOmitsPacks(t *testing.T) {
	scope := Scope{"space", "payer"}
	at := time.Date(2026, 9, 1, 17, 0, 0, 0, time.UTC)
	history := new(subscriptionHistory)
	for _, plan := range []string{"pack5", "weekly", "monthly"} {
		offer, err := SelectOffer(plan, "0")
		require.NoError(t, err)
		end := anniversary(at, 12)
		if plan == "weekly" {
			end = at.AddDate(0, 0, 28)
		}
		require.NoError(t, history.book.ApplySettlement(Settlement{OrderID: "order-" + plan, ID: "invoice-" + plan, PaymentID: "cash-" + plan, Scope: scope, Offer: offer, PaidAt: at, Start: at, End: end}))
	}
	svc, err := NewService(history, history, time.Now)
	require.NoError(t, err)
	items, err := svc.BillingSubscriptions(t.Context(), scope)
	require.NoError(t, err)
	require.Len(t, items, 2)
	require.Equal(t, "invoice-monthly", items[0].PurchaseID)
	require.Equal(t, "invoice-weekly", items[1].PurchaseID)
	leaked, err := svc.BillingSubscriptions(t.Context(), Scope{"space", "stranger"})
	require.ErrorIs(t, err, ErrConflict)
	require.Nil(t, leaked)
}
