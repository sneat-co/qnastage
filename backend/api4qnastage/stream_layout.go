package api4qnastage

import (
	"net/http"

	q "github.com/sneat-co/qnastage/backend/facade4qnastage"
)

const PathSetStreamLayout = "set_stream_layout"

type streamLayoutBody struct {
	Code   string               `json:"code"`
	Preset q.StreamLayoutPreset `json:"preset"`
}

type streamLayoutAnswer struct {
	VerticalStopped bool `json:"verticalStopped,omitempty"`
}

func (a *API) setStreamLayout(w http.ResponseWriter, r *http.Request, f *q.Facade) {
	signedInPost(w, r, func(r *http.Request, caller q.Caller, body streamLayoutBody) (streamLayoutAnswer, error) {
		switch err := f.SetStreamLayoutByCode(r.Context(), caller, body.Code, body.Preset); err {
		case nil:
			return streamLayoutAnswer{}, nil
		case q.ErrVerticalStreamFailed:
			return streamLayoutAnswer{VerticalStopped: true}, nil
		case q.ErrStreamFailed:
			return streamLayoutAnswer{}, q.ErrRoomUnavailable
		default:
			return streamLayoutAnswer{}, err
		}
	})
}
