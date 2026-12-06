package purchase4qnastage

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

// HostedRail opens a Stripe hosted checkout URL and stops bounded subscriptions
// (C-Q2 moves subscription stopping onto G7 stripesubs).
type HostedRail interface {
	Open(context.Context, string) (string, error)
	StopRenewal(context.Context, string) error
}

// StopAuthority records a bounded subscription's acknowledged stop time
// (retained for C-Q2).
type StopAuthority interface {
	PrepareStop(context.Context, dal.ReadwriteTransaction, s.Scope, string) (effective time.Time, commit func() error, err error)
}

// Services groups AskStage's purchase store, commerce facade, and show booking
// port backed by Paymentus's G8 K5b OnReturn action.
type Services struct {
	Store    *Store
	Commerce *s.Service
	Bookings f.PurchasedShows
}

type commercePayments struct {
	*Store
	hosted HostedRail
	stop   StopAuthority
	runner ActionRunner
}

// NewServices builds AskStage's purchase store, booking port and showpurchase
// commerce service backed by Paymentus's K5b OnReturn action.
func NewServices(db dal.DB, funding FundingAuthority, stop StopAuthority, hosted HostedRail, evidence ShowEvidence, runner ActionRunner, now func() time.Time, admission ...s.AdmissionPolicy) (Services, error) {
	store, err := NewStore(db, funding, now)
	if err != nil {
		return Services{}, err
	}
	if stop == nil || hosted == nil || runner == nil {
		return Services{}, s.ErrInvalid
	}
	booking, err := store.ShowReservations(evidence)
	if err != nil {
		return Services{}, err
	}
	pay := &commercePayments{Store: store, hosted: hosted, stop: stop, runner: runner}
	commerce, err := s.NewService(store, pay, now, admission...)
	return Services{Store: store, Commerce: commerce, Bookings: booking}, err
}

func (c *commercePayments) Checkout(ctx context.Context, order s.Order) (string, error) {
	url, err := c.hosted.Open(ctx, order.ID)
	if errors.Is(err, cp.ErrTestHostedExpired) {
		return "", s.ErrCheckoutExpiredUnpaid
	}
	return url, err
}

func (c *commercePayments) Quote(ctx context.Context, scope s.Scope, id string) (q s.Quote, err error) {
	err = c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		lot, err := readScoped(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		if lot.Closed {
			q = *lot.Receipt
			return nil
		}
		if lot.Restricted {
			return s.ErrConflict
		}
		if err := c.funding.CheckFunding(ctx, tx, scope, lot.OrderID, id, lot.PaymentID); err != nil {
			return err
		}
		if paymentreversal.ValidPaymentID(lot.PaymentID) {
			s1, err := paymentreversal.Load(ctx, tx, lot.PaymentID)
			if err != nil {
				return err
			}
			if rec := s1.Record(); s1.Exists() && (rec.TargetOut > 0 || len(rec.Requests) > 0) {
				return s.ErrConflict
			}
		}
		q, err = lot.QuoteReturn(c.now())
		return err
	})
	return q, err
}

func (c *commercePayments) Confirm(ctx context.Context, scope s.Scope, id, key, rev string) (s.Quote, error) {
	if _, err := c.runner.RunAction(ctx, ReturnRequestAction(key, scope, id, rev)); err != nil {
		if errors.Is(err, exactlyonce.ErrRefused) {
			return s.Quote{}, s.ErrConflict
		}
		return s.Quote{}, err
	}
	var q s.Quote
	err := c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		lot, err := readScoped(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		switch {
		case lot.Closed && lot.Receipt != nil:
			q = *lot.Receipt
		case lot.Pending != nil:
			q = *lot.Pending
		default:
			return s.ErrConflict
		}
		return nil
	})
	return q, err
}

func (c *commercePayments) Stop(ctx context.Context, scope s.Scope, orderID, _ string) error {
	o, err := c.funding.Order(ctx, orderID)
	if err != nil {
		return err
	}
	if o.Scope != scope || o.ID != orderID || !o.Offer.Recurring() {
		return s.ErrConflict
	}
	if err = c.hosted.StopRenewal(ctx, orderID); err != nil {
		return err
	}
	return c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		at, ack, err := c.stop.PrepareStop(ctx, tx, scope, orderID)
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
