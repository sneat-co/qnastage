package facade4askstage

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// RoleHolderBrief is one Calendarius role holder with its contact brief's name.
type RoleHolderBrief struct {
	ContactID string
	Name      string
}

// StaffRoleHolderBriefs is the staff-grant port's optional list of a show's
// holders of a role with their contact names, read in the caller's session.
// Without it the viewer list is unavailable.
type StaffRoleHolderBriefs interface {
	RoleHolderBriefs(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, role string) ([]RoleHolderBrief, error)
}

// ShowViewer is one viewer as the show's people screen lists them.
type ShowViewer struct {
	ContactID string `json:"contactID"`
	Name      string `json:"name"`
}

// ShowViewersAnswer is GET show_viewers: the show's viewers and their limit
// (20, a demo 2). Nothing is stored for it.
type ShowViewersAnswer struct {
	Viewers []ShowViewer `json:"viewers"`
	Limit   int          `json:"limit"`
}

// ShowViewersByCode lists a video show's viewers (L35) for its host or a
// Space owner or admin, the people who may add or remove them; anyone else
// gets ErrShowNotFound.
func (f *Facade) ShowViewersByCode(ctx context.Context, caller Caller, code string) (*ShowViewersAnswer, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if !validCode(code) {
		return nil, ErrShowNotFound
	}
	var answer *ShowViewersAnswer
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		s := new(dbo4askstage.ShowDbo)
		show, err := resolvePrivateShow(ctx, tx, code, s)
		if err != nil {
			return err
		}
		if err := f.viewerGrantAuthority(ctx, tx, show, caller, ParticipantRoleViewer); err != nil {
			var refusal staffGrantRefusal
			if errors.As(err, &refusal) {
				return ErrShowNotFound
			}
			return err
		}
		if s.LevelKind() != dbo4askstage.LevelVideo {
			return ErrInvalidState // a text show has no viewers
		}
		reader, ok := f.staffGrants.(StaffRoleHolderBriefs)
		if !ok {
			return ErrCalendarUnavailable
		}
		holders, err := reader.RoleHolderBriefs(ctx, tx, show, ParticipantRoleViewer)
		if err != nil {
			return err
		}
		answer = &ShowViewersAnswer{Viewers: make([]ShowViewer, 0, len(holders)), Limit: MaxViewers}
		if s.IsDemo() {
			answer.Limit = DemoMaxViewers
		}
		for _, h := range holders {
			answer.Viewers = append(answer.Viewers, ShowViewer{ContactID: h.ContactID, Name: h.Name})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}
