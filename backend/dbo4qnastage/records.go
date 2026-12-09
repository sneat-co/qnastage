// Package dbo4qnastage holds QnAStage's stored records with every field
// STORAGE_SHEETS.md (backstage docs/qnastage, revision 13 at a45ce170) gives
// them, including fields later slices write (the charge, call-ins, usage), so
// reading and saving a record never drops a field. A value the sheet shows as
// null is a pointer stored as null while unset.
package dbo4qnastage

import "time"

// ShowKind is the show record's "kind" (Appendix B).
const ShowKind = "qnastageShow"

// Show states stored on the show record. ShowStatePlanning is the state at
// creation (Sheet 1a, R1, approved 2026-11-15); a show never goes back to it.
// slice 1 writes ShowStateScheduled where revision 14 says "paid" (Sheet 1c
// settles the name; docs/slice5-plan.md, section 6). ShowStateLive is read from the stamp's state being "the
// public form of the show's state" (Appendix A): going live (U9, not
// designed) would write it, and no step does yet, so End is unreachable in
// production until it exists.
const (
	ShowStatePlanning  = "planning"
	ShowStateScheduled = "scheduled"
	ShowStateLive      = "live"
	ShowStateEnded     = "ended"
	ShowStateCancelled = "cancelled"
)

// ShowVisibilityUnlisted is the default visibility; ShowVisibilityPublic
// (visibility.go) is the host's opt-in (AP-6d).
const ShowVisibilityUnlisted = "unlisted"

// ShowDbo is the show record at spaces/{space}/ext/qnastage/shows/{showID}
// (Sheet 1a, R1; revision 14, Appendix B). It holds no link to its calendar
// entry: once dated, the entry has the same ID (F11).
type ShowDbo struct {
	// PurchaseID is the original settled purchase for a paid video booking.
	PurchaseID string `json:"purchaseID,omitempty" firestore:"purchaseID,omitempty"`
	Kind       string `json:"kind" firestore:"kind"`
	// Title and Description (the agenda) live on the show (M-4): at most 100
	// and 5,000 bytes.
	Title        string       `json:"title" firestore:"title"`
	Description  string       `json:"description" firestore:"description"`
	Channel      *ShowChannel `json:"channel" firestore:"channel"`
	Level        *ShowLevel   `json:"level" firestore:"level"`
	Terms        *ShowTerms   `json:"terms" firestore:"terms"`
	Settings     ShowSettings `json:"settings" firestore:"settings"`
	State        string       `json:"state" firestore:"state"`
	Outcome      *string      `json:"outcome" firestore:"outcome"`
	Charge       *ShowCharge  `json:"charge" firestore:"charge"`
	Refund       *ShowRefund  `json:"refund" firestore:"refund"`
	Moves        ShowMoves    `json:"moves" firestore:"moves"`
	Room         *string      `json:"room" firestore:"room"`
	Stream       *ShowStream  `json:"stream" firestore:"stream"`
	CallInsAired int          `json:"callInsAired" firestore:"callInsAired"`
	// VideoQuestionsPlayed counts questions presented with a clip (L39,
	// owner-approved 2026-11-19); hiding one does not lower it.
	VideoQuestionsPlayed int `json:"videoQuestionsPlayed,omitempty" firestore:"videoQuestionsPlayed,omitempty"`
	// DemoClaimID names the demo's claim ext/qnastage/demos/{id}, set when
	// its room first opens (L40, owner-approved 2026-11-19).
	DemoClaimID string `json:"demoClaimID,omitempty" firestore:"demoClaimID,omitempty"`
	// PublishedAt is set by Publish (Sheet 1c, P2); null while planning.
	PublishedAt        *time.Time `json:"publishedAt" firestore:"publishedAt"`
	Code               string     `json:"code" firestore:"code"`
	// Slug is the show's human-friendly URL segment under /ask/{handle}/{slug},
	// defaulting to YYYY-MM-DD at creation and editable while planning.
	Slug               string     `json:"slug,omitempty" firestore:"slug,omitempty"`
	StampID            string     `json:"stampID" firestore:"stampID"`
	SweepAt            *time.Time `json:"sweepAt" firestore:"sweepAt"`
	HappeningCheckedAt *time.Time `json:"happeningCheckedAt" firestore:"happeningCheckedAt"`
	Usage              *ShowUsage `json:"usage" firestore:"usage"`
	// EndedAt is written by T7 ("S (state ended, endedAt)") and indexed with
	// kind and state for Sheet E's count; the JSON example does not show it.
	EndedAt *time.Time `json:"endedAt" firestore:"endedAt"`
	// The video timing fields (storage screen item 6, approved by the owner
	// 2026-11-16): when the show went live, its granted live minutes and the
	// number of applied extensions. Left out of a text show's record.
	LiveAt         *time.Time `json:"liveAt,omitempty" firestore:"liveAt,omitempty"`
	GrantedMinutes int        `json:"grantedMinutes,omitempty" firestore:"grantedMinutes,omitempty"`
	Extensions     int        `json:"extensions,omitempty" firestore:"extensions,omitempty"`
	CreatedBy      string     `json:"createdBy" firestore:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt" firestore:"createdAt"`

	// The video-question counters (video.go; VIDEO_QUESTIONS_SHEET.md
	// Sheet V2): waiting or approved, waiting, and recordings given AI text.
	ClipsHeld    int `json:"clipsHeld,omitempty" firestore:"clipsHeld,omitempty"`
	ClipsWaiting int `json:"clipsWaiting,omitempty" firestore:"clipsWaiting,omitempty"`
	AIRuns       int `json:"aiRuns,omitempty" firestore:"aiRuns,omitempty"`
}

