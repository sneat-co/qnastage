// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// fakeChannels is the videostreaming port in memory.
type fakeChannels struct {
	channels   []StreamChannel
	listErr    error
	resolved   ResolvedChannelStream
	resolveErr error
	calls      []ChannelGoLive
	bg         StreamBackgroundURLs
	bgErr      error
	bgCalls    []BackgroundChoice
}

func (c *fakeChannels) ResolveBackground(_ context.Context, userID, spaceID, platform, channelID string, choice BackgroundChoice) (StreamBackgroundURLs, error) {
	if userID == "" || spaceID == "" || platform == "" || channelID == "" {
		panic("incomplete background request")
	}
	c.bgCalls = append(c.bgCalls, choice)
	return c.bg, c.bgErr
}

func (c *fakeChannels) SpaceChannels(_ context.Context, userID, spaceID string) ([]StreamChannel, error) {
	if userID == "" || spaceID == "" {
		panic("no caller")
	}
	return c.channels, c.listErr
}

func (c *fakeChannels) ResolveGoLive(_ context.Context, r ChannelGoLive) (ResolvedChannelStream, error) {
	c.calls = append(c.calls, r)
	return c.resolved, c.resolveErr
}

// pictureStreamer opts into simulcast and vertical.
type pictureStreamer struct{ *fakeStreamer }

func (pictureStreamer) ValidateSimulcast(_, _ StreamTarget) error { return nil }
func (pictureStreamer) ValidateVertical(_, _ StreamTarget) error  { return nil }

var (
	landA    = StreamTarget{URL: "rtmp://a.rtmp.youtube.com/live2", Key: "saved-landscape-a"}
	landB    = StreamTarget{URL: "rtmp://b.rtmp.youtube.com/live2", Key: "saved-landscape-b"}
	portrait = StreamTarget{URL: "rtmp://a.rtmp.youtube.com/live2", Key: "saved-portrait"}
	channel  = &ChannelChoice{Platform: "youtube", ChannelID: "UCa1B2c3D4e5F6g7H8i9J0kL"}
	bgURLs   = StreamBackgroundURLs{Landscape: "https://media.sneat.co/bg-l.png", Portrait: "https://media.sneat.co/bg-p.png"}
)

func newPictureEnv(t *testing.T) (*videoEnv, *fakeChannels) {
	t.Helper()
	v := newVideoEnv(t)
	ch := &fakeChannels{resolved: ResolvedChannelStream{Landscape: []StreamTarget{landA, landB}, Portrait: &portrait, Background: bgURLs, Handle: "@alexlive"}, bg: bgURLs}
	v.f.streamChannels = ch
	v.f.streamer = pictureStreamer{v.stream}
	return v, ch
}

func (v *videoEnv) channelReq(ids ...string) VideoStartRequest {
	r := v.req()
	r.Target, r.Channel, r.DestinationIDs = nil, channel, ids
	return r
}

