package founding4qnastage

import (
	"context"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// TransferRequest moves a Founding Membership entitlement (tier, badge,
// lifetime discount, history) from one Space owned by ActorUID to another
// Space owned by the same user (AC-14). Wallet funds stay anchored in PayingSpaceID.
type TransferRequest struct {
	ActorUID    string
	FromSpaceID string
	ToSpaceID   string
}

// TransferToBusinessSpace atomically moves a Founding Membership entitlement to
// a Business/Group Space owned by ActorUID while keeping wallet money in PayingSpaceID.
func (svc *Service) TransferToBusinessSpace(ctx context.Context, req TransferRequest) error {
	fromSpace := coretypes.SpaceID(req.FromSpaceID)
	toSpace := coretypes.SpaceID(req.ToSpaceID)
	if req.ActorUID == "" || req.FromSpaceID == req.ToSpaceID ||
		coretypes.ValidateSpaceID(fromSpace) != nil || coretypes.ValidateSpaceID(toSpace) != nil {
		return ErrInvalid
	}
	if svc.cfg.SpaceOwners != nil {
		okFrom, err := svc.cfg.SpaceOwners.IsOwner(ctx, req.ActorUID, fromSpace)
		if err != nil {
			return err
		}
		okTo, err := svc.cfg.SpaceOwners.IsOwner(ctx, req.ActorUID, toSpace)
		if err != nil {
			return err
		}
		if !okFrom || !okTo {
			return ErrUnauthorized
		}
	}

	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	return svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		fromKey := dal4qnastage.NewSpaceRecordKey(fromSpace)
		toKey := dal4qnastage.NewSpaceRecordKey(toSpace)

		var fromDbo, toDbo dbo4qnastage.SpaceDbo
		if err := tx.Get(ctx, record.NewRecordWithData(fromKey, &fromDbo)); err != nil {
			if record.IsNotFound(err) {
				return ErrTransferBlocked
			}
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(toKey, &toDbo)); err != nil && !record.IsNotFound(err) {
			return err
		}
		if fromDbo.Founding == nil || fromDbo.Founding.Status != StatusActive || fromDbo.Founding.PayerUID != req.ActorUID {
			return ErrTransferBlocked
		}
		if svc.cfg.ActiveShows != nil {
			hasPending, err := svc.cfg.ActiveShows.HasPendingShows(ctx, tx, req.FromSpaceID)
			if err != nil {
				return err
			}
			if hasPending {
				return ErrPendingShowBlocksRefund
			}
		}
		for _, prop := range fromDbo.Founding.OOBProposals {
			if prop.Status == OOBStatusProposed {
				return ErrTransferBlocked
			}
		}
		if toDbo.Founding != nil {
			return ErrTransferBlocked
		}

		// Refuse transfer if any Founding checkout/upgrade reservation is open in FromSpace.
		q := dal.From(dal4qnastage.NewFoundingOrdersRef(fromSpace)).NewQuery().SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey("foundingOrders", reflect.String, new(dbo4qnastage.FoundingOrderDbo))
		})
		orders, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
		if err != nil {
			return err
		}
		for _, r := range orders {
			o := r.Data().(*dbo4qnastage.FoundingOrderDbo)
			if o.Status == OrderReserved && o.ExpiresAt.After(now) {
				return ErrTransferBlocked
			}
		}

		uKey := dal4qnastage.NewUserExtKey(req.ActorUID)
		var u dbo4qnastage.UserExtDbo
		if err := tx.Get(ctx, record.NewRecordWithData(uKey, &u)); err != nil && !record.IsNotFound(err) {
			return err
		}

		moved := *fromDbo.Founding
		// Wallet funds stay anchored in PayingSpaceID (never moved on transfer, R-A / AC-14).
		moved.History = append(append([]dbo4qnastage.FoundingHistoryEntry(nil), moved.History...), dbo4qnastage.FoundingHistoryEntry{
			At:    now,
			Event: "transferred",
			Tier:  moved.Tier,
			Note:  "from:" + req.FromSpaceID + ",to:" + req.ToSpaceID,
		})
		fromDbo.Founding = nil
		toDbo.Founding = &moved
		u.FoundingSpaceID = req.ToSpaceID

		if err := tx.Set(ctx, record.NewRecordWithData(fromKey, &fromDbo)); err != nil {
			return err
		}
		if err := tx.Set(ctx, record.NewRecordWithData(toKey, &toDbo)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(uKey, &u))
	})
}
