package founding4qnastage

import (
	"context"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

// PublicTierSummary is the public availability snapshot for one Founding tier.
type PublicTierSummary struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ContributionEUR int    `json:"contributionCentsEur"`
	ContributionUSD int    `json:"contributionCentsUsd"`
	DiscountBP      int    `json:"discountBp"`
	Allocated       int    `json:"allocated"`
	Sold            int    `json:"sold"`
	Reserved        int    `json:"reserved"`
	Remaining       int    `json:"remaining"`
	SoldOut         bool   `json:"soldOut"`
}

// PublicCampaignSummary is the cacheable public Founding campaign status view.
type PublicCampaignSummary struct {
	CampaignID          string              `json:"campaignId"`
	OfferVersion        string              `json:"offerVersion"`
	Status              string              `json:"status"`
	MilestoneEurCents   int64               `json:"milestoneEurCents"`
	NetProgressEurCents int64               `json:"netProgressEurCents"`
	MilestoneReached    bool                `json:"milestoneReached"`
	MilestoneAchievedAt *time.Time          `json:"milestoneAchievedAt,omitempty"`
	Tiers               []PublicTierSummary `json:"tiers"`
}

var validCampaignStatuses = map[string]bool{
	CampaignDraft:  true,
	CampaignActive: true,
	CampaignPaused: true,
	CampaignClosed: true,
}

// InitCampaign idempotently initializes ext/qnastage/foundingConfig/{campaignID}
// and the three sharded ext/qnastage/foundingTiers/{campaignID}_{tier} docs.
func InitCampaign(ctx context.Context, db dal.DB, offer s.FoundingOffer, initialStatus string, now time.Time) error {
	if db == nil || offer.CampaignID == "" || offer.OfferVersion == "" || len(offer.Tiers) == 0 || !validCampaignStatuses[initialStatus] {
		return ErrInvalid
	}
	ts := now.UTC().Truncate(time.Microsecond)
	tiers := make([]dbo4qnastage.FoundingConfigTier, 0, len(offer.Tiers))
	for _, t := range offer.Tiers {
		if TierRank(t.ID) == 0 || t.ContributionCents <= 0 || t.InitialAllocation <= 0 || t.DiscountBP <= 0 {
			return ErrInvalid
		}
		tiers = append(tiers, dbo4qnastage.FoundingConfigTier{
			ID:                t.ID,
			Name:              t.Name,
			ContributionEUR:   t.ContributionCents,
			ContributionUSD:   t.ContributionCentsUSD,
			DiscountBP:        t.DiscountBP,
			InitialAllocation: t.InitialAllocation,
		})
	}
	return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		cfgKey := dal4qnastage.NewFoundingConfigKey(offer.CampaignID)
		var existingCfg dbo4qnastage.FoundingConfigDbo
		err := tx.Get(ctx, record.NewRecordWithData(cfgKey, &existingCfg))
		insertCfg := record.IsNotFound(err)
		if err != nil && !insertCfg {
			return err
		}

		missingTiers := make([]dbo4qnastage.FoundingConfigTier, 0, len(tiers))
		for _, t := range tiers {
			tKey := dal4qnastage.NewFoundingTierKey(offer.CampaignID, t.ID)
			var existingTier dbo4qnastage.FoundingTierDbo
			err := tx.Get(ctx, record.NewRecordWithData(tKey, &existingTier))
			if record.IsNotFound(err) {
				missingTiers = append(missingTiers, t)
			} else if err != nil {
				return err
			}
		}

		if insertCfg {
			cfg := dbo4qnastage.FoundingConfigDbo{
				CampaignID:        offer.CampaignID,
				OfferVersion:      offer.OfferVersion,
				Status:            initialStatus,
				MilestoneEurCents: int64(offer.MilestoneEurCents),
				Tiers:             tiers,
				UpdatedAt:         ts,
			}
			if err := tx.Insert(ctx, record.NewRecordWithData(cfgKey, &cfg)); err != nil {
				return err
			}
		}
		for _, t := range missingTiers {
			tKey := dal4qnastage.NewFoundingTierKey(offer.CampaignID, t.ID)
			tierDoc := dbo4qnastage.FoundingTierDbo{
				CampaignID: offer.CampaignID,
				Tier:       t.ID,
				Allocated:  t.InitialAllocation,
				UpdatedAt:  ts,
			}
			if err := tx.Insert(ctx, record.NewRecordWithData(tKey, &tierDoc)); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetPublicSummary reads campaign configuration and tier counters cleanly.
func GetPublicSummary(ctx context.Context, db dal.DB, campaignID string) (PublicCampaignSummary, error) {
	if db == nil || campaignID == "" {
		return PublicCampaignSummary{}, ErrInvalid
	}
	var out PublicCampaignSummary
	err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var cfg dbo4qnastage.FoundingConfigDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(campaignID), &cfg))
		if record.IsNotFound(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		tiers := make([]PublicTierSummary, 0, len(cfg.Tiers))
		for _, spec := range cfg.Tiers {
			var td dbo4qnastage.FoundingTierDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(campaignID, spec.ID), &td))
			if err != nil && !record.IsNotFound(err) {
				return err
			}
			rem := max(0, td.Allocated-td.Sold-td.Reserved)
			tiers = append(tiers, PublicTierSummary{
				ID:              spec.ID,
				Name:            spec.Name,
				ContributionEUR: spec.ContributionEUR,
				ContributionUSD: spec.ContributionUSD,
				DiscountBP:      spec.DiscountBP,
				Allocated:       td.Allocated,
				Sold:            td.Sold,
				Reserved:        td.Reserved,
				Remaining:       rem,
				SoldOut:         rem == 0,
			})
		}
		out = PublicCampaignSummary{
			CampaignID:          cfg.CampaignID,
			OfferVersion:        cfg.OfferVersion,
			Status:              cfg.Status,
			MilestoneEurCents:   cfg.MilestoneEurCents,
			NetProgressEurCents: cfg.NetProgressEurCents,
			MilestoneReached:    cfg.MilestoneAchievedAt != nil || (cfg.MilestoneEurCents > 0 && cfg.NetProgressEurCents >= cfg.MilestoneEurCents),
			MilestoneAchievedAt: cfg.MilestoneAchievedAt,
			Tiers:               tiers,
		}
		return nil
	})
	return out, err
}

