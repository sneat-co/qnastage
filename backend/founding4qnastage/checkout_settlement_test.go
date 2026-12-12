package founding4qnastage

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/stretchr/testify/require"
)

func TestCheckoutReserveExpireLateSoldOutAndUpgrades(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	owners.grant("u1", "sp1")
	owners.grant("u1", "personal1")
	owners.grant("u2", "sp2")
	owners.grant("u2", "personal2")

	co := &fakeCheckoutClient{}
	sched := &fakeScheduler{}
	svc, err := NewService(ServiceConfig{
		DB:                db,
		Scope:             "test",
		Live:              false,
		SpaceOwners:       owners,
		Checkout:          co,
		Scheduler:         sched,
		FingerprintSecret: []byte("secret-key-32-bytes-minimum-test"),
		StripeProducts: StripeProductCatalog{
			EURProductID: "prod_fm_eur",
			USDProductID: "prod_fm_usd",
		},
		Now: clk.Now,
	})
	require.NoError(t, err)

	offer := s.DefaultFoundingOffer()
	// Set champion allocation to 1 to test last-place concurrency & late-settlement protection.
	for i := range offer.Tiers {
		if offer.Tiers[i].ID == "champion" {
			offer.Tiers[i].InitialAllocation = 1
		}
	}
	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, clk.Now()))

	// Billing country currency lock rejects explicit EUR override for US customer.
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "champion",
		BillingCountry: "US", Currency: "EUR",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrCurrencyMismatch)

	// Start u1 checkout for last Champion place in USD.
	res1, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "champion",
		BillingCountry: "US",
		SuccessURL:     "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
		CombinedPlan: &FoundingCombinedPlan{OfferVersion: s.OfferStudioV1, Plan: "weekly"},
	})
	require.NoError(t, err)
	require.Equal(t, "USD", res1.Order.Currency)
	require.Equal(t, int64(110000), res1.Order.AmountMinor)
	require.Equal(t, int64(100000), res1.Order.EurEquivalentCents)
	require.NotEmpty(t, res1.CheckoutSessionID)
	require.Len(t, sched.expiries, 1)
	require.Equal(t, "off_session", co.sessions[0].SetupFutureUsage)
	require.Equal(t, []string{"card"}, co.sessions[0].PaymentMethodTypes)
	require.Equal(t, "prod_fm_usd", co.sessions[0].ProviderProductID)

	// Second user u2 cannot reserve Champion while u1 holds the last place.
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u2", SpaceID: "sp2", PayingSpaceID: "personal2",
		CampaignID: DefaultCampaignID, Tier: "champion", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrTierSoldOut)

	// Advance past 32-minute ReservationTTL and expire u1's unpaid reservation.
	clk.Advance(33 * time.Minute)
	expired, err := svc.ExpireOrder(ctx, "sp1", res1.Order.OrderID)
	require.NoError(t, err)
	require.True(t, expired)

	// Now u2 reserves and settles the last Champion place!
	res2, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u2", SpaceID: "sp2", PayingSpaceID: "personal2",
		CampaignID: DefaultCampaignID, Tier: "champion", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	set2, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp2", OrderID: res2.Order.OrderID, PaymentID: "pi_champ2",
		Currency: "EUR", AmountMinor: 100000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleActivated, set2.Outcome)

	// Idempotent replay of u2 settlement returns SettleAlreadySettled.
	set2Replay, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp2", OrderID: res2.Order.OrderID, PaymentID: "pi_champ2",
		Currency: "EUR", AmountMinor: 100000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleAlreadySettled, set2Replay.Outcome)

	// Late settlement for expired u1 triggers SettleLateSoldOut + ReasonLateSoldOut auto-refund action!
	lateRes, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: res1.Order.OrderID, PaymentID: "pi_champ1late",
		Currency: "USD", AmountMinor: 110000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleLateSoldOut, lateRes.Outcome)
	require.NotNil(t, lateRes.LateRefundRequest)
	require.Equal(t, ReasonLateSoldOut, lateRes.LateRefundRequest.Refs["reason"])

	// u1 was NOT granted membership; starts Backer in EUR, settles, then upgrades to Believer (+€250 delta).
	resBacker, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "DE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	setBacker, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: resBacker.Order.OrderID, PaymentID: "pi_backer1",
		Currency: "EUR", AmountMinor: 25000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleActivated, setBacker.Outcome)

	// Cross-currency upgrade USD refuses; downgrade refuses; EUR upgrade to Believer charges exact €250 delta!
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "believer", BillingCountry: "US", Upgrade: true,
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrUpgradeInvalid)

	resUp, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "believer", BillingCountry: "DE", Upgrade: true,
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	require.Equal(t, "backer", resUp.Order.UpgradeFromTier)
	require.Equal(t, int64(25000), resUp.Order.AmountMinor)

	setUp, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: resUp.Order.OrderID, PaymentID: "pi_upgrade1",
		Currency: "EUR", AmountMinor: 25000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleUpgraded, setUp.Outcome)

	// Verify wallet balance in personal1 = €500 and space membership = Believer 30% with both PIs.
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		pos, err := wallets.CashPositionTx(ctx, tx, "personal1", ProductID, "EUR")
		require.NoError(t, err)
		require.Equal(t, int64(50000), pos.Balance)

		var sp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("sp1"), &sp)))
		require.NotNil(t, sp.Founding)
		require.Equal(t, "believer", sp.Founding.Tier)
		require.Equal(t, 3000, sp.Founding.DiscountBP)
		require.Equal(t, "pi_backer1", sp.Founding.InitialPaymentIntentID)
		require.Equal(t, []string{"pi_upgrade1"}, sp.Founding.UpgradePaymentIntentIDs)
		return nil
	})
	require.NoError(t, err)

	// Campaign milestone progress reached €150,000 (€1,000 + €250 + €250 -> 150,000 cents), campaign still active.
	sum, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, int64(150000), sum.NetProgressEurCents)
	require.Equal(t, CampaignActive, sum.Status)
}

