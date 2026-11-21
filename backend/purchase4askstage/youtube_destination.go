package purchase4askstage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	d "github.com/sneat-co/askstage/backend/dbo4askstage"
)

// YouTubeFinalDestinations is the D12 receiver-side record (founder,
// 2026-11-21, L72: "YouTube's own record"). The YouTube Data API
// broadcast record of the creator's verified channel (liveStreamingDetails
// actualStartTime and actualEndTime) certifies one span per show, clipped to
// AskStage's own live-to-end window. The existing evaluation then applies the
// approved delivery threshold (D12: 10 minutes in total).
//
// Launch is YouTube-only. A show is certified only when it streamed to
// exactly one destination and names exactly one YouTube watch video on the
// show's verified channel (ShowChannel.ChannelID is set only from a linked,
// verified videostreaming channel). The host sets that watch link, so the
// record only confirms delivery: it certifies a span that reaches the D12
// threshold. Anything else (a shorter or no overlap, a broadcast that never
// started, a video YouTube does not return, one on another channel, one that
// never was a broadcast, one still live, an inconsistent record) stays
// pending for the operator; it never resolves to "not delivered". YouTube's
// start and end bound the broadcast's lifecycle, which L72 accepts as receipt.
//
// Transport is host-authenticated (it adds the platform API key), as for
// showpurchase.YouTubePurchaseAudience. It only reads Google's fixed endpoint.
type YouTubeFinalDestinations struct {
	Transport http.RoundTripper
}

var (
	youtubeVideoID   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
)

// Reader is the host binding for checkout.LivePackDelivery.FinalDestination.
// A nil Transport gives no reader.
func (y YouTubeFinalDestinations) Reader() FinalDestinationReader {
	if y.Transport == nil {
		return nil
	}
	return y.read
}

func (y YouTubeFinalDestinations) read(ctx context.Context, tx dal.ReadTransaction, ref dal4askstage.ShowRef) (FinalDestinationReport, error) {
	var empty FinalDestinationReport
	show, err := readMeasuredShow(ctx, tx, ref)
	if err != nil {
		return empty, err
	}
	stream := show.Stream
	if show.LiveAt == nil || show.EndedAt == nil || !show.LiveAt.Before(*show.EndedAt) || stream == nil || stream.ProviderStreamID == nil || len(stream.Destinations) != 1 ||
		show.Channel == nil || show.Channel.Platform != d.WatchYouTube || !youtubeChannelID.MatchString(show.Channel.ChannelID) {
		return empty, ErrShowEvidencePending
	}
	videoID := ""
	for _, w := range stream.Watch {
		if w.Platform == d.WatchYouTube {
			if videoID != "" || !youtubeVideoID.MatchString(w.VideoID) {
				return empty, ErrShowEvidencePending
			}
			videoID = w.VideoID
		}
	}
	if videoID == "" {
		return empty, ErrShowEvidencePending
	}
	b, err := y.broadcast(ctx, videoID)
	if err != nil || b.ID != videoID || b.Snippet.ChannelID != show.Channel.ChannelID || b.Live == nil {
		return empty, ErrShowEvidencePending
	}
	started, ended := b.Live.ActualStartTime, b.Live.ActualEndTime
	if started == nil || ended == nil || !started.Before(*ended) {
		return empty, ErrShowEvidencePending // never started, still live, or an incomplete or inconsistent record
	}
	span := ReceivedSpan{Start: latest(*started, *show.LiveAt), End: earliest(*ended, *show.EndedAt)}
	// The host names the watch video, and the creator is the payer, so this
	// record only ever confirms a delivery: a span short of the D12
	// threshold, no overlap or a broadcast that never started goes to the
	// operator, never to an automatic "not delivered" refund.
	if !span.Start.Before(span.End) || !receivedTenMinutes([]ReceivedSpan{span}) {
		return empty, ErrShowEvidencePending
	}
	receipt := DestinationReceipt{Label: stream.Destinations[0].Label, OriginalID: videoID, ReceiverID: b.ID, Complete: true, Received: []ReceivedSpan{span}}
	return FinalDestinationReport{Show: ref, StampID: show.StampID, ProviderStreamID: *stream.ProviderStreamID,
		LiveAt: *show.LiveAt, EndedAt: *show.EndedAt, Sealed: true, Destinations: []DestinationReceipt{receipt}}, nil
}

type youtubeBroadcast struct {
	ID      string `json:"id"`
	Snippet struct {
		ChannelID string `json:"channelId"`
	} `json:"snippet"`
	// Live is nil for a video that never was a broadcast.
	Live *struct {
		ScheduledStartTime *time.Time `json:"scheduledStartTime"`
		ActualStartTime    *time.Time `json:"actualStartTime"`
		ActualEndTime      *time.Time `json:"actualEndTime"`
	} `json:"liveStreamingDetails"`
}

// broadcast reads one video's channel and live record (videos.list).
func (y YouTubeFinalDestinations) broadcast(ctx context.Context, videoID string) (youtubeBroadcast, error) {
	var empty youtubeBroadcast
	query := url.Values{"part": {"snippet,liveStreamingDetails"}, "id": {videoID},
		"fields": {"items(id,snippet/channelId,liveStreamingDetails(scheduledStartTime,actualStartTime,actualEndTime))"}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	endpoint := &url.URL{Scheme: "https", Host: "www.googleapis.com", Path: "/youtube/v3/videos", RawQuery: query.Encode()}
	req := (&http.Request{Method: http.MethodGet, URL: endpoint, Header: make(http.Header)}).WithContext(ctx)
	res, err := y.Transport.RoundTrip(req)
	if err != nil {
		return empty, ErrShowEvidencePending
	}
	defer func() { _ = res.Body.Close() }()
	var page struct {
		Items []youtubeBroadcast `json:"items"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if res.StatusCode != http.StatusOK || err != nil || len(raw) > 65536 || json.Unmarshal(raw, &page) != nil || len(page.Items) != 1 {
		return empty, ErrShowEvidencePending
	}
	return page.Items[0], nil
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
