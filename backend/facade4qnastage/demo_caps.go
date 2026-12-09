package facade4qnastage

import (
	"context"
	"errors"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
)

// Viewers (qnastage-video-without-stream, L35) and the demo caps
// (qnastage-demo-show, L36). The caps are counted from existing data, never
// from a new stored counter: Calendarius role holders for staff and viewers,
// the show's questions presented with a clip, and the show's callInsAired.

// ParticipantRoleViewer is the Calendarius show role of a view-only viewer.
const ParticipantRoleViewer = "viewer"

// RoomKindViewer mirrors the viewer role: the room admits the person muted,
// camera off, unable to send media (Meetingus issues the token). A viewer is
// never a speaker and never on air.
const RoomKindViewer = ParticipantRoleViewer

const (
	// MaxViewers is the most viewers one video show has; DemoMaxViewers a
	// demo's, so the host, co-host and 2 guests always fit in its 6.
	MaxViewers     = 20
	DemoMaxViewers = 2
	// DemoMaxStaff is the most holders of host or moderator on a demo: the
	// host and one co-host or moderator.
	DemoMaxStaff = 2
	// DemoMaxVideoQuestions is the most viewer video questions a demo plays.
	DemoMaxVideoQuestions = 2
	// DemoMaxGuests is the most call-in turns a demo airs in total.
	DemoMaxGuests = 2

	// Named E3 capacity constants for solo-v1 and studio-v1 paid shows.
	// StudioMaxDailyParticipants counts all seats (live, backstage, and control).
	SoloMaxDailyParticipants   = 3
	StudioMaxDailyParticipants = 6
	VersionedPlanMaxViewers    = 0
)

var (
	ErrViewerLimit            = errors.New("qnastage: a show can have up to 20 viewers")
	ErrVersionedViewerLimit   = errors.New("qnastage: in-room view-only viewers require an add-on on Solo and Studio plans")
	ErrDemoViewerLimit        = errors.New("qnastage: a demo can have up to 2 viewers")
	ErrDemoCohostLimit        = errors.New("qnastage: a demo has at most one co-host or moderator")
	ErrDemoVideoQuestionLimit = errors.New("qnastage: a demo plays at most 2 video questions")
	ErrDemoGuestLimit         = errors.New("qnastage: a demo airs at most 2 guests")
)

// StaffRoleHolders is the staff-grant port's optional count of a show's
// Calendarius role holders (contact IDs), read in the grant's transaction.
// The viewer cap and the demo staff cap need it; without it they fail closed.
type StaffRoleHolders interface {
	RoleHolders(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, role string) ([]string, error)
}

// DemoCaps is what a live demo's host has left (contract item 7).
type DemoCaps struct {
	VideoQuestionsLeft int `json:"videoQuestionsLeft"`
	GuestsLeft         int `json:"guestsLeft"`
}

// MaxViewersForOffer returns the in-room view-only viewer limit for offerVersion.
func MaxViewersForOffer(offerVersion string, demo bool) int {
	if demo {
		return DemoMaxViewers
	}
	if offerVersion == showpurchase.OfferSoloV1 || offerVersion == showpurchase.OfferStudioV1 {
		return VersionedPlanMaxViewers
	}
	return MaxViewers
}

// MaxDailyParticipantsForOffer returns the total Daily.co room connection cap
// (including control seats, live, and backstage) for offerVersion.
func MaxDailyParticipantsForOffer(offerVersion string, demo bool) int {
	if demo {
		return DemoMaxRoomConnections
	}
	switch offerVersion {
	case showpurchase.OfferSoloV1:
		return SoloMaxDailyParticipants
	case showpurchase.OfferStudioV1:
		return StudioMaxDailyParticipants
	default:
		return 0
	}
}

func showOfferVersion(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) string {
	if tx == nil || s == nil || s.PurchaseID == "" {
		return ""
	}
	p := new(dbo4qnastage.PurchaseDbo)
	rec := record.NewRecordWithData(dal4qnastage.NewPurchaseKey(show.SpaceID, s.PurchaseID), p)
	if err := tx.GetMulti(ctx, []record.Record{rec}); err != nil || !rec.Exists() {
		return ""
	}
	return p.OfferVersion
}

