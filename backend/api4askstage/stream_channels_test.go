// Copyright 2026 Sneat.app

package api4askstage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

type apiChannels struct {
	resolved   facade4askstage.ResolvedChannelStream
	resolveErr error
	listErr    error
	got        []facade4askstage.ChannelGoLive
	bgCalls    int
}

func (c *apiChannels) ResolveBackground(context.Context, string, string, string, string, facade4askstage.BackgroundChoice) (facade4askstage.StreamBackgroundURLs, error) {
	c.bgCalls++
	return c.resolved.Background, c.resolveErr
}

// verticalPorts is videoStartPorts with simulcast and vertical support.
type verticalPorts struct{ *videoStartPorts }

func (verticalPorts) ValidateSimulcast(_, _ facade4askstage.StreamTarget) error { return nil }
func (verticalPorts) ValidateVertical(_, _ facade4askstage.StreamTarget) error  { return nil }

func (c *apiChannels) SpaceChannels(context.Context, string, string) ([]facade4askstage.StreamChannel, error) {
	return []facade4askstage.StreamChannel{{Platform: "youtube", ChannelID: "UCa1", Title: "Alex Live",
		Destinations: []facade4askstage.SavedDestination{{ID: "d7Qa2m", Orientation: "landscape", KeyLast4: "x7Qa", Platform: "youtube"}}}}, c.listErr
}

func (c *apiChannels) ResolveGoLive(_ context.Context, r facade4askstage.ChannelGoLive) (facade4askstage.ResolvedChannelStream, error) {
	c.got = append(c.got, r)
	return c.resolved, c.resolveErr
}

func channelsEnv(t *testing.T) (*env, *videoStartPorts, *apiChannels, string) {
	t.Helper()
	e, ports, opts, id, _ := videoStartEnv(t)
	ch := &apiChannels{resolved: facade4askstage.ResolvedChannelStream{
		Landscape: []facade4askstage.StreamTarget{{URL: "rtmps://saved.invalid/live", Key: "synthetic-saved-key"}}, Handle: "alexlive"}}
	opts.StreamChannels = ch
	opts.Streamer = verticalPorts{ports}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	return e, ports, ch, id
}

func TestStreamChannelsHTTP(t *testing.T) {
	e, _, ch, _ := channelsEnv(t)
	w := e.must(http.MethodGet, PathStreamChannels+"?spaceID="+string(spaceID), uidOwner, "")
	var a facade4askstage.StreamChannelsAnswer
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
	require.Equal(t, "x7Qa", a.Channels[0].Destinations[0].KeyLast4)
	require.Len(t, a.Presets, 8)
	require.Equal(t, http.StatusNotFound, e.do(http.MethodGet, PathStreamChannels+"?spaceID="+string(spaceID), uidViewerA, "").Code)
	ch.listErr = errors.New("synthetic-secret provider text")
	w = e.do(http.MethodGet, PathStreamChannels+"?spaceID="+string(spaceID), uidOwner, "")
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "synthetic-secret")
}

func TestVideoStartHTTPWithChannel(t *testing.T) {
	body := func(id, extra string) string {
		return fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","channelID":"UCa1"},"destinationIDs":["d7Qa2m"]%s}`, spaceID, id, extra)
	}
	for _, tc := range []struct {
		name, extra, code string
		err               error
		status            int
	}{
		{name: "not linked", err: facade4askstage.ErrChannelNotLinked, status: 409, code: "channel_not_linked"},
		{name: "not found", err: facade4askstage.ErrChannelNotFound, status: 404, code: "channel_not_found"},
		{name: "unreadable", err: facade4askstage.ErrStreamKeyUnreadable, status: 409, code: "stream_key_unreadable"},
		{name: "forbidden", err: facade4askstage.ErrChannelForbidden, status: 403, code: "channel_forbidden"},
		{name: "no portrait", extra: `,"vertical":true`, status: 400, code: "vertical_destination_missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ports, ch, id := channelsEnv(t)
			ch.resolveErr = tc.err
			w := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body(id, tc.extra))
			require.Equal(t, tc.status, w.Code)
			require.Contains(t, w.Body.String(), `"code":"`+tc.code+`"`)
			require.Empty(t, ports.starts)
		})
	}
	e, ports, ch, id := channelsEnv(t)
	w := e.must(http.MethodPost, PathStartVideoShow, uidOwner, body(id, `,"background":{"preset":"honey-light"}`))
	require.NotContains(t, w.Body.String(), "synthetic-saved")
	require.Equal(t, "honey-light", ch.got[0].Background.Preset)
	require.Zero(t, ch.bgCalls)
	require.Len(t, ports.starts, 1)
	stored := e.storedShow(id)
	require.Equal(t, []string{"d7Qa2m"}, stored.Stream.DestinationIDs)
	require.Equal(t, "UCa1", stored.Channel.ChannelID)
	require.False(t, strings.Contains(fmt.Sprint(stored), "synthetic-saved"))
}

func TestLinkLimitAnswer(t *testing.T) {
	require.Equal(t, "limit_reached", classify(facade4askstage.ErrTooManySpaceChannels).Code)
}

// streamChannelsScenario pins the go-live picker and a channel go-live.
func streamChannelsScenario(t *testing.T) []recorded {
	e, _, ch, id := channelsEnv(t)
	list := e.must(http.MethodGet, PathStreamChannels+"?spaceID="+string(spaceID), uidOwner, "")
	start := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","channelID":"UCa1"},"destinationIDs":["d7Qa2m"],"background":{"preset":"honey-light"}}`, spaceID, id)
	ch.resolveErr = facade4askstage.ErrChannelNotLinked
	refused := e.do(http.MethodPost, PathStartVideoShow, uidOwner, start)
	ch.resolveErr = nil
	started := e.must(http.MethodPost, PathStartVideoShow, uidOwner, start)
	// The vertical feed failed while landscape is live: the answer says so.
	v, ports, ch2, id2 := channelsEnv(t)
	ch2.resolved.Portrait = &facade4askstage.StreamTarget{URL: "rtmps://portrait.invalid/live", Key: "synthetic-portrait-key"}
	ports.startErr = facade4askstage.ErrVerticalStreamFailed
	vertical := v.must(http.MethodPost, PathStartVideoShow, uidOwner, fmt.Sprintf(
		`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","channelID":"UCa1"},"destinationIDs":["d7Qa2m","dV3r9x"],"vertical":true}`, spaceID, id2))
	return []recorded{{"stream_channels", list}, {"error_channel_not_linked", refused}, {"start_video_show_channel", started},
		{"start_video_show_vertical_failed", vertical}}
}
