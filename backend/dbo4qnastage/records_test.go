package dbo4qnastage

import (
	"testing"
	"time"
)

func TestControlsEnded(t *testing.T) {
	c := ControlsDbo{}
	if c.Ended() {
		t.Fatal("new controls reported ended")
	}
	at := time.Now()
	c.EndedAt = &at
	if !c.Ended() {
		t.Fatal("controls with endedAt reported not ended")
	}
}

func TestNullableString(t *testing.T) {
	if Value(nil) != "" || Value(Str("q_1")) != "q_1" {
		t.Fatal("Str/Value do not round-trip")
	}
}

func TestOpenSetters(t *testing.T) {
	var o OpenDbo
	o.SetStatusOf("q_1", StatusOfHidden)
	o.SetPageChangedAt("0", 7)
	if o.StatusOf["q_1"] != StatusOfHidden || o.PageChangedAt["0"] != 7 {
		t.Fatalf("setters did not record: %+v", o)
	}
}

func TestLevelKind(t *testing.T) {
	if k := (&ShowDbo{}).LevelKind(); k != LevelText {
		t.Fatalf("no level reads %q, want text", k)
	}
	if k := (&ShowDbo{Level: &ShowLevel{Kind: LevelVideo}}).LevelKind(); k != LevelVideo {
		t.Fatalf("a video level reads %q", k)
	}
}

func TestShowDboPaidMinor(t *testing.T) {
	s := &ShowDbo{}
	if s.PaidMinor() != 0 {
		t.Fatal("no level pays nothing")
	}
	s.Level = &ShowLevel{PriceMinor: 1900}
	if s.PaidMinor() != 1900 {
		t.Fatal("without a charge the price is paid")
	}
	s.Charge = &ShowCharge{DiscountCents: 1000}
	if s.PaidMinor() != 900 {
		t.Fatal("the charge's discount is taken off")
	}
}

func TestShowChargeNeedsNewCharge(t *testing.T) {
	var none *ShowCharge
	for _, tc := range []struct {
		c         *ShowCharge
		presented bool
		want      bool
	}{
		{none, true, false},
		{&ShowCharge{State: "checkout", DiscountCents: 1000}, false, false},
		{&ShowCharge{State: "expired", DiscountCents: 1000}, false, true},
		{&ShowCharge{State: "expired"}, false, false},
		{&ShowCharge{State: "expired"}, true, true},
		{&ShowCharge{State: "paid", DiscountCents: 1000}, true, false},
	} {
		if got := tc.c.NeedsNewCharge(tc.presented); got != tc.want {
			t.Errorf("%+v presented=%v: got %v, want %v", tc.c, tc.presented, got, tc.want)
		}
	}
}

func TestFoundingMembershipDboPaymentIntents(t *testing.T) {
	var nilFM *FoundingMembershipDbo
	if nilFM.HasPaymentIntent("pi_1") || nilFM.AllPaymentIntents() != nil {
		t.Fatal("nil FoundingMembershipDbo should have no PIs")
	}
	fm := &FoundingMembershipDbo{
		InitialPaymentIntentID:  "pi_init",
		UpgradePaymentIntentIDs: []string{"pi_up1", "pi_up2"},
	}
	if fm.HasPaymentIntent("") || !fm.HasPaymentIntent("pi_init") || !fm.HasPaymentIntent("pi_up2") || fm.HasPaymentIntent("pi_other") {
		t.Fatalf("HasPaymentIntent failed on %+v", fm)
	}
	all := fm.AllPaymentIntents()
	if len(all) != 3 || all[0] != "pi_init" || all[1] != "pi_up1" || all[2] != "pi_up2" {
		t.Fatalf("AllPaymentIntents = %v", all)
	}
}
