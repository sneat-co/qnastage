package api4qnastage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
)

// Route paths, after RoutePrefix. The public board routes are Appendix P's;
// the others are the names the TS client calls (audience-source.ts,
// host-source.ts), except withdraw_question, which the client does not call
// yet.
const (
	PathLive                = "board/{code}/live"
	PathList                = "board/{code}/list/{v}"
	PathPage                = "board/{code}/page/{k}/{v}"
	PathSubmitQuestion      = "submit_question"
	PathVote                = "vote"
	PathWithdrawQuestion    = "withdraw_question"
	PathMyQuestions         = "my_questions"
	PathMyShowParticipation = "my_show_participation"
	PathHostBoard           = "host/{code}/board"
	PathApproveQuestion     = "approve_question"
	PathRejectQuestion      = "reject_question"
	PathHideQuestion        = "hide_question"
	PathPresentQuestion     = "present_question"
	PathFinishQuestion      = "finish_question"
	PathSetSubmissions      = "set_submissions"
	PathSetStreamWatch      = "set_stream_watch"
	PathEndShow             = "end_show"
	PathRoomEnter           = "room_enter"
)

// AsOfHeader carries live's asOf, which the ETag leaves out (Appendix P,
// "Not modified" on live).
const AsOfHeader = "X-Qnastage-As-Of"

