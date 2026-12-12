package purchase4qnastage

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	h "github.com/sneat-co/paymentus/backend/hostedteststore"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/stripeevents"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/paymentus/backend/wallettopup"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

type foundingCheckoutStub struct{}

func (foundingCheckoutStub) EnsureProductPayerCustomer(_ context.Context, _, _, space string) (string, error) {
	return "cus_" + space, nil
}

func (foundingCheckoutStub) CreateCheckoutSession(_ context.Context, req stripeplumbing.CheckoutSessionRequest) (stripeplumbing.CheckoutSession, error) {
	id := "cs_" + req.ClientReferenceID
	return stripeplumbing.CheckoutSession{ID: id, URL: "https://checkout.stripe.com/pay/" + id}, nil
}

func TestNewProductWithFoundingHooksAndCapabilitiesRegister(t *testing.T) {
	db := sneatcoretesting.NewInMemoryTestDB()
	now := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout:      foundingCheckoutStub{},
		DB:            db,
		Scope:         "test",
		SubWithdrawer: DiscountedSubWithdrawer{},
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: now,
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(t.Context(), db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, now()))

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_fm"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"u1": "personal1"}})
	require.NoError(t, err)
	q := &fakeTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: now})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := NewStore(db, &paymentPorts{at: now()}, now)
	require.NoError(t, err)

	moneyStripe := newFakeStripe()
	subStripe := newFakeSubStripe(now)
	prod, err := NewProduct(ProductConfig{
		Scope:       "test",
		Store:       store,
		GrantSource: &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:      mapOffers{},
		Stripe:      moneyStripe,
		Disputes:    moneyStripe,
		Founding:    fmSvc,
		Currencies:  []string{"EUR"},
		Subscriptions: &SubscriptionsConfig{
			Stripe:                func(bool) stripesubs.Stripe { return subStripe },
			StripeProductID:       "prod_sub",
			ProductScopedCustomer: true,
		},
		Now: now,
	})
	require.NoError(t, err)
	require.Equal(t, ProductID, prod.Capability.ID())
	require.NotNil(t, prod.Subs())

	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod.Capability))

	// Seed an EUR Founding membership, fund moneyStripe snapshot, and exercise CashOutAction through Product!
	res, err := fmSvc.StartCheckout(t.Context(), founding4qnastage.StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "personal1", PayingSpaceID: "personal1",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = fmSvc.SettleFoundingOrder(t.Context(), founding4qnastage.SettlementInput{
		SpaceID: "personal1", OrderID: res.Order.OrderID, PaymentID: "pi_intfm1",
		Currency: "EUR", AmountMinor: 25000, PaidAt: now(),
	})
	require.NoError(t, err)
	moneyStripe.payments["pi_intfm1"] = moneymodule.Payment{
		ID: "pi_intfm1", Captured: 25000, Currency: "EUR", CreatedAt: now(),
		Metadata: map[string]string{"entitlement_space": "personal1", "space": "personal1"},
	}

	// Without consent: refused with ErrConsentRequired.
	_, err = runner.RunAction(t.Context(), founding4qnastage.ActionCashOut(
		hashActionID("co", "noconsent"), "personal1", "EUR", false, 5000, false, "", "personal1", "u1",
	))
	require.ErrorIs(t, err, founding4qnastage.ErrConsentRequired)

	// With consent: accepted, debits wallet, opens G9 request & sets StatusSuspendedPendingRefund via Policy!
	_, err = runner.RunAction(t.Context(), founding4qnastage.ActionCashOut(
		hashActionID("co", "consent"), "personal1", "EUR", false, 5000, true, founding4qnastage.ReasonVoluntaryFounding, "personal1", "u1",
	))
	require.NoError(t, err)

	var sp dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("personal1"), &sp))
	}))
	require.NotNil(t, sp.Founding)
	require.Equal(t, founding4qnastage.StatusSuspendedPendingRefund, sp.Founding.Status)
}

