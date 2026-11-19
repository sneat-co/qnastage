// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

// stageFake is the Meetingus stage (CallInTurns) and its guest removal.
type stageFake struct {
	st                            CallInTurnStage
	readErr, prepareErr, applyErr error
	removalErr                    error
	forge                         func(*CallInStageWrite)
	writes                        int
	removed                       []string
	prepareTx, removalTx          dal.ReadSession
	removalActor                  string
	swept                         []dal4askstage.ShowRef
	sweepErr                      error
}

func (s *stageFake) SweepAfterGuestRemoval(_ context.Context, show dal4askstage.ShowRef) error {
	s.swept = append(s.swept, show)
	return s.sweepErr
}

// removalOnly is a GuestRemoval without the optional sweep.
type removalOnly struct{ GuestRemoval }

func (s *stageFake) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (CallInTurnStage, error) {
	return cloneCallInTurnStage(s.st), s.readErr
}

func (s *stageFake) plan(rev int, next CallInTurnStage, done func()) CallInStageWrite {
	next = cloneCallInTurnStage(next)
	next.Rev = rev + 1
	sw := CallInStageWrite{Stage: next, Apply: func(context.Context) error {
		if s.applyErr != nil {
			return s.applyErr
		}
		s.st = cloneCallInTurnStage(next)
		s.writes++
		if done != nil {
			done()
		}
		return nil
	}}
	if s.forge != nil {
		s.forge(&sw)
	}
	return sw
}

func (s *stageFake) Prepare(_ context.Context, tx dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, next CallInTurnStage) (CallInStageWrite, error) {
	s.prepareTx = tx
	if s.prepareErr != nil {
		return CallInStageWrite{}, s.prepareErr
	}
	return s.plan(rev, next, nil), nil
}

func (s *stageFake) PrepareGuestRemovalInTx(_ context.Context, tx dal.ReadwriteTransaction, _ dal4askstage.ShowRef, actor, uid string, rev int, next CallInTurnStage) (CallInStageWrite, error) {
	s.removalTx, s.removalActor = tx, actor
	if s.removalErr != nil {
		return CallInStageWrite{}, s.removalErr
	}
	return s.plan(rev, next, func() { s.removed = append(s.removed, uid) }), nil
}

// consentFake answers each user's broadcast consent.
type consentFake struct {
	BroadcastConsentWithdrawal
	of  map[string]BroadcastConsentSnapshot
	err error
}

func (c *consentFake) ReadOwnConsent(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, uid string) (BroadcastConsentSnapshot, error) {
	return c.of[uid], c.err
}

var consentYes = BroadcastConsentSnapshot{Present: true, Answer: "yes", At: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), Wording: CallerBroadcastNoticeID}

// accessFake answers each user's show access.
type accessFake struct {
	CallInEntitlements
	of   map[string]CallInAccess
	errs map[string]error
	txs  []dal.ReadSession
}

func (a *accessFake) Read(_ context.Context, tx dal.ReadSession, _ dal4askstage.ShowRef, uid string) (CallInAccess, error) {
	a.txs = append(a.txs, tx)
	if err := a.errs[uid]; err != nil {
		return CallInAccess{}, err
	}
	if v, ok := a.of[uid]; ok {
		return v, nil
	}
	return CallInAccess{}, ErrForbidden
}

type stageEnv struct {
	*guestEnv
	stage    *stageFake
	consent  *consentFake
	access   *accessFake
	notified []dal4askstage.ShowRef
	ref      GuestInviteRef
	t        *testing.T
}

const guestContact = "c_guest"

