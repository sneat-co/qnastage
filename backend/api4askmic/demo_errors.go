package api4askmic

import (
	"errors"
	"net/http"
	"time"

	"github.com/sneat-co/askmic/backend/facade4askmic"
)

// The viewer and demo refusals (no-RTMP + demo API contract, items 5, 7, 8).
// None wraps another facade error, so appending keeps errorTable's order.
func init() {
	for _, row := range []struct {
		err error
		e   apiError
	}{
		{facade4askmic.ErrViewerLimit, apiError{http.StatusConflict, "viewer_limit", "A show can have up to 20 viewers.", 0, ""}},
		{facade4askmic.ErrDemoViewerLimit, apiError{http.StatusConflict, "viewer_limit", "A demo can have up to 2 viewers.", 0, ""}},
		{facade4askmic.ErrDemoCohostLimit, apiError{http.StatusConflict, "demo_cohost_limit", "A demo has at most one co-host or moderator.", 0, ""}},
		{facade4askmic.ErrDemoVideoQuestionLimit, apiError{http.StatusConflict, "demo_video_question_limit", "A demo plays at most 2 video questions.", 0, ""}},
		{facade4askmic.ErrDemoPoolFull, apiError{http.StatusConflict, "demo_pool_full", "All free demos of the last 24 hours are used.", 0, ""}},
		{facade4askmic.ErrDemoAccountUsed, apiError{http.StatusConflict, "demo_account_used", "Your free demo is used.", 0, ""}},
		{facade4askmic.ErrRoomNotOpen, apiError{http.StatusConflict, "room_not_open", "The host has not opened this demo room yet.", 0, ""}},
		{facade4askmic.ErrDemoGuestLimit, apiError{http.StatusConflict, "demo_guest_limit", "A demo puts at most 2 guests on air.", 0, ""}},
	} {
		errorTable = append(errorTable, struct {
			errs []error
			e    apiError
		}{[]error{row.err}, row.e})
	}
}

// demoRefusalTimes adds the time the next free demo opens to its refusal.
func demoRefusalTimes(err error, d *ErrorDetail) {
	var u *facade4askmic.DemoUnavailable
	if !errors.As(err, &u) {
		return
	}
	at := u.NextAt.UTC().Format(time.RFC3339)
	if errors.Is(u.Reason, facade4askmic.ErrDemoAccountUsed) {
		d.NextEligibleAt = at
	} else {
		d.NextFreeAt = at
	}
}

// PathDemoSlots is GET demo_slots (contract item 3), for any signed-in caller.
const PathDemoSlots = "demo_slots"

func (a *API) demoSlots(w http.ResponseWriter, r *http.Request, f *facade4askmic.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4askmic.Caller) (*facade4askmic.DemoSlotsAnswer, error) {
		return f.DemoSlots(r.Context(), c)
	})
}