func TestDiscountedSubWithdrawerTwoPhaseWithdrawals(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewInMemoryTestDB()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	subKeyDisc := subscriptionKey("bizspace", "subdisc1")
	subKeyReg := subscriptionKey("bizspace", "subreg1")
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, record.NewRecordWithData(subKeyDisc, &dbo4qnastage.SubscriptionDbo{
			StartRef:         "subdisc1",
			SubscriberUserID: "u1",
			Gate: &dbo4qnastage.SubscriptionGateDbo{
				PeriodStart:        now.Add(7 * 24 * time.Hour),
				RevisionSeq:        1,
				Approved:           true,
				FoundingDiscountBP: 5000,
			},
		})); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(subKeyReg, &dbo4qnastage.SubscriptionDbo{
			StartRef:         "subreg1",
			SubscriberUserID: "u1",
			Gate: &dbo4qnastage.SubscriptionGateDbo{
				PeriodStart:        now.Add(7 * 24 * time.Hour),
				RevisionSeq:        1,
				Approved:           true,
				FoundingDiscountBP: 0,
			},
		}))
	}))

	var w DiscountedSubWithdrawer
	var loaded any
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		loaded, err = w.LoadDiscountedApprovalsTx(ctx, tx, "bizspace")
		return err
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return w.ApplyDiscountedApprovalsTx(ctx, tx, loaded)
	}))

	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var disc, reg dbo4qnastage.SubscriptionDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(subKeyDisc, &disc)))
		require.False(t, disc.Gate.Approved)
		require.Equal(t, int64(2), disc.Gate.RevisionSeq)

		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(subKeyReg, &reg)))
		require.True(t, reg.Gate.Approved)
		require.Equal(t, int64(1), reg.Gate.RevisionSeq)
		return nil
	}))
}

type fakeSessionReader struct {
	sessions map[string]stripeplumbing.RetrievedSession
}

func (f fakeSessionReader) GetCheckoutSession(_ context.Context, id string) (stripeplumbing.RetrievedSession, error) {
	return f.sessions[id], nil
}

func TestFoundingWebhookCheckoutSettlementAndPendingShows(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	now := func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout: foundingCheckoutStub{},
		DB:       db,
		Scope:    "test",
		Live:     true,
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: now,
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(ctx, db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, now()))

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_fm_wh"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"uwh": "perswh"}})
	require.NoError(t, err)
	q := &fakeTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: now})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := NewStore(db, &paymentPorts{at: now()}, now)
	require.NoError(t, err)

	// Verify Store.HasPendingShows reflects Reserved > 0.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(purchaseKey("perswh", "p_res"), &dbo4qnastage.PurchaseDbo{
			Reserved: 1,
		}))
	}))
	var pending bool
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		pending, err = store.HasPendingShows(ctx, tx, "perswh")
		return err
	}))
	require.True(t, pending)

	res, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "uwh", SpaceID: "perswh", PayingSpaceID: "perswh",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)

	amt := int64(25000)
	live := true
	sessions := fakeSessionReader{
		sessions: map[string]stripeplumbing.RetrievedSession{
			res.CheckoutSessionID: {
				ID:            res.CheckoutSessionID,
				Mode:          "payment",
				Currency:      "eur",
				PaymentStatus: "paid",
				PaymentIntent: "pi_fmwh1",
				AmountTotal:   &amt,
				Livemode:      &live,
				Metadata: map[string]string{
					"entitlement_space": "perswh",
					"founding_order":    res.Order.OrderID,
				},
			},
		},
	}

	moneyStripe := newFakeStripe()
	subStripe := newFakeSubStripe(now)
	subStripe.sessions[res.CheckoutSessionID] = stripeplumbing.SetupSession{
		ID:     res.CheckoutSessionID,
		Mode:   "payment",
		Status: "complete",
		Live:   true,
		Metadata: map[string]string{
			stripemeta.KeyProduct: ProductID,
			stripemeta.KeyScope:   "test",
			"entitlement_space":   "perswh",
			"founding_order":      res.Order.OrderID,
		},
	}
	prod, err := NewProduct(ProductConfig{
		Scope:            "test",
		Store:            store,
		GrantSource:      &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:           mapOffers{},
		Stripe:           moneyStripe,
		Disputes:         moneyStripe,
		Founding:         fmSvc,
		FoundingSessions: sessions,
		Currencies:       []string{"EUR"},
		Subscriptions: &SubscriptionsConfig{
			Stripe:                func(bool) stripesubs.Stripe { return subStripe },
			StripeProductID:       "prod_sub",
			ProductScopedCustomer: true,
		},
		Now: now,
	})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prod.Capability))
	disp, err := stripeevents.New(stripeevents.Config{DB: db, Registry: reg, Scope: "test", Tasks: q, Now: now})
	require.NoError(t, err)

	rawObj, err := json.Marshal(map[string]any{
		"id": res.CheckoutSessionID,
		"metadata": map[string]string{
			stripemeta.KeyProduct: ProductID,
			stripemeta.KeyScope:   "test",
			"entitlement_space":   "perswh",
			"founding_order":      res.Order.OrderID,
		},
	})
	require.NoError(t, err)
	dispatchRes, err := disp.Dispatch(ctx, stripeevents.Event{
		ID:      "evt_fm_1",
		Type:    "checkout.session.completed",
		Live:    true,
		Created: now().Unix(),
		Account: acct.ID,
		Object:  rawObj,
	})
	require.NoError(t, err)
	require.Equal(t, exactlyonce.OutcomeProcessed, dispatchRes.Outcome)

	var sp dbo4qnastage.SpaceDbo
	var card wallets.BalanceCard
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("perswh"), &sp)); err != nil {
			return err
		}
		card, err = wallets.BalanceTx(ctx, tx, "perswh", ProductID, "EUR")
		return err
	}))
	require.NotNil(t, sp.Founding)
	require.Equal(t, founding4qnastage.StatusActive, sp.Founding.Status)
	require.Equal(t, int64(25000), card.Balance)
}

