package api4askstage

import (
	"context"
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

type boostBody[I any] struct {
	Code           string `json:"code"`
	QuestionID     string `json:"questionID"`
	ExpectedUserID string `json:"expectedUserID"`
	Input          I      `json:"input"`
}

type boostList struct {
	Cursor string `json:"cursor"`
}
type boostOrder struct {
	OrderID   string `json:"orderID"`
	RequestID string `json:"requestID"`
}
type boostPurchase struct {
	RequestID string        `json:"requestID"`
	Offer     p.CreditOffer `json:"offer"`
}
type boostReserve struct {
	OrderID   string `json:"orderID"`
	RequestID string `json:"requestID"`
	Units     int64  `json:"units"`
}
type boostRelease struct {
	OrderID   string `json:"orderID"`
	RequestID string `json:"requestID"`
	Units     int64  `json:"units"`
	ReleaseID string `json:"releaseID"`
}

func boostPost[I, O any](a *API, step func(context.Context, p.CreditBuyer, p.CreditTarget, I) (O, error)) func(http.ResponseWriter, *http.Request, *facade4askstage.Facade) {
	return func(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4askstage.Caller, b boostBody[I]) (O, error) {
			buyer, target, err := f.BoostTarget(r.Context(), a.full(r, c), b.ExpectedUserID, b.Code, b.QuestionID)
			if err != nil {
				var zero O
				return zero, err
			}
			return step(r.Context(), buyer, target, b.Input)
		})
	}
}

// eligibleBoostOffer is AskStage's approved sale policy. Reservation quantity is independent.
func eligibleBoostOffer(o p.CreditOffer) bool {
	return o.Currency == "EUR" && o.Units >= 50 && o.AmountMinor > 0 && o.AmountMinor%10 == 0 && o.AmountMinor/10 == o.Units
}

type boostOfferAnswer struct {
	p.CreditOffer
	Available bool `json:"available"`
}

func (a *API) boostRoutes(post func(string, func(http.ResponseWriter, *http.Request, *facade4askstage.Facade))) {
	credits := a.options.TestAudienceCredits
	post("question_boost_offer", boostPost(a, func(_ context.Context, _ p.CreditBuyer, _ p.CreditTarget, _ struct{}) (boostOfferAnswer, error) {
		o := credits.CreditOffer()
		if !eligibleBoostOffer(o) {
			return boostOfferAnswer{}, nil
		}
		return boostOfferAnswer{CreditOffer: o, Available: true}, nil
	}))
	post("question_boost_lots", boostPost(a, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, i boostList) (p.AudienceCreditPage, error) {
		return credits.ListCredits(ctx, b, t, i.Cursor)
	}))
	post("question_boost_status", boostPost(a, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, i boostOrder) (p.AudienceCreditLot, error) {
		if (i.OrderID == "") == (i.RequestID == "") {
			return p.AudienceCreditLot{}, facade4askstage.ErrBadRequest
		}
		if i.RequestID != "" {
			return credits.CreditStatusByRequest(ctx, b, t, i.RequestID)
		}
		return credits.CreditStatus(ctx, b, t, i.OrderID)
	}))
	post("checkout_question_credits", boostPost(a, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, i boostPurchase) (p.AudienceCreditCheckout, error) {
		if !eligibleBoostOffer(i.Offer) {
			return p.AudienceCreditCheckout{}, facade4askstage.ErrBadRequest
		}
		return credits.CheckoutCredits(ctx, b, t, i.RequestID, i.Offer)
	}))
	post("reserve_question_boost", boostPost(a, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, i boostReserve) (p.AudienceCreditLot, error) {
		return credits.ReserveCredits(ctx, b, t, i.OrderID, i.RequestID, i.Units)
	}))
	post("release_question_boost", boostPost(a, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, i boostRelease) (p.AudienceCreditLot, error) {
		return credits.ReleaseCredits(ctx, b, t, i.OrderID, i.RequestID, i.Units, i.ReleaseID)
	}))
}
