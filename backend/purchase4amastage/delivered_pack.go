package purchase4amastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
)

// DeliveredPurchasedShow is one verified use of a settled purchase. UnitCents
// is the purchase-time unit price. The caller supplies attribution separately.
type DeliveredPurchasedShow struct {
	Show        dal4amastage.ShowRef
	Settlement  s.Settlement
	CompletedAt time.Time
	UnitCents   int
}

// DeliveredPackShow is the result of the original pack-only reader.
type DeliveredPackShow = DeliveredPurchasedShow

// ReadDeliveredPackShow matches the resolved original order to its purchase
// and delivered show in the caller's transaction. It accepts a closed pack
// when the delivered use and its original funding remain valid. The payer comes
// from the original purchase. A different Space planner can author the draft.
func (store *Store) ReadDeliveredPackShow(ctx context.Context, tx dal.ReadTransaction, show dal4amastage.ShowRef, original s.Order) (DeliveredPackShow, error) {
	return store.readDeliveredShow(ctx, tx, show, original, s.Offer.PackUnitCentsV1)
}

// ReadDeliveredSubscriptionShow reads the show against its own paid weekly or
// monthly period, including when renewal has since stopped or changed price.
// The paid period covers the booking date. The show may finish after expiry.
func (store *Store) ReadDeliveredSubscriptionShow(ctx context.Context, tx dal.ReadTransaction, show dal4amastage.ShowRef, original s.Order) (DeliveredPurchasedShow, error) {
	return store.readDeliveredShow(ctx, tx, show, original, s.Offer.SubscriptionUnitCentsV1)
}

func (store *Store) readDeliveredShow(ctx context.Context, tx dal.ReadTransaction, show dal4amastage.ShowRef, original s.Order, unitPrice func(s.Offer) (int, error)) (DeliveredPurchasedShow, error) {
	var result DeliveredPurchasedShow
	if !validScope(original.Scope) || string(show.SpaceID) != original.Scope.SpaceID || !validID(show.ShowID) || !validID(original.ID) {
		return result, s.ErrInvalid
	}
	var row dbo4amastage.ShowDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(show), &row)); err != nil {
		return result, err
	}
	if row.Kind != dbo4amastage.ShowKind || row.State != dbo4amastage.ShowStateEnded || row.LevelKind() != dbo4amastage.LevelVideo || row.EndedAt == nil || row.EndedAt.IsZero() || row.PurchaseID == "" {
		return result, s.ErrConflict
	}
	purchase, err := readScoped(ctx, tx, original.Scope, row.PurchaseID)
	if err != nil {
		return result, err
	}
	if purchase.OrderID != original.ID || purchase.Offer != original.Offer || purchase.Restricted || purchase.PaidAt.IsZero() || row.EndedAt.Before(purchase.PaidAt) {
		return result, s.ErrConflict
	}
	cents, err := unitPrice(purchase.Offer)
	if err != nil {
		return result, err
	}
	if purchase.DiscountCents > 0 {
		// A discounted pack's unit is what was paid for it, not its list
		// price (rounded down to a cent).
		cents = purchase.AmountPaidCents() / purchase.Offer.Units
	}
	for _, use := range purchase.Uses {
		if use.ShowID == show.ShowID && use.Delivered {
			if err = store.funding.CheckFunding(ctx, tx, original.Scope, original.ID, purchase.ID, purchase.PaymentID); err != nil {
				return result, err
			}
			return DeliveredPurchasedShow{Show: show, Settlement: purchase.Settlement, CompletedAt: *row.EndedAt, UnitCents: cents}, nil
		}
	}
	return result, s.ErrConflict
}
