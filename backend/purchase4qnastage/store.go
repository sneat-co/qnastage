// Package purchase4qnastage persists QnAStage show entitlements in their Space.
// Checkout admission, funding identity and the money ledger belong to Paymentus.
package purchase4qnastage

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// FundingAuthority owns original orders, global provider identity and adverse
// payment fences. It must serialize a settlement and a cancellation on their
// original order, even when a renewal creates a new invoice document.
type FundingAuthority interface {
	OpenOrder(context.Context, s.Scope, string, s.Offer) (s.Order, error)
	Order(context.Context, string) (s.Order, error)
	// PrepareGrant reads the verified original payment and its fence before
	// any writes. Apply must be write-only, idempotent and share this tx.
	PrepareGrant(context.Context, dal.ReadwriteTransaction, s.Order, s.Invoice) (func() error, error)
	// CheckFunding reads the original retained payment and its durable fence.
	// Only an exact matching, settled payment conclusively fenced by its
	// authority returns showpurchase.ErrFundingRestricted. All other errors
	// prevent booking even if a different purchase appears available.
	CheckFunding(context.Context, dal.ReadTransaction, s.Scope, string, string, string) error
}
type Store struct {
	db      dal.DB
	funding FundingAuthority
	now     func() time.Time
	first   FirstPurchases
}

// FirstPurchases settles a payer's first-purchase discount and first
// purchase (*facade4qnastage.FirstDiscountDesk). Prepare reads in the
// settlement's transaction before any write and returns the write-only step
// run after the purchase is granted, or nil.
type FirstPurchases interface {
	PrepareFirstPurchaseTx(ctx context.Context, tx dal.ReadwriteTransaction, payerUserID, discountCode, chargeRef string, at time.Time) (*f.FirstPurchaseStep, error)
}

// WithFirstPurchases records first purchases and consumes discount claims
// when a new pack purchase is granted. Nil (the default) records nothing;
// a nil pointer (*FirstDiscountDesk, *FirstPurchaseMarker) is unbound too,
// never a bound recorder whose every call panics.
func (store *Store) WithFirstPurchases(first FirstPurchases) *Store {
	if v := reflect.ValueOf(first); v.Kind() == reflect.Pointer && v.IsNil() {
		first = nil
	}
	store.first = first
	return store
}

// Record every first purchase. Only a first-purchase voucher or code has a
// claim to consume. A private offer or membership keeps its own receipt.
func (store *Store) preparePackFirstPurchase(ctx context.Context, tx dal.ReadwriteTransaction, st s.Settlement, claim bool) (*f.FirstPurchaseStep, error) {
	if store.first == nil {
		return nil, nil
	}
	code := ""
	if claim {
		code = st.DiscountCode
	}
	return store.first.PrepareFirstPurchaseTx(ctx, tx, st.Scope.PayerUserID, code, st.OrderID, st.PaidAt)
}

func NewStore(db dal.DB, funding FundingAuthority, now func() time.Time) (*Store, error) {
	if db == nil || funding == nil || now == nil {
		return nil, s.ErrInvalid
	}
	return &Store{db: db, funding: funding, now: now}, nil
}

var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func validID(id string) bool {
	return segmentPattern.MatchString(id) && (!strings.HasPrefix(id, "__") || !strings.HasSuffix(id, "__"))
}
func validScope(scope s.Scope) bool {
	return scope.PayerUserID != "" && coretypes.ValidateSpaceID(coretypes.SpaceID(scope.SpaceID)) == nil
}
func (store *Store) OpenOrder(ctx context.Context, scope s.Scope, key string, offer s.Offer) (s.Order, error) {
	if !validScope(scope) {
		return s.Order{}, s.ErrInvalid
	}
	return store.funding.OpenOrder(ctx, scope, key, offer)
}
func (store *Store) Order(ctx context.Context, id string) (s.Order, error) {
	return store.funding.Order(ctx, id)
}
func newPurchaseRecord() record.Record {
	return record.NewRecordWithIncompleteKey(const4qnastage.PurchasesCollection, reflect.String, new(dbo4qnastage.PurchaseDbo))
}
func purchaseKey(spaceID, id string) *record.Key {
	return dal4qnastage.NewPurchaseKey(coretypes.SpaceID(spaceID), id)
}
func readOne(ctx context.Context, tx dal.ReadTransaction, spaceID, id string) (s.Purchase, error) {
	if !validID(id) || coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return s.Purchase{}, s.ErrInvalid
	}
	var row dbo4qnastage.PurchaseDbo
	if err := tx.Get(ctx, record.NewRecordWithData(purchaseKey(spaceID, id), &row)); err != nil {
		if record.IsNotFound(err) {
			return s.Purchase{}, s.ErrConflict
		}
		return s.Purchase{}, err
	}
	return toPurchase(spaceID, id, &row)
}
func readScoped(ctx context.Context, tx dal.ReadTransaction, scope s.Scope, id string) (s.Purchase, error) {
	if !validScope(scope) {
		return s.Purchase{}, s.ErrInvalid
	}
	p, err := readOne(ctx, tx, scope.SpaceID, id)
	if err != nil {
		return s.Purchase{}, err
	}
	if p.Scope != scope {
		return s.Purchase{}, s.ErrConflict
	}
	return p, nil
}
func purchaseRows(ctx context.Context, tx dal.ReadTransaction, spaceID, field string, value any) ([]record.Record, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewPurchasesRef(coretypes.SpaceID(spaceID)))).WhereField(field, dal.Equal, value).SelectIntoRecord(newPurchaseRecord)
	return dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
}