type mockSessionReader map[string]stripeplumbing.RetrievedSession

func (m mockSessionReader) GetCheckoutSession(_ context.Context, id string) (stripeplumbing.RetrievedSession, error) {
	if sess, ok := m[id]; ok {
		return sess, nil
	}
	return stripeplumbing.RetrievedSession{ID: id, Status: "open"}, nil
}

type topUpFakeStripe struct {
	*fakeStripe
}

func (topUpFakeStripe) ReadSession(context.Context, string, string, bool) (stripeplumbing.RetrievedSession, error) {
	return stripeplumbing.RetrievedSession{}, nil
}

func TestFoundingBatchCashOutExpiryAndLateSoldOut(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewInMemoryTestDB()
	nowTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return nowTime }
	q := &fakeTaskQueue{}

	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout: foundingCheckoutStub{},
		DB:       db,
		Scope:    "test",
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: now,
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(ctx, db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, now()))

	acct := h.Account{Mode: stripeplumbing.ServiceModeLive, ID: "acct_q_g3"}
	noLegacy := hostedfundingdal.LegacyGuards{
		Claim: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string) error { return nil },
		Unresolved: func(context.Context, dal.ReadTransaction, stripeplumbing.ServiceMode, string, string) error {
			return nil
		},
	}
	hostedStore, err := hostedfundingdal.New(db, h.StoreBinding{Account: acct, StoreID: db.ID()}, testIdentity{}, noLegacy, &fakeSpaces{spaces: map[string]string{"u1": "pers1"}})
	require.NoError(t, err)
	db = hostedStore.Database()
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: now})
	require.NoError(t, err)
	granter, err := hostedfundingdal.NewPackGranter(runner, ProductID)
	require.NoError(t, err)
	funding, err := h.NewLivePackFunding(h.Scope{Account: acct, ProductID: ProductID}, hostedStore, granter)
	require.NoError(t, err)
	store, err := NewStore(db, &paymentPorts{at: now()}, now)
	require.NoError(t, err)
	moneyStripe := newFakeStripe()

	// 1. Expired checkout reservation is released cleanly via ScheduleExpiryAction -> ExpireOrderTask (G3-02).
	res, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "uexp", SpaceID: "spexp", PayingSpaceID: "persexp", CampaignID: founding4qnastage.DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE", SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	lateTotal := int64(27500)
	sessMap := mockSessionReader{
		"cs_exp_1": {ID: "cs_exp_1", Status: "expired"},
		"cs_late":  {ID: "cs_late", Status: "complete", PaymentStatus: "paid", PaymentIntent: "pi_lateusd", AmountTotal: &lateTotal, Currency: "usd"},
	}
	topUpMod, err := wallettopup.New(wallettopup.Config{
		Scope:    "test",
		Stripe:   topUpFakeStripe{moneyStripe},
		Disputes: moneyStripe,
		Now:      now,
	})
	require.NoError(t, err)
	prod, err := NewProduct(ProductConfig{
		Scope:            "test",
		Store:            store,
		GrantSource:      &hostedfundingdal.GrantSource{Store: hostedStore, Authority: funding},
		Offers:           mapOffers{},
		Stripe:           moneyStripe,
		Disputes:         moneyStripe,
		Founding:         fmSvc,
		FoundingSessions: sessMap,
		TopUps:           topUpMod.Money(),
		Currencies:       []string{"EUR"},
		Now:              now,
	})
	require.NoError(t, err)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: stripeevents.NewRegistry(), Runner: runner}, prod.Capability))

	nowTime = nowTime.Add(45 * time.Minute)
	_, err = runner.RunAction(ctx, founding4qnastage.ScheduleExpiryAction("spexp", res.Order.OrderID, res.Order.ExpiresAt))
	require.NoError(t, err)
	for {
		task, ok := q.pop()
		if !ok {
			break
		}
		_, err = runner.Run(ctx, task.Ref)
		require.NoError(t, err)
	}
	var expOrder dbo4qnastage.FoundingOrderDbo
	var td dbo4qnastage.FoundingTierDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("spexp", res.Order.OrderID), &expOrder)); err != nil {
			return err
		}
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(founding4qnastage.DefaultCampaignID, "backer"), &td))
	}))
	require.Equal(t, founding4qnastage.OrderExpired, expOrder.Status)
	require.Equal(t, 0, td.Reserved)

	// 2. Late-sold-out USD order is recognized by OriginLegs (G3-05).
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey("splate", "ord_late_usd"), &dbo4qnastage.FoundingOrderDbo{
			OrderID: "ord_late_usd", CampaignID: founding4qnastage.DefaultCampaignID, Tier: "backer",
			PayingSpaceID: "perslate", PayerUID: "ulate",
			AmountMinor: 27500, Currency: "USD", PaymentIntentID: "pi_lateusd",
			Status: founding4qnastage.OrderLateSoldOut, CreatedAt: nowTime, ExpiresAt: nowTime.Add(time.Hour),
		}))
	}))
	var lateOrigin moneymodule.Origin
	var lateFound bool
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var lerr error
		lateOrigin, lateFound, lerr = founding4qnastage.OriginLegs(ctx, tx, "splate", moneymodule.Payment{
			ID: "pi_lateusd", Captured: 27500, Currency: "USD",
			Metadata: map[string]string{"entitlement_space": "splate", "founding_order": "ord_late_usd"},
		})
		return lerr
	}))
	require.True(t, lateFound)
	require.Empty(t, lateOrigin.Legs)
	require.Equal(t, "perslate", lateOrigin.Header.SpaceID)

	// 3. Batch cash-out across [topup, founding] runs compositeBatchPolicyHook -> suspended_pending_refund (G3-01).
	nowTime = nowTime.Add(time.Minute)
	coRes, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "ubatch", SpaceID: "spbatch", PayingSpaceID: "persbatch", CampaignID: founding4qnastage.DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE", SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	_, err = fmSvc.SettleFoundingOrder(ctx, founding4qnastage.SettlementInput{
		SpaceID: "spbatch", OrderID: coRes.Order.OrderID,
		PaymentID: "pi_batchfm", AmountMinor: 25000, Currency: "EUR", PaidAt: nowTime,
	})
	require.NoError(t, err)
	moneyStripe.mu.Lock()
	moneyStripe.payments["pi_batchfm"] = moneymodule.Payment{
		ID: "pi_batchfm", Captured: 25000, Currency: "EUR", CreatedAt: nowTime, LatestCharge: "ch_b",
		Metadata: map[string]string{stripemeta.KeyProduct: ProductID, stripemeta.KeyScope: "test", "paying_space": "persbatch", "entitlement_space": "spbatch", "founding_order": coRes.Order.OrderID},
	}
	moneyStripe.mu.Unlock()
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, terr := wallets.TopUpTx(ctx, tx, wallets.TopUpRequest{
			SpaceID: "persbatch", Actor: wallets.System("test"), Product: ProductID, Currency: "EUR",
			AmountMinor: 5000, ChargeID: "pi_batchtop", PaymentMode: wallets.PaymentModeTest,
		})
		return terr
	}))
	moneyStripe.mu.Lock()
	moneyStripe.payments["pi_batchtop"] = moneymodule.Payment{
		ID: "pi_batchtop", Captured: 5000, Currency: "EUR", CreatedAt: nowTime, LatestCharge: "ch_b2",
		Metadata: map[string]string{
			stripemeta.KeyProduct:       wallettopup.Product,
			stripemeta.KeyScope:         "test",
			stripemeta.KeySpace:         "persbatch",
			stripemeta.KeyWalletProduct: ProductID,
		},
	}
	moneyStripe.mu.Unlock()
	_, err = runner.RunAction(ctx, founding4qnastage.ActionCashOut(
		founding4qnastage.HashActionID("co", "batch"), "persbatch", "EUR", false, 10000, true, founding4qnastage.ReasonVoluntaryFounding, "spbatch", "ubatch",
	))
	require.NoError(t, err)
	var spBatch dbo4qnastage.SpaceDbo
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("spbatch"), &spBatch))
	}))
	require.Equal(t, founding4qnastage.StatusSuspendedPendingRefund, spBatch.Founding.Status)
}

