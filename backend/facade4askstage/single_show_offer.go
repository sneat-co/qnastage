package facade4askstage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
)

// SingleShowChargeConsumer names the registered individual-show service in Paymentus.
// The description stays fixed across renames and retries of the same show.
const (
	SingleShowChargeConsumer    = "askstage-session"
	SingleShowChargeDescription = "AskStage.tv single show"
)

// ShowAudienceTier reads the tier from verified channel data or an authorized
// pilot confirmation in the same database snapshot as the draft and its date.
type ShowAudienceTier interface {
	AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error)
}

// SingleShowOffer is the product input for an individual charge. The host must
// use the original payer, price and show identity for the lifetime of that charge.
type SingleShowOffer struct {
	Show           dal4askstage.ShowRef
	PayerUserID    string
	ProductKey     string
	Tier           string
	Currency       string
	PriceCents     int
	ScheduledStart time.Time
}

// SingleShowOfferTx reads the organizer's quote inside Paymentus's preparation
// transaction. Call again at preparation if an earlier transaction displayed
// a preview. A quote alone cannot fund, reserve, publish or mutate the show.
func (f *Facade) SingleShowOfferTx(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, req ShowRequest, selectedTier string, evidence ShowAudienceTier) (SingleShowOffer, error) {
	if _, err := showpurchase.SingleShowCents(selectedTier); err != nil {
		return SingleShowOffer{}, ErrBadRequest
	}
	offer, err := f.readSingleShowOffer(ctx, tx, caller, req, evidence)
	if err == nil && offer.Tier != selectedTier {
		return SingleShowOffer{}, showpurchase.ErrPurchaseQuoteChanged
	}
	return offer, err
}

func (f *Facade) readSingleShowOffer(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, req ShowRequest, evidence ShowAudienceTier) (SingleShowOffer, error) {
	var zero SingleShowOffer
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return zero, err
	}
	if tx == nil || evidence == nil || f.showEntries == nil || f.roomMemberAccess == nil || f.unpaidVideo(show.SpaceID) {
		return zero, ErrVideoNotAvailable
	}
	// Recheck the organizer against current membership in this transaction.
	if err = f.videoStartAuthority(ctx, tx, show, caller); err != nil {
		return zero, err
	}
	s, err := readShow(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	if s.Kind != dbo4askstage.ShowKind || s.State != dbo4askstage.ShowStatePlanning || s.LevelKind() != dbo4askstage.LevelVideo || s.Charge != nil || s.Refund != nil || s.PurchaseID != "" {
		return zero, ErrInvalidState
	}
	entry, err := f.readEntry(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	if entry.ID != show.ShowID {
		return zero, ErrCalendarUnavailable
	}
	if entry.Canceled {
		return zero, ErrInvalidState
	}
	if !entry.Start.After(f.clock()) {
		return zero, ErrStartPassed
	}
	actualTier, err := evidence.AudienceTier(ctx, tx, show, s)
	if err != nil {
		return zero, err
	}
	price, err := showpurchase.SingleShowCents(actualTier)
	if err != nil {
		return zero, showpurchase.ErrAudienceUnverified
	}
	return SingleShowOffer{
		Show:           show,
		PayerUserID:    caller.UserID,
		ProductKey:     "show:" + string(show.SpaceID) + ":" + show.ShowID + ":pay",
		Tier:           actualTier,
		Currency:       "EUR",
		PriceCents:     price,
		ScheduledStart: entry.Start.UTC(),
	}, nil
}

// QuoteSingleShow reads a fresh organizer price without opening checkout.
// Omit the tier to retrieve the current price, including after an audience change.
func (f *Facade) QuoteSingleShow(ctx context.Context, caller Caller, req ShowRequest, tier string, evidence ShowAudienceTier) (SingleShowOffer, error) {
	var offer SingleShowOffer
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var readErr error
		if tier == "" {
			offer, readErr = f.readSingleShowOffer(ctx, tx, caller, req, evidence)
		} else {
			offer, readErr = f.SingleShowOfferTx(ctx, tx, caller, req, tier, evidence)
		}
		return readErr
	})
	if err != nil {
		return SingleShowOffer{}, err
	}
	return offer, nil
}
