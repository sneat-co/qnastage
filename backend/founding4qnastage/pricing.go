package founding4qnastage

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// MemberPriceRequest asks for deterministic server-side Founding Member pricing
// for offer hosted on ShowSpaceID by PayerUID.
type MemberPriceRequest struct {
	ShowSpaceID        string
	PayerUID           string
	Offer              s.Offer
	PromoDiscountBP    int
	RecurringPeriodKey string // non-empty when quoting a recurring subscription period subject to the 2-period cap
}

// MemberPriceQuote returns the resolved non-stacking price and the owning Founding Membership details.
type MemberPriceQuote struct {
	s.PriceQuote
	MembershipID      string
	MembershipSpaceID string
	PayingSpaceID     string
	Tier              string
	MemberDiscountBP  int
}

// ResolveMemberPrice looks up active Founding Membership discounts (1) directly
// on spaces/{ShowSpaceID}/ext/qnastage.founding, or (2) on users/{PayerUID}/ext/qnastage.foundingSpaceId
// when PayerUID holds Spaceus "owner" role on ShowSpaceID (R-04). When quoting a
// recurring subscription period, enforces the 2-concurrent-discounted-period cap.
func ResolveMemberPrice(ctx context.Context, tx dal.ReadTransaction, owners SpaceOwnerChecker, req MemberPriceRequest) (MemberPriceQuote, error) {
	if tx == nil || coretypes.ValidateSpaceID(coretypes.SpaceID(req.ShowSpaceID)) != nil {
		return MemberPriceQuote{}, ErrInvalid
	}
	m, mSpaceID, err := lookupActiveMembershipForShow(ctx, tx, owners, req.ShowSpaceID, req.PayerUID)
	if err != nil {
		return MemberPriceQuote{}, err
	}
	foundingBP := 0
	if m != nil {
		if req.RecurringPeriodKey != "" && req.Offer.DiscountEligible() {
			if !slices.Contains(m.ActiveDiscountedPeriodKeys, req.RecurringPeriodKey) &&
				len(m.ActiveDiscountedPeriodKeys) >= MaxConcurrentDiscountedPeriods {
				return MemberPriceQuote{}, ErrConcurrentPeriodCap
			}
		}
		foundingBP = m.DiscountBP
	}
	pq, err := s.ResolvePrice(req.Offer, foundingBP, req.PromoDiscountBP)
	if err != nil {
		return MemberPriceQuote{}, err
	}
	out := MemberPriceQuote{PriceQuote: pq}
	if m != nil && pq.AppliedDiscountSource == s.DiscountSourceFounding {
		out.MembershipID = m.MembershipID
		out.MembershipSpaceID = mSpaceID
		out.PayingSpaceID = m.PayingSpaceID
		out.Tier = m.Tier
		out.MemberDiscountBP = m.DiscountBP
	}
	return out, nil
}

func lookupActiveMembershipForShow(ctx context.Context, tx dal.ReadTransaction, owners SpaceOwnerChecker, showSpaceID, payerUID string) (*dbo4qnastage.FoundingMembershipDbo, string, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(showSpaceID)) == nil {
		var showSpace dbo4qnastage.SpaceDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(showSpaceID)), &showSpace))
		if err != nil && !record.IsNotFound(err) {
			return nil, "", err
		}
		if showSpace.Founding != nil && showSpace.Founding.Status == StatusActive {
			if owners != nil && payerUID != "" {
				ok, err := owners.IsOwner(ctx, payerUID, coretypes.SpaceID(showSpaceID))
				if err != nil {
					return nil, "", err
				}
				if !ok {
					return nil, "", nil
				}
			}
			return showSpace.Founding, showSpaceID, nil
		}
	}
	if payerUID == "" {
		return nil, "", nil
	}
	var userExt dbo4qnastage.UserExtDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(payerUID), &userExt)); err != nil && !record.IsNotFound(err) {
		return nil, "", err
	}
	if userExt.FoundingSpaceID == "" || userExt.FoundingSpaceID == showSpaceID || coretypes.ValidateSpaceID(coretypes.SpaceID(userExt.FoundingSpaceID)) != nil {
		return nil, "", nil
	}
	if owners != nil {
		isOwner, err := owners.IsOwner(ctx, payerUID, coretypes.SpaceID(showSpaceID))
		if err != nil {
			return nil, "", err
		}
		if !isOwner {
			return nil, "", nil
		}
	}
	var memberSpace dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(userExt.FoundingSpaceID)), &memberSpace)); err != nil && !record.IsNotFound(err) {
		return nil, "", err
	}
	if memberSpace.Founding != nil && memberSpace.Founding.Status == StatusActive {
		return memberSpace.Founding, userExt.FoundingSpaceID, nil
	}
	return nil, "", nil
}

// QuoteFoundingPackDiscount resolves the permanent Founding Membership pack discount
// for scope and offer without reserving an external promo voucher.
func (svc *Service) QuoteFoundingPackDiscount(ctx context.Context, scope s.Scope, offer s.Offer) (s.FirstDiscount, error) {
	if svc == nil || svc.cfg.DB == nil || !offer.DiscountEligible() || offer.Recurring() {
		return s.FirstDiscount{}, nil
	}
	var quote MemberPriceQuote
	err := svc.cfg.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		quote, err = ResolveMemberPrice(ctx, tx, svc.cfg.SpaceOwners, MemberPriceRequest{
			ShowSpaceID: scope.SpaceID,
			PayerUID:    scope.PayerUserID,
			Offer:       offer,
		})
		return err
	})
	if err != nil {
		return s.FirstDiscount{}, err
	}
	if quote.AppliedDiscountSource != s.DiscountSourceFounding || quote.FinalCents <= 0 || quote.FinalCents >= offer.PaidCents {
		return s.FirstDiscount{}, nil
	}
	return s.FirstDiscount{
		Kind:          contract4paymentus.HostedFoundingDiscount,
		CodeID:        s.DiscountCodeFounding,
		ListCents:     offer.PaidCents,
		DiscountCents: offer.PaidCents - quote.FinalCents,
		PaidCents:     quote.FinalCents,
	}, nil
}
