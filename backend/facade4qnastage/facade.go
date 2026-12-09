// Package facade4qnastage holds QnAStage's steps (STORAGE_SHEETS.md Appendix
// T, backstage docs/qnastage, revision 14 at 32e23bd6) as functions over a
// dalgo database. Every write happens here, inside the step's own
// transaction; there is no client write path. HTTP, sign-in and caching are
// the host's.
package facade4qnastage

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/qnastage/backend/admin4qnastage"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatauth"
)

// Errors a step answers with. Callers map them to their own transport.
var (
	ErrBadRequest      = errors.New("qnastage: bad request")
	ErrUnauthenticated = errors.New("qnastage: sign-in required")
	ErrForbidden       = errors.New("qnastage: not allowed")
	ErrTooFast         = errors.New("qnastage: one action a second, try again")
	ErrTryAgain        = errors.New("qnastage: try again in 1 to 3 seconds")
	ErrShowNotFound    = errors.New("qnastage: show not found")
	// Deprecated: ErrHappeningNotFound is no longer returned: a show is created
	// in planning, with no calendar entry (Sheet 1a, R4).
	ErrHappeningNotFound = errors.New("qnastage: the Calendarius happening does not exist")
	ErrQuestionNotFound  = errors.New("qnastage: question not found")
	ErrShowEnded         = errors.New("qnastage: the show has ended")
	ErrSubmissionsClosed = errors.New("qnastage: submissions are not open")
	ErrTooManyWaiting    = errors.New("qnastage: too many waiting questions")
	ErrListFull          = errors.New("qnastage: list full")
	ErrNotVotable        = errors.New("qnastage: question is not open for votes")
	ErrInvalidState      = errors.New("qnastage: not allowed in the question's or show's state")
	// ErrStale refuses a staff change made from an older view of the show's
	// controls: the revision sent is no longer the stored one. The asker
	// reads the board again and decides from what is now shown.
	ErrStale = errors.New("qnastage: the show changed since it was read")
	// Deprecated: ErrOnlyApprovedHidden is no longer returned: T4b hides a
	// question in any public state (approved 2026-11-15).
	ErrOnlyApprovedHidden = errors.New("qnastage: only an approved question can be hidden")
	// Deprecated: ErrAnotherOnAir is no longer returned: presenting over the
	// question on air finishes it (approved 2026-11-15).
	ErrAnotherOnAir = errors.New("qnastage: another question is on air")
	ErrNoFreeCode   = errors.New("qnastage: no free show code after the allowed tries")
	ErrCountNotDue  = errors.New("qnastage: the count waits 60 seconds after End")
	// ErrShowNotStarted is End's refusal of a show that has not gone live:
	// before the start a show is cancelled, not ended (the owner,
	// 2026-11-15), so a page can offer cancelling instead.
	ErrShowNotStarted = errors.New("qnastage: the show has not gone live; before the start it is cancelled, not ended")
	// ErrNotStartedLimit refuses a create when the Space has 20 shows not yet
	// started, planning ones included (F6).
	ErrNotStartedLimit = errors.New("qnastage: the Space has 20 shows not yet started")
	// ErrPerDayLimit refuses a create when the Space created 50 shows this UTC
	// day, deleted ones included (Sheet 1a, R3).
	ErrPerDayLimit   = errors.New("qnastage: the Space created 50 shows today (UTC)")
	errAuthorMissing = errors.New("qnastage: the question's author record is missing")
	errPrefixPaths   = errors.New("qnastage: one field path is a prefix of another in one update")
)

// Space roles that make an organiser or allow a moderator (D10). They are
// the contactus member-role values (const4contactus.SpaceMemberRoleOwner,
// ...Admin, ...Contributor).
const (
	SpaceRoleOwner       = "owner"
	SpaceRoleAdmin       = "admin"
	SpaceRoleContributor = "contributor"
)

// Calendarius participant roles QnAStage reads (Sheet B, roles option B,
// agreed for now 2026-11-14). Calendarius does not define them yet: its
// participant_role.go lists participant, teacher, organizer and assistant.
// Until it does, the host's ParticipantRoles port decides what to return.
const (
	ParticipantRoleHost      = "host"
	ParticipantRoleModerator = "moderator"
	// ParticipantRoleSpeaker may be in the show's video room now.
	ParticipantRoleSpeaker = "speaker"
)