func TestFoundingDiscountedSubscriptionCheckoutAndRenewal(t *testing.T) {
	ctx := t.Context()
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	r := newSubRig(t, nil, "prod_qnastage_sub")
	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout:      foundingCheckoutStub{},
		DB:            r.db,
		Scope:         "testscope",
		SubWithdrawer: DiscountedSubWithdrawer{},
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(ctx, r.db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, r.now))

	// Rebuild product with Founding service attached while sharing r.db, r.runner, r.subStripe.
	r.product, err = NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       r.store,
		GrantSource: r.product.cfg.GrantSource,
		Offers:      mapOffers{},
		Stripe:      r.moneyStripe,
		Disputes:    r.moneyStripe,
		Founding:    fmSvc,
		Subscriptions: &SubscriptionsConfig{
			Stripe:          func(bool) stripesubs.Stripe { return r.subStripe },
			StripeProductID: "prod_qnastage_sub",
		},
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	r.runner, err = exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: r.db, Tasks: r.queue, Now: func() time.Time { return r.now }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: r.runner}, r.product.Capability))
	r.disp, err = stripeevents.New(stripeevents.Config{DB: r.db, Registry: reg, Scope: "testscope", Tasks: r.queue, Now: func() time.Time { return r.now }})
	require.NoError(t, err)

	// Activate Champion (50% lifetime discount) on space "hostsubfm".
	coRes, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "host1", SpaceID: "hostsubfm", PayingSpaceID: "personalhost1",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "champion", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	_, err = fmSvc.SettleFoundingOrder(ctx, founding4qnastage.SettlementInput{
		SpaceID: "hostsubfm", OrderID: coRes.Order.OrderID,
		PaymentID:   "pi_champsub",
		AmountMinor: 100000, Currency: "EUR", PaidAt: r.now,
	})
	require.NoError(t, err)

	soloWeekly, err := s.VersionedOffer(s.OfferSoloV1, "weekly")
	require.NoError(t, err)
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCbbbbbbbbbbbbbbbbbbbbbb"}
	req := SubscriptionCheckoutRequest{
		SpaceID: "hostsubfm", PayerUserID: "host1", Ref: "subfm1", RequestID: "req_fm_sub_1", Live: false,
		Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	}
	sess, err := r.product.StartSubscriptionCheckout(ctx, req)
	require.NoError(t, err)
	require.Contains(t, sess.URL, "https://checkout.stripe.com/c/setup/")
	// Idempotent replay succeeds cleanly.
	_, err = r.product.StartSubscriptionCheckout(ctx, req)
	require.NoError(t, err)

	sub := r.readSub("hostsubfm", "subfm1")
	require.Equal(t, 5000, sub.FoundingDiscountBP)
	require.Equal(t, 4200, sub.PaidCents)
	var sp dbo4qnastage.SpaceDbo
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("hostsubfm"), &sp))
	}))
	require.Empty(t, sp.Founding.ActiveDiscountedPeriodKeys, "setup checkout alone must not consume a concurrent period slot")

	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostsubfm", "ref": "subfm1"},
	})
	created := r.drain()
	require.Len(t, created, 1)
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("hostsubfm"), &sp))
	}))
	require.Contains(t, sp.Founding.ActiveDiscountedPeriodKeys, "hostsubfm/subfm1")
	require.Len(t, r.subStripe.createdReqs, 1)
	require.Equal(t, int64(2100), r.subStripe.createdReqs[0].Price.UnitAmount)
	var subID string
	var subObj stripeplumbing.GatedSubscription
	for id, g := range r.subStripe.subs {
		subID, subObj = id, g
		break
	}
	require.NotEmpty(t, subID)
	p1Start := subObj.CurrentPeriodStart
	p1End := subObj.CurrentPeriodEnd
	r.now = p1Start.Add(time.Second)
	res := r.dispatch("customer.subscription.created", map[string]any{
		"id": subID, "object": "subscription",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostsubfm", "ref": "subfm1"},
	})
	require.Equal(t, exactlyonce.OutcomeProcessed, res.Outcome)

	r.now = p1Start.Add(2 * time.Second)
	r.subStripe.mu.Lock()
	r.subStripe.invoices["in_fm_1"] = stripeplumbing.SubscriptionInvoice{
		ID: "in_fm_1", Customer: subObj.Customer, Subscription: subID, Status: "paid",
		BillingReason: "subscription_create", Currency: "EUR", AmountPaid: 2100, PaymentIntent: "pi_fmsub1",
		PeriodStart: p1Start, PeriodEnd: p1End,
	}
	r.subStripe.mu.Unlock()
	r.dispatch("invoice.paid", map[string]any{
		"id": "in_fm_1", "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID, "metadata": subObj.Metadata}},
	})
	lot := r.readPurchase("hostsubfm", "in_fm_1")
	require.Equal(t, 2100, lot.PaidCents)
	require.Equal(t, 2100, lot.DiscountCents)
	require.Equal(t, s.DiscountCodeFounding, lot.DiscountCode)

	r.now = p1End.Add(-6 * time.Hour)
	appRes, err := r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_fm_p2_0001", SpaceID: "hostsubfm", PayerUserID: "host1", Ref: "subfm1", PeriodStart: p1End, Offer: soloWeekly,
	})
	require.NoError(t, err)
	require.Equal(t, stripesubs.OutcomeRenewalQueued, appRes.RecordOutcome)
	ext := r.drain()
	require.Len(t, ext, 1)
	require.Equal(t, stripesubs.OutcomeExtended, ext[0].RecordOutcome)
	require.Equal(t, 5000, r.readSub("hostsubfm", "subfm1").Gate.FoundingDiscountBP)

	// G3-05: Ending a discounted subscription releases its periodKey from ActiveDiscountedPeriodKeys.
	r.now = r.now.Add(time.Minute)
	r.dispatch("customer.subscription.deleted", map[string]any{
		"id": subID, "object": "subscription", "status": "canceled",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostsubfm", "ref": "subfm1"},
	})
	var spAfterEnd dbo4qnastage.SpaceDbo
	require.NoError(t, r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("hostsubfm"), &spAfterEnd))
	}))
	require.NotContains(t, spAfterEnd.Founding.ActiveDiscountedPeriodKeys, "hostsubfm/subfm1")

	// G3-05: Catalog-only Subscriptions config (StripeProductID == "") falls back to hp.ProductID on discounted checkout.
	cat, err := s.NewSubscriptionCatalog(map[string]cp.HostedPrice{
		"qnastage_solo_weekly_v1": {
			ID: "price_cat_solo_w", LookupKey: "qnastage_solo_weekly_v1", ProductID: "prod_cat_sub",
			ProductMarker: ProductID, Currency: "EUR", AmountMinor: 4200, Interval: "week", Count: 4,
		},
	})
	require.NoError(t, err)
	catProd, err := NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       r.store,
		GrantSource: r.product.cfg.GrantSource,
		Offers:      mapOffers{},
		Stripe:      r.moneyStripe,
		Disputes:    r.moneyStripe,
		Founding:    fmSvc,
		Subscriptions: &SubscriptionsConfig{
			Stripe:  func(bool) stripesubs.Stripe { return r.subStripe },
			Catalog: cat,
		},
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	_, err = catProd.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "hostsubfm", PayerUserID: "host1", Ref: "subfm2", RequestID: "req_fm_sub_cat", Live: false,
		Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/cancel",
	})
	require.NoError(t, err)
	catSub := r.readSub("hostsubfm", "subfm2")
	require.Empty(t, catSub.PriceID)
	require.Equal(t, "prod_cat_sub", catSub.StripeProductID)
	require.Equal(t, 5000, catSub.FoundingDiscountBP)
}

