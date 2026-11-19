package api4askstage

import (
	"net/http"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// The viewer and demo refusals (no-RTMP + demo API contract, items 5, 7, 8).
// None wraps another facade error, so appending keeps errorTable's order.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4askstage.ErrViewerLimit, apiError{http.StatusConflict, "viewer_limit", "A show can have up to 20 viewers.", 0, ""}},
		{facade4askstage.ErrDemoCohostLimit, apiError{http.StatusConflict, "demo_cohost_limit", "A demo has at most one co-host or moderator.", 0, ""}},
		{facade4askstage.ErrDemoVideoQuestionLimit, apiError{http.StatusConflict, "demo_video_question_limit", "A demo plays at most 2 video questions.", 0, ""}},
		{facade4askstage.ErrDemoGuestLimit, apiError{http.StatusConflict, "demo_guest_limit", "A demo puts at most 2 guests on air.", 0, ""}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}
