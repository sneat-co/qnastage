// Copyright 2026 Sneat.app

package api4amastage

import (
	"net/http"

	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// PathStreamChannels is GET stream_channels?spaceID=: the go-live picker's
// linked channels (saved destinations without key material, backgrounds)
// and the built-in presets, for the Space's owner and admins.
const PathStreamChannels = "stream_channels"

// The go-live picture's refusals (stream picture lane contract, section 3).
// None wraps another facade error, so appending keeps errorTable's order.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4amastage.ErrChannelNotLinked, apiError{http.StatusConflict, "channel_not_linked", "This channel is not linked here. Link it on the channel page.", 0, ""}},
		{facade4amastage.ErrChannelNotFound, apiError{http.StatusNotFound, "channel_not_found", "This channel no longer exists. Pick another channel.", 0, ""}},
		{facade4amastage.ErrChannelForbidden, apiError{http.StatusForbidden, "channel_forbidden", "You can't stream to this channel. Ask its owner to link it here.", 0, ""}},
		{facade4amastage.ErrStreamKeyUnreadable, apiError{http.StatusConflict, "stream_key_unreadable", "We could not use the saved key. Paste it again.", 0, ""}},
		{facade4amastage.ErrVerticalDestinationMissing, apiError{http.StatusBadRequest, "vertical_destination_missing", "Add a vertical (portrait) destination to also stream vertical.", 0, ""}},
		{facade4amastage.ErrTooManySpaceChannels, apiError{http.StatusConflict, "limit_reached", "A Space links at most 5 channels.", 0, "channels"}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}

func (a *API) streamChannels(w http.ResponseWriter, r *http.Request, f *facade4amastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4amastage.Caller) (*facade4amastage.StreamChannelsAnswer, error) {
		answer, err := f.SpaceStreamChannels(r.Context(), c, coretypes.SpaceID(r.URL.Query().Get("spaceID")))
		if err != nil && classify(err) == unavailable {
			err = facade4amastage.ErrRoomUnavailable // never log a port's raw error
		}
		return answer, err
	})
}
