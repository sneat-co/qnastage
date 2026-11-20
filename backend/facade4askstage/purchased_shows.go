package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// PurchasedShows joins the show's own transaction to its purchase reservation.
// The host binds this only with authoritative tier resolution, eligible settled
// purchases, durable usage records and independently verified delivery evidence.
// PrepareRelease performs reads now and returns a write-only action so that
// Calendar and AskStage can finish their reads before the first Firestore write.
type PurchasedShows interface {
	Reserve(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, Caller, *dbo4askstage.ShowDbo, time.Time, time.Time) error
	CheckReserved(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, time.Time) error
	CheckForCleanup(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) error
	PrepareRelease(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (CallInRoleWrite, error)
	// ResolveEnded loads the terminal show and authoritative delivery facts.
	// Insufficient evidence leaves the reservation pending reconciliation.
	ResolveEnded(context.Context, dal4askstage.ShowRef) error
}

func (f *Facade) purchasedVideo(show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) bool {
	return f.purchasedShows != nil && s.LevelKind() == dbo4askstage.LevelVideo && !f.unpaidVideo(show.SpaceID) && s.Charge == nil && s.Refund == nil && !s.IsDemo()
}

// purchasedVideo excludes every demo: pack and subscription credits never
// fund one (askstage-demo-show).
//
// freeDemo is a demo with no single-show charge or purchase (L36): like an
// unpaid founder-test show it is never charged, reserved or refunded. Its
// free slot is taken when its room first opens (demo_claims.go, L39). A demo with a charge is
// the EUR 5 paid demo (L37) and follows the single-show rules.
func freeDemo(s *dbo4askstage.ShowDbo) bool {
	return s.IsDemo() && s.Charge == nil && s.Refund == nil && s.PurchaseID == ""
}

// videoPurchaseGate accepts only a direct reservation for this exact show
// or the existing explicit founder test Space. Unknown paid states fail closed.
func (f *Facade) videoPurchaseGate(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, approved *p.DirectChargeFundingRequest) error {
	if !f.videoSpace(show.SpaceID) {
		return ErrVideoNotAvailable // the kill switch, before any funding check
	}
	if s.Refund == nil && s.Charge != nil {
		return f.singleShowFunding(show, s, approved)
	}
	if approved != nil || s.LevelKind() != dbo4askstage.LevelVideo || s.Refund != nil {
		return ErrVideoNotAvailable
	}
	if f.unpaidVideo(show.SpaceID) || freeDemo(s) {
		return nil
	}
	if !f.purchasedVideo(show, s) || f.roomMemberAccess == nil {
		return ErrVideoNotAvailable
	}
	at := f.clock()
	if s.LiveAt != nil {
		at = *s.LiveAt
	}
	return f.purchasedShows.CheckReserved(ctx, tx, show, at)
}

func (f *Facade) cancelWithPurchase(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, cancelEntry func() error) error {
	if !f.purchasedVideo(show, s) {
		return cancelScheduled(ctx, tx, show, s, f.clock, cancelEntry)
	}
	release, err := f.purchasedShows.PrepareRelease(ctx, tx, show)
	if err != nil {
		return err
	}
	if release == nil {
		return ErrInvalidState
	}
	if err = cancelScheduled(ctx, tx, show, s, f.clock, cancelEntry); err != nil {
		return err
	}
	return release.Apply(ctx)
}

// Booking identifies the authoritative payer, audience tier and original
// purchase binding for a show. Units and payment facts are read under tx.
type Booking struct {
	Scope            showpurchase.Scope
	Tier, PurchaseID string
	Book             showpurchase.Book
	Released         bool
}

// ShowBookingStore is the storage and evidence adapter supplied by the host.
// ReadForPublish must resolve the Space, payer and tier from verified sources.
// ReadBooking resolves only an existing exact show binding. SaveBooking writes
// changed purchase usage and the binding in this same transaction. No provider
// operation may run in these callbacks.
type ShowBookingStore interface {
	ReadForPublish(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, Caller, *dbo4askstage.ShowDbo) (Booking, error)
	ReadBooking(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (Booking, error)
	SaveBooking(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, Booking) error
	// Delivered returns a definitive owner-eligible decision from trusted
	// destination evidence. Pending evidence or manual review is an error.
	Delivered(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef) (bool, error)
}

// ShowFundingCheck joins independently owned payment reversals to permission
// to start or reserve a paid show. Terminal cleanup deliberately bypasses it.
type ShowFundingCheck interface {
	CheckShowFunding(context.Context, dal.ReadTransaction, showpurchase.Purchase) error
}

func (r *showReservations) checkFunding(ctx context.Context, tx dal.ReadTransaction, p *showpurchase.Purchase) error {
	if guard, ok := r.store.(ShowFundingCheck); ok {
		return guard.CheckShowFunding(ctx, tx, *p)
	}
	return nil
}

type showReservations struct {
	db    dal.TransactionCoordinator
	store ShowBookingStore
}

func NewShowReservations(db dal.TransactionCoordinator, store ShowBookingStore) (PurchasedShows, error) {
	if db == nil || store == nil {
		return nil, ErrInvalidState
	}
	return &showReservations{db, store}, nil
}

func (r *showReservations) Reserve(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, c Caller, s *dbo4askstage.ShowDbo, now, scheduled time.Time) error {
	b, err := r.store.ReadForPublish(ctx, tx, show, c, s)
	if err != nil {
		return err
	}
	if b.Scope.SpaceID != string(show.SpaceID) || b.Scope.PayerUserID != c.UserID {
		return ErrShowNotFound
	}
	p, err := b.Book.ReserveFunded(b.Scope, show.ShowID, b.Tier, now, scheduled, func(p *showpurchase.Purchase) error {
		return r.checkFunding(ctx, tx, p)
	})
	if err != nil {
		return err
	}
	// The stored booking refers to the chosen purchase, whose capacity can exceed the show tier.
	b.PurchaseID, b.Tier = p.ID, p.Offer.Tier
	return r.store.SaveBooking(ctx, tx, show, b)
}
func (r *showReservations) binding(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef) (Booking, *showpurchase.Purchase, error) {
	b, err := r.store.ReadBooking(ctx, tx, show)
	if err != nil {
		return b, nil, err
	}
	if b.Scope.SpaceID != string(show.SpaceID) || b.Scope.PayerUserID == "" {
		return b, nil, ErrInvalidState
	}
	p, err := b.Book.Find(b.Scope, b.PurchaseID)
	if err != nil || p.Offer.Tier != b.Tier {
		return b, nil, ErrInvalidState
	}
	for _, u := range p.Uses {
		if u.ShowID == show.ShowID {
			return b, p, nil
		}
	}
	return b, nil, ErrInvalidState
}

// A reversal blocks new service but existing booked shows must still terminate.
func (r *showReservations) CheckForCleanup(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef) error {
	_, _, err := r.binding(ctx, tx, show)
	return err
}
func (r *showReservations) CheckReserved(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, at time.Time) error {
	_, p, err := r.binding(ctx, tx, show)
	if err != nil {
		return err
	}
	if p.Restricted || p.Pending != nil || p.Closed {
		return showpurchase.ErrConflict
	}
	for _, u := range p.Uses {
		if u.ShowID == show.ShowID && !u.Delivered {
			if !p.Covers(at) {
				return showpurchase.ErrConflict
			}
			return r.checkFunding(ctx, tx, p)
		}
	}
	return ErrInvalidState
}

type bookingWrite func(context.Context) error

func (w bookingWrite) Apply(ctx context.Context) error { return w(ctx) }
func (r *showReservations) PrepareRelease(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef) (CallInRoleWrite, error) {
	b, _, err := r.binding(ctx, tx, show)
	if err != nil {
		return nil, err
	}
	if err = b.Book.Finish(b.Scope, b.PurchaseID, show.ShowID, false); err != nil {
		return nil, err
	}
	b.Released = true
	return bookingWrite(func(ctx context.Context) error { return r.store.SaveBooking(ctx, tx, show, b) }), nil
}
func (r *showReservations) ResolveEnded(ctx context.Context, show dal4askstage.ShowRef) error {
	return r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if s.State != dbo4askstage.ShowStateEnded {
			return ErrInvalidState
		}
		b, err := r.store.ReadBooking(ctx, tx, show)
		if err != nil {
			return err
		}
		if b.Scope.SpaceID != string(show.SpaceID) || b.Scope.PayerUserID == "" {
			return ErrInvalidState
		}
		p, err := b.Book.Find(b.Scope, b.PurchaseID)
		if err != nil {
			return err
		}
		// Resolution may repeat after a refund. Confirmed usage is immutable.
		var active bool
		for _, u := range p.Uses {
			if u.ShowID == show.ShowID {
				if u.Delivered {
					return nil
				}
				active = true
				break
			}
		}
		if !active {
			if b.Released {
				return nil
			}
			return ErrInvalidState
		}
		// A show without a stream is delivered by its live time (L39).
		decision, byTime := deliveredByTime(s)
		delivered := decision == SingleShowDelivered
		if !byTime {
			if delivered, err = r.store.Delivered(ctx, tx, show); err != nil {
				return err
			}
		}
		if err = b.Book.Finish(b.Scope, b.PurchaseID, show.ShowID, delivered); err != nil {
			return err
		}
		b.Released = !delivered
		return r.store.SaveBooking(ctx, tx, show, b)
	})
}
