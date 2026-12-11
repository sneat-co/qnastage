package founding4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestTransferDirectoryAndResolveMemberPrice(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	owners.grant("u1", "personal1")
	owners.grant("u1", "biz1")
	owners.grant("u1", "other1")
	// Notice coOwner is owner on biz1, NOT on personal1!
	owners.grant("coOwner", "biz1")

	svc, err := NewService(ServiceConfig{DB: db, Scope: "test", SpaceOwners: owners, Checkout: &fakeCheckoutClient{}, Now: clk.Now})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	res, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "personal1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "champion", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	settle, err := svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "personal1", OrderID: res.Order.OrderID, PaymentID: "pi_xfer1",
		Currency: "EUR", AmountMinor: 100000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)

	// Before transfer: owner u1 hosting on biz1 gets Champion 50% discount via userExt.FoundingSpaceID fallback!
	studioWeekly, err := s.VersionedOffer(s.OfferStudioV1, "weekly")
	require.NoError(t, err)
	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz1", PayerUID: "u1", Offer: studioWeekly, RecurringPeriodKey: "per_1",
		})
		require.NoError(t, err)
		require.Equal(t, 3300, q.FinalCents)
		require.Equal(t, settle.MembershipID, q.MembershipID)
		require.Equal(t, "personal1", q.PayingSpaceID)

		// Non-owner / other coOwner does NOT inherit u1's personal space membership yet.
		qCo, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz1", PayerUID: "coOwner", Offer: studioWeekly,
		})
		require.NoError(t, err)
		require.Equal(t, 6600, qCo.FinalCents)
		return nil
	})
	require.NoError(t, err)

	// Opt in to directory and verify ListDirectory order + immediate removal on opt-out.
	require.NoError(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{
		ActorUID: "u1", SpaceID: "personal1", OptIn: true, DisplayName: "Alice Host", ChannelHandle: "@alice",
	}))
	list, err := ListDirectory(ctx, db, 10)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "Alice Host", list[0].DisplayName)

	// Unauthorized user cannot transfer; valid owner transfers personal1 -> biz1!
	err = svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "coOwner", FromSpaceID: "personal1", ToSpaceID: "biz1"})
	require.ErrorIs(t, err, ErrUnauthorized)

	require.NoError(t, svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "personal1", ToSpaceID: "biz1"}))

	// After transfer:
	// 1. personal1 has Founding == nil; biz1 has Founding with PayingSpaceID STILL == "personal1" (R-A / AC-14).
	// 2. coOwner of biz1 now gets biz1's Founding discount!
	// 3. Test 2-concurrent-discounted-period cap on biz1.
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var pSp, bSp dbo4qnastage.SpaceDbo
		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("personal1"), &pSp)))
		require.Nil(t, pSp.Founding)

		require.NoError(t, tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("biz1"), &bSp)))
		require.NotNil(t, bSp.Founding)
		require.Equal(t, "personal1", bSp.Founding.PayingSpaceID)

		qCo, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz1", PayerUID: "coOwner", Offer: studioWeekly,
		})
		require.NoError(t, err)
		require.Equal(t, 3300, qCo.FinalCents)

		bSp.Founding.ActiveDiscountedPeriodKeys = []string{"p1", "p2"}
		require.NoError(t, tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("biz1"), &bSp)))
		return nil
	}))

	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// Existing period key is allowed; a 3rd distinct period key hits ErrConcurrentPeriodCap.
		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz1", PayerUID: "u1", Offer: studioWeekly, RecurringPeriodKey: "p1",
		})
		require.NoError(t, err)

		_, err = ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz1", PayerUID: "u1", Offer: studioWeekly, RecurringPeriodKey: "p3",
		})
		require.ErrorIs(t, err, ErrConcurrentPeriodCap)
		return nil
	}))

	// Opt-out removes directory projection immediately.
	require.NoError(t, svc.SetDirectoryOptIn(ctx, DirectoryOptInRequest{
		ActorUID: "u1", SpaceID: "biz1", OptIn: false,
	}))
	listAfter, err := ListDirectory(ctx, db, 10)
	require.NoError(t, err)
	require.Empty(t, listAfter)
}

