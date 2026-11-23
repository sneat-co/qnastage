// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/stretchr/testify/require"
)

// guestInvitesFake is an in-memory Invitus: single-use invites with a PIN.
type guestInvitesFake struct {
	invites                                 map[string]*GuestInviteRecord
	n                                       int
	listErr, mintErr, revokeErr, resolveErr error
	claimErr, admitErr                      error
	forgeClaim                              func(*GuestInviteRecord) // tampers with Claim's answer
	admitted                                []string
	// db runs AdmitGuest's grant transaction; beforeGrant runs just before it
	// (a racing revoke); acceptedErr faults the in-transaction re-read.
	db          dal.DB
	beforeGrant func()
	acceptedErr error
	grantTx     dal.ReadSession
}

func newGuestInvites() *guestInvitesFake {
	return &guestInvitesFake{invites: map[string]*GuestInviteRecord{}}
}

func (g *guestInvitesFake) Mint(_ context.Context, show dal4amastage.ShowRef, inviterUID, requestID string) (GuestInviteRecord, error) {
	if g.mintErr != nil {
		return GuestInviteRecord{}, g.mintErr
	}
	g.n++
	r := &GuestInviteRecord{InviteID: fmt.Sprintf("inv%d", g.n), Pin: "pin-" + requestID, Show: show, InviterUID: inviterUID,
		Status: GuestInvitePending, Created: time.Date(2026, 11, 19, 10, g.n, 0, 0, time.UTC)}
	g.invites[r.InviteID] = r
	return *r, nil
}

