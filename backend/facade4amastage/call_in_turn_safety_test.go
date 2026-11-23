// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTurnStorageFaults(t *testing.T) {
	for _, op := range []string{"accept", "leave", "stop", "stop-retry", "leave-retry", "own", "host", "speaker", "speaker-presenting"} {
		t.Run(op, func(t *testing.T) {
			for n := 1; n < 80; n++ {
				e, _, p, r := callerPromptEnv(t)
				if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
					t.Fatal(err)
				}
				r.Rev = p.st.Rev
				if op != "accept" {
					if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err != nil {
						t.Fatal(err)
					}
					r.Rev = p.st.Rev
				}
				e.clock.tick()
				if op == "stop-retry" || op == "leave-retry" {
					if _, err := e.f.LeaveCallInByCode(t.Context(), viewer1, r); err != nil {
						t.Fatal(err)
					}
					r.Rev = p.st.Rev
					e.clock.tick()
				}
				if op == "speaker-presenting" {
					if _, err := e.f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
						t.Fatal(err)
					}
				}
				before := e.snapshot()
				fac := e.facade(callInROFault{&faultyDB{inner: e.db, failAt: n}})
				fac.callInConsents = e.f.callInConsents
				fac.callInWording = e.f.callInWording
				fac.callInPrompts = e.f.callInPrompts
				fac.callInTurns = e.f.callInTurns
				fac.callInEntitlements = e.f.callInEntitlements
				var err error
				switch op {
				case "accept":
					_, err = fac.AcceptCallInByCode(t.Context(), viewer1, r)
				case "leave", "leave-retry":
					_, err = fac.LeaveCallInByCode(t.Context(), viewer1, r)
				case "stop", "stop-retry":
					_, err = fac.HostStopCallInByCode(t.Context(), hostUser, r)
				case "own":
					_, err = fac.MyCallInTurnByCode(t.Context(), viewer1, r.Code)
				case "host":
					_, err = fac.HostCallInTurnByCode(t.Context(), hostUser, r.Code)
				case "speaker", "speaker-presenting":
					err = fac.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
						_, err := fac.RoomEntry(ctx, tx, testShow, viewer1.UserID)
						return err
					})
				}
				if err == nil {
					return
				}
				if !errors.Is(err, errFault) || !reflect.DeepEqual(before, e.snapshot()) {
					t.Fatal(n, err)
				}
			}
			t.Fatal("never reached success")
		})
	}
}
func TestAcceptBoundaryAndSafety(t *testing.T) {
	for _, mode := range []string{"equality", "expired", "wrong-user", "wrong-id", "stale", "no-role", "no-contact", "role-read-error", "stage-read-error", "consent", "withdrawn", "ended", "invalid-duration", "full-stage", "live-prior", "stage-prepare-error", "role-prepare-error", "role-apply-error", "stage-apply-error", "bad-stage"} {
		t.Run(mode, func(t *testing.T) {
			e, c, p, r := callerPromptEnv(t)
			if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
				t.Fatal(err)
			}
			r.Rev = p.st.Rev
			tr := e.f.callInTurns.(*turnFake)
			roles := e.f.callInEntitlements.(*entitlementFake)
			caller := viewer1
			switch mode {
			case "equality":
				e.clock.t = p.st.Prompt.ExpiresAt
			case "expired":
				e.clock.t = p.st.Prompt.ExpiresAt.Add(time.Nanosecond)
			case "wrong-user":
				caller = viewer2
			case "wrong-id":
				r.PromptID = "another"
			case "stale":
				r.Rev++
			case "no-role":
				roles.roles[viewer1.UserID] = nil
			case "no-contact":
				roles.noContact = true
			case "role-read-error":
				roles.readErr = errFault
			case "stage-read-error":
				p.readErr = errFault
			case "consent":
				c.state.Yes = false
			case "withdrawn":
				if _, err := e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
					t.Fatal(err)
				}
			case "ended":
				s := e.show()
				s.State = dbo4amastage.ShowStateEnded
				e.setRecord(dal4amastage.NewShowKey(testShow), s)
			case "invalid-duration":
				s := e.show()
				s.Settings.CallerSeconds = 0
				e.setRecord(dal4amastage.NewShowKey(testShow), s)
			case "full-stage":
				tr.onAir = []string{"a", "b", "c", "d", "e", "f"}
			case "live-prior":
				tr.turn = &CallInRoomTurn{UserID: viewer2.UserID, PromptID: "old", EndsAt: e.clock.now().Add(time.Hour)}
			case "stage-prepare-error":
				tr.prepareErr = errFault
			case "role-prepare-error":
				roles.prepareErr = errFault
			case "role-apply-error":
				roles.applyErr = errFault
			case "stage-apply-error":
				tr.applyErr = errFault
			case "bad-stage":
				tr.bad = true
			}
			a, err := e.f.AcceptCallInByCode(t.Context(), caller, r)
			if mode == "equality" {
				if err != nil || a.Turn == nil {
					t.Fatal(a, err)
				}
			} else if err == nil || a != nil {
				t.Fatal("unsafe acceptance", a, err)
			}
		})
	}
}
func TestSpeakerEntrySafety(t *testing.T) {
	for _, mode := range []string{"safe", "ended", "cancelled", "scheduled", "controls-end", "withdraw-question", "expired", "off-air", "wrong-turn", "no-turn", "no-role", "no-contact", "role-error", "stage-error", "consent-error", "withdrawn", "wording", "removed", "revoked", "missing-question", "person-mismatch", "question-mismatch"} {
		t.Run(mode, func(t *testing.T) {
			e, tr, roles, r := acceptedEnv(t)
			c := e.f.callInConsents.(*callInConsentFake)
			switch mode {
			case "ended", "cancelled", "scheduled":
				s := e.show()
				s.State = map[string]string{"ended": dbo4amastage.ShowStateEnded, "cancelled": dbo4amastage.ShowStateCancelled, "scheduled": dbo4amastage.ShowStateScheduled}[mode]
				e.setRecord(dal4amastage.NewShowKey(testShow), s)
			case "controls-end":
				now := e.clock.now()
				e.setRecord(dal4amastage.NewControlsKey(testShow), &dbo4amastage.ControlsDbo{EndedAt: &now})
			case "withdraw-question":
				if _, err := e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
					t.Fatal(err)
				}
			case "expired":
				e.clock.t = tr.turn.EndsAt
			case "off-air":
				tr.onAir = nil
			case "wrong-turn":
				tr.turn.UserID = viewer2.UserID
			case "no-turn":
				tr.turn = nil
			case "no-role":
				roles.roles[viewer1.UserID] = nil
			case "no-contact":
				roles.noContact = true
			case "role-error":
				roles.readErr = errFault
			case "stage-error":
				tr.p.readErr = errFault
			case "consent-error":
				c.readErr = errFault
			case "withdrawn":
				c.state.Yes = false
			case "wording":
				c.state.Wording = "other"
			case "removed":
				c.state.Removed = true
			case "revoked":
				c.state.Revoked = true
			case "missing-question":
				if err := e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Delete(ctx, dal4amastage.NewQuestionKey(testShow, r.QuestionID))
				}); err != nil {
					t.Fatal(err)
				}
			case "person-mismatch":
				p := e.person(viewer1.UserID)
				p.CallIn.PromptID = "other"
				e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), p)
			case "question-mismatch":
				q := e.question(r.QuestionID)
				q.Author.UserID = viewer2.UserID
				e.setRecord(dal4amastage.NewQuestionKey(testShow, r.QuestionID), q)
			}
			var a RoomEntryDecision
			err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
				var err error
				a, err = e.f.RoomEntry(ctx, tx, testShow, viewer1.UserID)
				return err
			})
			if mode == "safe" {
				if err != nil || !a.Allowed || a.Kind != RoomKindSpeaker || a.ValidUntil.After(tr.turn.EndsAt) {
					t.Fatal(a, err)
				}
			} else if a.Allowed {
				t.Fatal("unsafe speaker admitted", a, err)
			}
		})
	}
}

