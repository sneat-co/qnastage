package dbo4askstage

import "regexp"

// ShowVisibilityPublic is the host's opt-in visibility (AP-6d, founder-approved
// 2026-11-19): a public show may be indexed by search engines, found through
// its channel link (/youtube/@handle) and has public question pages (AP-7).
// Unlisted, the default, stays noindex and is never listed.
const ShowVisibilityPublic = "public"

// ValidVisibility reports a stored visibility value: unlisted or public.
func ValidVisibility(v string) bool {
	return v == ShowVisibilityUnlisted || v == ShowVisibilityPublic
}

// IsPublic reports a show whose host opted in to public visibility.
func (s *ShowDbo) IsPublic() bool {
	return s.Settings.Visibility == ShowVisibilityPublic
}

// Watch platforms (stream.watch[].platform).
const (
	WatchYouTube = "youtube"
	WatchTwitch  = "twitch"
)

// WatchSourceHost marks an entry the host pasted in Studio.
const WatchSourceHost = "host"

// MaxWatchPerPlatform bounds stream.watch entries per platform.
const MaxWatchPerPlatform = 2

// MaxWatchOffsetSec bounds |offsetSec|: the VOD's delay against our
// interval start is seconds (spike S8), never minutes.
const MaxWatchOffsetSec = 600

// FieldWatch is stream.watch.
const FieldWatch = "watch"

var (
	youTubeVideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	twitchChannel  = regexp.MustCompile(`^[a-z0-9_]{4,25}$`)
)

// WatchEntry is one of stream.watch (AP-7 and "Approve, host pastes", merged,
// founder-approved 2026-11-19): where viewers watch the show. A youtube entry
// is a video (live or its VOD) recorded in stream interval Interval, whose
// timeline starts OffsetSec seconds after that interval's start; a twitch
// entry is a channel and has no interval.
type WatchEntry struct {
	Platform  string `json:"platform" firestore:"platform"`
	VideoID   string `json:"videoID,omitempty" firestore:"videoID,omitempty"`
	Channel   string `json:"channel,omitempty" firestore:"channel,omitempty"`
	Interval  int    `json:"interval,omitempty" firestore:"interval,omitempty"`
	OffsetSec int    `json:"offsetSec,omitempty" firestore:"offsetSec,omitempty"`
	Source    string `json:"source" firestore:"source"`
}

// Validate checks one entry's own shape; the interval's range is checked by
// ShowStream.ValidateWatch, which knows the intervals.
func (w *WatchEntry) Validate() error {
	if w.Source != WatchSourceHost {
		return invalid("watch source must be %q", WatchSourceHost)
	}
	if w.OffsetSec < -MaxWatchOffsetSec || w.OffsetSec > MaxWatchOffsetSec {
		return invalid("watch offsetSec is within ±%d", MaxWatchOffsetSec)
	}
	switch w.Platform {
	case WatchYouTube:
		if !youTubeVideoID.MatchString(w.VideoID) || w.Channel != "" {
			return invalid("a youtube watch entry has an 11-character videoID and no channel")
		}
		if w.Interval < 0 {
			return invalid("watch interval is not negative")
		}
	case WatchTwitch:
		if !twitchChannel.MatchString(w.Channel) || w.VideoID != "" || w.Interval != 0 || w.OffsetSec != 0 {
			return invalid("a twitch watch entry has a 4 to 25 character lowercase channel only")
		}
	default:
		return invalid("watch platform must be %q or %q", WatchYouTube, WatchTwitch)
	}
	return nil
}

// ValidateWatch checks stream.watch: each entry, at most MaxWatchPerPlatform
// per platform, no entry twice, and every youtube entry's interval within
// stream.intervals.
func (s *ShowStream) ValidateWatch() error {
	perPlatform := map[string]int{}
	seen := map[WatchEntry]bool{}
	for i := range s.Watch {
		w := &s.Watch[i]
		if err := w.Validate(); err != nil {
			return err
		}
		if perPlatform[w.Platform]++; perPlatform[w.Platform] > MaxWatchPerPlatform {
			return invalid("at most %d %s watch entries", MaxWatchPerPlatform, w.Platform)
		}
		if seen[*w] {
			return invalid("a watch entry is listed twice")
		}
		seen[*w] = true
		if w.Platform == WatchYouTube && w.Interval >= len(s.Intervals) {
			return invalid("watch interval %d is not one of the stream's %d intervals", w.Interval, len(s.Intervals))
		}
	}
	return nil
}