// HasPendingShows reports whether spaceID has any unclosed show purchase with
// reserved shows pending delivery (implements founding4qnastage.ActiveShowChecker).
func (store *Store) HasPendingShows(ctx context.Context, tx dal.ReadTransaction, spaceID string) (bool, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return false, s.ErrInvalid
	}
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewPurchasesRef(coretypes.SpaceID(spaceID)))).SelectIntoRecord(newPurchaseRecord)
	recs, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return false, err
	}
	for _, r := range recs {
		row := r.Data().(*dbo4qnastage.PurchaseDbo)
		if !row.Closed && row.Reserved > 0 {
			return true, nil
		}
	}
	return false, nil
}
func readList(ctx context.Context, tx dal.ReadTransaction, scope s.Scope, field, value string) (s.Book, error) {
	if !validScope(scope) {
		return nil, s.ErrInvalid
	}
	recs, err := purchaseRows(ctx, tx, scope.SpaceID, field, value)
	if err != nil {
		return nil, err
	}
	b := make(s.Book, 0, len(recs))
	for _, r := range recs {
		id, ok := r.Key().ID.(string)
		if !ok {
			return nil, s.ErrInvalid
		}
		p, err := toPurchase(scope.SpaceID, id, r.Data().(*dbo4qnastage.PurchaseDbo))
		if err != nil {
			return nil, err
		}
		if p.Scope != scope {
			return nil, s.ErrConflict
		}
		b = append(b, p)
	}
	return b, nil
}
func (store *Store) Read(ctx context.Context, scope s.Scope) (b s.Book, err error) {
	err = store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		b, err = readList(ctx, tx, scope, "payerUserID", scope.PayerUserID)
		return err
	})
	return
}

// ReadAvailability reports each active purchase against its original payment
// in the same snapshot. Restrictions here are observations, never product writes.
func (store *Store) ReadAvailability(ctx context.Context, scope s.Scope, at time.Time) (s.Book, error) {
	var book s.Book
	err := store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rows, err := readList(ctx, tx, scope, "payerUserID", scope.PayerUserID)
		if err != nil {
			return err
		}
		for i := range rows {
			p := &rows[i]
			if p.Closed || p.Restricted || (!at.Before(p.End) && p.Pending == nil) {
				continue
			}
			err = store.checkPurchaseFunding(ctx, tx, *p)
			if errors.Is(err, s.ErrFundingRestricted) {
				p.Restricted = true
			} else if err != nil {
				return err
			}
		}
		book = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return book, nil
}

func (store *Store) ApplyPaid(ctx context.Context, order s.Order, paid s.Invoice, apply func(*s.Book) error) error {
	if order.Offer.Recurring() {
		return s.ErrConflict
	}
	if !validScope(order.Scope) || !validID(paid.ID) || order.ID != paid.OrderID || apply == nil {
		return s.ErrInvalid
	}
	var first *f.FirstPurchaseStep
	err := store.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		first = nil
		commit, err := store.funding.PrepareGrant(ctx, tx, order, paid)
		if err != nil {
			return err
		}
		if commit == nil {
			return s.ErrConflict
		}
		b, err := readList(ctx, tx, order.Scope, "orderID", order.ID)
		if err != nil {
			return err
		}
		before := len(b)
		if err = apply(&b); err != nil {
			return err
		}
		if len(b) == before {
			return commit()
		}
		if len(b) != before+1 {
			return s.ErrConflict
		}
		p := b[before]
		if p.ID != paid.ID || p.PaymentID != paid.PaymentID || p.OrderID != order.ID || p.Scope != order.Scope || p.Offer != order.Offer ||
			p.DiscountCents != order.DiscountCents || p.DiscountCode != order.DiscountCode {
			return s.ErrConflict
		}
		var redeemPrivatePack func() error
		if order.PrivatePackOffer {
			if redeemPrivatePack, err = preparePrivatePackRedemption(ctx, tx, order, paid); err != nil {
				return err
			}
		}
		// Legacy orders lack a Paymentus discount kind.
		claim := !order.PrivatePackOffer && p.DiscountCode != s.DiscountCodeFounding
		if first, err = store.preparePackFirstPurchase(ctx, tx, p.Settlement, claim); err != nil {
			return err
		}
		if err = commit(); err != nil {
			return err
		}
		if err = tx.Insert(ctx, record.NewRecordWithData(purchaseKey(order.Scope.SpaceID, p.ID), fromPurchase(p))); err != nil {
			return err
		}
		if redeemPrivatePack != nil {
			if err = redeemPrivatePack(); err != nil {
				return err
			}
		}
		return first.Write(ctx, tx)
	})
	if err == nil {
		first.AfterCommit(ctx)
	}
	return err
}
func writeOne(ctx context.Context, tx dal.ReadwriteTransaction, p s.Purchase) error {
	return tx.Set(ctx, record.NewRecordWithData(purchaseKey(p.Scope.SpaceID, p.ID), fromPurchase(p)))
}

var (
	_ FirstPurchases = (*f.FirstDiscountDesk)(nil)
	_ FirstPurchases = (*f.FirstPurchaseMarker)(nil) // discounts off: records first purchases only
)