func (a *API) routes() *http.ServeMux {
	mux := http.NewServeMux()
	public := func(path string, h func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade)) {
		mux.HandleFunc(RoutePrefix+path, a.route(http.MethodGet, h, publicNoStore, true))
	}
	get := func(path string, h func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade)) {
		mux.HandleFunc(RoutePrefix+path, a.route(http.MethodGet, h, perUser, false))
	}
	post := func(path string, h func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade)) {
		mux.HandleFunc(RoutePrefix+path, a.route(http.MethodPost, h, perUser, false))
	}
	if a.options.SingleShowCheckout != nil {
		post(PathOpenSingleShowCheckout, a.openSingleShowCheckout)
	}
	if a.options.SingleShowAudience != nil || a.options.SingleShowCheckout != nil {
		post(PathSingleShowOffer, a.singleShowOffer)
	}
	if a.options.RequireAudienceOperator != nil {
		post(PathConfirmShowAudience, a.confirmShowAudience)
	}
	get("card_withdrawals", a.customerCards("card_withdrawals"))
	if a.options.TestCustomerCards != nil {
		get("card_withdrawal_status", a.customerCards("card_withdrawal_status"))
		for _, action := range []string{"quote_card_withdrawal", "confirm_card_withdrawal", "cancel_card_withdrawal"} {
			post(action, a.customerCards(action))
		}
	}
	if a.options.TestAudienceCredits != nil && a.options.FullSignIn != nil {
		a.boostRoutes(post)
	}
	if a.options.PurchaseCheckoutObserver != nil {
		post(PathObservePurchaseCheckout, a.observePurchaseCheckout)
	}
	if a.options.ShowPurchases != nil {
		post(PathQuotePurchaseCheckout, a.quotePurchaseCheckout)
		post(PathPurchaseCheckout, a.purchaseCheckout)
		get(PathShowPurchases, a.showPurchases)
		get(PathShowBillingSubscriptions, a.showBillingSubscriptions)
		post(PathQuoteShowReturn, a.quoteShowReturn)
		post(PathReturnShowPurchase, a.returnShowPurchase)
		post(PathStopShowRenewal, a.stopShowRenewal)
		post(PathReviewShowRenewal, a.reviewShowRenewal)
		post(PathAcceptShowRenewal, a.acceptShowRenewal)
	}
	if a.options.EnableAskPages && a.options.FullSignIn != nil {
		public("ask/{handle}", a.readAskPage)
		public("ask/{handle}/{slug}", a.readAskShow)
		public("ask/{handle}/{slug}/q/{questionID}", a.readAskQuestion)
		get("ask_moderation", a.readAskModeration)
		get("space_ask_page", a.readSpaceAskPage)
		get("studio_ask_page", a.readStudioAskPage)
		get("studio_show_by_slug", a.studioShowBySlug)
		post("claim_ask_page", a.claimAskPage)
		post("set_space_channels", a.setSpaceChannels)
		post("submit_ask_question", a.submitAskQuestion)
		post("update_ask_question", a.updateAskQuestion)
	}
	public(PathCheckoutPlans, a.checkoutPlans)
	public(PathLive, a.live)
	public(PathList, a.list)
	public(PathPage, a.page)
	public(PathChannel, a.channel)
	public(PathPublicPage, a.publicPage)
	public(PathPublicQuestion, a.publicQuestion)
	post(PathSetShowVisibility, a.setShowVisibility)
	post(PathSetShowVisibilityByCode, a.setShowVisibilityByCode)
	public(PathOnStream, a.onStream)
	get(PathMyQuestions, a.myQuestions)
	get(PathMyShowParticipation, a.myShowParticipation)
	get(PathMyCallIn, a.myCallIn)
	get(PathCallInOffers, a.callInOffers)
	post(PathGrantStaffRole, a.grantStaffRole)
	post(PathRevokeStaffRole, a.revokeStaffRole)
	post(PathCreateGuestInvite, a.createGuestInvite)
	get(PathShowGuests, a.showGuests)
	post(PathRevokeGuestInvite, a.revokeGuestInvite)
	post(PathGuestInvite, a.guestInvite)
	post(PathAcceptGuestInvite, a.acceptGuestInvite)
	post(PathDeclineGuestInvite, a.declineGuestInvite)
	post(PathGiveGuestBroadcastConsent, a.giveGuestBroadcastConsent)
	post(PathSetGuestStage, a.setGuestStage)
	get(PathMyGuestStage, a.myGuestStage)
	get(PathShowViewers, a.showViewers)
	get(PathShowContacts, a.showContacts)
	post(PathWithdrawBroadcastConsent, a.withdrawBroadcastConsent)
	get(PathMyBroadcastConsent, a.myBroadcastConsent)
	post(PathOfferCallIn, a.offerCallIn)
	post(PathPromptCallIn, a.promptCallIn)
	post(PathExtendCallInPrompt, a.extendCallInPrompt)
	get(PathMyCallInPrompt, a.myCallInPrompt)
	get(PathHostCallInPrompt, a.hostCallInPrompt)
	post(PathAcceptCallIn, a.acceptCallIn)
	post(PathStopCallIn, a.stopCallIn)
	post(PathLeaveCallIn, a.leaveCallIn)
	get(PathMyCallInTurn, a.myCallInTurn)
	get(PathHostCallInTurn, a.hostCallInTurn)
	get(PathHostBoard, a.hostBoard)
	post(PathSubmitQuestion, a.submitQuestion)
	post(PathVote, a.vote)
	post(PathWithdrawQuestion, a.questionCommand((*facade4qnastage.Facade).RemoveOwnQuestionByCode))
	post(PathApproveQuestion, a.questionCommand((*facade4qnastage.Facade).ApproveQuestionByCode))
	post(PathRejectQuestion, a.questionCommand((*facade4qnastage.Facade).RejectQuestionByCode))
	post(PathHideQuestion, a.questionCommand((*facade4qnastage.Facade).HideQuestionByCode))
	if a.options.EnableQuestionLiveTakes {
		post("take_question_live", a.questionCommand((*facade4qnastage.Facade).TakeQuestionLiveByCode))
	}
	post(PathPresentQuestion, a.questionCommand((*facade4qnastage.Facade).PresentQuestionByCode))
	post(PathFinishQuestion, a.questionCommand((*facade4qnastage.Facade).FinishQuestionByCode))
	post(PathSetSubmissions, a.setSubmissions)
	post(PathSetStreamWatch, a.setStreamWatch)
	post(PathEndShow, a.endShow)
	post(PathRoomEnter, a.roomEnter)
	get(PathHostBroadcastStatus, a.hostBroadcastStatus)
	post(PathHostBroadcastEnter, a.hostBroadcastEnter)
	get(PathFollowUpStatus, a.followUpStatus)
	post(PathFollowUpTransfer, a.followUpTransfer)
	post(PathFollowUpEnter, a.followUpEnter)
	post(PathFollowUpLeave, a.followUpLeave)
	post(PathFollowUpThanks, a.followUpThanks)
	a.videoRoutes(mux, post)
	get(PathPlanningShows, a.planningShows)
	get(PathEndedShows, a.endedShows)
	get(PathShowByCode, a.showByCode)
	post(PathCreateShow, a.createShow)
	post(PathEditShow, a.editShow)
	post(PathDeleteShow, a.deleteShow)
	post(PathSetShowDate, dateRoute((*facade4qnastage.Facade).SetShowDate))
	post(PathChangeShowDate, dateRoute((*facade4qnastage.Facade).ChangeShowDate))
	post(PathRemoveShowDate, a.removeShowDate)
	post(PathPublishShow, a.publishShow)
	post(PathCancelShow, a.cancelShow)
	post(PathStartShow, a.startShow)
	post(PathStartVideoShow, a.startVideoShow)
	get(PathStreamChannels, a.streamChannels)
	get(PathDemoSlots, a.demoSlots)
	a.captionRoutes(get, post)
	a.streamBannerRoute(post)
	post(PathSetStreamLayout, a.setStreamLayout)
	a.discountRoutes(get, post)
	a.foundingRoutes(mux, public, get, post)
	a.adminRoutes(mux)
	a.claimRoutes(post)
	// Any other path: the JSON not-found, the same for every origin.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		anyOrigin(w)
		writeError(w, r, errNoRoute, publicNoStore)
	})
	return mux
}

