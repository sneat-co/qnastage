package showclock4qnastage

import (
	"errors"
	"net/http"
	"os"
	"testing"
	"time"
)

var errNoNetwork = errors.New("showclock4qnastage tests: network access refused")

type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) { return nil, errNoNetwork }

func TestMain(m *testing.M) {
	http.DefaultTransport = noNetwork{}
	http.DefaultClient = &http.Client{Transport: noNetwork{}}
	os.Exit(m.Run())
}

func TestNetworkGuard(t *testing.T) {
	res, err := http.Get("https://guard.invalid/")
	if res != nil {
		_ = res.Body.Close()
	}
	if !errors.Is(err, errNoNetwork) {
		t.Fatal(err)
	}
}

var planned = time.Date(2026, 11, 20, 19, 0, 0, 0, time.UTC)

// The approved rules (qnastage spec show-length-limit, Part 1).
func TestConstants(t *testing.T) {
	if RoomOpensBefore != 30*time.Minute || NotLiveCloseAfter != 60*time.Minute || IncludedLimit != 2*time.Hour ||
		ExtensionStep != 30*time.Minute || MaxLimit != 4*time.Hour || WrapUp != 2*time.Minute ||
		FirstWarning != 10*time.Minute || SecondWarning != 2*time.Minute || HostAbsenceLimit != 10*time.Minute ||
		MaxVideoShowsPerDay != 3 || MaxExtensions != 4 {
		t.Fatal("a rule changed")
	}
}