// newStageEnv is a live video show with one accepted guest (u_guest, contact
// c_guest, consent yes) and the show's host u_host.
func newStageEnv(t *testing.T) *stageEnv {
	t.Helper()
	e := &stageEnv{guestEnv: newGuestEnv(t), t: t}
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewControlsKey(testShow), &dbo4askstage.ControlsDbo{}))
	}))
	e.stage = &stageFake{st: CallInTurnStage{CallInStage: CallInStage{Rev: 3}, OnAir: []string{"u_host"}}}
	e.consent = &consentFake{of: map[string]BroadcastConsentSnapshot{guestUser.UserID: consentYes}}
	e.access = &accessFake{of: map[string]CallInAccess{
		hostUser.UserID:  {ContactID: "c_host", Roles: []string{ParticipantRoleHost}, CanHost: true},
		guestUser.UserID: {ContactID: guestContact, Roles: []string{ParticipantRoleGuest}},
	}, errs: map[string]error{}}
	e.f.callInTurns, e.f.callInEntitlements, e.f.broadcastWithdrawal, e.f.guestRemoval = e.stage, e.access, e.consent, e.stage
	e.f.videoInvalidated = func(_ context.Context, show dal4askstage.ShowRef) { e.notified = append(e.notified, show) }
	e.ref = e.mint(t)
	e.g.invites[e.ref.InviteID].Status, e.g.invites[e.ref.InviteID].ClaimedBy = GuestInviteAccepted, guestUser.UserID
	return e
}

func (e *stageEnv) set(on bool, rev int) (*GuestStageAnswer, error) {
	return e.f.SetGuestStageByCode(context.Background(), hostUser, GuestStageRequest{Code: e.code, ContactID: guestContact, OnStage: on, Rev: rev})
}

// set_guest_stage: the host puts the guest on and off stage at the current
// revision; repeats are idempotent; every success hints the video runtime once.
func TestSetGuestStageByCode(t *testing.T) {
	e := newStageEnv(t)
	a, err := e.set(true, 3)
	require.NoError(t, err)
	require.Equal(t, &GuestStageAnswer{ContactID: guestContact, OnStage: true, Rev: 4, Broadcast: "yes"}, a)
	require.Equal(t, []string{"u_host", guestUser.UserID}, e.stage.st.OnAir)
	require.Equal(t, []dal4askstage.ShowRef{testShow}, e.notified)
	// idempotent: already on, whatever rev
	a, err = e.set(true, 0)
	require.NoError(t, err)
	require.Equal(t, &GuestStageAnswer{ContactID: guestContact, OnStage: true, Rev: 4, Broadcast: "yes"}, a)
	require.Equal(t, 1, e.stage.writes)
	require.Len(t, e.notified, 1) // a no-op hints nothing
	// stale off
	_, err = e.set(false, 3)
	require.ErrorIs(t, err, ErrStale)
	require.Len(t, e.notified, 1)
	// off clears their turn too
	e.stage.st.Turn = &CallInRoomTurn{UserID: guestUser.UserID, PromptID: "p1"}
	e.consent.of[guestUser.UserID] = BroadcastConsentSnapshot{}
	a, err = e.set(false, 4)
	require.NoError(t, err)
	require.Equal(t, &GuestStageAnswer{ContactID: guestContact, OnStage: false, Rev: 5, Broadcast: "absent"}, a)
	require.Equal(t, []string{"u_host"}, e.stage.st.OnAir)
	require.Nil(t, e.stage.st.Turn)
	// another's turn stays
	e.stage.st.Turn = &CallInRoomTurn{UserID: "u_caller", PromptID: "p2"}
	_, err = e.set(true, 5)
	require.NoError(t, err)
	_, err = e.set(false, 6)
	require.NoError(t, err)
	require.Equal(t, "u_caller", e.stage.st.Turn.UserID)
	// idempotent off
	_, err = e.set(false, 0)
	require.NoError(t, err)
	require.Equal(t, 4, e.stage.writes)
	require.Len(t, e.notified, 4)
	// a withdrawn guest can be listed on stage, but is not broadcast
	e.consent.of[guestUser.UserID] = BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: consentYes.At, Wording: consentYes.Wording}
	a, err = e.set(true, 7)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", a.Broadcast)
	require.True(t, a.OnStage)
}

// The stage holds at most 6.
func TestSetGuestStageFull(t *testing.T) {
	e := newStageEnv(t)
	e.stage.st.OnAir = []string{"a", "b", "c", "d", "e", "f"}
	_, err := e.set(true, 3)
	require.ErrorIs(t, err, ErrStageFull)
	require.Zero(t, e.stage.writes)
	require.Empty(t, e.notified)
	e.stage.st.OnAir = e.stage.st.OnAir[:5]
	_, err = e.set(true, 3)
	require.NoError(t, err)
}

