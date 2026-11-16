package dbo4askstage

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-co/askstage/backend/const4askstage"
)

// Exercise the largest approved public payload: 100 entries, each retaining
// both 300-character / 1,200-byte texts and a 40-character display name.
// Private question/draft budgets still depend on a producer contract bounding
// clip keys, ETags, upload IDs and attempt IDs; this is not proof of those caps.
func TestVideoPageSizeBudget(t *testing.T) {
	page := PageDbo{ChangedAt: 999999, Entries: make([]Entry, const4askstage.EntriesPerPage)}
	for i := range page.Entries {
		page.Entries[i] = Entry{
			ID: fmt.Sprintf("q%019d", i), N: const4askstage.ApprovedQuestionsPerShow,
			Text: strings.Repeat("😀", const4askstage.QuestionTextMaxChars),
			Name: strings.Repeat("😀", const4askstage.DisplayNameMaxChars), At: &testAt,
			Src: TextSourceViewer, AI: strings.Repeat("😁", const4askstage.QuestionTextMaxChars),
			Clip: testPub, Sec: ClipMaxSeconds,
		}
		wantValid(t, "maximum public entry", page.Entries[i].Validate())
	}

	// Include a document name using Firestore's maximum 6 KiB name, rather
	// than quietly assuming a short space/show ID. The sheet estimates about
	// 273 KB for ordinary paths; its payload fits that, and even a maximal
	// document name leaves ample room below Firestore's 1 MiB document cap.
	fields := conservativeStoredBytes(t, page)
	if fields > 273000 {
		t.Fatalf("public page fields = %d bytes, exceed the sheet's approximate 273 KB budget", fields)
	}
	if total := fields + 6*1024; total >= 1<<20 {
		t.Fatalf("public page including maximal document name = %d bytes", total)
	}
	t.Logf("100 maximal video entries: fields ≤%d bytes, with maximal document name ≤%d", fields, fields+6*1024)
}

// Count the actual serialized fields, including nested map overhead, using
// https://firebase.google.com/docs/firestore/storage-size. JSON and Firestore
// field names match on PageDbo and Entry. Counting JSON timestamp strings as
// strings conservatively exceeds Firestore's 8-byte timestamp cost. This is
// a document-size estimate, not JSON wire size or index-storage size.
func conservativeStoredBytes(t *testing.T, record any) int {
	t.Helper()
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	var size func(any) int
	size = func(v any) int {
		switch v := v.(type) {
		case map[string]any:
			n := 32
			for key, item := range v {
				n += len(key) + 1 + size(item)
			}
			return n
		case []any:
			n := 0
			for _, item := range v {
				n += size(item)
			}
			return n
		case string:
			return len(v) + 1
		case float64:
			return 8
		case bool, nil:
			return 1
		default:
			t.Fatalf("unexpected serialized value %T", v)
			return 0
		}
	}
	return size(value)
}
