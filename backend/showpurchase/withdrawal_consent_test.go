package showpurchase

import "testing"

func TestWithdrawalConsentValid(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    WithdrawalConsent
		want bool
	}{
		{"current line ticked", WithdrawalConsent{Accepted: true, Version: WithdrawalConsentVersion}, true},
		{"not ticked", WithdrawalConsent{Version: WithdrawalConsentVersion}, false},
		{"older line", WithdrawalConsent{Accepted: true, Version: "askstage-withdrawal-2020-01-01"}, false},
		{"missing", WithdrawalConsent{}, false},
	} {
		if got := tc.c.Valid(); got != tc.want {
			t.Errorf("%s: Valid() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