func (g *guestInvitesFake) List(_ context.Context, show dal4amastage.ShowRef) ([]GuestInviteRecord, error) {
	if g.listErr != nil {
		return nil, g.listErr
	}
	var out []GuestInviteRecord
	for i := 1; i <= g.n; i++ {
		if r, ok := g.invites[fmt.Sprintf("inv%d", i)]; ok && r.Show == show {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (g *guestInvitesFake) Revoke(_ context.Context, show dal4amastage.ShowRef, inviteID string) error {
	if g.revokeErr != nil {
		return g.revokeErr
	}
	r, ok := g.invites[inviteID]
	if !ok || r.Show != show {
		return ErrGuestInviteInvalid
	}
	r.Status = GuestInviteRevoked
	return nil
}

func (g *guestInvitesFake) Resolve(_ context.Context, inviteID, pin string) (GuestInviteRecord, error) {
	if g.resolveErr != nil {
		return GuestInviteRecord{}, g.resolveErr
	}
	r, ok := g.invites[inviteID]
	if !ok || r.Pin != pin {
		return GuestInviteRecord{}, ErrGuestInviteInvalid
	}
	return *r, nil
}

func (g *guestInvitesFake) Claim(_ context.Context, inviteID, pin, userID string, accept bool) (GuestInviteRecord, error) {
	if g.claimErr != nil {
		return GuestInviteRecord{}, g.claimErr
	}
	r, ok := g.invites[inviteID]
	if !ok || r.Pin != pin {
		return GuestInviteRecord{}, ErrGuestInviteInvalid
	}
	switch {
	case r.ClaimedBy != "" && r.ClaimedBy != userID:
		return GuestInviteRecord{}, ErrGuestInviteClosed
	case r.ClaimedBy == "":
		r.ClaimedBy, r.Status = userID, GuestInviteDeclined
		if accept {
			r.Status = GuestInviteAccepted
		}
	}
	out := *r
	if g.forgeClaim != nil {
		g.forgeClaim(&out)
	}
	return out, nil
}

func (g *guestInvitesFake) AdmitGuest(ctx context.Context, show dal4amastage.ShowRef, inviterUID, guestUID string, stillAccepted func(context.Context, dal.ReadSession) error) error {
	if g.admitErr != nil {
		return g.admitErr
	}
	if g.beforeGrant != nil {
		g.beforeGrant()
	}
	if err := g.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		g.grantTx = tx
		return stillAccepted(ctx, tx)
	}); err != nil {
		return err
	}
	g.admitted = append(g.admitted, fmt.Sprintf("%s/%s:%s<-%s", show.SpaceID, show.ShowID, guestUID, inviterUID))
	return nil
}

func (g *guestInvitesFake) AcceptedInTx(_ context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, inviteID, userID string) error {
	if tx == nil || tx != g.grantTx {
		panic("not the grant transaction")
	}
	if g.acceptedErr != nil {
		return g.acceptedErr
	}
	r, ok := g.invites[inviteID]
	if !ok || r.Show != show || r.Status != GuestInviteAccepted || r.ClaimedBy != userID {
		return ErrGuestInviteClosed
	}
	return nil
}

// guestBriefsFixture is briefsFixture for the guest role.
type guestBriefsFixture struct {
	*staffFixture
	briefs []RoleHolderBrief
	err    error
}

func (b *guestBriefsFixture) RoleHolderBriefs(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, role string) ([]RoleHolderBrief, error) {
	if role != ParticipantRoleGuest {
		panic(role)
	}
	return b.briefs, b.err
}

type guestEnv struct {
	db   dal.DB
	f    *Facade
	g    *guestInvitesFake
	b    *guestBriefsFixture
	code string
}

func newGuestEnv(t *testing.T) *guestEnv {
	t.Helper()
	db, _, p, r := staffSeed(t)
	e := &guestEnv{db: db, g: newGuestInvites(), b: &guestBriefsFixture{staffFixture: p}, code: r.Code}
	e.g.db = db
	e.put(t, dbo4amastage.ShowStateLive)
	e.f = NewFacade(db, Options{StaffGrants: e.b, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles(), GuestInvites: e.g, GuestAdmission: e.g, GuestInviteTxReader: e.g})
	return e
}

func (e *guestEnv) put(t *testing.T, state string) {
	putShow(t, e.db, testShow, &dbo4amastage.ShowDbo{Code: e.code, State: state, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
}

func (e *guestEnv) mint(t *testing.T) GuestInviteRef {
	t.Helper()
	a, err := e.f.CreateGuestInviteByCode(t.Context(), organiser, GuestInviteRequest{Code: e.code, RequestID: fmt.Sprintf("rq%d", e.g.n+1)})
	require.NoError(t, err)
	return GuestInviteRef{Code: e.code, InviteID: a.InviteID, Pin: a.Pin}
}

var (
	guestUser  = Caller{UserID: "u_guest", FullSignIn: true}
	otherGuest = Caller{UserID: "u_v1", FullSignIn: true}
)

// create_guest_invite: only the show's host or a Space owner or admin mints a
// link, on a show not over; at most 20 live invites.
func TestCreateGuestInviteByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	// A host from outside the Space cannot invite: Calendarius re-checks the
	// inviter as a Space user at accept, so the link could never be used.
	_, err := e.f.CreateGuestInviteByCode(ctx, hostUser, GuestInviteRequest{Code: e.code, RequestID: "rq-outsider"})
	require.ErrorIs(t, err, ErrForbidden)
	for _, c := range []Caller{organiser} {
		a, err := e.f.CreateGuestInviteByCode(ctx, c, GuestInviteRequest{Code: e.code, RequestID: "rq-" + c.UserID})
		require.NoError(t, err)
		require.Equal(t, GuestInvitePending, a.Status)
		require.Equal(t, "pin-rq-"+c.UserID, a.Pin)
		require.False(t, a.Created.IsZero())
		require.Equal(t, c.UserID, e.g.invites[a.InviteID].InviterUID)
	}
	for _, c := range []Caller{modUser, {UserID: "u_stranger"}} {
		_, err := e.f.CreateGuestInviteByCode(ctx, c, GuestInviteRequest{Code: e.code, RequestID: "rq"})
		require.ErrorIs(t, err, ErrShowNotFound, c.UserID)
	}
	for _, rid := range []string{"", strings.Repeat("r", MaxRequestIDBytes+1)} {
		_, err := e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: rid})
		require.ErrorIs(t, err, ErrBadRequest)
	}
	_, err = e.f.CreateGuestInviteByCode(ctx, Caller{}, GuestInviteRequest{Code: e.code, RequestID: "rq"})
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: "!", RequestID: "rq"})
	require.ErrorIs(t, err, ErrShowNotFound)
	bare := NewFacade(e.db, Options{StaffGrants: e.b, SpaceRoles: defaultSpaceRoles(), GuestInvites: e.g}) // no admission port
	_, err = bare.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq"})
	require.ErrorIs(t, err, ErrGuestInvitesUnavailable)
	bare = NewFacade(e.db, Options{StaffGrants: e.b, SpaceRoles: defaultSpaceRoles(), GuestAdmission: e.g}) // no invites port
	_, err = bare.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq"})
	require.ErrorIs(t, err, ErrGuestInvitesUnavailable)
	e.g.listErr = errFault
	_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq"})
	require.ErrorIs(t, err, errFault)
	e.g.listErr, e.g.mintErr = nil, errFault
	_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq"})
	require.ErrorIs(t, err, errFault)
	e.g.mintErr = nil
	// 20 live: one minted above plus 19; an accepted invite is live, a revoked one is not
	for range MaxGuestInvites - 1 {
		e.mint(t)
	}
	e.g.invites["inv1"].Status = GuestInviteAccepted
	_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq-over"})
	require.ErrorIs(t, err, ErrGuestInviteLimit)
	e.g.invites["inv2"].Status = GuestInviteRevoked
	_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq-over"})
	require.NoError(t, err)
	for _, state := range []string{dbo4amastage.ShowStateEnded, dbo4amastage.ShowStateCancelled} {
		e.put(t, state)
		_, err = e.f.CreateGuestInviteByCode(ctx, organiser, GuestInviteRequest{Code: e.code, RequestID: "rq"})
		require.ErrorIs(t, err, ErrInvalidState, state)
	}
}

