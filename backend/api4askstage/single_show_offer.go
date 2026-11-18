package api4askstage

import (
	"net/http"
	"time"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const PathSingleShowOffer = "single_show_offer"

type singleShowSelection struct {
	SpaceID coretypes.SpaceID `json:"spaceID"`
	ShowID  string            `json:"showID"`
	Tier    string            `json:"tier"`
}

type singleShowQuote struct {
	singleShowSelection
	PriceCents     int       `json:"priceCents"`
	Currency       string    `json:"currency"`
	ScheduledStart time.Time `json:"scheduledStart"`
}

func (a *API) singleShowOffer(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4askstage.Caller, b singleShowSelection) (int, any, error) {
		offer, err := f.QuoteSingleShow(r.Context(), c, facade4askstage.ShowRequest{SpaceID: b.SpaceID, ShowID: b.ShowID}, b.Tier, a.options.SingleShowAudience)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, singleShowQuote{
			singleShowSelection: singleShowSelection{SpaceID: offer.Show.SpaceID, ShowID: offer.Show.ShowID, Tier: offer.Tier},
			PriceCents:          offer.PriceCents,
			Currency:            offer.Currency,
			ScheduledStart:      offer.ScheduledStart,
		}, nil
	})
}
