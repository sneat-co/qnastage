package const4askstage

// Storage names, from STORAGE_SHEETS.md "Where everything hangs" (backstage
// docs/askstage, revision 13 at a45ce170, placement approved 2026-11-14).
const (
	// ExtCollection is the platform's "ext" collection: spaces/{space}/ext/{ext},
	// the happening's own ext/{ext}, and the global ext/{ext} root.
	ExtCollection = "ext"

	// ExtensionIDString is ExtensionID as an untyped constant, for record keys.
	ExtensionIDString = "askstage"

	// CalendariusExtensionID is the Calendarius extension that owns happenings.
	// It mirrors calendariusmodels.CalendariusExtensionID as an untyped
	// constant so a key segment stays a plain string.
	CalendariusExtensionID = "calendarius"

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
	// ShowStampsCollection holds the public note per show, under ext/askstage
	// (decisions 2a, 2b).
	ShowStampsCollection = "showStamps"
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