func TestLiveUSDGatingVelocityCapRejoinBanAndReferralHold(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	owners.grant("u1", "sp1")
	owners.grant("u1", "personal1")

	liveSvc, err := NewService(ServiceConfig{
		DB: db, Scope: "prod", Live: true, SpaceOwners: owners, Checkout: &fakeCheckoutClient{},
		StripeProducts: StripeProductCatalog{AllowLiveUSD: false},
		Now:            clk.Now,
	})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	// LIVE USD refused while AllowLiveUSD=false.
	_, err = liveSvc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrLiveUSDDisabled)

	// Velocity limit caps active holds per user/hour at 3.
	svc, err := NewService(ServiceConfig{
		DB: db, Scope: "test", SpaceOwners: owners, Checkout: &fakeCheckoutClient{},
		FingerprintSecret: []byte("secret-key-32-bytes-minimum-test"),
		Now:               clk.Now,
	})
	require.NoError(t, err)
	for i := 0; i < MaxActiveHoldsPerUserHour; i++ {
		_, err := svc.StartCheckout(ctx, StartCheckoutRequest{
			PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
			CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
			SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
		})
		require.NoError(t, err)
	}
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrVelocityLimit)

	// Settle first order and test 6% / 120d Founding referral commission hold.
	// Seed referrer record first.
	refRoute, err := ReferralCommissionRoute(ReferralHoldConfig{
		Referrals: referral4invitus.Config{IDKey: testIDKey, Products: []string{ProductID}, Store: fakeReferralsStore{rec: makeReferrerRecord("ref1", clk.Now().Add(-time.Hour))}},
		Spaces:    fakeSpacesResolver{"ref1": "refpersonal1", "u1": "personal1"},
	}, clk.Now)
	require.NoError(t, err)

	q := &memTaskQueue{}
	runner, err := exactlyonce.NewRunner(exactlyonce.RunnerConfig{DB: db, Tasks: q, Now: clk.Now})
	require.NoError(t, err)
	prodSpec, err := capabilities.NewProduct(capabilities.Spec{
		ID:      ProductID,
		Actions: []capabilities.ActionRoute{refRoute},
	})
	require.NoError(t, err)
	reg, _ := testRegistry(t, clk.Now)
	require.NoError(t, capabilities.Register(capabilities.Routes{Events: reg, Runner: runner}, prodSpec))

	// Read one order ID from sp1.
	var firstOrderID string
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		orders, err := dal.ExecuteQueryAndReadAllToRecords(ctx, dal.From(dal4qnastage.NewFoundingOrdersRef("sp1")).NewQuery().SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey("foundingOrders", reflect.String, new(dbo4qnastage.FoundingOrderDbo))
		}), db)
		require.NoError(t, err)
		firstOrderID = orders[0].Data().(*dbo4qnastage.FoundingOrderDbo).OrderID
		return nil
	})
	require.NoError(t, err)

	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: firstOrderID, PaymentID: "pi_ref1eur",
		Currency: "EUR", AmountMinor: 25000, PaidAt: clk.Now(), ReferrerUID: "ref1",
	})
	require.NoError(t, err)

	// Self-referral blocked (same paying space as buyer).
	_, err = runner.RunAction(ctx, FoundingReferralAction("sp1", firstOrderID, "personal1"))
	require.ErrorIs(t, err, exactlyonce.ErrRefused)

	// Valid referrer receives 6% of €250 = €15.00 (1500 minor) in Held balance.
	_, err = runner.RunAction(ctx, FoundingReferralAction("sp1", firstOrderID, "refpersonal1"))
	require.NoError(t, err)
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		card, err := wallets.BalanceTx(ctx, tx, "refpersonal1", ProductID, "EUR")
		require.NoError(t, err)
		require.Equal(t, int64(1500), card.Held)
		return nil
	})
	require.NoError(t, err)
}