// SpaceDbo is the QnAStage space record spaces/{space}/ext/qnastage
// (revision 14, Appendix B; Sheet 1a, R3).
type SpaceDbo struct {
	AskPage *AskPage `json:"askPage,omitempty" firestore:"askPage,omitempty"`
	// PageChannels are the creator channels associated with this AskStage page
	// (YouTube, Twitch, Kick, TikTok, X, etc.), at most MaxSpaceChannels.
	PageChannels []PageChannel `json:"pageChannels,omitempty" firestore:"pageChannels,omitempty"`
	// AutoRefunds counts automatic refunds per UTC month (T12, not built).
	AutoRefunds map[string]int `json:"autoRefunds,omitempty" firestore:"autoRefunds,omitempty"`
	// ShowsCreated is the creation counter of the 50-a-day limit (R3).
	ShowsCreated *ShowsCreated `json:"showsCreated,omitempty" firestore:"showsCreated,omitempty"`
	// Channels are the video streaming channels linked to the Space, at most
	// MaxSpaceChannels (videostreaming storage proposal, approved
	// 2026-11-19), so the go-live picker lists them without a cross-collection
	// query. The videostreaming link/unlink transaction maintains it.
	Channels []SpaceChannel `json:"channels,omitempty" firestore:"channels,omitempty"`
	// Founding holds this Space's Founding Membership entitlement when present.
	Founding *FoundingMembershipDbo `json:"founding,omitempty" firestore:"founding,omitempty"`
}

// MaxSpaceChannels bounds SpaceDbo.Channels.
const MaxSpaceChannels = 5

// SpaceChannel is one of the Space record's "channels": a platform and the
// platform's immutable channel ID (YouTube "UC…"), never a handle.
type SpaceChannel struct {
	Platform  string `json:"platform" firestore:"platform"`
	ChannelID string `json:"channelID" firestore:"channelID"`
}

// ShowsCreated counts the shows a Space created on one UTC day, deleted ones
// included (M-5, M-6).
type ShowsCreated struct {
	Day   string `json:"day" firestore:"day"`
	Count int    `json:"count" firestore:"count"`
}

// ShowChannel is the show record's "channel".
type ShowChannel struct {
	Platform string `json:"platform" firestore:"platform"`
	// ChannelID is the platform's immutable channel ID, set once a host goes
	// live with a linked videostreaming channel; empty on older shows.
	ChannelID string `json:"channelID,omitempty" firestore:"channelID,omitempty"`
	Handle    string `json:"handle" firestore:"handle"`
}