// route sets the route's CORS answer (anyOrigin for a public read,
// checkedOrigin for a signed-in route), checks the method and gets the
// facade; errorCache is how the route's early refusals are cached.
func (a *API) route(method string, h func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade), errorCache cachePolicy, public bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if public {
			anyOrigin(w)
		} else if !checkedOrigin(w, r) {
			return
		}
		if r.Method != method {
			writeError(w, r, methodNotAllowed{allow: method}, errorCache)
			return
		}
		f, err := a.getFacade(r.Context())
		if err != nil {
			writeError(w, r, err, errorCache)
			return
		}
		h(w, r, f)
	}
}

// publicError answers a public route's refusal: an unknown code's 404 is kept
// 60 s by Cloudflare (Appendix P, "By show state"), any other refusal by no
// cache.
func publicError(w http.ResponseWriter, r *http.Request, err error) {
	cache := publicNoStore
	if errors.Is(err, facade4qnastage.ErrShowNotFound) {
		cache = publicText
	}
	writeError(w, r, err, cache)
}

// liveSeconds is how long Cloudflare keeps a live answer (Appendix P, "By
// show state"): 5 s while live and ending, 60 s in the last hour before the
// start, 5 minutes earlier, after the count and for cancelled shows.
func liveSeconds(a *facade4qnastage.LiveAnswer) int {
	switch a.State {
	case dbo4qnastage.StampLive, dbo4qnastage.StampEnding:
		return 5
	case dbo4qnastage.StampScheduled:
		if !a.Header.Start.IsZero() && !a.AsOf.Before(a.Header.Start.Add(-time.Hour)) {
			return 60
		}
	}
	return 300
}

