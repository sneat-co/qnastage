package purchase4qnastage

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type stubPackCheckoutVerifier struct {
	payFn func(sessionID, orderID string) (stripeplumbing.TestHostedPayment, error)
}

func (v stubPackCheckoutVerifier) VerifyPackCheckoutSession(_ context.Context, sessionID, orderID string) (stripeplumbing.TestHostedPayment, error) {
	return v.payFn(sessionID, orderID)
}

func packWebhookEvent(t *testing.T, id, evType, acct, sessionID, orderID string, live bool) stripeevents.Event {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"object": "checkout.session",
		"id":     sessionID,
		"metadata": map[string]string{
			stripemeta.KeyProduct: ProductID,
			stripemeta.KeyScope:   "testscope",
			"hosted_order":        orderID,
		},
	})
	require.NoError(t, err)
	return stripeevents.Event{
		ID:      id,
		Type:    evType,
		Account: acct,
		Live:    live,
		Object:  raw,
	}
}

func newDualCheckoutRig(t *testing.T, withSubs bool, verifier hostedfundingdal.CheckoutSessionVerifier) (
	db dal.DB,
	store *Store,
	product *Product,
	funding *h.LiveFunding,
	granter h.PackGranter,
	subStripe *fakeSubStripe,
	disp *stripeevents.Dispatcher,
	runner *exactlyonce.Runner,
	queue *fakeTaskQueue,
	acct h.Account,
	now time.Time,
) {
	t.Helper()
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	now = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	rawDB := sneatcoretesting.NewInMemoryTestDB()
	queue = &fakeTaskQueue{}
	subStripe = newFakeSubStripe(clock)

	acct = h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_qdual"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(rawDB, h.StoreBinding{Account: acct, StoreID: rawDB.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"host1": "personalhost1"}})
	require.NoError(t, err)
	db = hostedStore.Database()

	runner, err = exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: queue, Now: clock})
	require.NoError(t, err)
	granter, err = hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err = h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err = NewStore(db, &paymentPorts{at: now}, clock)
	require.NoError(t, err)

	moneyStripe := newFakeStripe()
	cfg := ProductConfig{
		Scope:            "testscope",
		Store:            store,
		GrantSource:      &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		CheckoutVerifier: verifier,
		Offers: mapOffers{
			"qnastage_pack5_2500": {Plan: "pack5", Tier: "0", Units: 5, PaidCents: 2500, SingleCents: 500},
		},
		Stripe:   moneyStripe,
		Disputes: moneyStripe,
		Now:      clock,
	}
	if withSubs {
		cfg.Subscriptions = &SubscriptionsConfig{
			Stripe:          func(bool) stripesubs.Stripe { return subStripe },
			StripeProductID: "prod_askstage",
		}
	}
	product, err = NewProduct(cfg)
	require.NoError(t, err)

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, product.Capability))
	disp, err = stripeevents.New(stripeevents.Config{DB: db, Registry: reg, Scope: "testscope", Tasks: queue, Now: clock})
	require.NoError(t, err)
	return
}

func admitPack(t *testing.T, funding *h.LiveFunding, orderID, sessionID string) time.Time {
	t.Helper()
	ctx := t.Context()
	admitted, err := funding.AdmitVerifiedPack(ctx, stripeplumbing.TestHostedOrder{
		ID: orderID, SpaceID: "space1", PayerUserID: "host1",
		SKU: "qnastage_pack5_2500", PriceID: "price_pack5", AmountMinor: 2500, Currency: "EUR",
	}, "cus_host1")
	require.NoError(t, err)
	require.NoError(t, funding.BeginHostedDispatch(ctx, admitted))
	require.NoError(t, funding.BindHostedSession(ctx, admitted, sessionID))
	return admitted.CreatedAt.Add(time.Second)
}