func TestTurnPublicValidationAndUnavailable(t *testing.T) {
	for _, op := range []string{"accept", "leave", "stop", "own", "host"} {
		for _, mode := range []string{"anonymous", "invalid-code", "missing-ports", "missing-wording", "missing-question"} {
			if mode == "missing-question" && (op == "own" || op == "host") {
				continue
			}
			if mode == "missing-wording" && (op == "leave" || op == "stop" || op == "host") {
				continue
			}
			t.Run(op+"/"+mode, func(t *testing.T) {
				e, _, _, r := callerPromptEnv(t)
				caller := viewer1
				switch mode {
				case "anonymous":
					caller = Caller{}
				case "invalid-code":
					r.Code = "x"
				case "missing-ports":
					e.f.callInTurns = nil
				case "missing-wording":
					e.f.callInWording = ""
				case "missing-question":
					r.QuestionID = ""
				}
				var err error
				switch op {
				case "accept":
					_, err = e.f.AcceptCallInByCode(t.Context(), caller, r)
				case "leave":
					_, err = e.f.LeaveCallInByCode(t.Context(), caller, r)
				case "stop":
					_, err = e.f.HostStopCallInByCode(t.Context(), caller, r)
				case "own":
					_, err = e.f.MyCallInTurnByCode(t.Context(), caller, r.Code)
				case "host":
					_, err = e.f.HostCallInTurnByCode(t.Context(), caller, r.Code)
				}
				if err == nil {
					t.Fatal("invalid request accepted")
				}
			})
		}
	}
}
func TestCurrentTurnReadSafety(t *testing.T) {
	for _, host := range []bool{false, true} {
		for _, mode := range []string{"normal", "none", "other-user", "role-error", "no-host", "stage-error", "bad-turn-id", "zero-end", "person-mismatch", "question-mismatch", "consent-error", "no-speaker", "no-contact", "wrong-show"} {
			if host && (mode == "consent-error" || mode == "no-speaker" || mode == "no-contact") {
				continue
			}
			if !host && mode == "no-host" {
				continue
			}
			t.Run(fmt.Sprintf("%v/%s", host, mode), func(t *testing.T) {
				e, tr, roles, r := acceptedEnv(t)
				caller := viewer1
				if host {
					caller = hostUser
				}
				switch mode {
				case "none":
					tr.turn = nil
				case "other-user":
					caller = viewer2
					if host {
						tr.turn.UserID = viewer2.UserID
					}
				case "role-error":
					roles.readErr = errFault
				case "no-host":
					caller = viewer2
				case "stage-error":
					tr.p.readErr = errFault
				case "bad-turn-id":
					tr.turn.PromptID = "!"
				case "zero-end":
					tr.turn.EndsAt = time.Time{}
				case "person-mismatch":
					p := e.person(viewer1.UserID)
					p.CallIn.PromptID = "other"
					e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), p)
				case "question-mismatch":
					q := e.question(r.QuestionID)
					q.Author.UserID = viewer2.UserID
					e.setRecord(dal4amastage.NewQuestionKey(testShow, r.QuestionID), q)
				case "consent-error":
					e.f.callInConsents.(*callInConsentFake).readErr = errFault
				case "no-speaker":
					roles.roles[viewer1.UserID] = nil
				case "no-contact":
					roles.noContact = true
				case "wrong-show":
					s := e.show()
					s.Code = "zzzzzz"
					e.setRecord(dal4amastage.NewShowKey(testShow), s)
				}
				var a *CallInTurnAnswer
				var err error
				if host {
					a, err = e.f.HostCallInTurnByCode(t.Context(), caller, r.Code)
				} else {
					a, err = e.f.MyCallInTurnByCode(t.Context(), caller, r.Code)
				}
				if mode == "normal" {
					if err != nil || a.Turn == nil {
						t.Fatal(a, err)
					}
				} else if mode == "none" || (mode == "other-user" && !host) {
					if err != nil || a.Turn != nil {
						t.Fatal(a, err)
					}
				} else if err == nil || a != nil {
					t.Fatal("unsafe read", a, err)
				}
			})
		}
	}
}

