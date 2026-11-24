package api4qnastage

import (
	"context"
	"errors"
	"net/http"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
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

// boostPost runs a buyer's step, telling it whether the show is enrolled for
// boosts. A step that moves money in (checkout, a reservation) passes refuse
// and is refused outside the enrolment; the offer answers release-only there,
// and reads and a release always run, so reserved credits can return.
func boostPost[I, O any](a *API, refuse bool, step func(context.Context, p.CreditBuyer, p.CreditTarget, bool, I) (O, error)) func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade) {
	return func(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b boostBody[I]) (O, error) {
			var zero O
			buyer, target, err := f.BoostTarget(r.Context(), a.full(r, c), b.ExpectedUserID, b.Code, b.QuestionID)
			if err != nil {
				return zero, err
			}
			enrolled := f.BoostEnrolled(target)
			if refuse && !enrolled {
				return zero, facade4qnastage.ErrInvalidState
			}
			return step(r.Context(), buyer, target, enrolled, b.Input)
		})
	}
}

// eligibleBoostOffer is QnAStage's approved sale policy. Reservation quantity is independent.
func eligibleBoostOffer(o p.CreditOffer) bool {
	return o.Currency == "EUR" && o.Units >= 50 && o.AmountMinor > 0 && o.AmountMinor%10 == 0 && o.AmountMinor/10 == o.Units
}

type boostOfferAnswer struct {
	p.CreditOffer
	Available bool `json:"available"`
	// ReleaseOnly: the show is not enrolled for boosts. Nothing can be bought
	// or reserved, but the viewer's credits can still be read and released.
	ReleaseOnly bool `json:"releaseOnly,omitempty"`
}

func (a *API) boostRoutes(post func(string, func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade))) {
	credits := a.options.TestAudienceCredits
	post("question_boost_offer", boostPost(a, false, func(_ context.Context, _ p.CreditBuyer, _ p.CreditTarget, enrolled bool, _ struct{}) (boostOfferAnswer, error) {
		if !enrolled {
			return boostOfferAnswer{ReleaseOnly: true}, nil
		}
		o := credits.CreditOffer()
		if !eligibleBoostOffer(o) {
			return boostOfferAnswer{}, nil
		}
		return boostOfferAnswer{CreditOffer: o, Available: true}, nil
	}))
	post("question_boost_lots", boostPost(a, false, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, _ bool, i boostList) (p.AudienceCreditPage, error) {
		return credits.ListCredits(ctx, b, t, i.Cursor)
	}))
	post("question_boost_hidden", func(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b boostBody[struct{}]) (boostHeldAnswer, error) {
			buyer, hidden, err := f.BoostHiddenQuestions(r.Context(), a.full(r, c), b.ExpectedUserID, b.Code)
			if err != nil {
				return boostHeldAnswer{}, err
			}
			held := boostHeldAnswer{Questions: []facade4qnastage.BoostHiddenQuestion{}}
			for _, q := range hidden {
				ok, err := holdsReservation(r.Context(), credits, buyer, q.Target)
				if err != nil {
					return boostHeldAnswer{}, err
				}
				if ok {
					held.Questions = append(held.Questions, q)
				}
			}
			return held, nil
		})
	})
	post("question_boost_status", boostPost(a, false, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, _ bool, i boostOrder) (p.AudienceCreditLot, error) {
		if (i.OrderID == "") == (i.RequestID == "") {
			return p.AudienceCreditLot{}, facade4qnastage.ErrBadRequest
		}
		if i.RequestID != "" {
			return credits.CreditStatusByRequest(ctx, b, t, i.RequestID)
		}
		return credits.CreditStatus(ctx, b, t, i.OrderID)
	}))
	post("checkout_question_credits", boostPost(a, true, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, _ bool, i boostPurchase) (p.AudienceCreditCheckout, error) {
		if !eligibleBoostOffer(i.Offer) {
			return p.AudienceCreditCheckout{}, facade4qnastage.ErrBadRequest
		}
		return credits.CheckoutCredits(ctx, b, t, i.RequestID, i.Offer)
	}))
	post("reserve_question_boost", boostPost(a, true, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, _ bool, i boostReserve) (p.AudienceCreditLot, error) {
		return credits.ReserveCredits(ctx, b, t, i.OrderID, i.RequestID, i.Units)
	}))
	post("release_question_boost", boostPost(a, false, func(ctx context.Context, b p.CreditBuyer, t p.CreditTarget, _ bool, i boostRelease) (p.AudienceCreditLot, error) {
		return credits.ReleaseCredits(ctx, b, t, i.OrderID, i.RequestID, i.Units, i.ReleaseID)
	}))
}

// boostHeldAnswer lists the hidden questions on which the caller holds a
// reserved credit lot (the public lists leave hidden questions out).
type boostHeldAnswer struct {
	Questions []facade4qnastage.BoostHiddenQuestion `json:"questions"`
}

// maxHeldCreditPages bounds the lot pages read for one hidden question.
const maxHeldCreditPages = 10

// errHeldCreditsIncomplete: more lot pages remain than are read. A reservation
// beyond them must never read as "not held", so the request fails (retryable).
var errHeldCreditsIncomplete = errors.New("qnastage: the credit lots of a hidden question exceed the pages read")

func holdsReservation(ctx context.Context, credits p.AudienceCredits, b p.CreditBuyer, t p.CreditTarget) (bool, error) {
	cursor := ""
	for range maxHeldCreditPages {
		page, err := credits.ListCredits(ctx, b, t, cursor)
		if err != nil {
			return false, err
		}
		for _, l := range page.Lots {
			if l.ReservationState == "reserved" {
				return true, nil
			}
		}
		if page.Next == "" {
			return false, nil
		}
		cursor = page.Next
	}
	return false, errHeldCreditsIncomplete
}