// Show levels (Sheet 1c, P1, approved 2026-11-15): a free text show, or a
// paid video show (its Publish is not built: "Paid video shows are not
// available yet").
const (
	LevelText  = "text"
	LevelVideo = "video"
)

// ShowLevel is the show record's "level": its kind (Sheet 1c, P1), set at
// create, changed freely while planning and fixed at Publish, and the price
// level of a paid show (revision 14, L23), which is
// left out of the stored record while unset.
type ShowLevel struct {
	Kind string `json:"kind" firestore:"kind"`
	// Demo marks a demo video show (L36, owner-approved 2026-11-19: "demo:
	// true" on the show), kept on the level so a level rewrite keeps it.
	Demo        bool       `json:"demo,omitempty" firestore:"demo,omitempty"`
	PriceMinor  int64      `json:"priceMinor,omitempty" firestore:"priceMinor,omitempty"`
	Currency    string     `json:"currency,omitempty" firestore:"currency,omitempty"`
	Band        string     `json:"band,omitempty" firestore:"band,omitempty"`
	Source      string     `json:"source,omitempty" firestore:"source,omitempty"`
	Subscribers *int64     `json:"subscribers,omitempty" firestore:"subscribers,omitempty"`
	ReadAt      time.Time  `json:"readAt,omitzero" firestore:"readAt,omitempty"`
	ConfirmedBy *string    `json:"confirmedBy,omitempty" firestore:"confirmedBy,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty" firestore:"confirmedAt,omitempty"`
}

// LevelKind is the show's level kind; a show stored without a level (none is
// written so since Sheet 1c) reads as text, a new plan's level (T-1).
func (s *ShowDbo) LevelKind() string {
	if s.Level == nil {
		return LevelText
	}
	return s.Level.Kind
}

// IsDemo reports a demo video show (L36).
func (s *ShowDbo) IsDemo() bool {
	return s.Level != nil && s.Level.Kind == LevelVideo && s.Level.Demo
}

// ShowTerms is the show record's "terms".
type ShowTerms struct {
	Version     string    `json:"version" firestore:"version"`
	RefundTerms string    `json:"refundTerms" firestore:"refundTerms"`
	By          string    `json:"by" firestore:"by"`
	At          time.Time `json:"at" firestore:"at"`
	// Withdrawal is the version of the EU withdrawal-right line the payer
	// ticked with these terms (By, At). Absent on terms accepted before it.
	Withdrawal string `json:"withdrawal,omitempty" firestore:"withdrawal,omitempty"`
}

// ShowSettings is the show record's "settings".
type ShowSettings struct {
	ThankYouMessage string `json:"thankYouMessage,omitempty" firestore:"thankYouMessage,omitempty"`
	Visibility      string `json:"visibility" firestore:"visibility"`
	CallerSeconds   int    `json:"callerSeconds" firestore:"callerSeconds"`
	// Counters is N, the number of vote tallies: 10 or 200 (Appendix A).
	Counters int `json:"counters" firestore:"counters"`
}

// ShowCharge is the show record's "charge" (Paymentus direct charge).
type ShowCharge struct {
	ID            string `json:"id" firestore:"id"`
	State         string `json:"state" firestore:"state"`
	CancelEpisode int64  `json:"cancelEpisode" firestore:"cancelEpisode"`
	// Dispute's shape is not defined by the sheet; it is kept as stored.
	Dispute any `json:"dispute" firestore:"dispute"`
	// DiscountCents and DiscountCode are S6 (storage r3, approved
	// 2026-11-20): the first-purchase discount frozen on this charge, taken
	// off level.priceMinor. The charge's paid amount is PaidMinor.
	DiscountCents int64  `json:"discountCents,omitempty" firestore:"discountCents,omitempty"`
	DiscountCode  string `json:"discountCode,omitempty" firestore:"discountCode,omitempty"`
	// Attempt (S6; founder, 2026-11-20: "Approve attempt field
	// (Recommended)") numbers the show's charges. A discounted charge has one
	// checkout, so after it lapses the next checkout is a new charge with
	// attempt+1. Absent (0) is the show's first charge, under the original
	// product key show:<space>:<show>:pay; attempt n >= 1 is under
	// show:<space>:<show>:pay:<n> (facade4qnastage.SingleShowChargeKeyAt).
	Attempt int `json:"attempt,omitempty" firestore:"attempt,omitempty"`
}

