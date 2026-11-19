package facade4askstage

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type briefsFixture struct {
	*staffFixture
	briefs []RoleHolderBrief
	err    error
}

func (b *briefsFixture) RoleHolderBriefs(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, role string) ([]RoleHolderBrief, error) {
	if role != ParticipantRoleViewer {
		panic(role)
	}
	return b.briefs, b.err
}

// show_viewers: the host or a Space owner or admin sees the viewers and the
// limit; a moderator or a stranger gets not found.
func TestShowViewersByCode(t *testing.T) {
	db, _, p, r := staffSeed(t)
	put := func(level *dbo4askstage.ShowLevel) {
		putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: r.Code, State: dbo4askstage.ShowStateLive, Level: level})
	}
	put(&dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo})
	b := &briefsFixture{staffFixture: p, briefs: []RoleHolderBrief{{ContactID: "c1", Name: "Ann"}}}
	f := NewFacade(db, Options{StaffGrants: b, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()})
	ctx := t.Context()
	for _, c := range []Caller{organiser, hostUser} {
		a, err := f.ShowViewersByCode(ctx, c, r.Code)
		require.NoError(t, err)
		require.Equal(t, &ShowViewersAnswer{Viewers: []ShowViewer{{ContactID: "c1", Name: "Ann"}}, Limit: MaxViewers}, a)
	}
	for _, c := range []Caller{modUser, {UserID: "u_stranger"}} {
		_, err := f.ShowViewersByCode(ctx, c, r.Code)
		require.ErrorIs(t, err, ErrShowNotFound, c.UserID)
	}
	_, err := f.ShowViewersByCode(ctx, Caller{}, r.Code)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = f.ShowViewersByCode(ctx, organiser, "!")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = f.ShowViewersByCode(ctx, organiser, "zzzzzz") // no such code
	require.ErrorIs(t, err, ErrShowNotFound)
	b.err = errFault
	_, err = f.ShowViewersByCode(ctx, organiser, r.Code)
	require.ErrorIs(t, err, errFault)
	b.err, b.briefs = nil, nil
	put(&dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true})
	a, err := f.ShowViewersByCode(ctx, organiser, r.Code)
	require.NoError(t, err)
	require.Equal(t, &ShowViewersAnswer{Viewers: []ShowViewer{}, Limit: DemoMaxViewers}, a)
	put(nil) // a text show
	_, err = f.ShowViewersByCode(ctx, organiser, r.Code)
	require.ErrorIs(t, err, ErrInvalidState)
	put(&dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo})
	g := NewFacade(db, Options{StaffGrants: p, SpaceRoles: defaultSpaceRoles()}) // no names port
	_, err = g.ShowViewersByCode(ctx, organiser, r.Code)
	require.ErrorIs(t, err, ErrCalendarUnavailable)
	h := NewFacade(db, Options{StaffGrants: b, SpaceRoles: &fakeSpaceRoles{err: errFault}})
	_, err = h.ShowViewersByCode(ctx, organiser, r.Code)
	var unavailable staffGrantUnavailable // answered 503, its cause only logged
	require.ErrorAs(t, err, &unavailable)
}

type searchFixture struct {
	fakeContacts
	found []RoleHolderBrief
	err   error
	got   string
	limit int
}

func (s *searchFixture) SearchContacts(_ context.Context, _ coretypes.SpaceID, q string, limit int) ([]RoleHolderBrief, error) {
	s.got, s.limit = q, limit
	return s.found, s.err
}

type searchingGrants struct {
	*staffFixture
	*searchFixture
}

// show_contacts: the host or a Space owner or admin searches the Space's
// people to pick viewers; others get not found; at most 20 answers.
func TestShowContactsByCode(t *testing.T) {
	db, _, p, r := staffSeed(t)
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: r.Code, State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	many := make([]RoleHolderBrief, 25)
	for i := range many {
		many[i] = RoleHolderBrief{ContactID: "c", Name: "Ann"}
	}
	search := &searchFixture{found: many}
	f := NewFacade(db, Options{StaffGrants: p, Contacts: search, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()})
	ctx := t.Context()
	a, err := f.ShowContactsByCode(ctx, hostUser, r.Code, "An")
	require.NoError(t, err)
	require.Len(t, a.Contacts, ShowContactsMax)
	require.Equal(t, ShowViewer{ContactID: "c", Name: "Ann"}, a.Contacts[0])
	require.Equal(t, "An", search.got)
	require.Equal(t, ShowContactsMax, search.limit)
	_, err = f.ShowContactsByCode(ctx, modUser, r.Code, "An")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, "A")
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = f.ShowContactsByCode(ctx, Caller{}, r.Code, "An")
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = f.ShowContactsByCode(ctx, organiser, "!", "An")
	require.ErrorIs(t, err, ErrShowNotFound)
	search.err = errFault
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, "An")
	require.ErrorIs(t, err, errFault)
	// the search may also come with the staff-grant port; without any: 503
	search.err, search.found = nil, nil
	g := NewFacade(db, Options{StaffGrants: searchingGrants{p, search}, SpaceRoles: defaultSpaceRoles()})
	a, err = g.ShowContactsByCode(ctx, organiser, r.Code, "Zo")
	require.NoError(t, err)
	require.Equal(t, &ShowContactsAnswer{Contacts: []ShowViewer{}}, a)
	h := NewFacade(db, Options{StaffGrants: p, SpaceRoles: defaultSpaceRoles()})
	_, err = h.ShowContactsByCode(ctx, organiser, r.Code, "Zo")
	require.ErrorIs(t, err, ErrCalendarUnavailable)
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: r.Code, State: dbo4askstage.ShowStateLive})
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, "An")
	require.ErrorIs(t, err, ErrInvalidState)
}
