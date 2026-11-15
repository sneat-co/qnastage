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