// Refusals: nothing is written and nothing is hinted.
func TestSetGuestStageRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		caller Caller
		req    func(*GuestStageRequest)
		setup  func(*stageEnv)
		want   error
	}{
		"unauthenticated": {caller: Caller{}, want: ErrUnauthenticated},
		"bad caller":      {caller: Caller{UserID: "bad id"}, want: ErrBadRequest},
		"bad code":        {req: func(r *GuestStageRequest) { r.Code = "!" }, want: ErrBadRequest},
		"bad contact":     {req: func(r *GuestStageRequest) { r.ContactID = "a/b" }, want: ErrBadRequest},
		"negative rev":    {req: func(r *GuestStageRequest) { r.Rev = -1 }, want: ErrBadRequest},
		"no invites port": {setup: func(e *stageEnv) { e.f.guestInvites = nil }, want: ErrGuestInvitesUnavailable},
		"no turns port":   {setup: func(e *stageEnv) { e.f.callInTurns = nil }, want: ErrCallInUnavailable},
		"no access port":  {setup: func(e *stageEnv) { e.f.callInEntitlements = nil }, want: ErrCallInUnavailable},
		"no consent port": {setup: func(e *stageEnv) { e.f.broadcastWithdrawal = nil }, want: ErrCallInUnavailable},
		"unknown show":    {req: func(r *GuestStageRequest) { r.Code = "zzzzzz" }, want: ErrShowNotFound},
		"list fault":      {setup: func(e *stageEnv) { e.g.listErr = errFault }, want: errFault},
		"not live": {setup: func(e *stageEnv) {
			e.put(e.t, dbo4askstage.ShowStateScheduled)
		}, want: ErrInvalidState},
		"caller fault":   {setup: func(e *stageEnv) { e.access.errs[hostUser.UserID] = errFault }, want: errFault},
		"not host":       {caller: guestUser, want: ErrForbidden},
		"guest fault":    {setup: func(e *stageEnv) { e.access.errs[guestUser.UserID] = errFault }, want: errFault},
		"no guest role":  {setup: func(e *stageEnv) { e.access.of[guestUser.UserID] = CallInAccess{ContactID: guestContact} }, want: ErrGuestNotFound},
		"role gone":      {setup: func(e *stageEnv) { e.access.errs[guestUser.UserID] = ErrForbidden }, want: ErrGuestNotFound},
		"other contact":  {req: func(r *GuestStageRequest) { r.ContactID = "c_other" }, want: ErrGuestNotFound},
		"invite pending": {setup: func(e *stageEnv) { e.g.invites[e.ref.InviteID].Status = GuestInvitePending }, want: ErrGuestNotFound},
		"invite revoked": {setup: func(e *stageEnv) { e.g.invites[e.ref.InviteID].Status = GuestInviteRevoked }, want: ErrGuestNotFound},
		"consent fault":  {setup: func(e *stageEnv) { e.consent.err = errFault }, want: errFault},
		"consent malformed": {setup: func(e *stageEnv) {
			e.consent.of[guestUser.UserID] = BroadcastConsentSnapshot{Present: true, Answer: "maybe"}
		}, want: ErrRoomUnavailable},
		"no room":       {setup: func(e *stageEnv) { e.stage.readErr = ErrRoomUnavailable }, want: ErrRoomUnavailable},
		"stage fault":   {setup: func(e *stageEnv) { e.stage.readErr = errFault }, want: errFault},
		"stale":         {req: func(r *GuestStageRequest) { r.Rev = 2 }, want: ErrStale},
		"prepare fault": {setup: func(e *stageEnv) { e.stage.prepareErr = errFault }, want: errFault},
		"prepare stale": {setup: func(e *stageEnv) { e.stage.prepareErr = ErrStale }, want: ErrStale},
		"apply fault":   {setup: func(e *stageEnv) { e.stage.applyErr = errFault }, want: errFault},
		"nil apply":     {setup: func(e *stageEnv) { e.stage.forge = func(w *CallInStageWrite) { w.Apply = nil } }, want: ErrInvalidState},
		"wrong rev":     {setup: func(e *stageEnv) { e.stage.forge = func(w *CallInStageWrite) { w.Stage.Rev++ } }, want: ErrInvalidState},
		"wrong onAir":   {setup: func(e *stageEnv) { e.stage.forge = func(w *CallInStageWrite) { w.Stage.OnAir = nil } }, want: ErrInvalidState},
		"wrong turn": {setup: func(e *stageEnv) {
			e.stage.forge = func(w *CallInStageWrite) { w.Stage.Turn = &CallInRoomTurn{UserID: "x"} }
		}, want: ErrInvalidState},
		"wrong prompt": {setup: func(e *stageEnv) {
			e.stage.forge = func(w *CallInStageWrite) { w.Stage.Prompt = &CallInRoomPrompt{UserID: "x"} }
		}, want: ErrInvalidState},
	} {
		t.Run(name, func(t *testing.T) {
			e := newStageEnv(t)
			if tc.setup != nil {
				tc.setup(e)
			}
			caller := hostUser
			if tc.caller.UserID != "" || name == "unauthenticated" {
				caller = tc.caller
			}
			r := GuestStageRequest{Code: e.code, ContactID: guestContact, OnStage: true, Rev: 3}
			if tc.req != nil {
				tc.req(&r)
			}
			a, err := e.f.SetGuestStageByCode(t.Context(), caller, r)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, a)
			require.Empty(t, e.notified)
			require.Equal(t, []string{"u_host"}, e.stage.st.OnAir)
		})
	}
}

