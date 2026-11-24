package const4qnastage

var audienceBands = [...]struct {
	minimum int64
	label   string
	tier    string
}{
	{0, "up to 999", "0"},
	{1_000, "1,000–9,999", "1"},
	{10_000, "10,000–99,999", "2"},
	{100_000, "100,000–999,999", "3"},
	{1_000_000, "1,000,000–9,999,999", "4"},
	{10_000_000, "10,000,000+", "5"},
}

// AudienceBand returns the launch band and tier for a verified channel count.
func AudienceBand(count int64) (label, tier string) {
	for i := len(audienceBands) - 1; i >= 0; i-- {
		b := audienceBands[i]
		if count >= b.minimum {
			return b.label, b.tier
		}
	}
	return "", ""
}
