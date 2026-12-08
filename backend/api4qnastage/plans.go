package api4qnastage

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The five staff routes of a planning show (backstage
// docs/qnastage/SHOW_RECORD_SHEET.md, Sheet 1a, R5, approved 2026-11-15).
// They are signed in and answer private, no-store. Only the Space's owner and
// admins act; everyone else, unsigned callers included (instead of the usual
// 401, so the routes reveal nothing), gets the 404 of a show that does not
// exist, byte for byte the signed-in routes' unknown-code answer. These are
// the only routes that answer a Space ID and an account ID (createdBy), and
// only to the Space's owner and admins.
const (
	PathCreateShow    = "create_show"
	PathEditShow      = "edit_show"
	PathDeleteShow    = "delete_show"
	PathPlanningShows = "planning_shows"
	// PathEndedShows is GET ended_shows?spaceID=: Studio's Completed list.
	PathEndedShows = "ended_shows"
	PathShowByCode = "show_by_code"
	// The dating routes (Sheet 1b, approved 2026-11-15), under the same rules.
	PathSetShowDate    = "set_show_date"
	PathChangeShowDate = "change_show_date"
	PathRemoveShowDate = "remove_show_date"
	// Publish (Sheet 1c, approved 2026-11-15), under the same rules.
	PathPublishShow = "publish_show"
	// The organiser's cancel before live of an unpaid show (the owner,
	// 2026-11-15; docs/slice8-plan.md), under the same rules.
	PathCancelShow = "cancel_show"
	// Going live for a text show (Sheet 1d, G1/C-5; docs/slice10-plan.md),
	// under the same rules.
	PathStartShow = "start_show"
)

// staffCaller is caller for the planning routes: a missing or refused sign-in
// answers ErrShowNotFound. A host without a verifier stays unavailable.
func staffCaller(w http.ResponseWriter, r *http.Request) (*http.Request, facade4qnastage.Caller, error) {
	r, c, err := caller(w, r)
	if err != nil && !errors.Is(err, errNoVerifier) {
		err = facade4qnastage.ErrShowNotFound
	}
	return r, c, err
}

// planGet runs a planning read with its caller.
func planGet[T any](w http.ResponseWriter, r *http.Request, read func(*http.Request, facade4qnastage.Caller) (T, error)) {
	r, c, err := staffCaller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	answer, err := read(r, c)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, answer)
}

// planPost decodes the body (at most max bytes) after sign-in and runs the
// step, which answers the status with its answer.
func planPost[B any](w http.ResponseWriter, r *http.Request, max int64, step func(*http.Request, facade4qnastage.Caller, B) (int, any, error)) {
	r, c, err := staffCaller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	var body B
	if err := decodeBodyMax(w, r, &body, max); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	status, answer, err := step(r, c, body)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, status, perUser, answer)
}

// ShowAnswer is a staff route's show.
type ShowAnswer struct {
	Show *facade4qnastage.PlannedShow `json:"show"`
}

// ShowsAnswer is planning_shows' answer: the Space's plans, newest first.
type ShowsAnswer struct {
	Shows []*facade4qnastage.PlannedShow `json:"shows"`
}

// ChannelBody is create_show's channel.
type ChannelBody struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelID,omitempty"`
	Handle    string `json:"handle"`
}

// SettingsBody is create_show's settings. Counters, the audience choice, is
// optional: left out it is 10, "small" (Sheet 1c, P3).
type SettingsBody struct {
	Visibility    string `json:"visibility,omitempty"`
	CallerSeconds int    `json:"callerSeconds"`
	Counters      *int   `json:"counters,omitempty"`
}

// LevelBody is create_show's and edit_show's level (Sheet 1c, P1).
type LevelBody struct {
	Kind string `json:"kind"`
	// Demo makes a video plan a demo show (L36).
	Demo bool `json:"demo,omitempty"`
}