// Caller is the signed-in person a step acts for. The host fills it from
// sign-in and the user record's copy of the Space roles (Appendix B, Roles).
// SpaceRoles are the roles in SpaceID; they count only for a show in that
// Space.
type Caller struct {
	UserID     string
	SpaceID    coretypes.SpaceID
	SpaceRoles []string
	// FullSignIn is a full account's sign-in, not an anonymous or guest one.
	// Only it may record a video question (decision 4). The host sets it from
	// the verified token; unset, the caller cannot record (fail closed).
	FullSignIn bool
}

func (c Caller) spaceRolesIn(spaceID coretypes.SpaceID) []string {
	if c.SpaceID != spaceID {
		return nil
	}
	return c.SpaceRoles
}

// ParticipantRoles answers which Calendarius participant roles the user's
// contact holds on a happening. The host implements it over Calendarius.
// QnAStage passes the show ID: a dated show's calendar entry has the same ID
// (Sheet 1a, F11); an undated show has none, and so no participants.
type ParticipantRoles interface {
	ParticipantRoles(ctx context.Context, spaceID coretypes.SpaceID, happeningID, userID string) ([]string, error)
}

// Happenings reads a Calendarius happening through its contract. It answers
// nil, nil when the happening does not exist. The host implements it over
// Calendarius. QnAStage passes the show ID, the calendar entry's ID (F11).
type Happenings interface {
	HappeningBrief(ctx context.Context, spaceID coretypes.SpaceID, happeningID string) (*calendariusmodels.HappeningBrief, error)
}

