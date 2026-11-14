// Package dbo4askstage holds AskStage's stored records, field for field as
// STORAGE_SHEETS.md (backstage docs/askstage, revision 12) defines them.
// Fields a later slice writes (charge, level, call-ins, usage, ...) are not
// declared here yet; see docs/slice1-plan.md.
package dbo4askstage

import "time"

// ShowKind is the show record's "kind" (Appendix B).
const ShowKind = "askstageShow"

// Show states stored on the show record. The sheet does not list the values;
// slice 1 writes ShowStateScheduled at creation (docs/slice1-plan.md, item 3).
const (
	ShowStateScheduled = "scheduled"
	ShowStateEnded     = "ended"
	ShowStateCancelled = "cancelled"
)

// ShowVisibilityUnlisted is the only visibility the sheet names.
const ShowVisibilityUnlisted = "unlisted"

// ShowDbo is the show record at
// spaces/{space}/ext/calendarius/happenings/{show}/ext/askstage (Appendix B).
type ShowDbo struct {
	Kind         string       `json:"kind" firestore:"kind"`
	Settings     ShowSettings `json:"settings" firestore:"settings"`
	State        string       `json:"state" firestore:"state"`
	Moves        ShowMoves    `json:"moves" firestore:"moves"`
	CallInsAired int          `json:"callInsAired" firestore:"callInsAired"`
	Code         string       `json:"code" firestore:"code"`
	StampID      string       `json:"stampID" firestore:"stampID"`
	CreatedBy    string       `json:"createdBy" firestore:"createdBy"`
	CreatedAt    time.Time    `json:"createdAt" firestore:"createdAt"`
}

// ShowSettings is the show record's "settings" (Appendix B).
type ShowSettings struct {
	Visibility    string `json:"visibility" firestore:"visibility"`
	CallerSeconds int    `json:"callerSeconds" firestore:"callerSeconds"`
	// Counters is N, the number of vote tallies: 10 or 200 (Appendix A).
	Counters int `json:"counters" firestore:"counters"`
}

// ShowMoves is the show record's "moves" (Appendix B).
type ShowMoves struct {
	Count int `json:"count" firestore:"count"`
}

// Submissions states (Appendix A, Controls). Paused and closed stop
// submissions only.
const (
	SubmissionsOpen   = "open"
	SubmissionsPaused = "paused"
	SubmissionsClosed = "closed"
)

// VotingOpen is controls.voting until End.
const VotingOpen = "open"

// ControlsDbo is board/controls (Appendix A).
type ControlsDbo struct {
	Submissions string     `json:"submissions" firestore:"submissions"`
	Voting      string     `json:"voting" firestore:"voting"`
	Current     string     `json:"current" firestore:"current"`
	Rev         int        `json:"rev" firestore:"rev"`
	EndedAt     *time.Time `json:"endedAt" firestore:"endedAt"`
	StampID     string     `json:"stampID" firestore:"stampID"`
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
	Current       string            `json:"current" firestore:"current"`
	StampID       string            `json:"stampID" firestore:"stampID"`
	NextNumber    int               `json:"nextNumber" firestore:"nextNumber"`
	Page          int               `json:"page" firestore:"page"`
	PageChangedAt map[string]int    `json:"pageChangedAt" firestore:"pageChangedAt"`
	StatusOf      map[string]string `json:"statusOf" firestore:"statusOf"`
	Entries       []Entry           `json:"entries" firestore:"entries"`
}

// SetStatusOf records a status in statusOf; a map read back empty may be nil.
func (o *OpenDbo) SetStatusOf(questionID, status string) {
	if o.StatusOf == nil {
		o.StatusOf = map[string]string{}
	}
	o.StatusOf[questionID] = status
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
}

// PageDbo is board/page-{k} (Appendix A): 100 entries and the list version
// of its last change.
type PageDbo struct {
	Entries   []Entry `json:"entries" firestore:"entries"`
	ChangedAt int     `json:"changedAt" firestore:"changedAt"`
}

// Question statuses (Appendix A). A finished question never reopens (D1).
const (
	QuestionPending    = "pending"
	QuestionApproved   = "approved"
	QuestionRejected   = "rejected"
	QuestionHidden     = "hidden"
	QuestionPresenting = "presenting"
	QuestionFinished   = "finished"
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

// QuestionDbo is questions/{q} (Appendix A).
type QuestionDbo struct {
	Text        string     `json:"text" firestore:"text"`
	Author      Author     `json:"author" firestore:"author"`
	Status      string     `json:"status" firestore:"status"`
	Number      int        `json:"number" firestore:"number"`
	SubmittedAt time.Time  `json:"submittedAt" firestore:"submittedAt"`
	Decided     *Decided   `json:"decided" firestore:"decided"`
	PresentedAt *time.Time `json:"presentedAt" firestore:"presentedAt"`
	FinishedAt  *time.Time `json:"finishedAt" firestore:"finishedAt"`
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

// PersonDbo is people/{userID} (Appendix A).
type PersonDbo struct {
	DisplayName string                 `json:"displayName" firestore:"displayName"`
	FirstSeenAt time.Time              `json:"firstSeenAt" firestore:"firstSeenAt"`
	Pending     map[string]PendingText `json:"pending" firestore:"pending"`
	Mine        map[string]string      `json:"mine" firestore:"mine"`
	Votes       map[string]bool        `json:"votes" firestore:"votes"`
}

// PendingText is one waiting question kept on the person record.
type PendingText struct {
	Text string    `json:"text" firestore:"text"`
	At   time.Time `json:"at" firestore:"at"`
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

// StampDbo is ext/askstage/showStamps/{stampID} (Appendix A, decisions 2a
// and 2b): the only AskStage record anyone may read.
type StampDbo struct {
	V           int       `json:"v" firestore:"v"`
	RemovedAt   int       `json:"removedAt" firestore:"removedAt"`
	At          time.Time `json:"at" firestore:"at"`
	State       string    `json:"state" firestore:"state"`
	Submissions string    `json:"submissions" firestore:"submissions"`
	Current     string    `json:"current" firestore:"current"`
	Mode        string    `json:"mode" firestore:"mode"`
}

// Stamp field names, for the field updates of a bump (Appendix T).
const (
	StampFieldV           = "v"
	StampFieldRemovedAt   = "removedAt"
	StampFieldAt          = "at"
	StampFieldSubmissions = "submissions"
	StampFieldCurrent     = "current"
)
