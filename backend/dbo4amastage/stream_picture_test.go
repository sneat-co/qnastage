package dbo4amastage

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The stored go-live picture of a live show (videostreaming storage proposal
// and stream.backgroundURLs, founder-approved 2026-11-19), pinned as a golden.
func TestShowStreamPictureGolden(t *testing.T) {
	failedAt := time.Date(2026, 11, 21, 18, 2, 0, 0, time.UTC)
	show := ShowDbo{
		Channel: &ShowChannel{Platform: "youtube", ChannelID: "UCa1B2c3D4e5F6g7H8i9J0kL", Handle: "alexlive"},
		Stream: &ShowStream{Mode: StreamModeRTMP, Vertical: true,
			Background:       &StreamBackground{Preset: "sunrise-soft"},
			BackgroundURLs:   &StreamBackgroundURLs{Landscape: "https://amastage.tv/assets/stream-backgrounds/sunrise-soft-landscape.png", Portrait: "https://amastage.tv/assets/stream-backgrounds/sunrise-soft-portrait.png"},
			DestinationIDs:   []string{"d7Qa2m", "dV3r9x"},
			VerticalStatus:   VerticalStatusFailed,
			VerticalFailedAt: &failedAt},
	}
	got, err := json.MarshalIndent(struct {
		Channel *ShowChannel `json:"channel"`
		Stream  *ShowStream  `json:"stream"`
	}{show.Channel, show.Stream}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/show_stream_picture.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(got)+"\n" != string(want) {
		t.Fatalf("the stored picture changed:\n%s", got)
	}
}
