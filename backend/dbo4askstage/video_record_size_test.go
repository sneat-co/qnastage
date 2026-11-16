package dbo4askstage

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/const4askstage"
)

func TestQuestionRejectsOversizedOpaqueMetadata(t *testing.T) {
	for _, field := range []string{"key", "clip tag", "still tag"} {
		t.Run(field, func(t *testing.T) {
			q := videoQuestion(QuestionPending)
			large := strings.Repeat("x", 1<<20)
			switch field {
			case "key":
				q.Video.ClipKey = large
			case "clip tag":
				q.Video.ClipTag = large
			case "still tag":
				q.Video.StillTag = large
			}
			wantInvalid(t, "metadata alone exceeds the document limit", q.Validate())
		})
	}
}

func TestStoredSizeAccounting(t *testing.T) {
	// Firestore's worked example: document name 44 + fields 71 + overhead 32
	// = 147 bytes. The helper handles fields/overhead, leaving the path to the
	// caller's separate reserve. These expected counts are independent of it.
	task := struct {
		Type        string `firestore:"type"`
		Done        bool   `firestore:"done"`
		Priority    int    `firestore:"priority"`
		Description string `firestore:"description"`
	}{"Personal", false, 1, "Learn Cloud Firestore"}
	for _, tc := range []struct {
		name  string
		value any
		bytes int
	}{
		{"documented example", task, 103},
		{"empty map-shaped struct", struct{}{}, 32},
		{"Unicode UTF8", "😀", 5},
		{"empty string", "", 1},
		{"nil pointer", (*time.Time)(nil), 1},
		{"timestamp", testAt, 8},
		{"timestamp pointer", &testAt, 8},
		{"integer", int64(1), 8},
		{"boolean", false, 1},
		{"nested maps", map[string]map[string]bool{"x": {"y": true}}, 69},
		// Omitted fields and nil maps cost less in Firestore; counting their
		// possible field/value bytes is a deliberate conservative reservation.
		{"nil map", map[string]string(nil), 32},
		{"omitempty", struct {
			Value string `firestore:"v,omitempty"`
		}{}, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, extra := range []int{-1, 0, 1} {
				remaining := tc.bytes + extra
				got := spendStoredBytes(reflect.ValueOf(tc.value), &remaining)
				if got != (extra >= 0) || (got && remaining != extra) {
					t.Fatalf("size %d, extra %d: fits %v remaining %d", tc.bytes, extra, got, remaining)
				}
			}
		})
	}
	type embedded struct {
		Value string `firestore:"v"`
	}
	for _, value := range []any{
		nil, []string{"x"}, [1]string{"x"}, float64(1), map[int]string{1: "x"},
		struct{ Value string }{}, struct {
			Value string `firestore:"-"`
		}{},
		struct {
			value string `firestore:"v"`
		}{}, struct{ embedded }{},
	} {
		wantInvalid(t, fmt.Sprintf("unsupported %T", value), validRecordSize(value))
	}
}