// checkStaffCaps runs before the grant's plan, inside its transaction.
func (f *Facade) checkStaffCaps(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, r StaffGrantRequest) error {
	var roles []string
	var limit int
	var refusal error
	switch {
	case r.Role == ParticipantRoleViewer:
		if s.LevelKind() != dbo4qnastage.LevelVideo {
			return staffGrantRefusal{ErrInvalidState}
		}
		roles, limit, refusal = []string{ParticipantRoleViewer}, MaxViewers, ErrViewerLimit
		if s.IsDemo() {
			limit, refusal = DemoMaxViewers, ErrDemoViewerLimit
		} else if ov := showOfferVersion(ctx, tx, show, s); ov == showpurchase.OfferSoloV1 || ov == showpurchase.OfferStudioV1 {
			return staffGrantRefusal{ErrVersionedViewerLimit}
		}
	case s.IsDemo() && (r.Role == ParticipantRoleHost || r.Role == ParticipantRoleModerator):
		roles, limit, refusal = []string{ParticipantRoleHost, ParticipantRoleModerator}, DemoMaxStaff, ErrDemoCohostLimit
	default:
		return nil
	}
	holders, err := f.roleHolders(ctx, tx, show, roles...)
	if err != nil {
		return err
	}
	if slices.Contains(holders, r.ContactID) {
		return nil // already counted: a repeat or a change between counted roles
	}
	if len(holders) >= limit {
		return staffGrantRefusal{refusal}
	}
	return nil
}

// roleHolders is the distinct contacts holding any of roles on the show.
func (f *Facade) roleHolders(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, roles ...string) ([]string, error) {
	counter, ok := f.staffGrants.(StaffRoleHolders)
	if !ok {
		return nil, staffGrantUnavailable{ErrCalendarUnavailable}
	}
	var holders []string
	for _, role := range roles {
		ids, err := counter.RoleHolders(ctx, tx, show, role)
		if err != nil {
			return nil, staffGrantUnavailable{err}
		}
		for _, id := range ids {
			if !slices.Contains(holders, id) {
				holders = append(holders, id)
			}
		}
	}
	return holders, nil
}

// checkDemoPlanCaps refuses to publish (or check out) a demo whose plan is
// already over the demo's co-host or viewer caps (qnastage-demo-show).
func (f *Facade) checkDemoPlanCaps(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) error {
	if !s.IsDemo() {
		return nil
	}
	staff, err := f.roleHolders(ctx, tx, show, ParticipantRoleHost, ParticipantRoleModerator)
	if err != nil {
		return ErrCalendarUnavailable
	}
	if len(staff) > DemoMaxStaff {
		return ErrDemoCohostLimit
	}
	viewers, err := f.roleHolders(ctx, tx, show, ParticipantRoleViewer)
	if err != nil {
		return ErrCalendarUnavailable
	}
	if len(viewers) > DemoMaxViewers {
		return ErrDemoViewerLimit
	}
	return nil
}

// presentClip runs in the present transaction, before its writes: for a
// question with a clip it reads the show, refuses a demo's third played clip
// and returns the write that counts this one (nil for a typed question).
func presentClip(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, q *dbo4qnastage.QuestionDbo) (func() error, error) {
	if q.Video == nil {
		return nil, nil
	}
	s, err := readShow(ctx, tx, show)
	if err != nil {
		return nil, err
	}
	if s.IsDemo() && s.VideoQuestionsPlayed >= DemoMaxVideoQuestions {
		return nil, ErrDemoVideoQuestionLimit
	}
	return func() error {
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set(s.VideoQuestionsPlayed+1, "videoQuestionsPlayed"))
	}, nil
}

// checkDemoGuest refuses a demo's third call-in guest (prompt and accept).
func checkDemoGuest(s *dbo4qnastage.ShowDbo) error {
	if s.IsDemo() && s.CallInsAired >= DemoMaxGuests {
		return ErrDemoGuestLimit
	}
	return nil
}

// withDemoCaps adds a live demo's caps to its answer.
func withDemoCaps(p *PlannedShow, s *dbo4qnastage.ShowDbo) {
	if p != nil {
		p.DemoCaps = demoCaps(s)
	}
}

// demoCaps is a live demo's caps left; nil for any other show.
func demoCaps(s *dbo4qnastage.ShowDbo) *DemoCaps {
	if !s.IsDemo() || s.State != dbo4qnastage.ShowStateLive {
		return nil
	}
	return &DemoCaps{VideoQuestionsLeft: max(0, DemoMaxVideoQuestions-s.VideoQuestionsPlayed), GuestsLeft: max(0, DemoMaxGuests-s.CallInsAired)}
}