// Options configures a Facade. Zero values take the production defaults.
// TestCustomerCards is the optional Paymentus TEST handler for a host-verified
// payer. Provider configuration and all monetary decisions belong to Paymentus.
type TestCustomerCards interface {
	ServeAuthenticatedCardWithdrawal(http.ResponseWriter, *http.Request, string, string)
}
type Options struct {
	EnableAskPages bool
	// EnableQuestionLiveTakes opts the host into private evidence of explicit on-air takes.
	EnableQuestionLiveTakes bool
	QuestionTakeSettlement  QuestionTakeSettlement
	QuestionBoostRanking    QuestionBoostRanking
	// QuestionBoostRankShows is the finite boost enrolment. Only these shows
	// rank by credits, offer and check out credits, take questions live and
	// settle takes. Pass the same list to CheckBoostAdmission.
	QuestionBoostRankShows []dal4qnastage.ShowRef
	// TestAudienceCredits enables buyer-only question credit routes for the TEST financial authority.
	TestAudienceCredits p.AudienceCredits
	// VideoOperations serializes start/stop across facades sharing this database and provider.
	// A nil value gives this Facade its own coordinator.
	VideoOperations *VideoOperations
	// SingleShowCheckout is explicit TEST-only issuance; nil leaves the route off.
	SingleShowCheckout *SingleShowCheckoutConfig
	// SingleShowAudience enables the organizer's show-bound quote when its tier can be verified.
	SingleShowAudience ShowAudienceTier
	// ProcessDueRenewals advances eligible paid periods on the trusted scheduler.
	ProcessDueRenewals func(context.Context) error
	// FollowUpRecoveryShows is the explicit inventory for the trusted pilot cron.
	FollowUpRecoveryShows []dal4qnastage.ShowRef
	// FollowUpCleanupOnly retains the original media binding for departure while disabling new admission.
	FollowUpCleanupOnly        bool
	FollowUpMedia              FollowUpMedia
	RequireAudienceOperator    AudienceOperatorCheck
	TestCustomerCards          TestCustomerCards
	PurchasedShows             PurchasedShows
	TestSingleShowLifecycle    *TestSingleShowLifecycle
	ShowPurchases              showpurchase.Commerce
	PurchaseAudienceCheckout   showpurchase.VerifiedCheckout
	PurchaseCheckoutObserver   *showpurchase.CheckoutObserver
	PurchaseRenewals           showpurchase.RenewalReviews
	PurchaseAdmission          showpurchase.AdmissionPolicy
	RedemptionAudience         *RedemptionAudience
	Founding                   *founding4qnastage.Service
	FoundingRunner             interface{ RunAction(context.Context, exactlyonce.Action) (exactlyonce.Result, error) }
	FoundingLive               bool
	FoundingExpireSecret       string
	HostBroadcastRoom          HostBroadcastRoom
	BroadcastConsentWithdrawal BroadcastConsentWithdrawal
	BroadcastInvitationRemoval BroadcastInvitationRemoval
	// RoomNarrowing narrows the show's room before a withdrawal, off-stage,
	// call-in end or guest-removal write (L68, narrow_first.go); the host binds it to
	// Meetingus Service.NarrowNow. Nil: no narrowing, exactly as before.
	RoomNarrowing RoomNarrowing
	// NarrowRetry retries a failed withdrawal, off-stage or call-in end write
	// after a delay (L68). Nil: no retry, exactly as before. A *DelayedNarrowRetry
	// runs its tasks on the facade getter bound with BindFacade
	// (qnastageext.NewRuntime binds its own).
	NarrowRetry NarrowRetry
	// VideoInvalidated is a nonblocking best-effort hint after privacy/stage commits.
	VideoInvalidated func(context.Context, dal4qnastage.ShowRef)
	StaffGrants      StaffGrants
	// GuestInvites and GuestAdmission enable guest invite links (R7.1a);
	// without either, the guest routes answer ErrGuestInvitesUnavailable.
	GuestInvites   GuestInvites
	GuestAdmission GuestAdmission
	// GuestInviteTxReader re-reads an invite inside the guest-role grant
	// transaction; without it accept_guest_invite answers
	// ErrGuestInvitesUnavailable (fail closed).
	GuestInviteTxReader GuestInviteTxReader
	// GuestRemoval takes a removed guest off stage and bans them from the
	// show's meeting, in the role removal's transaction. Guests exist only on
	// video shows (viewerManagerShow requires LevelVideo); without the port,
	// removing any guest is refused (fail closed).
	GuestRemoval     GuestRemoval
	RoomStaffAccess  RoomStaffAccessReader
	RoomMemberAccess RoomMemberAccessReader
	// CallInWording identifies the independently configured host broadcast notice.
	CallInWording string
	// CallerBroadcastWording must equal CallerBroadcastNoticeID to enable caller offers.
	CallerBroadcastWording string
	CallInConsents         CallInConsents
	CallInPrompts          CallInPrompts
	CallInTurns            CallInTurns
	CallInEntitlements     CallInEntitlements
	Now                    func() time.Time
	Random                 io.Reader
	Roles                  ParticipantRoles
	Happenings             Happenings
	// SpaceRoles answers the caller's roles in the show's Space for the
	// by-code entry points (bycode.go). Without it a by-code caller has the
	// Space roles it was given (none from HTTP: fail closed).
	SpaceRoles SpaceRoles
	// ShowEntries keeps a show's calendar entry in step with the show
	// (Sheet 1b; dating.go). Without it no show can be dated: the dating
	// steps answer ErrCalendarUnavailable, and edit and delete make no
	// calendar call (no plan can have a date).
	ShowEntries ShowEntryPort
	// Contacts supplies the legacy room member contact. RoomMemberAccess, when
	// configured, replaces this room-only read along with legacy role reads.
	Contacts SpaceContacts
	// Room enters a person into a show's video room, in process
	// (room_enter.go). Without it no one enters a room by code.
	Room RoomGate
	// UnpaidVideoSpaces are the founder test Spaces where a video show may
	// publish and go live unpaid (owner, Q8, 2026-11-16). Everywhere else a
	// video show waits for Paymentus (ErrVideoNotAvailable).
	UnpaidVideoSpaces []coretypes.SpaceID
	// VideoSpaces is the live-video kill switch (VideoSpacePolicy): nil keeps
	// every Space as before; otherwise a video show outside it is refused at
	// every video step (ErrVideoNotAvailable, room entry not_found).
	VideoSpaces *VideoSpacePolicy
	// ShowRoom and Streamer are the video ports (video.go): without them no
	// video show goes live.
	ShowRoom     ShowRoom
	TerminalRoom TerminalShowRoom
	Streamer     ShowStreamer
	// VideoSynchronizer must share the Streamer coordinator; no background delivery is implied.
	VideoSynchronizer ShowStreamSynchronizer
	// StreamChannels is the videostreaming port (stream_channels.go): the
	// Space's linked channels, their saved destinations and backgrounds.
	// Without it go-live offers paste and presets only.
	StreamChannels StreamChannels
	// ChannelHandles resolves /youtube/@{handle} (A10); nil answers the
	// channel link as unavailable.
	ChannelHandles ChannelHandles
	// VideoFailed is told when End could not stop a video show's stream or
	// close its room (the host logs and alerts).
	VideoFailed func(show dal4qnastage.ShowRef, err error)
	// Captions is Meetingus's attendee captions (captions.go, A8); without it
	// the caption steps answer ErrCaptionsUnavailable.
	Captions ShowCaptions
	// UserTitles answers display titles for the default caption (R4b).
	UserTitles UserTitles
	// StreamInstances names the stream instances for the Studio status line (A15).
	StreamInstances StreamInstances
	// Video switches video questions on (video_ports.go). Nil: every video
	// step answers ErrVideoOff.
	Video *VideoOptions
	// FullSignIn classifies the host-verified token at the HTTP boundary.
	// Without it, authenticated callers cannot start a clip upload.
	FullSignIn func(*sneatauth.Token) bool
	// CountFailed is told when a background count fails (the host logs it).
	// The count is retried by a later live build after a minute, or by
	// CountUsage.
	CountFailed func(show dal4qnastage.ShowRef, err error)
	// Referrals fixes a creator's referrer at their first new show
	// (referral.go). Without it create_show reads and writes nothing for
	// referrals.
	Referrals Referrals
	// DeliveryReports reports a delivered purchased show to Paymentus for its
	// referral commission (delivery_report.go). Nil (the default) reports nothing.
	DeliveryReports DeliveryReporter
	// FirstDiscounts and ChannelDiscounts enable first-purchase discounts
	// (discounts.go): the €15 voucher and €10 codes, their Studio routes and
	// the single-show checkout's discount. Both must be set; with either nil
	// (a nil pointer included) the feature is off and nothing changes.
	//
	// Do not turn discounts off once live (the host leaves both nil when the
	// Invitus discount key is unset). A discounted charge paid while they are
	// off settles without consuming its discount: the payer's first purchase
	// is still recorded, and the incident logged, only through FirstPurchases
	// (the host binds a keyless recorder for this); its voucher or code and
	// channel stay reserved until their holds lapse and are then free to fund
	// another payer's discount. With no recorder bound either, nothing is
	// recorded or logged.
	FirstDiscounts   FirstDiscounts
	ChannelDiscounts ChannelDiscounts
	// FirstPurchases records a payer's first purchase (D3 firstPurchaseAt)
	// at every eligible non-demo paid settlement, whether discounts are on
	// or off: a fact about the purchase. FirstDiscounts serves it when set.
	FirstPurchases FirstPurchaseRecorder
	// PlatformAdmin is the host's platform-admin check (/admin; founder,
	// 2026-11-20: alex@sneat.co only, verified Google or Microsoft sign-in),
	// asked on every admin request. Nil serves no admin route.
	PlatformAdmin PlatformAdminCheck
	// Admin binds the admin view's ports and switches (admin4qnastage).
	Admin admin4qnastage.Config
	// FreeShows claims platform-admin free-show codes (Invitus); nil, no
	// code can be claimed.
	FreeShows FreeShows
	// ClaimantEmail reads userID's account email (and whether it is
	// verified), for an email free-show code. The host refuses a userID other
	// than the request's signed-in user. Nil: email codes can't be claimed.
	ClaimantEmail func(ctx context.Context, userID string) (FreeShowsClaimant, error)

	limitFollowUpPlacements bool
}