func TestFoundingGate3RemediationsCheckoutAndSettlement(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	owners.grant("u1", "sp1")
	owners.grant("u1", "personal1")
	owners.grant("u2", "sp2")
	owners.grant("u2", "personal2")
	owners.grant("u3", "sp3")
	owners.grant("u3", "personal3")
	owners.grant("u4", "sp4a")
	owners.grant("u4", "sp4b")
	owners.grant("u4", "sp4c")
	owners.grant("u4", "sp4d")
	owners.grant("u4", "personal4")

	co := &fakeCheckoutClient{}
	svc, err := NewService(ServiceConfig{
		DB:                db,
		Scope:             "test",
		Live:              false,
		SpaceOwners:       owners,
		PersonalSpaces:    fakeSpacesResolver{"u1": "personal1", "u2": "personal2", "u3": "personal3", "u4": "personal4"},
		Checkout:          co,
		Scheduler:         &fakeScheduler{},
		FingerprintSecret: []byte("secret-key-32-bytes-minimum-test"),
		StripeProducts: StripeProductCatalog{
			EURProductID: "prod_fm_eur",
			USDProductID: "prod_fm_usd",
		},
		Now: clk.Now,
	})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	// FM-G3-NEW-12-URL: Open redirect host & embedded userinfo rejected cleanly.
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://evil.example/cb", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://user:pass@askstage.tv/cb", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrInvalid)

	// FM-G3-NEW-06b: TEST-mode USD checkout rejects when USDProductID is unset.
	noUSDSvc, err := NewService(ServiceConfig{
		DB: db, Scope: "test", Live: false, SpaceOwners: owners, PersonalSpaces: fakeSpacesResolver{"u1": "personal1"},
		Checkout: co, StripeProducts: StripeProductCatalog{EURProductID: "prod_fm_eur"}, Now: clk.Now,
	})
	require.NoError(t, err)
	_, err = noUSDSvc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrLiveUSDDisabled)

	// FM-G3-NEW-02: Mismatched caller-supplied Group Space PayingSpaceID rejected; omitted resolves Personal Space.
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", PayingSpaceID: "sp1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrUnauthorized)

	res1, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	require.Equal(t, "personal1", res1.Order.PayingSpaceID)

	// FM-G3-NEW-01: Stripe Checkout ExpiresAt has >= 31-minute buffer above Now().
	require.NotEmpty(t, co.sessions)
	require.GreaterOrEqual(t, co.sessions[0].ExpiresAt, clk.Now().Unix()+int64((31*time.Minute).Seconds()))

	// FM-G3-NEW-03 (AC-09): Upgrade backer -> believer decrements backer.Sold and moves CollectedEurCents.
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: res1.Order.OrderID, PaymentID: "pi_up1a",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)

	upRes, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID,
		Tier: "believer", BillingCountry: "IE", Upgrade: true,
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp1", OrderID: upRes.Order.OrderID, PaymentID: "pi_up2a",
		Currency: "EUR", BillingCountry: "IE", AmountMinor: 25000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)

	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var backerDoc, believerDoc dbo4qnastage.FoundingTierDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(DefaultCampaignID, "backer"), &backerDoc)))
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(DefaultCampaignID, "believer"), &believerDoc)))
		require.Equal(t, 0, backerDoc.Sold)
		require.Equal(t, int64(0), backerDoc.CollectedEurCents)
		require.Equal(t, 1, believerDoc.Sold)
		require.Equal(t, int64(50000), believerDoc.CollectedEurCents)
		return nil
	})
	require.NoError(t, err)

	// FM-G3-NEW-07: Stripe billing country mismatch vs USD checkout triggers SettleLateSoldOut without activation.
	resUS, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u2", SpaceID: "sp2", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "US",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	settleMismatch, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "sp2", OrderID: resUS.Order.OrderID, PaymentID: "pi_usmismatch",
		Currency: "USD", BillingCountry: "IE", AmountMinor: 27500, PaidAt: clk.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, SettleLateSoldOut, settleMismatch.Outcome)

	// FM-G3-NEW-10 (velocity across multiple Spaces): 4th hold in 1h fails even across distinct Spaces.
	for _, spID := range []string{"sp4a", "sp4b", "sp4c"} {
		_, err := svc.StartCheckout(ctx, StartCheckoutRequest{
			PayerUID: "u4", SpaceID: spID, CampaignID: DefaultCampaignID,
			Tier: "backer", BillingCountry: "IE",
			SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
		})
		require.NoError(t, err)
	}
	_, err = svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u4", SpaceID: "sp4d", CampaignID: DefaultCampaignID,
		Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.ErrorIs(t, err, ErrVelocityLimit)
}

