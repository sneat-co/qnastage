package api4amastage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	a "github.com/sneat-co/amastage/backend/purchase4amastage"
)

// youtubeAPI answers videos.list for one video with a fixed live record.
type youtubeAPI struct {
	channel    string
	start, end time.Time
}

func (y *youtubeAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "www.googleapis.com" || r.URL.Path != "/youtube/v3/videos" {
		return nil, fmt.Errorf("unexpected %s", r.URL)
	}
	body := fmt.Sprintf(`{"items":[{"id":%q,"snippet":{"channelId":%q},"liveStreamingDetails":{"scheduledStartTime":%q,"actualStartTime":%q,"actualEndTime":%q}}]}`,
		r.URL.Query().Get("id"), y.channel, y.start.Format(time.RFC3339), y.start.Format(time.RFC3339), y.end.Format(time.RFC3339))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

const goLiveChannel = "UCabcdefghijklmnopqrstuv"

// goLiveAndEnd goes live on one saved destination (what production stores:
// stream.mode rtmp and stream.destinationIDs, no provider stream ID or
// destinations), sets the host's watch link, ends after 30 minutes and
// returns the ended show.
func goLiveAndEnd(t *testing.T) (*env, string, *dbo4amastage.ShowDbo) {
	t.Helper()
	e, ports, _, id := channelsEnv(t)
	ports.clock = e.clock // End stops the stream on the test clock
	e.must(http.MethodPost, PathStartVideoShow, uidOwner,
		fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","channelID":%q},"destinationIDs":["d7Qa2m"]}`, spaceID, id, goLiveChannel))
	require.Len(t, ports.starts, 1)
	live := e.storedShow(id)
	require.Nil(t, live.Stream.ProviderStreamID, "go-live stores no provider stream ID")
	require.Empty(t, live.Stream.Destinations, "go-live stores no destinations")
	e.must(http.MethodPost, PathSetStreamWatch, uidOwner, `{"code":"`+live.Code+`","requestID":"rq-w1","watch":[{"platform":"youtube","videoID":"dQw4w9WgXcQ"}]}`)
	e.clock.t = e.clock.t.Add(30 * time.Minute)
	e.must(http.MethodPost, PathEndShow, uidOwner, fmt.Sprintf(`{"code":%q}`, live.Code))
	ended := e.storedShow(id)
	require.NotNil(t, ended.EndedAt)
	return e, id, ended
}

// decide runs the sweep's two steps on one show: project YouTube's record,
// then decide delivery from the projection.
func decide(t *testing.T, e *env, id string, yt *youtubeAPI) (bool, error) {
	t.Helper()
	ctx, ref := t.Context(), dal4amastage.ShowRef{SpaceID: spaceID, ShowID: id}
	read := a.YouTubeFinalDestinations{Transport: yt}.Reader()
	projected := read.Project(ctx, e.db, ref)
	var got bool
	err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		got, err = (a.RecordedShowEvidence{Now: e.clock.now, MaxAudienceAge: time.Hour, VerifyFinalMeasurement: read.VerifyFinalMeasurement}).Delivered(ctx, tx, ref)
		return err
	})
	if projected != nil {
		return got, projected
	}
	return got, err
}

// From a real go-live through the host's watch link and End to the D12
// confirmation from YouTube's own record (L72).
func TestGoLiveOnASavedDestinationIsConfirmedByYouTube(t *testing.T) {
	e, id, ended := goLiveAndEnd(t)
	got, err := decide(t, e, id, &youtubeAPI{channel: goLiveChannel, start: ended.LiveAt.Add(-time.Minute).Truncate(time.Second), end: ended.EndedAt.Add(time.Minute).Truncate(time.Second)})
	require.NoError(t, err)
	require.True(t, got, "YouTube recorded the whole show: delivered")
	measured := e.storedShow(id).Stream
	require.Equal(t, "complete", measured.Measurement)
	require.Len(t, measured.Intervals, 1)
	require.True(t, measured.Intervals[0].Start.Equal(*ended.LiveAt))
	require.True(t, measured.Intervals[0].Stop.Equal(*ended.EndedAt))
}

// The D12 threshold through the whole flow, each on a fresh show: exactly
// ten recorded minutes is delivered; nine stays pending for the operator,
// with no measurement recorded, and never refunds on its own.
func TestGoLiveYouTubeThresholdIsExact(t *testing.T) {
	for minutes, delivered := range map[int]bool{10: true, 9: false} {
		t.Run(fmt.Sprint(minutes), func(t *testing.T) {
			e, id, ended := goLiveAndEnd(t)
			start := ended.LiveAt.Truncate(time.Second).Add(time.Second)
			got, err := decide(t, e, id, &youtubeAPI{channel: goLiveChannel, start: start, end: start.Add(time.Duration(minutes) * time.Minute)})
			if delivered {
				require.NoError(t, err)
				require.True(t, got)
				return
			}
			require.ErrorIs(t, err, a.ErrShowEvidencePending)
			require.False(t, got)
			stream := e.storedShow(id).Stream
			require.Empty(t, stream.Measurement, "nothing projected")
			require.Empty(t, stream.Intervals)
		})
	}
}
