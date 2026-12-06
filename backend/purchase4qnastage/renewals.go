package purchase4qnastage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	d "github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

func (store *Store) fundedRenewal(ctx context.Context, tx dal.ReadTransaction, scope s.Scope, id string) (s.Purchase, error) {
	p, err := readScoped(ctx, tx, scope, id)
	if err != nil {
		return s.Purchase{}, err
	}
	if err = store.funding.CheckFunding(ctx, tx, scope, p.OrderID, p.ID, p.PaymentID); err != nil {
		return s.Purchase{}, err
	}
	return p, nil
}

// ReadRenewal reads a payer's funded purchase period for renewal review.
func (store *Store) ReadRenewal(ctx context.Context, scope s.Scope, id string) (p s.Purchase, err error) {
	err = store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		p, err = store.fundedRenewal(ctx, tx, scope, id)
		return err
	})
	return
}

// UpdateRenewal records AskStage's product-side renewal review/acceptance
// state on a paid period. Provider-side extension is enforced by Paymentus G7
// RenewalGate (subscriptions.go).
func (store *Store) UpdateRenewal(ctx context.Context, scope s.Scope, id string, edit func(*s.Purchase) error) error {
	if edit == nil {
		return s.ErrInvalid
	}
	return store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, err := store.fundedRenewal(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		had := p.NextRenewal != nil
		var previous s.NextRenewal
		if had {
			previous = *p.NextRenewal
		}
		if err = edit(&p); err != nil {
			return err
		}
		if !p.ValidRenewalState() || p.NextRenewal == nil {
			return s.ErrConflict
		}
		if had && previous == *p.NextRenewal {
			return nil
		}
		return tx.Update(ctx, purchaseKey(scope.SpaceID, id), []update.Update{update.ByFieldName("nextRenewal", (*d.PurchaseNextRenewal)(p.NextRenewal))})
	})
}
