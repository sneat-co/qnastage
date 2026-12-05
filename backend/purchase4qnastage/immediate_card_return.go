package purchase4qnastage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

func immediateScope(ref p.PurchaseReturnRef) (s.Scope, error) {
	scope := s.Scope{SpaceID: ref.SpaceID, PayerUserID: ref.PayerUserID}
	if ref.ProductID != "qnastage" || !validScope(scope) || !validID(ref.PurchaseID) {
		return s.Scope{}, s.ErrInvalid
	}
	return scope, nil
}

func immediateEligible(lot s.Purchase) error {
	if lot.Pending != nil || lot.Offer.Recurring() && lot.StoppedAt == nil {
		return s.ErrConflict
	}
	return nil
}

func (r *payments) VerifyImmediateCardReturn(ctx context.Context, ref p.PurchaseReturnRef) error {
	scope, err := immediateScope(ref)
	if err != nil {
		return err
	}
	lot, err := r.verified(ctx, scope, ref.PurchaseID)
	if err != nil {
		return err
	}
	return immediateEligible(lot)
}

func (r *payments) LoadImmediateCardReturn(ctx context.Context, tx dal.ReadTransaction, ref p.PurchaseReturnRef) (snap p.PurchaseReturnSnapshot, err error) {
	scope, err := immediateScope(ref)
	if err != nil {
		return snap, err
	}
	lot, err := readScoped(ctx, tx, scope, ref.PurchaseID)
	if err != nil {
		return snap, err
	}
	if err = immediateEligible(lot); err != nil {
		return snap, err
	}
	snap.Ref = ref
	// Like LoadPurchaseReturn: the return credits the paying wallet the
	// original order froze (the payer's Personal Space), read in this tx.
	wallet, err := r.funding.PayerWallet(ctx, tx, scope, lot.OrderID)
	if err != nil {
		return snap, err
	}
	snap.PayerWallet = &wallet
	if lot.Closed {
		q := paymentQuote(ref, *lot.Receipt)
		snap.ClosedBy = &q
		return snap, nil
	}
	if lot.Restricted {
		return snap, s.ErrConflict
	}
	if err = r.funding.CheckFunding(ctx, tx, scope, lot.OrderID, lot.ID, lot.PaymentID); err != nil {
		return snap, err
	}
	snap.Terms, err = lot.PaymentusTerms(r.now())
	return snap, err
}