// NeedsNewCharge reports whether the next checkout of a show whose current
// charge is c is a new charge: c lapsed (expired) after its one discounted
// checkout, or discount IDs are presented to a lapsed full-price charge.
func (c *ShowCharge) NeedsNewCharge(discountPresented bool) bool {
	return c != nil && c.State == "expired" && (c.DiscountCents > 0 || discountPresented)
}

// PaidMinor is what the show's charge pays: the level's price less the
// charge's first-purchase discount (S6). Without a charge it is the price.
func (s *ShowDbo) PaidMinor() int64 {
	if s.Level == nil {
		return 0
	}
	if s.Charge == nil {
		return s.Level.PriceMinor
	}
	return s.Level.PriceMinor - s.Charge.DiscountCents
}

// ShowRefund is the show record's "refund", set once (T12).
type ShowRefund struct {
	Reason string    `json:"reason" firestore:"reason"`
	State  string    `json:"state" firestore:"state"`
	At     time.Time `json:"at" firestore:"at"`
}

// ShowMoves is the show record's "moves".
type ShowMoves struct {
	Count int `json:"count" firestore:"count"`
}

// ShowStream is the show record's "stream" (time on air, D12).
type ShowStream struct {
	ProviderStreamID *string             `json:"providerStreamID" firestore:"providerStreamID"`
	Destinations     []StreamDestination `json:"destinations" firestore:"destinations"`
	Intervals        []StreamInterval    `json:"intervals" firestore:"intervals"`
	Measurement      string              `json:"measurement" firestore:"measurement"`
	// LastError is the stream's last failure (storage screen item 6): a
	// fixed code, never a provider message (it may echo the stream key).
	LastError string `json:"lastError,omitempty" firestore:"lastError,omitempty"`
	// Mode is written at Go live (L35, owner-approved 2026-11-19): "rtmp"
	// when a destination was given, "none" when the show streams nowhere.
	// A show live before this field existed has none stored and reads as rtmp.
	Mode string `json:"mode,omitempty" firestore:"mode,omitempty"`
	// Vertical, Background and DestinationIDs are the go-live picture
	// (videostreaming storage proposal, approved 2026-11-19): whether a 9:16
	// feed was asked for, the background chosen, and the saved destinations
	// used (IDs only, never key material), so a retry re-resolves them.
	Vertical       bool              `json:"vertical,omitempty" firestore:"vertical,omitempty"`
	Background     *StreamBackground `json:"background,omitempty" firestore:"background,omitempty"`
	DestinationIDs []string          `json:"destinationIDs,omitempty" firestore:"destinationIDs,omitempty"`
	// BackgroundURLs are the background's resolved public https URLs (at
	// most 1024 bytes each), stored at go-live (founder-approved 2026-11-19)
	// so a restarted host resumes the picture without resolving it again.
	BackgroundURLs *StreamBackgroundURLs `json:"backgroundURLs,omitempty" firestore:"backgroundURLs,omitempty"`
	// VerticalStatus is "failed" once the portrait feed stopped while the
	// landscape stream kept going, with the time it was recorded.
	VerticalStatus   string     `json:"verticalStatus,omitempty" firestore:"verticalStatus,omitempty"`
	VerticalFailedAt *time.Time `json:"verticalFailedAt,omitempty" firestore:"verticalFailedAt,omitempty"`
	// Watch are the public links where the show can be watched (host-set,
	// founder-approved 2026-11-19); see StreamWatch.
	Watch []StreamWatch `json:"watch,omitempty" firestore:"watch,omitempty"`
}

// VerticalStatusFailed is stream.verticalStatus after the portrait feed stopped.
const VerticalStatusFailed = "failed"

// StreamBackground is stream.background: exactly one of a built-in preset or
// a channel's custom background.
type StreamBackground struct {
	Preset       string `json:"preset,omitempty" firestore:"preset,omitempty"`
	BackgroundID string `json:"backgroundID,omitempty" firestore:"backgroundID,omitempty"`
}