func TestSpaceStreamChannels(t *testing.T) {
	ctx := t.Context()
	v, ch := newPictureEnv(t)
	if _, err := v.f.SpaceStreamChannels(ctx, organiser, "bad space"); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	if _, err := v.f.SpaceStreamChannels(ctx, viewer1, v.show.SpaceID); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	a, err := v.f.SpaceStreamChannels(ctx, organiser, v.show.SpaceID)
	require.NoError(t, err)
	require.Equal(t, []StreamChannel{}, a.Channels)
	require.Len(t, a.Presets, 8)
	require.Equal(t, "https://askstage.tv/assets/stream-backgrounds/sunrise-soft-portrait.png", a.Presets[0].PortraitURL)
	require.Equal(t, "https://askstage.tv/assets/stream-backgrounds/sunrise-soft-thumb.webp", a.Presets[0].ThumbURL)
	saved := []SavedDestination{{ID: "d1", Orientation: OrientationLandscape, KeyLast4: "x7Qa", Platform: "youtube"}}
	ch.channels = []StreamChannel{{Platform: "youtube", ChannelID: channel.ChannelID, Title: "Alex Live"},
		{Platform: "youtube", ChannelID: "UCb", Title: "Brand", Destinations: saved}}
	a, err = v.f.SpaceStreamChannels(ctx, organiser, v.show.SpaceID)
	require.NoError(t, err)
	require.Equal(t, []StreamChannel{{Platform: "youtube", ChannelID: channel.ChannelID, Title: "Alex Live",
		Destinations: []SavedDestination{}, Backgrounds: []BackgroundOption{}, Presets: []BackgroundOption{}},
		{Platform: "youtube", ChannelID: "UCb", Title: "Brand", Destinations: saved, Backgrounds: []BackgroundOption{}, Presets: []BackgroundOption{}}}, a.Channels)
	for in, want := range map[error]error{ErrChannelNotLinked: ErrChannelNotLinked, ErrChannelForbidden: ErrChannelForbidden, context.DeadlineExceeded: ErrTryAgain, errors.New("key=secret"): ErrRoomUnavailable} {
		ch.listErr = in
		_, err = v.f.SpaceStreamChannels(ctx, organiser, v.show.SpaceID)
		require.Equal(t, want, err)
	}
	v.f.streamChannels = nil
	a, err = v.f.SpaceStreamChannels(ctx, organiser, v.show.SpaceID)
	require.NoError(t, err)
	require.True(t, a.ChannelsUnavailable)
}

func TestPictureValidation(t *testing.T) {
	for _, b := range []BackgroundChoice{{Preset: "sunrise-soft", BackgroundID: "bg1"}, {Preset: "neon"}, {BackgroundID: "bad id"}} {
		require.ErrorIs(t, b.validate(), ErrBadRequest)
	}
	require.NoError(t, BackgroundChoice{BackgroundID: "bg_k2Pz"}.validate())
	require.Nil(t, BackgroundChoice{}.stored())
	require.False(t, pickerID(strings.Repeat("a", 65)))
	for _, u := range []StreamBackgroundURLs{{Landscape: "http://x.test/a.png"}, {Portrait: "https://x.test/" + strings.Repeat("a", 1024)}, {Landscape: "https://"}, {Landscape: "%zz"}} {
		require.False(t, u.valid(), u)
	}
	require.True(t, StreamBackgroundURLs{}.valid())
	base := VideoStartRequest{}
	bad := []func(r *VideoStartRequest){
		func(r *VideoStartRequest) { r.Background.Preset = "neon" },
		func(r *VideoStartRequest) { r.DestinationIDs = []string{"d1"} },
		func(r *VideoStartRequest) { r.Background.BackgroundID = "bg1" },
		func(r *VideoStartRequest) { r.Channel = &ChannelChoice{ChannelID: "UC1"} },
		func(r *VideoStartRequest) { r.Channel = &ChannelChoice{Platform: "youtube", ChannelID: "UC/1"} },
		func(r *VideoStartRequest) { r.Channel, r.DestinationIDs, r.Target = channel, []string{"d1"}, &target },
		func(r *VideoStartRequest) { r.Channel, r.DestinationIDs = channel, []string{"a", "b", "c", "d"} },
		func(r *VideoStartRequest) { r.Channel, r.DestinationIDs = channel, []string{"a", "a"} },
	}
	for i, mutate := range bad {
		r := base
		mutate(&r)
		require.ErrorIs(t, r.validatePicture(), ErrBadRequest, i)
	}
}