// liveTag is live's "not modified" tag: computed from the answer without
// asOf, so two builds with the same content have the same tag.
func liveTag(a facade4qnastage.LiveAnswer) string {
	a.AsOf = time.Time{}
	b, _ := json.Marshal(a)
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// live is T6, GET board/{code}/live (public).
func (a *API) live(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	answer, err := f.LiveByCode(r.Context(), r.PathValue("code"))
	if err != nil {
		publicError(w, r, err)
		return
	}
	w.Header().Set("ETag", liveTag(*answer))
	w.Header().Set(AsOfHeader, answer.AsOf.Format(time.RFC3339Nano))
	cache := liveCache(liveSeconds(answer))
	if answer.BoostRanking != nil {
		cache = publicNoStore
	}
	writeJSON(w, http.StatusOK, cache, answer)
}

// list is T6b, GET board/{code}/list/{V} (public, rule S2).
func (a *API) list(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	v, err := pathNumber(r, "v")
	if err != nil {
		publicError(w, r, err)
		return
	}
	answer, err := f.ListByCode(r.Context(), r.PathValue("code"), v)
	if err != nil {
		publicError(w, r, err)
		return
	}
	cache := publicText
	if answer.NotYet {
		cache = publicNoStore
	}
	writeJSON(w, http.StatusOK, cache, answer)
}

// page is T6c, GET board/{code}/page/{k}/{V} (public, rule S3). A page that
// is not closed answers 404 with both labels (S5), which the client turns
// back into an answer (labelled-error.ts).
func (a *API) page(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	k, err := pathNumber(r, "k")
	if err != nil {
		publicError(w, r, err)
		return
	}
	v, err := pathNumber(r, "v")
	if err != nil {
		publicError(w, r, err)
		return
	}
	answer, err := f.PageByCode(r.Context(), r.PathValue("code"), k, v)
	if err != nil {
		publicError(w, r, err)
		return
	}
	switch {
	case answer.NotYet:
		writeJSON(w, http.StatusOK, publicNoStore, answer)
	case answer.NotFound:
		writeJSON(w, http.StatusNotFound, publicText, answer)
	default:
		writeJSON(w, http.StatusOK, publicText, answer)
	}
}

// signedInGet runs a signed-in read with its verified caller.
func signedInGet[T any](w http.ResponseWriter, r *http.Request, read func(*http.Request, facade4qnastage.Caller) (T, error)) {
	r, c, err := caller(w, r)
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

// signedInPost decodes the body after sign-in and runs the step.
func signedInPost[B, T any](w http.ResponseWriter, r *http.Request, step func(*http.Request, facade4qnastage.Caller, B) (T, error)) {
	r, c, err := caller(w, r)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	var body B
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, r, err, perUser)
		return
	}
	answer, err := step(r, c, body)
	if err != nil {
		writeError(w, r, err, perUser)
		return
	}
	writeJSON(w, http.StatusOK, perUser, answer)
}

// myQuestions is GET my_questions?code= (signed in): the caller's own list.
// The audience page can read its caller's waiting, rejected and withdrawn
// questions under the owner-approved author-only exception: the person record of the verified user and nothing else,
// so an author sees their own waiting text and statuses; it is private and
// never stored by a cache (private, no-store).
func (a *API) myQuestions(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (*facade4qnastage.MyQuestionsAnswer, error) {
		code := r.URL.Query().Get("code")
		if code == "" {
			return nil, errBadBody
		}
		return f.MyQuestionsByCode(r.Context(), c, code)
	})
}

// hostBoard is GET host/{code}/board (moderator or above). Never cached: it
// holds waiting questions, which only staff see.
func (a *API) hostBoard(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInGet(w, r, func(r *http.Request, c facade4qnastage.Caller) (*facade4qnastage.HostBoardAnswer, error) {
		return f.HostBoardByCode(r.Context(), c, r.PathValue("code"))
	})
}

// SubmitQuestionBody is POST submit_question's body (T1).
type SubmitQuestionBody struct {
	Code        string `json:"code"`
	RequestID   string `json:"requestID"`
	Text        string `json:"text"`
	DisplayName string `json:"displayName"`
}

