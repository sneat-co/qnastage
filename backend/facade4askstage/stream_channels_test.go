// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"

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
	ch := &fakeChannels{resolved: ResolvedChannelStream{Landscape: []StreamTarget{landA, landB}, Portrait: &portrait, Background: bgURLs, Handle: "@alexlive"}}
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
	ch.channels = []StreamChannel{{Platform: "youtube", ChannelID: channel.ChannelID, Title: "Alex Live"}}
	a, err = v.f.SpaceStreamChannels(ctx, organiser, v.show.SpaceID)
	require.NoError(t, err)
	require.Equal(t, []StreamChannel{{Platform: "youtube", ChannelID: channel.ChannelID, Title: "Alex Live",
		Destinations: []SavedDestination{}, Backgrounds: []BackgroundOption{}, Presets: []BackgroundOption{}}}, a.Channels)
	for in, want := range map[error]error{ErrChannelNotLinked: ErrChannelNotLinked, context.DeadlineExceeded: ErrTryAgain, errors.New("key=secret"): ErrRoomUnavailable} {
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
	require.Equal(t, "AskStage.tv/abc123 @alex", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: "@alex"}))
	require.Equal(t, "AskStage.tv/abc123", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: "@"}))
	require.Equal(t, "AskStage.tv", streamMark("", nil))
	long := strings.Repeat("h", 25)
	require.Equal(t, "AskStage.tv @"+long, streamMark("abc123", &dbo4askstage.ShowChannel{Handle: long}))
	require.Equal(t, "AskStage.tv/abc123", streamMark("abc123", &dbo4askstage.ShowChannel{Handle: strings.Repeat("h", 30)}))
	require.Equal(t, "AskStage.tv", streamMark(strings.Repeat("c", 40), &dbo4askstage.ShowChannel{Handle: strings.Repeat("h", 30)}))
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
	require.Equal(t, "AskStage.tv/"+v.code+" @alexlive", st.Mark)
	s := v.stored()
	require.Equal(t, &dbo4askstage.ShowChannel{Platform: "youtube", ChannelID: channel.ChannelID, Handle: "alexlive"}, s.Channel)
	require.True(t, s.Stream.Vertical)
	require.Equal(t, &dbo4askstage.StreamBackground{BackgroundID: "bg_k2Pz"}, s.Stream.Background)
	require.Equal(t, []string{"d7Qa2m", "dB2", "dV3r9x"}, s.Stream.DestinationIDs)
	require.NotContains(t, raw(t, v.db, dal4askstage.NewShowKey(v.show)), "saved-")

	// The retry names the channel only: the stored picture is re-resolved.
	ch.resolved.Landscape = ch.resolved.Landscape[:1]
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.channelReq())
	require.NoError(t, err)
	require.Equal(t, []string{"d7Qa2m", "dB2", "dV3r9x"}, ch.calls[1].DestinationIDs)
	require.Equal(t, r.Background, ch.calls[1].Background)
	require.Nil(t, v.stream.starts[1].SecondTarget)
	require.NotNil(t, v.stream.starts[1].Vertical)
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
	require.Equal(t, "studio_q", v.stored().Channel.Handle)
	require.Nil(t, ch.calls[0].DestinationIDs)

	v, ch = newPictureEnv(t)
	r = v.channelReq()
	r.Target = &target
	_, err = v.f.StartVideoShow(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, target, v.stream.starts[0].Target)
	require.Nil(t, v.stream.starts[0].Vertical, "not asked: the portrait one is dropped")
	require.Equal(t, bgURLs, v.stream.starts[0].Background)
	require.Nil(t, v.stored().Stream.DestinationIDs)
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
}

func TestStartVideoShowVerticalRecordFails(t *testing.T) {
	count := func(failAt int) (*videoEnv, error) {
		v, _ := newPictureEnv(t)
		v.stream.err = ErrVerticalStreamFailed
		db := &faultyDB{inner: v.db, failAt: failAt}
		v.f.db = db
		r := v.channelReq("d7Qa2m", "dV3r9x")
		r.Vertical = true
		_, err := v.f.StartVideoShow(t.Context(), organiser, r)
		if failAt == 0 {
			return v, errors.New(strings.Repeat(".", db.ops))
		}
		return v, err
	}
	_, ops := count(0)
	_, err := count(len(ops.Error()))
	require.ErrorIs(t, err, errFault, "the last write is the vertical record's")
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
	require.Equal(t, ErrVerticalStreamFailed, err, "opaque: the driver's text is dropped")
	require.Zero(t, d.stop)
	require.Equal(t, StreamRunning, x.Snapshot().Obligations[0].State)
	d.syncErr = ErrVerticalStreamFailed
	require.Equal(t, ErrVerticalStreamFailed, x.SyncStream(ctx, testShow, "mark"))
	require.Zero(t, d.stop)
	// Without a portrait destination the sentinel is an ordinary failure.
	d.startErr = ErrVerticalStreamFailed
	require.ErrorIs(t, x.StartStream(ctx, testShow, coordinatorVideo()), ErrStreamOperation)
}
