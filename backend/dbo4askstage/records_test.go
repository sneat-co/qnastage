package dbo4askstage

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

func TestShowUsageValidate(t *testing.T) {
	if err := (&ShowUsage{Questions: 5, Approved: 3, Votes: 9, CallIns: 2, Participants: 7}).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (&ShowUsage{}).Validate(); err != nil {
		t.Fatal(err)
	}
	for name, u := range map[string]ShowUsage{
		"negative questions":    {Questions: -1},
		"negative approved":     {Approved: -1},
		"negative votes":        {Votes: -1},
		"negative call-ins":     {CallIns: -1},
		"negative participants": {Participants: -1},
		"approved > questions":  {Questions: 2, Approved: 3},
	} {
		if err := u.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
