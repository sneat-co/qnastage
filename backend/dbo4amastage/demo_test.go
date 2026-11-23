package dbo4amastage

import "testing"

func TestDemoAndStreamMode(t *testing.T) {
	if (&ShowDbo{}).IsDemo() || (&ShowDbo{Level: &ShowLevel{Kind: LevelText, Demo: true}}).IsDemo() || !(&ShowDbo{Level: &ShowLevel{Kind: LevelVideo, Demo: true}}).IsDemo() {
		t.Fatal("IsDemo")
	}
	if (&ShowDbo{}).StreamMode() != StreamModeRTMP || (&ShowDbo{Stream: &ShowStream{Mode: StreamModeNone}}).StreamMode() != StreamModeNone {
		t.Fatal("StreamMode")
	}
}
