// Copyright 2026 Sneat.app

package api4askstage

import (
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// PathStartVideoShow exposes the existing opt-in founder-test video step.
// Production room/stream wiring and timing/recovery approval remain separate.
const PathStartVideoShow = "start_video_show"

// VideoStartBody carries an ephemeral destination; it is never stored or logged.
type VideoStartBody struct {
	SpaceID string `json:"spaceID"`
	ShowID  string `json:"showID"`
	Target  struct {
		URL string `json:"url"`
		Key string `json:"key"`
	} `json:"target"`
}

func (a *API) startVideoShow(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4askstage.Caller, b VideoStartBody) (int, any, error) {
		show, err := f.StartVideoShow(r.Context(), c, facade4askstage.VideoStartRequest{
			ShowRequest: facade4askstage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID},
			Target:      facade4askstage.StreamTarget{URL: b.Target.URL, Key: b.Target.Key},
		})
		// An arbitrary port/storage error may contain destination credentials.
		// Preserve its public unavailable answer without logging the raw error.
		if err != nil && classify(err) == unavailable {
			err = facade4askstage.ErrRoomUnavailable
		}
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}
