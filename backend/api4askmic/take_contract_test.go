package api4askmic

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askmic/backend/dal4askmic"
)

// takeScenario records the host's explicit live take on an enrolled show.
func takeScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 2)
	o.EnableQuestionLiveTakes = true
	o.QuestionBoostRankShows = []dal4askmic.ShowRef{testShow}
	o.RoomMemberAccess, o.RoomStaffAccess = hostHTTPAuthority{}, hostHTTPAuthority{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	id := e.approved("take-live")
	e.goLive()
	return []recorded{{"take_question_live", e.must("POST", "take_question_live", uidHost, e.questionBody(id))}}
}