// SetFollowUpPilotShows limits new private placements to the explicit list
// used by this host's recovery sweep. An empty pilot admits no new placements.
func (o *Options) SetFollowUpPilotShows(shows []dal4qnastage.ShowRef) {
	o.FollowUpRecoveryShows = slices.Clone(shows)
	o.limitFollowUpPlacements = true
}

// Facade runs QnAStage's steps. Construct it with NewFacade.
type Facade struct {
	questionLiveTakes          bool
	takeSettlement             QuestionTakeSettlement
	boostRanking               QuestionBoostRanking
	boostRankShows             []dal4qnastage.ShowRef
	purchaseAdmission          showpurchase.AdmissionPolicy
	singleShowCheckout         *SingleShowCheckoutConfig
	singleShowAudience         ShowAudienceTier
	redemptionAudience         *RedemptionAudience
	followUpRecoveryShows      []dal4qnastage.ShowRef
	followUpDeparture          FollowUpDeparture
	followUpMedia              FollowUpMedia
	requireAudienceOperator    AudienceOperatorCheck
	purchasedShows             PurchasedShows
	singleShowLifecycle        *TestSingleShowLifecycle
	hostBroadcastRoom          HostBroadcastRoom
	broadcastWithdrawal        BroadcastConsentWithdrawal
	broadcastInvitationRemoval BroadcastInvitationRemoval
	narrowing                  RoomNarrowing
	narrowRetry                NarrowRetry
	videoInvalidated           func(context.Context, dal4qnastage.ShowRef)
	videoOps                   *VideoOperations
	staffGrants                StaffGrants
	guestInvites               GuestInvites
	guestAdmission             GuestAdmission
	guestInviteTx              GuestInviteTxReader
	guestRemoval               GuestRemoval
	roomStaffAccess            RoomStaffAccessReader
	roomMemberAccess           RoomMemberAccessReader
	hostBroadcastWording       string
	callInWording              string
	callInConsents             CallInConsents
	callInPrompts              CallInPrompts
	callInTurns                CallInTurns
	callInEntitlements         CallInEntitlements
	db                         dal.TransactionCoordinator
	now                        func() time.Time
	random                     io.Reader
	roles                      ParticipantRoles
	happenings                 Happenings
	spaceRoles                 SpaceRoles
	// showEntries is Options.ShowEntries.
	showEntries ShowEntryPort
	limiter     *actionLimiter
	votes       *voteStateCache
	codes       *codeMemory
	counts      *countFlights
	// video is Options.Video when usable, else nil.
	video *VideoOptions
	// countFailed is Options.CountFailed.
	countFailed func(show dal4qnastage.ShowRef, err error)
	// contacts is Options.Contacts.
	contacts SpaceContacts
	// room is Options.Room.
	room RoomGate
	// unpaidVideoSpaces, showRoom, streamer and videoFailed are Options'.
	unpaidVideoSpaces []coretypes.SpaceID
	videoSpaces       *VideoSpacePolicy
	showRoom          ShowRoom
	terminalRoom      TerminalShowRoom
	streamer          ShowStreamer
	videoSynchronizer ShowStreamSynchronizer
	streamChannels    StreamChannels
	channelHandles    ChannelHandles
	captions          ShowCaptions
	userTitles        UserTitles
	streamInstances   StreamInstances
	// banners is the person each show features in the lower third (A16).
	banners *featuredBanners
	// onStream keeps each show's public on_stream answer briefly.
	onStream    *onStreamCache
	videoFailed func(show dal4qnastage.ShowRef, err error)
	// referrals is Options.Referrals.
	referrals Referrals
	// deliveryReports is Options.DeliveryReports.
	deliveryReports DeliveryReporter
	// discounts is the first-purchase discount desk, nil when off.
	discounts *FirstDiscountDesk
	// firstPurchases records first purchases when the desk is off.
	firstPurchases *FirstPurchaseMarker
	// freeShows and adminChannels serve free-show claims (free_shows.go).
	freeShows     FreeShows
	adminChannels admin4qnastage.Channels
	claimantEmail func(ctx context.Context, userID string) (FreeShowsClaimant, error)
	calls         atomic.Uint64 // numbers calls, for a token a repeated request cannot share
	// sweepQuery, when set, replaces the sweep's query (tests only: the
	// in-memory adapter cannot continue a query ordered by a field).
	sweepQuery func(ctx context.Context, now time.Time, after dal.Cursor) ([]record.Record, dal.Cursor, error)

	limitFollowUpPlacements bool
}

