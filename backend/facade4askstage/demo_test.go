package facade4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// newDemoEnv publishes a free demo in a Space that is NOT a founder test
// Space, dated fri, and sets the clock to its planned start.
func newDemoEnv(t *testing.T) *videoEnv {
	t.Helper()
	v := newPlannedDemo(t)
	r := ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}
	pub, err := v.f.PublishShow(context.Background(), organiser, r)
	if err != nil {
		t.Fatal("a free demo publishes without a purchase:", err)
	}
	v.code = pub.Code
	v.clock.t = friStart
	return v
}

// newPlannedDemo is a dated demo plan, not yet published.
func newPlannedDemo(t *testing.T) *videoEnv {
	t.Helper()
	e := newEnv(t)
	v := &videoEnv{env: e, room: &fakeShowRoom{}, stream: &fakeStreamer{}}
	cal := newFakeCalendar(e.db)
	e.calendar = cal
	v.f = newFacade(e.db, Options{Now: e.clock.now, Random: e.f.random, Roles: defaultRoles(), Happenings: cal, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: cal, UnpaidVideoSpaces: []coretypes.SpaceID{"another"}, ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream,
		VideoFailed: func(_ dal4askstage.ShowRef, err error) { v.failed = append(v.failed, err) }})
	kind := dbo4askstage.LevelVideo
	req := createReq(testRequestID)
	req.Level, req.Demo = &kind, true
	e.clock.tick()
	p, _, err := v.f.CreateShow(context.Background(), organiser, req)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Demo || !p.Level.Demo {
		t.Fatalf("%+v", p)
	}
	v.show = dal4askstage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}
	r := ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}
	if _, err := v.f.SetShowDate(context.Background(), organiser, ShowDateRequest{ShowRequest: r, Schedule: fri}); err != nil {
		t.Fatal(err)
	}
	return v
}

// A demo is a video show: create and edit refuse a text demo, and edit
// keeps or changes the flag.
func TestDemoLevelValidation(t *testing.T) {
	v := newPlannedDemo(t)
	text := dbo4askstage.LevelText
	req := createReq("another-request-id-1")
	req.Level, req.Demo = &text, true
	if _, _, err := v.f.CreateShow(t.Context(), organiser, req); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	req.Level = nil // text by default
	if _, _, err := v.f.CreateShow(t.Context(), organiser, req); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	r := ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}
	yes, no := true, false
	if _, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: r, Level: &text, Demo: &yes}); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	title := "Renamed"
	if p, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: r, Title: &title}); err != nil || !p.Demo {
		t.Fatal(p, err) // nil keeps the flag
	}
	if p, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: r, Demo: &no}); err != nil || p.Demo || v.stored().Level.Demo {
		t.Fatal(p, err)
	}
	if p, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: r, Demo: &yes}); err != nil || !p.Demo {
		t.Fatal(p, err)
	}
	// a text level drops the flag
	if p, err := v.f.EditShow(t.Context(), organiser, EditShowRequest{ShowRequest: r, Level: &text}); err != nil || p.Demo || v.stored().Level.Demo {
		t.Fatal(p, err)
	}
}

// A free demo publishes with no purchase outside founder test Spaces, where a
// regular video show does not, and is cancelled like a free show: no charge,
// no refund.
func TestFreeDemoPublishAndCancel(t *testing.T) {
	v := newDemoEnv(t)
	if s := v.stored(); s.State != dbo4askstage.ShowStateScheduled || s.Charge != nil || !freeDemo(s) {
		t.Fatalf("%+v", s)
	}
	p, err := v.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
	if err != nil || p.State != dbo4askstage.ShowStateCancelled {
		t.Fatal(p, err)
	}
	if s := v.stored(); s.Refund != nil || s.Charge != nil {
		t.Fatalf("%+v", s)
	}
	// a paid (charged) demo is not free
	if freeDemo(&dbo4askstage.ShowDbo{Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}, Charge: &dbo4askstage.ShowCharge{}}) {
		t.Fatal("a charged demo is free")
	}
}

// AC ends-at-ten-minutes: a demo is granted 10 minutes, its room closes and
// its stream is bounded at 12, and the sweep then ends it like End.
func TestAC_EndsAtTenMinutes(t *testing.T) {
	for _, withTarget := range []bool{false, true} {
		v := newDemoEnv(t)
		req := v.req()
		if !withTarget {
			req.Target = nil
		}
		p, err := v.f.StartVideoShow(t.Context(), organiser, req)
		if err != nil || p.GrantedMinutes != 10 {
			t.Fatal(p, err)
		}
		closes := friStart.Add(12 * time.Minute)
		if s := v.stored(); !s.SweepAt.Equal(closes) || len(v.room.closes) != 1 || !v.room.closes[0].Equal(closes) {
			t.Fatalf("%+v %v", s, v.room.closes)
		}
		if withTarget && (len(v.stream.starts) != 1 || v.stream.starts[0].MaxDuration != 12*time.Minute) {
			t.Fatal(v.stream.starts)
		}
		v.clock.t = closes
		if _, err := v.f.SweepShows(t.Context(), closes); err != nil {
			t.Fatal(err)
		}
		s := v.stored()
		wantStops := 0
		if withTarget {
			wantStops = 1
		}
		if s.State != dbo4askstage.ShowStateEnded || v.room.terminalCalls != 1 || v.stream.stops != wantStops {
			t.Fatal(s.State, v.room.terminalCalls, v.stream.stops)
		}
	}
}

// AC demo-room-window: the room opens 10 minutes before and Go live is
// refused 20 minutes after the planned time.
func TestAC_DemoRoomWindow(t *testing.T) {
	v := newDemoEnv(t)
	sched, err := ReadRoomSchedule(t.Context(), v.db, v.show, &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}})
	if err != nil || !sched.OpensAt.Equal(friStart.Add(-10*time.Minute)) || !sched.EndsAt.Equal(friStart.Add(20*time.Minute)) {
		t.Fatal(sched, err)
	}
	v.clock.t = friStart.Add(-11 * time.Minute)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(20 * time.Minute)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(19 * time.Minute)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRoomSchedule(t.Context(), v.db, v.show, &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}}); err != nil {
		t.Fatal("a live demo's schedule:", err)
	}
}
