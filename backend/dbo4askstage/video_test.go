package dbo4askstage

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	testSha = "9f2c000000000000000000000000000000000000000000000000000000000000"
	testPub = "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E"
)

var testAt = time.Date(2026, 11, 20, 18, 6, 40, 0, time.UTC)

// checkedVideo is the sheet's example clip (Sheet V2), still waiting.
func checkedVideo() *QuestionVideo {
	return &QuestionVideo{
		ClipKey: "k_Xq4mB7tR2kLp9WzA1nE8sVd3hJ6yC0f", Seconds: 21, Bytes: 2834112,
		ClipTag: `"b1946ac9"`, StillTag: `"591785b7"`, ClipSha: testSha, StillSha: testSha,
	}
}

func videoQuestion(status string) *QuestionDbo {
	return &QuestionDbo{
		Text:       "How do you keep your voice steady through a three-hour stream?",
		TextSource: TextSourceViewer,
		AIText:     "How do you keep your voice steady on long streams?",
		Video:      checkedVideo(),
		Author:     Author{UserID: "u_V12x", DisplayName: "Viewer 12"},
		Status:     status,
	}
}

func wantValid(t *testing.T, name string, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: want valid, got %v", name, err)
	}
}

func wantInvalid(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, ErrInvalidRecord) {
		t.Errorf("%s: want ErrInvalidRecord, got %v", name, err)
	}
}

func TestVideoLimits(t *testing.T) {
	// Decision 4, approved 2026-11-15, as one set.
	if ClipMaxSeconds != 30 || ClipMaxBytes != 8<<20 || RecordingsPerPerson != 5 || AITextsPerPerson != 2 ||
		VideoQuestionsPerPerson != 1 || ClipRetentionDays != 30 || ClipPubChars != 32 ||
		ClipsWaitingPerShow != 30 || ClipsHeldPerShow != 300 || AITextsPerShow != 400 {
		t.Fatal("a video limit differs from decision 4")
	}
}

func TestQuestionValidate_Typed(t *testing.T) {
	q := &QuestionDbo{Text: "Typed?", Status: QuestionPending}
	wantValid(t, "typed question", q.Validate())
	wantValid(t, "300 characters, 1,200 bytes", (&QuestionDbo{Text: strings.Repeat("😀", 300)}).Validate())

	for name, q := range map[string]*QuestionDbo{
		"no text":           {Text: "  ", Status: QuestionPending},
		"text too long":     {Text: strings.Repeat("a", 301)},
		"source, no video":  {Text: "x", TextSource: TextSourceViewer},
		"ai text, no video": {Text: "x", AIText: "y"},
	} {
		wantInvalid(t, name, q.Validate())
	}
}

