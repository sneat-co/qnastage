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
