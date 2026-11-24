package api4amastage

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
)

type contractPurchases struct {
	summary s.Summary
	quote   s.Quote
}

func (c contractPurchases) OpenCheckout(context.Context, s.Scope, string, s.Offer) (string, error) {
	return "https://checkout.stripe.com/c/pay/cs_test_fixture", nil
}
func (c contractPurchases) Purchases(context.Context, s.Scope) ([]s.Summary, error) {
	return []s.Summary{c.summary}, nil
}
func (c contractPurchases) BillingSubscriptions(context.Context, s.Scope) ([]s.BillingSubscription, error) {
	return []s.BillingSubscription{{PurchaseID: c.summary.PurchaseID, Plan: c.summary.Plan, Renewing: c.summary.Renewing, PeriodEnd: c.summary.PeriodEnd}}, nil
}
func (c contractPurchases) QuoteReturn(context.Context, s.Scope, string) (s.Quote, error) {
	return c.quote, nil
}
func (c contractPurchases) ConfirmReturn(context.Context, s.Scope, string, string, string) (s.Quote, error) {
	return c.quote, nil
}
func (c contractPurchases) StopRenewal(context.Context, s.Scope, string, string) error { return nil }

// Checkout only checks for a bound redemption facility; this wire contract
// never registers or exercises any show lifecycle through this test port.
type contractBookings struct{ f.PurchasedShows }

func purchaseEnv(t *testing.T) (*env, f.Options) {
	e := newEnv(t)
	o := options(e.clock, 3)
	o.ShowEntries = e.cal
	ports := &videoStartPorts{videoRoomRehearsal: videoRoomRehearsal{clock: e.clock}}
	o.ShowRoom, o.Streamer, o.TerminalRoom = ports, ports, ports
	o.RoomMemberAccess = hostHTTPAuthority{}
	o.PurchasedShows = contractBookings{}
	o.RedemptionAudience = testRedemption(e.clock.now, false)
	return e, o
}

func purchaseScenario(t *testing.T) []recorded {
	e, o := purchaseEnv(t)
	next := start.Add(7 * 24 * time.Hour)
	estimate := int64(1700)
	o.ShowPurchases = contractPurchases{s.Summary{PurchaseID: "in_fixture", Plan: "weekly", Tier: "0", TotalUnits: 4, RefundEstimateCents: &estimate, Delivered: 1, Renewing: true, PeriodStart: start, PeriodEnd: start.AddDate(0, 0, 28), NextGrantAt: &next, ScheduledGrants: []time.Time{next, start.AddDate(0, 0, 14), start.AddDate(0, 0, 21)}}, s.Quote{RefundCents: 1700, Remaining: 3, Revision: "3"}}
	o.PurchaseAudienceCheckout = newTestAudienceCheckout(t, o.ShowPurchases)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	ref := fmt.Sprintf(`"spaceID":%q,"purchaseID":"in_fixture"`, spaceID)
	return []recorded{
		{PathQuotePurchaseCheckout, e.must(http.MethodPost, PathQuotePurchaseCheckout, uidOwner, fmt.Sprintf(`{"spaceID":%q,"plan":"weekly","requestID":"sample","channel":{"platform":"youtube","handle":"@test"}}`, spaceID))},
		{PathPurchaseCheckout, e.must(http.MethodPost, PathPurchaseCheckout, uidOwner, confirmedPurchaseBody(t, e, "weekly", "checkout"))},
		{PathShowBillingSubscriptions, e.must(http.MethodGet, PathShowBillingSubscriptions+"?spaceID="+string(spaceID), uidOwner, "")},
		{PathShowPurchases, e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "")},
		{PathQuoteShowReturn, e.must(http.MethodPost, PathQuoteShowReturn, uidOwner, "{"+ref+"}")},
		{PathReturnShowPurchase, e.must(http.MethodPost, PathReturnShowPurchase, uidOwner, "{"+ref+`,"revision":"3","requestID":"confirm"}`)},
		{PathStopShowRenewal, e.must(http.MethodPost, PathStopShowRenewal, uidOwner, "{"+ref+`,"requestID":"stop"}`)},
	}
}

// Record all three customer-facing responses through the authenticated router.
// The returned confirmation is the input to the next request.
func paidCheckoutAndReturnScenario(t *testing.T) []recorded {
	t.Helper()
	single, _, _, quote := singleCheckoutHTTP(t)
	open := single.must(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, checkoutBody(t, quote))
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	o.ImmediateCardReturns = &immediateCardSpy{}
	o.TestCustomerCards = cardHandler(func(http.ResponseWriter, *http.Request, string, string) {
		t.Fatal("immediate return used separate withdrawal endpoint")
	})
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	ref := fmt.Sprintf(`"spaceID":%q,"purchaseID":"in_one"`, spaceID)
	preview := e.must(http.MethodPost, PathQuotePurchaseCardReturn, uidOwner, "{"+ref+`,"sourceID":"original"}`)
	token := jsonField(t, preview.Body.Bytes(), "confirmation")
	confirm := e.must(http.MethodPost, PathConfirmPurchaseCardReturn, uidOwner, fmt.Sprintf(`{%s,"confirmation":%q}`, ref, token))
	return []recorded{{PathOpenSingleShowCheckout, open}, {PathQuotePurchaseCardReturn, preview}, {PathConfirmPurchaseCardReturn, confirm}}
}
