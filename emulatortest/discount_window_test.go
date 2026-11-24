package emulatortest

import (
	"testing"
	"time"

	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/directcharge"
)

// The discounted single-show checkout against the Paymentus #235 terms it
// relies on (backend/ may import only contract4paymentus, so these are
// pinned here). Needs no emulator, so it carries no build tag.
func TestDiscountedCheckoutMatchesPaymentusDirectCharges(t *testing.T) {
	// The one state the facade reads. awaiting_payment it only passes
	// through; discount_open_test.go pins its answer to Paymentus's.
	if directcharge.StateExhausted != f.SingleShowChargeExhausted {
		t.Fatalf("exhausted: %q, facade %q", directcharge.StateExhausted, f.SingleShowChargeExhausted)
	}
	// The open answer carries the latest payable expiry (#235).
	// The type assertion is the point: the field must stay a time.Time.
	expiresAt := func(at time.Time) time.Time { return at }
	_ = expiresAt(p.DirectChargeOpenResult{}.CheckoutExpiresAt)
	// Paymentus's minimum discount window, copied in facade4qnastage tests.
	if directcharge.MinCheckoutLife != 32*time.Minute {
		t.Fatalf("MinCheckoutLife %v: update paymentusMinCheckoutLife in facade4qnastage", directcharge.MinCheckoutLife)
	}
	// The checkout life is a valid registration life, and even the least
	// hold the desk accepts, less ReleaseSkew, outlives it at open.
	if f.DirectCheckoutLife < directcharge.MinCheckoutLife || f.DirectCheckoutLife > directcharge.MaxCheckoutLife {
		t.Fatalf("DirectCheckoutLife %v", f.DirectCheckoutLife)
	}
	for _, hold := range []time.Duration{f.SingleShowDiscountHold, f.SingleShowDiscountMinHold} {
		if hold-f.ReleaseSkew < f.DirectCheckoutLife || hold-f.ReleaseSkew < directcharge.MinCheckoutLife+30*time.Minute {
			t.Fatalf("hold %v leaves too short a window", hold)
		}
	}
}