// A show that has ended refuses changes.
func TestSetGuestStageEnded(t *testing.T) {
	e := newStageEnv(t)
	require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		end := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewControlsKey(testShow), &dbo4askstage.ControlsDbo{EndedAt: &end}))
	}))
	_, err := e.set(true, 3)
	require.ErrorIs(t, err, ErrShowEnded)
}

// show_guests adds each guest's stage and consent, and the stage revision.
func TestShowGuestsStage(t *testing.T) {
	e := newStageEnv(t)
	ctx := t.Context()
	e.b.briefs = []RoleHolderBrief{{ContactID: guestContact, Name: "Gus"}, {ContactID: "c_lost", Name: "Lost"}}
	e.stage.st.OnAir = append(e.stage.st.OnAir, guestUser.UserID)
	a, err := e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.NoError(t, err)
	require.Equal(t, []ShowGuest{{ContactID: guestContact, Name: "Gus", OnStage: true, Broadcast: "yes"}, {ContactID: "c_lost", Name: "Lost", Broadcast: "absent"}}, a.Guests)
	require.Equal(t, 3, a.StageRev)
	// no room yet: nobody on stage at rev 0
	e.stage.readErr = ErrRoomUnavailable
	a, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.NoError(t, err)
	require.False(t, a.Guests[0].OnStage)
	require.Zero(t, a.StageRev)
	for name, fault := range map[string]func(){
		"stage":   func() { e.stage.readErr = errFault },
		"access":  func() { e.access.errs[guestUser.UserID] = errFault },
		"consent": func() { e.consent.err = errFault },
	} {
		e.stage.readErr, e.consent.err = nil, nil
		delete(e.access.errs, guestUser.UserID)
		fault()
		_, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
		require.ErrorIs(t, err, errFault, name)
	}
	e.stage.readErr, e.consent.err = nil, nil
	delete(e.access.errs, guestUser.UserID)
	e.f.broadcastWithdrawal = nil
	_, err = e.f.ShowGuestsByCode(ctx, organiser, e.code)
	require.ErrorIs(t, err, ErrCallInUnavailable)
}

