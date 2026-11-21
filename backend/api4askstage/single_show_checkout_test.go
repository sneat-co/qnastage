package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/purchase4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type singleCheckoutPort struct {
	db    dal.DB
	opens int
	url   string
	err   error
}

func (s *singleCheckoutPort) PrepareTestCharge(ctx context.Context, _ string, q p.DirectChargeOriginalRequest, product p.DirectChargePrepareProduct) (p.DirectChargePrepared, error) {
	prepared := p.DirectChargePrepared{ChargeID: "dc_http_original", Original: q}
	err := s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return product(ctx, tx, prepared) })
	if err != nil {
		return p.DirectChargePrepared{}, err
	}
	return prepared, nil
}
func (s *singleCheckoutPort) OpenPreparedTestCharge(context.Context, string, string, p.DirectChargeOriginalRequest) (p.DirectChargeOpenResult, error) {
	s.opens++
	return p.DirectChargeOpenResult{ChargeID: "dc_http_original", State: "awaiting_payment", URL: s.url, RetryAfter: time.Second}, s.err
}

func singleCheckoutHTTP(t *testing.T) (*env, *singleCheckoutPort, string, singleShowCheckoutQuoteAnswer) {
	t.Helper()
	e, o := purchaseEnv(t)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, "{}").Code)
	port := &singleCheckoutPort{db: e.db, url: "https://checkout.stripe.com/c/pay/cs_test_http"}
	o.SingleShowAudience = purchase4askstage.RecordedShowEvidence{MaxAudienceAge: time.Hour, Now: e.clock.now}
	o.SingleShowCheckout = &f.SingleShowCheckoutConfig{Preparation: port, TaxCode: "txcd_10000000", Terms: f.SingleShowCheckoutTerms{
		Version: "test-show-terms-3ecb874e", RefundTerms: "test-show-refunds-3ecb874e",
		Text:       "LOCAL TEST ONLY. One individually charged video show at its displayed EUR price. No live purchase.",
		RefundText: "LOCAL TEST ONLY. Full original show-charge refund for not delivered, cancelled before live, no start within24h, calendar deletion, or late payment. A full refund ends the show.",
	}}
	o.RequireAudienceOperator = func(context.Context, dal.ReadTransaction, string, coretypes.SpaceID, string) error { return nil }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	id, _ := e.plan(uidOwner, "rq-direct-checkout-01")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	confirmation := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","handle":"@example-channel"},"subscribers":250}`, spaceID, id)
	e.must(http.MethodPost, PathConfirmShowAudience, "operator", confirmation)
	quoteResponse := e.must(http.MethodPost, PathSingleShowOffer, uidOwner, refBody(id))
	var quote singleShowCheckoutQuoteAnswer
	require.NoError(t, json.Unmarshal(quoteResponse.Body.Bytes(), &quote))
	require.Len(t, quote.QuoteRevision, 64)
	require.Contains(t, quote.Terms.Text, "LOCAL TEST")
	return e, port, id, quote
}

func checkoutBody(t *testing.T, quote singleShowCheckoutQuoteAnswer) string {
	t.Helper()
	var channel dbo4askstage.ShowChannel
	if quote.Channel != nil {
		channel = *quote.Channel
	}
	raw, err := json.Marshal(openSingleShowCheckoutBody{SpaceID: quote.SpaceID, ShowID: quote.ShowID, Channel: channel, Tier: quote.Tier, PriceCents: quote.PriceCents, Currency: quote.Currency, QuoteRevision: quote.QuoteRevision, Terms: f.SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms}})
	require.NoError(t, err)
	return string(raw)
}

func TestSingleShowCheckoutHTTPAuthConsentAndRepeat(t *testing.T) {
	e, port, id, quote := singleCheckoutHTTP(t)
	body := checkoutBody(t, quote)
	for _, uid := range []string{"", uidMember, uidHost, uidOutsider} {
		require.Equal(t, http.StatusNotFound, e.do(http.MethodPost, PathOpenSingleShowCheckout, uid, body).Code)
	}
	require.Zero(t, port.opens)
	reply := e.must(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, body)
	require.Contains(t, reply.Header().Get("Cache-Control"), "no-store")
	var answer singleShowCheckoutAnswer
	require.NoError(t, json.Unmarshal(reply.Body.Bytes(), &answer))
	require.Equal(t, "dc_http_original", answer.ChargeID)
	require.Equal(t, port.opens, 1)
	require.Equal(t, int64(1), answer.RetryAfter)
	require.Contains(t, answer.URL, "cs_test_")
	require.NotEmpty(t, answer.ReturnPath)
	s := e.storedShow(id)
	require.Equal(t, "checkout", s.Charge.State)
	require.Equal(t, uidOwner, s.Terms.By)
	require.Equal(t, quote.Terms.Version, s.Terms.Version)
	require.Equal(t, showpurchase.WithdrawalConsentVersion, s.Terms.Withdrawal)
	retry := e.must(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, body)
	require.JSONEq(t, reply.Body.String(), retry.Body.String())
	require.Equal(t, 2, port.opens)
	require.Equal(t, http.StatusConflict, e.do(http.MethodPost, PathOpenSingleShowCheckout, uidAdmin, body).Code)
	require.Equal(t, http.StatusMethodNotAllowed, e.do(http.MethodGet, PathOpenSingleShowCheckout, uidOwner, "").Code)
}

