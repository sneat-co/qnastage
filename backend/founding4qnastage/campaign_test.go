package founding4qnastage

import (
	"context"
	"testing"

	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestCampaignInitSummaryManualReleaseAndMilestoneNoAutoClose(t *testing.T) {
	ctx := context.Background()
	db := newTestDB()
	offer := s.DefaultFoundingOffer()

	require.NoError(t, InitCampaign(ctx, db, offer, CampaignActive, t0))
	// Idempotent second InitCampaign preserves initial data.
	require.NoError(t, InitCampaign(ctx, db, offer, CampaignPaused, t0))

	sum, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, CampaignActive, sum.Status)
	require.Equal(t, int64(10000000), sum.MilestoneEurCents)
	require.Equal(t, int64(0), sum.NetProgressEurCents)
	require.False(t, sum.MilestoneReached)
	require.Len(t, sum.Tiers, 3)
	require.Equal(t, 200, sum.Tiers[0].Allocated)
	require.Equal(t, 100, sum.Tiers[1].Allocated)
	require.Equal(t, 50, sum.Tiers[2].Allocated)

	// Recompute progress past €100,000 milestone MUST NOT auto-close campaign or auto-increase allocations.
	cfg, err := RecomputeProgress(ctx, db, DefaultCampaignID, map[string]int64{
		"backer":   2500000,
		"believer": 5000000,
		"champion": 5000000,
	}, t0.Add(600))
	require.NoError(t, err)
	require.Equal(t, int64(12500000), cfg.NetProgressEurCents)
	require.NotNil(t, cfg.MilestoneAchievedAt)
	require.Equal(t, CampaignActive, cfg.Status)

	// Manual allocation release works for authorised admin only.
	_, err = ReleaseAllocation(ctx, db, DefaultCampaignID, "champion", 25, "", t0)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = ReleaseAllocation(ctx, db, DefaultCampaignID, "champion", 0, "admin1", t0)
	require.ErrorIs(t, err, ErrInvalid)

	td, err := ReleaseAllocation(ctx, db, DefaultCampaignID, "champion", 25, "admin1", t0)
	require.NoError(t, err)
	require.Equal(t, 75, td.Allocated)

	require.NoError(t, SetCampaignStatus(ctx, db, DefaultCampaignID, CampaignPaused, "admin1", t0))
	sum2, err := GetPublicSummary(ctx, db, DefaultCampaignID)
	require.NoError(t, err)
	require.Equal(t, CampaignPaused, sum2.Status)
	require.True(t, sum2.MilestoneReached)
	require.Equal(t, 75, sum2.Tiers[2].Allocated)
}