// demo is the demo choice a body names: nil when it names no level.
func (b *LevelBody) demo() *bool {
	if b == nil {
		return nil
	}
	return &b.Demo
}

// kind is the level kind a body asks for: nil when it names no level.
func (b *LevelBody) kind() *string {
	if b == nil {
		return nil
	}
	return &b.Kind
}

// CreateShowBody is POST create_show's body (T0, R4). Level is optional:
// left out it is text (T-1).
type CreateShowBody struct {
	SpaceID     string        `json:"spaceID"`
	RequestID   string        `json:"requestID"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	Slug        string        `json:"slug,omitempty"`
	Channel     *ChannelBody  `json:"channel,omitempty"`
	Settings    *SettingsBody `json:"settings"`
	Level       *LevelBody    `json:"level,omitempty"`
	// ReferralCodes are the public referral codes the browser kept: at most
	// 10, never a join invite or a PIN (the facade checks them).
	ReferralCodes []ReferralCodeBody `json:"referralCodes,omitempty"`
}

// ReferralCodeBody is one of create_show's referral codes.
type ReferralCodeBody struct {
	Code   string `json:"code"`
	Source string `json:"source,omitempty"`
	At     string `json:"at"`
}

// referralCodes preserves the raw list length for the facade's cap. A bad
// timestamp leaves a zero time, which the facade omits from referral work.
func referralCodes(body []ReferralCodeBody) facade4qnastage.ReferralCodes {
	var codes facade4qnastage.ReferralCodes
	for _, c := range body {
		at, _ := time.Parse(time.RFC3339, c.At)
		codes = append(codes, facade4qnastage.ReferralCode{Code: c.Code, Source: c.Source, At: at})
	}
	return codes
}

// createShow is POST create_show: 201 with a new plan, 200 with the show a
// repeat of the same request finds, in whatever state it is now.
func (a *API) createShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b CreateShowBody) (int, any, error) {
		// Settings are content: a new show without them is refused by the
		// facade (no tallies), a repeat returns the first show.
		req := facade4qnastage.CreateShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), RequestID: b.RequestID, Title: b.Title, Description: b.Description, Slug: b.Slug, Level: b.Level.kind(), Demo: b.Level.demo() != nil && *b.Level.demo(),
			ReferralCodes: referralCodes(b.ReferralCodes)}
		if st := b.Settings; st != nil {
			req.Visibility, req.CallerSeconds, req.Counters = st.Visibility, st.CallerSeconds, st.Counters
		}
		if b.Channel != nil {
			req.Channel = &dbo4qnastage.ShowChannel{Platform: b.Channel.Platform, ChannelID: b.Channel.ChannelID, Handle: b.Channel.Handle}
		}
		show, created, err := f.CreateShow(r.Context(), c, req)
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		return status, ShowAnswer{Show: show}, err
	})
}

// EditShowBody is POST edit_show's body: a field left out is kept.
type EditShowBody struct {
	Channel     *dbo4qnastage.ShowChannel `json:"channel,omitempty"`
	SpaceID     string                    `json:"spaceID"`
	ShowID      string                    `json:"showID"`
	Title       *string                   `json:"title,omitempty"`
	Description *string                   `json:"description,omitempty"`
	Slug        *string                   `json:"slug,omitempty"`
	Level       *LevelBody                `json:"level,omitempty"`
}

func (a *API) editShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxPlanBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b EditShowBody) (int, any, error) {
		show, err := f.EditShow(r.Context(), c, facade4qnastage.EditShowRequest{Channel: b.Channel,
			ShowRequest: facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID}, Title: b.Title, Description: b.Description, Slug: b.Slug, Level: b.Level.kind(), Demo: b.Level.demo()})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}

// ShowRefBody is POST delete_show's body.
type ShowRefBody struct {
	SpaceID string `json:"spaceID"`
	ShowID  string `json:"showID"`
}

// deleteShow is POST delete_show: 200 {}, also when the show is already gone.
func (a *API) deleteShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowRefBody) (int, any, error) {
		err := f.DeleteShow(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID})
		return http.StatusOK, struct{}{}, err
	})
}

// planningShows is GET planning_shows?spaceID=.
func (a *API) planningShows(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (ShowsAnswer, error) {
		shows, err := f.PlanningShows(r.Context(), c, coretypes.SpaceID(r.URL.Query().Get("spaceID")))
		return ShowsAnswer{Shows: shows}, err
	})
}

// endedShows is GET ended_shows?spaceID=: Studio's Completed list, the
// Space's ended shows, most recently ended first.
func (a *API) endedShows(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (ShowsAnswer, error) {
		shows, err := f.EndedShows(r.Context(), c, coretypes.SpaceID(r.URL.Query().Get("spaceID")))
		return ShowsAnswer{Shows: shows}, err
	})
}

// showByCode is GET show_by_code?code=: the planned page's data.
func (a *API) showByCode(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (ShowAnswer, error) {
		show, err := f.ShowByCode(r.Context(), c, r.URL.Query().Get("code"))
		return ShowAnswer{Show: show}, err
	})
}

// ShowDateBody is set_show_date's and change_show_date's body: the calendar
// entry's slot (Sheet 1b, D1), by Calendarius's names.
type ShowDateBody struct {
	SpaceID         string `json:"spaceID"`
	ShowID          string `json:"showID"`
	Date            string `json:"date"`
	Time            string `json:"time"`
	TimeZone        string `json:"timeZone"`
	UTCOffset       string `json:"utcOffset"`
	DurationMinutes int    `json:"durationMinutes"`
}

func (b ShowDateBody) request() facade4qnastage.ShowDateRequest {
	return facade4qnastage.ShowDateRequest{
		ShowRequest: facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID},
		Schedule:    facade4qnastage.ShowSchedule{Date: b.Date, Time: b.Time, TimeZone: b.TimeZone, UTCOffset: b.UTCOffset, DurationMinutes: b.DurationMinutes},
	}
}

// dateRoute is POST set_show_date or change_show_date: 200 {show} with its
// new date.
func dateRoute(step func(*facade4qnastage.Facade, context.Context, facade4qnastage.Caller, facade4qnastage.ShowDateRequest) (*facade4qnastage.PlannedShow, error)) func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade) {
	return func(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
		planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowDateBody) (int, any, error) {
			show, err := step(f, r.Context(), c, b.request())
			return http.StatusOK, ShowAnswer{Show: show}, err
		})
	}
}

// removeShowDate is POST remove_show_date: 200 {show}, also when the plan had
// no date.
func (a *API) removeShowDate(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowRefBody) (int, any, error) {
		show, err := f.RemoveShowDate(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}

// publishShow is POST publish_show (Sheet 1c, B): 200 {show}, scheduled, with
// its date; a show already published answers as it is now.
func (a *API) publishShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowRefBody) (int, any, error) {
		show, err := f.PublishShow(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}

// cancelShow is POST cancel_show (docs/slice8-plan.md): 200 {show},
// cancelled, without a date; a show already cancelled answers as it is.
func (a *API) cancelShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowRefBody) (int, any, error) {
		show, err := f.CancelShow(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}

// startShow is POST start_show (Sheet 1d, A; docs/slice10-plan.md): 200
// {show}, live, with its date; a show already live answers as it is now.
func (a *API) startShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	planPost(w, r, MaxBodyBytes, func(r *http.Request, c facade4qnastage.Caller, b ShowRefBody) (int, any, error) {
		show, err := f.StartShow(r.Context(), c, facade4qnastage.ShowRequest{SpaceID: coretypes.SpaceID(b.SpaceID), ShowID: b.ShowID})
		return http.StatusOK, ShowAnswer{Show: show}, err
	})
}
