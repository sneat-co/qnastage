package purchase4askstage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/wallet/facade4wallet"
	"github.com/sneat-co/sneat-go-core/facade"
	"math"
	"strconv"
	"time"
)

// HostedRail is satisfied by Paymentus's TEST hosted checkout. Provider reads
// and cancellation are always outside retryable DAL transactions.
type HostedRail interface {
	Open(context.Context, string) (string, error)
	VerifyReturnEligible(context.Context, p.TestHostedPayment) error
	StopRenewal(context.Context, string) error
}

// StopAuthority returns the original acknowledged stop time and a write-only
// commit. Its order lock must serialize with FundingAuthority.PrepareGrant.
type StopAuthority interface {
	PrepareStop(context.Context, dal.ReadwriteTransaction, s.Scope, string) (effective time.Time, commit func() error, err error)
}
type payments struct {
	*Store
	hosted  HostedRail
	stop    StopAuthority
	returns *p.PurchaseReturnService
}
type Services struct {
	Store    *Store
	Commerce *s.Service
	Bookings f.PurchasedShows
}

func NewServices(db dal.DB, funding FundingAuthority, stop StopAuthority, hosted HostedRail, evidence ShowEvidence, now func() time.Time) (Services, error) {
	store, err := NewStore(db, funding, now)
	if err != nil {
		return Services{}, err
	}
	if stop == nil || hosted == nil {
		return Services{}, s.ErrInvalid
	}
	r := &payments{Store: store, hosted: hosted, stop: stop}
	r.returns, err = p.NewTransactionalPurchaseReturnService(db, r, creditWallet)
	if err != nil {
		return Services{}, err
	}
	commerce, err := s.NewService(store, r, now)
	if err != nil {
		return Services{}, err
	}
	booking, err := store.ShowReservations(evidence)
	if err != nil {
		return Services{}, err
	}
	return Services{store, commerce, booking}, nil
}
func creditWallet(ctx context.Context, tx dal.ReadwriteTransaction, q p.PurchaseReturnQuote, key string) error {
	if q.AmountMinor <= 0 || q.AmountMinor > math.MaxInt {
		return s.ErrInvalid
	}
	_, err := facade4wallet.CreditUserWalletTx(facade.NewContextWithUserID(ctx, q.Ref.PayerUserID), tx, facade4wallet.WalletMoveRequest{Currency: q.Currency, Amount: int(q.AmountMinor), Operation: "purchase-return", IdempotencyKey: key})
	return err
}
func (r *payments) Checkout(ctx context.Context, order s.Order) (string, error) {
	url, err := r.hosted.Open(ctx, order.ID)
	if errors.Is(err, p.ErrTestHostedExpired) {
		return "", s.ErrCheckoutExpiredUnpaid
	}
	return url, err
}
func productRef(scope s.Scope, id string) p.PurchaseReturnRef {
	return p.PurchaseReturnRef{ProductID: "askstage", SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID, PurchaseID: id}
}
func publicQuote(q p.PurchaseReturnQuote) s.Quote {
	return s.Quote{Revision: q.Revision, RefundCents: q.AmountMinor, Remaining: q.Remaining}
}
func paymentQuote(ref p.PurchaseReturnRef, q s.Quote) p.PurchaseReturnQuote {
	return p.PurchaseReturnQuote{Ref: ref, Revision: q.Revision, Currency: "EUR", AmountMinor: q.RefundCents, Remaining: q.Remaining}
}
func terms(lot s.Purchase, now time.Time) (p.PurchaseReturnTerms, error) {
	x, err := lot.ReturnFacts(now)
	if err != nil {
		return p.PurchaseReturnTerms{}, err
	}
	kind := p.PurchaseReturnPack
	if x.Recurring {
		kind = p.PurchaseReturnPeriod
	}
	return p.PurchaseReturnTerms{Kind: kind, Currency: "EUR", Revision: x.Revision, PaidMinor: x.PaidCents, UnitMinor: x.SingleCents, Units: x.Units, Used: x.Delivered, Reserved: x.Reserved}, nil
}
func quoteFor(lot s.Purchase, at time.Time) (s.Quote, error) {
	if lot.Closed {
		return *lot.Receipt, nil
	}
	t, err := terms(lot, at)
	if err != nil {
		return s.Quote{}, err
	}
	q, err := p.QuotePurchaseReturn(productRef(lot.Scope, lot.ID), t)
	return publicQuote(q), productErr(err)
}
func productErr(err error) error {
	if errors.Is(err, p.ErrPurchaseReturnChanged) || errors.Is(err, p.ErrPurchaseReturnReserved) || errors.Is(err, p.ErrPurchaseReturnZero) {
		return s.ErrConflict
	}
	return err
}
func (r *payments) verified(ctx context.Context, scope s.Scope, id string) (lot s.Purchase, err error) {
	err = r.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		lot, err = readScoped(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		if lot.Closed {
			return nil
		}
		if lot.Restricted {
			return s.ErrConflict
		}
		return r.funding.CheckFunding(ctx, tx, scope, lot.OrderID, id, lot.PaymentID)
	})
	if err != nil || lot.Closed {
		return
	}
	paid := p.TestHostedPayment{OrderID: lot.OrderID, InvoiceID: id, PaymentID: lot.PaymentID, Currency: "EUR", AmountMinor: int64(lot.Offer.PaidCents), PaidAt: lot.PaidAt}
	if lot.Offer.Recurring() {
		paid.Start, paid.End = lot.Start, lot.End
	}
	return lot, r.hosted.VerifyReturnEligible(ctx, paid)
}
func (r *payments) Quote(ctx context.Context, scope s.Scope, id string) (s.Quote, error) {
	lot, err := r.verified(ctx, scope, id)
	if err != nil {
		return s.Quote{}, err
	}
	return quoteFor(lot, r.now())
}
func (r *payments) Confirm(ctx context.Context, scope s.Scope, id, key, rev string) (s.Quote, error) {
	return s.ConfirmPurchaseReturn(ctx, r, scope, id, rev)
}
func (r *payments) Prepare(ctx context.Context, scope s.Scope, id, rev string) (intent s.ReturnIntent, err error) {
	if _, err = r.verified(ctx, scope, id); err != nil {
		return
	}
	err = r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		lot, err := readScoped(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		now := r.now()
		q, err := quoteFor(lot, now)
		if err != nil {
			return err
		}
		if q.Revision != rev {
			return s.ErrConflict
		}
		intent = s.ReturnIntent{Quote: q, OrderID: lot.OrderID, StopRenewal: lot.Offer.Recurring(), Completed: lot.Closed}
		if lot.Closed {
			return nil
		}
		if err = r.funding.CheckFunding(ctx, tx, scope, lot.OrderID, id, lot.PaymentID); err != nil {
			return err
		}
		if err = lot.PrepareReturn(q, now); err != nil {
			return err
		}
		return writeOne(ctx, tx, lot)
	})
	return
}
func (r *payments) Stop(ctx context.Context, scope s.Scope, orderID, key string) error {
	return r.StopOrder(ctx, scope, orderID)
}
func (r *payments) StopOrder(ctx context.Context, scope s.Scope, orderID string) error {
	o, err := r.funding.Order(ctx, orderID)
	if err != nil {
		return err
	}
	if o.Scope != scope || o.ID != orderID || !o.Offer.Recurring() {
		return s.ErrConflict
	}
	if err = r.hosted.StopRenewal(ctx, orderID); err != nil {
		return err
	}
	return r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		at, ack, err := r.stop.PrepareStop(ctx, tx, scope, orderID)
		if err != nil {
			return err
		}
		if ack == nil || at.IsZero() {
			return s.ErrConflict
		}
		b, err := readList(ctx, tx, scope, "orderID", orderID)
		if err != nil {
			return err
		}
		changed := []int{}
		for i := range b {
			if b[i].StoppedAt == nil {
				changed = append(changed, i)
			}
		}
		if err = b.StopOrder(scope, orderID, at); err != nil {
			return err
		}
		if err = ack(); err != nil {
			return err
		}
		for _, i := range changed {
			if err := writeOne(ctx, tx, b[i]); err != nil {
				return err
			}
		}
		return nil
	})
}
func (r *payments) SettleReturn(ctx context.Context, scope s.Scope, id string, q s.Quote) error {
	if _, err := r.verified(ctx, scope, id); err != nil {
		return err
	}
	ref := productRef(scope, id)
	return productErr(r.returns.Return(ctx, ref, paymentQuote(ref, q)))
}
func (r *payments) LoadPurchaseReturn(ctx context.Context, tx dal.ReadTransaction, ref p.PurchaseReturnRef) (snap p.PurchaseReturnSnapshot, err error) {
	if ref.ProductID != "askstage" {
		return snap, s.ErrConflict
	}
	scope := s.Scope{SpaceID: ref.SpaceID, PayerUserID: ref.PayerUserID}
	lot, err := readScoped(ctx, tx, scope, ref.PurchaseID)
	if err != nil {
		return snap, err
	}
	snap.Ref = ref
	if lot.Closed {
		q := paymentQuote(ref, *lot.Receipt)
		snap.ClosedBy = &q
		return snap, nil
	}
	if lot.Pending == nil || lot.Restricted || (lot.Offer.Recurring() && lot.StoppedAt == nil) {
		return snap, s.ErrConflict
	}
	if err = r.funding.CheckFunding(ctx, tx, scope, lot.OrderID, lot.ID, lot.PaymentID); err != nil {
		return snap, err
	}
	snap.Terms, err = terms(lot, r.now())
	if err != nil {
		return snap, err
	}
	q, err := p.QuotePurchaseReturn(ref, snap.Terms)
	if err != nil {
		return snap, err
	}
	if publicQuote(q) != *lot.Pending {
		return snap, s.ErrConflict
	}
	return snap, nil
}
func (r *payments) ClosePurchaseReturn(ctx context.Context, tx dal.ReadwriteTransaction, q p.PurchaseReturnQuote) error {
	rev, err := strconv.ParseInt(q.Revision, 10, 64)
	if err != nil || rev < 1 || rev == math.MaxInt64 {
		return s.ErrInvalid
	}
	v := publicQuote(q)
	return tx.Update(ctx, purchaseKey(q.Ref.SpaceID, q.Ref.PurchaseID), []update.Update{
		update.ByFieldName("closed", true), update.ByFieldName("pendingReturn", nil), update.ByFieldName("returnReceipt", storedQuote(&v)), update.ByFieldName("revision", rev+1),
	})
}
