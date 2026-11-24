package dbo4qnastage

import (
	"errors"
	"strings"
	"testing"
)

func TestStreamWatchValidate(t *testing.T) {
	yt := func(mod func(*StreamWatch)) StreamWatch {
		w := StreamWatch{Platform: WatchYouTube, VideoID: "dQw4w9WgXcQ", Source: WatchSourceHost}
		if mod != nil {
			mod(&w)
		}
		return w
	}
	tw := func(mod func(*StreamWatch)) StreamWatch {
		w := StreamWatch{Platform: WatchTwitch, Channel: "thecreator", Source: WatchSourceHost}
		if mod != nil {
			mod(&w)
		}
		return w
	}
	good := []StreamWatch{
		yt(nil), yt(func(w *StreamWatch) { w.Interval, w.OffsetSec = 2, 30 }), yt(func(w *StreamWatch) { w.VideoID = "a-_Z09abcde" }),
		yt(func(w *StreamWatch) { w.OffsetSec = -WatchOffsetMaxSec }), yt(func(w *StreamWatch) { w.OffsetSec = WatchOffsetMaxSec }),
		tw(nil), tw(func(w *StreamWatch) { w.Channel = "ab_1" }), tw(func(w *StreamWatch) { w.Channel = strings.Repeat("a", 25) }),
	}
	for _, w := range good {
		if err := w.Validate(); err != nil {
			t.Errorf("%+v: %v", w, err)
		}
	}
	bad := map[string]StreamWatch{
		"source empty":         yt(func(w *StreamWatch) { w.Source = "" }),
		"source other":         yt(func(w *StreamWatch) { w.Source = "viewer" }),
		"platform":             yt(func(w *StreamWatch) { w.Platform = "vimeo" }),
		"video short":          yt(func(w *StreamWatch) { w.VideoID = "abc" }),
		"video long":           yt(func(w *StreamWatch) { w.VideoID = "dQw4w9WgXcQx" }),
		"video char":           yt(func(w *StreamWatch) { w.VideoID = "dQw4w9WgXc!" }),
		"video empty":          yt(func(w *StreamWatch) { w.VideoID = "" }),
		"yt channel":           yt(func(w *StreamWatch) { w.Channel = "thecreator" }),
		"yt negative ival":     yt(func(w *StreamWatch) { w.Interval = -1 }),
		"yt offset below -600": yt(func(w *StreamWatch) { w.OffsetSec = -WatchOffsetMaxSec - 1 }),
		"yt offset above 600":  yt(func(w *StreamWatch) { w.OffsetSec = WatchOffsetMaxSec + 1 }),
		"yt negative interval": yt(func(w *StreamWatch) { w.Interval = -1 }),
		"tw short":             tw(func(w *StreamWatch) { w.Channel = "abc" }),
		"tw long":              tw(func(w *StreamWatch) { w.Channel = strings.Repeat("a", 26) }),
		"tw upper":             tw(func(w *StreamWatch) { w.Channel = "TheCreator" }),
		"tw dash":              tw(func(w *StreamWatch) { w.Channel = "the-creator" }),
		"tw video":             tw(func(w *StreamWatch) { w.VideoID = "dQw4w9WgXcQ" }),
		"tw interval":          tw(func(w *StreamWatch) { w.Interval = 1 }),
		"tw offset":            tw(func(w *StreamWatch) { w.OffsetSec = 1 }),
	}
	for name, w := range bad {
		if err := w.Validate(); !errors.Is(err, ErrInvalidRecord) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidateStreamWatch(t *testing.T) {
	yt := func(id string, interval int) StreamWatch {
		return StreamWatch{Platform: WatchYouTube, VideoID: id, Interval: interval, Source: WatchSourceHost}
	}
	tw := func(ch string) StreamWatch {
		return StreamWatch{Platform: WatchTwitch, Channel: ch, Source: WatchSourceHost}
	}
	a, b, c := "aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc"
	two := make([]StreamInterval, 2)
	cases := []struct {
		name      string
		watch     []StreamWatch
		intervals []StreamInterval
		ok        bool
	}{
		{"none", nil, nil, true},
		{"before live, interval 0", []StreamWatch{yt(a, 0)}, nil, true},
		{"before live, interval 1", []StreamWatch{yt(a, 1)}, nil, false},
		{"within intervals", []StreamWatch{yt(a, 0), yt(b, 1)}, two, true},
		{"out of intervals", []StreamWatch{yt(a, 2)}, two, false},
		{"two of each", []StreamWatch{yt(a, 0), yt(b, 0), tw("chan_a"), tw("chan_b")}, two, true},
		{"three youtube", []StreamWatch{yt(a, 0), yt(b, 0), yt(c, 0)}, two, false},
		{"three twitch", []StreamWatch{tw("chan_a"), tw("chan_b"), tw("chan_c")}, two, false},
		{"duplicate youtube", []StreamWatch{yt(a, 0), yt(a, 1)}, two, false},
		{"duplicate twitch", []StreamWatch{tw("chan_a"), tw("chan_a")}, nil, false},
		{"invalid entry", []StreamWatch{{Platform: "x"}}, nil, false},
	}
	for _, tc := range cases {
		err := ValidateStreamWatch(tc.watch, tc.intervals)
		if tc.ok != (err == nil) || (err != nil && !errors.Is(err, ErrInvalidRecord)) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
