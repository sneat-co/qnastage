package facade4askstage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showclock4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// fakeShowRoom and fakeStreamer stand in for the host's Meetingus ports.
type fakeShowRoom struct {
	closes        []time.Time
	terminalCalls int
	err           error
}

func (r *fakeShowRoom) SetRoomClose(_ context.Context, _ dal4askstage.ShowRef, at time.Time) error {
	r.closes = append(r.closes, at)
	return r.err
}

func (r *fakeShowRoom) CloseTerminalRoom(context.Context, dal4askstage.ShowRef) (TerminalRoomOutcome, error) {
	r.terminalCalls++
	return TerminalRoomOutcome{State: TerminalCurrentEpochClosed, Epoch: 1}, r.err
}

type fakeStreamer struct {
	starts     []VideoStream
	stops      int
	err        error
	beforeStop func()
}

func (s *fakeStreamer) StartStream(_ context.Context, _ dal4askstage.ShowRef, v VideoStream) error {
	s.starts = append(s.starts, v)
	return s.err
}

func (s *fakeStreamer) StopStream(context.Context, dal4askstage.ShowRef) error {
	s.stops++
	if s.beforeStop != nil {
		s.beforeStop()
	}
	return s.err
}

var target = StreamTarget{URL: "rtmp://a.example.test/live2", Key: "stream-key-secret"}

type videoEnv struct {
	*env
	f      *Facade
	room   *fakeShowRoom
	stream *fakeStreamer
	failed []error
	show   dal4askstage.ShowRef
	code   string
}

// newVideoEnv publishes an unpaid video show in a founder test Space (Q8),
// dated fri, and sets the clock to its planned start.
func newVideoEnv(t *testing.T, unpaid ...coretypes.SpaceID) *videoEnv {
	t.Helper()
	e := newEnv(t)
	if unpaid == nil {
		unpaid = []coretypes.SpaceID{testShow.SpaceID}
	}
	v := &videoEnv{env: e, room: &fakeShowRoom{}, stream: &fakeStreamer{}}
	cal := newFakeCalendar(e.db)
	e.calendar = cal
	v.f = newFacade(e.db, Options{Now: e.clock.now, Random: e.f.random, Roles: defaultRoles(), Happenings: cal, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: cal, UnpaidVideoSpaces: unpaid, ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream,
		VideoFailed: func(_ dal4askstage.ShowRef, err error) { v.failed = append(v.failed, err) }})
	kind := dbo4askstage.LevelVideo
	req := createReq(testRequestID)
	req.Level = &kind
	req.Channel = &dbo4askstage.ShowChannel{Platform: "youtube", Handle: "studio_q"}
	e.clock.tick()
	p, _, err := v.f.CreateShow(context.Background(), organiser, req)
	if err != nil {
		t.Fatal(err)
	}
	v.show = dal4askstage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}
	r := ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}
	if _, err := v.f.SetShowDate(context.Background(), organiser, ShowDateRequest{ShowRequest: r, Schedule: fri}); err != nil {
		t.Fatal(err)
	}
	pub, err := v.f.PublishShow(context.Background(), organiser, r)
	if err != nil {
		t.Fatal("an unpaid video show in a founder test Space publishes:", err)
	}
	v.code = pub.Code
	e.clock.t = friStart
	return v
}

func (v *videoEnv) req() VideoStartRequest {
	return VideoStartRequest{ShowRequest: ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID}, Target: &target}
}

func (v *videoEnv) stored() *dbo4askstage.ShowDbo {
	return readRecord[dbo4askstage.ShowDbo](v.t, v.db, dal4askstage.NewShowKey(v.show))
}

