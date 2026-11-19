package dbo4askstage

import (
	"errors"
	"testing"
	"time"
)

func TestVisibility(t *testing.T) {
	if !ValidVisibility("unlisted") || !ValidVisibility("public") || ValidVisibility("") || ValidVisibility("private") || ValidVisibility("Public") {
		t.Fatal("ValidVisibility")
	}
	s := &ShowDbo{}
	if s.IsPublic() {
		t.Fatal("empty visibility is not public")
	}
	s.Settings.Visibility = ShowVisibilityPublic
	if !s.IsPublic() {
		t.Fatal("public")
	}
}

func yt(id string, interval, offset int) WatchEntry {
	return WatchEntry{Platform: WatchYouTube, VideoID: id, Interval: interval, OffsetSec: offset, Source: WatchSourceHost}
}

func tw(channel string) WatchEntry {
	return WatchEntry{Platform: WatchTwitch, Channel: channel, Source: WatchSourceHost}
}

func TestWatchEntryValidate(t *testing.T) {
	valid := []WatchEntry{
		yt("dQw4w9WgXcQ", 0, 4), yt("a-b_c-d_e-f", 3, -600), yt("ABCDEFGHIJK", 0, 600),
		tw("thecreator"), tw("abcd"), tw("a234567890123456789012345"), tw("the_creator_1"),
	}
	for _, w := range valid {
		if err := w.Validate(); err != nil {
			t.Errorf("%+v: %v", w, err)
		}
	}
	twWith := func(f func(*WatchEntry)) WatchEntry { w := tw("thecreator"); f(&w); return w }
	ytWith := func(f func(*WatchEntry)) WatchEntry { w := yt("dQw4w9WgXcQ", 0, 0); f(&w); return w }
	invalidEntries := map[string]WatchEntry{
		"source":            ytWith(func(w *WatchEntry) { w.Source = "auto" }),
		"no source":         ytWith(func(w *WatchEntry) { w.Source = "" }),
		"offset too high":   yt("dQw4w9WgXcQ", 0, 601),
		"offset too low":    yt("dQw4w9WgXcQ", 0, -601),
		"platform":          ytWith(func(w *WatchEntry) { w.Platform = "vimeo" }),
		"video ID 10":       yt("dQw4w9WgXc", 0, 0),
		"video ID 12":       yt("dQw4w9WgXcQQ", 0, 0),
		"video ID chars":    yt("dQw4w9WgX!Q", 0, 0),
		"youtube channel":   ytWith(func(w *WatchEntry) { w.Channel = "thecreator" }),
		"negative interval": yt("dQw4w9WgXcQ", -1, 0),
		"twitch 3":          tw("abc"),
		"twitch 26":         tw("a2345678901234567890123456"),
		"twitch upper":      tw("TheCreator"),
		"twitch dash":       tw("the-creator"),
		"twitch videoID":    twWith(func(w *WatchEntry) { w.VideoID = "dQw4w9WgXcQ" }),
		"twitch interval":   twWith(func(w *WatchEntry) { w.Interval = 1 }),
		"twitch offset":     twWith(func(w *WatchEntry) { w.OffsetSec = 3 }),
	}
	for name, w := range invalidEntries {
		if err := w.Validate(); !errors.Is(err, ErrInvalidRecord) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidateWatch(t *testing.T) {
	intervals := []StreamInterval{{Start: time.Unix(0, 0)}, {Start: time.Unix(3600, 0)}}
	ok := &ShowStream{Intervals: intervals, Watch: []WatchEntry{yt("dQw4w9WgXcQ", 0, 4), yt("ABCDEFGHIJK", 1, 0), tw("thecreator"), tw("othercreator")}}
	if err := ok.ValidateWatch(); err != nil {
		t.Fatal(err)
	}
	if err := (&ShowStream{}).ValidateWatch(); err != nil {
		t.Fatal(err)
	}
	// A twitch channel needs no interval: valid before the show streams.
	if err := (&ShowStream{Watch: []WatchEntry{tw("thecreator")}}).ValidateWatch(); err != nil {
		t.Fatal(err)
	}
	bad := map[string][]WatchEntry{
		"entry":          {yt("short", 0, 0)},
		"three youtube":  {yt("dQw4w9WgXcQ", 0, 0), yt("ABCDEFGHIJK", 1, 0), yt("ABCDEFGHIJL", 1, 0)},
		"three twitch":   {tw("aaaa"), tw("bbbb"), tw("cccc")},
		"twice":          {tw("aaaa"), tw("aaaa")},
		"interval range": {yt("dQw4w9WgXcQ", 2, 0)},
		"no intervals":   {yt("dQw4w9WgXcQ", 0, 0)},
	}
	for name, watch := range bad {
		st := &ShowStream{Intervals: intervals, Watch: watch}
		if name == "no intervals" {
			st.Intervals = nil
		}
		if err := st.ValidateWatch(); !errors.Is(err, ErrInvalidRecord) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