// NewFacade constructs the QnAStage facade over db.
func NewFacade(db dal.DB, o Options) *Facade {
	return newFacade(db, o)
}

func newFacade(db dal.TransactionCoordinator, o Options) *Facade {
	if o.VideoOperations == nil {
		o.VideoOperations = new(VideoOperations)
	}
	f := &Facade{
		questionLiveTakes: o.EnableQuestionLiveTakes, takeSettlement: o.QuestionTakeSettlement, boostRanking: o.QuestionBoostRanking, boostRankShows: slices.Clone(o.QuestionBoostRankShows),
		purchaseAdmission:  o.PurchaseAdmission,
		videoOps:           o.VideoOperations,
		singleShowCheckout: o.SingleShowCheckout, singleShowAudience: o.SingleShowAudience,
		followUpRecoveryShows: slices.Clone(o.FollowUpRecoveryShows),
		redemptionAudience:    o.RedemptionAudience, followUpMedia: o.FollowUpMedia, requireAudienceOperator: o.RequireAudienceOperator, purchasedShows: o.PurchasedShows, singleShowLifecycle: o.TestSingleShowLifecycle, hostBroadcastRoom: o.HostBroadcastRoom, broadcastWithdrawal: o.BroadcastConsentWithdrawal, broadcastInvitationRemoval: o.BroadcastInvitationRemoval, narrowing: o.RoomNarrowing, narrowRetry: o.NarrowRetry, videoInvalidated: o.VideoInvalidated, roomMemberAccess: o.RoomMemberAccess, staffGrants: o.StaffGrants, guestInvites: o.GuestInvites, guestAdmission: o.GuestAdmission, guestInviteTx: o.GuestInviteTxReader, guestRemoval: o.GuestRemoval, roomStaffAccess: o.RoomStaffAccess, callInTurns: o.CallInTurns, callInEntitlements: o.CallInEntitlements, callInPrompts: o.CallInPrompts, hostBroadcastWording: o.CallInWording, callInWording: o.CallerBroadcastWording, callInConsents: o.CallInConsents, db: db, now: o.Now, random: o.Random, roles: o.Roles, happenings: o.Happenings, spaceRoles: o.SpaceRoles,
		showEntries: o.ShowEntries, limiter: newActionLimiter(), votes: newVoteStateCache(), codes: newCodeMemory(),
		counts: newCountFlights(), countFailed: o.CountFailed, contacts: o.Contacts, room: o.Room,
		unpaidVideoSpaces: slices.Clone(o.UnpaidVideoSpaces), videoSpaces: o.VideoSpaces.clone(), showRoom: o.ShowRoom, terminalRoom: o.TerminalRoom, streamer: o.Streamer, videoSynchronizer: o.VideoSynchronizer, streamChannels: o.StreamChannels, channelHandles: o.ChannelHandles, captions: o.Captions, userTitles: o.UserTitles, streamInstances: o.StreamInstances, banners: newFeaturedBanners(), onStream: newOnStreamCache(), videoFailed: o.VideoFailed,
		referrals: o.Referrals, deliveryReports: o.DeliveryReports}
	f.limitFollowUpPlacements = o.limitFollowUpPlacements
	if o.FollowUpCleanupOnly {
		f.followUpDeparture = f.followUpMedia
		f.followUpMedia = nil
	}

	if o.Video.usable() {
		f.video = o.Video
	}
	if f.now == nil {
		f.now = time.Now
	}
	if f.random == nil {
		f.random = rand.Reader
	}
	f.discounts = NewFirstDiscountDesk(db, o.FirstDiscounts, o.ChannelDiscounts, f.clock)
	recorder := o.FirstPurchases
	if unbound(recorder) && !unbound(o.FirstDiscounts) {
		recorder = o.FirstDiscounts
	}
	f.firstPurchases = NewFirstPurchaseMarker(recorder)
	f.adminChannels, f.claimantEmail = o.Admin.Channels, o.ClaimantEmail
	if FreeShowsRedeemable(o) {
		f.freeShows = o.FreeShows
	}
	return f
}