// The race: the guest claims, the host removes them (revoking the invite)
// before the grant transaction runs, and the late grant is refused.
func TestAcceptGuestInviteRaceWithRevoke(t *testing.T) {
	e := newGuestEnv(t)
	ctx := t.Context()
	ref := e.mint(t)
	e.g.beforeGrant = func() { require.NoError(t, e.f.RevokeGuestInviteByCode(ctx, organiser, ref)) }
	_, err := e.f.AcceptGuestInviteByCode(ctx, guestUser, ref)
	require.ErrorIs(t, err, ErrGuestInviteClosed)
	require.Empty(t, e.g.admitted)
	// a re-read fault is not a grant either
	e.g.beforeGrant, e.g.acceptedErr = nil, errFault
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, e.mint(t))
	require.ErrorIs(t, err, errFault)
	require.Empty(t, e.g.admitted)
	// without the re-read port, accept fails closed before claiming
	e.g.acceptedErr = nil
	e.f.guestInviteTx = nil
	last := e.mint(t)
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, last)
	require.ErrorIs(t, err, ErrGuestInvitesUnavailable)
	require.Empty(t, e.g.invites[last.InviteID].ClaimedBy)
	_, err = e.f.DeclineGuestInviteByCode(ctx, guestUser, last) // declining needs no grant
	require.NoError(t, err)
}

// Removing a guest is permanent and atomic: one transaction removes the role,
// takes them off stage (and their turn) and bans them in Meetingus.
func TestRevokeGuestRemovesFromStage(t *testing.T) {
	e := newStageEnv(t)
	ctx := t.Context()
	rv := &revokingFixture{staffFixture: e.b.staffFixture}
	e.f.staffGrants = rv
	e.stage.st.OnAir = append(e.stage.st.OnAir, guestUser.UserID)
	e.stage.st.Turn = &CallInRoomTurn{UserID: guestUser.UserID, PromptID: "p1"}
	r := StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest}
	a, err := e.f.RevokeStaffRoleByCode(ctx, hostUser, r)
	require.NoError(t, err)
	require.Equal(t, &StaffGrantAnswer{ContactID: guestContact, Role: ParticipantRoleGuest}, a)
	require.Equal(t, []string{guestContact + "/guest"}, rv.revoked)
	require.Equal(t, 1, rv.applied)
	require.Equal(t, []string{guestUser.UserID}, e.stage.removed)
	require.Equal(t, []string{"u_host"}, e.stage.st.OnAir)
	require.Nil(t, e.stage.st.Turn)
	require.Equal(t, 4, e.stage.st.Rev)
	require.Equal(t, hostUser.UserID, e.stage.removalActor)
	require.Len(t, e.stage.swept, 1)
	require.Equal(t, e.notified, e.stage.swept, "the room of the removal is swept right after it commits")
	require.Same(t, e.b.staffFixture.tx, e.stage.removalTx) // the role removal's transaction
	require.Contains(t, e.access.txs, e.stage.removalTx)    // the link re-verified in it
	require.Equal(t, GuestInviteRevoked, e.g.invites[e.ref.InviteID].Status)
	require.Equal(t, []dal4askstage.ShowRef{testShow}, e.notified)
	// the old link no longer admits
	_, err = e.f.AcceptGuestInviteByCode(ctx, guestUser, e.ref)
	require.ErrorIs(t, err, ErrGuestInviteClosed)
}