func TestStreamMark(t *testing.T) {
	require.Equal(t, "AskStage.tv/show/abc123 @alex", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: "@alex"}))
	require.Equal(t, "AskStage.tv/show/abc123", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: "@"}))
	require.Equal(t, "AskStage.tv", streamMark("", nil))
	long := strings.Repeat("h", 30)
	require.Equal(t, "AskStage.tv @"+long, streamMark("abc123", &dbo4askstage.ShowChannel{Handle: long}))
	long = strings.Repeat("h", 33)
	require.Equal(t, "AskStage.tv @"+long, streamMark("abc123", &dbo4askstage.ShowChannel{Handle: long}), "48 runes fit")
	h := strings.Repeat("h", 23)
	require.Equal(t, "AskStage.tv/show/abc123 @"+h, streamMark("abc123", &dbo4askstage.ShowChannel{Handle: h}), "exactly 48 runes with the code")
	h = strings.Repeat("h", 24)
	require.Equal(t, "AskStage.tv @"+h, streamMark("abc123", &dbo4askstage.ShowChannel{Handle: h}), "49 with the code: the code goes first")
	require.Equal(t, "AskStage.tv/show/abc123", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: strings.Repeat("h", 40)}))
	require.Equal(t, "AskStage.tv", streamMark(strings.Repeat("c", 40), &dbo4askstage.ShowChannel{Handle: strings.Repeat("h", 40)}))
}

func TestValidateVertical(t *testing.T) {
	plain := &fakeStreamer{}
	caps := pictureStreamer{plain}
	other := StreamTarget{URL: "rtmp://c.example.test/live", Key: "v"}
	require.NoError(t, validateVertical(&target, nil, nil, plain))
	require.ErrorIs(t, validateVertical(nil, nil, &other, caps), ErrBadRequest)
	require.ErrorIs(t, validateVertical(&target, nil, &StreamTarget{}, caps), ErrBadRequest)
	require.ErrorIs(t, validateVertical(&target, nil, &target, caps), ErrBadRequest)
	require.ErrorIs(t, validateVertical(&target, &other, &other, caps), ErrBadRequest)
	require.ErrorIs(t, validateVertical(&target, nil, &other, plain), ErrRoomUnavailable)
	require.NoError(t, validateVertical(&target, nil, &other, caps))
}

// Saved destinations: the port resolves them after the role check; the
// stream gets both landscape targets, the portrait one, the background and
// the channel's mark; the show keeps IDs only.
func TestStartVideoShowWithChannel(t *testing.T) {
	v, ch := newPictureEnv(t)
	r := v.channelReq("d7Qa2m", "dB2", "dV3r9x")
	r.Vertical, r.Background = true, BackgroundChoice{BackgroundID: "bg_k2Pz"}
	p, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.True(t, p.Vertical)
	require.Empty(t, p.VerticalStatus)
	require.Equal(t, []ChannelGoLive{{UserID: organiser.UserID, SpaceID: string(v.show.SpaceID), ShowID: v.show.ShowID, Platform: "youtube",
		ChannelID: channel.ChannelID, DestinationIDs: []string{"d7Qa2m", "dB2", "dV3r9x"}, Background: r.Background}}, ch.calls)
	st := v.stream.starts[0]
	require.Equal(t, landA, st.Target)
	require.Equal(t, landB, *st.SecondTarget)
	require.Equal(t, portrait, *st.Vertical)
	require.Equal(t, bgURLs, st.Background)
	require.Equal(t, "AskStage.tv/show/"+v.code+" @alexlive", st.Mark)
	s := v.stored()
	require.Equal(t, &dbo4askstage.ShowChannel{Platform: "youtube", ChannelID: channel.ChannelID, Handle: "alexlive"}, s.Channel)
	require.True(t, s.Stream.Vertical)
	require.Equal(t, &dbo4askstage.StreamBackground{BackgroundID: "bg_k2Pz"}, s.Stream.Background)
	require.Equal(t, []string{"d7Qa2m", "dB2", "dV3r9x"}, s.Stream.DestinationIDs)
	require.Equal(t, &dbo4askstage.StreamBackgroundURLs{Landscape: bgURLs.Landscape, Portrait: bgURLs.Portrait}, s.Stream.BackgroundURLs)
	require.NotContains(t, raw(t, v.db, dal4askstage.NewShowKey(v.show)), "saved-")

	// A live retry without a destination touches nothing (L35): no key is
	// opened and the running stream is not restarted.
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.channelReq())
	require.NoError(t, err)
	require.Len(t, ch.calls, 1)
	require.Empty(t, ch.bgCalls)
	require.Len(t, v.stream.starts, 1)

	// A live retry with new choices restarts and keeps them (IDs only).
	ch.resolved.Landscape, ch.resolved.Portrait = ch.resolved.Landscape[:1], nil
	r2 := v.channelReq("d7Qa2m")
	r2.Background = BackgroundChoice{Preset: "honey-light"}
	_, err = v.f.StartVideoShow(t.Context(), organiser, r2)
	require.NoError(t, err)
	require.Nil(t, v.stream.starts[1].SecondTarget)
	require.Nil(t, v.stream.starts[1].Vertical)
	s = v.stored()
	require.False(t, s.Stream.Vertical)
	require.Equal(t, &dbo4askstage.StreamBackground{Preset: "honey-light"}, s.Stream.Background)
	require.Equal(t, []string{"d7Qa2m"}, s.Stream.DestinationIDs)
	require.NotNil(t, s.Stream.BackgroundURLs, "re-resolved URLs stored")

	// Another channel, a pasted key and no background choice: cleared.
	r3 := v.req()
	r3.Channel = &ChannelChoice{Platform: "youtube", ChannelID: "UCother"}
	_, err = v.f.StartVideoShow(t.Context(), organiser, r3)
	require.NoError(t, err)
	s = v.stored()
	require.Equal(t, "UCother", s.Channel.ChannelID)
	require.Empty(t, s.Channel.Handle, "another channel's handle is not kept")
	require.Nil(t, s.Stream.Background)
	require.Nil(t, s.Stream.DestinationIDs)
}

