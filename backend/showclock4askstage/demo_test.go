package showclock4askstage

import (
	"testing"
	"time"
)

// AC ends-at-ten-minutes and demo-room-window (askstage-demo-show).
func TestAC_DemoClock(t *testing.T) {
	planned := time.Date(2026, 11, 19, 15, 0, 0, 0, time.UTC)
	c := ShowClock{Planned: planned, Demo: true}
	if !c.OpensAt().Equal(planned.Add(-10*time.Minute)) || !c.CanGoLive(planned.Add(-10*time.Minute)) || c.CanGoLive(planned.Add(-10*time.Minute-time.Second)) {
		t.Fatal("the demo room opens at 14:50")
	}
	if !c.CanGoLive(planned.Add(20*time.Minute-time.Second)) || c.CanGoLive(planned.Add(20*time.Minute)) || !c.ClosesAt().Equal(planned.Add(20*time.Minute)) {
		t.Fatal("go live is refused after 15:20")
	}
	live := time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)
	c = ShowClock{Planned: live, LiveAt: live, Demo: true}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Limit() != 10*time.Minute || !c.ClosesAt().Equal(live.Add(12*time.Minute)) || c.StreamMaxDuration() != 12*time.Minute {
		t.Fatal(c.Limit(), c.ClosesAt())
	}
	for _, tc := range []struct {
		at    time.Duration
		phase Phase
	}{
		{0, PhaseLive}, {5*time.Minute - time.Second, PhaseLive}, {5 * time.Minute, PhaseFirstWarning},
		{8 * time.Minute, PhaseSecondWarning}, {10 * time.Minute, PhaseWrapUp}, {12 * time.Minute, PhaseOver},
	} {
		if got := c.Phase(live.Add(tc.at)); got != tc.phase {
			t.Fatal(tc.at, got)
		}
		if c.CanExtend(live.Add(tc.at)) {
			t.Fatal("a demo is never extended", tc.at)
		}
	}
	if (ShowClock{Planned: live, LiveAt: live, Extensions: 1, Demo: true}).Validate() == nil {
		t.Fatal("a demo has no extensions")
	}
	if LimitsFor(false) != RegularLimits || (ShowClock{}).Limits() != RegularLimits {
		t.Fatal("regular limits changed")
	}
}