// show_guests: invites newest first with the PIN on pending ones only, and
// the current guests; managers only.
func TestShowGuestsByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	first, second := e.mint(t), e.mint(t)
	e.g.invites[first.InviteID].Status = GuestInviteAccepted
	e.b.briefs = []RoleHolderBrief{{ContactID: "c-guest", Name: "Gus"}}
	e.f.callInTurns, e.f.callInEntitlements, e.f.broadcastWithdrawal = &stageFake{}, &accessFake{}, &consentFake{}
	a, err := e.f.ShowGuestsByCode(ctx, hostUser, e.code)
	require.NoError(t, err)
	require.Equal(t, &ShowGuestsAnswer{
		Invites: []GuestInviteAnswer{
			{InviteID: second.InviteID, Pin: second.Pin, Status: GuestInvitePending, Created: e.g.invites[second.InviteID].Created},
			{InviteID: first.InviteID, Status: GuestInviteAccepted, Created: e.g.invites[first.InviteID].Created},
		},
		Guests: []ShowGuest{{ContactID: "c-guest", Name: "Gus", Broadcast: "absent"}},
		Limit:  MaxGuestInvites,
	}, a)
	_, err = e.f.ShowGuestsByCode(ctx, modUser, e.code)
	require.ErrorIs(t, err, ErrShowNotFound)
	e.g.listErr = errFault
	_, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.ErrorIs(t, err, errFault)
	e.g.listErr, e.b.err = nil, errFault
	_, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.ErrorIs(t, err, errFault)
	noNames := NewFacade(e.db, Options{StaffGrants: e.b.staffFixture, SpaceRoles: defaultSpaceRoles(), GuestInvites: e.g, GuestAdmission: e.g, CallInTurns: &stageFake{}, CallInEntitlements: &accessFake{}, BroadcastConsentWithdrawal: &consentFake{}})
	_, err = noNames.ShowGuestsByCode(ctx, organiser, e.code)
	require.ErrorIs(t, err, ErrCalendarUnavailable)
	e.b.err, e.b.briefs, e.g.invites = nil, nil, map[string]*GuestInviteRecord{}
	a, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.NoError(t, err)
	require.Equal(t, &ShowGuestsAnswer{Invites: []GuestInviteAnswer{}, Guests: []ShowGuest{}, Limit: MaxGuestInvites}, a)
}

