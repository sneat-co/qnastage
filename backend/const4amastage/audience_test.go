package const4amastage

import "testing"

func TestAudienceBand(t *testing.T) {
	for _, tc := range []struct {
		count       int64
		label, tier string
	}{
		{-1, "", ""}, {0, "up to 999", "0"}, {999, "up to 999", "0"},
		{1_000, "1,000–9,999", "1"}, {10_000, "10,000–99,999", "2"}, {100_000, "100,000–999,999", "3"},
		{1_000_000, "1,000,000–9,999,999", "4"}, {10_000_000, "10,000,000+", "5"},
	} {
		label, tier := AudienceBand(tc.count)
		if label != tc.label || tier != tc.tier {
			t.Errorf("AudienceBand(%d) = (%q,%q), want (%q,%q)", tc.count, label, tier, tc.label, tc.tier)
		}
	}
}