// StreamBackgroundURLs is stream.backgroundURLs: one image per orientation.
type StreamBackgroundURLs struct {
	Landscape string `json:"landscape,omitempty" firestore:"landscape,omitempty"`
	Portrait  string `json:"portrait,omitempty" firestore:"portrait,omitempty"`
}

// Stream modes (stream.mode, L35).
const (
	StreamModeRTMP = "rtmp"
	StreamModeNone = "none"
)

// StreamMode is the show's stored stream mode; a live show without one
// (written before L35) streams, so it reads as rtmp.
func (s *ShowDbo) StreamMode() string {
	if s.Stream != nil && s.Stream.Mode == StreamModeNone {
		return StreamModeNone
	}
	return StreamModeRTMP
}

// StreamDestination is one of stream.destinations.
type StreamDestination struct {
	Label string `json:"label" firestore:"label"`
	// Health's shape is not defined by the sheet; it is kept as stored.
	Health any `json:"health" firestore:"health"`
}

// StreamInterval is one of stream.intervals.
type StreamInterval struct {
	Start       time.Time  `json:"start" firestore:"start"`
	Stop        *time.Time `json:"stop" firestore:"stop"`
	ConfirmedAt *time.Time `json:"confirmedAt" firestore:"confirmedAt"`
}

// ShowUsage is the show record's "usage", counted once after End (Sheet E).
type ShowUsage struct {
	Questions    int `json:"questions" firestore:"questions"`
	Approved     int `json:"approved" firestore:"approved"`
	Votes        int `json:"votes" firestore:"votes"`
	CallIns      int `json:"callIns" firestore:"callIns"`
	Participants int `json:"participants" firestore:"participants"`
}

// Submissions states (Appendix A, Controls). Paused and closed stop
// submissions only.
const (
	SubmissionsOpen   = "open"
	SubmissionsPaused = "paused"
	SubmissionsClosed = "closed"
)

// controls.voting: open until End (T7), which closes it.
const (
	VotingOpen   = "open"
	VotingClosed = "closed"
)

// ControlsDbo is board/controls (Appendix A).
type ControlsDbo struct {
	Submissions string     `json:"submissions" firestore:"submissions"`
	Voting      string     `json:"voting" firestore:"voting"`
	Current     *string    `json:"current" firestore:"current"`
	Rev         int        `json:"rev" firestore:"rev"`
	EndedAt     *time.Time `json:"endedAt" firestore:"endedAt"`
	StampID     string     `json:"stampID" firestore:"stampID"`
	// AiredAt is the latest presentation, finish or live-take time recorded
	// for the show. Later on-air times and End never go below it, so a
	// skewed clock cannot order them before the records they follow.
	AiredAt *time.Time `json:"airedAt,omitempty" firestore:"airedAt,omitempty"`
}

// Ended reports whether End has run.
func (c *ControlsDbo) Ended() bool {
	return c.EndedAt != nil
}

// Short statuses kept in open.statusOf (Appendix A, Open).
const (
	StatusOfPresenting = "p"
	StatusOfFinished   = "f"
	StatusOfHidden     = "h"
)

// OpenDbo is board/open (Appendix A): the one record each list version is
// built from.
type OpenDbo struct {
	V             int               `json:"v" firestore:"v"`
	RemovedAt     int               `json:"removedAt" firestore:"removedAt"`
	Current       *string           `json:"current" firestore:"current"`
	StampID       string            `json:"stampID" firestore:"stampID"`
	NextNumber    int               `json:"nextNumber" firestore:"nextNumber"`
	Page          int               `json:"page" firestore:"page"`
	PageChangedAt map[string]int    `json:"pageChangedAt" firestore:"pageChangedAt"`
	StatusOf      map[string]string `json:"statusOf" firestore:"statusOf"`
	Entries       []Entry           `json:"entries" firestore:"entries"`
}

// SetStatusOf records q's short status, starting the map if needed.
func (o *OpenDbo) SetStatusOf(q, status string) {
	if o.StatusOf == nil {
		o.StatusOf = map[string]string{}
	}
	o.StatusOf[q] = status
}

