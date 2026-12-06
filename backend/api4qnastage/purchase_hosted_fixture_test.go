// The transport handles the public Stripe TEST client without a network socket.
// Only the authenticated Paymentus adapter may convert these facts to a grant.
package api4qnastage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/stripemeta/stripemetatest"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/stretchr/testify/require"
)

const testSession = "/v1/checkout/sessions/cs_test_order"
const testSecret = "whsec_offline_journey"

type testTransport struct {
	objects         map[string]map[string]any
	recurring       bool
	opened, stopped int
}

func (f *testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.stripe.com" {
		return nil, fmt.Errorf("unexpected test host")
	}
	path := r.URL.Path
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		switch path {
		case "/v1/checkout/sessions":
			f.opened++
			path = testSession
			meta := map[string]any{"hosted_order": r.PostForm.Get("metadata[hosted_order]"), "hosted_binding": r.PostForm.Get("metadata[hosted_binding]")}
			f.objects[path]["metadata"] = meta
			if !f.recurring {
				f.objects["/v1/payment_intents/pi_one"]["metadata"] = meta
			}
			if f.recurring {
				f.objects["/v1/invoices/in_one"]["parent"].(map[string]any)["subscription_details"].(map[string]any)["metadata"] = meta
				f.objects["/v1/subscriptions/sub_one"]["metadata"] = meta
			}
		case "/v1/subscriptions/sub_one":
			if !f.recurring || r.PostForm.Get("cancel_at_period_end") != "true" {
				return nil, fmt.Errorf("unexpected test subscription change")
			}
			f.stopped++
			f.objects[path]["cancel_at_period_end"] = true
		default:
			return nil, fmt.Errorf("unexpected POST %s", path)
		}
	default:
		return nil, fmt.Errorf("unexpected method")
	}
	obj, ok := f.objects[path]
	if !ok {
		return nil, fmt.Errorf("missing fixture %s", path)
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw)), Header: http.Header{}}, nil
}
func (h *syntheticHost) setupProvider(t *testing.T, plan string, paidAt time.Time) {
	t.Helper()
	offer, err := s.SelectOffer(plan, "0")
	require.NoError(t, err)
	raw, err := os.ReadFile("testdata/purchase-journey/stripe-objects.json")
	require.NoError(t, err)
	h.wire = &testTransport{recurring: offer.Recurring()}
	require.NoError(t, json.Unmarshal(bytes.ReplaceAll(raw, []byte(`"AMOUNT"`), []byte(strconv.Itoa(offer.PaidCents))), &h.wire.objects))
	objects := h.wire.objects
	objects["/v1/charges/ch_one"]["payment_method_details"] = map[string]any{"type": "card"}
	price := p.TestHostedPrice{ID: "price_one", ProductID: "prod_one", LookupKey: "qnastage_" + plan + "_0_v2", ProductMarker: "qnastage", TaxCode: "txcd_10103001", AmountMinor: int64(offer.PaidCents)}
	if plan == "weekly" {
		price.Interval, price.Count = "week", 4
	}
	if plan == "monthly" {
		price.Interval, price.Count = "year", 1
	}
	h.admitted = p.TestHostedOrder{ID: "order", SpaceID: string(spaceID), PayerUserID: uidOwner, CustomerID: "cus_one", SKU: price.LookupKey, PriceID: price.ID, Interval: price.Interval, IntervalCount: price.Count, AmountMinor: price.AmountMinor, CreatedAt: paidAt.Add(-time.Hour)}
	cfg := p.TestHostedConfig{AccountID: "acct_one", SuccessURL: "https://qnastage.test/success", CancelURL: "https://qnastage.test/cancel", WebhookSecret: testSecret, Prices: map[string]p.TestHostedPrice{price.LookupKey: price}}
	objects["/v1/customers/cus_one"]["metadata"] = map[string]any{"buyer": uidOwner}
	priceJSON := objects["/v1/prices/price_one"]
	priceJSON["lookup_key"] = price.LookupKey
	priceJSON["product"].(map[string]any)["metadata"] = map[string]any{"sneat_catalog": price.ProductMarker}
	session := map[string]any{"id": "cs_test_order", "livemode": false, "mode": "payment", "ui_mode": "hosted_page", "payment_method_types": []string{"card"}, "customer": "cus_one", "currency": "eur", "status": "open", "payment_status": "unpaid", "url": "https://checkout.stripe.com/c/pay/cs_test_order#fixture", "success_url": cfg.SuccessURL, "cancel_url": cfg.CancelURL, "expires_at": h.admitted.CreatedAt.Add(24 * time.Hour).Unix(), "amount_total": nil, "automatic_tax": map[string]any{"enabled": true}, "adaptive_pricing": map[string]any{"enabled": false}, "allow_promotion_codes": nil, "discounts": []any{}, "invoice": "in_one"}
	objects[testSession] = session
	objects[testSession+"/line_items"] = map[string]any{"has_more": false, "data": []any{map[string]any{"price": priceJSON, "quantity": 1, "currency": "eur", "amount_subtotal": offer.PaidCents, "amount_discount": 0}}}
	invoice := objects["/v1/invoices/in_one"]
	invoice["status_transitions"].(map[string]any)["paid_at"] = paidAt.Unix()
	line := invoice["lines"].(map[string]any)["data"].([]any)[0].(map[string]any)
	if offer.Recurring() {
		session["mode"], session["subscription"] = "subscription", "sub_one"
		invoice["billing_reason"] = "subscription_create"
		rec := priceJSON["recurring"].(map[string]any)
		rec["interval"], rec["interval_count"] = price.Interval, price.Count
		end := paidAt.AddDate(1, 0, 0)
		if plan == "weekly" {
			end = paidAt.AddDate(0, 0, 28)
		} else if end.Month() != paidAt.Month() {
			end = end.AddDate(0, 0, -1)
		}
		line["period"] = map[string]any{"start": paidAt.Unix(), "end": end.Unix()}
	} else {
		session["payment_intent"] = "pi_one"
		invoice["parent"], line["parent"] = nil, nil
		priceJSON["type"], priceJSON["recurring"] = "one_time", nil
	}
	client := stripeplumbing.NewClient("sk_test_offline_fixture").ForOwner(stripemetatest.Owner).WithHTTPClient(&http.Client{Transport: h.wire})
	h.hosted, err = p.NewTestHostedCheckout(cfg, client, h)
	require.NoError(t, err)
}
func (h *syntheticHost) AuthorizeTestHostedOrder(ctx context.Context, id string) (p.TestHostedOrder, error) {
	token := sneatauth.AuthTokenFromContext(ctx)
	if token == nil || token.UID != h.admitted.PayerUserID {
		return p.TestHostedOrder{}, s.ErrConflict
	}
	return h.LoadTestHostedOrder(ctx, id)
}
func (h *syntheticHost) LoadTestHostedOrder(_ context.Context, id string) (p.TestHostedOrder, error) {
	if id != h.order.ID || id != h.admitted.ID || h.order.Scope.SpaceID != h.admitted.SpaceID || h.order.Scope.PayerUserID != h.admitted.PayerUserID || int64(h.order.Offer.PaidCents) != h.admitted.AmountMinor {
		return p.TestHostedOrder{}, s.ErrConflict
	}
	return h.admitted, nil
}
func (h *syntheticHost) BindTestHostedSession(_ context.Context, o p.TestHostedOrder, id string) error {
	if o != h.admitted || (o.SessionID != "" && o.SessionID != id) {
		return s.ErrConflict
	}
	h.admitted.SessionID = id
	return nil
}
func (h *syntheticHost) ApplyTestHostedPayment(ctx context.Context, paid p.TestHostedPayment) error {
	h.paid = paid
	inv := s.Invoice{ID: paid.InvoiceID, PaymentID: paid.PaymentID, OrderID: paid.OrderID, Currency: paid.Currency, AmountCents: int(paid.AmountMinor), PaidAt: paid.PaidAt, Start: paid.Start, End: paid.End}
	if h.order.Offer.Recurring() && h.actual == nil {
		if inv.ID != h.paid.InvoiceID || inv.PaymentID != h.paid.PaymentID || inv.OrderID != h.admitted.ID || h.admitted.Interval == "" {
			return s.ErrConflict
		}
		return h.ApplyPaid(ctx, h.order, inv, func(b *s.Book) error {
			return b.ApplySettlement(s.Settlement{
				OrderID: h.order.ID, ID: inv.ID, PaymentID: inv.PaymentID, Scope: h.order.Scope,
				Offer: h.order.Offer, PaidAt: inv.PaidAt, Start: inv.Start, End: inv.End,
			})
		})
	}
	return h.service.Settle(ctx, inv)
}
func (h *syntheticHost) completePayment(t *testing.T) {
	t.Helper()
	raw, sig := h.paidEvent(t)
	require.Error(t, h.hosted.HandleWebhook(t.Context(), raw, "invalid"))
	for range 2 {
		require.NoError(t, h.hosted.HandleWebhook(t.Context(), raw, sig))
	}
}
func (h *syntheticHost) paidEvent(t *testing.T) ([]byte, string) {
	t.Helper()
	sess := h.wire.objects[testSession]
	sess["status"], sess["payment_status"], sess["amount_total"] = "complete", "paid", h.admitted.AmountMinor
	sess["automatic_tax"].(map[string]any)["status"] = "complete"
	eventType := "checkout.session.completed"
	obj := map[string]any{"object": "checkout.session", "id": "cs_test_order", "metadata": sess["metadata"]}
	if h.wire.recurring {
		eventType = "invoice.paid"
		obj = map[string]any{"object": "invoice", "id": "in_one", "parent": h.wire.objects["/v1/invoices/in_one"]["parent"]}
	}
	raw, err := json.Marshal(map[string]any{"object": "event", "id": "evt_one", "type": eventType, "account": "acct_one", "livemode": false, "data": map[string]any{"object": obj}})
	require.NoError(t, err)
	return raw, webhookSignature(t, raw)
}

