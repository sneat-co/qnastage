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

func TestOpenSetters(t *testing.T) {
	var o OpenDbo
	o.SetStatusOf("q", StatusOfHidden)
	o.SetPageChangedAt("0", 3)
	o.SetStatusOf("r", StatusOfFinished)
	o.SetPageChangedAt("1", 4)
	if o.StatusOf["q"] != "h" || o.StatusOf["r"] != "f" || o.PageChangedAt["0"] != 3 || o.PageChangedAt["1"] != 4 {
		t.Fatalf("open = %+v", o)
	}
}
