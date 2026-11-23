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
		{"older line", WithdrawalConsent{Accepted: true, Version: "amastage-withdrawal-2020-01-01"}, false},
		{"missing", WithdrawalConsent{}, false},
	} {
		if got := tc.c.Valid(); got != tc.want {
			t.Errorf("%s: Valid() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// consented is the ticked current withdrawal-right line every new checkout carries.
var consented = WithdrawalConsent{Accepted: true, Version: WithdrawalConsentVersion}

func TestCheckoutConsentContext(t *testing.T) {
	if got := CheckoutConsent(t.Context()); got != "" {
		t.Fatalf("no consent: %q", got)
	}
	if got := CheckoutConsent(WithCheckoutConsent(t.Context(), WithdrawalConsentVersion)); got != WithdrawalConsentVersion {
		t.Fatalf("consent: %q", got)
	}
}
