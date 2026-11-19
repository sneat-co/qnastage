package api4askstage

import (
	"testing"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

func TestDemoErrorCodes(t *testing.T) {
	for err, code := range map[error]string{
		facade4askstage.ErrViewerLimit: "viewer_limit", facade4askstage.ErrDemoCohostLimit: "demo_cohost_limit",
		facade4askstage.ErrDemoVideoQuestionLimit: "demo_video_question_limit", facade4askstage.ErrDemoGuestLimit: "demo_guest_limit",
	} {
		if e := classify(err); e.Status != 409 || e.Code != code {
			t.Fatal(err, e)
		}
	}
}
