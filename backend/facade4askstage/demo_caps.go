package facade4askstage

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Viewers (askstage-video-without-stream, L35) and the demo caps
// (askstage-demo-show, L36). The caps are counted from existing data, never
// from a new stored counter: Calendarius role holders for staff and viewers,
// the show's questions presented with a clip, and the show's callInsAired.

// ParticipantRoleViewer is the Calendarius show role of a view-only viewer.
const ParticipantRoleViewer = "viewer"

// RoomKindViewer mirrors the viewer role: the room admits the person muted,
// camera off, unable to send media (Meetingus issues the token). A viewer is
// never a speaker and never on air.
const RoomKindViewer = ParticipantRoleViewer

const (
	// MaxViewers is the most viewers one video show has.
	MaxViewers = 20
	// DemoMaxStaff is the most holders of host or moderator on a demo: the
	// host and one co-host or moderator.
	DemoMaxStaff = 2
	// DemoMaxVideoQuestions is the most viewer video questions a demo plays.
	DemoMaxVideoQuestions = 2
	// DemoMaxGuests is the most call-in turns a demo airs in total.
	DemoMaxGuests = 2
)

var (
	ErrViewerLimit            = errors.New("askstage: a show can have up to 20 viewers")
	ErrDemoCohostLimit        = errors.New("askstage: a demo has at most one co-host or moderator")
	ErrDemoVideoQuestionLimit = errors.New("askstage: a demo plays at most 2 video questions")
	ErrDemoGuestLimit         = errors.New("askstage: a demo airs at most 2 guests")
)

// StaffRoleHolders is the staff-grant port's optional count of a show's
// Calendarius role holders (contact IDs), read in the grant's transaction.
// The viewer cap and the demo staff cap need it; without it they fail closed.
type StaffRoleHolders interface {
	RoleHolders(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, role string) ([]string, error)
}

// DemoCaps is what a live demo's host has left (contract item 7).
type DemoCaps struct {
	VideoQuestionsLeft int `json:"videoQuestionsLeft"`
	GuestsLeft         int `json:"guestsLeft"`
}

// checkStaffCaps runs before the grant's plan, inside its transaction.
func (f *Facade) checkStaffCaps(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo, r StaffGrantRequest) error {
	var roles []string
	var limit int
	var refusal error
	switch {
	case r.Role == ParticipantRoleViewer:
		if s.LevelKind() != dbo4askstage.LevelVideo {
			return staffGrantRefusal{ErrInvalidState}
		}
		roles, limit, refusal = []string{ParticipantRoleViewer}, MaxViewers, ErrViewerLimit
	case s.IsDemo() && (r.Role == ParticipantRoleHost || r.Role == ParticipantRoleModerator):
		roles, limit, refusal = []string{ParticipantRoleHost, ParticipantRoleModerator}, DemoMaxStaff, ErrDemoCohostLimit
	default:
		return nil
	}
	counter, ok := f.staffGrants.(StaffRoleHolders)
	if !ok {
		return staffGrantUnavailable{ErrCalendarUnavailable}
	}
	var holders []string
	for _, role := range roles {
		ids, err := counter.RoleHolders(ctx, tx, show, role)
		if err != nil {
			return staffGrantUnavailable{err}
		}
		for _, id := range ids {
			if !slices.Contains(holders, id) {
				holders = append(holders, id)
			}
		}
	}
	if slices.Contains(holders, r.ContactID) {
		return nil // already counted: a repeat or a change between counted roles
	}
	if len(holders) >= limit {
		return staffGrantRefusal{refusal}
	}
	return nil
}

// playedClips counts the show's questions, other than except, that were put
// on air carrying a clip. It reads the questions the open list marks as
// presented, finished or hidden (a question on air can be hidden), so the
// read is by known IDs inside the caller's transaction.
func playedClips(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, o *dbo4askstage.OpenDbo, except string) (int, error) {
	var recs []record.Record
	for id, st := range o.StatusOf {
		if id != except && (st == dbo4askstage.StatusOfPresenting || st == dbo4askstage.StatusOfFinished || st == dbo4askstage.StatusOfHidden) {
			recs = append(recs, record.NewRecordWithData(dal4askstage.NewQuestionKey(show, id), new(dbo4askstage.QuestionDbo)))
		}
	}
	if len(recs) == 0 {
		return 0, nil
	}
	if err := tx.GetMulti(ctx, recs); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range recs {
		if q := r.Data().(*dbo4askstage.QuestionDbo); r.Exists() && q.PresentedAt != nil && q.Video != nil {
			n++
		}
	}
	return n, nil
}

// checkDemoClip refuses a demo's third played video question.
func checkDemoClip(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, o *dbo4askstage.OpenDbo, q *dbo4askstage.QuestionDbo, questionID string) error {
	if q.Video == nil {
		return nil
	}
	s, err := readShow(ctx, tx, show)
	if err != nil || !s.IsDemo() {
		return err
	}
	n, err := playedClips(ctx, tx, show, o, questionID)
	if err != nil {
		return err
	}
	if n >= DemoMaxVideoQuestions {
		return ErrDemoVideoQuestionLimit
	}
	return nil
}

// withDemoCaps adds a live demo's caps to its answer.
func (f *Facade) withDemoCaps(ctx context.Context, p *PlannedShow, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) {
	if p != nil {
		p.DemoCaps = f.demoCaps(ctx, show, s)
	}
}

// demoCaps is a live demo's caps left; nil for any other show. A failed
// read leaves them out rather than failing the answer.
func (f *Facade) demoCaps(ctx context.Context, show dal4askstage.ShowRef, s *dbo4askstage.ShowDbo) *DemoCaps {
	if !s.IsDemo() || s.State != dbo4askstage.ShowStateLive {
		return nil
	}
	var played int
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		o, _, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		played, err = playedClips(ctx, tx, show, o, "")
		return err
	})
	if err != nil {
		return nil
	}
	return &DemoCaps{VideoQuestionsLeft: max(0, DemoMaxVideoQuestions-played), GuestsLeft: max(0, DemoMaxGuests-s.CallInsAired)}
}