// Q8: a video plan publishes only in a founder test Space (unpaid); any
// other Space still answers "not available" (paid video waits for G5).
func TestVideoPublishOnlyInFounderTestSpaces(t *testing.T) {
	e := newEnv(t)
	cal := newFakeCalendar(e.db)
	f := newFacade(e.db, Options{Now: e.clock.now, Random: e.f.random, Roles: defaultRoles(), Happenings: cal, SpaceRoles: defaultSpaceRoles(),
		ShowEntries: cal, UnpaidVideoSpaces: []coretypes.SpaceID{"another"}})
	kind := dbo4askstage.LevelVideo
	req := createReq(testRequestID)
	req.Level = &kind
	e.clock.tick()
	p, _, err := f.CreateShow(context.Background(), organiser, req)
	if err != nil {
		t.Fatal(err)
	}
	r := ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}
	if _, err := f.SetShowDate(context.Background(), organiser, ShowDateRequest{ShowRequest: r, Schedule: fri}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.PublishShow(context.Background(), organiser, r); !errors.Is(err, ErrVideoNotAvailable) {
		t.Fatal(err)
	}
}

// Go live: the show is live with the four timing fields, the room's close
// is set to go-live + 2 h + 2 min, and the stream starts bounded by the
// granted limit + the wrap-up, with the D7 mark.
func TestStartVideoShow(t *testing.T) {
	v := newVideoEnv(t)
	v.clock.t = friStart.Add(5 * time.Minute)
	p, err := v.f.StartVideoShow(context.Background(), organiser, v.req())
	if err != nil || p.State != dbo4askstage.ShowStateLive {
		t.Fatal(p, err)
	}
	s := v.stored()
	liveAt := friStart.Add(5 * time.Minute)
	closes := liveAt.Add(2*time.Hour + 2*time.Minute)
	if s.State != dbo4askstage.ShowStateLive || s.LiveAt == nil || !s.LiveAt.Equal(liveAt) || s.GrantedMinutes != 120 || s.Extensions != 0 ||
		s.SweepAt == nil || !s.SweepAt.Equal(closes) {
		t.Fatalf("%+v", s)
	}
	if len(v.room.closes) != 1 || !v.room.closes[0].Equal(closes) {
		t.Fatal(v.room.closes)
	}
	if len(v.stream.starts) != 1 {
		t.Fatal(v.stream.starts)
	}
	st := v.stream.starts[0]
	if st.Target != target || st.MaxDuration != showclock4askstage.IncludedLimit+showclock4askstage.WrapUp ||
		st.Mark != "AskStage.tv/show/"+v.code+" @studio_q" || st.Overlay != st.Mark || st.Background.Landscape != presetBaseURL+"sunrise-soft-landscape.png" {
		t.Fatalf("%+v", st)
	}
	// a repeat re-applies the room's close and the stream (both absolute and
	// idempotent) and writes nothing
	before := s
	if _, err := v.f.StartVideoShow(context.Background(), organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	if after := v.stored(); !after.LiveAt.Equal(*before.LiveAt) || len(v.room.closes) != 2 || len(v.stream.starts) != 2 ||
		!v.room.closes[1].Equal(closes) {
		t.Fatal("a repeat changed the show or skipped the ports")
	}
}

// The stream target is a secret: it never shows in %v.
func TestStreamTargetIsRedacted(t *testing.T) {
	s := fmt.Sprintf("%v %+v %#v %s", target, VideoStream{Target: target}, target, target)
	if strings.Contains(s, "stream-key-secret") || strings.Contains(s, "a.example.test") {
		t.Fatal(s)
	}
}

func TestStartVideoShowRefusals(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	// not an organiser
	if _, err := v.f.StartVideoShow(ctx, hostUser, v.req()); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	// a bad target
	for _, tg := range []StreamTarget{{}, {URL: "http://x/y", Key: "k"}, {URL: "rtmp://x/y"}, {URL: "rtmp://x/y", Key: strings.Repeat("k", MaxStreamTargetBytes+1)}} {
		r := v.req()
		r.Target = &tg
		if _, err := v.f.StartVideoShow(ctx, organiser, r); !errors.Is(err, ErrBadRequest) {
			t.Fatal(tg, err)
		}
	}
	// outside the go-live window (C2)
	for _, at := range []time.Time{friStart.Add(-31 * time.Minute), friStart.Add(60 * time.Minute)} {
		v.clock.t = at
		if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, ErrInvalidState) {
			t.Fatal(at, err)
		}
	}
	if len(v.room.closes)+len(v.stream.starts) != 0 || v.stored().State != dbo4askstage.ShowStateScheduled {
		t.Fatal("a refusal reached a port or wrote")
	}
	// no ports wired
	v.clock.t = friStart
	noPorts := newFacade(v.db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar,
		UnpaidVideoSpaces: []coretypes.SpaceID{testShow.SpaceID}})
	if _, err := noPorts.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, ErrRoomUnavailable) {
		t.Fatal(err)
	}
	noCal := newFacade(v.db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream})
	if _, err := noCal.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, ErrCalendarUnavailable) {
		t.Fatal(err)
	}
	// a text show, or a Space that is not a founder test Space
	notTest := newFacade(v.db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar,
		ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream})
	if _, err := notTest.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, ErrVideoNotAvailable) {
		t.Fatal(err)
	}
	text := newEnv(t)
	textShow := text.createShow()
	_ = textShow
	tf := newFacade(text.db, Options{Now: text.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: newFakeCalendar(text.db),
		UnpaidVideoSpaces: []coretypes.SpaceID{testShow.SpaceID}, ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream})
	if _, err := tf.StartVideoShow(ctx, organiser, VideoStartRequest{ShowRequest: testReq, Target: &target}); !errors.Is(err, ErrVideoNotAvailable) {
		t.Fatal(err)
	}
}