// FreeShowsRedeemable reports whether free-show codes can work under o: a
// claim records the first purchase (FirstPurchases, or FirstDiscounts as its
// recorder), and grants fund shows only through the purchase reservation at
// PublishShow, which also needs the redemption audience. Otherwise a claim
// would fail, or spend the code and the first purchase on shows that can
// never be published, so no code is created, listed or claimed.
func FreeShowsRedeemable(o Options) bool {
	return !unbound(o.PurchasedShows) && o.RedemptionAudience.Ready() && (!unbound(o.FirstPurchases) || !unbound(o.FirstDiscounts))
}

func (f *Facade) clock() time.Time {
	return f.now().UTC()
}

// staffLevel orders the staff roles: an organiser may do what a host may, a
// host what a moderator may.
type staffLevel int

const (
	levelModerator staffLevel = iota
	levelHost
	levelOrganiser
)

// authorize is the role check of Appendix B, done before the transaction
// and again on each retry (recheck).
// Space roles count only when the caller holds them in the show's Space.
// With the SpaceRoles port wired, the port answers them on every check (a
// staff command's retry is checked again by recheck; CreateShow and the
// staff board check once, before their transaction) (the port may keep a bounded cache), and a caller's own
// SpaceRoles are not used; without it, the caller's are.
func (f *Facade) authorize(ctx context.Context, show dal4qnastage.ShowRef, c Caller, need staffLevel) error {
	if c.UserID == "" {
		return ErrUnauthenticated
	}
	spaceRoles := c.spaceRolesIn(show.SpaceID)
	if f.spaceRoles != nil {
		var err error
		if spaceRoles, err = f.spaceRoles.SpaceRoles(ctx, c.UserID, show.SpaceID); err != nil {
			return err
		}
	}
	if slices.Contains(spaceRoles, SpaceRoleOwner) || slices.Contains(spaceRoles, SpaceRoleAdmin) {
		return nil
	}
	if need == levelOrganiser || f.roles == nil {
		return ErrForbidden
	}
	roles, err := f.roles.ParticipantRoles(ctx, show.SpaceID, show.ShowID, c.UserID)
	if err != nil {
		return err
	}
	if slices.Contains(roles, ParticipantRoleHost) {
		return nil
	}
	// A moderator must also be a contributor of the Space (D10).
	if need == levelModerator && slices.Contains(roles, ParticipantRoleModerator) && slices.Contains(spaceRoles, SpaceRoleContributor) {
		return nil
	}
	return ErrForbidden
}