func TestQuestionValidate_Video(t *testing.T) {
	wantValid(t, "edited AI text", videoQuestion(QuestionPending).Validate())

	ai := videoQuestion(QuestionPending)
	ai.TextSource, ai.AIText = TextSourceAI, ""
	wantValid(t, "AI text unchanged", ai.Validate())

	typed := videoQuestion(QuestionPending)
	typed.AIText = ""
	wantValid(t, "viewer typed, no AI text", typed.Validate())

	for _, status := range []string{QuestionApproved, QuestionPresenting, QuestionFinished} {
		q := videoQuestion(status)
		q.Video.Pub = testPub
		wantValid(t, "public "+status, q.Validate())
	}
	finished := videoQuestion(QuestionFinished)
	finished.Video.Purge = true // 30 days after the show (V13)
	wantValid(t, "deleted after 30 days", finished.Validate())

	cases := map[string]func(q *QuestionDbo){
		"no text":            func(q *QuestionDbo) { q.Text = "" },
		"no source":          func(q *QuestionDbo) { q.TextSource = "" },
		"unknown source":     func(q *QuestionDbo) { q.TextSource = "robot" },
		"AI text kept twice": func(q *QuestionDbo) { q.TextSource = TextSourceAI },
		"same text twice":    func(q *QuestionDbo) { q.AIText = q.Text },
		"AI text too long":   func(q *QuestionDbo) { q.AIText = strings.Repeat("a", 301) },
		"no clip key":        func(q *QuestionDbo) { q.Video.ClipKey = "" },
		"no seconds":         func(q *QuestionDbo) { q.Video.Seconds = 0 },
		"31 seconds":         func(q *QuestionDbo) { q.Video.Seconds = ClipMaxSeconds + 1 },
		"no bytes":           func(q *QuestionDbo) { q.Video.Bytes = 0 },
		"over 8 MB":          func(q *QuestionDbo) { q.Video.Bytes = ClipMaxBytes + 1 },
		"no clip tag":        func(q *QuestionDbo) { q.Video.ClipTag = "" },
		"no still tag":       func(q *QuestionDbo) { q.Video.StillTag = "" },
		"bad clip sha":       func(q *QuestionDbo) { q.Video.ClipSha = "9f2c" },
		"bad still sha":      func(q *QuestionDbo) { q.Video.StillSha = strings.ToUpper(testSha) },
		"pub while waiting":  func(q *QuestionDbo) { q.Video.Pub = testPub },
		"pub when hidden":    func(q *QuestionDbo) { q.Status = QuestionHidden; q.Video.Pub = testPub },
		"pub when rejected":  func(q *QuestionDbo) { q.Status = QuestionRejected; q.Video.Pub = testPub },
		"short pub":          func(q *QuestionDbo) { q.Status = QuestionApproved; q.Video.Pub = "abc" },
		"pub while purging":  func(q *QuestionDbo) { q.Status = QuestionApproved; q.Video.Pub = testPub; q.Video.Purge = true },
	}
	for name, change := range cases {
		q := videoQuestion(QuestionPending)
		change(q)
		wantInvalid(t, name, q.Validate())
	}
}

func TestQuestionJSON_TypedHasNoVideoFields(t *testing.T) {
	b, err := json.Marshal(&QuestionDbo{Text: "Typed?"})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"video", "textSource", "aiText"} {
		if strings.Contains(string(b), `"`+field+`"`) {
			t.Errorf("a typed question stores %q: %s", field, b)
		}
	}
}

func checkedDraft() *ClipDraft {
	return &ClipDraft{
		UploadID: "up_7Ga", State: DraftChecked, Attempt: "at_2Qx", ClaimedAt: &testAt,
		Seconds: 21, Bytes: 2834112, ClipTag: `"b1946ac9"`, StillTag: `"591785b7"`,
		ClipSha: testSha, StillSha: testSha, AIText: "How do you keep your voice steady on long streams?",
		ExpiresAt: testAt.Add(time.Hour),
	}
}