func TestPricingFallthroughAndTransferSafetyBlocks(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	clk := &fakeClock{t: t0}
	owners := &fakeOwners{}
	owners.grant("u1", "personal1")
	owners.grant("u1", "biz1")
	owners.grant("u1", "biz2")
	activeShows := &fakeActiveShows{pending: map[string]bool{}}

	svc, err := NewService(ServiceConfig{
		DB:          db,
		Scope:       "test",
		SpaceOwners: owners,
		Checkout:    &fakeCheckoutClient{},
		ActiveShows: activeShows,
		Now:         clk.Now,
	})
	require.NoError(t, err)
	require.NoError(t, InitCampaign(ctx, db, s.DefaultFoundingOffer(), CampaignActive, clk.Now()))

	// Activate active Backer in personal1.
	res, err := svc.StartCheckout(ctx, StartCheckoutRequest{
		PayerUID: "u1", SpaceID: "personal1", PayingSpaceID: "personal1",
		CampaignID: DefaultCampaignID, Tier: "backer", BillingCountry: "IE",
		SuccessURL: "https://askstage.tv/ok", CancelURL: "https://askstage.tv/cancel",
	})
	require.NoError(t, err)
	_, err = svc.SettleFoundingOrder(ctx, SettlementInput{
		SpaceID: "personal1", OrderID: res.Order.OrderID, PaymentID: "pi_prp1",
		Currency: "EUR", AmountMinor: 25000, PaidAt: clk.Now(),
	})
	require.NoError(t, err)

	// FM-G3-NEW-13 (1): biz2 has terminal withdrawn_statutory Founding state; u1 is owner -> falls through to personal1!
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey("biz2"), &dbo4qnastage.SpaceDbo{
			Founding: &dbo4qnastage.FoundingMembershipDbo{
				MembershipID: "fm_old",
				Status:       StatusWithdrawnStatutory,
				PayerUID:     "other_uid",
			},
		}))
	}))
	studioWeekly, err := s.VersionedOffer(s.OfferStudioV1, "weekly")
	require.NoError(t, err)
	require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "biz2", PayerUID: "u1", Offer: studioWeekly,
		})
		require.NoError(t, err)
		require.Equal(t, 5280, q.FinalCents)

		// Non-owner of biz1 must not use biz1's Founding membership after granting biz1.
		qNonOwner, err := ResolveMemberPrice(ctx, tx, owners, MemberPriceRequest{
			ShowSpaceID: "personal1", PayerUID: "outsider", Offer: studioWeekly,
		})
		require.NoError(t, err)
		require.Equal(t, 6600, qNonOwner.FinalCents)
		return nil
	}))

	// FM-G3-NEW-13 (2a): HasPendingShows on FromSpaceID blocks TransferToBusinessSpace.
	activeShows.pending["personal1"] = true
	err = svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "personal1", ToSpaceID: "biz1"})
	require.ErrorIs(t, err, ErrPendingShowBlocksRefund)
	activeShows.pending["personal1"] = false

	// FM-G3-NEW-13 (2b): Open OOBStatusProposed entry on FromSpaceID blocks TransferToBusinessSpace.
	clk.Advance(181 * 24 * time.Hour)
	_, err = svc.ProposeOutOfBandRefund(ctx, "personal1", ProposeOOBRequest{
		ProposalID: "prop_tr_1", OperatorUID: "admin1", PaymentIntentID: "pi_prp1",
		AmountMinor: 5000, Currency: "EUR", Reason: ReasonVoluntaryFounding, Reference: "SEPA-TR",
	})
	require.NoError(t, err)
	err = svc.TransferToBusinessSpace(ctx, TransferRequest{ActorUID: "u1", FromSpaceID: "personal1", ToSpaceID: "biz1"})
	require.ErrorIs(t, err, ErrTransferBlocked)

	// QuoteFoundingPackDiscount: Backer 20% off standard studio-pack5:
	// regular €90.25 (9025) -> 20% off = €72.20 (7220), discount = 1805.
	studioPack5, err := s.VersionedOffer(s.OfferStudioV1, "pack5")
	require.NoError(t, err)
	packQuote, err := svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "personal1", PayerUserID: "u1"}, studioPack5)
	require.NoError(t, err)
	require.Equal(t, "founding_member", packQuote.Kind)
	require.Equal(t, s.DiscountCodeFounding, packQuote.CodeID)
	require.Equal(t, 9025, packQuote.ListCents)
	require.Equal(t, 1805, packQuote.DiscountCents)
	require.Equal(t, 7220, packQuote.PaidCents)

	// Returns zero for non-member, recurring offer, or ineligible demo offer.
	noneQuote, err := svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "personal1", PayerUserID: "outsider"}, studioPack5)
	require.NoError(t, err)
	require.Equal(t, s.FirstDiscount{}, noneQuote)
	recQuote, err := svc.QuoteFoundingPackDiscount(ctx, s.Scope{SpaceID: "personal1", PayerUserID: "u1"}, studioWeekly)
	require.NoError(t, err)
	require.Equal(t, s.FirstDiscount{}, recQuote)
}
