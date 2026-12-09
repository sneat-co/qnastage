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
	studioPack5, err := VersionedOffer(OfferStudioV1, "pack5")
	require.NoError(t, err)
	soloPack5, err := VersionedOffer(OfferSoloV1, "pack5")
	require.NoError(t, err)

	// AC-03 & Section 32: Solo Monthly (€132/year, €11/show), Studio Weekly (€66), and packs across tiers.
	for _, tc := range []struct {
		offer  Offer
		bp     int
		want   int
		source DiscountSource
	}{
		{soloMonthly, 0, 13200, DiscountSourceNone},
		{soloMonthly, 2000, 10560, DiscountSourceFounding},
		{soloMonthly, 3000, 9240, DiscountSourceFounding},
		{soloMonthly, 5000, 6600, DiscountSourceFounding},
		{studioWeekly, 0, 6600, DiscountSourceNone},
		{studioWeekly, 2000, 5280, DiscountSourceFounding},
		{studioWeekly, 3000, 4620, DiscountSourceFounding},
		{studioWeekly, 5000, 3300, DiscountSourceFounding},
		// Founding percentage applies on top of standard 5-pack (5% off) & 10-pack (10% off) prices.
		{soloPack5, 2000, 4560, DiscountSourceFounding},
		{soloPack5, 3000, 3990, DiscountSourceFounding},
		{soloPack5, 5000, 2850, DiscountSourceFounding},
		{studioPack5, 2000, 7220, DiscountSourceFounding},
		{studioPack5, 3000, 6317, DiscountSourceFounding},
		{studioPack5, 5000, 4512, DiscountSourceFounding},
		{studioPack10, 2000, 13680, DiscountSourceFounding},
		{studioPack10, 3000, 11970, DiscountSourceFounding},
		{studioPack10, 5000, 8550, DiscountSourceFounding},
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
	_, err = ResolvePrice(Offer{}, 0, 0)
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
	require.Equal(t, 14520, soloMonthlyUSD.PaidCents)
	require.Equal(t, "USD", soloMonthlyUSD.EffectiveCurrency())
	require.True(t, soloMonthlyUSD.DiscountEligible())
	require.True(t, soloMonthlyUSD.Recurring())

	studioPack10USD, err := VersionedOfferInCurrency(OfferStudioV1, "pack10", "USD")
	require.NoError(t, err)
	require.Equal(t, 18810, studioPack10USD.PaidCents)
	require.Equal(t, 2090, studioPack10USD.SingleCents)
	// Applies on top of standard USD 10-pack price: $188.10 (18810) -> 50% off = $94.05 (9405).
	q, err := ResolvePrice(studioPack10USD, 5000, 0)
	require.NoError(t, err)
	require.Equal(t, 9405, q.FinalCents)
	require.Equal(t, DiscountSourceFounding, q.AppliedDiscountSource)

	notice, err := SubscriptionNotice(soloMonthlyUSD)
	require.NoError(t, err)
	require.Equal(t, "I authorize USD 145.20 every year for 12 AskStage shows.", notice)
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
		{"qnastage_solo_monthly_v1", "EUR", 13200, "year", 1},
		{"qnastage_solo_weekly_v1", "EUR", 4200, "week", 4},
		{"qnastage_studio_monthly_v1", "EUR", 21000, "year", 1},
		{"qnastage_studio_weekly_v1", "EUR", 6600, "week", 4},
		{"qnastage_solo_monthly_v1_usd", "USD", 14520, "year", 1},
		{"qnastage_solo_weekly_v1_usd", "USD", 4620, "week", 4},
		{"qnastage_studio_monthly_v1_usd", "USD", 23100, "year", 1},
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

func TestFoundingAndCatalogValidationEdgeCoverage(t *testing.T) {
	// founding_pricing.go edge paths.
	f := DefaultFoundingOffer()
	_, _, _, _, ok := f.TierContribution("missing", "EUR")
	require.False(t, ok)
	fZeroUSD := DefaultFoundingOffer()
	fZeroUSD.Tiers[0].ContributionCentsUSD = 0
	_, _, _, _, ok = fZeroUSD.TierContribution("backer", "USD")
	require.False(t, ok)
	require.Panics(t, func() { loadFoundingOffer([]byte("bad-json")) })
	require.Panics(t, func() { loadVersionedPricingUSD([]byte("bad-json")) })

	soloMonthly, err := VersionedOffer(OfferSoloV1, "monthly")
	require.NoError(t, err)
	_, err = ResolvePrice(soloMonthly, 0, -1)
	require.ErrorIs(t, err, ErrInvalid)
	require.Equal(t, 0, applyBasisPointsDiscount(100, 10000))

	// versionedOfferInCurrency errors: GBP currency and zero USD price guard.
	_, err = VersionedOfferInCurrency(OfferSoloV1, "monthly", "GBP")
	require.ErrorIs(t, err, ErrInvalid)
	origUSD := versionedPricingUSD[OfferSoloV1]
	modUSD := origUSD
	modUSD.Plans = map[string]usdPriceTerm{"monthly": {USDTotalCents: 0}}
	versionedPricingUSD[OfferSoloV1] = modUSD
	_, err = VersionedOfferInCurrency(OfferSoloV1, "monthly", "USD")
	versionedPricingUSD[OfferSoloV1] = origUSD
	require.ErrorIs(t, err, ErrInvalid)

	// pack_catalog.go and subscription_catalog.go validation errors.
	_, err = NewPackCatalog(map[string]p.HostedPrice{
		"bad_gbp": {ID: "bad", LookupKey: "bad_gbp", ProductID: "prod_x", ProductMarker: "other", Currency: "GBP", AmountMinor: 100},
	})
	require.ErrorIs(t, err, errPackCurrency)
	_, err = NewPackCatalog(map[string]p.HostedPrice{
		"qnastage_solo_pack5_v1_usd": {ID: "price_u1", LookupKey: "qnastage_solo_pack5_v1_usd", ProductID: "prod_u1", ProductMarker: "qnastage", Currency: "EUR", AmountMinor: 6270},
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = NewPackCatalog(map[string]p.HostedPrice{
		"qnastage_solo_pack5_v1_usd": {ID: "price_u2", LookupKey: "qnastage_solo_pack5_v1_usd", ProductID: "prod_u2", ProductMarker: "qnastage", Currency: "USD", AmountMinor: 9999},
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = NewPackCatalog(map[string]p.HostedPrice{
		"qnastage_solo_v1": {ID: "price_u3", LookupKey: "qnastage_solo_v1", ProductID: "prod_u3", ProductMarker: "qnastage", Currency: "EUR", AmountMinor: 1200},
	})
	require.ErrorIs(t, err, ErrInvalid)

	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{
		"qnastage_solo_monthly_v1": {ID: "price_s1", LookupKey: "qnastage_solo_monthly_v1", ProductID: "prod_s1", ProductMarker: "other", Interval: "year", Count: 1, AmountMinor: 13200},
	})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = NewSubscriptionCatalog(map[string]p.HostedPrice{
		"qnastage_solo_monthly_v1_usd": {ID: "price_s2", LookupKey: "qnastage_solo_monthly_v1_usd", ProductID: "prod_s2", ProductMarker: "qnastage", Currency: "USD", Interval: "year", Count: 1, AmountMinor: 9999},
	})
	require.ErrorIs(t, err, ErrInvalid)
}