func TestPersonValidate(t *testing.T) {
	wantValid(t, "no video", (&PersonDbo{}).Validate())
	wantValid(t, "checked draft", (&PersonDbo{Draft: checkedDraft(), Recordings: 2, AITexts: 1}).Validate())
	wantValid(t, "uploading", (&PersonDbo{Draft: &ClipDraft{UploadID: "up_1", State: DraftUploading, ExpiresAt: testAt}, Recordings: 1}).Validate())
	wantValid(t, "checking", (&PersonDbo{Draft: &ClipDraft{UploadID: "up_1", State: DraftChecking, Attempt: "at_1", ClaimedAt: &testAt, ExpiresAt: testAt}, Recordings: 1}).Validate())
	wantValid(t, "limits reached", (&PersonDbo{Recordings: RecordingsPerPerson, AITexts: AITextsPerPerson, NoVideo: true}).Validate())
	waitingVideo := &PersonDbo{
		Recordings: 1,
		Pending: map[string]PendingText{
			"q_v": {Text: "video", At: testAt, V: true},
			"q_t": {Text: "typed", At: testAt},
			"q_d": {Text: "decided video", At: testAt, V: true},
		},
		Mine: map[string]string{"q_v": QuestionPending, "q_t": QuestionPending, "q_d": QuestionApproved},
	}
	wantValid(t, "one video waiting", waitingVideo.Validate())

	cases := map[string]func(p *PersonDbo){
		"negative recordings": func(p *PersonDbo) { p.Recordings = -1 },
		"6 recordings":        func(p *PersonDbo) { p.Recordings = RecordingsPerPerson + 1 },
		"negative AI texts":   func(p *PersonDbo) { p.AITexts = -1 },
		"3 AI texts":          func(p *PersonDbo) { p.Recordings = 5; p.AITexts = AITextsPerPerson + 1 },
		"AI texts > recorded": func(p *PersonDbo) { p.Recordings = 0; p.AITexts = 1 },
		"draft and waiting": func(p *PersonDbo) {
			p.Recordings = 2
			p.Pending = map[string]PendingText{"q_v": {V: true}}
			p.Mine = map[string]string{"q_v": QuestionPending}
		},
		"two videos waiting": func(p *PersonDbo) {
			p.Draft = nil
			p.Recordings = 2
			p.Pending = map[string]PendingText{"a": {V: true}, "b": {V: true}}
			p.Mine = map[string]string{"a": QuestionPending, "b": QuestionPending}
		},
		"no upload ID":         func(p *PersonDbo) { p.Draft.UploadID = "" },
		"unknown draft state":  func(p *PersonDbo) { p.Draft.State = "sent" },
		"no expiry":            func(p *PersonDbo) { p.Draft.ExpiresAt = time.Time{} },
		"checking, no attempt": func(p *PersonDbo) { p.Draft.State = DraftChecking; p.Draft.Attempt = "" },
		"checking, no claim":   func(p *PersonDbo) { p.Draft.State = DraftChecking; p.Draft.ClaimedAt = nil },
		"checked, 31 s":        func(p *PersonDbo) { p.Draft.Seconds = ClipMaxSeconds + 1 },
		"checked, over 8 MB":   func(p *PersonDbo) { p.Draft.Bytes = ClipMaxBytes + 1 },
		"checked, no tag":      func(p *PersonDbo) { p.Draft.ClipTag = "" },
		"checked, no attempt":  func(p *PersonDbo) { p.Draft.Attempt = "" },
		"AI text too long":     func(p *PersonDbo) { p.Draft.AIText = strings.Repeat("a", 301) },
		"AI text before check": func(p *PersonDbo) { p.Draft.State = DraftUploading },
	}
	for name, change := range cases {
		p := &PersonDbo{Draft: checkedDraft(), Recordings: 2, AITexts: 1}
		change(p)
		wantInvalid(t, name, p.Validate())
	}
}

