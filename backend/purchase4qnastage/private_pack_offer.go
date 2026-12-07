package purchase4qnastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
)

type PrivatePackOffers struct {
	db dal.DB
}

func NewPrivatePackOffers(db dal.DB) *PrivatePackOffers { return &PrivatePackOffers{db: db} }

func privatePackRecord(payer, id string) (record.Record, *dbo4qnastage.PrivatePackOfferDbo) {
	data := new(dbo4qnastage.PrivatePackOfferDbo)
	return record.NewRecordWithData(dal4qnastage.NewPrivatePackOfferKey(payer, id), data), data
}

func validPrivatePackKey(payer, id string) bool {
	return validID(payer) && s.ValidPrivatePackOfferID(id)
}

func (p *PrivatePackOffers) Assign(ctx context.Context, payer, admin string, offer admin4qnastage.AssignedPrivatePackOffer, at time.Time) (admin4qnastage.AssignedPrivatePackOffer, error) {
	if !validPrivatePackKey(payer, offer.ID) || !validID(admin) || at.IsZero() {
		return admin4qnastage.AssignedPrivatePackOffer{}, admin4qnastage.ErrBadRequest
	}
	err := p.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec, data := privatePackRecord(payer, offer.ID)
		err := tx.Get(ctx, rec)
		if err == nil {
			if data.Plan != offer.Plan || data.PaidMinor != offer.PaidMinor || data.AssignedBy != admin {
				return admin4qnastage.ErrBadRequest
			}
			return nil
		}
		if !record.IsNotFound(err) {
			return err
		}
		*data = dbo4qnastage.PrivatePackOfferDbo{
			Plan: offer.Plan, PaidMinor: offer.PaidMinor, AssignedBy: admin, AssignedAt: at.UTC(),
		}
		return tx.Insert(ctx, rec)
	})
	if err != nil {
		return admin4qnastage.AssignedPrivatePackOffer{}, err
	}
	return offer, nil
}

func (p *PrivatePackOffers) Read(ctx context.Context, payer, id string) (s.PrivatePackOffer, s.PrivatePackAttempt, error) {
	if !validPrivatePackKey(payer, id) {
		return s.PrivatePackOffer{}, s.PrivatePackAttempt{}, s.ErrPrivatePackOfferUnavailable
	}
	rec, data := privatePackRecord(payer, id)
	if err := p.db.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			err = s.ErrPrivatePackOfferUnavailable
		}
		return s.PrivatePackOffer{}, s.PrivatePackAttempt{}, err
	}
	var attempt s.PrivatePackAttempt
	if held := data.Checkout; held != nil {
		if held.InvoiceID != "" {
			return s.PrivatePackOffer{}, s.PrivatePackAttempt{}, s.ErrPrivatePackOfferUnavailable
		}
		attempt = s.PrivatePackAttempt{SpaceID: held.SpaceID, RequestID: held.RequestID, OrderID: held.OrderID}
	}
	return s.PrivatePackOffer{ID: id, Plan: data.Plan, PaidMinor: data.PaidMinor}, attempt, nil
}

func (p *PrivatePackOffers) Bind(ctx context.Context, payer string, offer s.PrivatePackOffer, attempt s.PrivatePackAttempt) error {
	if !validPrivatePackKey(payer, offer.ID) || !validScope(s.Scope{PayerUserID: payer, SpaceID: attempt.SpaceID}) ||
		!s.ValidCheckoutRequestID(attempt.RequestID) || !validID(attempt.OrderID) {
		return s.ErrPrivatePackOfferUnavailable
	}
	return p.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec, data := privatePackRecord(payer, offer.ID)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return s.ErrPrivatePackOfferUnavailable
			}
			return err
		}
		if data.Plan != offer.Plan || data.PaidMinor != offer.PaidMinor {
			return s.ErrPrivatePackOfferUnavailable
		}
		want := dbo4qnastage.PrivatePackCheckoutDbo{SpaceID: attempt.SpaceID, RequestID: attempt.RequestID, OrderID: attempt.OrderID}
		if held := data.Checkout; held != nil {
			if *held == want {
				return nil
			}
			return s.ErrPrivatePackOfferUnavailable
		}
		data.Checkout = &want
		return tx.Set(ctx, rec)
	})
}

func (p *PrivatePackOffers) ReleaseExpired(ctx context.Context, scope s.Scope, offerID, orderID string) error {
	if !validScope(scope) || !validPrivatePackKey(scope.PayerUserID, offerID) || !validID(orderID) {
		return s.ErrInvalid
	}
	return p.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec, data := privatePackRecord(scope.PayerUserID, offerID)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return nil
			}
			return err
		}
		held := data.Checkout
		if held == nil || held.SpaceID != scope.SpaceID || held.OrderID != orderID || held.InvoiceID != "" {
			return nil
		}
		data.Checkout = nil
		return tx.Set(ctx, rec)
	})
}

func preparePrivatePackRedemptionRead(ctx context.Context, tx dal.ReadTransaction, order s.Order, invoice s.Invoice) (func(dal.ReadwriteTransaction) error, error) {
	if !validPrivatePackKey(order.Scope.PayerUserID, order.DiscountCode) {
		return nil, s.ErrConflict
	}
	rec, data := privatePackRecord(order.Scope.PayerUserID, order.DiscountCode)
	if err := tx.Get(ctx, rec); err != nil {
		return nil, err
	}
	held := data.Checkout
	if held == nil || held.SpaceID != order.Scope.SpaceID || held.OrderID != order.ID ||
		data.Plan != order.Offer.Plan || data.PaidMinor != invoice.AmountCents ||
		(held.InvoiceID != "" && held.InvoiceID != invoice.ID) {
		return nil, s.ErrConflict
	}
	return func(wtx dal.ReadwriteTransaction) error {
		held.InvoiceID = invoice.ID
		return wtx.Set(ctx, rec)
	}, nil
}

func preparePrivatePackRedemption(ctx context.Context, tx dal.ReadwriteTransaction, order s.Order, invoice s.Invoice) (func() error, error) {
	write, err := preparePrivatePackRedemptionRead(ctx, tx, order, invoice)
	if err != nil {
		return nil, err
	}
	return func() error { return write(tx) }, nil
}