func TestStartVideoShowChannelRefusals(t *testing.T) {
	cases := map[string]struct {
		setup func(v *videoEnv, ch *fakeChannels, r *VideoStartRequest)
		want  error
	}{
		"vertical without portrait": {func(_ *videoEnv, ch *fakeChannels, r *VideoStartRequest) {
			ch.resolved.Portrait, r.Vertical = nil, true
		}, ErrVerticalDestinationMissing},
		"not linked":        {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolveErr = ErrChannelNotLinked }, ErrChannelNotLinked},
		"not found":         {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolveErr = ErrChannelNotFound }, ErrChannelNotFound},
		"unreadable":        {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolveErr = ErrStreamKeyUnreadable }, ErrStreamKeyUnreadable},
		"opaque port error": {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolveErr = errors.New("key=secret") }, ErrRoomUnavailable},
		"no port":           {func(v *videoEnv, _ *fakeChannels, _ *VideoStartRequest) { v.f.streamChannels = nil }, ErrRoomUnavailable},
		"three landscape": {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) {
			ch.resolved.Landscape = []StreamTarget{landA, landB, landA}
		}, ErrRoomUnavailable},
		"bad background": {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) {
			ch.resolved.Background.Landscape = "http://x"
		}, ErrRoomUnavailable},
		"no landscape": {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolved.Landscape = nil }, ErrRoomUnavailable},
		"bad request":  {func(_ *videoEnv, _ *fakeChannels, r *VideoStartRequest) { r.DestinationIDs = []string{"a b"} }, ErrBadRequest},
		"missing show": {func(v *videoEnv, _ *fakeChannels, r *VideoStartRequest) { r.ShowID = "sh_bbbbbbbbbbbbbbbbbbbb" }, ErrShowNotFound},
		"no vertical cap": {func(v *videoEnv, _ *fakeChannels, r *VideoStartRequest) {
			v.f.streamer = simulcastStreamer{v.stream}
			r.Vertical = true
		}, ErrRoomUnavailable},
		"forbidden":   {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) { ch.resolveErr = ErrChannelForbidden }, ErrChannelForbidden},
		"no streamer": {func(v *videoEnv, _ *fakeChannels, _ *VideoStartRequest) { v.f.streamer = nil }, ErrRoomUnavailable},
		"duplicate resolved": {func(_ *videoEnv, ch *fakeChannels, _ *VideoStartRequest) {
			ch.resolved.Landscape = []StreamTarget{landA, landA}
		}, ErrBadRequest},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			v, ch := newPictureEnv(t)
			r := v.channelReq("d7Qa2m")
			c.setup(v, ch, &r)
			_, err := v.f.StartVideoShow(t.Context(), organiser, r)
			require.ErrorIs(t, err, c.want)
			require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State, "the show did not go live")
		})
	}
}