// revoke_guest_invite: managers revoke one of the show's invites.
func TestRevokeGuestInviteByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	ref := e.mint(t)
	require.ErrorIs(t, e.f.RevokeGuestInviteByCode(ctx, modUser, ref), ErrShowNotFound)
	for _, id := range []string{"", strings.Repeat("i", MaxRequestIDBytes+1)} {
		require.ErrorIs(t, e.f.RevokeGuestInviteByCode(ctx, organiser, GuestInviteRef{Code: e.code, InviteID: id}), ErrBadRequest)
	}
	require.NoError(t, e.f.RevokeGuestInviteByCode(ctx, hostUser, GuestInviteRef{Code: e.code, InviteID: ref.InviteID}))
	require.Equal(t, GuestInviteRevoked, e.g.invites[ref.InviteID].Status)
	e.g.revokeErr = errFault
	require.ErrorIs(t, e.f.RevokeGuestInviteByCode(ctx, organiser, ref), errFault)
}

// A presented invite must be a genuine invite of the code's show.
func TestGuestInviteByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	ref := e.mint(t)
	v, err := e.f.GuestInviteByCode(ctx, guestUser, ref)
	require.NoError(t, err)
	require.Equal(t, &GuestInviteView{Status: GuestInvitePending}, v)
	_, err = e.f.GuestInviteByCode(ctx, Caller{}, ref)
	require.ErrorIs(t, err, ErrUnauthenticated)
	long := strings.Repeat("x", MaxRequestIDBytes+1)
	for _, bad := range []GuestInviteRef{
		{Code: "!", InviteID: ref.InviteID, Pin: ref.Pin},
		{Code: e.code, Pin: ref.Pin},
		{Code: e.code, InviteID: ref.InviteID},
		{Code: e.code, InviteID: long, Pin: ref.Pin},
		{Code: e.code, InviteID: ref.InviteID, Pin: long},
		{Code: "zzzzzz", InviteID: ref.InviteID, Pin: ref.Pin}, // no such show
		{Code: e.code, InviteID: ref.InviteID, Pin: "wrong"},
		{Code: e.code, InviteID: "unknown", Pin: ref.Pin},
	} {
		_, err = e.f.GuestInviteByCode(ctx, guestUser, bad)
		require.ErrorIs(t, err, ErrGuestInviteInvalid, bad)
	}
	bare := NewFacade(e.db, Options{})
	_, err = bare.GuestInviteByCode(ctx, guestUser, ref)
	require.ErrorIs(t, err, ErrGuestInvitesUnavailable)
	// another show's invite presented with this show's code
	other := dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "other_show"}
	e.g.invites["foreign"] = &GuestInviteRecord{InviteID: "foreign", Pin: "p", Show: other, Status: GuestInvitePending}
	_, err = e.f.GuestInviteByCode(ctx, guestUser, GuestInviteRef{Code: e.code, InviteID: "foreign", Pin: "p"})
	require.ErrorIs(t, err, ErrGuestInviteInvalid)
	e.g.resolveErr = errFault
	_, err = e.f.GuestInviteByCode(ctx, guestUser, ref)
	require.ErrorIs(t, err, errFault)
	e.g.resolveErr = nil
	// a code whose claim is malformed is a fault, not "invalid"
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := slugs.Claim(ctx, tx, showSlugNamespace(), "cccccc", "no-separator", const4amastage.ShowSlugKind)
		return err
	}))
	_, err = e.f.GuestInviteByCode(ctx, guestUser, GuestInviteRef{Code: "cccccc", InviteID: ref.InviteID, Pin: ref.Pin})
	require.ErrorIs(t, err, errMalformedTarget)
	// once claimed: "mine" to the claimant, "claimed" to anyone else
	e.g.invites[ref.InviteID].ClaimedBy, e.g.invites[ref.InviteID].Status = guestUser.UserID, GuestInviteAccepted
	v, err = e.f.GuestInviteByCode(ctx, guestUser, ref)
	require.NoError(t, err)
	require.Equal(t, &GuestInviteView{Status: GuestInviteAccepted, Mine: true}, v)
	v, err = e.f.GuestInviteByCode(ctx, viewer1, ref)
	require.NoError(t, err)
	require.Equal(t, &GuestInviteView{Status: "claimed"}, v)
}