func TestSingleShowCheckoutHTTPRejectsUnacceptedTamperedOrUnknownFields(t *testing.T) {
	e, port, _, quote := singleCheckoutHTTP(t)
	good := checkoutBody(t, quote)
	for _, bad := range []string{
		strings.Replace(good, `"accepted":true`, `"accepted":false`, 1),
		strings.Replace(good, `"withdrawal":{"accepted":true`, `"withdrawal":{"accepted":false`, 1),
		strings.Replace(good, showpurchase.WithdrawalConsentVersion, "askstage-withdrawal-older", 1),
		strings.Replace(good, `"test-show-terms-3ecb874e"`, `"placeholder"`, 1),
		strings.Replace(good, `"priceCents":1900`, `"priceCents":1`, 1),
		strings.Replace(good, `"handle":"@example-channel"`, `"handle":"@other"`, 1),
		strings.TrimSuffix(good, "}") + `,"payerUserID":"attacker"}`,
		strings.TrimSuffix(good, "}") + `,"returnPath":"https://evil.invalid/"}`,
	} {
		reply := e.do(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, bad)
		require.Contains(t, []int{http.StatusBadRequest, http.StatusConflict}, reply.Code, reply.Body.String())
		require.NotContains(t, reply.Body.String(), "cs_test_")
	}
	require.Zero(t, port.opens)
}

func TestSingleShowCheckoutHTTPRefusesNonTestURLAndStaleQuote(t *testing.T) {
	e, port, _, quote := singleCheckoutHTTP(t)
	staleQuote := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"tier":"1"}`, quote.SpaceID, quote.ShowID)
	require.Equal(t, http.StatusConflict, e.do(http.MethodPost, PathSingleShowOffer, uidOwner, staleQuote).Code)
	port.url = "https://checkout.stripe.com/c/pay/cs_live_forbidden"
	reply := e.do(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, checkoutBody(t, quote))
	require.Equal(t, http.StatusServiceUnavailable, reply.Code)
	require.NotContains(t, reply.Body.String(), "cs_live_")
}

func TestIsTestCheckoutPath(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://checkout.stripe.com/c/pay/cs_test_a1":                 true,
		"https://checkout.stripe.com/g/pay/cs_test_a1#fragment":        true,
		"https://checkout.stripe.com/g/pay/cs_live_a1":                 false,
		"https://checkout.stripe.com/g/pay/cs_test_":                   false,
		"https://checkout.stripe.com/g/pay/cs_test_/":                  false,
		"https://checkout.stripe.com/g/pay/cs_test_a/x":                false,
		"https://checkout.stripe.com/g/pay/cs_test_/../cs_live_a":      false,
		"https://checkout.stripe.com/g/pay/cs_test_a/../cs_live_a":     false,
		"https://checkout.stripe.com/g/pay/cs_test_%2F..%2Fcs_live_a":  false,
		"https://checkout.stripe.com/g/pay/cs_test_a%2F..%2Fcs_live_a": false,
		"https://checkout.stripe.com/pay/cs_test_a1":                   false,
		"https://checkout.stripe.com//pay/cs_test_a1":                  false,
		"https://checkout.stripe.com/G/pay/cs_test_a1":                 false,
		"https://checkout.stripe.com/c/x/pay/cs_test_a1":               false,
		"https://checkout.stripe.com/c/checkout/cs_test_a1":            false,
		"https://checkout.stripe.com":                                  false,
	} {
		u, err := url.Parse(raw)
		require.NoError(t, err, raw)
		require.Equal(t, want, isTestCheckoutPath(u), raw)
	}
}

func TestSingleShowCheckoutHTTPAcceptsGPayURL(t *testing.T) {
	e, port, _, quote := singleCheckoutHTTP(t)
	port.url = "https://checkout.stripe.com/g/pay/cs_test_gpay#fragment"
	reply := e.do(http.MethodPost, PathOpenSingleShowCheckout, uidOwner, checkoutBody(t, quote))
	require.Equal(t, http.StatusOK, reply.Code, reply.Body.String())
	require.Contains(t, reply.Body.String(), "/g/pay/cs_test_gpay")
}
