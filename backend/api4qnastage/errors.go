package api4qnastage

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/logus"
)

// Errors of the HTTP layer itself.
var (
	errPurchasesUnavailable = errors.New("qnastage: purchase service unavailable")
	errBadBody              = errors.New("qnastage: the body is not one JSON object of the route's fields")
	errBodyTooLarge         = errors.New("qnastage: the body is over the cap")
	errNoRoute              = errors.New("qnastage: no such route")
	errNoVerifier           = errors.New("qnastage: the host has no sign-in verifier")
)

// methodNotAllowed is a known path asked with another method.
type methodNotAllowed struct{ allow string }

func (methodNotAllowed) Error() string { return "qnastage: method not allowed" }

// apiError is what a refusal answers: the status, a stable machine code and
// a fixed message. The facade's own text, IDs and stacks never reach a
// response.
type apiError struct {
	Status     int
	Code       string
	Message    string
	RetryAfter int // seconds; 0 sends no Retry-After
	// Limit names the limit a limit_reached refusal hit (Sheet 1a, R5).
	Limit string
}

// ErrorBody is every refusal's JSON body.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail is the refusal's machine code and safe message.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Limit is a limit_reached refusal's limit: create_show's "notStarted"
	// (20 shows not yet started) or "perDay" (50 created this UTC day), and
	// change_show_date's "moves" (2 start changes after Publish, Sheet 1b D4).
	Limit string `json:"limit,omitempty"`
	// NextFreeAt and NextEligibleAt are a free demo refusal's times
	// (demo_pool_full, demo_account_used; demo_errors.go).
	NextFreeAt     string `json:"nextFreeAt,omitempty"`
	NextEligibleAt string `json:"nextEligibleAt,omitempty"`
}

