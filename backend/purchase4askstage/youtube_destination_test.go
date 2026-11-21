package purchase4askstage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

type youtubeVideos struct {
	status int
	body   string
	err    error
	calls  []*http.Request
}

func (y *youtubeVideos) RoundTrip(r *http.Request) (*http.Response, error) {
	y.calls = append(y.calls, r)
	if y.err != nil {
		return nil, y.err
	}
	return &http.Response{StatusCode: y.status, Body: io.NopCloser(strings.NewReader(y.body))}, nil
}

const (
	testChannel = "UCabcdefghijklmnopqrstuv"
	testVideo   = "dQw4w9WgXcQ"
)

func youtubeItem(channel, start, end string) string {
	return youtubeRecord(channel, `"scheduledStartTime":"2026-01-01T00:00:00Z"`, start, end)
}

// youtubeRecord is one videos.list item; details is the start of
// liveStreamingDetails ("" for none), or "-" for a video with no live record.
func youtubeRecord(channel, details, start, end string) string {
	live := details
	for name, at := range map[string]string{"actualStartTime": start, "actualEndTime": end} {
		if at != "" {
			if live != "" {
				live += ","
			}
			live += `"` + name + `":"` + at + `"`
		}
	}
	item := `{"id":"` + testVideo + `","snippet":{"channelId":"` + channel + `"}`
	if details != "-" {
		item += `,"liveStreamingDetails":{` + live + `}`
	}
	return `{"items":[` + item + `}]}`
}

