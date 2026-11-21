package api4askstage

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

	"github.com/sneat-co/askstage/backend/dal4askstage"
	a "github.com/sneat-co/askstage/backend/purchase4askstage"
)

// youtubeAPI answers videos.list for one video with a fixed live record.
type youtubeAPI struct {
	channel    string
	start, end time.Time
	calls      int
}

func (y *youtubeAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	y.calls++
	if r.URL.Host != "www.googleapis.com" || r.URL.Path != "/youtube/v3/videos" {
		return nil, fmt.Errorf("unexpected %s", r.URL)
	}
	body := fmt.Sprintf(`{"items":[{"id":%q,"snippet":{"channelId":%q},"liveStreamingDetails":{"scheduledStartTime":%q,"actualStartTime":%q,"actualEndTime":%q}}]}`,
		r.URL.Query().Get("id"), y.channel, y.start.Format(time.RFC3339), y.start.Format(time.RFC3339), y.end.Format(time.RFC3339))
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// From a real go-live on one saved destination (what production stores:
// stream.mode rtmp and stream.destinationIDs, no provider stream ID or
// destinations), through the host's watch link and End, to the D12
// confirmation from YouTube's own record (L72).
func TestGoLiveOnASavedDestinationIsConfirmedByYouTube(t *testing.T) {
	const channel = "UCabcdefghijklmnopqrstuv"
	e, ports, _, id := channelsEnv(t)
	ports.clock = e.clock // End stops the stream on the test clock
	e.must(http.MethodPost, PathStartVideoShow, uidOwner,
		fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","channelID":%q},"destinationIDs":["d7Qa2m"]}`, spaceID, id, channel))
	require.Len(t, ports.starts, 1)
	live := e.storedShow(id)
	require.Nil(t, live.Stream.ProviderStreamID, "go-live stores no provider stream ID")
	require.Empty(t, live.Stream.Destinations, "go-live stores no destinations")
	e.must(http.MethodPost, PathSetStreamWatch, uidOwner, `{"code":"`+live.Code+`","requestID":"rq-w1","watch":[{"platform":"youtube","videoID":"dQw4w9WgXcQ"}]}`)
	e.clock.t = e.clock.t.Add(30 * time.Minute)
	e.must(http.MethodPost, PathEndShow, uidOwner, fmt.Sprintf(`{"code":%q}`, live.Code))
	ended := e.storedShow(id)
	require.NotNil(t, ended.EndedAt)

	ctx, ref := t.Context(), dal4askstage.ShowRef{SpaceID: spaceID, ShowID: id}
	yt := &youtubeAPI{channel: channel, start: ended.LiveAt.Add(-time.Minute).Truncate(time.Second), end: ended.EndedAt.Add(time.Minute).Truncate(time.Second)}
	read := a.YouTubeFinalDestinations{Transport: yt}.Reader()
	delivered := func() (bool, error) {
		if err := read.Project(ctx, e.db, ref); err != nil {
			return false, err
		}
		var got bool
		err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			got, err = (a.RecordedShowEvidence{Now: e.clock.now, MaxAudienceAge: time.Hour, VerifyFinalMeasurement: read.VerifyFinalMeasurement}).Delivered(ctx, tx, ref)
			return err
		})
		return got, err
	}
	got, err := delivered()
	require.NoError(t, err)
	require.True(t, got, "YouTube recorded the whole show: delivered")
	measured := e.storedShow(id).Stream
	require.Equal(t, "complete", measured.Measurement)
	require.Len(t, measured.Intervals, 1)
	require.True(t, measured.Intervals[0].Start.Equal(*ended.LiveAt))
	require.True(t, measured.Intervals[0].Stop.Equal(*ended.EndedAt))

	// A broadcast YouTube recorded for under ten minutes never refunds on
	// its own: the show stays pending for the operator.
	yt.start, yt.end = ended.LiveAt.Truncate(time.Second).Add(time.Minute), ended.LiveAt.Truncate(time.Second).Add(9*time.Minute)
	_, err = delivered()
	require.ErrorIs(t, err, a.ErrShowEvidencePending)
}