func TestFoundingSubscriptionLifecycleRemediations(t *testing.T) {
	ctx := t.Context()
	require.NoError(t, cp.RegisterWalletProducts(cp.WalletProductSpec{Product: ProductID, Currencies: []string{"EUR"}, TopUpAllowed: true}))
	r := newSubRig(t, nil, "prod_qnastage_sub")
	fmSvc, err := founding4qnastage.NewService(founding4qnastage.ServiceConfig{
		Checkout:      foundingCheckoutStub{},
		DB:            r.db,
		Scope:         "testscope",
		SubWithdrawer: DiscountedSubWithdrawer{},
		SpaceOwners: founding4qnastage.SpaceOwnerFunc(func(context.Context, string, coretypes.SpaceID) (bool, error) {
			return true, nil
		}),
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	require.NoError(t, founding4qnastage.InitCampaign(ctx, r.db, s.DefaultFoundingOffer(), founding4qnastage.CampaignActive, r.now))

	r.product, err = NewProduct(ProductConfig{
		Scope:       "testscope",
		Store:       r.store,
		GrantSource: r.product.cfg.GrantSource,
		Offers:      mapOffers{},
		Stripe:      r.moneyStripe,
		Disputes:    r.moneyStripe,
		Founding:    fmSvc,
		Subscriptions: &SubscriptionsConfig{
			Stripe:          func(bool) stripesubs.Stripe { return r.subStripe },
			StripeProductID: "prod_qnastage_sub",
		},
		Now: func() time.Time { return r.now },
	})
	require.NoError(t, err)
	r.runner, err = exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: r.db, Tasks: r.queue, Now: func() time.Time { return r.now }})
	require.NoError(t, err)
	reg := stripeevents.NewRegistry()
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: r.runner}, r.product.Capability))
	r.disp, err = stripeevents.New(stripeevents.Config{DB: r.db, Registry: reg, Scope: "testscope", Tasks: r.queue, Now: func() time.Time { return r.now }})
	require.NoError(t, err)

	// Activate Champion on personalSub1 (payer hostSub1).
	coRes, err := fmSvc.StartCheckout(ctx, founding4qnastage.StartCheckoutRequest{
		PayerUID: "hostSub1", SpaceID: "personalSub1", PayingSpaceID: "personalSub1",
		CampaignID: founding4qnastage.DefaultCampaignID, Tier: "champion", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	_, err = fmSvc.SettleFoundingOrder(ctx, founding4qnastage.SettlementInput{
		SpaceID: "personalSub1", OrderID: coRes.Order.OrderID, PaymentID: "pi_subfm1",
		AmountMinor: 100000, Currency: "EUR", PaidAt: r.now,
	})
	require.NoError(t, err)

	soloWeekly, err := s.VersionedOffer(s.OfferSoloV1, "weekly")
	require.NoError(t, err)
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCcccccccccccccccccccccc"}

	// FM-G3-NEW-08 (1): Two abandoned setup checkouts must NOT consume ActiveDiscountedPeriodKeys slots.
	for i, ref := range []string{"ab1", "ab2"} {
		_, err = r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
			SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: ref, RequestID: "req_ab_" + string(rune('1'+i)),
			Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/c",
		})
		require.NoError(t, err)
	}
	// Third checkout completes SaveCard -> records "bizSub1/ok1" once completed.
	sess1, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: "ok1", RequestID: "req_ok_1",
		Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/c",
	})
	require.NoError(t, err)
	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess1.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "bizSub1", "ref": "ok1"},
	})
	r.drain()
	var subObj stripeplumbing.GatedSubscription
	for _, g := range r.subStripe.subs {
		if g.Metadata["ref"] == "ok1" {
			subObj = g
			break
		}
	}
	r.dispatch("customer.subscription.created", map[string]any{
		"id": subObj.ID, "object": "subscription", "metadata": subObj.Metadata,
	})

	// Approve a discounted renewal on bizSub1, then also verify 2nd period ("ok2") works and 3rd ("ok3") hits cap.
	sess2, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: "ok2", RequestID: "req_ok_2",
		Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/c",
	})
	require.NoError(t, err)
	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess2.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "bizSub1", "ref": "ok2"},
	})
	r.drain()

	_, err = r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: "ok3", RequestID: "req_ok_3",
		Offer: soloWeekly, Channel: ch, SuccessURL: "https://qnastage.tv/ok", CancelURL: "https://qnastage.tv/c",
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// Approve renewal on ok1 (which keeps bizSub1/ok1 in ActiveDiscountedPeriodKeys) so gate.Approved == true.
	r.now = subObj.CurrentPeriodEnd.Add(-6 * time.Hour)
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_cross_1", SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: "ok1",
		PeriodStart: subObj.CurrentPeriodEnd, Offer: soloWeekly,
	})
	require.NoError(t, err)
	require.True(t, r.readSub("bizSub1", "ok1").Gate.Approved)

	// Renewal for a 3rd distinct subscription while 2 slots are active must hit s.ErrConflict (mapped ErrConcurrentPeriodCap).
	_, err = r.product.ApproveSubscriptionRenewal(ctx, r.runner, ApproveRenewalRequest{
		ActionID: "approve_cross_cap", SpaceID: "bizSub1", PayerUserID: "hostSub1", Ref: "ab1",
		PeriodStart: subObj.CurrentPeriodEnd, Offer: soloWeekly,
	})
	require.ErrorIs(t, err, s.ErrConflict)

	// FM-G3-NEW-08 (3): DiscountedSubWithdrawer scanning personalSub1 withdraws cross-space approval on bizSub1/ok1!
	w := DiscountedSubWithdrawer{}
	require.NoError(t, r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		st, err := w.LoadDiscountedApprovalsTx(ctx, tx, "personalSub1")
		if err != nil {
			return err
		}
		return w.ApplyDiscountedApprovalsTx(ctx, tx, st)
	}))
	require.False(t, r.readSub("bizSub1", "ok1").Gate.Approved)
}

