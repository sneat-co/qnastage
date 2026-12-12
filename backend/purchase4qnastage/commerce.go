package purchase4qnastage

import (
	"context"
	"errors"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripesubs"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

// CheckoutOpener opens a hosted one-off pack checkout URL for an admitted order.
// Bounded subscriptions use G7 stripesubs directly (SaveCard / Cancel).
type CheckoutOpener interface {
	Open(context.Context, string) (string, error)
}

// Services groups AskStage's purchase store, commerce facade, and show booking
// port backed by Paymentus's G8 K5b OnReturn and G7 stripesubs actions.
type Services struct {
	Store    *Store
	Commerce *s.Service
	Bookings f.PurchasedShows
}

type commercePayments struct {
	*Store
	opener CheckoutOpener
	runner ActionRunner
}

// NewServices builds AskStage's purchase store, booking port and showpurchase
// commerce service backed by Paymentus's G8 K5b OnReturn and G7 Cancel actions.
func NewServices(db dal.DB, funding FundingAuthority, opener CheckoutOpener, evidence ShowEvidence, runner ActionRunner, now func() time.Time, admission ...s.AdmissionPolicy) (Services, error) {
	store, err := NewStore(db, funding, now)
	if err != nil {
		return Services{}, err
	}
	if opener == nil || runner == nil {
		return Services{}, s.ErrInvalid
	}
	booking, err := store.ShowReservations(evidence)
	if err != nil {
		return Services{}, err
	}
	pay := &commercePayments{Store: store, opener: opener, runner: runner}
	commerce, err := s.NewService(store, pay, now, admission...)
	return Services{Store: store, Commerce: commerce, Bookings: booking}, err
}

func (c *commercePayments) Checkout(ctx context.Context, order s.Order) (string, error) {
	url, err := c.opener.Open(ctx, order.ID)
	if errors.Is(err, cp.ErrTestHostedExpired) {
		return "", s.ErrCheckoutExpiredUnpaid
	}
	return url, err
}

// Match the Paymentus hosted return guard. A pending request blocks the
// entitlement even before a refund moves money out.
func reversalBlocksPurchase(ctx context.Context, tx dal.ReadTransaction, paymentID string) (bool, error) {
	state, err := paymentreversal.Load(ctx, tx, paymentID)
	if err != nil {
		return false, err
	}
	rec := state.Record()
	return state.Exists() && (rec.TargetOut > 0 || len(rec.Requests) > 0), nil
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
		if err := c.checkPurchaseFunding(ctx, tx, lot); err != nil {
			return err
		}
		if paymentreversal.ValidPaymentID(lot.PaymentID) {
			blocked, err := reversalBlocksPurchase(ctx, tx, lot.PaymentID)
			if err != nil {
				return err
			}
			if blocked {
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
		return s.Quote{}, mapActionErr(err)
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

// Stop cancels a G7 bounded subscription at period end through stripesubs's
// subscription_cancel action. The cancel stamps MetadataGateCanceled at Stripe,
// and the resulting subscription fact marks the period stopped.
func (c *commercePayments) Stop(ctx context.Context, scope s.Scope, orderID, key string) error {
	if !validScope(scope) || !validSubRef(orderID) || key == "" {
		return s.ErrInvalid
	}
	var sub dbo4qnastage.SubscriptionDbo
	err := c.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(subscriptionKey(scope.SpaceID, orderID), &sub))
	})
	if record.IsNotFound(err) {
		return s.ErrConflict
	}
	if err != nil {
		return err
	}
	if sub.SubscriberUserID != scope.PayerUserID || sub.SubscriptionID == "" {
		return s.ErrConflict
	}
	_, err = c.runner.RunAction(ctx, CancelSubscriptionAction(key, stripesubs.Command{
		Space:        scope.SpaceID,
		Ref:          orderID,
		Live:         sub.Live,
		Subscription: sub.SubscriptionID,
	}, true))
	return mapActionErr(err)
}
