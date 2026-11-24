package purchase4qnastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	d "github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

// RenewalFunding must verify the original payer/financial period and the
// billing authority's pending AND confirmed stop fence in this transaction.
// The default store cannot release a new phase without this owning-module check.
type RenewalFunding interface {
	CheckRenewalDispatch(context.Context, dal.ReadTransaction, s.Purchase) error
}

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
func (store *Store) ReadRenewal(ctx context.Context, scope s.Scope, id string) (p s.Purchase, err error) {
	err = store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		p, err = store.fundedRenewal(ctx, tx, scope, id)
		return err
	})
	return
}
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
		// A replay can still produce a new payment-provider write. Recheck the
		// original payer and stop fence even when the product consent is unchanged.
		if p.NextRenewal.Decision == s.RenewalAuthorized {
			authority, ok := store.funding.(RenewalFunding)
			if !ok {
				return s.ErrRenewalUnavailable
			}
			if err = authority.CheckRenewalDispatch(ctx, tx, p); err != nil {
				return err
			}
		}
		if had && previous == *p.NextRenewal {
			return nil
		}
		// Existing entitlement accounting and its wallet-return revision remain independent.
		return tx.Update(ctx, purchaseKey(scope.SpaceID, id), []update.Update{update.ByFieldName("nextRenewal", (*d.PurchaseNextRenewal)(p.NextRenewal))})
	})
}

func (store *Store) ApplyReviewedPayment(ctx context.Context, order s.Order, paid s.Invoice, ref s.ProviderRenewalReference, apply func(*s.Book) error) error {
	if !ref.Channel.Valid() || !order.Offer.Recurring() {
		return s.ErrInvalid
	}
	return store.applyPaid(ctx, order, paid, &ref, apply)
}

// ApplyLegacyRecurringPayment requires a positive original, pre-bounded
// Paymentus admission classification in the same transaction as grant.
func (store *Store) ApplyLegacyRecurringPayment(ctx context.Context, order s.Order, paid s.Invoice, apply func(*s.Book) error) error {
	return store.applyPaid(ctx, order, paid, nil, apply)
}

// ProveRenewalConsent checks the retained commercial authorization in the
// financial authority's own transaction. Financial write eligibility, payment
// finality and any stop fence are independently checked by Paymentus.
func (store *Store) ProveRenewalConsent(ctx context.Context, tx dal.ReadTransaction, child s.Order, previousInvoice string, start time.Time, reference s.ProviderRenewalReference) error {
	parent, err := readScoped(ctx, tx, child.Scope, previousInvoice)
	if err != nil {
		return err
	}
	if !s.MatchesAuthorizedRenewal(parent, child, s.Invoice{OrderID: child.ID, Start: start}, reference) {
		return s.ErrConflict
	}
	return nil
}
