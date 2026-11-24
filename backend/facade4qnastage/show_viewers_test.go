package facade4qnastage

import (
	"context"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type briefsFixture struct {
	*staffFixture
	briefs []RoleHolderBrief
	err    error
}

func (b *briefsFixture) RoleHolderBriefs(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, role string) ([]RoleHolderBrief, error) {
	if role != ParticipantRoleViewer {
		panic(role)
	}
	return b.briefs, b.err
}

// show_viewers: the host or a Space owner or admin sees the viewers and the
// limit; a moderator or a stranger gets not found.
func TestShowViewersByCode(t *testing.T) {
	db, _, p, r := staffSeed(t)
	put := func(level *dbo4qnastage.ShowLevel) {
		putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: level})
	}
	put(&dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo})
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
	put(&dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true})
	a, err := f.ShowViewersByCode(ctx, organiser, r.Code)
	require.NoError(t, err)
	require.Equal(t, &ShowViewersAnswer{Viewers: []ShowViewer{}, Limit: DemoMaxViewers}, a)
	put(nil) // a text show
	_, err = f.ShowViewersByCode(ctx, organiser, r.Code)
	require.ErrorIs(t, err, ErrInvalidState)
	put(&dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo})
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

func (s *searchFixture) SearchContacts(_ context.Context, _ coretypes.SpaceID, filter ContactSearchFilter) ([]RoleHolderBrief, error) {
	if !filter.PersonsOnly {
		panic("show_contacts asks for persons only")
	}
	s.got, s.limit = filter.Query, filter.Limit
	return s.found, s.err
}

type searchingGrants struct {
	*staffFixture
	*searchFixture
}

// show_contacts: a Space member who is the host, owner or admin searches the
// Space's people (persons only) to pick viewers; others get not found; the
// query is 2 to 64 runes; at most 20 answers.
func TestShowContactsByCode(t *testing.T) {
	db, _, p, r := staffSeed(t)
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}})
	many := make([]RoleHolderBrief, 25)
	for i := range many {
		many[i] = RoleHolderBrief{ContactID: "c", Name: "Ann"}
	}
	search := &searchFixture{found: many}
	roles := defaultSpaceRoles()
	roles.roles[hostUser.UserID] = []string{SpaceRoleContributor} // a host who is a Space member
	f := NewFacade(db, Options{StaffGrants: p, Contacts: search, SpaceRoles: roles, Roles: defaultRoles()})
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
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, strings.Repeat("é", ShowContactsMaxQuery+1))
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, strings.Repeat("é", ShowContactsMaxQuery)) // 64 runes, 128 bytes
	require.NoError(t, err)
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
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive})
	_, err = f.ShowContactsByCode(ctx, organiser, r.Code, "An")
	require.ErrorIs(t, err, ErrInvalidState)
}

// A host from outside the Space may manage viewers by contact ID but never
// browse the Space's people; members through either reader may; read
// faults answer 503 (staffGrantUnavailable).
func TestShowContactsNeedsSpaceMember(t *testing.T) {
	db, _, p, r := staffSeed(t)
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}})
	search := &searchFixture{}
	ctx := t.Context()
	outsiderHost := staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "c-out", Roles: []string{ParticipantRoleHost}}, nil
	})
	member := func(a RoomMemberAccess, err error) RoomMemberAccessReader {
		return memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
			return a, err
		})
	}
	f := NewFacade(db, Options{StaffGrants: p, Contacts: search, RoomStaffAccess: outsiderHost, RoomMemberAccess: member(RoomMemberAccess{}, nil)})
	_, err := f.ShowViewersByCode(ctx, Caller{UserID: "u_out"}, r.Code) // show_viewers stays the show's own list
	require.ErrorIs(t, err, ErrCalendarUnavailable)                     // authorized; this port lists no names
	_, err = f.ShowContactsByCode(ctx, Caller{UserID: "u_out"}, r.Code, "An")
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Empty(t, search.got, "the search was asked for an outsider")

	// legacy readers: Space roles admit; no roles, or no Space-roles port, do not
	g := NewFacade(db, Options{StaffGrants: p, Contacts: search, RoomStaffAccess: outsiderHost, SpaceRoles: defaultSpaceRoles()})
	_, err = g.ShowContactsByCode(ctx, Caller{UserID: "u_out"}, r.Code, "An")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = g.ShowContactsByCode(ctx, organiser, r.Code, "An")
	require.NoError(t, err)
	// a host known only by participant roles, with no Space-roles port, is no member
	legacy := NewFacade(db, Options{StaffGrants: p, Contacts: search, Roles: defaultRoles()})
	_, err = legacy.ShowContactsByCode(ctx, hostUser, r.Code, "An")
	require.ErrorIs(t, err, ErrShowNotFound)
	// a member through the member reader may
	owner := NewFacade(db, Options{StaffGrants: p, Contacts: search, RoomMemberAccess: member(RoomMemberAccess{Member: true, ContactID: "c", Owner: true}, nil)})
	_, err = owner.ShowContactsByCode(ctx, organiser, r.Code, "An")
	require.NoError(t, err)
	// read faults answer 503 (staffGrantUnavailable), the way the grant does
	for name, faulty := range map[string]Options{
		"space roles":    {SpaceRoles: &fakeSpaceRoles{err: errFault}},
		"member reader":  {RoomMemberAccess: member(RoomMemberAccess{}, errFault)},
		"invalid member": {RoomMemberAccess: member(RoomMemberAccess{Member: true}, nil)},
	} {
		faulty.StaffGrants, faulty.Contacts = p, search
		_, err = NewFacade(db, faulty).ShowContactsByCode(ctx, organiser, r.Code, "An")
		var unavailable staffGrantUnavailable
		require.ErrorAs(t, err, &unavailable, name)
	}
}