func TestDualProductOtherSessionsPackCheckout(t *testing.T) {
	ctx := t.Context()
	for _, evType := range hostedfundingdal.CheckoutSessionEventTypes {
		t.Run(evType, func(t *testing.T) {
			var expectedPay stripeplumbing.TestHostedPayment
			verifier := stubPackCheckoutVerifier{
				payFn: func(sessionID, orderID string) (stripeplumbing.TestHostedPayment, error) {
					require.Equal(t, "cs_live_pack_1", sessionID)
					require.Equal(t, "ord_pack_1", orderID)
					return expectedPay, nil
				},
			}
			_, store, _, funding, granter, subStripe, disp, _, _, acct, _ := newDualCheckoutRig(t, true, verifier)

			paidAt := admitPack(t, funding, "ord_pack_1", "cs_live_pack_1")
			expectedPay = stripeplumbing.TestHostedPayment{
				OrderID: "ord_pack_1", InvoiceID: "in_pack_1", PaymentID: "pi_pack_00000001",
				Currency: "EUR", AmountMinor: 2500, PaidAt: paidAt,
			}
			subStripe.sessions["cs_live_pack_1"] = stripeplumbing.SetupSession{
				ID:     "cs_live_pack_1",
				Mode:   "payment",
				Status: "complete",
				Live:   true,
				Metadata: map[string]string{
					stripemeta.KeyProduct: ProductID,
					stripemeta.KeyScope:   "testscope",
					"hosted_order":        "ord_pack_1",
				},
			}

			res, err := disp.Dispatch(ctx, packWebhookEvent(t, "evt_pack_1", evType, acct.ID, "cs_live_pack_1", "ord_pack_1", true))
			require.NoError(t, err)
			require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)

			book, err := store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
			require.NoError(t, err)
			require.Len(t, book, 1)
			require.Equal(t, "in_pack_1", book[0].ID)
			require.Equal(t, "pi_pack_00000001", book[0].PaymentID)
			require.Equal(t, "ord_pack_1", book[0].OrderID)
			require.Equal(t, "personalhost1", book[0].PayingSpaceID)
			require.Equal(t, 5, book[0].Offer.Units)

			// Synchronous return polling via PackGranter is mutually idempotent.
			require.NoError(t, granter.GrantPack(ctx, expectedPay))
			book2, err := store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
			require.NoError(t, err)
			require.Len(t, book2, 1)
			require.Equal(t, book[0], book2[0])
		})
	}

	t.Run("unpaid-async-then-paid", func(t *testing.T) {
		var expectedPay stripeplumbing.TestHostedPayment
		verifyErr := stripeplumbing.ErrHostedCheckoutUnpaid
		verifier := stubPackCheckoutVerifier{
			payFn: func(_, _ string) (stripeplumbing.TestHostedPayment, error) {
				if verifyErr != nil {
					return stripeplumbing.TestHostedPayment{}, verifyErr
				}
				return expectedPay, nil
			},
		}
		_, store, _, funding, _, subStripe, disp, _, _, acct, _ := newDualCheckoutRig(t, true, verifier)

		paidAt := admitPack(t, funding, "ord_async_1", "cs_live_async_1")
		expectedPay = stripeplumbing.TestHostedPayment{
			OrderID: "ord_async_1", InvoiceID: "in_async_1", PaymentID: "pi_async_1",
			Currency: "EUR", AmountMinor: 2500, PaidAt: paidAt,
		}
		subStripe.sessions["cs_live_async_1"] = stripeplumbing.SetupSession{
			ID:     "cs_live_async_1",
			Mode:   "payment",
			Status: "complete",
			Live:   true,
			Metadata: map[string]string{
				stripemeta.KeyProduct: ProductID,
				stripemeta.KeyScope:   "testscope",
				"hosted_order":        "ord_async_1",
			},
		}

		// Completed while unpaid records OutcomeUnpaid and writes no purchase.
		res, err := disp.Dispatch(ctx, packWebhookEvent(t, "evt_async_completed", "checkout.session.completed", acct.ID, "cs_live_async_1", "ord_async_1", true))
		require.NoError(t, err)
		require.Equal(t, hostedfundingdal.OutcomeUnpaid, res.RecordOutcome)
		book, err := store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
		require.NoError(t, err)
		require.Empty(t, book)

		// async_payment_succeeded while still unpaid fails for retry.
		_, err = disp.Dispatch(ctx, packWebhookEvent(t, "evt_async_paid", "checkout.session.async_payment_succeeded", acct.ID, "cs_live_async_1", "ord_async_1", true))
		require.ErrorIs(t, err, stripeplumbing.ErrHostedCheckoutUnpaid)

		// Once settled, async_payment_succeeded grants the pack cleanly.
		verifyErr = nil
		res2, err := disp.Dispatch(ctx, packWebhookEvent(t, "evt_async_paid", "checkout.session.async_payment_succeeded", acct.ID, "cs_live_async_1", "ord_async_1", true))
		require.NoError(t, err)
		require.Equal(t, exactlyonce.OutcomeProcessed, res2.Outcome)
		book, err = store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
		require.NoError(t, err)
		require.Len(t, book, 1)
		require.Equal(t, "in_async_1", book[0].ID)
	})

	t.Run("coexists-with-g7-setup-session", func(t *testing.T) {
		var expectedPay stripeplumbing.TestHostedPayment
		verifier := stubPackCheckoutVerifier{
			payFn: func(_, _ string) (stripeplumbing.TestHostedPayment, error) {
				return expectedPay, nil
			},
		}
		db, store, product, funding, _, subStripe, disp, runner, queue, acct, now := newDualCheckoutRig(t, true, verifier)

		// 1. Start and complete a G7 setup-mode subscription checkout.
		offer, err := s.SelectOffer("weekly", "0")
		require.NoError(t, err)
		setupCheckout, err := product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
			SpaceID:     "space1",
			PayerUserID: "host1",
			Ref:         "subref_dual_1",
			RequestID:   "req_dual_1",
			Live:        false,
			Offer:       offer,
			Channel:     s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"},
			SuccessURL:  "https://qnastage.test/ok",
			CancelURL:   "https://qnastage.test/cancel",
		})
		require.NoError(t, err)

		setupRaw, err := json.Marshal(map[string]any{
			"id": setupCheckout.ID,
			"metadata": map[string]string{
				stripemeta.KeyProduct: ProductID,
				stripemeta.KeyScope:   "testscope",
				stripemeta.KeySpace:   "space1",
				stripemeta.KeyRef:     "subref_dual_1",
			},
		})
		require.NoError(t, err)
		subRes, err := disp.Dispatch(ctx, stripeevents.Event{
			ID: "evt_g7_setup_1", Type: "checkout.session.completed", Live: false, Created: now.Unix(), Object: setupRaw,
		})
		require.NoError(t, err)
		require.Equal(t, exactlyonce.OutcomeProcessed, subRes.Outcome)
		require.Equal(t, stripesubs.OutcomeStartQueued, subRes.RecordOutcome)
		var drained []exactlyonce.Result
		for {
			task, ok := queue.pop()
			if !ok {
				break
			}
			taskRes, err := runner.Run(ctx, task.Ref)
			require.NoError(t, err)
			drained = append(drained, taskRes)
		}
		require.Len(t, drained, 1)
		require.Equal(t, stripesubs.OutcomeCreated, drained[0].RecordOutcome)
		require.Len(t, subStripe.createdReqs, 1)

		// 2. Complete a G8 payment-mode pack checkout on the exact same Product + Dispatcher.
		paidAt := admitPack(t, funding, "ord_dual_pack", "cs_live_dual_pack")
		expectedPay = stripeplumbing.TestHostedPayment{
			OrderID: "ord_dual_pack", InvoiceID: "in_dual_pack", PaymentID: "pi_dual_pack",
			Currency: "EUR", AmountMinor: 2500, PaidAt: paidAt,
		}
		subStripe.sessions["cs_live_dual_pack"] = stripeplumbing.SetupSession{
			ID:     "cs_live_dual_pack",
			Mode:   "payment",
			Status: "complete",
			Live:   true,
			Metadata: map[string]string{
				stripemeta.KeyProduct: ProductID,
				stripemeta.KeyScope:   "testscope",
				"hosted_order":        "ord_dual_pack",
			},
		}

		packRes, err := disp.Dispatch(ctx, packWebhookEvent(t, "evt_g8_pack_1", "checkout.session.completed", acct.ID, "cs_live_dual_pack", "ord_dual_pack", true))
		require.NoError(t, err)
		require.Equal(t, exactlyonce.OutcomeProcessed, packRes.Outcome)

		// Verify BOTH the G7 subscription start and G8 pack landed cleanly.
		var subDoc dbo4qnastage.SubscriptionDbo
		require.NoError(t, db.Get(ctx, record.NewRecordWithData(subscriptionKey("space1", "subref_dual_1"), &subDoc)))
		require.Equal(t, "subref_dual_1", subDoc.StartRef)
		require.Equal(t, setupCheckout.ID, subDoc.SetupSessionID)
		require.Equal(t, "cus_space1", subDoc.CustomerID)

		book, err := store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
		require.NoError(t, err)
		require.Len(t, book, 1)
		require.Equal(t, "in_dual_pack", book[0].ID)
	})
}

