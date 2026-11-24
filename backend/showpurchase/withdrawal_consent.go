package showpurchase

import "context"

// WithdrawalConsentVersion names the exact checkout line in which the payer
// asks for performance to start inside the 14-day withdrawal period and
// acknowledges losing the withdrawal right once it is performed (EU Consumer
// Rights Directive, Art. 16(m)). The app shows that text next to this version
// (libs/extensions/amastage/runtime/src/lib/planning/withdrawal-consent.ts);
// any change to the text is a new version, and the app spec checks the two
// values match.
const WithdrawalConsentVersion = "amastage-withdrawal-2026-11-21"

// WithdrawalConsent is the payer's explicit answer to that line. Every new
// checkout (pack, plan or single show) is refused without it.
type WithdrawalConsent struct {
	Accepted bool   `json:"accepted"`
	Version  string `json:"version"`
}

// Valid reports whether the payer ticked the current line.
func (c WithdrawalConsent) Valid() bool {
	return c.Accepted && c.Version == WithdrawalConsentVersion
}

type checkoutConsentKey struct{}

// WithCheckoutConsent hands an admission's consent version to a host rail
// whose port takes only the Order (PackOrderRail, BoundedOrderRail). The
// rail records it on the Paymentus order (TestHostedOrder.Consent).
func WithCheckoutConsent(ctx context.Context, version string) context.Context {
	return context.WithValue(ctx, checkoutConsentKey{}, version)
}

// CheckoutConsent is the consent version WithCheckoutConsent set, or "".
func CheckoutConsent(ctx context.Context) string {
	v, _ := ctx.Value(checkoutConsentKey{}).(string)
	return v
}
