package api4amastage

import (
	"net/http"

	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const PathConfirmShowAudience = "confirm_show_audience"

type confirmAudienceBody struct {
	SpaceID     coretypes.SpaceID        `json:"spaceID"`
	ShowID      string                   `json:"showID"`
	Channel     dbo4amastage.ShowChannel `json:"channel"`
	Subscribers *int64                   `json:"subscribers"`
}

func (a *API) confirmShowAudience(w http.ResponseWriter, r *http.Request, facade *f.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, caller f.Caller, b confirmAudienceBody) (int, any, error) {
		err := facade.ConfirmShowAudience(r.Context(), caller, f.ConfirmShowAudienceRequest{
			ShowRequest: f.ShowRequest{SpaceID: b.SpaceID, ShowID: b.ShowID}, Channel: b.Channel, Subscribers: b.Subscribers,
		})
		return http.StatusOK, struct{}{}, err
	})
}