// SetPageChangedAt records the list version of closed page k's last change.
func (o *OpenDbo) SetPageChangedAt(k string, v int) {
	if o.PageChangedAt == nil {
		o.PageChangedAt = map[string]int{}
	}
	o.PageChangedAt[k] = v
}

// Entry is one approved question in open.entries or a page (Appendix A). A
// hidden entry keeps only ID, N and Hidden.
type Entry struct {
	ID     string     `json:"id" firestore:"id"`
	N      int        `json:"n" firestore:"n"`
	Text   string     `json:"text,omitempty" firestore:"text,omitempty"`
	Name   string     `json:"name,omitempty" firestore:"name,omitempty"`
	At     *time.Time `json:"at,omitempty" firestore:"at,omitempty"`
	Hidden bool       `json:"hidden,omitempty" firestore:"hidden,omitempty"`

	// An approved video question's public part (video.go; Sheet V2): the
	// text's source, the AI's text, the clip's public name and its seconds.
	Src  string `json:"src,omitempty" firestore:"src,omitempty"`
	AI   string `json:"ai,omitempty" firestore:"ai,omitempty"`
	Clip string `json:"clip,omitempty" firestore:"clip,omitempty"`
	Sec  int    `json:"sec,omitempty" firestore:"sec,omitempty"`
}

// PageDbo is board/page-{k} (Appendix A): 100 entries and the list version
// of its last change.
type PageDbo struct {
	Entries   []Entry `json:"entries" firestore:"entries"`
	ChangedAt int     `json:"changedAt" firestore:"changedAt"`
}

// Question statuses (Appendix A). A finished question never reopens (D1).
// The same values are kept in people/{u}.mine.
const (
	QuestionPending    = "pending"
	QuestionApproved   = "approved"
	QuestionRejected   = "rejected"
	QuestionHidden     = "hidden"
	QuestionPresenting = "presenting"
	QuestionFinished   = "finished"
	// QuestionWithdrawn is a question its author withdrew while it waited
	// (T4c; the owner approved this value 2026-11-15). Like a rejected
	// question it is never public, cannot be approved and holds no waiting
	// place, but it reads "withdrawn", so the author's own list does not say
	// a moderator turned it down. Questions withdrawn before this value
	// existed are stored as rejected and stay so (no migration).
	QuestionWithdrawn = "withdrawn"
)

// Decision actions recorded in question.decided.action.
const (
	ActionApprove = "approve"
	ActionReject  = "reject"
	ActionHide    = "hide"
)

// RemovedText replaces a question's text when its author asks for removal
// (Appendix A, "Removal at the author's request").
const RemovedText = "removed at the author's request"

// QuestionDbo is questions/{q} (Appendix A). Number is null until approved:
// "number counts approvals from 1", and the sheet shows unset values as null.
type QuestionDbo struct {
	LiveTake *QuestionLiveTake `json:"liveTake,omitempty" firestore:"liveTake,omitempty"`
	// SettlementDue is set with LiveTake and cleared once its settlement
	// completed, so recovery reads only takes that still need settling.
	SettlementDue bool            `json:"settlementDue,omitempty" firestore:"settlementDue,omitempty"`
	Text          string          `json:"text" firestore:"text"`
	Author        Author          `json:"author" firestore:"author"`
	Status        string          `json:"status" firestore:"status"`
	Number        *int            `json:"number" firestore:"number"`
	SubmittedAt   time.Time       `json:"submittedAt" firestore:"submittedAt"`
	Decided       *Decided        `json:"decided" firestore:"decided"`
	PresentedAt   *time.Time      `json:"presentedAt" firestore:"presentedAt"`
	FinishedAt    *time.Time      `json:"finishedAt" firestore:"finishedAt"`
	CallIn        *QuestionCallIn `json:"callIn" firestore:"callIn"`

	// A video question's part (video.go; Sheet V2): who wrote the text, the
	// AI's own text when the viewer changed it, and the clip.
	TextSource string         `json:"textSource,omitempty" firestore:"textSource,omitempty"`
	AIText     string         `json:"aiText,omitempty" firestore:"aiText,omitempty"`
	Video      *QuestionVideo `json:"video,omitempty" firestore:"video,omitempty"`
}