func TestLargestApprovedPrivateRecordCases(t *testing.T) {
	text := strings.Repeat("😀", const4askstage.QuestionTextMaxChars)
	name := strings.Repeat("😀", const4askstage.DisplayNameMaxChars)
	q := videoQuestion(QuestionFinished)
	q.Text, q.AIText, q.Author.DisplayName = text, strings.Repeat("😁", 300), name
	q.Number = new(const4askstage.ApprovedQuestionsPerShow)
	q.Decided = &Decided{By: "moderator", At: testAt, Action: ActionApprove}
	q.PresentedAt, q.FinishedAt = &testAt, &testAt
	q.CallIn = &QuestionCallIn{State: "requested", RequestID: "request", Outcome: Str("airedAfterEnd")}
	q.Video.Seconds, q.Video.Bytes, q.Video.Pub = ClipMaxSeconds, ClipMaxBytes, testPub
	// Preserve opaque strings, including >64 bytes and Unicode. No guessed
	// producer encoding or individual token-length restriction is introduced.
	q.Video.ClipKey = strings.Repeat("opaque:😀", 128)
	q.Video.ClipTag, q.Video.StillTag = strings.Repeat("store-tag/", 128), strings.Repeat("still-tag/", 128)
	wantValid(t, "maximal text/clip with opaque metadata", q.Validate())
	p := &PersonDbo{
		DisplayName: name, FirstSeenAt: testAt, Recordings: RecordingsPerPerson, AITexts: AITextsPerPerson, NoVideo: true,
		Draft: checkedDraft(), Pending: map[string]PendingText{}, Mine: map[string]string{}, Votes: map[string]bool{},
		CallIn: &PersonCallIn{QuestionID: "q_1", State: "prompted", Prompts: 1, PromptID: "prompt", ExpiresAt: testAt},
	}
	p.Draft.Seconds, p.Draft.Bytes, p.Draft.AIText = ClipMaxSeconds, ClipMaxBytes, text
	p.Draft.UploadID, p.Draft.Attempt = strings.Repeat("upload:😀", 128), strings.Repeat("attempt:😀", 128)
	p.Draft.ClipTag, p.Draft.StillTag = q.Video.ClipTag, q.Video.StillTag
	for i := range const4askstage.ApprovedQuestionsPerShow {
		p.Votes[fmt.Sprintf("q%019d", i)] = true
	}
	for i := range const4askstage.OwnQuestionsListed {
		p.Mine[fmt.Sprintf("q%019d", i)] = QuestionFinished
	}
	for i := range const4askstage.WaitingQuestionsPerPerson {
		id := fmt.Sprintf("q%019d", i)
		p.Pending[id] = PendingText{Text: text, At: testAt}
		p.Mine[id] = QuestionPending
	}
	wantValid(t, "5000 votes, 50 own entries, 3 waiting texts and maximal draft", p.Validate())
}

func TestDocumentSizeBoundary(t *testing.T) {
	for _, kind := range []string{"question", "person"} {
		t.Run(kind, func(t *testing.T) {
			q, p := videoQuestion(QuestionPending), &PersonDbo{Recordings: 1, Draft: checkedDraft()}
			var value interface{ Validate() error } = q
			fill := &q.Video.ClipKey
			if kind == "person" {
				value, fill = p, &p.Draft.UploadID
			}
			remaining := recordMaxBytes - recordNameReserveBytes
			if !spendStoredBytes(reflect.ValueOf(value), &remaining) {
				t.Fatal("baseline does not fit")
			}
			*fill += strings.Repeat("x", remaining)
			wantValid(t, "exact conservative size bound", value.Validate())
			*fill += "x"
			wantInvalid(t, "one byte over conservative size bound", value.Validate())
		})
	}
	// The guard must sum fields, not just reject individually huge strings.
	q := videoQuestion(QuestionPending)
	q.Video.ClipKey, q.Video.ClipTag, q.Video.StillTag = strings.Repeat("x", 400000), strings.Repeat("y", 400000), strings.Repeat("z", 400000)
	wantInvalid(t, "aggregate private metadata", q.Validate())
	p := &PersonDbo{Votes: map[string]bool{strings.Repeat("x", 600000): true, strings.Repeat("y", 600000): true}}
	wantInvalid(t, "aggregate map keys", p.Validate())
}

func TestPersonRejectsOversizedOpaqueMetadata(t *testing.T) {
	for _, state := range []string{DraftUploading, DraftChecking, DraftChecked} {
		for _, field := range []string{"upload", "attempt", "clip tag", "still tag"} {
			t.Run(state+"/"+field, func(t *testing.T) {
				d := checkedDraft()
				d.State, d.AIText = state, ""
				large := strings.Repeat("x", 1<<20)
				switch field {
				case "upload":
					d.UploadID = large
				case "attempt":
					d.Attempt = large
				case "clip tag":
					d.ClipTag = large
				case "still tag":
					d.StillTag = large
				}
				p := &PersonDbo{Recordings: 1, Draft: d}
				wantInvalid(t, "metadata alone exceeds the document limit", p.Validate())
			})
		}
	}
}