func TestPurchaseDboCurrencyAndUSDSaveUpdateCard(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	usdOffer, err := s.VersionedOfferInCurrency(s.OfferSoloV1, "weekly", "USD")
	require.NoError(t, err)
	usdPurchase := s.Purchase{
		ID:        "in_usd_1",
		OrderID:   "subusd1",
		PaymentID: "pi_usd_1",
		Scope:     s.Scope{SpaceID: "sp_usd", PayerUserID: "u_usd"},
		Offer:     usdOffer,
		PaidAt:    now,
		Start:     now,
		End:       now.Add(28 * 24 * time.Hour),
		Revision:  1,
	}
	dbo := fromPurchase(usdPurchase)
	require.Equal(t, "USD", dbo.Currency)
	roundTrip, err := toPurchase("sp_usd", "in_usd_1", dbo)
	require.NoError(t, err)
	require.Equal(t, "USD", roundTrip.Offer.Currency)
	require.Equal(t, "USD", roundTrip.Offer.EffectiveCurrency())

	// Legacy empty Currency preserves EUR default via EffectiveCurrency.
	eurOffer, err := s.VersionedOffer(s.OfferSoloV1, "weekly")
	require.NoError(t, err)
	eurPurchase := usdPurchase
	eurPurchase.Offer = eurOffer
	dboLegacy := fromPurchase(eurPurchase)
	dboLegacy.Currency = ""
	rtLegacy, err := toPurchase("sp_usd", "in_usd_1", dboLegacy)
	require.NoError(t, err)
	require.Empty(t, rtLegacy.Offer.Currency)
	require.Equal(t, "EUR", rtLegacy.Offer.EffectiveCurrency())

	// StartSubscriptionCheckout & UpdateSubscriptionCard propagate subCurrency ("USD").
	ctx := t.Context()
	r := newSubRig(t, nil, "prod_qnastage_usd")
	ch := s.RenewalReference{Platform: "youtube", ChannelID: "UCdddddddddddddddddddddd"}
	sess, err := r.product.StartSubscriptionCheckout(ctx, SubscriptionCheckoutRequest{
		SpaceID: "hostusd", PayerUserID: "host1", Ref: "subusd1", RequestID: "req_usd_1",
		Offer: usdOffer, Channel: ch, SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/c",
	})
	require.NoError(t, err)
	require.Len(t, r.subStripe.setupReqs, 1)
	require.Equal(t, "USD", r.subStripe.setupReqs[0].Currency)

	r.dispatch("checkout.session.completed", map[string]any{
		"id": sess.ID, "object": "checkout.session", "mode": "setup",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostusd", "ref": "subusd1"},
	})
	r.drain()
	var subID string
	for id, g := range r.subStripe.subs {
		if g.Metadata["ref"] == "subusd1" {
			subID = id
			break
		}
	}
	require.NotEmpty(t, subID)
	r.dispatch("customer.subscription.created", map[string]any{
		"id": subID, "object": "subscription",
		"metadata": map[string]string{"product": ProductID, "scope": "testscope", "space": "hostusd", "ref": "subusd1"},
	})
	upd, err := r.product.UpdateSubscriptionCard(ctx, "hostusd", "host1", "subusd1", "req_usd_upd", "https://askstage.tv/ok", "https://askstage.tv/c")
	require.NoError(t, err)
	require.NotEmpty(t, upd.ID)
	require.Len(t, r.subStripe.setupReqs, 2)
	require.Equal(t, "USD", r.subStripe.setupReqs[1].Currency)
}
