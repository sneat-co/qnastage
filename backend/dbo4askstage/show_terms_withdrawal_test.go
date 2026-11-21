package dbo4askstage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Terms accepted before the withdrawal line marshal exactly as before, so the
// consent digest of a pre-existing charge does not change.
func TestShowTermsWithoutWithdrawalKeepTheirShape(t *testing.T) {
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	raw, err := json.Marshal(ShowTerms{Version: "v", RefundTerms: "r", By: "u", At: at})
	if err != nil || string(raw) != `{"version":"v","refundTerms":"r","by":"u","at":"2026-11-20T12:00:00Z"}` {
		t.Fatalf("legacy terms: %s %v", raw, err)
	}
	raw, _ = json.Marshal(ShowTerms{Version: "v", Withdrawal: "w"})
	if !strings.Contains(string(raw), `"withdrawal":"w"`) {
		t.Fatalf("withdrawal missing: %s", raw)
	}
}
