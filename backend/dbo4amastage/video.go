package dbo4amastage

// Video questions: the record layout of backstage
// docs/amastage/VIDEO_QUESTIONS_SHEET.md, Sheet V2 (decision 2, approved
// 2026-11-15) and its limits (decision 4, approved 2026-11-15). The steps
// that write them (Appendix VT: V1, V1b, V3, V5, V7, V9, V9b, V10, V11, V13)
// and the three show counters were approved 2026-11-16 (facade4amastage,
// video*.go). A typed question, person or show stores none of them.

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sneat-co/amastage/backend/const4amastage"
)

// ErrInvalidRecord is what every Validate returns, wrapped with the reason.
var ErrInvalidRecord = errors.New("amastage: invalid record")

// The video-question limits, decision 4 as one set.
const (
	// ClipMaxSeconds is a clip's longest length ("30 seconds max for start").
	ClipMaxSeconds = 30
	// ClipMaxBytes is a clip's largest file, 8 MB.
	ClipMaxBytes = 8 << 20
	// VideoQuestionsPerPerson: one video question per person at a time,
	// recorded (a draft) or waiting.
	VideoQuestionsPerPerson = 1
	// RecordingsPerPerson is how many recordings one person may make per show;
	// a discard does not give one back.
	RecordingsPerPerson = 5
	// AITextsPerPerson is how many recordings per person get AI text.
	AITextsPerPerson = 2
	// ClipsWaitingPerShow is how many video questions may wait for a moderator
	// at once.
	ClipsWaitingPerShow = 30
	// ClipsHeldPerShow is how many video questions may be waiting or approved.
	ClipsHeldPerShow = 300
	// AIRunsPerShow is how many recordings per show get AI text.
	AIRunsPerShow = 400
	// ClipRetentionDays: approved clips are deleted this long after the show.
	ClipRetentionDays = 30
	// ClipPubChars is the length of a clip's public name (Sheet V2, `pub`).
	ClipPubChars = 32
	// ClipShaHexChars is a SHA-256 in lower-case hex.
	ClipShaHexChars = 64
	// ClipReadMaxSeconds is the longest track V3 accepts (Sheet V5: refused
	// over 31 s); the stored length is whole seconds capped at ClipMaxSeconds.
	ClipReadMaxSeconds = ClipMaxSeconds + 1
	// StillMaxBytes and StillMaxPixels bound the still picture (Sheet V5).
	StillMaxBytes  = 200 << 10
	StillMaxPixels = 1280
)

// The video steps' times (Appendix VT).
const (
	// DraftLifetime: an unsent recording is deleted after an hour (V1).
	DraftLifetime = time.Hour
	// UploadLinkLifetime: a write link is usable for 5 minutes (V1).
	UploadLinkLifetime = 5 * time.Minute
	// CheckClaimLifetime: a check attempt older than this can be taken over (V3).
	CheckClaimLifetime = 60 * time.Second
	// AITextTimeout: no AI text after 15 s means the viewer types (Sheet V4).
	AITextTimeout = 15 * time.Second
)

// Who wrote a video question's text (question.textSource, entry.src).
const (
	TextSourceViewer = "viewer"
	TextSourceAI     = "ai"
)

// States of a person's draft recording (person.draft.state).
const (
	DraftUploading = "uploading"
	DraftChecking  = "checking"
	DraftChecked   = "checked"
)

// QuestionVideo is question.video: the checked clip and still picture.
// Pub is empty until a moderator's approval commits (V7); it is the only
// name the gate plays a clip by, so a clip is public only while Pub is set.
type QuestionVideo struct {
	ClipKey  string `json:"clipKey" firestore:"clipKey"`
	Seconds  int    `json:"seconds" firestore:"seconds"`
	Bytes    int64  `json:"bytes" firestore:"bytes"`
	ClipTag  string `json:"clipTag" firestore:"clipTag"`
	StillTag string `json:"stillTag" firestore:"stillTag"`
	ClipSha  string `json:"clipSha" firestore:"clipSha"`
	StillSha string `json:"stillSha" firestore:"stillSha"`
	Pub      string `json:"pub,omitempty" firestore:"pub,omitempty"`
	Purge    bool   `json:"purge" firestore:"purge"`
}