// accept_guest_invite admits only after this caller's own accepted claim;
// a revoked, expired or someone else's invite never admits.
func TestAcceptGuestInviteByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	ref := e.mint(t)
	v, err := e.f.AcceptGuestInviteByCode(ctx, guestUser, ref)
	require.NoError(t, err)
	require.Equal(t, &GuestInviteView{Status: GuestInviteAccepted, Mine: true}, v)
	want := []string{string(testShow.SpaceID) + "/" + testShow.ShowID + ":u_guest<-" + organiser.UserID}
	require.Equal(t, want, e.g.admitted)
	// a repeat by the same user is idempotent and admits again (retry)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, ref)
	require.NoError(t, err)
	require.Len(t, e.g.admitted, 2)
	// someone else: closed, nothing admitted
	_, err = e.f.AcceptGuestInviteByCode(ctx, otherGuest, ref)
	require.ErrorIs(t, err, ErrGuestInviteClosed)
	require.Len(t, e.g.admitted, 2)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, GuestInviteRef{Code: e.code, InviteID: ref.InviteID, Pin: "wrong"})
	require.ErrorIs(t, err, ErrGuestInviteInvalid)

	for _, status := range []string{GuestInviteRevoked, GuestInviteExpired} {
		r := e.mint(t)
		e.g.invites[r.InviteID].Status = status
		_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, r)
		require.ErrorIs(t, err, ErrGuestInviteClosed, status)
	}
	// declined first, then accepted: still declined, nothing admitted
	r := e.mint(t)
	v, err = e.f.DeclineGuestInviteByCode(ctx, guestUser, r)
	require.NoError(t, err)
	require.Equal(t, &GuestInviteView{Status: GuestInviteDeclined, Mine: true}, v)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, r)
	require.ErrorIs(t, err, ErrGuestInviteClosed)
	require.Len(t, e.g.admitted, 2)
	// a Claim answer that is not this caller's or not this show's never admits
	for _, forge := range []func(*GuestInviteRecord){
		func(r *GuestInviteRecord) { r.ClaimedBy = "u_other" },
		func(r *GuestInviteRecord) { r.Show.ShowID = "other_show" },
	} {
		e.g.forgeClaim = forge
		_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, e.mint(t))
		require.ErrorIs(t, err, ErrGuestInviteClosed)
	}
	e.g.forgeClaim = nil
	require.Len(t, e.g.admitted, 2)
	e.g.claimErr = errFault
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, e.mint(t))
	require.ErrorIs(t, err, errFault)
	e.g.claimErr, e.g.admitErr = nil, errFault
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, e.mint(t))
	require.ErrorIs(t, err, errFault)
	e.g.admitErr = nil
	_, err = e.f.AcceptGuestInviteByCode(ctx, Caller{}, ref)
	require.ErrorIs(t, err, ErrUnauthenticated)
	// an anonymous (not full) sign-in may not answer an invite
	anon := Caller{UserID: "u_anon"}
	_, err = e.f.AcceptGuestInviteByCode(ctx, anon, e.mint(t))
	require.ErrorIs(t, err, ErrGuestInviteNeedsAccount)
	_, err = e.f.DeclineGuestInviteByCode(ctx, anon, e.mint(t))
	require.ErrorIs(t, err, ErrGuestInviteNeedsAccount)
	last := e.mint(t)
	// a show still being planned: not yet
	e.put(t, dbo4amastage.ShowStatePlanning)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, last)
	require.ErrorIs(t, err, ErrGuestInviteNotYet)
	_, err = e.f.DeclineGuestInviteByCode(ctx, guestUser, last)
	require.ErrorIs(t, err, ErrGuestInviteNotYet)
	e.put(t, dbo4amastage.ShowStateEnded)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, last)
	require.ErrorIs(t, err, ErrInvalidState)
	_, err = e.f.DeclineGuestInviteByCode(ctx, guestUser, last)
	require.ErrorIs(t, err, ErrInvalidState)
}

