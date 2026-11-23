package dbo4amastage

import "fmt"

// The platforms a show's stream.watch entry points at, and who set it.
const (
	WatchYouTube = "youtube"
	WatchTwitch  = "twitch"
	// WatchSourceHost marks a link the host set (the only source so far).
	WatchSourceHost = "host"
)

// Limits of stream.watch (founder-approved storage, 2026-11-19).
const (
	WatchPerPlatformMax = 2
	WatchVideoIDChars   = 11
	WatchChannelMin     = 4
	WatchChannelMax     = 25
	// WatchOffsetMaxSec bounds offsetSec both ways: the VOD may start before
	// or after the stream interval (spike S8 calibrates it).
	WatchOffsetMaxSec = 600
)

// StreamWatch is one of stream.watch: where the audience can watch the show
// on a public platform. A YouTube entry names a video (VideoID), the stream
// interval it belongs to and a start offset; a Twitch entry names a channel.
type StreamWatch struct {
	Platform  string `json:"platform" firestore:"platform"`
	VideoID   string `json:"videoID,omitempty" firestore:"videoID,omitempty"`
	Channel   string `json:"channel,omitempty" firestore:"channel,omitempty"`
	Interval  int    `json:"interval,omitempty" firestore:"interval,omitempty"`
	OffsetSec int    `json:"offsetSec,omitempty" firestore:"offsetSec,omitempty"`
	Source    string `json:"source" firestore:"source"`
}

// Validate checks one entry's own shape.
func (w StreamWatch) Validate() error {
	if w.Source != WatchSourceHost {
		return invalid("a watch link's source is %q", WatchSourceHost)
	}
	switch w.Platform {
	case WatchYouTube:
		if len(w.VideoID) != WatchVideoIDChars || !allIn(w.VideoID, isVideoIDChar) {
			return invalid("a YouTube video ID is %d characters of letters, digits, - and _", WatchVideoIDChars)
		}
		if w.Channel != "" {
			return invalid("a YouTube watch link has no channel")
		}
		if w.Interval < 0 {
			return invalid("a watch link's interval is not negative")
		}
		if w.OffsetSec < -WatchOffsetMaxSec || w.OffsetSec > WatchOffsetMaxSec {
			return invalid("a watch link's offset is %d to %d seconds", -WatchOffsetMaxSec, WatchOffsetMaxSec)
		}
	case WatchTwitch:
		if len(w.Channel) < WatchChannelMin || len(w.Channel) > WatchChannelMax || !allIn(w.Channel, isChannelChar) {
			return invalid("a Twitch channel is %d to %d lowercase letters, digits or _", WatchChannelMin, WatchChannelMax)
		}
		if w.VideoID != "" {
			return invalid("a Twitch watch link has no video ID")
		}
		if w.Interval != 0 || w.OffsetSec != 0 {
			return invalid("a Twitch watch link has no interval or offset")
		}
	default:
		return invalid("a watch link's platform is %q or %q", WatchYouTube, WatchTwitch)
	}
	return nil
}

func allIn(s string, ok func(byte) bool) bool {
	for i := range len(s) {
		if !ok(s[i]) {
			return false
		}
	}
	return true
}

func isVideoIDChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

func isChannelChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}

// ValidateStreamWatch checks stream.watch against the stream's intervals:
// every entry valid, at most two per platform, no entry twice, and a YouTube
// entry's interval within the intervals. Before the show has gone live (no
// intervals) only interval 0 is allowed: the host sets the link first.
func ValidateStreamWatch(watch []StreamWatch, intervals []StreamInterval) error {
	perPlatform := map[string]int{}
	seen := map[string]bool{}
	for i, w := range watch {
		if err := w.Validate(); err != nil {
			return fmt.Errorf("watch[%d]: %w", i, err)
		}
		if perPlatform[w.Platform]++; perPlatform[w.Platform] > WatchPerPlatformMax {
			return invalid("watch[%d]: at most %d %s links", i, WatchPerPlatformMax, w.Platform)
		}
		id := w.Platform + "/" + w.VideoID + w.Channel
		if seen[id] {
			return invalid("watch[%d]: the same link twice", i)
		}
		seen[id] = true
		if w.Platform != WatchYouTube {
			continue
		}
		if len(intervals) == 0 && w.Interval != 0 {
			return invalid("watch[%d]: the show has not been live, so the interval is 0", i)
		}
		if len(intervals) > 0 && w.Interval >= len(intervals) {
			return invalid("watch[%d]: interval %d is not one of the show's %d", i, w.Interval, len(intervals))
		}
	}
	return nil
}
