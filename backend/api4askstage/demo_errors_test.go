package api4askstage

import (
	"net/http"
	"testing"

	"github.com/sneat-co/askstage/backend/facade4askstage"
)

func TestDemoErrorCodes(t *testing.T) {
	for err, code := range map[error]string{
		facade4askstage.ErrViewerLimit: "viewer_limit", facade4askstage.ErrDemoCohostLimit: "demo_cohost_limit",
		facade4askstage.ErrDemoVideoQuestionLimit: "demo_video_question_limit", facade4askstage.ErrDemoGuestLimit: "demo_guest_limit",
		facade4askstage.ErrRoomNotOpen: "room_not_open", facade4askstage.ErrDemoViewerLimit: "viewer_limit",
	} {
		if e := classify(err); e.Status != 409 || e.Code != code {
			t.Fatal(err, e)
		}
	}
}

// revoke_staff_role is mounted with grant_staff_role's body.
func TestRevokeStaffRoleRoute(t *testing.T) {
	e := newEnv(t)
	if w := e.do(http.MethodPost, PathRevokeStaffRole, uidOwner, `{"code":"bbbbbb","contactID":"c1","role":"host"}`); w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body)
	}
}
