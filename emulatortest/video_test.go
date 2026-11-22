//go:build emulator

package emulatortest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askmic/backend/dal4askmic"
	"github.com/sneat-co/askmic/backend/dbo4askmic"
)

// TestVideoFieldsRoundTrip stores the video-question fields of
// VIDEO_QUESTIONS_SHEET.md Sheet V2 through dalgo2firestore and reads them
// back unchanged, and checks that a typed question stores none of them.
func TestVideoFieldsRoundTrip(t *testing.T) {
	db := emulatorDB(t)
	ctx := context.Background()
	show := showOf("video-round-trip")
	at := time.Date(2026, 11, 20, 18, 6, 40, 0, time.UTC)
	sha := "9f2c000000000000000000000000000000000000000000000000000000000000"
	video := &dbo4askmic.QuestionDbo{
		Text: "How do you keep your voice steady through a three-hour stream?", TextSource: dbo4askmic.TextSourceViewer,
		AIText: "How do you keep your voice steady on long streams?",
		Video: &dbo4askmic.QuestionVideo{ClipKey: "k_1", Seconds: 21, Bytes: 2834112, ClipTag: `"b1"`, StillTag: `"s1"`,
			ClipSha: sha, StillSha: sha, Pub: "Hd8Qm2vX7pLk4Rt9Zs1Nc6Wy3Bf5Ju0E"},
		Author: dbo4askmic.Author{UserID: "u_V12x", DisplayName: "Viewer 12"}, Status: dbo4askmic.QuestionApproved, SubmittedAt: at,
	}
	person := &dbo4askmic.PersonDbo{
		DisplayName: "Viewer 12", FirstSeenAt: at, Recordings: 2, AITexts: 1, NoVideo: true,
		Draft:   &dbo4askmic.ClipDraft{UploadID: "up_1", State: dbo4askmic.DraftChecking, Attempt: "at_1", ClaimedAt: &at, ExpiresAt: at.Add(time.Hour)},
		Pending: map[string]dbo4askmic.PendingText{"q_v": {Text: "video", At: at, V: true}},
		Mine:    map[string]string{"q_v": dbo4askmic.QuestionApproved}, Votes: map[string]bool{},
	}
	typed := &dbo4askmic.QuestionDbo{Text: "Typed?", Status: dbo4askmic.QuestionPending, SubmittedAt: at}
	for _, r := range []any{video, person, typed} {
		if err := r.(interface{ Validate() error }).Validate(); err != nil {
			t.Fatalf("fixture invalid: %v", err)
		}
	}
	vKey := dal4askmic.NewQuestionKey(show, "q_video")
	tKey := dal4askmic.NewQuestionKey(show, "q_typed")
	pKey := dal4askmic.NewPersonKey(show, "u_V12x")
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, rec := range []record.Record{record.NewRecordWithData(vKey, video), record.NewRecordWithData(tKey, typed), record.NewRecordWithData(pKey, person)} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	same := func(name string, want, got any) {
		t.Helper()
		w, _ := json.Marshal(want)
		g, _ := json.Marshal(got)
		if string(w) != string(g) {
			t.Errorf("%s did not round-trip:\nwant %s\n got %s", name, w, g)
		}
	}
	same("video question", video, read[dbo4askmic.QuestionDbo](t, db, vKey))
	same("person", person, read[dbo4askmic.PersonDbo](t, db, pKey))
	raw := *read[map[string]any](t, db, tKey)
	for _, field := range []string{"video", "textSource", "aiText"} {
		if _, stored := raw[field]; stored {
			t.Errorf("a typed question stores %q", field)
		}
	}
}