// A retry after a failed removal still finds the guest through the revoked
// invite; a removal fault rolls the role removal back.
func TestRevokeGuestRetryAndFaults(t *testing.T) {
	for name, tc := range map[string]struct {
		setup   func(*stageEnv)
		removed bool // the Meetingus part ran
		want    error
	}{
		"revoked invite retry": {setup: func(e *stageEnv) { e.g.invites[e.ref.InviteID].Status = GuestInviteRevoked }, removed: true},
		"no room":              {setup: func(e *stageEnv) { e.stage.readErr = ErrRoomUnavailable }},
		"no room at removal":   {setup: func(e *stageEnv) { e.stage.removalErr = ErrRoomUnavailable }, want: ErrRoomUnavailable},
		"role already gone": {setup: func(e *stageEnv) {
			e.access.of[guestUser.UserID] = CallInAccess{ContactID: guestContact}
		}},
		"never claimed": {setup: func(e *stageEnv) { e.g.invites[e.ref.InviteID].ClaimedBy = "" }},
		"another contact": {setup: func(e *stageEnv) {
			e.access.of[guestUser.UserID] = CallInAccess{ContactID: "c_other", Roles: []string{ParticipantRoleGuest}}
		}},
		"declined":          {setup: func(e *stageEnv) { e.g.invites[e.ref.InviteID].Status = GuestInviteDeclined }},
		"stage fault":       {setup: func(e *stageEnv) { e.stage.readErr = errFault }, want: errFault},
		"removal fault":     {setup: func(e *stageEnv) { e.stage.removalErr = errFault }, want: errFault},
		"removal apply":     {setup: func(e *stageEnv) { e.stage.applyErr = errFault }, want: errFault},
		"removal bad write": {setup: func(e *stageEnv) { e.stage.forge = func(w *CallInStageWrite) { w.Stage.Rev = 9 } }, want: ErrInvalidState},
		"role apply":        {setup: func(e *stageEnv) { e.b.staffFixture.applyErr = errFault }, want: errFault},
	} {
		t.Run(name, func(t *testing.T) {
			e := newStageEnv(t)
			rv := &revokingFixture{staffFixture: e.b.staffFixture}
			e.f.staffGrants = rv
			e.stage.st.OnAir = append(e.stage.st.OnAir, guestUser.UserID)
			tc.setup(e)
			_, err := e.f.RevokeStaffRoleByCode(t.Context(), organiser, StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest})
			if tc.want != nil {
				require.Error(t, err)
				require.ErrorContains(t, err, tc.want.Error())
				require.Empty(t, e.notified)
				require.Empty(t, e.stage.removed)
				require.Empty(t, e.stage.swept, "nothing committed: no sweep")
				return
			}
			require.NoError(t, err)
			require.Len(t, e.notified, 1)
			require.Equal(t, tc.removed, slices.Equal(e.stage.removed, []string{guestUser.UserID}), e.stage.removed)
		})
	}
}

// In-transaction re-verification: a fault or a second user for the same
// contact refuses the removal; a user who lost every role is skipped.
func TestRevokeGuestVerifyInTx(t *testing.T) {
	e := newStageEnv(t)
	ctx := t.Context()
	rv := &revokingFixture{staffFixture: e.b.staffFixture}
	e.f.staffGrants = rv
	r := StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest}
	// the outside read passes, the transaction's read faults
	inTx := &txFaultAccess{accessFake: e.access}
	e.f.callInEntitlements = inTx
	inTx.fault = errFault
	_, err := e.f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorContains(t, err, errFault.Error())
	inTx.fault = ErrForbidden // lost the role in between: skipped
	_, err = e.f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.NoError(t, err)
	require.Empty(t, e.stage.removed)
	// two users resolving to one contact
	e.f.callInEntitlements = e.access
	e.access.of["u_twin"] = e.access.of[guestUser.UserID]
	twin := e.mint(t)
	e.g.invites[twin.InviteID].Status, e.g.invites[twin.InviteID].ClaimedBy = GuestInviteAccepted, "u_twin"
	_, err = e.f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorContains(t, err, ErrInvalidState.Error())
	// an outside-read fault stops before anything is revoked
	e.access.errs["u_twin"] = errFault
	_, err = e.f.RevokeStaffRoleByCode(ctx, organiser, r)
	require.ErrorIs(t, err, errFault)
}

// txFaultAccess faults reads made inside a read-write transaction only.
type txFaultAccess struct {
	*accessFake
	fault error
}

func (a *txFaultAccess) Read(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, uid string) (CallInAccess, error) {
	if _, rw := tx.(dal.ReadwriteTransaction); rw && uid == guestUser.UserID {
		return CallInAccess{}, a.fault
	}
	return a.accessFake.Read(ctx, tx, show, uid)
}