// QuestionLiveTake identifies the first explicit on-air take by a current show host.
type QuestionLiveTake struct {
	At time.Time `json:"at" firestore:"at"`
	By string    `json:"by" firestore:"by"`
}

// Author is question.author.
type Author struct {
	UserID      string `json:"userID" firestore:"userID"`
	DisplayName string `json:"displayName" firestore:"displayName"`
}

// Decided is question.decided: the last decision only.
type Decided struct {
	By     string    `json:"by" firestore:"by"`
	At     time.Time `json:"at" firestore:"at"`
	Action string    `json:"action" firestore:"action"`
}

// QuestionCallIn is question.callIn (Sheet C; written by a later slice).
type QuestionCallIn struct {
	State     string  `json:"state" firestore:"state"`
	RequestID string  `json:"requestID" firestore:"requestID"`
	Outcome   *string `json:"outcome" firestore:"outcome"`
}

// PersonDbo is people/{userID} (Appendix A).
type PersonDbo struct {
	FollowUpRevision int                    `json:"followUpRevision,omitempty" firestore:"followUpRevision,omitempty"`
	FollowUpRoomID   string                 `json:"followUpRoomID,omitempty" firestore:"followUpRoomID,omitempty"`
	DisplayName      string                 `json:"displayName" firestore:"displayName"`
	FirstSeenAt      time.Time              `json:"firstSeenAt" firestore:"firstSeenAt"`
	Pending          map[string]PendingText `json:"pending" firestore:"pending"`
	Mine             map[string]string      `json:"mine" firestore:"mine"`
	Votes            map[string]bool        `json:"votes" firestore:"votes"`
	CallIn           *PersonCallIn          `json:"callIn" firestore:"callIn"`

	// Video questions (video.go; Sheet V2): the one unsent recording, the
	// show's recordings and AI texts, and "no more video in this show".
	Draft      *ClipDraft `json:"draft,omitempty" firestore:"draft,omitempty"`
	Recordings int        `json:"recordings,omitempty" firestore:"recordings,omitempty"`
	AITexts    int        `json:"aiTexts,omitempty" firestore:"aiTexts,omitempty"`
	NoVideo    bool       `json:"noVideo,omitempty" firestore:"noVideo,omitempty"`
}

// PendingText is one waiting question kept on the person record.
type PendingText struct {
	Text string    `json:"text" firestore:"text"`
	At   time.Time `json:"at" firestore:"at"`
	// V marks a waiting video question (Sheet V2).
	V bool `json:"v,omitempty" firestore:"v,omitempty"`
}

// PersonCallIn is person.callIn (Sheet C; written by a later slice).
type PersonCallIn struct {
	QuestionID string    `json:"questionID" firestore:"questionID"`
	State      string    `json:"state" firestore:"state"`
	Prompts    int       `json:"prompts" firestore:"prompts"`
	PromptID   string    `json:"promptID" firestore:"promptID"`
	ExpiresAt  time.Time `json:"expiresAt" firestore:"expiresAt"`
}

// VoteCountDbo is voteCounts/{n} (Appendix A).
type VoteCountDbo struct {
	Counts map[string]int `json:"counts" firestore:"counts"`
	Total  int            `json:"total" firestore:"total"`
}

// Public show states on the stamp (Appendix A, Stamp).
const (
	StampScheduled = "scheduled"
	StampLive      = "live"
	StampEnding    = "ending"
	StampEnded     = "ended"
	StampCancelled = "cancelled"
)

// Stamp modes, fixed when the show is created (decision 3).
const (
	ModeListen = "listen"
	ModePoll   = "poll"
)

// StampDbo is ext/qnastage/showStamps/{stampID} (Appendix A, decisions 2a
// and 2b): the only QnAStage record anyone may read.
type StampDbo struct {
	V           int       `json:"v" firestore:"v"`
	RemovedAt   int       `json:"removedAt" firestore:"removedAt"`
	At          time.Time `json:"at" firestore:"at"`
	State       string    `json:"state" firestore:"state"`
	Submissions string    `json:"submissions" firestore:"submissions"`
	Current     *string   `json:"current" firestore:"current"`
	Mode        string    `json:"mode" firestore:"mode"`
}