func TestPreparedTurnProofCannotBeForged(t *testing.T) {
	for _, op := range []string{"accept", "end"} {
		for _, mode := range []string{"identity", "changed-turn", "nil-write", "apply-error", "stage-error", "bad-stage"} {
			t.Run(op+"/"+mode, func(t *testing.T) {
				e, _, p, r := callerPromptEnv(t)
				if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
					t.Fatal(err)
				}
				r.Rev = p.st.Rev
				tr := e.f.callInTurns.(*turnFake)
				roles := e.f.callInEntitlements.(*entitlementFake)
				if op == "end" {
					if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err != nil {
						t.Fatal(err)
					}
					r.Rev = p.st.Rev
				}
				e.clock.tick()
				switch mode {
				case "identity":
					roles.forgedProof = true
				case "changed-turn":
					roles.beforeProof = func() {
						if op == "end" {
							copy := *tr.turn
							copy.EndsAt = copy.EndsAt.Add(time.Second)
							tr.turn = &copy
							return
						}
						tr.turn = &CallInRoomTurn{UserID: viewer2.UserID, PromptID: "replacement", EndsAt: e.clock.now().Add(time.Hour)}
					}
				case "nil-write":
					roles.nilWrite = true
				case "apply-error":
					tr.applyErr = errFault
				case "stage-error":
					tr.prepareErr = errFault
				case "bad-stage":
					tr.bad = true
				}
				var err error
				if op == "accept" {
					_, err = e.f.AcceptCallInByCode(t.Context(), viewer1, r)
				} else {
					_, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r)
				}
				if err == nil {
					t.Fatal("invalid proof/plan accepted")
				}
			})
		}
	}
}
func TestEndSnapshotRejectsUnsafeIdentity(t *testing.T) {
	for _, mode := range []string{"wrong-show", "host-error", "not-host", "stage-error", "other-caller", "malformed-uid", "person-mismatch", "wrong-question", "question-owner", "no-turn", "retry-apply-error", "rate-limit"} {
		t.Run(mode, func(t *testing.T) {
			e, tr, roles, r := acceptedEnv(t)
			host := false
			caller := viewer1
			switch mode {
			case "wrong-show":
				s := e.show()
				s.Code = "zzzzzz"
				e.setRecord(dal4amastage.NewShowKey(testShow), s)
			case "host-error":
				host = true
				caller = hostUser
				roles.readErr = errFault
			case "not-host":
				host = true
			case "stage-error":
				tr.p.readErr = errFault
			case "other-caller":
				caller = viewer2
			case "malformed-uid":
				host = true
				caller = hostUser
				tr.turn.UserID = "!"
			case "person-mismatch":
				p := e.person(viewer1.UserID)
				p.CallIn.PromptID = "other"
				e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), p)
			case "wrong-question":
				r.QuestionID = "q_223456789012345678"
			case "question-owner":
				q := e.question(r.QuestionID)
				q.Author.UserID = viewer2.UserID
				e.setRecord(dal4amastage.NewQuestionKey(testShow, r.QuestionID), q)
			case "no-turn":
				tr.turn = nil
				host = true
				caller = hostUser
			case "retry-apply-error":
				tr.turn = nil
				roles.applyErr = errFault
			case "rate-limit":
				e.clock.t = e.clock.t.Add(-time.Second)
			}
			r.Rev = tr.p.st.Rev
			var a *CallInTurnAnswer
			var err error
			if host {
				a, err = e.f.HostStopCallInByCode(t.Context(), caller, r)
			} else {
				a, err = e.f.LeaveCallInByCode(t.Context(), caller, r)
			}
			if mode == "no-turn" {
				if err != nil || a.Turn != nil {
					t.Fatal(a, err)
				}
			} else if err == nil || a != nil {
				t.Fatal("invalid end accepted", a, err)
			}
		})
	}
}
func TestPromptPreparedFailuresAndLostEntitlement(t *testing.T) {
	for _, mode := range []string{"missing-turns", "read-error", "stage-read-error", "prepare-error", "nil-write", "stage-apply", "role-apply", "replay-role-error", "replay-no-role"} {
		t.Run(mode, func(t *testing.T) {
			e, _, p, r := callerPromptEnv(t)
			tr := e.f.callInTurns.(*turnFake)
			roles := e.f.callInEntitlements.(*entitlementFake)
			if strings.HasPrefix(mode, "replay") {
				if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "missing-turns":
				e.f.callInTurns = nil
			case "read-error", "replay-role-error":
				if mode == "replay-role-error" {
					roles.readErrAfter = roles.reads + 2
				}
				roles.readErr = errFault
			case "stage-read-error":
				tr.readAfter = 1
				tr.readAfterErr = errFault
			case "prepare-error":
				roles.prepareErr = errFault
			case "nil-write":
				roles.nilWrite = true
			case "stage-apply":
				tr.applyErr = errFault
			case "role-apply":
				roles.applyErr = errFault
			case "replay-no-role":
				roles.roles[viewer1.UserID] = nil
			}
			_, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
			if err == nil {
				t.Fatal("bad preparation accepted", p.st)
			}
		})
	}
}