// ReleaseAllocation manually releases additionalPlaces for a Founding tier.
// Authorized admins must explicitly invoke this; milestones never auto-expand supply.
func ReleaseAllocation(ctx context.Context, db dal.DB, campaignID, tier string, additionalPlaces int, adminUID string, now time.Time) (dbo4qnastage.FoundingTierDbo, error) {
	if db == nil || campaignID == "" || TierRank(tier) == 0 || additionalPlaces <= 0 || adminUID == "" {
		return dbo4qnastage.FoundingTierDbo{}, ErrInvalid
	}
	var updated dbo4qnastage.FoundingTierDbo
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		key := dal4qnastage.NewFoundingTierKey(campaignID, tier)
		err := tx.Get(ctx, record.NewRecordWithData(key, &updated))
		if record.IsNotFound(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		updated.Allocated += additionalPlaces
		updated.UpdatedAt = now.UTC().Truncate(time.Microsecond)
		return tx.Set(ctx, record.NewRecordWithData(key, &updated))
	})
	return updated, err
}

// SetCampaignStatus updates a campaign's lifecycle status (draft/active/paused/closed).
func SetCampaignStatus(ctx context.Context, db dal.DB, campaignID, status, adminUID string, now time.Time) error {
	if db == nil || campaignID == "" || !validCampaignStatuses[status] || adminUID == "" {
		return ErrInvalid
	}
	return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		key := dal4qnastage.NewFoundingConfigKey(campaignID)
		var cfg dbo4qnastage.FoundingConfigDbo
		err := tx.Get(ctx, record.NewRecordWithData(key, &cfg))
		if record.IsNotFound(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		cfg.Status = status
		cfg.UpdatedAt = now.UTC().Truncate(time.Microsecond)
		return tx.Set(ctx, record.NewRecordWithData(key, &cfg))
	})
}