func TestEntryValidate(t *testing.T) {
	wantValid(t, "typed", (&Entry{ID: "q_1", N: 1, Text: "Typed?", Name: "Viewer 1"}).Validate())
	wantValid(t, "hidden", (&Entry{ID: "q_1", N: 1, Hidden: true}).Validate())
	wantValid(t, "video", (&Entry{ID: "q_1", N: 1, Text: "t", Src: TextSourceViewer, AI: "a", Clip: testPub, Sec: 21}).Validate())
	wantValid(t, "video, AI text", (&Entry{ID: "q_1", N: 1, Text: "t", Src: TextSourceAI, Clip: testPub, Sec: 21}).Validate())
	wantValid(t, "video deleted after 30 days", (&Entry{ID: "q_1", N: 1, Text: "t", Src: TextSourceViewer, AI: "a"}).Validate())
	for name, e := range map[string]*Entry{
		"hidden keeps text":    {ID: "q_1", Hidden: true, Text: "t"},
		"hidden keeps name":    {ID: "q_1", Hidden: true, Name: "n"},
		"hidden keeps at":      {ID: "q_1", Hidden: true, At: &testAt},
		"hidden keeps clip":    {ID: "q_1", Hidden: true, Clip: testPub},
		"hidden keeps AI text": {ID: "q_1", Hidden: true, AI: "a"},
		"hidden keeps source":  {ID: "q_1", Hidden: true, Src: TextSourceAI},
		"hidden keeps seconds": {ID: "q_1", Hidden: true, Sec: 3},
		"short clip name":      {ID: "q_1", Text: "t", Src: TextSourceViewer, Clip: "abc", Sec: 21},
		"clip, no seconds":     {ID: "q_1", Text: "t", Src: TextSourceViewer, Clip: testPub},
		"clip, 31 seconds":     {ID: "q_1", Text: "t", Src: TextSourceViewer, Clip: testPub, Sec: 31},
		"clip, no source":      {ID: "q_1", Text: "t", Clip: testPub, Sec: 21},
		"seconds, no clip":     {ID: "q_1", Text: "t", Src: TextSourceViewer, Sec: 21},
		"AI text twice":        {ID: "q_1", Text: "t", Src: TextSourceAI, AI: "a", Clip: testPub, Sec: 21},
		"AI text, no source":   {ID: "q_1", Text: "t", AI: "a"},
	} {
		wantInvalid(t, name, e.Validate())
	}
}

// The AI version is public both before and after the clip's retention ends.
// It must fit the same approved text budget in either form of list entry.
func TestEntryAITextBoundaries(t *testing.T) {
	for _, clip := range []string{"", testPub} {
		for _, tc := range []struct {
			name  string
			text  string
			valid bool
		}{
			{"absent", "", true},
			{"one character", "a", true},
			{"300 ASCII characters", strings.Repeat("a", 300), true},
			{"300 characters and 1200 bytes", strings.Repeat("😀", 300), true},
			{"blank", " ", false},
			{"301 ASCII characters", strings.Repeat("a", 301), false},
			{"1201 bytes", strings.Repeat("😀", 300) + "a", false},
			{"one MiB", strings.Repeat("a", 1<<20), false},
		} {
			t.Run(tc.name+"/"+clip, func(t *testing.T) {
				e := &Entry{ID: "q_1", Text: "Edited question", Src: TextSourceViewer, AI: tc.text, Clip: clip}
				if clip != "" {
					e.Sec = ClipMaxSeconds
				}
				if tc.valid {
					wantValid(t, tc.name, e.Validate())
				} else {
					wantInvalid(t, tc.name, e.Validate())
				}
			})
		}
	}
}

func TestClipDurationAndSizeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		seconds int
		bytes   int64
		valid   bool
	}{
		{"minimum", 1, 1, true},
		{"just below maximum", ClipMaxSeconds - 1, ClipMaxBytes - 1, true},
		{"maximum", ClipMaxSeconds, ClipMaxBytes, true},
		{"zero seconds", 0, 1, false},
		{"negative seconds", -1, 1, false},
		{"above seconds", ClipMaxSeconds + 1, 1, false},
		{"zero bytes", 1, 0, false},
		{"negative bytes", 1, -1, false},
		{"above bytes", 1, ClipMaxBytes + 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, d := videoQuestion(QuestionPending), checkedDraft()
			q.Video.Seconds, q.Video.Bytes = tc.seconds, tc.bytes
			d.Seconds, d.Bytes = tc.seconds, tc.bytes
			for name, err := range map[string]error{"question": q.Validate(), "draft": d.Validate()} {
				if tc.valid {
					wantValid(t, name, err)
				} else {
					wantInvalid(t, name, err)
				}
			}
			// A public entry contains seconds, but never the private file size.
			e := &Entry{ID: "q_1", Text: "Question", Src: TextSourceViewer, Clip: testPub, Sec: tc.seconds}
			if tc.seconds >= 1 && tc.seconds <= ClipMaxSeconds {
				wantValid(t, "entry", e.Validate())
			} else {
				wantInvalid(t, "entry", e.Validate())
			}
		})
	}
}