// SubmitQuestionAnswer is the question's ID; a retry with the same request ID
// answers the same.
type SubmitQuestionAnswer struct {
	ID string `json:"id"`
}

func (a *API) submitQuestion(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b SubmitQuestionBody) (SubmitQuestionAnswer, error) {
		result, err := f.SubmitQuestionByCode(r.Context(), c, facade4qnastage.SubmitByCodeRequest{Code: b.Code, RequestID: b.RequestID, Text: b.Text, DisplayName: b.DisplayName})
		if err != nil {
			return SubmitQuestionAnswer{}, err
		}
		return SubmitQuestionAnswer{ID: result.ID}, nil
	})
}

// QuestionCommandBody is the body of the vote, the withdrawal and every staff
// question command. RequestID is optional and bounded: these steps are
// idempotent by their state, not by a request ID.
type QuestionCommandBody struct {
	Code       string `json:"code"`
	QuestionID string `json:"questionID"`
	RequestID  string `json:"requestID,omitempty"`
	// ClipTag and StillTag: approve_question's tags of the files the
	// moderator's card loaded (V7); a typed question needs none.
	ClipTag  string `json:"clipTag,omitempty"`
	StillTag string `json:"stillTag,omitempty"`
}

// VoteAnswer is the vote's answer: the caller has voted on the question. A
// repeat answers the same.
type VoteAnswer struct {
	Voted bool `json:"voted"`
}

func (a *API) vote(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b QuestionCommandBody) (VoteAnswer, error) {
		if err := checkRequestID(b.RequestID); err != nil {
			return VoteAnswer{}, err
		}
		if _, err := f.VoteByCode(r.Context(), c, facade4qnastage.VoteByCodeRequest{Code: b.Code, QuestionID: b.QuestionID}); err != nil {
			return VoteAnswer{}, err
		}
		return VoteAnswer{Voted: true}, nil
	})
}

// StatusAnswer is a question command's answer: the question's status after
// the step.
type StatusAnswer struct {
	Status string `json:"status"`
}

type questionStep = func(*facade4qnastage.Facade, context.Context, facade4qnastage.Caller, facade4qnastage.QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error)

func (a *API) questionCommand(step questionStep) func(http.ResponseWriter, *http.Request, *facade4qnastage.Facade) {
	return func(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
		signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b QuestionCommandBody) (StatusAnswer, error) {
			if err := checkRequestID(b.RequestID); err != nil {
				return StatusAnswer{}, err
			}
			q, err := step(f, r.Context(), c, facade4qnastage.QuestionByCodeRequest{Code: b.Code, QuestionID: b.QuestionID, ClipTag: b.ClipTag, StillTag: b.StillTag})
			if err != nil {
				return StatusAnswer{}, err
			}
			return StatusAnswer{Status: q.Status}, nil
		})
	}
}

// SetSubmissionsBody is POST set_submissions' body (T5 pause, reopen, close).
// Rev is the controls revision the staff board showed (HostBoardAnswer.Rev);
// it is required: a change from an older revision answers 409 "stale", so a
// delayed repeat cannot undo a later decision. Asking for the current state
// answers it, whatever rev.
type SetSubmissionsBody struct {
	Code        string `json:"code"`
	Rev         *int   `json:"rev"`
	Submissions string `json:"submissions"`
	RequestID   string `json:"requestID,omitempty"`
}

// SubmissionsAnswer is the submissions state after the step.
type SubmissionsAnswer struct {
	Submissions string `json:"submissions"`
}

func (a *API) setSubmissions(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b SetSubmissionsBody) (SubmissionsAnswer, error) {
		if err := checkRequestID(b.RequestID); err != nil {
			return SubmissionsAnswer{}, err
		}
		if b.Rev == nil {
			return SubmissionsAnswer{}, fmt.Errorf("%w: rev is required", errBadBody)
		}
		controls, err := f.SetSubmissionsByCode(r.Context(), c, facade4qnastage.SetSubmissionsByCodeRequest{Code: b.Code, Rev: *b.Rev, Submissions: b.Submissions})
		if err != nil {
			return SubmissionsAnswer{}, err
		}
		return SubmissionsAnswer{Submissions: controls.Submissions}, nil
	})
}

