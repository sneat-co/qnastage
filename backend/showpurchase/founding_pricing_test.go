package showpurchase

import (
	"testing"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

func TestDefaultFoundingOfferMatchesApprovedCommercialTerms(t *testing.T) {
	f := DefaultFoundingOffer()
	require.Equal(t, "founding-v1", f.CampaignID)
	require.Equal(t, "EUR", f.Currency)
	require.Equal(t, 10000000, f.MilestoneEurCents)
	require.Len(t, f.Tiers, 3)

	backer, ok := f.TierSpec("backer")
	require.True(t, ok)
	require.Equal(t, 25000, backer.ContributionCents)
	require.Equal(t, 25000, backer.CreditsCents)
	require.Equal(t, 2000, backer.DiscountBP)
	require.Equal(t, 200, backer.InitialAllocation)

	believer, ok := f.TierSpec("believer")
	require.True(t, ok)
	require.Equal(t, 50000, believer.ContributionCents)
	require.Equal(t, 3000, believer.DiscountBP)
	require.Equal(t, 100, believer.InitialAllocation)

	champion, ok := f.TierSpec("champion")
	require.True(t, ok)
	require.Equal(t, 100000, champion.ContributionCents)
	require.Equal(t, 5000, champion.DiscountBP)
	require.Equal(t, 50, champion.InitialAllocation)

	_, ok = f.TierSpec("unknown")
	require.False(t, ok)
}

func TestResolvePriceCanonicalAndNonStacking(t *testing.T) {
	soloMonthly, err := VersionedOffer(OfferSoloV1, "monthly")
	require.NoError(t, err)
	studioWeekly, err := VersionedOffer(OfferStudioV1, "weekly")
	require.NoError(t, err)
	studioPack10, err := VersionedOffer(OfferStudioV1, "pack10")
	require.NoError(t, err)
	soloPack5, err := VersionedOffer(OfferSoloV1, "pack5")
	require.NoError(t, err)

	// AC-03 & Section 32: Solo Monthly (€11) and Studio Weekly (€66) across all tiers.
	for _, tc := range []struct {
		offer  Offer
		bp     int
		want   int
		source DiscountSource
	}{
		{soloMonthly, 0, 1100, DiscountSourceNone},
		{soloMonthly, 2000, 880, DiscountSourceFounding},
		{soloMonthly, 3000, 770, DiscountSourceFounding},
		{soloMonthly, 5000, 550, DiscountSourceFounding},
		{studioWeekly, 0, 6600, DiscountSourceNone},
		{studioWeekly, 2000, 5280, DiscountSourceFounding},
		{studioWeekly, 3000, 4620, DiscountSourceFounding},
		{studioWeekly, 5000, 3300, DiscountSourceFounding},
		// AC-37: Pack non-stacking against single-show base (10 * €19 = €190 -> 50% off = €95.00, not €85.50).
		{studioPack10, 5000, 9500, DiscountSourceFounding},
		{soloPack5, 5000, 3000, DiscountSourceFounding},
		// 5% founding discount does not beat 10% pack10 discount -> keeps regular €171.00.
		{studioPack10, 500, 17100, DiscountSourceNone},
	} {
		q, err := ResolvePrice(tc.offer, tc.bp, 0)
		require.NoError(t, err)
		require.Equal(t, tc.want, q.FinalCents)
		require.Equal(t, tc.source, q.AppliedDiscountSource)
	}

	// AC-15: 30% founding + 40% promo selects 40% promo (never stacked).
	q, err := ResolvePrice(studioWeekly, 3000, 4000)
	require.NoError(t, err)
	require.Equal(t, 3960, q.FinalCents)
	require.Equal(t, DiscountSourcePromo, q.AppliedDiscountSource)
	require.Equal(t, 4000, q.AppliedDiscountBP)

	// 50% founding beats 40% promo.
	q, err = ResolvePrice(studioWeekly, 5000, 4000)
	require.NoError(t, err)
	require.Equal(t, 3300, q.FinalCents)
	require.Equal(t, DiscountSourceFounding, q.AppliedDiscountSource)

	// Paid demo / legacy audience tier offers are ineligible for founding discount.
	demo := Offer{Plan: "single", Units: 1, PaidCents: DemoShowCents, SingleCents: DemoShowCents}
	require.False(t, demo.DiscountEligible())
	q, err = ResolvePrice(demo, 5000, 0)
	require.NoError(t, err)
	require.Equal(t, DemoShowCents, q.FinalCents)
	require.Equal(t, DiscountSourceNone, q.AppliedDiscountSource)

	// Invalid discount bounds fail closed.
	_, err = ResolvePrice(studioWeekly, -1, 0)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = ResolvePrice(studioWeekly, 10001, 0)
	require.ErrorIs(t, err, ErrInvalid)
}

func TestUSDHostingCatalogAndBillingCountryLock(t *testing.T) {
	require.Equal(t, "USD", ResolveCurrencyForBillingCountry("US"))
	require.Equal(t, "USD", ResolveCurrencyForBillingCountry(" us "))
	require.Equal(t, "EUR", ResolveCurrencyForBillingCountry("IE"))
	require.Equal(t, "EUR", ResolveCurrencyForBillingCountry("DE"))
	require.Equal(t, "EUR", ResolveCurrencyForBillingCountry(""))

	f := DefaultFoundingOffer()
	for _, tc := range []struct {
		tier, cur                        string
		wantContrib, wantCredits, wantEU int
		wantBP                           int
	}{
		{"backer", "EUR", 25000, 25000, 25000, 2000},
		{"backer", "USD", 27500, 27500, 25000, 2000},
		{"believer", "USD", 55000, 55000, 50000, 3000},
		{"champion", "USD", 110000, 110000, 100000, 5000},
	} {
		contrib, credits, eurEq, bp, ok := f.TierContribution(tc.tier, tc.cur)
		require.True(t, ok, tc)
		require.Equal(t, tc.wantContrib, contrib)
		require.Equal(t, tc.wantCredits, credits)
		require.Equal(t, tc.wantEU, eurEq)
		require.Equal(t, tc.wantBP, bp)
	}
	_, _, _, _, ok := f.TierContribution("champion", "GBP")
	require.False(t, ok)

	soloMonthlyUSD, err := VersionedOfferInCurrency(OfferSoloV1, "monthly", "USD")
	require.NoError(t, err)
	require.Equal(t, 1210, soloMonthlyUSD.PaidCents)
	require.Equal(t, "USD", soloMonthlyUSD.EffectiveCurrency())
	require.True(t, soloMonthlyUSD.DiscountEligible())
	require.True(t, soloMonthlyUSD.Recurring())

	studioPack10USD, err := VersionedOfferInCurrency(OfferStudioV1, "pack10", "USD")
	require.NoError(t, err)
	require.Equal(t, 18810, studioPack10USD.PaidCents)
	require.Equal(t, 2090, studioPack10USD.SingleCents)
	// Non-stacking against USD single-show base: 10 * 2090 = 20900 -> 50% off = 10450.
	q, err := ResolvePrice(studioPack10USD, 5000, 0)
	require.NoError(t, err)
	require.Equal(t, 10450, q.FinalCents)
	require.Equal(t, DiscountSourceFounding, q.AppliedDiscountSource)

	notice, err := SubscriptionNotice(soloMonthlyUSD)
	require.NoError(t, err)
	require.Equal(t, "I authorize USD 12.10 every month for 1 AskStage show.", notice)
}

func TestBootstrapLookupKeysAndAmountsMatchShowPurchaseCatalog(t *testing.T) {
	packSpecs := []struct {
		key      string
		currency string
		amount   int64
	}{
		{"qnastage_solo_pack1_v1", "EUR", 1200},
		{"qnastage_solo_pack5_v1", "EUR", 5700},
		{"qnastage_solo_pack10_v1", "EUR", 10800},
		{"qnastage_studio_pack1_v1", "EUR", 1900},
		{"qnastage_studio_pack5_v1", "EUR", 9025},
		{"qnastage_studio_pack10_v1", "EUR", 17100},
		{"qnastage_solo_pack1_v1_usd", "USD", 1320},
		{"qnastage_solo_pack5_v1_usd", "USD", 6270},
		{"qnastage_solo_pack10_v1_usd", "USD", 11880},
		{"qnastage_studio_pack1_v1_usd", "USD", 2090},
		{"qnastage_studio_pack5_v1_usd", "USD", 9928},
		{"qnastage_studio_pack10_v1_usd", "USD", 18810},
	}
	packs := make(map[string]p.HostedPrice, len(packSpecs))
	for i, spec := range packSpecs {
		packs[spec.key] = p.HostedPrice{
			ID:            "price_pack_" + string(rune('a'+i)),
			LookupKey:     spec.key,
			ProductID:     "prod_qnastage_pack",
			ProductMarker: "qnastage",
			Currency:      spec.currency,
			AmountMinor:   spec.amount,
		}
	}
	packCat, err := NewPackCatalog(packs)
	require.NoError(t, err)
	require.NotNil(t, packCat)

	subSpecs := []struct {
		key      string
		currency string
		amount   int64
		interval string
		count    int64
	}{
		{"qnastage_solo_monthly_v1", "EUR", 1100, "month", 1},
		{"qnastage_solo_weekly_v1", "EUR", 4200, "week", 4},
		{"qnastage_studio_monthly_v1", "EUR", 1750, "month", 1},
		{"qnastage_studio_weekly_v1", "EUR", 6600, "week", 4},
		{"qnastage_solo_monthly_v1_usd", "USD", 1210, "month", 1},
		{"qnastage_solo_weekly_v1_usd", "USD", 4620, "week", 4},
		{"qnastage_studio_monthly_v1_usd", "USD", 1925, "month", 1},
		{"qnastage_studio_weekly_v1_usd", "USD", 7260, "week", 4},
	}
	subs := make(map[string]p.HostedPrice, len(subSpecs))
	for i, spec := range subSpecs {
		subs[spec.key] = p.HostedPrice{
			ID:            "price_sub_" + string(rune('a'+i)),
			LookupKey:     spec.key,
			ProductID:     "prod_qnastage_sub",
			ProductMarker: "qnastage",
			Currency:      spec.currency,
			AmountMinor:   spec.amount,
			Interval:      spec.interval,
			Count:         spec.count,
		}
	}
	subCat, err := NewSubscriptionCatalog(subs)
	require.NoError(t, err)
	require.NotNil(t, subCat)
}
