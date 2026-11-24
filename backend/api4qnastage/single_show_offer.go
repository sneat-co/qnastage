package api4qnastage

import (
	"net/http"
	"time"

	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const PathSingleShowOffer = "single_show_offer"

type singleShowSelection struct {
	SpaceID coretypes.SpaceID `json:"spaceID"`
	ShowID  string            `json:"showID"`
	Tier    string            `json:"tier"`
	// Demo asks for the EUR 5 demo (L37); it must match the show.
	Demo bool `json:"demo,omitempty"`
	// DiscountCodes are the first-purchase discount IDs the organizer
	// presents (a voucher and/or a code).
	DiscountCodes []string `json:"discountCodes,omitempty"`
}

type singleShowQuote struct {
	singleShowSelection
	PriceCents     int       `json:"priceCents"`
	Currency       string    `json:"currency"`
	ScheduledStart time.Time `json:"scheduledStart"`
}

func (a *API) singleShowOffer(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b singleShowSelection) (int, any, error) {
		if a.options.SingleShowCheckout != nil {
			quote, err := f.QuoteSingleShowCheckoutDiscounted(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: b.SpaceID, ShowID: b.ShowID}, b.Tier, b.DiscountCodes)
			if err == nil && quote.Demo != b.Demo {
				err = showpurchase.ErrPurchaseQuoteChanged
			}
			if err != nil {
				return 0, nil, err
			}
			return http.StatusOK, singleShowCheckoutQuoteAnswer{SpaceID: quote.Show.SpaceID, ShowID: quote.Show.ShowID, Channel: quoteChannel(quote.Channel), Tier: quote.Tier, PriceCents: quote.PriceCents, Currency: quote.Currency, ScheduledStart: quote.ScheduledStart, QuoteRevision: quote.QuoteRevision, Terms: quote.Terms, Demo: quote.Demo, Discount: quote.Discount}, nil
		}
		offer, err := f.QuoteSingleShow(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: b.SpaceID, ShowID: b.ShowID}, b.Tier, a.options.SingleShowAudience)
		if err == nil && offer.Demo != b.Demo {
			err = showpurchase.ErrPurchaseQuoteChanged
		}
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, singleShowQuote{
			singleShowSelection: singleShowSelection{SpaceID: offer.Show.SpaceID, ShowID: offer.Show.ShowID, Tier: offer.Tier, Demo: offer.Demo},
			PriceCents:          offer.PriceCents,
			Currency:            offer.Currency,
			ScheduledStart:      offer.ScheduledStart,
		}, nil
	})
}
