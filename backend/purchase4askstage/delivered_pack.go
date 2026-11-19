package purchase4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
)

// DeliveredPackShow is a read of one funded delivery and its frozen catalog
// price. Referral attribution and the creator's first paid delivery belong to
// the caller's other trusted evidence.
type DeliveredPackShow struct {
	Show        dal4askstage.ShowRef
	Settlement  s.Settlement
	CompletedAt time.Time
	UnitCents   int
}

// ReadDeliveredPackShow matches the resolved original order to its purchase
// and delivered show in the caller's transaction. It accepts a closed pack
// when the delivered use and its original funding remain valid. The payer comes
// from the original purchase. A different Space planner can author the draft.
func (store *Store) ReadDeliveredPackShow(ctx context.Context, tx dal.ReadTransaction, show dal4askstage.ShowRef, original s.Order) (DeliveredPackShow, error) {
	var result DeliveredPackShow
	if !validScope(original.Scope) || string(show.SpaceID) != original.Scope.SpaceID || !validID(show.ShowID) || !validID(original.ID) {
		return result, s.ErrInvalid
	}
	var row dbo4askstage.ShowDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), &row)); err != nil {
		return result, err
	}
	if row.Kind != dbo4askstage.ShowKind || row.State != dbo4askstage.ShowStateEnded || row.LevelKind() != dbo4askstage.LevelVideo || row.EndedAt == nil || row.EndedAt.IsZero() || row.PurchaseID == "" {
		return result, s.ErrConflict
	}
	purchase, err := readScoped(ctx, tx, original.Scope, row.PurchaseID)
	if err != nil {
		return result, err
	}
	if purchase.OrderID != original.ID || purchase.Offer != original.Offer || purchase.Restricted || purchase.PaidAt.IsZero() || row.EndedAt.Before(purchase.PaidAt) {
		return result, s.ErrConflict
	}
	cents, err := purchase.Offer.PackUnitCentsV1()
	if err != nil {
		return result, err
	}
	for _, use := range purchase.Uses {
		if use.ShowID == show.ShowID && use.Delivered {
			if err = store.funding.CheckFunding(ctx, tx, original.Scope, original.ID, purchase.ID, purchase.PaymentID); err != nil {
				return result, err
			}
			return DeliveredPackShow{Show: show, Settlement: purchase.Settlement, CompletedAt: *row.EndedAt, UnitCents: cents}, nil
		}
	}
	return result, s.ErrConflict
}
