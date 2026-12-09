package const4qnastage

// Storage names, from STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/qnastage, revision 13 at a45ce170, placement approved 2026-11-14), and
// the show's own place from SHOW_RECORD_SHEET.md (Sheet 1a, R1 and R2,
// approved 2026-11-15).
const (
	// ExtCollection is the platform's "ext" collection: spaces/{space}/ext/{ext}
	// and the global ext/{ext} root.
	ExtCollection = "ext"

	// ExtensionIDString is ExtensionID as an untyped constant, for record keys.
	ExtensionIDString = "qnastage"

	// ShowsCollection holds the show records under the QnAStage space record:
	// spaces/{space}/ext/qnastage/shows/{showID} (Sheet 1a, R1).
	ShowsCollection = "shows"

	// PurchasesCollection holds settled packs and settled subscription periods.
	PurchasesCollection = "purchases"
	// AskQuestionsCollection holds private submissions to the Space Ask page.
	AskQuestionsCollection = "askQuestions"
	// FreeShowGrantsCollection holds the free shows a platform admin's code
	// granted a Space (storage F2, approved 2026-11-20), one per code.
	FreeShowGrantsCollection = "freeShowGrants"
	// FreeShowGrantIDPrefix starts a show's purchaseID when a free-show
	// grant funds it: "fsg_" + the code.
	FreeShowGrantIDPrefix = "fsg_"

	// QuestionsCollection holds one record per question (Sheet A).
	QuestionsCollection = "questions"
	// PeopleCollection holds one record per person who asks or votes (Sheet A).
	PeopleCollection = "people"
	// VoteCountsCollection holds the N vote tallies (Sheet A).
	VoteCountsCollection = "voteCounts"
	// BoardCollection holds controls, open and the closed pages (Sheet A).
	BoardCollection = "board"
	// BoardControlsID is the ID of the controls record in BoardCollection.
	BoardControlsID = "controls"
	// BoardOpenID is the ID of the open record in BoardCollection.
	BoardOpenID = "open"
	// BoardPageIDPrefix prefixes a closed page's number: page-{k}.
	BoardPageIDPrefix = "page-"
	// ShowStampsCollection holds the public note per show, under ext/qnastage
	// (decisions 2a, 2b).
	ShowStampsCollection = "showStamps"
	// DemosCollection holds one claim per demo taken live, under
	// ext/qnastage (L36, owner-approved 2026-11-19).
	DemosCollection = "demos"
	// FoundingConfigCollection holds Founding Membership campaign configuration
	// and async progress under ext/qnastage.
	FoundingConfigCollection = "foundingConfig"
	// FoundingTiersCollection holds per-tier Founding Membership allocation
	// counters ({campaignID}_{tier}) under ext/qnastage.
	FoundingTiersCollection = "foundingTiers"
	// FoundingDirectoryCollection holds public opt-in Founding Membership
	// directory entries under ext/qnastage.
	FoundingDirectoryCollection = "foundingDirectory"
	// FoundingOrdersCollection holds Space-bounded Founding Membership checkout
	// reservations and orders under spaces/{space}/ext/qnastage.
	FoundingOrdersCollection = "foundingOrders"
	// ShowSlugKind is the slug namespace kind of show codes (Sheet D).
	ShowSlugKind = "show"
)

// Limits from STORAGE_SHEETS.md Appendix A "Limits" (decision 4, approved 2026-11-14).
const (
	// QuestionTextMaxChars is the longest typed question, in characters.
	QuestionTextMaxChars = 300
	// QuestionTextMaxBytes is the longest typed question, in UTF-8 bytes.
	QuestionTextMaxBytes = 1200
	// DisplayNameMaxChars is the longest display name, in characters.
	DisplayNameMaxChars = 40
	// WaitingQuestionsPerPerson is how many questions one person may have waiting.
	WaitingQuestionsPerPerson = 3
	// OwnQuestionsListed bounds a person's "mine" map.
	OwnQuestionsListed = 50
	// ApprovedQuestionsPerShow is the most approvals a show takes.
	ApprovedQuestionsPerShow = 5000
	// EntriesPerPage is how many approved entries open holds before they roll
	// over into a closed page.
	EntriesPerPage = 100
	// ShowCodeLength is the length of a show code.
	ShowCodeLength = 6
	// ShowCodeAlphabet is the Sheet D alphabet: digits 2-9 and consonants.
	ShowCodeAlphabet = "23456789bcdfghjkmnpqrstvwxz"
	// ShowCodeTries is how many codes T0 draws before giving up on clashes.
	ShowCodeTries = 5
	// TalliesListen is the tally count of shows up to the large pilot.
	TalliesListen = 10
	// TalliesPoll is the tally count of the largest shows.
	TalliesPoll = 200
)

// Planning limits (Sheet 1a, R1, R3, R4; revision 14's limits of 50 and 20).
const (
	// ShowTitleMaxBytes is the longest show title, in UTF-8 bytes.
	ShowTitleMaxBytes = 100
	// ShowDescriptionMaxBytes is the longest agenda, in UTF-8 bytes.
	ShowDescriptionMaxBytes = 5000
	// ShowsCreatedPerDay is how many shows a Space may create per UTC day,
	// deleted ones included (M-5, M-6).
	ShowsCreatedPerDay = 50
	// ShowsNotStarted is how many shows of a Space may be planning or
	// scheduled at once (F6).
	ShowsNotStarted = 20
	// EndedShowsRead bounds Studio's Completed list read: one equality query
	// on the state index, without an order (no composite index), sorted by
	// endedAt in memory; EndedShowsListed of them are answered.
	EndedShowsRead   = 100
	EndedShowsListed = 20
	// RequestIDMinChars and RequestIDMaxChars bound create's request ID.
	RequestIDMinChars = 16
	RequestIDMaxChars = 64
	// ChannelFieldMaxBytes bounds the channel's platform and handle.
	ChannelFieldMaxBytes = 100
	// MovesAfterPublish is how many times a published show's start may change
	// through QnAStage (Sheet 1b, D4; decision 4).
	MovesAfterPublish = 2
	// NoStartAfterHours is the no-start deadline after the scheduled start
	// (D15): a published show's sweepAt is its start plus this.
	NoStartAfterHours = 24
	// StartLiveWindowMinutes is how early the host may press Go live
	// (Sheet 1d, C-5): from the planned start minus this. Go live checks both
	// ends itself, so the rule holds whether or not the sweep job has run.
	StartLiveWindowMinutes = 30
	// LiveSweepAfterHours is how long after going live a live show ends by
	// itself (Sheet 1d, G2): a live show's sweepAt is the time it went live
	// plus this.
	LiveSweepAfterHours = 6
)

const FollowUpsCollection = "followUps"