// Every refusal the go-live can answer comes before a key is opened.
func TestStartVideoShowRefusesBeforeOpeningKeys(t *testing.T) {
	cases := map[string]func(v *videoEnv, r *VideoStartRequest){
		"outside the window": func(v *videoEnv, _ *VideoStartRequest) { v.clock.t = v.clock.t.Add(-24 * time.Hour) },
		"ended": func(v *videoEnv, _ *VideoStartRequest) {
			s := v.stored()
			s.State = dbo4askstage.ShowStateEnded
			v.setRecord(dal4askstage.NewShowKey(v.show), s)
		},
		"not pilot":   func(v *videoEnv, _ *VideoStartRequest) { v.f.unpaidVideoSpaces = nil },
		"no calendar": func(v *videoEnv, _ *VideoStartRequest) { v.f.showEntries = nil },
		"no room":     func(v *videoEnv, _ *VideoStartRequest) { v.f.showRoom = nil },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			v, ch := newPictureEnv(t)
			r := v.channelReq("d7Qa2m")
			setup(v, &r)
			_, err := v.f.StartVideoShow(t.Context(), organiser, r)
			require.Error(t, err)
			require.Empty(t, ch.calls, "no key was opened")
		})
	}
	v := newDemoEnv(t)
	v.openDemo(t)
	ch := &fakeChannels{resolved: ResolvedChannelStream{Landscape: []StreamTarget{landA}}}
	v.f.streamChannels, v.f.streamer = ch, pictureStreamer{v.stream}
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d1", "d2"))
	require.ErrorIs(t, err, ErrBadRequest)
	require.Empty(t, ch.calls)
}

// A channel without destinations goes live without streaming (L35) and
// keeps the stored handle when the port names none; a pasted target with a
// channel takes the channel's background only.
func TestStartVideoShowChannelWithoutSavedDestinations(t *testing.T) {
	v, ch := newPictureEnv(t)
	ch.resolved.Handle = ""
	r := v.channelReq()
	r.Vertical = true
	p, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, dbo4askstage.StreamModeNone, p.StreamMode)
	require.Empty(t, v.stream.starts)
	require.Equal(t, "studio_q", v.stored().Channel.Handle, "the show's own handle")
	require.Empty(t, ch.calls, "no key is opened: ResolveBackground only")
	require.Len(t, ch.bgCalls, 1)

	v, ch = newPictureEnv(t)
	r = v.channelReq()
	r.Target, r.Background = &target, BackgroundChoice{BackgroundID: "bg_k2Pz"}
	_, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Empty(t, ch.calls)
	require.Equal(t, []BackgroundChoice{{BackgroundID: "bg_k2Pz"}}, ch.bgCalls)
	require.Equal(t, target, v.stream.starts[0].Target)
	require.Nil(t, v.stream.starts[0].Vertical, "not asked")
	require.Equal(t, bgURLs, v.stream.starts[0].Background)
	require.Nil(t, v.stored().Stream.DestinationIDs)

	for in, want := range map[error]error{ErrChannelNotLinked: ErrChannelNotLinked, errors.New("x"): ErrRoomUnavailable} {
		v, ch = newPictureEnv(t)
		ch.bgErr = in
		_, err = v.f.StartVideoShow(t.Context(), organiser, v.channelReq())
		require.ErrorIs(t, err, want)
	}
	v, ch = newPictureEnv(t)
	ch.bg.Portrait = "http://plain"
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.channelReq())
	require.ErrorIs(t, err, ErrRoomUnavailable)
}

