// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"reflect"
	"slices"
	"testing"
	"time"
)

// These isolated product fakes deliberately do not prove cross-module rollback;
// the real Calendar/Meetingus composition tests provide that proof.
type turnFake struct {
	readAfter, reads     int
	readAfterErr         error
	p                    *promptFake
	onAir                []string
	turn                 *CallInRoomTurn
	prepareErr, applyErr error
	bad                  bool
}

func (t *turnFake) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (CallInTurnStage, error) {
	t.reads++
	if t.readAfter > 0 && t.reads >= t.readAfter {
		return CallInTurnStage{}, t.readAfterErr
	}
	return CallInTurnStage{CallInStage: t.p.st, OnAir: slices.Clone(t.onAir), Turn: t.turn}, t.p.readErr
}
func (t *turnFake) Prepare(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, next CallInTurnStage) (CallInStageWrite, error) {
	if t.prepareErr != nil {
		return CallInStageWrite{}, t.prepareErr
	}
	if t.p.writeErr != nil {
		return CallInStageWrite{}, t.p.writeErr
	}
	next.Rev = rev + 1
	if next.Prompt != nil && (t.p.st.Prompt == nil || next.Prompt.PromptID != t.p.st.Prompt.PromptID) {
		p := *next.Prompt
		p.ExpiresAt = t.p.now().Add(30 * time.Second)
		p.ExtendedAt = nil
		next.Prompt = &p
	}
	if t.p.bad {
		next.Prompt = nil
	}
	if t.bad {
		next.Rev++
	}
	return CallInStageWrite{Stage: next, Apply: func(context.Context) error {
		if t.applyErr != nil {
			return t.applyErr
		}
		t.p.st = next.CallInStage
		t.onAir = slices.Clone(next.OnAir)
		t.turn = next.Turn
		t.p.writes++
		return nil
	}}, nil
}

type roleWriteFunc func(context.Context) error

func (f roleWriteFunc) Apply(ctx context.Context) error { return f(ctx) }

type entitlementFake struct {
	skipHostLookup                bool
	readErrAfter                  int
	nilWrite                      bool
	beforeProof                   func()
	forgedProof                   bool
	noContact                     bool
	f                             *Facade
	roles                         map[string][]string
	readErr, prepareErr, applyErr error
	unavailable                   bool
	reads, ends                   int
}

