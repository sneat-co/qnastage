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

type videoTargetBody struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

func (b *videoTargetBody) target() *facade4askstage.StreamTarget {
	if b == nil { // omitted or null
		return nil
	}
	return &facade4askstage.StreamTarget{URL: b.URL, Key: b.Key}
}

// VideoChannelBody names a linked videostreaming channel.
type VideoChannelBody struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelID"`
}

// VideoBackgroundBody is a preset or a channel background (or neither).
type VideoBackgroundBody struct {
	Preset       string `json:"preset,omitempty"`
	BackgroundID string `json:"backgroundID,omitempty"`
}

// VideoStartBody carries ephemeral pasted destinations (never stored or
// logged) or a channel's saved destinationIDs, plus the picture: vertical
// and background.
type VideoStartBody struct {
	SpaceID        string               `json:"spaceID"`
	ShowID         string               `json:"showID"`
	Target         *videoTargetBody     `json:"target,omitempty"`
	SecondTarget   *videoTargetBody     `json:"secondTarget,omitempty"`
	VerticalTarget *videoTargetBody     `json:"verticalTarget,omitempty"`
	Channel        *VideoChannelBody    `json:"channel,omitempty"`
	DestinationIDs []string             `json:"destinationIDs,omitempty"`
	Vertical       bool                 `json:"vertical,omitempty"`
	Background     *VideoBackgroundBody `json:"background,omitempty"`
}

func (a *API) startVideoShow(w http.ResponseWriter, r *http.Request, f *facade4askstage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4askstage.Caller, b VideoStartBody) (int, any, error) {
		req := facade4askstage.VideoStartRequest{
			ShowRequest: facade4askstage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID},
			// Target omitted or null: go live without streaming (L35).
			Target: b.Target.target(), SecondTarget: b.SecondTarget.target(), VerticalTarget: b.VerticalTarget.target(),
			DestinationIDs: b.DestinationIDs, Vertical: b.Vertical,
		}
		if b.Channel != nil {
			req.Channel = &facade4askstage.ChannelChoice{Platform: b.Channel.Platform, ChannelID: b.Channel.ChannelID}
		}
		if b.Background != nil {
			req.Background = facade4askstage.BackgroundChoice{Preset: b.Background.Preset, BackgroundID: b.Background.BackgroundID}
		}
		show, err := f.StartVideoShow(r.Context(), c, req)
		// An arbitrary port/storage error may contain destination credentials.
		// Preserve its public unavailable answer without logging the raw error.
		if err != nil && classify(err) == unavailable {
			err = facade4askstage.ErrRoomUnavailable
		}
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}
