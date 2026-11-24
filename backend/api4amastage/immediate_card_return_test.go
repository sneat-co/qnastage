package api4amastage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

type immediateCardSpy struct {
	ref           p.PurchaseReturnRef
	source, token string
	err           error
}

func (m *immediateCardSpy) Preview(_ context.Context, r p.PurchaseReturnRef, source string) (p.ImmediateCardReturnQuote, error) {
	m.ref, m.source = r, source
	card := p.CustomerCardOption{SourceID: source, Last4: "4242", MaxMinor: 1800}
	return p.ImmediateCardReturnQuote{Revision: "4", Remaining: 2, Currency: "EUR", RefundCents: 1800, Options: []p.CustomerCardOption{card}, Selected: &card, Confirmation: "signed", OperationID: "return-op"}, m.err
}
func (m *immediateCardSpy) Confirm(_ context.Context, r p.PurchaseReturnRef, token string) (p.CustomerCardOperation, error) {
	m.ref, m.token = r, token
	return p.CustomerCardOperation{OperationID: "return-op", AmountMinor: 1800, Status: "processing", CreatedAt: start}, m.err
}
func TestImmediateCardReturnEndpoints(t *testing.T) {
	e, o := purchaseEnv(t)
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	spy := &immediateCardSpy{}
	o.ImmediateCardReturns = spy
	e.api = New(db, o)
	ref := fmt.Sprintf(`"spaceID":%q,"purchaseID":"in_one"`, spaceID)
	body := "{" + ref + `,"sourceID":"original"}`
	require.Equal(t, 404, e.do("POST", PathQuotePurchaseCardReturn, uidOwner, body).Code)
	o.TestCustomerCards = cardHandler(func(http.ResponseWriter, *http.Request, string, string) { t.Fatal("unexpected withdrawal command") })
	o.ShowPurchases = contractPurchases{}
	e.api = New(db, o)
	require.Contains(t, e.must("GET", PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String(), `"immediateCardReturns":true`)
	for _, tc := range []struct{ uid, route, body string }{{"", PathQuotePurchaseCardReturn, body}, {"other", PathQuotePurchaseCardReturn, body}, {uidOwner, PathQuotePurchaseCardReturn, `{"spaceID":"bogus","purchaseID":"in_one"}`}, {uidOwner, PathQuotePurchaseCardReturn, `{"spaceID":"` + string(spaceID) + `","purchaseID":"bad/id"}`}, {uidOwner, PathConfirmPurchaseCardReturn, "{" + ref + "}"}, {uidOwner, PathConfirmPurchaseCardReturn, "{" + ref + `,"confirmation":"signed","amountMinor":5}`}} {
		require.GreaterOrEqual(t, e.do("POST", tc.route, tc.uid, tc.body).Code, 400)
		require.Empty(t, spy.ref)
	}
	require.GreaterOrEqual(t, e.do("POST", PathConfirmPurchaseCardReturn, uidOutsider, "{"+ref+`,"confirmation":"signed"}`).Code, 400)
	require.Empty(t, spy.ref)
	response := e.must("POST", PathQuotePurchaseCardReturn, uidOwner, body)
	require.JSONEq(t, `{"revision":"4","remaining":2,"currency":"EUR","refundCents":1800,"options":[{"sourceID":"original","last4":"4242","maxMinor":1800}],"selected":{"sourceID":"original","last4":"4242","maxMinor":1800},"confirmation":"signed","operationID":"return-op"}`, response.Body.String())
	require.Equal(t, p.PurchaseReturnRef{ProductID: "amastage", SpaceID: string(spaceID), PayerUserID: uidOwner, PurchaseID: "in_one"}, spy.ref)
	confirm := "{" + ref + `,"confirmation":"signed"}`
	require.Contains(t, e.must("POST", PathConfirmPurchaseCardReturn, uidOwner, confirm).Body.String(), `"status":"processing"`)
	require.Equal(t, "signed", spy.token)
	for _, tc := range []struct {
		err  error
		code int
	}{{p.ErrCardQuoteChanged, 409}, {p.ErrCardRequestInvalid, 400}, {p.ErrCardOperationMissing, 409}, {errors.New("private processor error"), 503}} {
		spy.err = tc.err
		w := e.do("POST", PathConfirmPurchaseCardReturn, uidOwner, confirm)
		require.Equal(t, tc.code, w.Code)
		require.NotContains(t, w.Body.String(), "private processor error")
	}
}

func TestImmediateCardRecoveryRunsOnScheduledTickWithNoShows(t *testing.T) {
	e, o := purchaseEnv(t)
	want := errors.New("wallet worker unavailable")
	var calls int
	o.RecoverImmediateCardReturns = func(context.Context) error { calls++; return want }
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	require.Equal(t, 404, e.do(http.MethodPost, "recover_immediate_card_returns", uidOwner, "{}").Code)
	require.Zero(t, calls)
	_, err := e.api.SweepShows(t.Context(), e.clock.now())
	require.ErrorIs(t, err, want)
	require.Equal(t, 1, calls)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = e.api.SweepShows(ctx, e.clock.now())
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, calls)
}
