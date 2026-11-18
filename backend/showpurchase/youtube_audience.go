package showpurchase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// YouTubePurchaseAudience uses a host-authenticated transport to resolve a
// public channel locator through YouTube Data API channels.list. It only reads
// from Google's fixed endpoint and does not receive or store credentials.
type YouTubePurchaseAudience struct {
	Transport http.RoundTripper
	Now       func() time.Time
}

var youtubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
var errYouTubeUnavailable = errors.New("channel audience service unavailable")

func (y YouTubePurchaseAudience) ResolvePurchaseAudience(ctx context.Context, _ Scope, locator ChannelLocator) (VerifiedAudience, error) {
	var empty VerifiedAudience
	if !locator.Valid() {
		return empty, ErrInvalid
	}
	if locator.Platform != "youtube" {
		return empty, ErrAudienceUnverified
	}
	filter := "forHandle"
	if youtubeChannelID.MatchString(locator.Handle) {
		filter = "id"
	} else if !strings.HasPrefix(locator.Handle, "@") || len(locator.Handle) == 1 || strings.ContainsAny(locator.Handle, "/?,#:") {
		return empty, ErrInvalid
	}
	if y.Transport == nil || y.Now == nil {
		return empty, errYouTubeUnavailable
	}
	query := url.Values{"part": {"id,snippet,statistics"}, "fields": {"items(id,snippet/customUrl,statistics(subscriberCount,hiddenSubscriberCount))"}, filter: {locator.Handle}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	endpoint := &url.URL{Scheme: "https", Host: "www.googleapis.com", Path: "/youtube/v3/channels", RawQuery: query.Encode()}
	req := (&http.Request{Method: http.MethodGet, URL: endpoint, Header: make(http.Header)}).WithContext(ctx)
	res, err := y.Transport.RoundTrip(req)
	if err != nil {
		return empty, errYouTubeUnavailable
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return empty, errYouTubeUnavailable
	}
	var page struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Handle string `json:"customUrl"`
			} `json:"snippet"`
			Statistics struct {
				Hidden *bool  `json:"hiddenSubscriberCount"`
				Count  string `json:"subscriberCount"`
			} `json:"statistics"`
		} `json:"items"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &page) != nil || page.Items == nil || len(page.Items) > 1 {
		return empty, errYouTubeUnavailable
	}
	if len(page.Items) == 0 {
		return empty, ErrAudienceUnverified
	}
	ch := page.Items[0]
	if !youtubeChannelID.MatchString(ch.ID) || filter == "id" && ch.ID != locator.Handle {
		return empty, errYouTubeUnavailable
	}
	if ch.Statistics.Hidden == nil || *ch.Statistics.Hidden || ch.Statistics.Count == "" {
		return empty, ErrAudienceUnverified
	}
	count, err := strconv.ParseInt(ch.Statistics.Count, 10, 64)
	if err != nil || count < 0 {
		return empty, errYouTubeUnavailable
	}
	label := ch.Snippet.Handle
	if !channelText(label) {
		label = ch.ID
	}
	return VerifiedAudience{Platform: "youtube", ChannelID: ch.ID, Handle: label, Subscribers: count, MeasuredAt: y.Now().UTC(), Source: "read"}, nil
}