func TestValidate(t *testing.T) {
	good := []ShowClock{
		{Planned: planned},
		{Planned: planned, LiveAt: planned.Add(-RoomOpensBefore)},
		{Planned: planned, LiveAt: planned.Add(NotLiveCloseAfter - time.Second), Extensions: MaxExtensions},
	}
	for _, c := range good {
		if err := c.Validate(); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	bad := []ShowClock{
		{},
		{Planned: planned.Add(time.Millisecond)},
		{Planned: planned, LiveAt: planned.Add(-RoomOpensBefore - time.Second)},
		{Planned: planned, LiveAt: planned.Add(NotLiveCloseAfter)},
		{Planned: planned, LiveAt: planned.Add(time.Millisecond)},
		{Planned: planned, Extensions: -1},
		{Planned: planned, LiveAt: planned, Extensions: MaxExtensions + 1},
		{Planned: planned, Extensions: 1}, // an extension before go-live
	}
	for _, c := range bad {
		if err := c.Validate(); !errors.Is(err, ErrInvalidClock) {
			t.Errorf("%+v accepted: %v", c, err)
		}
	}
}

// C2: the room opens at planned − 30 and closes at planned + 60 if the show
// is not live; a show cannot go live after that.
func TestBeforeGoLive(t *testing.T) {
	c := ShowClock{Planned: planned}
	if !c.OpensAt().Equal(planned.Add(-30*time.Minute)) || !c.ClosesAt().Equal(planned.Add(60*time.Minute)) {
		t.Fatal(c.OpensAt(), c.ClosesAt())
	}
	for at, want := range map[time.Duration]bool{-31 * time.Minute: false, -30 * time.Minute: true, 59 * time.Minute: true, 60 * time.Minute: false} {
		if got := c.CanGoLive(planned.Add(at)); got != want {
			t.Errorf("go live at %v: %v", at, got)
		}
	}
	if !c.LimitAt().IsZero() || c.CanExtend(planned) {
		t.Fatal("no limit before go-live")
	}
	if live := (ShowClock{Planned: planned, LiveAt: planned}); live.CanGoLive(planned) {
		t.Fatal("a live show does not go live again")
	}
}

// C1, C3, C5, C12: the clock runs from go-live; each extension adds 30 minutes
// up to 4 hours; the room and the stream end at the limit plus the wrap-up.
func TestLiveLimitsAndExtensions(t *testing.T) {
	live := planned.Add(5 * time.Minute)
	for ext := 0; ext <= MaxExtensions; ext++ {
		c := ShowClock{Planned: planned, LiveAt: live, Extensions: ext}
		limit := 2*time.Hour + time.Duration(ext)*30*time.Minute
		if c.Limit() != limit || !c.LimitAt().Equal(live.Add(limit)) || !c.ClosesAt().Equal(live.Add(limit+2*time.Minute)) ||
			c.StreamMaxDuration() != limit+2*time.Minute || c.CanExtend(live) != (ext < MaxExtensions) {
			t.Fatalf("ext %d: %v %v %v %v", ext, c.Limit(), c.LimitAt(), c.ClosesAt(), c.CanExtend(live))
		}
	}
	if (ShowClock{Planned: planned, LiveAt: live, Extensions: MaxExtensions}).StreamMaxDuration() != 4*time.Hour+2*time.Minute {
		t.Fatal("the longest stream is 242 minutes")
	}
}

func TestVersionedPlanLimitsAndE3PreLiveCap(t *testing.T) {
	solo := LimitsForOffer("solo-v1", false)
	if solo.IncludedLimit != 90*time.Minute || solo.RoomOpensBefore != 10*time.Minute || solo.NotLiveCloseAfter != 5*time.Minute || solo.MaxExtensions != 5 {
		t.Fatalf("unexpected solo-v1 limits: %+v", solo)
	}
	studio := LimitsForOffer("studio-v1", false)
	if studio.IncludedLimit != 120*time.Minute || studio.RoomOpensBefore != 10*time.Minute || studio.NotLiveCloseAfter != 5*time.Minute || studio.MaxExtensions != 4 {
		t.Fatalf("unexpected studio-v1 limits: %+v", studio)
	}
	if LimitsForOffer("solo-v1", true) != DemoLimits {
		t.Fatal("demo must override offerVersion")
	}
	c := ShowClock{Planned: planned, OfferVersion: "solo-v1"}
	if c.CanGoLive(planned.Add(-11*time.Minute)) || !c.CanGoLive(planned.Add(-10*time.Minute)) || !c.CanGoLive(planned.Add(4*time.Minute)) || c.CanGoLive(planned.Add(5*time.Minute)) {
		t.Fatal("solo-v1 15m pre-live window enforcement failed")
	}
}

func TestCanExtendOnlyDuringLiveGrant(t *testing.T) {
	c := ShowClock{Planned: planned, LiveAt: planned}
	for now, want := range map[time.Time]bool{
		c.LiveAt.Add(-time.Second):    false,
		c.LiveAt:                      true,
		c.LimitAt().Add(-time.Second): true,
		c.LimitAt():                   false,
		c.LimitAt().Add(time.Second):  false,
		c.ClosesAt():                  false,
		c.ClosesAt().Add(time.Second): false,
	} {
		if got := c.CanExtend(now); got != want {
			t.Errorf("CanExtend at %v = %v, want %v", now.Sub(c.LiveAt), got, want)
		}
	}
}

// Warnings at 10 and 2 minutes before the limit, then the wrap-up, then over.
func TestPhase(t *testing.T) {
	c := ShowClock{Planned: planned, LiveAt: planned}
	limitAt := planned.Add(2 * time.Hour)
	for at, want := range map[time.Time]Phase{
		planned.Add(-31 * time.Minute):   PhaseClosed,
		planned.Add(-30 * time.Minute):   PhaseOpen, // before go-live: the room is open
		planned:                          PhaseLive,
		limitAt.Add(-10*time.Minute - 1): PhaseLive,
		limitAt.Add(-10 * time.Minute):   PhaseFirstWarning,
		limitAt.Add(-2 * time.Minute):    PhaseSecondWarning,
		limitAt:                          PhaseWrapUp,
		limitAt.Add(2 * time.Minute):     PhaseOver,
	} {
		if got := c.Phase(at); got != want {
			t.Errorf("%v: %s, want %s", at.Sub(planned), got, want)
		}
	}
	pre := ShowClock{Planned: planned}
	for at, want := range map[time.Duration]Phase{-31 * time.Minute: PhaseClosed, -30 * time.Minute: PhaseOpen, 59 * time.Minute: PhaseOpen, 60 * time.Minute: PhaseOver} {
		if got := pre.Phase(planned.Add(at)); got != want {
			t.Errorf("pre %v: %s", at, got)
		}
	}
}

// C8: 10 minutes in a row without the host ends a live show, but not during
// the wrap-up, and not before go-live.
func TestHostAbsence(t *testing.T) {
	c := ShowClock{Planned: planned, LiveAt: planned}
	gone := planned.Add(30 * time.Minute)
	if c.HostAbsenceEnds(gone, gone.Add(10*time.Minute-time.Second)) || !c.HostAbsenceEnds(gone, gone.Add(10*time.Minute)) {
		t.Fatal("10 minutes in a row")
	}
	if c.HostAbsenceEnds(time.Time{}, gone.Add(time.Hour)) {
		t.Fatal("a present host never ends the show")
	}
	wrap := planned.Add(2 * time.Hour)
	if c.HostAbsenceEnds(wrap.Add(-20*time.Minute), wrap.Add(time.Minute)) {
		t.Fatal("absence during the wrap-up does not cut it short")
	}
	if (ShowClock{Planned: planned}).HostAbsenceEnds(planned, planned.Add(30*time.Minute)) {
		t.Fatal("not live: the not-live close applies instead")
	}
	preLiveAbsence := planned.Add(-15 * time.Minute)
	for _, now := range []time.Time{
		planned.Add(-time.Second),
		planned,
		planned.Add(10*time.Minute - time.Second),
	} {
		if c.HostAbsenceEnds(preLiveAbsence, now) {
			t.Errorf("pre-live absence ended the show at %v relative to go-live", now.Sub(planned))
		}
	}
	if !c.HostAbsenceEnds(preLiveAbsence, planned.Add(10*time.Minute)) {
		t.Error("ten minutes of live absence should end the show")
	}
	if c.HostAbsenceEnds(gone, gone.Add(-time.Second)) || c.HostAbsenceEnds(gone, gone) {
		t.Error("a future or current absence timestamp cannot end the show")
	}
	if c.HostAbsenceEnds(wrap.Add(-20*time.Minute), wrap) {
		t.Error("host absence cannot end the show at the start of wrap-up")
	}
}

// C9: at most 3 video shows per Space per UTC day; the day of a go-live.
func TestDayGuard(t *testing.T) {
	if DayKey(time.Date(2026, 11, 20, 23, 30, 0, 0, time.FixedZone("NY", -5*3600))) != "2026-11-21" {
		t.Fatal("the UTC day")
	}
	for n, want := range map[int]bool{0: true, 2: true, 3: false, 4: false, -1: false} {
		if VideoShowAllowed(n) != want {
			t.Errorf("%d shows today: %v", n, !want)
		}
	}
}