// guestEntitlements answers a caller's show roles.
type guestEntitlements struct {
	CallInEntitlements
	roles []string
	err   error
}

func (g *guestEntitlements) Read(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (CallInAccess, error) {
	return CallInAccess{ContactID: "c-guest", Roles: g.roles}, g.err
}

// give_guest_broadcast_consent: only a holder of the guest role records yes,
// with the caller notice.
func TestGuestBroadcastConsentByCode(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	c := &callInConsentFake{}
	ent := &guestEntitlements{roles: []string{ParticipantRoleGuest}}
	e.f.callInConsents, e.f.callInWording, e.f.callInEntitlements = c, CallerBroadcastNoticeID, ent
	a, err := e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.NoError(t, err)
	require.Equal(t, &MyBroadcastConsentAnswer{Consent: "yes"}, a)
	require.Equal(t, 1, c.applies)

	_, err = e.f.GuestBroadcastConsentByCode(ctx, Caller{}, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.GuestBroadcastConsentByCode(ctx, Caller{UserID: "bad id"}, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, "other-wording")
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, "!", CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, "zzzzzz", CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrShowNotFound)

	e.f.callInEntitlements = nil
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrCallInUnavailable)
	e.f.callInEntitlements, e.f.callInConsents = ent, nil
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrCallInUnavailable)
	e.f.callInConsents = c

	ent.err = ErrForbidden // no role on the show
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrShowNotFound)
	ent.err = errFault
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, errFault)
	ent.err, ent.roles = nil, []string{ParticipantRoleViewer, ParticipantRoleSpeaker} // not a guest
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrShowNotFound)
	ent.roles = []string{ParticipantRoleGuest}

	c.prepareErr = errFault
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, errFault)
	c.prepareErr = nil
	for _, st := range []CallInConsentState{{Removed: true}, {Revoked: true}} {
		c.state = st
		_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
		require.ErrorIs(t, err, ErrForbidden)
	}
	c.state, c.nilApply = CallInConsentState{}, true
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrCallInUnavailable)
	c.nilApply, c.applyErr = false, errFault
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, errFault)
	c.applyErr = nil
	e.put(t, dbo4amastage.ShowStateEnded)
	_, err = e.f.GuestBroadcastConsentByCode(ctx, guestUser, e.code, CallerBroadcastNoticeID)
	require.ErrorIs(t, err, ErrInvalidState)
	require.Equal(t, 2, c.applies) // the success and the failed write only
}

// revoke_staff_role removes a guest with the viewer's authority; grant_staff_role
// never grants "guest" (only an accepted invite does).
func TestRevokeGuestRole(t *testing.T) {
	db, _, p, r := staffSeed(t)
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: r.Code, State: dbo4amastage.ShowStateLive, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
	rv := &revokingFixture{staffFixture: p}
	g := newGuestInvites()
	f := NewFacade(db, Options{StaffGrants: rv, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles(), GuestInvites: g, GuestAdmission: g,
		CallInTurns: &stageFake{}, CallInEntitlements: &accessFake{}, GuestRemoval: &stageFake{}})
	r.Role = ParticipantRoleGuest
	for _, c := range []Caller{organiser, hostUser} {
		a, err := f.RevokeStaffRoleByCode(t.Context(), c, r)
		require.NoError(t, err)
		require.Equal(t, &StaffGrantAnswer{ContactID: r.ContactID, Role: ParticipantRoleGuest}, a)
	}
	require.Equal(t, []string{"contact1/guest", "contact1/guest"}, rv.revoked)
	_, err := f.RevokeStaffRoleByCode(t.Context(), modUser, r)
	require.ErrorIs(t, err, ErrShowNotFound) // not a manager
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrBadRequest)
	require.Len(t, rv.revoked, 2)
	require.Equal(t, 2, p.applied)
}