// Fail loudly: a room or stream failure is an error (the show is live and a
// repeat applies them again); a stream failure is kept on the show.
func TestStartVideoShowPortFailures(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	down := errors.New("room down")
	v.room.err = down
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, down) {
		t.Fatal(err)
	}
	if len(v.stream.starts) != 0 {
		t.Fatal("the stream started before the room was re-timed")
	}
	v.room.err = nil
	v.stream.err = errors.New("bad stream key")
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); !errors.Is(err, ErrStreamFailed) {
		t.Fatal(err)
	}
	if s := v.stored(); s.Stream == nil || s.Stream.LastError != StreamErrorStart {
		t.Fatalf("%+v", s.Stream)
	}
	v.stream.err = nil
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
}

// A failed retry must not discard delivery observations or persist a provider secret.
func TestStartVideoShow_FailedRetryKeepsDeliveryObservations(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	s := v.stored()
	streamID := "observed-stream"
	confirmed := friStart.Add(time.Minute)
	ended := friStart.Add(5 * time.Minute)
	observed := dbo4askstage.ShowStream{
		ProviderStreamID: &streamID,
		Destinations:     []dbo4askstage.StreamDestination{{Label: "Studio", Health: "healthy"}},
		Intervals:        []dbo4askstage.StreamInterval{{Start: friStart, Stop: &ended, ConfirmedAt: &confirmed}},
		Measurement:      "complete",
	}
	s.Stream = &observed
	putShow(t, v.db, v.show, s)
	v.stream.err = errors.New(v.req().Target.Key)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != ErrStreamFailed {
		t.Fatalf("expected the redacted stream error, got %v", err)
	}
	want := observed
	want.LastError = StreamErrorStart
	// The retry re-resolved its picture: the background URLs are stored again.
	want.BackgroundURLs = presetURLs(DefaultBackgroundPreset).stored()
	if got := v.stored().Stream; !bytes.Equal(mustJSON(got), mustJSON(want)) {
		t.Fatalf("stream after failed retry: got %s, want %s", mustJSON(got), mustJSON(want))
	}
}