func TestYouTubeRecordCertifiesTheBroadcastWithinTheShow(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	ctx, start := t.Context(), e.now().Truncate(time.Second)
	end := start.Add(time.Hour)
	ref := dal4askstage.ShowRef{SpaceID: "spaceabc", ShowID: "concert"}
	newShow := func() *d.ShowDbo {
		return &d.ShowDbo{StampID: "stamp", State: d.ShowStateEnded, LiveAt: &start, EndedAt: &end, Level: &d.ShowLevel{Kind: d.LevelVideo},
			Channel: &d.ShowChannel{Platform: "youtube", ChannelID: testChannel, Handle: "@creator"},
			Stream: &d.ShowStream{ProviderStreamID: new("instance"), Destinations: []d.StreamDestination{{Label: "main"}},
				Watch: []d.StreamWatch{{Platform: "twitch", Channel: "creator", Source: "host"}, {Platform: "youtube", VideoID: testVideo, Source: "host"}}}}
	}
	store := func(show *d.ShowDbo) {
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(ref), show))
		}))
	}
	api := &youtubeVideos{status: http.StatusOK}
	read := YouTubeFinalDestinations{Transport: api}.Reader()
	report := func() (FinalDestinationReport, error) {
		var got FinalDestinationReport
		err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			got, err = read(ctx, tx, ref)
			return err
		})
		return got, err
	}
	rfc := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }

	store(newShow())
	// YouTube started a minute early and ended five after: clipped to the show.
	api.body = youtubeItem(testChannel, rfc(start.Add(-time.Minute)), rfc(end.Add(5*time.Minute)))
	got, err := report()
	require.NoError(t, err)
	require.Equal(t, FinalDestinationReport{Show: ref, StampID: "stamp", ProviderStreamID: "instance", LiveAt: start, EndedAt: end, Sealed: true,
		Destinations: []DestinationReceipt{{Label: "main", OriginalID: testVideo, ReceiverID: testVideo, Complete: true, Received: []ReceivedSpan{{start, end}}}}}, got)
	call := api.calls[0]
	require.Equal(t, "www.googleapis.com", call.URL.Host)
	require.Equal(t, "/youtube/v3/videos", call.URL.Path)
	require.Equal(t, testVideo, call.URL.Query().Get("id"))
	require.Equal(t, "snippet,liveStreamingDetails", call.URL.Query().Get("part"))

	// The whole sealed report satisfies the delivery projection (10 minutes).
	require.NoError(t, read.Project(ctx, e.db, ref))
	delivered, err := deliveredBy(t, e, ref, read)
	require.NoError(t, err)
	require.True(t, delivered)

	// A broadcast inside the show: its own span.
	api.body = youtubeItem(testChannel, rfc(start.Add(2*time.Minute)), rfc(start.Add(7*time.Minute)))
	got, err = report()
	require.NoError(t, err)
	require.Equal(t, []ReceivedSpan{{start.Add(2 * time.Minute), start.Add(7 * time.Minute)}}, got.Destinations[0].Received)

	// A broadcast under ten minutes is not delivered; ten minutes is.
	api.body = youtubeItem(testChannel, rfc(start.Add(time.Minute)), rfc(start.Add(10*time.Minute)))
	delivered, err = deliveredBy(t, e, ref, read)
	require.NoError(t, err)
	require.False(t, delivered, "nine minutes")
	api.body = youtubeItem(testChannel, rfc(start.Add(time.Minute)), rfc(start.Add(11*time.Minute)))
	delivered, err = deliveredBy(t, e, ref, read)
	require.NoError(t, err)
	require.True(t, delivered, "ten minutes")

	// A scheduled broadcast YouTube never started: certified, with no span
	// (not delivered).
	api.body = youtubeItem(testChannel, "", "")
	got, err = report()
	require.NoError(t, err)
	require.Empty(t, got.Destinations[0].Received)
	require.True(t, got.Destinations[0].Complete)
	delivered, err = deliveredBy(t, e, ref, read)
	require.NoError(t, err)
	require.False(t, delivered)

	// A broadcast entirely outside the show's window: no span.
	api.body = youtubeItem(testChannel, rfc(end.Add(time.Minute)), rfc(end.Add(time.Hour)))
	got, err = report()
	require.NoError(t, err)
	require.Empty(t, got.Destinations[0].Received)

	for name, body := range map[string]string{
		"still live":            youtubeItem(testChannel, rfc(start), ""),
		"never a broadcast":     youtubeRecord(testChannel, "-", "", ""),
		"no schedule, no start": youtubeRecord(testChannel, "", "", ""),
		"reversed record":       youtubeItem(testChannel, rfc(end), rfc(start)),
		"end without start":     youtubeItem(testChannel, "", rfc(end)),
		"another channel":       youtubeItem("UCzzzzzzzzzzzzzzzzzzzzzz", rfc(start), rfc(end)),
		"no such video":         `{"items":[]}`,
		"two videos":            `{"items":[{"id":"a"},{"id":"b"}]}`,
		"another video":         strings.Replace(youtubeItem(testChannel, rfc(start), rfc(end)), testVideo, "zzzzzzzzzzz", 1),
		"not json":              `{`,
		"too large":             strings.Repeat(" ", 65537),
	} {
		api.body = body
		_, err = report()
		require.ErrorIs(t, err, ErrShowEvidencePending, name)
	}
	api.body = youtubeItem(testChannel, rfc(start), rfc(end))
	api.status = http.StatusForbidden
	_, err = report()
	require.ErrorIs(t, err, ErrShowEvidencePending, "a refused API call")
	api.status, api.err = http.StatusOK, errors.New("offline")
	_, err = report()
	require.ErrorIs(t, err, ErrShowEvidencePending, "an unreachable API")
	api.err = nil

	calls := len(api.calls)
	for name, change := range map[string]func(*d.ShowDbo){
		"not ended":          func(s *d.ShowDbo) { s.EndedAt = nil },
		"never live":         func(s *d.ShowDbo) { s.LiveAt = nil },
		"no stream":          func(s *d.ShowDbo) { s.Stream = nil },
		"no provider stream": func(s *d.ShowDbo) { s.Stream.ProviderStreamID = nil },
		"two destinations": func(s *d.ShowDbo) {
			s.Stream.Destinations = append(s.Stream.Destinations, d.StreamDestination{Label: "b"})
		},
		"no destination":        func(s *d.ShowDbo) { s.Stream.Destinations = nil },
		"no channel":            func(s *d.ShowDbo) { s.Channel = nil },
		"a Twitch channel":      func(s *d.ShowDbo) { s.Channel.Platform = "twitch" },
		"an unverified channel": func(s *d.ShowDbo) { s.Channel.ChannelID = "" },
		"no YouTube video":      func(s *d.ShowDbo) { s.Stream.Watch = s.Stream.Watch[:1] },
		"two YouTube videos": func(s *d.ShowDbo) {
			s.Stream.Watch = append(s.Stream.Watch, d.StreamWatch{Platform: "youtube", VideoID: "zzzzzzzzzzz", Source: "host"})
		},
		"a malformed video": func(s *d.ShowDbo) { s.Stream.Watch[1].VideoID = "short" },
	} {
		show := newShow()
		change(show)
		store(show)
		_, err = report()
		require.ErrorIs(t, err, ErrShowEvidencePending, name)
	}
	require.Equal(t, calls, len(api.calls), "an uncertifiable show never calls YouTube")

	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4askstage.NewShowKey(ref))
	}))
	_, err = report()
	require.Error(t, err, "a missing show")
	require.Nil(t, YouTubeFinalDestinations{}.Reader(), "no transport, no reader")
}

func deliveredBy(t *testing.T, e *paymentSetup, ref dal4askstage.ShowRef, read FinalDestinationReader) (delivered bool, err error) {
	t.Helper()
	// The sweep projects the current report first (Project), then decides.
	if err = read.Project(t.Context(), e.db, ref); err != nil {
		return false, err
	}
	err = e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		delivered, err = (RecordedShowEvidence{VerifyFinalMeasurement: read.VerifyFinalMeasurement}).Delivered(ctx, tx, ref)
		return err
	})
	return
}

func TestEarliestAndLatest(t *testing.T) {
	a, b := time.Unix(1, 0), time.Unix(2, 0)
	require.Equal(t, b, latest(a, b))
	require.Equal(t, b, latest(b, a))
	require.Equal(t, a, earliest(a, b))
	require.Equal(t, a, earliest(b, a))
}
