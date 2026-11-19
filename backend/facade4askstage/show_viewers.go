package facade4askstage

import (
	"context"
	"errors"

	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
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
		show, s, err := f.viewerManagerShow(ctx, tx, caller, code)
		if err != nil {
			return err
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

// SpaceContactSearch is an optional port (on the Contacts or the staff-grant
// port) the host implements over Contactus: the Space's members and
// contacts whose name matches q, at most limit. It holds no product rules.
type SpaceContactSearch interface {
	SearchContacts(ctx context.Context, space coretypes.SpaceID, q string, limit int) ([]RoleHolderBrief, error)
}

// Show contact search bounds.
const (
	ShowContactsMinQuery = 2
	ShowContactsMax      = 20
)

// ShowContactsAnswer is GET show_contacts: the people the host can pick.
type ShowContactsAnswer struct {
	Contacts []ShowViewer `json:"contacts"`
}

// ShowContactsByCode searches the show's Space members and contacts, so the
// host can pick viewers ("Host adds viewers", L35), with show_viewers'
// authority: the show's host or a Space owner or admin; anyone else gets
// ErrShowNotFound. q is at least 2 characters; at most 20 answers.
func (f *Facade) ShowContactsByCode(ctx context.Context, caller Caller, code, q string) (*ShowContactsAnswer, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if !validCode(code) {
		return nil, ErrShowNotFound
	}
	if utf8.RuneCountInString(q) < ShowContactsMinQuery {
		return nil, ErrBadRequest
	}
	var show dal4askstage.ShowRef
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		show, _, err = f.viewerManagerShow(ctx, tx, caller, code)
		return err
	})
	if err != nil {
		return nil, err
	}
	search, ok := f.contacts.(SpaceContactSearch)
	if !ok {
		if search, ok = f.staffGrants.(SpaceContactSearch); !ok {
			return nil, ErrCalendarUnavailable
		}
	}
	found, err := search.SearchContacts(ctx, show.SpaceID, q, ShowContactsMax)
	if err != nil {
		return nil, err
	}
	answer := &ShowContactsAnswer{Contacts: make([]ShowViewer, 0, min(len(found), ShowContactsMax))}
	for _, c := range found[:min(len(found), ShowContactsMax)] {
		answer.Contacts = append(answer.Contacts, ShowViewer{ContactID: c.ContactID, Name: c.Name})
	}
	return answer, nil
}

// viewerManagerShow resolves code to a video show the caller may manage
// viewers on (its host or a Space owner or admin).
func (f *Facade) viewerManagerShow(ctx context.Context, tx dal.ReadSession, caller Caller, code string) (dal4askstage.ShowRef, *dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	show, err := resolvePrivateShow(ctx, tx, code, s)
	if err != nil {
		return show, nil, err
	}
	if err := f.viewerGrantAuthority(ctx, tx, show, caller, ParticipantRoleViewer); err != nil {
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return show, nil, ErrShowNotFound
		}
		return show, nil, err
	}
	if s.LevelKind() != dbo4askstage.LevelVideo {
		return show, nil, ErrInvalidState // a text show has no viewers
	}
	return show, s, nil
}