// guestContacts resolves a user to their contact on the show.
type guestContacts struct {
	CallInEntitlements
	contacts map[string]string
	errs     map[string]error
}

func (g *guestContacts) Read(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, uid string) (CallInAccess, error) {
	if err := g.errs[uid]; err != nil {
		return CallInAccess{}, err
	}
	return CallInAccess{ContactID: g.contacts[uid], Roles: []string{ParticipantRoleGuest}}, nil
}

// Removing a guest (revoke_staff_role, role guest) also revokes the accepted
// invites they claimed, so their old link cannot admit them again (B1).
func TestRevokeGuestRoleRevokesTheirInvites(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	rv := &revokingFixture{staffFixture: e.b.staffFixture}
	f := NewFacade(e.db, Options{StaffGrants: rv, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles(), GuestInvites: e.g, GuestAdmission: e.g, GuestInviteTxReader: e.g,
		CallInTurns: &stageFake{}, GuestRemoval: &stageFake{}})
	ent := &guestContacts{contacts: map[string]string{guestUser.UserID: "contact1", "u_other": "c-other"}, errs: map[string]error{"u_gone": ErrForbidden}}
	f.callInEntitlements = ent
	mine := e.mint(t)
	_, err := f.AcceptGuestInviteByCode(ctx, guestUser, mine)
	require.NoError(t, err)
	others := e.mint(t)
	e.g.invites[others.InviteID].Status, e.g.invites[others.InviteID].ClaimedBy = GuestInviteAccepted, "u_other"
	gone := e.mint(t)
	e.g.invites[gone.InviteID].Status, e.g.invites[gone.InviteID].ClaimedBy = GuestInviteAccepted, "u_gone"
	pending := e.mint(t)
	r := StaffGrantRequest{Code: e.code, ContactID: "contact1", Role: ParticipantRoleGuest}

	_, err = f.RevokeStaffRoleByCode(ctx, modUser, r) // not a manager
	require.ErrorIs(t, err, ErrShowNotFound)
	e.g.listErr = errFault
	_, err = f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorIs(t, err, errFault)
	e.g.listErr, ent.errs["u_other"] = nil, errFault
	_, err = f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorIs(t, err, errFault)
	delete(ent.errs, "u_other")
	e.g.revokeErr = errFault
	_, err = f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorIs(t, err, errFault)
	e.g.revokeErr = nil
	for _, id := range []string{mine.InviteID, others.InviteID, gone.InviteID} {
		require.Equal(t, GuestInviteAccepted, e.g.invites[id].Status, id)
	}
	require.Empty(t, rv.revoked)

	a, err := f.RevokeStaffRoleByCode(ctx, hostUser, r)
	require.NoError(t, err)
	require.Equal(t, &StaffGrantAnswer{ContactID: "contact1", Role: ParticipantRoleGuest}, a)
	require.Equal(t, []string{"contact1/guest"}, rv.revoked)
	require.Equal(t, GuestInviteRevoked, e.g.invites[mine.InviteID].Status)
	require.Equal(t, GuestInviteAccepted, e.g.invites[others.InviteID].Status) // another guest's
	require.Equal(t, GuestInviteAccepted, e.g.invites[gone.InviteID].Status)   // no role any more: skipped
	require.Equal(t, GuestInvitePending, e.g.invites[pending.InviteID].Status)
	_, err = f.AcceptGuestInviteByCode(ctx, guestUser, mine) // the old link no longer admits
	require.ErrorIs(t, err, ErrGuestInviteClosed)
	require.Len(t, e.g.admitted, 1)
}