// Without the removal port (or the stage and invite ports it needs), a guest
// is not removed at all: fail closed.
func TestRevokeGuestFailsClosed(t *testing.T) {
	for name, unwire := range map[string]func(*Facade){
		"removal": func(f *Facade) { f.guestRemoval = nil },
		"turns":   func(f *Facade) { f.callInTurns = nil },
		"access":  func(f *Facade) { f.callInEntitlements = nil },
		"invites": func(f *Facade) { f.guestInvites = nil },
	} {
		e := newStageEnv(t)
		rv := &revokingFixture{staffFixture: e.b.staffFixture}
		e.f.staffGrants = rv
		unwire(e.f)
		_, err := e.f.RevokeStaffRoleByCode(t.Context(), organiser, StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest})
		require.ErrorIs(t, err, ErrRoomUnavailable, name)
		require.Empty(t, rv.revoked, name)
		require.Equal(t, GuestInviteAccepted, e.g.invites[e.ref.InviteID].Status, name)
		_, err = e.f.RevokeStaffRoleByCode(t.Context(), Caller{}, StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest})
		require.ErrorIs(t, err, ErrUnauthenticated, name)
	}
}

// The public live answer says whether anyone broadcast-entitled is on air.
func TestLiveOnAir(t *testing.T) {
	e := newEnv(t)
	s := e.createShow()
	s.State = dbo4askstage.ShowStateLive
	s.Level = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}
	e.setRecord(dal4askstage.NewShowKey(testShow), s)
	live := func() (bool, error) {
		a, err := e.f.Live(t.Context(), testShow)
		if err != nil {
			return false, err
		}
		return a.OnAir, nil
	}
	on, err := live() // no stage ports
	require.NoError(t, err)
	require.False(t, on)
	stage := &stageFake{st: CallInTurnStage{OnAir: []string{"u_host", guestUser.UserID}}}
	consent := &consentFake{of: map[string]BroadcastConsentSnapshot{}}
	e.f.callInTurns, e.f.broadcastWithdrawal = stage, consent
	on, err = live() // on stage, but nobody consented
	require.NoError(t, err)
	require.False(t, on)
	consent.of[guestUser.UserID] = consentYes
	on, err = live()
	require.NoError(t, err)
	require.True(t, on)
	stage.readErr = ErrRoomUnavailable
	on, err = live()
	require.NoError(t, err)
	require.False(t, on)
	stage.readErr = errFault
	_, err = live()
	require.ErrorIs(t, err, errFault)
	stage.readErr, consent.err = nil, errFault
	_, err = live()
	require.ErrorIs(t, err, errFault)
}

// Two users resolving to one guest contact: refused, as in removal.
func TestSetGuestStageTwoUsersOneContact(t *testing.T) {
	e := newStageEnv(t)
	e.access.of["u_twin"] = e.access.of[guestUser.UserID]
	twin := e.mint(t)
	e.g.invites[twin.InviteID].Status, e.g.invites[twin.InviteID].ClaimedBy = GuestInviteAccepted, "u_twin"
	_, err := e.set(true, 3)
	require.ErrorIs(t, err, ErrInvalidState)
	require.Empty(t, e.notified)
	// the same user claiming two invites is still one guest
	e.g.invites[twin.InviteID].ClaimedBy = guestUser.UserID
	_, err = e.set(true, 3)
	require.NoError(t, err)
}

// A removal port without the optional sweep still removes; the tick sweeps.
func TestRevokeGuestWithoutSweeper(t *testing.T) {
	e := newStageEnv(t)
	e.f.staffGrants = &revokingFixture{staffFixture: e.b.staffFixture}
	e.f.guestRemoval = removalOnly{e.stage}
	_, err := e.f.RevokeStaffRoleByCode(t.Context(), hostUser, StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest})
	require.NoError(t, err)
	require.Equal(t, []string{guestUser.UserID}, e.stage.removed)
	require.Empty(t, e.stage.swept)
}

// A failed sweep after the commit does not fail the removal (the tick sweeps).
func TestRevokeGuestSweepFailureIsBestEffort(t *testing.T) {
	e := newStageEnv(t)
	e.f.staffGrants = &revokingFixture{staffFixture: e.b.staffFixture}
	e.stage.sweepErr = errFault
	_, err := e.f.RevokeStaffRoleByCode(t.Context(), hostUser, StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest})
	require.NoError(t, err)
	require.Len(t, e.stage.swept, 1)
	require.Len(t, e.notified, 1, "the video hint still follows")
}