// Field names used in field updates. A step's updates never hold one path
// that is a prefix of another (Firestore refuses that).
const (
	FieldV             = "v"
	FieldRemovedAt     = "removedAt"
	FieldAt            = "at"
	FieldSubmissions   = "submissions"
	FieldCurrent       = "current"
	FieldRev           = "rev"
	FieldStatus        = "status"
	FieldNumber        = "number"
	FieldDecided       = "decided"
	FieldPresentedAt   = "presentedAt"
	FieldLiveTake      = "liveTake"
	FieldSettlementDue = "settlementDue"
	FieldAiredAt       = "airedAt"
	FieldFinishedAt    = "finishedAt"
	FieldSubmittedAt   = "submittedAt"
	FieldText          = "text"
	FieldAuthor        = "author"
	FieldDisplayName   = "displayName"
	FieldPending       = "pending"
	FieldMine          = "mine"
	FieldVotes         = "votes"
	FieldNextNumber    = "nextNumber"
	FieldPage          = "page"
	FieldPageChangedAt = "pageChangedAt"
	FieldStatusOf      = "statusOf"
	FieldEntries       = "entries"
	FieldChangedAt     = "changedAt"
	FieldCounts        = "counts"
	FieldTotal         = "total"
	FieldVoting        = "voting"
	FieldEndedAt       = "endedAt"
	FieldState         = "state"
	FieldUsage         = "usage"
	FieldTitle         = "title"
	FieldDescription   = "description"
	FieldSlug          = "slug"
	FieldStampID       = "stampID"
	FieldCreatedBy     = "createdBy"
	FieldShowsCreated  = "showsCreated"
	FieldDay           = "day"
	FieldCount         = "count"
	// FieldMoves and FieldSweepAt are written by a published show's move
	// (Sheet 1b, D4): moves.count and sweepAt, never moves itself.
	FieldMoves   = "moves"
	FieldSweepAt = "sweepAt"
	// FieldLiveAt, FieldGrantedMinutes and FieldExtensions are the video
	// timing fields; FieldStream is the stream (Sheet B).
	FieldLiveAt         = "liveAt"
	FieldGrantedMinutes = "grantedMinutes"
	FieldExtensions     = "extensions"
	FieldStream         = "stream"
	// FieldMode is stream.mode (L35).
	FieldMode = "mode"
	// The go-live picture's fields: show.channel and stream.vertical,
	// stream.background, stream.destinationIDs, stream.verticalStatus and
	// stream.verticalFailedAt; FieldChannels is the Space record's channels.
	FieldChannel          = "channel"
	FieldVertical         = "vertical"
	FieldBackground       = "background"
	FieldDestinationIDs   = "destinationIDs"
	FieldBackgroundURLs   = "backgroundURLs"
	FieldVerticalStatus   = "verticalStatus"
	FieldVerticalFailedAt = "verticalFailedAt"
	FieldChannels         = "channels"
	FieldPageChannels     = "pageChannels"
	// FieldWatch is stream.watch.
	FieldWatch = "watch"
	// FieldLevel and FieldKind are edit's level.kind (Sheet 1c, A), never
	// level itself; FieldPublishedAt is Publish's (P2).
	FieldLevel       = "level"
	FieldKind        = "kind"
	FieldPublishedAt = "publishedAt"
	// The video questions' fields (video.go).
	FieldDraft        = "draft"
	FieldRecordings   = "recordings"
	FieldAITexts      = "aiTexts"
	FieldNoVideo      = "noVideo"
	FieldVideo        = "video"
	FieldPub          = "pub"
	FieldPurge        = "purge"
	FieldAIText       = "aiText"
	FieldTextSource   = "textSource"
	FieldClipsHeld    = "clipsHeld"
	FieldClipsWaiting = "clipsWaiting"
	FieldAIRuns       = "aiRuns"
)

// Str returns a pointer to s, for a nullable string field.
func Str(s string) *string {
	return &s
}

// Value returns the string a nullable field holds, or "".
func Value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