// Without a channel a preset's URLs are local and the choice is stored; a
// pasted portrait destination streams vertical.
func TestStartVideoShowPastedVertical(t *testing.T) {
	v, _ := newPictureEnv(t)
	r := v.req()
	r.Vertical, r.VerticalTarget, r.Background = true, &portrait, BackgroundChoice{Preset: "coral-calm"}
	_, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	st := v.stream.starts[0]
	require.Equal(t, presetURLs("coral-calm"), st.Background)
	require.Equal(t, portrait, *st.Vertical)
	require.Equal(t, &dbo4askstage.StreamBackground{Preset: "coral-calm"}, v.stored().Stream.Background)

	v, _ = newPictureEnv(t)
	r = v.req()
	r.Vertical = true
	_, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrVerticalDestinationMissing)
}

// A portrait failure leaves the show and its landscape stream live: it is
// recorded once, answered, and cleared by a later good start.
func TestStartVideoShowVerticalFailure(t *testing.T) {
	v, _ := newPictureEnv(t)
	v.stream.err = ErrVerticalStreamFailed
	r := v.channelReq("d7Qa2m", "dV3r9x")
	r.Vertical = true
	p, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, dbo4askstage.VerticalStatusFailed, p.VerticalStatus)
	s := v.stored()
	require.Equal(t, dbo4askstage.VerticalStatusFailed, s.Stream.VerticalStatus)
	require.Equal(t, v.clock.now(), *s.Stream.VerticalFailedAt)
	require.Zero(t, v.stream.stops)
	board, err := v.f.HostBoardByCode(t.Context(), organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, dbo4askstage.VerticalStatusFailed, board.VerticalStatus)
	at := *s.Stream.VerticalFailedAt

	v.clock.tick()
	p, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, at, *p.VerticalFailedAt, "the first failure's time is kept")

	v.stream.err = nil
	p, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Empty(t, p.VerticalStatus)
	require.Empty(t, v.stored().Stream.VerticalStatus)

	// A good start with no failure on record writes nothing more.
	_, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)

	// A restart without vertical clears a stale notice.
	v.stream.err = ErrVerticalStreamFailed
	_, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	v.stream.err = nil
	p, err = v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d7Qa2m"))
	require.NoError(t, err)
	require.Empty(t, p.VerticalStatus)
	require.Empty(t, v.stored().Stream.VerticalStatus)
}

// Only the bare sentinel is a portrait-only failure; joined, it fails.
func TestStartVideoShowJoinedVerticalErrorFails(t *testing.T) {
	v, _ := newPictureEnv(t)
	v.stream.err = errors.Join(errFault, ErrVerticalStreamFailed)
	r := v.channelReq("d7Qa2m", "dV3r9x")
	r.Vertical = true
	_, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrStreamFailed)
}

// When the outcome cannot be recorded, landscape is still live: success,
// with the failure answered (and logged).
func TestStartVideoShowVerticalRecordFails(t *testing.T) {
	count := func(failAt int) (*PlannedShow, int, error) {
		v, _ := newPictureEnv(t)
		v.stream.err = ErrVerticalStreamFailed
		db := &faultyDB{inner: v.db, failAt: failAt}
		v.f.db = db
		r := v.channelReq("d7Qa2m", "dV3r9x")
		r.Vertical = true
		p, err := v.f.StartVideoShow(t.Context(), organiser, r)
		return p, db.ops, err
	}
	_, ops, _ := count(0)
	p, _, err := count(ops)
	require.NoError(t, err, "the last write is the vertical record's")
	require.Equal(t, dbo4askstage.VerticalStatusFailed, p.VerticalStatus)
}

func TestRecordVerticalSkipsAShowNoLongerLive(t *testing.T) {
	v, _ := newPictureEnv(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, err)
	s := v.stored()
	ended := *s
	ended.State = dbo4askstage.ShowStateEnded
	v.setRecord(dal4askstage.NewShowKey(v.show), &ended)
	at, err := v.f.recordVertical(t.Context(), v.show, s, true)
	require.NoError(t, err)
	require.Nil(t, at)
	_, err = v.f.recordVertical(t.Context(), dal4askstage.ShowRef{SpaceID: v.show.SpaceID, ShowID: "sh_bbbbbbbbbbbbbbbbbbbb"}, s, true)
	require.ErrorIs(t, err, ErrShowNotFound)
}