func TestDedicatedSpeakerSkipsLegacyMembership(t *testing.T) {
	e, _, roles, _ := acceptedEnv(t)
	roles.skipHostLookup = true
	legacy := &fakeSpaceRoles{err: errFault}
	e.f.spaceRoles = legacy
	e.f.contacts = allContacts()
	var d RoomEntryDecision
	err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		d, err = e.f.RoomEntry(ctx, tx, testShow, viewer1.UserID)
		return err
	})
	if err != nil || !d.Allowed || d.Kind != RoomKindSpeaker || legacy.calls != 0 {
		t.Fatal(d, err, legacy.calls)
	}
}
func TestExpiryCleanupRechecksExactPriorSnapshot(t *testing.T) {
	for _, mode := range []string{"not-expired", "replaced-turn", "changed-prompt"} {
		e, tr, _, r := acceptedEnv(t)
		expected := expiredTurnReconciliation{turn: *tr.turn, prompt: tr.p.st.Prompt, rev: tr.p.st.Rev}
		switch mode {
		case "replaced-turn":
			tr.turn = &CallInRoomTurn{UserID: viewer2.UserID, PromptID: "different", EndsAt: e.clock.now()}
		case "changed-prompt":
			tr.p.st.Prompt = &CallInRoomPrompt{UserID: viewer2.UserID, PromptID: "new", QuestionID: r.QuestionID}
		}
		if _, err := e.f.endExpiredCallIn(t.Context(), testShow, r.Code, viewer2.UserID, expected); err == nil {
			t.Fatal(mode, "unsafe cleanup")
		}
	}
}

func TestSpeakerSecondOwningReadError(t *testing.T) {
	e, _, roles, _ := acceptedEnv(t)
	roles.readErrAfter = roles.reads + 2
	roles.readErr = errFault
	err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := e.f.RoomEntry(ctx, tx, testShow, viewer1.UserID)
		return err
	})
	if !errors.Is(err, errFault) {
		t.Fatal(err)
	}
}
func TestAcceptRateAdmissionRefusal(t *testing.T) {
	e, _, p, r := callerPromptEnv(t)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
		t.Fatal(err)
	}
	r.Rev = p.st.Rev
	var adm admission
	if err := e.f.admit(&adm, viewer1.UserID, "another-action"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err == nil {
		t.Fatal("rate gate bypassed")
	}
}