func TestFoundingCheckoutDisabledBeforeReservation(t *testing.T) {
	ctx := t.Context()
	db := newTestDB()
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, t0))
	before, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	spy := &fmFaultDB{DB: db}
	scheduler := &fakeScheduler{}
	svc, err := NewService(ServiceConfig{
		DB: spy, Scope: "test", Scheduler: scheduler, Now: func() time.Time { return t0 },
	})
	require.NoError(t, err)
	req := StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "sp1", CampaignID: DefaultCampaignID, Tier: "backer",
		BillingCountry: "IE", SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	}
	result, err := svc.StartCheckout(ctx, req)
	require.ErrorIs(t, err, s.ErrAdmissionStopped)
	require.Empty(t, result)
	require.Zero(t, spy.inserts)
	require.Zero(t, spy.sets)
	require.Empty(t, scheduler.expiries)
	after, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, before, after)

	// A provider refusal after reservation must return the place.
	svc.cfg.Checkout = &fakeCheckoutClient{failNext: ErrConflict}
	_, err = svc.StartCheckout(ctx, req)
	require.ErrorIs(t, err, ErrConflict)
	after, err = GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Empty(t, scheduler.expiries)

	// A campaign may close for new starts while payment is pending.
	started, err := svc.StartCheckout(ctx, req)
	require.NoError(t, err)
	svc.cfg.Checkout = nil
	settled, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: req.SpaceID, OrderID: started.Order.OrderID, PaymentID: "pi_pending",
		Currency: "EUR", AmountMinor: 25000, PaidAt: t0,
	})
	require.NoError(t, err)
	require.Equal(t, SettleActivated, settled.Outcome)
}
