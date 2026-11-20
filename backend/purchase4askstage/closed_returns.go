package purchase4askstage

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ClosedCardReturns lists original surrender receipts in one Space for a trusted TEST worker.
// A receipt may also be a balance-only return. Only Paymentus can establish that
// an associated card withdrawal was separately authorized and remains reserved.
func (store *Store) ClosedCardReturns(ctx context.Context, spaceID string) ([]p.PurchaseReturnQuote, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return nil, s.ErrInvalid
	}
	var quotes []p.PurchaseReturnQuote
	var partial error
	err := store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rows, err := purchaseRows(ctx, tx, spaceID, "closed", true)
		if err != nil {
			return err
		}
		current := make([]p.PurchaseReturnQuote, 0, len(rows))
		var failures []error
		for _, row := range rows {
			q, e := closedCardReceipt(spaceID, row)
			if e != nil {
				failures = append(failures, e)
				continue
			}
			current = append(current, q)
		}
		quotes = current
		partial = errors.Join(failures...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return quotes, partial
}

func closedCardReceipt(spaceID string, row record.Record) (p.PurchaseReturnQuote, error) {
	id, ok := row.Key().ID.(string)
	if !ok || !validID(id) || !row.Key().Equal(purchaseKey(spaceID, id)) {
		return p.PurchaseReturnQuote{}, s.ErrInvalid
	}
	stored := row.Data().(*dbo4askstage.PurchaseDbo)
	lot, err := toPurchase(spaceID, id, stored)
	if err != nil {
		return p.PurchaseReturnQuote{}, err
	}
	if !lot.Closed || lot.Receipt == nil || strings.TrimSpace(lot.Scope.PayerUserID) != lot.Scope.PayerUserID {
		return p.PurchaseReturnQuote{}, s.ErrInvalid
	}
	q := paymentQuote(productRef(lot.Scope, id), *lot.Receipt)
	rev, err := strconv.ParseUint(q.Revision, 10, 64)
	if err != nil || rev == 0 || rev >= lot.Revision || strconv.FormatUint(rev, 10) != q.Revision || q.AmountMinor <= 0 || q.Remaining <= 0 {
		return p.PurchaseReturnQuote{}, s.ErrInvalid
	}
	kind := p.PurchaseReturnPack
	if lot.Offer.Recurring() {
		kind = p.PurchaseReturnPeriod
	}
	expected, err := p.QuotePurchaseReturn(q.Ref, p.PurchaseReturnTerms{Kind: kind, Currency: q.Currency, Revision: q.Revision, PaidMinor: int64(lot.AmountPaidCents()), UnitMinor: int64(stored.SingleCents), Units: int64(stored.Units), Used: int64(stored.Delivered), Reserved: int64(stored.Reserved)})
	if err != nil || expected != q {
		return p.PurchaseReturnQuote{}, s.ErrInvalid
	}

	return q, nil
}
