package facade4amastage

import (
	"context"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/showpurchase"
)

// SingleShowChargeConsumer names the registered individual-show service in Paymentus.
// The description stays fixed across renames and retries of the same show.
const (
	SingleShowChargeConsumer    = "amastage-session"
	SingleShowChargeDescription = "AMAStage.tv single show"
	// DemoShowChargeDescription names the EUR 5 demo (L37); same consumer.
	DemoShowChargeDescription = "AMAStage.tv demo show"
)

// ShowAudienceTier reads the tier from verified channel data or an authorized
// pilot confirmation in the same database snapshot as the draft and its date.
type ShowAudienceTier interface {
	AudienceTier(context.Context, dal.ReadTransaction, dal4amastage.ShowRef, *dbo4amastage.ShowDbo) (string, error)
}

// SingleShowOffer is the product input for an individual charge. The host must
// use the original payer, price and show identity for the lifetime of that charge.
type SingleShowOffer struct {
	Show           dal4amastage.ShowRef
	PayerUserID    string
	ProductKey     string
	Tier           string
	Currency       string
	PriceCents     int
	ScheduledStart time.Time
	// Demo is the EUR 5 demo offer (L37): no tier, DemoShowCents.
	Demo bool
}

// SingleShowOfferTx reads the organizer's quote inside Paymentus's preparation
// transaction. Call again at preparation if an earlier transaction displayed
// a preview. A quote alone cannot fund, reserve, publish or mutate the show.
func (f *Facade) SingleShowOfferTx(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, req ShowRequest, selectedTier string, evidence ShowAudienceTier) (SingleShowOffer, error) {
	// A demo has no tier (L37): an empty selection is valid only for one.
	if _, err := showpurchase.SingleShowCents(selectedTier); err != nil && selectedTier != "" {
		return SingleShowOffer{}, ErrBadRequest
	}
	offer, err := f.readSingleShowOffer(ctx, tx, caller, req, evidence)
	switch {
	case err != nil:
		return SingleShowOffer{}, err
	case offer.Demo:
		return offer, nil // a demo's tier is ignored
	case selectedTier == "":
		return SingleShowOffer{}, ErrBadRequest
	case offer.Tier != selectedTier:
		return SingleShowOffer{}, showpurchase.ErrPurchaseQuoteChanged
	}
	return offer, nil
}

func (f *Facade) readSingleShowOffer(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, req ShowRequest, evidence ShowAudienceTier) (SingleShowOffer, error) {
	var zero SingleShowOffer
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return zero, err
	}
	if tx == nil || f.showEntries == nil || f.roomMemberAccess == nil || f.unpaidVideo(show.SpaceID) {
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
	if s.Kind != dbo4amastage.ShowKind || s.State != dbo4amastage.ShowStatePlanning || s.LevelKind() != dbo4amastage.LevelVideo || s.Charge != nil || s.Refund != nil || s.PurchaseID != "" {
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
	productKey := "show:" + string(show.SpaceID) + ":" + show.ShowID + ":pay"
	if s.IsDemo() {
		if !validCode(s.Code) {
			return zero, ErrInvalidState
		}
		if err := f.checkDemoPlanCaps(ctx, tx, show, s); err != nil {
			return zero, err
		}
		if err := f.checkPaidDemo(ctx, tx, caller); err != nil {
			return zero, err
		}
		return SingleShowOffer{Show: show, PayerUserID: caller.UserID, ProductKey: productKey, Currency: "EUR",
			PriceCents: showpurchase.DemoShowCents, ScheduledStart: entry.Start.UTC(), Demo: true}, nil
	}
	if evidence == nil {
		return zero, ErrVideoNotAvailable // a priced show needs audience evidence; a demo does not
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
		ProductKey:     productKey,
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

// checkPaidDemo refuses the EUR 5 demo while the caller can still take a free
// one (L37): the plan screen offers the free demo instead.
func (f *Facade) checkPaidDemo(ctx context.Context, tx dal.ReadSession, caller Caller) error {
	free, err := freeDemoAvailable(ctx, tx, caller.UserID, f.clock())
	if err != nil {
		return err
	}
	if free {
		return ErrInvalidState
	}
	return nil
}