// actionLimiter keeps "one action a second per person" (Appendix A, Limits)
// in this instance's memory: per instance, best effort; nothing is stored.
// A token names the request, so a transaction's own retry, or a retried
// request, is not refused as a second action.
type actionLimiter struct {
	mu   sync.Mutex
	last map[string]limiterEntry
	max  int
}

type limiterEntry struct {
	at    time.Time
	token string
}

func newActionLimiter() *actionLimiter {
	return &actionLimiter{last: make(map[string]limiterEntry), max: 10000}
}

func (l *actionLimiter) allow(userID, token string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.last[userID]; ok && now.Sub(last.at) < time.Second {
		if last.token == token {
			return nil
		}
		return ErrTooFast
	}
	if len(l.last) >= l.max {
		for id, e := range l.last {
			if now.Sub(e.at) >= time.Second {
				delete(l.last, id)
			}
		}
		if len(l.last) >= l.max {
			return ErrTooFast // bounded: more people acting this second than it holds
		}
	}
	l.last[userID] = limiterEntry{at: now, token: token}
	return nil
}

// admission remembers, for one call, that the one-a-second limit admitted
// it. A transaction function runs again when a record it read changed; that
// retry is the same action, so it must not be refused because the same
// person's next action was admitted in between (docs/slice2-plan.md,
// section 1). Only the limit is skipped: the role is checked again on every
// retry (recheck), and every check inside the transaction runs again.
type admission struct {
	admitted bool
	attempts int // the call's transaction attempts so far
}

// staffCall is one staff command's call: its role check, made before the
// transaction (Appendix B, Appendix T) and again at the start of every later
// attempt, and its admission. The level is the step's own, fixed once for the
// call, so a retry is never checked against another level: a host demoted to
// moderator between two attempts is refused a host step (docs/slice3-plan.md,
// A4).
type staffCall struct {
	admission
	f      *Facade
	ctx    context.Context // the call's context, not a transaction's
	show   dal4qnastage.ShowRef
	caller Caller
	need   staffLevel
}

// newStaffCall checks the caller's role for the step before its transaction.
func (f *Facade) newStaffCall(ctx context.Context, show dal4qnastage.ShowRef, caller Caller, need staffLevel) (*staffCall, error) {
	if err := f.authorize(ctx, show, caller, need); err != nil {
		return nil, err
	}
	return &staffCall{f: f, ctx: ctx, show: show, caller: caller, need: need}, nil
}

// recheck runs first in every attempt of the step's transaction. The first
// attempt follows the check newStaffCall made; every later attempt checks the
// role again, so a role removed between attempts refuses the retry before it
// reads or writes anything.
func (s *staffCall) recheck() error {
	s.attempts++
	if s.attempts == 1 {
		return nil
	}
	return s.f.authorize(s.ctx, s.show, s.caller, s.need)
}