// ClipDraft is person.draft: the one unsent recording.
type ClipDraft struct {
	UploadID string `json:"uploadID" firestore:"uploadID"`
	// RequestID is V1's request ID r: a retry of V1 finds its draft by it
	// (Appendix VT, V1).
	RequestID string     `json:"requestID,omitempty" firestore:"requestID,omitempty"`
	State     string     `json:"state" firestore:"state"`
	Attempt   string     `json:"attempt,omitempty" firestore:"attempt,omitempty"`
	ClaimedAt *time.Time `json:"claimedAt,omitempty" firestore:"claimedAt,omitempty"`
	Seconds   int        `json:"seconds,omitempty" firestore:"seconds,omitempty"`
	Bytes     int64      `json:"bytes,omitempty" firestore:"bytes,omitempty"`
	ClipTag   string     `json:"clipTag,omitempty" firestore:"clipTag,omitempty"`
	StillTag  string     `json:"stillTag,omitempty" firestore:"stillTag,omitempty"`
	ClipSha   string     `json:"clipSha,omitempty" firestore:"clipSha,omitempty"`
	StillSha  string     `json:"stillSha,omitempty" firestore:"stillSha,omitempty"`
	AIText    string     `json:"aiText,omitempty" firestore:"aiText,omitempty"`
	ExpiresAt time.Time  `json:"expiresAt" firestore:"expiresAt"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidRecord}, args...)...)
}

// validText checks a question text: 1 to 300 characters, at most 1,200 bytes.
func validText(what, text string) error {
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > const4amastage.QuestionTextMaxChars || len(text) > const4amastage.QuestionTextMaxBytes {
		return invalid("%s is 1 to %d characters", what, const4amastage.QuestionTextMaxChars)
	}
	return nil
}

func validSha(sha string) bool {
	if len(sha) != ClipShaHexChars {
		return false
	}
	for _, c := range sha {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// validClip checks a checked clip's length, size, tags and hashes.
func validClip(seconds int, bytes int64, clipTag, stillTag, clipSha, stillSha string) error {
	if seconds < 1 || seconds > ClipMaxSeconds {
		return invalid("a clip is 1 to %d seconds", ClipMaxSeconds)
	}
	if bytes < 1 || bytes > ClipMaxBytes {
		return invalid("a clip is at most %d bytes", ClipMaxBytes)
	}
	if clipTag == "" || stillTag == "" {
		return invalid("a checked clip has both store tags")
	}
	if !validSha(clipSha) || !validSha(stillSha) {
		return invalid("a checked clip has both SHA-256 hashes")
	}
	return nil
}

// publicStatus reports whether a question in status may hold a public clip
// name: approved, presenting or finished (gate rule G1).
func publicStatus(status string) bool {
	return status == QuestionApproved || status == QuestionPresenting || status == QuestionFinished
}

// HasPublicClip requires an approved, presenting or finished question, and
// the current public file name. A deletion mark revokes access immediately.
func (q *QuestionDbo) HasPublicClip(name string) bool {
	return name != "" && q.Video != nil && !q.Video.Purge && q.Video.Pub == name && publicStatus(q.Status)
}

// Validate checks the question's own limits: every question carries a text;
// a typed one has no video fields; a video one names its text's source,
// keeps the AI's text only when it differs, holds a clip of at most 30 s and
// 8 MB, and has a public name only once approved and while not purging.
func (q *QuestionDbo) Validate() error {
	if err := validText("a question", q.Text); err != nil {
		return err
	}
	if q.Video == nil {
		if q.TextSource != "" || q.AIText != "" {
			return invalid("a typed question has no text source or AI text")
		}
		return nil
	}
	if err := validSource(q.TextSource, q.AIText); err != nil {
		return err
	}
	if q.AIText != "" {
		if err := validText("the AI's text", q.AIText); err != nil {
			return err
		}
		if q.AIText == q.Text {
			return invalid("an unchanged AI text is stored once, as text with source ai")
		}
	}
	v := q.Video
	if v.ClipKey == "" {
		return invalid("a video question has a clip key")
	}
	if err := validClip(v.Seconds, v.Bytes, v.ClipTag, v.StillTag, v.ClipSha, v.StillSha); err != nil {
		return err
	}
	if v.Pub != "" {
		if !publicStatus(q.Status) {
			return invalid("a %s question has no public clip", q.Status)
		}
		if len(v.Pub) != ClipPubChars {
			return invalid("a public clip name is %d characters", ClipPubChars)
		}
		if v.Purge {
			return invalid("a clip marked for deletion has no public name")
		}
	}
	return nil
}

// validSource checks a text source and, for source ai, that the AI's text
// is not kept a second time.
func validSource(source, aiText string) error {
	switch source {
	case TextSourceViewer:
		return nil
	case TextSourceAI:
		if aiText != "" {
			return invalid("with source ai, the AI's text is the text")
		}
		return nil
	}
	return invalid("a video question's text source is viewer or ai")
}

// Validate checks the person record's video limits: at most 5 recordings and
// 2 AI texts (never more AI texts than recordings), one video question at a
// time (a draft or a waiting one), and a well-formed draft.
func (p *PersonDbo) Validate() error {
	if p.Recordings < 0 || p.Recordings > RecordingsPerPerson {
		return invalid("a person makes at most %d recordings", RecordingsPerPerson)
	}
	if p.AITexts < 0 || p.AITexts > AITextsPerPerson || p.AITexts > p.Recordings {
		return invalid("a person gets AI text for at most %d recordings", AITextsPerPerson)
	}
	videos := 0
	if p.Draft != nil {
		videos++
		if err := p.Draft.Validate(); err != nil {
			return err
		}
	}
	for id, pending := range p.Pending {
		if pending.V && p.Mine[id] == QuestionPending {
			videos++
		}
	}
	if videos > VideoQuestionsPerPerson {
		return invalid("a person has at most %d video question at a time", VideoQuestionsPerPerson)
	}
	waiting := 0
	for id := range p.Pending {
		if p.Mine[id] == QuestionPending {
			waiting++
		}
	}
	if waiting > const4amastage.WaitingQuestionsPerPerson {
		return invalid("a person has at most %d questions waiting", const4amastage.WaitingQuestionsPerPerson)
	}
	return nil
}

// Validate checks a draft: its upload, state and expiry; a claim while
// checking; a checked clip's limits; the AI's text only once checked.
func (d *ClipDraft) Validate() error {
	if d.UploadID == "" || d.ExpiresAt.IsZero() {
		return invalid("a draft has an upload ID and an expiry")
	}
	switch d.State {
	case DraftUploading:
	case DraftChecking, DraftChecked:
		if d.Attempt == "" || d.ClaimedAt == nil {
			return invalid("a claimed draft has an attempt and its claim time")
		}
	default:
		return invalid("a draft is uploading, checking or checked")
	}
	if d.State == DraftChecked {
		if err := validClip(d.Seconds, d.Bytes, d.ClipTag, d.StillTag, d.ClipSha, d.StillSha); err != nil {
			return err
		}
	}
	if d.AIText != "" {
		if d.State != DraftChecked {
			return invalid("AI text comes after the check")
		}
		return validText("the AI's text", d.AIText)
	}
	return nil
}

// Validate checks the show record's video counters (decision 4): at most 30
// waiting and 300 waiting or approved video questions, waiting within held,
// and AI text for at most 400 recordings. The show's other limits are checked
// by the planning steps that write them.
func (s *ShowDbo) Validate() error {
	if s.ClipsHeld < 0 || s.ClipsHeld > ClipsHeldPerShow {
		return invalid("a show holds at most %d video questions", ClipsHeldPerShow)
	}
	if s.ClipsWaiting < 0 || s.ClipsWaiting > ClipsWaitingPerShow || s.ClipsWaiting > s.ClipsHeld {
		return invalid("at most %d video questions wait at once", ClipsWaitingPerShow)
	}
	if s.AIRuns < 0 || s.AIRuns > AIRunsPerShow {
		return invalid("a show gets AI text for at most %d recordings", AIRunsPerShow)
	}
	return nil
}

// Validate checks a list entry's own shape: a hidden entry keeps only its ID
// and number; a clip's public name comes with its seconds and text source;
// the AI's text only with source viewer.
func (e *Entry) Validate() error {
	if e.Hidden {
		if e.Text != "" || e.Name != "" || e.At != nil || e.Src != "" || e.AI != "" || e.Clip != "" || e.Sec != 0 {
			return invalid("a hidden entry keeps only its ID and number")
		}
		return nil
	}
	if e.Clip != "" {
		if len(e.Clip) != ClipPubChars || e.Sec < 1 || e.Sec > ClipMaxSeconds {
			return invalid("a clip entry has a %d-character name and 1 to %d seconds", ClipPubChars, ClipMaxSeconds)
		}
	} else if e.Sec != 0 {
		return invalid("seconds come with a clip")
	}
	if e.Clip != "" || e.Src != "" || e.AI != "" {
		return validSource(e.Src, e.AI)
	}
	return nil
}