func TestPackOnlyProductCheckoutSessionRoute(t *testing.T) {
	ctx := t.Context()
	for i, evType := range hostedfundingdal.CheckoutSessionEventTypes {
		t.Run(evType, func(t *testing.T) {
			orderID := fmt.Sprintf("ord_g8only_%d", i)
			sessionID := fmt.Sprintf("cs_live_g8only_%d", i)
			invoiceID := fmt.Sprintf("in_g8only_%d", i)
			piID := fmt.Sprintf("pi_g8only_%d", i)
			var expectedPay stripeplumbing.TestHostedPayment
			verifier := stubPackCheckoutVerifier{
				payFn: func(gotSess, gotOrder string) (stripeplumbing.TestHostedPayment, error) {
					require.Equal(t, sessionID, gotSess)
					require.Equal(t, orderID, gotOrder)
					return expectedPay, nil
				},
			}
			_, store, _, funding, _, _, disp, _, _, acct, _ := newDualCheckoutRig(t, false, verifier)

			paidAt := admitPack(t, funding, orderID, sessionID)
			expectedPay = stripeplumbing.TestHostedPayment{
				OrderID: orderID, InvoiceID: invoiceID, PaymentID: piID,
				Currency: "EUR", AmountMinor: 2500, PaidAt: paidAt,
			}

			res, err := disp.Dispatch(ctx, packWebhookEvent(t, fmt.Sprintf("evt_g8only_%d", i), evType, acct.ID, sessionID, orderID, true))
			require.NoError(t, err)
			require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)

			book, err := store.Read(ctx, s.Scope{SpaceID: "space1", PayerUserID: "host1"})
			require.NoError(t, err)
			require.Len(t, book, 1)
			require.Equal(t, invoiceID, book[0].ID)
		})
	}
}
