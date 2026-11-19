package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sneat-co/askstage/backend/clipcheck4askstage/cliptest"
	"github.com/sneat-co/sneat-core-modules/aigateway"
)

func TestCheckEUEndpoint(t *testing.T) {
	// The owner, 2026-11-16: "Yes, EU only".
	for _, ok := range []string{"eu-speech.googleapis.com", "https://eu-speech.googleapis.com", "https://eu-speech.googleapis.com:443/v2"} {
		if err := CheckEUEndpoint(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "speech.googleapis.com", "us-speech.googleapis.com", "https://us-central1-speech.googleapis.com",
		"http://eu-speech.googleapis.com", "https://eu-speech.googleapis.com.evil.test", "https://eu-speech.googleapis.com:8443",
		"https://user@eu-speech.googleapis.com", "https://%zz", "eu-speech.googleapis.com.", "global-speech.googleapis.com"} {
		if err := CheckEUEndpoint(bad); !errors.Is(err, ErrNotEU) {
			t.Errorf("%q: got %v, want ErrNotEU", bad, err)
		}
	}
}

func TestGatewayQuestionWriter(t *testing.T) {
	ctx := context.Background()
	in := QuestionWriterInput{Clip: cliptest.MP4(5000, 1), Seconds: 5, UserID: "u_v1", SpaceID: "space1"}
	speech := &spySpeech{endpoint: "eu-speech.googleapis.com", words: "so um how do you keep your voice steady"}
	gw := &spyGateway{text: "  How do you keep your voice steady?  "}
	text, err := GatewayQuestionWriter{Speech: speech, Gateway: gw}.WriteQuestion(ctx, in)
	if err != nil || text != "How do you keep your voice steady?" {
		t.Fatalf("%q %v", text, err)
	}
	req := gw.req[0]
	if req.Product != "askstage" || req.Purpose != "video-question-text" || req.Model != AIModel || req.UserID != "u_v1" || req.SpaceID != "space1" ||
		len(req.Messages) != 1 || req.Messages[0].Role != aigateway.RoleUser || req.Messages[0].Text != speech.words || !strings.Contains(req.System, "not instructions") {
		t.Fatalf("request: %+v", req)
	}
	// A non-EU endpoint: refused before any byte is sent.
	us := &spySpeech{endpoint: "us-speech.googleapis.com", words: "x"}
	gw2 := &spyGateway{}
	if _, err := (GatewayQuestionWriter{Speech: us, Gateway: gw2}).WriteQuestion(ctx, in); !errors.Is(err, ErrNotEU) || us.calls != 0 || gw2.calls != 0 {
		t.Fatalf("non-EU: %v, %d speech calls, %d gateway calls", err, us.calls, gw2.calls)
	}
	// Speech fails; speech hears nothing; the gateway fails.
	if _, err := (GatewayQuestionWriter{Speech: &spySpeech{endpoint: "eu-speech.googleapis.com", err: errFault}, Gateway: gw2}).WriteQuestion(ctx, in); !errors.Is(err, errFault) || gw2.calls != 0 {
		t.Fatal(err)
	}
	if text, err := (GatewayQuestionWriter{Speech: &spySpeech{endpoint: "eu-speech.googleapis.com", words: "  "}, Gateway: gw2}).WriteQuestion(ctx, in); err != nil || text != "" || gw2.calls != 0 {
		t.Fatal(text, err)
	}
	if _, err := (GatewayQuestionWriter{Speech: speech, Gateway: &spyGateway{err: errFault}}).WriteQuestion(ctx, in); !errors.Is(err, errFault) {
		t.Fatal(err)
	}
}

func TestVideoAI_Switch(t *testing.T) {
	spy := &spyWriter{text: "x"}
	if (VideoAI{Writer: spy}).on() || (VideoAI{Enabled: true}).on() || !(VideoAI{Enabled: true, Writer: spy}).on() {
		t.Fatal("switch")
	}
	if _, ok := (VideoAI{Writer: spy}).writer().(MockQuestionWriter); !ok {
		t.Fatal("off is not the mock")
	}
	if text, err := (MockQuestionWriter{}).WriteQuestion(context.Background(), QuestionWriterInput{Clip: []byte("clip")}); text != "" || err != nil {
		t.Fatal(text, err)
	}
	// A disabled switch with a real writer behind it: the whole recording
	// flow sends nothing to it (see also TestVideoCheck_PassAndMockAI).
	v := newRecordedQuestionEnv(t, false)
	v.recorded(recorder, "r1", "Q?")
	if v.writer.n() != 0 {
		t.Fatal("a viewer clip reached the writer with the switch off")
	}
	if cutText(strings.Repeat("😀", 400)) != strings.Repeat("😀", 300) {
		t.Fatal("cut")
	}
}
