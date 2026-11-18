package purchase4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ShowEvidence reads verified local tier and delivery facts, without provider
// network calls inside a retried database transaction.
type ShowEvidence interface {
	AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error)
	Delivered(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (bool, error)
}
type bookings struct {
	*Store
	ShowEvidence
}

func (b *bookings) CheckShowFunding(ctx context.Context, tx dal.ReadTransaction, p s.Purchase) error {
	return b.funding.CheckFunding(ctx, tx, p.Scope, p.OrderID, p.ID, p.PaymentID)
}
func (store *Store) ShowReservations(e ShowEvidence) (f.PurchasedShows, error) {
	checked := e
	if evidence, ok := e.(*ChannelBookingEvidence); ok {
		if evidence == nil || evidence.Channels == nil {
			return nil, s.ErrInvalid
		}
		checked = evidence.ShowEvidence
	}
	switch evidence := checked.(type) {
	case nil, *ChannelBookingEvidence:
		return nil, s.ErrInvalid
	case RecordedShowEvidence:
		if evidence.VerifyFinalMeasurement == nil {
			return nil, s.ErrInvalid
		}
	case *RecordedShowEvidence:
		if evidence == nil || evidence.VerifyFinalMeasurement == nil {
			return nil, s.ErrInvalid
		}
	}
	return f.NewShowReservations(store.db, &bookings{store, e})
}
func (b *bookings) ReadForPublish(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, actor f.Caller, stored *dbo4askstage.ShowDbo) (f.Booking, error) {
	scope := s.Scope{SpaceID: string(show.SpaceID), PayerUserID: actor.UserID}
	if !validScope(scope) || !validID(show.ShowID) || stored == nil {
		return f.Booking{}, s.ErrInvalid
	}
	if stored.PurchaseID != "" {
		return f.Booking{}, s.ErrConflict
	}
	if verified, ok := b.ShowEvidence.(*ChannelBookingEvidence); ok {
		book, err := readList(ctx, tx, scope, "payerUserID", actor.UserID)
		match := func(p *s.Purchase) (bool, error) { return verified.matches(ctx, tx, show, stored, p) }
		return f.Booking{Scope: scope, Book: book, MatchesPurchaseAudience: match}, err
	}
	tier, err := b.AudienceTier(ctx, tx, show, stored)
	if err != nil {
		return f.Booking{}, err
	}
	book, err := readList(ctx, tx, scope, "payerUserID", actor.UserID)
	return f.Booking{Scope: scope, Tier: tier, Book: book}, err
}
func (b *bookings) ReadBooking(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef) (f.Booking, error) {
	if !validID(show.ShowID) || coretypes.ValidateSpaceID(show.SpaceID) != nil {
		return f.Booking{}, s.ErrInvalid
	}
	var stored dbo4askstage.ShowDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(show), &stored)); err != nil {
		return f.Booking{}, err
	}
	p, err := readOne(ctx, tx, string(show.SpaceID), stored.PurchaseID)
	if err != nil {
		return f.Booking{}, err
	}
	booking := f.Booking{Scope: p.Scope, Tier: p.Offer.Tier, PurchaseID: p.ID, Book: s.Book{p}}
	for _, use := range p.Uses {
		if use.ShowID == show.ShowID {
			return booking, nil
		}
	}
	// A released terminal show retains its original purchaseID. Releasing
	// decrements the reserved count and removes the usage in that same tx.
	booking.Released = stored.State == dbo4askstage.ShowStateEnded || stored.State == dbo4askstage.ShowStateCancelled
	return booking, nil
}
func (b *bookings) SaveBooking(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, booking f.Booking) error {
	if booking.Scope.SpaceID != string(show.SpaceID) || !validScope(booking.Scope) || !validID(show.ShowID) || !validID(booking.PurchaseID) {
		return s.ErrInvalid
	}
	p, err := booking.Book.Find(booking.Scope, booking.PurchaseID)
	if err != nil {
		return err
	}
	if err = writeOne(ctx, tx, *p); err != nil {
		return err
	}
	return tx.Update(ctx, dal4askstage.NewShowKey(show), []update.Update{update.ByFieldName("purchaseID", p.ID)})
}

// RestrictTx is called in the funding owner's adverse-payment transaction. If
// settlement has not happened yet, the funding owner retains its original
// fence anyway. No speculative AskStage purchase is created for that payment.
func (store *Store) RestrictTx(ctx context.Context, tx dal.ReadwriteTransaction, scope s.Scope, orderID, invoiceID, paymentID string) error {
	if !validScope(scope) || !validID(invoiceID) || orderID == "" || paymentID == "" {
		return s.ErrInvalid
	}
	key := purchaseKey(scope.SpaceID, invoiceID)
	var r dbo4askstage.PurchaseDbo
	if err := tx.Get(ctx, record.NewRecordWithData(key, &r)); err != nil {
		if record.IsNotFound(err) {
			return nil
		}
		return err
	}
	if r.PayerUserID != scope.PayerUserID || r.OrderID != orderID || r.PaymentID != paymentID {
		return s.ErrConflict
	}
	if r.Restricted {
		return nil
	}
	return tx.Update(ctx, key, []update.Update{update.ByFieldName("restricted", true)})
}