// End stops the stream and closes the room together (C6); a failure there
// is reported, and End still ends the show. A text show's End calls no port.
func TestEndVideoShow(t *testing.T) {
	ctx := context.Background()
	v := newVideoEnv(t)
	if _, err := v.f.StartVideoShow(ctx, organiser, v.req()); err != nil {
		t.Fatal(err)
	}
	v.clock.t = friStart.Add(30*time.Minute + 300*time.Millisecond)
	s, err := v.f.EndShow(ctx, hostUser, v.show)
	if err != nil || s.State != dbo4askstage.ShowStateEnded {
		t.Fatal(s, err)
	}
	if v.stream.stops != 1 || len(v.room.closes) != 1 || v.room.terminalCalls != 1 {
		t.Fatal(v.stream.stops, v.room.closes)
	}
	// failures are reported, not returned
	w := newVideoEnv(t)
	if _, err := w.f.StartVideoShow(ctx, organiser, w.req()); err != nil {
		t.Fatal(err)
	}
	w.stream.err, w.room.err = errors.New("stop failed"), errors.New("close failed")
	w.clock.tick()
	if _, err := w.f.EndShow(ctx, hostUser, w.show); err != nil {
		t.Fatal(err)
	}
	if len(w.failed) != 2 {
		t.Fatal(w.failed)
	}
	// without a failure hook, nothing panics
	w2 := newVideoEnv(t)
	if _, err := w2.f.StartVideoShow(ctx, organiser, w2.req()); err != nil {
		t.Fatal(err)
	}
	w2.f.videoFailed = nil
	w2.stream.err = errors.New("stop failed")
	w2.clock.tick()
	if _, err := w2.f.EndShow(ctx, hostUser, w2.show); err != nil {
		t.Fatal(err)
	}
	// a text show's End calls no port
	tx := newEnv(t)
	tx.createShow()
	tx.goLive()
	room, stream := &fakeShowRoom{}, &fakeStreamer{}
	tf := newFacade(tx.db, Options{Now: tx.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowRoom: room, TerminalRoom: room, Streamer: stream})
	tx.clock.tick()
	if _, err := tf.EndShow(ctx, hostUser, testShow); err != nil {
		t.Fatal(err)
	}
	if stream.stops != 0 || len(room.closes) != 0 || room.terminalCalls != 0 {
		t.Fatal("a text show reached a video port")
	}
}

// The stream target stays out of log/slog too.
func TestStreamTargetLogValue(t *testing.T) {
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).Info("go-live", "target", target)
	if strings.Contains(b.String(), "stream-key-secret") || !strings.Contains(b.String(), redactedTarget) {
		t.Fatal(b.String())
	}
}

// A fault at any storage operation of the go-live is returned, and before
// the ports are called the show is left as it was. With a failing stream,
// a fault writing the stream's error is returned with ErrStreamFailed.
func TestStartVideoShow_EveryStorageFault(t *testing.T) {
	for _, streamDown := range []bool{false, true} {
		for n := 1; ; n++ {
			v := newVideoEnv(t)
			if streamDown {
				v.stream.err = errors.New("bad stream key")
			}
			before, _ := json.Marshal(v.stored())
			db := &faultyDB{inner: v.db, failAt: n}
			f := newFacade(db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar,
				UnpaidVideoSpaces: []coretypes.SpaceID{v.show.SpaceID}, ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream})
			_, err := f.StartVideoShow(context.Background(), organiser, v.req())
			if db.ops < n {
				if n == 1 {
					t.Fatal("the go-live made no storage operation")
				}
				break
			}
			if !errors.Is(err, errFault) {
				t.Fatalf("stream down %v, fault at operation %d: got %v", streamDown, n, err)
			}
			if len(v.room.closes) == 0 && !bytes.Equal(mustJSON(v.stored()), before) {
				t.Fatalf("fault at operation %d left a partial write", n)
			}
			if streamDown && len(v.stream.starts) > 0 && !errors.Is(err, ErrStreamFailed) {
				t.Fatalf("fault at operation %d after the stream failed: %v", n, err)
			}
		}
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
