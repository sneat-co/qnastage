package facade4qnastage

import (
	"context"

	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// CheckPurchaseCheckout requires the ports through which a buyer redeems
// purchased shows. Founder test Spaces always publish video without a purchase.
// No streamer is required: a show may go live without a stream (L35).
func (f *Facade) CheckPurchaseCheckout(spaceID coretypes.SpaceID) error {
	if f.unpaidVideo(spaceID) || f.purchasedShows == nil || f.roomMemberAccess == nil || f.showEntries == nil || f.showRoom == nil || f.terminalRoom == nil {
		return ErrVideoNotAvailable
	}
	return nil
}

// PayerScope identifies the verified billing actor without returning Space or
// show data. The payment store authorizes the original payer on the named order,
// including after the actor loses access to organizer operations in this Space.
func PayerScope(caller Caller, spaceID coretypes.SpaceID) (showpurchase.Scope, error) {
	if caller.UserID == "" {
		return showpurchase.Scope{}, ErrUnauthenticated
	}
	if err := checkSpaceID(spaceID); err != nil {
		return showpurchase.Scope{}, err
	}
	return showpurchase.Scope{SpaceID: string(spaceID), PayerUserID: caller.UserID}, nil
}

// PurchaseScope resolves the authenticated payer from the verified caller and
// requires current access to manage shows in the requested Space.
func (f *Facade) PurchaseScope(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) (showpurchase.Scope, error) {
	if err := checkSpaceID(spaceID); err != nil {
		return showpurchase.Scope{}, err
	}
	if err := f.planner(ctx, caller, spaceID); err != nil {
		return showpurchase.Scope{}, err
	}
	return showpurchase.Scope{PayerUserID: caller.UserID, SpaceID: string(spaceID)}, nil
}
