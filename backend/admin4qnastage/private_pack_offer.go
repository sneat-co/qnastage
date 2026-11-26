package admin4qnastage

import (
	"context"
	"fmt"
	"time"

	"github.com/sneat-co/qnastage/backend/showpurchase"
)

type AssignPrivatePackOfferRequest struct {
	Email     string `json:"email"`
	UserID    string `json:"userID"`
	Plan      string `json:"plan"`
	PaidMinor int    `json:"paidMinor"`
	RequestID string `json:"requestID"`
}

type AssignedPrivatePackOffer struct {
	ID        string `json:"id"`
	Plan      string `json:"plan"`
	PaidMinor int    `json:"paidMinor"`
}

// PrivatePackOffers records an immutable offer per resolved payer and request.
// Assign must return the existing offer on identical retry and reject reuse
// of that identifier with different commercial terms.
type PrivatePackOffers interface {
	Assign(ctx context.Context, payerID, adminID string, offer AssignedPrivatePackOffer, at time.Time) (AssignedPrivatePackOffer, error)
}

func (s *Service) AssignPrivatePackOffer(ctx context.Context, adminID string, req AssignPrivatePackOfferRequest) (AssignedPrivatePackOffer, error) {
	if s.cfg.Users == nil || s.cfg.PrivatePackOffers == nil {
		return AssignedPrivatePackOffer{}, ErrUnavailable
	}
	email, err := NormalizeEmail(req.Email)
	list, offerErr := showpurchase.SelectOffer(req.Plan, "0")
	if err != nil || offerErr != nil || list.Recurring() ||
		adminID == "" || req.UserID == "" || !showpurchase.ValidPrivatePackOfferID(req.RequestID) ||
		req.PaidMinor < 50 || req.PaidMinor >= list.PaidCents {
		return AssignedPrivatePackOffer{}, fmt.Errorf("%w: private pack offer", ErrBadRequest)
	}
	uid, found, err := s.cfg.Users.FindUserByEmail(ctx, email)
	if err != nil {
		return AssignedPrivatePackOffer{}, ErrUnavailable
	}
	if !found || uid != req.UserID {
		return AssignedPrivatePackOffer{}, fmt.Errorf("%w: account lookup changed", ErrBadRequest)
	}
	users, err := s.cfg.Users.ReadUsers(ctx, []string{uid})
	if err != nil {
		return AssignedPrivatePackOffer{}, ErrUnavailable
	}
	if user := users[uid]; user.UserID != uid || !user.EmailVerified {
		return AssignedPrivatePackOffer{}, fmt.Errorf("%w: account must have a verified sign-in email", ErrBadRequest)
	}

	return s.cfg.PrivatePackOffers.Assign(ctx, uid, adminID, AssignedPrivatePackOffer{
		ID: req.RequestID, Plan: req.Plan, PaidMinor: req.PaidMinor,
	}, s.cfg.Now())
}