// SetStreamWatchBody is POST set_stream_watch's body: the whole list of the
// show's watch links (host only); an empty list clears it. Clients omit each
// entry's source: the server sets it.
type SetStreamWatchBody struct {
	Code      string                     `json:"code"`
	RequestID string                     `json:"requestID,omitempty"`
	Watch     []dbo4qnastage.StreamWatch `json:"watch"`
}

// StreamWatchAnswer is the stored list after the step.
type StreamWatchAnswer struct {
	Watch []dbo4qnastage.StreamWatch `json:"watch"`
}

func (a *API) setStreamWatch(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b SetStreamWatchBody) (StreamWatchAnswer, error) {
		watch, err := f.SetStreamWatchByCode(r.Context(), c, facade4qnastage.SetStreamWatchByCodeRequest{Code: b.Code, RequestID: b.RequestID, Watch: b.Watch})
		if err != nil {
			return StreamWatchAnswer{}, err
		}
		return StreamWatchAnswer{Watch: watch}, nil
	})
}

// ShowCommandBody is POST end_show's body (T7).
type ShowCommandBody struct {
	Code      string `json:"code"`
	RequestID string `json:"requestID,omitempty"`
}

// StateAnswer is the show's public state after the step: "ending" from End
// until the count, then "ended".
type StateAnswer struct {
	State string `json:"state"`
}

func (a *API) endShow(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b ShowCommandBody) (StateAnswer, error) {
		if err := checkRequestID(b.RequestID); err != nil {
			return StateAnswer{}, err
		}
		state, err := f.EndShowByCode(r.Context(), c, b.Code)
		if err != nil {
			return StateAnswer{}, err
		}
		return StateAnswer{State: state}, nil
	})
}

// RoomEnterBody is POST room_enter's body: the show's public code and the
// client's request ID, the room's idempotency key (16–64 ASCII letters,
// digits, underscores or hyphens). No Space or show ID.
type RoomEnterBody struct {
	Code      string `json:"code"`
	RequestID string `json:"requestID"`
}

// RoomEnterAnswer is the room's answer: admitted with the token, the room URL
// and the token's expiry; refused with a reason; or pending with a wait in
// seconds. It names neither the Space nor the show (show-length C11).
type RoomEnterAnswer struct {
	Outcome    string     `json:"outcome"`
	Reason     string     `json:"reason,omitempty"`
	Token      string     `json:"token,omitempty"`
	RoomURL    string     `json:"roomURL,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	RetryAfter int64      `json:"retryAfter,omitempty"`
}

// roomEnter is POST room_enter (signed in): enter the show's video room.
func (a *API) roomEnter(w http.ResponseWriter, r *http.Request, f *facade4qnastage.Facade) {
	signedInPost(w, r, func(r *http.Request, c facade4qnastage.Caller, b RoomEnterBody) (RoomEnterAnswer, error) {
		p, err := f.EnterRoomByCode(r.Context(), a.full(r, c), facade4qnastage.RoomEnterByCodeRequest{Code: b.Code, RequestID: b.RequestID})
		if err != nil {
			return RoomEnterAnswer{}, err
		}
		return roomPassAnswer(*p), nil
	})
}

func roomPassAnswer(p facade4qnastage.RoomPass) RoomEnterAnswer {
	out := RoomEnterAnswer{Outcome: p.Outcome, Reason: p.Reason, Token: p.Token.Reveal(), RoomURL: p.RoomURL,
		RetryAfter: int64((p.RetryAfter + time.Second - 1) / time.Second)}
	if !p.ExpiresAt.IsZero() {
		exp := p.ExpiresAt.UTC()
		out.ExpiresAt = &exp
	}
	return out
}