// errorTable maps every exported facade error, the platform's sign-in error
// and this layer's own to one answer (docs/slice4-plan.md, section 4). It is
// checked in order with errors.Is.
var errorTable = []struct {
	errs []error
	e    apiError
}{
	{[]error{showpurchase.ErrRedemptionAudienceExceedsBand}, apiError{http.StatusConflict, "redemption_audience_exceeds_band", "The available shows cover a smaller audience. Choose another purchase or channel.", 0, ""}},
	{[]error{showpurchase.ErrRedemptionAudienceUnverified}, apiError{http.StatusConflict, "redemption_audience_unverified", "We need to verify this show's audience before using a show.", 0, ""}},
	{[]error{showpurchase.ErrRedemptionAudienceUnavailable}, apiError{http.StatusServiceUnavailable, "redemption_audience_unavailable", "Audience verification is temporarily unavailable. Please try again.", 1, ""}},
	{[]error{facade4qnastage.ErrAskPageNotFound}, apiError{http.StatusNotFound, "ask_page_not_found", "This Ask page is unavailable.", 0, ""}},
	{[]error{facade4qnastage.ErrAskHandleTaken}, apiError{http.StatusConflict, "ask_handle_unavailable", "This Ask page handle is unavailable.", 0, ""}},
	{[]error{facade4qnastage.ErrShowSlugTaken}, apiError{http.StatusConflict, "show_slug_unavailable", "This show URL is already used on this Ask page.", 0, ""}},
	{[]error{facade4qnastage.ErrUnauthenticated, facade.ErrUnauthorized}, apiError{http.StatusUnauthorized, "unauthenticated", "Sign in to do this.", 0, ""}},
	{[]error{facade4qnastage.ErrBoostAccountRequired}, apiError{http.StatusForbidden, "boost_account_required", "Sign in with the same full account to manage question credits.", 0, ""}},
	{[]error{facade4qnastage.ErrNotPlatformAdmin}, apiError{http.StatusForbidden, "admin_only", "Only the platform admin can open this.", 0, ""}},
	{[]error{admin4qnastage.ErrUnavailable}, apiError{http.StatusServiceUnavailable, "admin_unavailable", "This admin section is not available on this server.", 0, ""}},
	{[]error{facade4qnastage.ErrFreeShowsNotYours}, apiError{http.StatusForbidden, "free_shows_not_yours", "This code is for another account or channel.", 0, ""}},
	{[]error{facade4qnastage.ErrFreeShowsEmailUnverified}, apiError{http.StatusForbidden, "email_not_verified", "Verify your email address, then claim the code again.", 0, ""}},
	{[]error{facade4qnastage.ErrFreeShowsChannelNotLinked}, apiError{http.StatusConflict, "channel_not_linked", "Link the channel to this team first.", 0, ""}},
	{[]error{facade4qnastage.ErrFreeShowsDiscountHeld}, apiError{http.StatusConflict, "discount_checkout_open", "Finish your open discounted checkout, or wait until its hold ends, then claim the code.", 0, ""}},
	{[]error{facade4qnastage.ErrFreeShowsUnavailable}, apiError{http.StatusServiceUnavailable, "free_shows_unavailable", "Free-show codes are not available right now.", 0, ""}},
	{[]error{discount4invitus.ErrFreeShowsNotFound}, apiError{http.StatusNotFound, "free_shows_not_found", "No such free-show code.", 0, ""}},
	{[]error{discount4invitus.ErrFreeShowsClaimed}, apiError{http.StatusConflict, "free_shows_claimed", "This code was already claimed.", 0, ""}},
	{[]error{discount4invitus.ErrFreeShowsClosed}, apiError{http.StatusGone, "free_shows_closed", "This code is revoked or expired.", 0, ""}},
	{[]error{discount4invitus.ErrBadFreeShows}, apiError{http.StatusBadRequest, "bad_request", "The request is not valid.", 0, ""}},
	{[]error{facade4qnastage.ErrForbidden}, apiError{http.StatusForbidden, "forbidden", "You are not on this show's team for this action.", 0, ""}},
	{[]error{facade4qnastage.ErrShowNotFound}, apiError{http.StatusNotFound, "show_not_found", "No show has this code.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInviteInvalid}, apiError{http.StatusNotFound, "guest_invite_invalid", "This invite link is not valid.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInviteClosed}, apiError{http.StatusGone, "guest_invite_closed", "This invite is no longer valid. Ask the host for a new link.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInviteNeedsAccount}, apiError{http.StatusForbidden, "full_sign_in_required", "Sign in with a full account to accept the invite.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInviteNotYet}, apiError{http.StatusConflict, "guest_invite_not_yet", "This show is not published yet. Open the link again once it is.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInviteLimit}, apiError{http.StatusConflict, "limit_reached", "This show has 20 live guest invites; revoke one first.", 0, "guestInvites"}},
	{[]error{facade4qnastage.ErrStageFull}, apiError{http.StatusConflict, "stage_full", "The stage is full: at most 6 people can be on air. Take someone off first.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestNotFound}, apiError{http.StatusNotFound, "guest_not_found", "This person is not a guest of this show.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestInvitesUnavailable}, apiError{http.StatusServiceUnavailable, "guest_invites_unavailable", "Guest invites are not available right now.", 0, ""}},
	{[]error{facade4qnastage.ErrChannelHandleNotFound}, apiError{http.StatusNotFound, "channel_not_found", "No channel answers to this link.", 0, ""}},
	{[]error{facade4qnastage.ErrChannelsUnavailable}, apiError{http.StatusServiceUnavailable, "channels_unavailable", "Channel links are not available right now.", 0, ""}},
	{[]error{discount4invitus.ErrDiscountNotFound, discount4invitus.ErrWrongTargetType}, apiError{http.StatusNotFound, "discount_not_found", "No such voucher or code.", 0, ""}},
	{[]error{facade4qnastage.ErrDiscountNotFound}, apiError{http.StatusNotFound, "discount_not_found", "No such voucher or code of yours.", 0, ""}},
	{[]error{facade4qnastage.ErrDiscountInUse, discount4invitus.ErrDiscountInUse}, apiError{http.StatusConflict, "discount_in_use", "This voucher is used or held by a checkout.", 0, ""}},
	{[]error{facade4qnastage.ErrDiscountsUnavailable}, apiError{http.StatusServiceUnavailable, "discounts_unavailable", "Discounts are not available right now.", 0, ""}},
	{[]error{facade4qnastage.ErrQuestionNotFound}, apiError{http.StatusNotFound, "question_not_found", "No such question in this show.", 0, ""}},
	{[]error{errNoRoute}, apiError{http.StatusNotFound, "not_found", "No such address.", 0, ""}},
	{[]error{facade4qnastage.ErrBadRequest, errBadBody, showpurchase.ErrInvalid, admin4qnastage.ErrBadRequest, founding4qnastage.ErrInvalid}, apiError{http.StatusBadRequest, "bad_request", "The request is not valid.", 0, ""}},
	{[]error{founding4qnastage.ErrCurrencyMismatch}, apiError{http.StatusBadRequest, "currency_mismatch", "Selected currency does not match your billing country.", 0, ""}},
	{[]error{founding4qnastage.ErrConsentRequired}, apiError{http.StatusBadRequest, "founding_consent_required", "Confirm permanent membership termination before refunding Founding credits.", 0, ""}},
	{[]error{founding4qnastage.ErrUnauthorized}, apiError{http.StatusForbidden, "forbidden", "You are not authorized for this Founding Membership operation.", 0, ""}},
	{[]error{founding4qnastage.ErrFourEyesViolation}, apiError{http.StatusForbidden, "four_eyes_violation", "Out-of-band refund approval requires a second operator.", 0, ""}},
	{[]error{founding4qnastage.ErrNotFound}, apiError{http.StatusNotFound, "founding_not_found", "Founding Membership record not found.", 0, ""}},
	{[]error{founding4qnastage.ErrTierSoldOut}, apiError{http.StatusConflict, "founding_tier_sold_out", "This Founding Membership tier is currently full.", 0, ""}},
	{[]error{founding4qnastage.ErrCampaignNotActive}, apiError{http.StatusConflict, "founding_campaign_inactive", "This Founding Membership campaign is not active.", 0, ""}},
	{[]error{founding4qnastage.ErrAlreadyMember}, apiError{http.StatusConflict, "founding_already_member", "Your account already holds a Founding Membership.", 0, ""}},
	{[]error{founding4qnastage.ErrRejoinBlocked}, apiError{http.StatusConflict, "founding_rejoin_blocked", "Founding Membership cannot be rejoined after a voluntary refund or lost dispute.", 0, ""}},
	{[]error{founding4qnastage.ErrUpgradeInvalid}, apiError{http.StatusConflict, "founding_upgrade_invalid", "This Founding Membership upgrade is not eligible.", 0, ""}},
	{[]error{founding4qnastage.ErrTransferBlocked}, apiError{http.StatusConflict, "founding_transfer_blocked", "Membership transfer is blocked while orders or refunds are pending or if destination already holds a membership.", 0, ""}},
	{[]error{founding4qnastage.ErrPendingShowBlocksRefund}, apiError{http.StatusConflict, "founding_pending_show", "Finish or cancel scheduled paid shows before requesting a credit refund.", 0, ""}},
	{[]error{founding4qnastage.ErrConcurrentPeriodCap}, apiError{http.StatusConflict, "founding_period_cap", "Maximum concurrent discounted subscriptions reached.", 0, ""}},
	{[]error{founding4qnastage.ErrLiveUSDDisabled}, apiError{http.StatusConflict, "founding_live_usd_disabled", "Live USD Founding checkout is not enabled yet.", 0, ""}},
	{[]error{founding4qnastage.ErrConflict}, apiError{http.StatusConflict, "founding_conflict", "Founding Membership state conflict.", 0, ""}},
	{[]error{founding4qnastage.ErrVelocityLimit}, apiError{http.StatusTooManyRequests, "too_many_holds", "Too many open checkout reservations; finish or wait before starting another.", 60, ""}},
	{[]error{errBodyTooLarge}, apiError{http.StatusRequestEntityTooLarge, "body_too_large", "The request is too large.", 0, ""}},
	{[]error{facade4qnastage.ErrTooFast}, apiError{http.StatusTooManyRequests, "too_fast", "One action a second; try again.", 1, ""}},
	{[]error{facade4qnastage.ErrTryAgain, facade4qnastage.ErrNoFreeCode, context.Canceled, context.DeadlineExceeded}, apiError{http.StatusServiceUnavailable, "try_again", "Busy; try again in a few seconds.", 2, ""}},
	{[]error{facade4qnastage.ErrShowEnded}, apiError{http.StatusConflict, "show_ended", "The show has ended.", 0, ""}},
	{[]error{facade4qnastage.ErrShowNotStarted}, apiError{http.StatusConflict, "show_not_started", "The show has not started; before the start it is cancelled, not ended.", 0, ""}},
	{[]error{facade4qnastage.ErrSubmissionsClosed}, apiError{http.StatusConflict, "submissions_closed", "Questions are not open.", 0, ""}},
	{[]error{facade4qnastage.ErrTooManyWaiting}, apiError{http.StatusConflict, "too_many_waiting", "You have 3 questions waiting.", 0, ""}},
	{[]error{facade4qnastage.ErrListFull}, apiError{http.StatusConflict, "list_full", "The list is full.", 0, ""}},
	{[]error{facade4qnastage.ErrNotVotable}, apiError{http.StatusConflict, "not_votable", "This question is not open for votes.", 0, ""}},
	{[]error{facade4qnastage.ErrCountNotDue}, apiError{http.StatusConflict, "count_not_due", "The count waits a minute after the show ends.", 0, ""}},
	{[]error{facade4qnastage.ErrHostBroadcastStale}, apiError{http.StatusConflict, "host_broadcast_stale", "Broadcast consent or room state changed; check again before choosing to join the broadcast.", 0, ""}},
	{[]error{facade4qnastage.ErrHostBroadcastNotReady}, apiError{http.StatusConflict, "host_broadcast_not_ready", "The room is not ready for broadcast entry.", 0, ""}},
	{[]error{showpurchase.ErrAdmissionStopped}, apiError{http.StatusServiceUnavailable, "purchase_admission_stopped", "New purchases and renewal approvals are temporarily unavailable.", 0, ""}},
	{[]error{showpurchase.ErrCheckoutExpiredUnpaid}, apiError{http.StatusConflict, "checkout_expired_unpaid", "The unpaid checkout expired. Start a new checkout.", 0, ""}},
	{[]error{showpurchase.ErrConflict}, apiError{http.StatusConflict, "purchase_conflict", "The purchase changed or cannot be used for this action.", 0, ""}},
	{[]error{facade4qnastage.ErrStale}, apiError{http.StatusConflict, "stale", "The show changed; check and try again.", 0, ""}},
	{[]error{showpurchase.ErrAudienceUnavailable}, apiError{http.StatusServiceUnavailable, "purchase_audience_unavailable", "Channel verification is unavailable. Retry or request a manual check.", 0, ""}},
	{[]error{showpurchase.ErrAudienceUnverified}, apiError{http.StatusConflict, "purchase_audience_unverified", "The channel audience needs verification.", 0, ""}},
	{[]error{showpurchase.ErrPrivatePackOfferUnavailable}, apiError{http.StatusConflict, "pack_offer_unavailable", "The private pack offer is unavailable.", 0, ""}},
	{[]error{showpurchase.ErrPurchaseQuoteChanged}, apiError{http.StatusConflict, "purchase_quote_changed", "The verified channel or price has changed. Review the new quote.", 0, ""}},
	{[]error{facade4qnastage.ErrInvalidState}, apiError{http.StatusConflict, "invalid_state", "Not possible in the question's or the show's current state.", 0, ""}},
	{[]error{facade4qnastage.ErrNotStartedLimit}, apiError{http.StatusConflict, "limit_reached", "This Space has 20 shows planned, published or live.", 0, "notStarted"}},
	{[]error{facade4qnastage.ErrPerDayLimit}, apiError{http.StatusConflict, "limit_reached", "This Space created 50 shows today (UTC); try again tomorrow.", 0, "perDay"}},
	{[]error{facade4qnastage.ErrMovesLimit}, apiError{http.StatusConflict, "limit_reached", "This show's start has changed twice since it was published.", 0, "moves"}},
	{[]error{facade4qnastage.ErrShowEntryExists}, apiError{http.StatusConflict, "already_dated", "This show already has a date", 0, ""}},
	{[]error{facade4qnastage.ErrShowEntryNotFound}, apiError{http.StatusConflict, "no_calendar_entry", "This show's calendar entry is missing", 0, ""}},
	{[]error{facade4qnastage.ErrVideoNotAvailable}, apiError{http.StatusConflict, "video_not_available", "Paid video shows are not available yet", 0, ""}},
	{[]error{facade4qnastage.ErrStartPassed}, apiError{http.StatusConflict, "start_passed", "The show's start has passed; move it to a later time first.", 0, ""}},
	{[]error{facade4qnastage.ErrVideoOff}, apiError{http.StatusNotFound, "video_off", "Video questions are not available.", 0, ""}},
	{[]error{facade4qnastage.ErrGuestCannotRecord}, apiError{http.StatusForbidden, "full_sign_in_required", "Sign in with a full account to record a video question.", 0, ""}},
	{[]error{facade4qnastage.ErrNoVideo}, apiError{http.StatusForbidden, "no_video", "You cannot send video questions in this show; you can still type.", 0, ""}},
	{[]error{facade4qnastage.ErrVideoLimit}, apiError{http.StatusConflict, "limit_reached", "A video question limit is reached.", 0, "video"}},
	{[]error{facade4qnastage.ErrNoDraft}, apiError{http.StatusConflict, "no_recording", "There is no recording to use; record again.", 0, ""}},
	{[]error{facade4qnastage.ErrStillChecking}, apiError{http.StatusConflict, "still_checking", "Still checking the recording; try again.", 2, ""}},
	{[]error{facade4qnastage.ErrClipChanged}, apiError{http.StatusConflict, "clip_changed", "The clip changed since it was loaded; load it again.", 0, ""}},
	{[]error{facade4qnastage.ErrClipRefused}, apiError{http.StatusUnprocessableEntity, "clip_refused", "", 0, ""}},
	{[]error{facade4qnastage.ErrClipMissing}, apiError{http.StatusNotFound, "question_not_found", "No such question in this show.", 0, ""}},
	{[]error{errNoVerifier, errShutDown, facade4qnastage.ErrCallInUnavailable, facade4qnastage.ErrCalendarUnavailable, facade4qnastage.ErrRoomUnavailable}, apiError{http.StatusServiceUnavailable, "unavailable", "The service is not available; try again later.", 0, ""}},
}

// unavailable answers any error the table does not name: a storage or port
// failure. It is logged, never shown.
var unavailable = apiError{http.StatusServiceUnavailable, "unavailable", "The service is not available; try again later.", 0, ""}

// classify maps an error to its answer.
func classify(err error) apiError {
	var m methodNotAllowed
	if errors.As(err, &m) {
		return apiError{http.StatusMethodNotAllowed, "method_not_allowed", "This address does not take this method.", 0, ""}
	}
	for _, row := range errorTable {
		for _, e := range row.errs {
			if errors.Is(err, e) {
				return row.e
			}
		}
	}
	return unavailable
}

// writeError answers a refusal with the given cache policy. An error the
// table does not name is logged.
func writeError(w http.ResponseWriter, r *http.Request, err error, cache cachePolicy) {
	e := classify(err)
	if e == unavailable {
		logus.Errorf(r.Context(), "qnastage: %s %s: %v", r.Method, r.URL.Path, err)
	}
	var m methodNotAllowed
	if errors.As(err, &m) {
		w.Header().Set("Allow", m.allow)
	}
	if e.RetryAfter > 0 {
		// The browser client reads Retry-After cross-origin, so the answer
		// names it as readable (CORS hides every other header by default).
		w.Header().Set("Retry-After", strconv.Itoa(e.RetryAfter))
		w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
	}
	var refused *facade4qnastage.ClipRefusal
	if errors.As(err, &refused) {
		e.Message = refused.Reason // one of the sheet's fixed messages (Sheet V3)
	}
	detail := ErrorDetail{Code: e.Code, Message: e.Message, Limit: e.Limit}
	demoRefusalTimes(err, &detail)
	writeJSON(w, e.Status, cache, ErrorBody{Error: detail})
}