func TestStartVideoShowDemoRefusesVertical(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	v.f.streamer = pictureStreamer{v.stream}
	r := v.req()
	r.Vertical, r.VerticalTarget = true, &portrait
	_, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrBadRequest)
}

// With room member access the role check runs before the port is asked.
func TestStartVideoShowChannelConfiguredAuthority(t *testing.T) {
	for _, owner := range []bool{true, false} {
		v, ch := newPictureEnv(t)
		prohibitLegacyMember(v.f)
		v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
			return RoomMemberAccess{Member: true, ContactID: "c1", Owner: owner}, nil
		})
		_, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d7Qa2m"))
		if owner {
			require.NoError(t, err)
			require.Len(t, ch.calls, 1)
		} else {
			require.ErrorIs(t, err, ErrShowNotFound)
			require.Empty(t, ch.calls)
		}
	}
}

// Sync: a portrait failure is recorded and answered as handled; landscape
// is never stopped.
func TestVideoSyncVerticalFailure(t *testing.T) {
	v, _ := newPictureEnv(t)
	r := v.channelReq("d7Qa2m", "dV3r9x")
	r.Vertical = true
	_, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	v.f.videoSynchronizer = videoSyncFunc(func(context.Context, dal4askstage.ShowRef, string) error { return ErrVerticalStreamFailed })
	require.NoError(t, v.f.SyncVideoStream(t.Context(), v.show))
	require.Equal(t, dbo4askstage.VerticalStatusFailed, v.stored().Stream.VerticalStatus)
	require.Zero(t, v.stream.stops)
}

// A show that never asked for vertical gets no portrait-only pass.
func TestVideoSyncVerticalSentinelWithoutVertical(t *testing.T) {
	v, _ := newPictureEnv(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d7Qa2m"))
	require.NoError(t, err)
	v.f.videoSynchronizer = videoSyncFunc(func(context.Context, dal4askstage.ShowRef, string) error { return ErrVerticalStreamFailed })
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrVerticalStreamFailed)
	require.Empty(t, v.stored().Stream.VerticalStatus)
}

type verticalTestDriver struct{ *coordinatorDriver }

func (verticalTestDriver) ValidateSimulcast(_, _ StreamTarget) error { return nil }
func (verticalTestDriver) ValidateVertical(_, _ StreamTarget) error  { return nil }

// The coordinator passes only the portrait failure through, keeps the
// stream running and never stops it.
func TestStreamCoordinatorVertical(t *testing.T) {
	x, d := newCoordinator(t)
	ctx := t.Context()
	v := coordinatorVideo()
	v.Vertical = &StreamTarget{URL: "rtmp://portrait.test/live", Key: "private-portrait"}
	require.ErrorIs(t, x.ValidateVertical(v.Target, *v.Vertical), ErrRoomUnavailable)
	require.ErrorIs(t, x.StartStream(ctx, testShow, v), ErrRoomUnavailable)
	x.driver = verticalTestDriver{d}
	require.NoError(t, x.ValidateVertical(v.Target, *v.Vertical))
	d.startErr = errors.Join(errors.New("portrait key=secret"), ErrVerticalStreamFailed)
	err := x.StartStream(ctx, testShow, v)
	require.ErrorIs(t, err, ErrStreamOperation, "joined: an ordinary failure, stopped")
	require.NotContains(t, err.Error(), "secret")
	require.Equal(t, 1, d.stop)
	d.startErr = ErrVerticalStreamFailed
	require.Equal(t, ErrVerticalStreamFailed, x.StartStream(ctx, testShow, v))
	require.Equal(t, 1, d.stop)
	require.Equal(t, StreamRunning, x.Snapshot().Obligations[0].State)
	d.syncErr = ErrVerticalStreamFailed
	require.Equal(t, ErrVerticalStreamFailed, x.SyncStream(ctx, testShow, "mark"))
	require.Equal(t, 1, d.stop)
	// Without a portrait destination the sentinel is an ordinary failure, on
	// start and on a later sync.
	d.startErr = nil
	require.NoError(t, x.StartStream(ctx, testShow, coordinatorVideo()))
	require.ErrorIs(t, x.SyncStream(ctx, testShow, "mark"), ErrStreamOperation)
	require.Equal(t, 2, d.stop)
	d.startErr = ErrVerticalStreamFailed
	require.ErrorIs(t, x.StartStream(ctx, testShow, coordinatorVideo()), ErrStreamOperation)
	x.setVertical(dal4askstage.ShowRef{SpaceID: "none", ShowID: "none"}, true) // no entry: no effect
}