func (r *entitlementFake) Read(ctx context.Context, _ dal.ReadSession, s dal4askstage.ShowRef, uid string) (CallInAccess, error) {
	r.reads++
	if r.readErr != nil && (r.readErrAfter == 0 || r.reads >= r.readErrAfter) {
		return CallInAccess{}, r.readErr
	}
	err := ErrForbidden
	if !r.skipHostLookup {
		err = r.f.authorize(ctx, s, Caller{UserID: uid}, levelHost)
	}
	contact := "contact-" + uid
	if r.noContact {
		contact = ""
	}
	return CallInAccess{ContactID: contact, Roles: slices.Clone(r.roles[uid]), CanHost: err == nil}, nil
}
func (r *entitlementFake) PrepareCaller(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, _, uid string) (CallInRoleWrite, error) {
	if r.prepareErr != nil {
		return nil, r.prepareErr
	}
	if r.nilWrite {
		return nil, nil
	}
	return roleWriteFunc(func(context.Context) error {
		if r.applyErr != nil {
			return r.applyErr
		}
		r.roles[uid] = append(r.roles[uid], "caller")
		return nil
	}), nil
}
func (r *entitlementFake) PrepareAccept(ctx context.Context, tx dal.ReadwriteTransaction, s dal4askstage.ShowRef, uid string, proof CallInProof) (CallInRoleWrite, error) {
	if r.prepareErr != nil {
		return nil, r.prepareErr
	}
	if r.nilWrite {
		return nil, nil
	}
	if r.beforeProof != nil {
		r.beforeProof()
	}
	if r.forgedProof {
		uid = "forged"
	}
	if err := proof(ctx, tx, s, uid); err != nil {
		return nil, err
	}
	return roleWriteFunc(func(context.Context) error {
		if r.applyErr != nil {
			return r.applyErr
		}
		r.roles[uid] = append(slices.DeleteFunc(slices.Clone(r.roles[uid]), func(v string) bool { return v == "caller" }), "speaker")
		return nil
	}), nil
}
func (r *entitlementFake) PrepareEnd(ctx context.Context, tx dal.ReadwriteTransaction, s dal4askstage.ShowRef, uid string, proof CallInProof) (CallInEndRoles, error) {
	r.ends++
	if r.prepareErr != nil {
		return CallInEndRoles{}, r.prepareErr
	}
	if r.beforeProof != nil {
		r.beforeProof()
	}
	if r.forgedProof {
		uid = "forged"
	}
	if err := proof(ctx, tx, s, uid); err != nil {
		return CallInEndRoles{}, err
	}
	if r.nilWrite {
		return CallInEndRoles{}, nil
	}
	if r.unavailable {
		return CallInEndRoles{IdentityUnavailable: true}, nil
	}
	return CallInEndRoles{Write: roleWriteFunc(func(context.Context) error {
		if r.applyErr != nil {
			return r.applyErr
		}
		r.roles[uid] = slices.DeleteFunc(slices.Clone(r.roles[uid]), func(v string) bool { return v == "caller" || v == "speaker" })
		return nil
	})}, nil
}
func installTurnFakes(f *Facade, p *promptFake) (*turnFake, *entitlementFake) {
	t := &turnFake{p: p}
	r := &entitlementFake{f: f, roles: map[string][]string{}}
	f.callInTurns = t
	f.callInEntitlements = r
	return t, r
}
func acceptedEnv(t *testing.T) (*env, *turnFake, *entitlementFake, CallInPromptRequest) {
	e, _, p, r := callerPromptEnv(t)
	turns := e.f.callInTurns.(*turnFake)
	roles := e.f.callInEntitlements.(*entitlementFake)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
		t.Fatal(err)
	}
	r.Rev = p.st.Rev
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	return e, turns, roles, r
}
func TestAcceptAndEndCallIn(t *testing.T) {
	e, turns, roles, r := acceptedEnv(t)
	if e.person(viewer1.UserID).CallIn.State != "accepted" || !slices.Contains(roles.roles[viewer1.UserID], "speaker") || turns.p.st.Prompt != nil {
		t.Fatal("accept not reflected")
	}
	before := e.snapshot()
	end := turns.turn.EndsAt
	answer, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r)
	if err != nil || answer.Turn == nil || answer.Turn.EndsAt != end || !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal(answer, err)
	}
	r.Rev = turns.p.st.Rev
	roles.roles[viewer1.UserID] = append(roles.roles[viewer1.UserID], "moderator")
	answer, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r)
	if err != nil || answer.Turn != nil || answer.RolesCleanupPending || turns.turn != nil || slices.Contains(turns.onAir, viewer1.UserID) || !reflect.DeepEqual(roles.roles[viewer1.UserID], []string{"moderator"}) {
		t.Fatal(answer, err, roles.roles)
	}
	r.Rev = answer.StageRev
	if _, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal("cleanup retry", err)
	}
	if _, err = e.f.AcceptCallInByCode(t.Context(), viewer1, r); err == nil {
		t.Fatal("old accept restored cleared turn")
	}
}
func TestAcceptReplayRequiresOnAir(t *testing.T) {
	e, turns, _, r := acceptedEnv(t)
	turns.onAir = nil
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
}
func TestEndIdentityOutcomeAndRetry(t *testing.T) {
	e, turns, roles, r := acceptedEnv(t)
	roles.unavailable = true
	r.Rev = turns.p.st.Rev
	a, err := e.f.LeaveCallInByCode(t.Context(), viewer1, r)
	if err != nil || a == nil || !a.RolesCleanupPending || a.Turn != nil || turns.turn != nil || slices.Contains(turns.onAir, viewer1.UserID) || !slices.Contains(roles.roles[viewer1.UserID], "speaker") {
		t.Fatal(a, err)
	}
	r.Rev = a.StageRev
	roles.unavailable = false
	a, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r)
	if err != nil || a.RolesCleanupPending || len(roles.roles[viewer1.UserID]) != 0 {
		t.Fatal(a, err)
	}
	turns.turn = &CallInRoomTurn{UserID: viewer1.UserID, PromptID: "new-invitation", EndsAt: e.clock.now().Add(time.Minute)}
	roles.roles[viewer1.UserID] = []string{"speaker"}
	if _, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrStale) || !slices.Contains(roles.roles[viewer1.UserID], "speaker") {
		t.Fatal("old cleanup affected newer turn", err)
	}
}
func TestEndErrorIsNotIdentityOutcome(t *testing.T) {
	for _, fault := range []error{ErrForbidden, ErrInvalidState, errFault} {
		e, turns, roles, r := acceptedEnv(t)
		roles.prepareErr = fault
		r.Rev = turns.p.st.Rev
		old := *turns.turn
		a, err := e.f.LeaveCallInByCode(t.Context(), viewer1, r)
		if !errors.Is(err, fault) || a != nil || !reflect.DeepEqual(turns.turn, &old) {
			t.Fatal(a, err)
		}
	}
}
func TestHostCanReadAndStopAfterShowEnd(t *testing.T) {
	e, turns, _, r := acceptedEnv(t)
	s := e.show()
	s.State = dbo4askstage.ShowStateEnded
	e.setRecord(dal4askstage.NewShowKey(testShow), s)
	a, err := e.f.HostCallInTurnByCode(t.Context(), hostUser, r.Code)
	if err != nil || a.Turn == nil || a.StageRev != turns.p.st.Rev {
		t.Fatal(a, err)
	}
	if _, err = e.f.MyCallInTurnByCode(t.Context(), viewer1, r.Code); err == nil {
		t.Fatal("ended caller still permitted")
	}
	r.Rev = a.StageRev
	if a, err = e.f.HostStopCallInByCode(t.Context(), hostUser, r); err != nil || a.Turn != nil {
		t.Fatal(a, err)
	}
}
func TestLegacyStaffEntryWithCallerPorts(t *testing.T) {
	for _, uid := range []string{organiser.UserID, hostUser.UserID, modUser.UserID, "u_admin"} {
		e, f := roomEnv(t, dbo4askstage.LevelVideo, dbo4askstage.ShowStateLive)
		_, r := installTurnFakes(f, &promptFake{now: e.clock.now})
		r.readErr = ErrForbidden
		f.callInWording = CallerBroadcastNoticeID
		f.callInConsents = &callInConsentFake{}
		a, err := decide(t, e, f, uid)
		if err != nil || !a.Allowed || r.reads != 1 {
			t.Fatal(uid, a, err, r.reads)
		}
	}
}