// admit applies the one-a-second limit to the call once.
func (s *staffCall) admit(token string) error {
	return s.f.admit(&s.admission, s.caller.UserID, token)
}

// actionToken names one action for the one-a-second limit: the operation,
// the show and the parts that make it the same action (the question, the
// target state). A token is never shared by two shows or two operations, so
// a second action in another show, or another step on the same question, is
// refused within the second; only the same call's retry passes.
func actionToken(show dal4qnastage.ShowRef, op string, parts ...string) string {
	return strings.Join(append([]string{op, string(show.SpaceID), show.ShowID}, parts...), "\x1f")
}

// admit applies the one-a-second limit once per call.
func (f *Facade) admit(a *admission, userID, token string) error {
	if a.admitted {
		return nil
	}
	if err := f.limiter.allow(userID, token, f.clock()); err != nil {
		return err
	}
	a.admitted = true
	return nil
}

func validateShow(show dal4qnastage.ShowRef) error {
	if err := coretypes.ValidateSpaceID(show.SpaceID); err != nil {
		return errors.Join(ErrBadRequest, err)
	}
	if show.ShowID == "" {
		return errors.Join(ErrBadRequest, errors.New("showID is required"))
	}
	return nil
}

// get reads rec and reports whether it exists. Any other error is returned,
// never swallowed.
func get(ctx context.Context, tx dal.Getter, rec record.Record) (bool, error) {
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// mustGet reads a record the step needs, answering notFound when it is missing.
func mustGet(ctx context.Context, tx dal.Getter, rec record.Record, notFound error) error {
	exists, err := get(ctx, tx, rec)
	if err != nil {
		return err
	}
	if !exists {
		return notFound
	}
	return nil
}

// set is one field update: a top-level field, or a path into a map.
func set(value any, path ...string) update.Update {
	if len(path) == 1 {
		return update.ByFieldName(path[0], value)
	}
	return update.ByFieldPath(path, value)
}

func pathOf(u update.Update) string {
	if fp := u.FieldPath(); len(fp) > 0 {
		return strings.Join(fp, ".")
	}
	return u.FieldName()
}

// checkPaths refuses an update in which one field path is a prefix of
// another, which Firestore rejects in one write.
func checkPaths(updates []update.Update) error {
	for i, a := range updates {
		for j, b := range updates {
			pa, pb := pathOf(a), pathOf(b)
			if i != j && (pa == pb || strings.HasPrefix(pb, pa+".")) {
				return fmt.Errorf("%w: %q and %q", errPrefixPaths, pa, pb)
			}
		}
	}
	return nil
}

// write applies field updates to an existing record, after checking paths.
func write(ctx context.Context, tx dal.Updater, key *record.Key, updates ...update.Update) error {
	if err := checkPaths(updates); err != nil {
		return err
	}
	return tx.Update(ctx, key, updates)
}

// bump raises the list version inside the step's transaction (Appendix T,
// "Bump"; rule S1). o must have been read in the same transaction. It
// writes the stamp with a field update, without reading it, and returns
// open's updates (v, and removedAt for a removal) for the caller to write
// together with its own. A removal (T4b, T4c) sets removedAt to the new v.
func bump(ctx context.Context, tx dal.Updater, o *dbo4qnastage.OpenDbo, now time.Time, removal bool, stampFields ...update.Update) ([]update.Update, error) {
	o.V++
	openUpdates := []update.Update{set(o.V, dbo4qnastage.FieldV)}
	stamp := []update.Update{set(o.V, dbo4qnastage.FieldV), set(now, dbo4qnastage.FieldAt)}
	if removal {
		o.RemovedAt = o.V
		openUpdates = append(openUpdates, set(o.RemovedAt, dbo4qnastage.FieldRemovedAt))
		stamp = append(stamp, set(o.RemovedAt, dbo4qnastage.FieldRemovedAt))
	}
	stamp = append(stamp, stampFields...)
	return openUpdates, write(ctx, tx, dal4qnastage.NewStampKey(o.StampID), stamp...)
}

// pageOf is the closed page a question number belongs to (Appendix A).
func pageOf(number int) int {
	return (number - 1) / const4qnastage.EntriesPerPage
}