func loadProgressTx(ctx context.Context, tx dal.ReadTransaction, campaignID string, tierProgress map[string]int64, now time.Time) (dbo4qnastage.FoundingConfigDbo, error) {
	cfgKey := dal4qnastage.NewFoundingConfigKey(campaignID)
	var cfg dbo4qnastage.FoundingConfigDbo
	err := tx.Get(ctx, record.NewRecordWithData(cfgKey, &cfg))
	if record.IsNotFound(err) {
		return dbo4qnastage.FoundingConfigDbo{}, ErrNotFound
	}
	if err != nil {
		return dbo4qnastage.FoundingConfigDbo{}, err
	}
	var totalNet int64
	for _, spec := range cfg.Tiers {
		if tierProgress != nil {
			totalNet += tierProgress[spec.ID]
			continue
		}
		var td dbo4qnastage.FoundingTierDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(campaignID, spec.ID), &td))
		if err != nil && !record.IsNotFound(err) {
			return dbo4qnastage.FoundingConfigDbo{}, err
		}
		if td.CollectedEurCents > 0 || td.RefundedEurCents > 0 {
			totalNet += max(0, td.CollectedEurCents-td.RefundedEurCents)
		} else {
			totalNet += int64(td.Sold) * int64(spec.ContributionEUR)
		}
	}
	if totalNet < 0 {
		totalNet = 0
	}
	ts := now.UTC().Truncate(time.Microsecond)
	cfg.NetProgressEurCents = totalNet
	if cfg.MilestoneAchievedAt == nil && cfg.MilestoneEurCents > 0 && totalNet >= cfg.MilestoneEurCents {
		cfg.MilestoneAchievedAt = &ts
	}
	cfg.UpdatedAt = ts
	return cfg, nil
}

// RecomputeProgress computes net campaign EUR progress from settled tier sales
// minus settled refunds/dispute losses, updating MilestoneAchievedAt once when
// NetProgressEurCents >= MilestoneEurCents without ever auto-closing the campaign
// or auto-increasing tier allocations.
func RecomputeProgress(ctx context.Context, db dal.DB, campaignID string, tierProgress map[string]int64, now time.Time) (dbo4qnastage.FoundingConfigDbo, error) {
	if db == nil || campaignID == "" {
		return dbo4qnastage.FoundingConfigDbo{}, ErrInvalid
	}
	var cfg dbo4qnastage.FoundingConfigDbo
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		cfg, err = loadProgressTx(ctx, tx, campaignID, tierProgress, now)
		if err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(campaignID), &cfg))
	})
	if err != nil {
		return dbo4qnastage.FoundingConfigDbo{}, fmt.Errorf("recompute campaign progress: %w", err)
	}
	return cfg, nil
}

// RefreshProgressTask returns the Paymentus capability task handling asynchronous
// campaign progress recomputation after settlement or terminal refund transitions.
func RefreshProgressTask(nowFn func() time.Time) capabilities.Task {
	if nowFn == nil {
		nowFn = time.Now
	}
	return capabilities.OnTask(EffectRefreshProgress, capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, tr capabilities.TaskRef) (dbo4qnastage.FoundingConfigDbo, error) {
			campaignID := tr.Refs["campaign"]
			if campaignID == "" {
				return dbo4qnastage.FoundingConfigDbo{}, ErrInvalid
			}
			return loadProgressTx(ctx, tx, campaignID, nil, nowFn())
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, cfg dbo4qnastage.FoundingConfigDbo, d *capabilities.Draft, _ capabilities.Effects) error {
			d.Outcome = "progress_refreshed"
			return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(cfg.CampaignID), &cfg))
		},
	))
}