func (h *syntheticHost) FindTestHostedPayment(ctx context.Context, id string) (payment p.TestHostedPayment, found bool, err error) {
	err = h.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		r, err := readRail(ctx, tx)
		if err != nil {
			return err
		}
		if r.Payment != nil && r.PaymentID == id {
			payment, found = *r.Payment, true
		}
		return nil
	})
	if err == nil && !found && h.afterMissing != nil {
		act := h.afterMissing
		h.afterMissing = nil
		act()
	}
	return
}
func (h *syntheticHost) RestrictTestHostedPayment(ctx context.Context, payment p.TestHostedPayment) error {
	return h.FenceTestHostedPayment(ctx, payment.OrderID, payment.InvoiceID, payment.PaymentID)
}
func (h *syntheticHost) FenceTestHostedPayment(ctx context.Context, orderID, invoiceID, paymentID string) error {
	if h.order.ID != orderID {
		return s.ErrConflict
	}
	return h.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		r, err := readRail(ctx, tx)
		if err != nil {
			return err
		}
		if r.OrderID != "" && (r.OrderID != orderID || r.InvoiceID != invoiceID || r.PaymentID != paymentID) {
			return s.ErrConflict
		}
		if h.actual != nil {
			if err = h.actual.RestrictTx(ctx, tx, h.order.Scope, orderID, invoiceID, paymentID); err != nil {
				return err
			}
		}
		r.OrderID, r.InvoiceID, r.PaymentID, r.Fenced = orderID, invoiceID, paymentID, true
		return tx.Set(ctx, record.NewRecordWithData(railKey(), &r))
	})
}

func webhookSignature(t *testing.T, raw []byte) string {
	t.Helper()
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(testSecret))
	_, err := fmt.Fprintf(mac, "%d.%s", ts, raw)
	require.NoError(t, err)
	return fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil))
}
func (h *syntheticHost) revokeFunding(t *testing.T) {
	raw := []byte(`{"id":"evt_reversed","object":"event","type":"charge.refunded","account":"acct_one","livemode":false,"data":{"object":{"object":"charge","id":"ch_one","payment_intent":"pi_one"}}}`)
	require.NoError(t, h.hosted.HandleWebhook(t.Context(), raw, webhookSignature(t, raw)))
}