func TestShowUpdatesOnAShowWithoutStream(t *testing.T) {
	s := &dbo4askstage.ShowDbo{}
	p := &goLivePicture{vertical: &portrait}
	require.Len(t, p.showUpdates(s), 1)
	require.True(t, s.Stream.Vertical)
	require.Nil(t, (&goLivePicture{keep: true}).showUpdates(s))
}

func TestStartVideoShowInvalidPastedVertical(t *testing.T) {
	v, _ := newPictureEnv(t)
	r := v.req()
	r.Vertical, r.VerticalTarget = true, &StreamTarget{URL: "https://x", Key: "k"}
	_, err := v.f.StartVideoShow(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrBadRequest)
}

// A fault writing a live retry's new choice is returned.
func TestStartVideoShowLiveRetryWriteFault(t *testing.T) {
	faults := 0
	for n := 1; ; n++ {
		v, _ := newPictureEnv(t)
		_, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d7Qa2m"))
		require.NoError(t, err)
		db := &faultyDB{inner: v.db, failAt: n}
		v.f.db = db
		r := v.channelReq("d7Qa2m")
		r.Background = BackgroundChoice{Preset: "honey-light"}
		_, err = v.f.StartVideoShow(t.Context(), organiser, r)
		if db.ops < n {
			break
		}
		if errors.Is(err, errFault) {
			faults++
		}
	}
	require.Positive(t, faults)
}

// A show live without a stream stays so: a retry with saved destinations
// opens no key, stores nothing and streams nothing (L35).
func TestStartVideoShowLiveNoneModeIgnoresDestinations(t *testing.T) {
	v, ch := newPictureEnv(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq())
	require.NoError(t, err)
	p, err := v.f.StartVideoShow(t.Context(), organiser, v.channelReq("d7Qa2m"))
	require.NoError(t, err)
	require.Equal(t, dbo4askstage.StreamModeNone, p.StreamMode)
	require.Empty(t, ch.calls)
	require.Empty(t, v.stream.starts)
	require.Nil(t, v.stored().Stream.DestinationIDs)
}

// After a restart the coordinator has lost the vertical flag; the stored
// show restores it, so a bare portrait failure never stops landscape.
func TestVideoSyncRestoresVerticalFromStoredShow(t *testing.T) {
	for _, worker := range []bool{false, true} {
		v, _ := newPictureEnv(t)
		x, d := newCoordinator(t)
		x.driver = verticalTestDriver{d}
		v.f.streamer, v.f.videoSynchronizer = x, x
		r := v.channelReq("d7Qa2m", "dV3r9x")
		r.Vertical = true
		_, err := v.f.StartVideoShow(t.Context(), organiser, r)
		require.NoError(t, err)
		x.setVertical(v.show, false) // as rebuilt after a restart
		d.syncErr = ErrVerticalStreamFailed
		if worker {
			x.mu.Lock()
			entry := x.entries[v.show]
			x.mu.Unlock()
			require.NoError(t, v.f.syncVideoStream(t.Context(), v.show, x, &streamWork{entry: entry}))
		} else {
			require.NoError(t, v.f.SyncVideoStream(t.Context(), v.show))
		}
		require.Zero(t, d.stop)
		require.Equal(t, dbo4askstage.VerticalStatusFailed, v.stored().Stream.VerticalStatus)
	}
}
