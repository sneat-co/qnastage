package founding4qnastage

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// DirectoryOptInRequest toggles public opt-in visibility in the Founding Member Directory.
type DirectoryOptInRequest struct {
	ActorUID      string
	SpaceID       string
	OptIn         bool
	DisplayName   string
	ChannelHandle string
}

// SetDirectoryOptIn updates DirectoryOptIn on the Space's FoundingMembership and
// creates or immediately deletes the public projection ext/qnastage/foundingDirectory/{membershipID}.
func (svc *Service) SetDirectoryOptIn(ctx context.Context, req DirectoryOptInRequest) error {
	spaceID := coretypes.SpaceID(req.SpaceID)
	if req.ActorUID == "" || coretypes.ValidateSpaceID(spaceID) != nil {
		return ErrInvalid
	}
	if req.OptIn && strings.TrimSpace(req.DisplayName) == "" {
		return ErrInvalid
	}
	if svc.cfg.SpaceOwners != nil {
		ok, err := svc.cfg.SpaceOwners.IsOwner(ctx, req.ActorUID, spaceID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrUnauthorized
		}
	}

	return svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		sKey := dal4qnastage.NewSpaceRecordKey(spaceID)
		var space dbo4qnastage.SpaceDbo
		if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil {
			if record.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if space.Founding == nil {
			return ErrNotFound
		}
		if req.OptIn && space.Founding.Status != StatusActive {
			return ErrConflict
		}
		space.Founding.DirectoryOptIn = req.OptIn
		if req.OptIn {
			space.Founding.DisplayName = strings.TrimSpace(req.DisplayName)
			space.Founding.ChannelHandle = strings.TrimSpace(req.ChannelHandle)
			dir := dbo4qnastage.FoundingDirectoryDbo{
				MembershipID:  space.Founding.MembershipID,
				CampaignID:    space.Founding.CampaignID,
				Tier:          space.Founding.Tier,
				DisplayName:   space.Founding.DisplayName,
				ChannelHandle: space.Founding.ChannelHandle,
				ActivatedAt:   space.Founding.ActivatedAt,
			}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingDirectoryKey(dir.MembershipID), &dir)); err != nil {
				return err
			}
		} else {
			if err := tx.Delete(ctx, dal4qnastage.NewFoundingDirectoryKey(space.Founding.MembershipID)); err != nil && !record.IsNotFound(err) {
				return err
			}
		}
		return tx.Set(ctx, record.NewRecordWithData(sKey, &space))
	})
}

// ListDirectory reads public opt-in Founding Member directory entries, sorted by
// tier prestige (Champion -> Believer -> Backer) then earliest ActivatedAt.
func ListDirectory(ctx context.Context, db dal.DB, limit int) ([]dbo4qnastage.FoundingDirectoryDbo, error) {
	if db == nil {
		return nil, ErrInvalid
	}
	q := dal.From(dal4qnastage.NewFoundingDirectoryRef()).NewQuery().SelectIntoRecord(func() record.Record {
		return record.NewRecordWithIncompleteKey("foundingDirectory", reflect.String, new(dbo4qnastage.FoundingDirectoryDbo))
	})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, db)
	if err != nil {
		return nil, err
	}
	out := make([]dbo4qnastage.FoundingDirectoryDbo, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r.Data().(*dbo4qnastage.FoundingDirectoryDbo))
	}
	slices.SortStableFunc(out, func(a, b dbo4qnastage.FoundingDirectoryDbo) int {
		ra, rb := TierRank(a.Tier), TierRank(b.Tier)
		if ra != rb {
			return rb - ra // Champion (3) before Believer (2) before Backer (1)
		}
		if a.ActivatedAt.Before(b.ActivatedAt) {
			return -1
		}
		if a.ActivatedAt.After(b.ActivatedAt) {
			return 1
		}
		if a.MembershipID < b.MembershipID {
			return -1
		}
		if a.MembershipID > b.MembershipID {
			return 1
		}
		return 0
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
