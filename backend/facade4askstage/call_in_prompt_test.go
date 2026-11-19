// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"reflect"
	"testing"
	"time"
)

// Product tests exercise authority and mirrored person state; the host's real
// Meetingus composition proves room/person rollback. This fake is not transactional.
type promptFake struct {
	st                CallInStage
	now               func() time.Time
	readErr, writeErr error
	writes            int
	bad               bool
}

func (p *promptFake) Read(context.Context, dal.ReadSession, dal4askstage.ShowRef) (CallInStage, error) {
	return p.st, p.readErr
}
func (p *promptFake) Prompt(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, pr CallInRoomPrompt) (CallInStage, error) {
	p.writes++
	if p.writeErr != nil {
		return CallInStage{}, p.writeErr
	}
	pr.ExpiresAt = p.now().Add(30 * time.Second)
	p.st = CallInStage{Rev: rev + 1, Prompt: &pr}
	if p.bad {
		p.st.Prompt = nil
	}
	return p.st, nil
}
func (p *promptFake) Extend(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, rev int, _ string, _ CallInRoomPrompt) (CallInStage, error) {
	p.writes++
	if p.writeErr != nil {
		return CallInStage{}, p.writeErr
	}
	pr := *p.st.Prompt
	now := p.now()
	pr.ExpiresAt = pr.ExpiresAt.Add(30 * time.Second)
	pr.ExtendedAt = &now
	p.st = CallInStage{Rev: rev + 1, Prompt: &pr}
	if p.bad {
		p.st.Prompt = nil
	}
	return p.st, nil
}
func callerPromptEnv(t *testing.T) (*env, *callInConsentFake, *promptFake, CallInPromptRequest) {
	e, c, offer := callInEnv(t)
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, offer); err != nil {
		t.Fatal(err)
	}
	p := &promptFake{now: e.clock.now}
	e.f.callInPrompts = p
	installTurnFakes(e.f, p)
	e.clock.tick()
	return e, c, p, CallInPromptRequest{Code: offer.Code, QuestionID: offer.QuestionID, PromptID: "prompt-one"}
}
func TestCallInPromptRefusesMissingPerson(t *testing.T) {
	e, _, stage, req := callerPromptEnv(t)
	e.delete(dal4askstage.NewPersonKey(testShow, viewer1.UserID))
	answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, req)
	if answer != nil || !errors.Is(err, ErrInvalidState) || stage.writes != 0 {
		t.Fatalf("missing person: answer=%v error=%v stage writes=%d", answer, err, stage.writes)
	}
}

func TestCallInPromptThenExtensionAndSafeReplay(t *testing.T) {
	e, c, port, r := callerPromptEnv(t)
	answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil || answer.Prompt == nil || answer.Prompt.Extended || answer.StageRev != 1 {
		t.Fatal(answer, err)
	}
	person := e.person(viewer1.UserID).CallIn
	if person.Prompts != 1 || person.PromptID != r.PromptID || !person.ExpiresAt.Equal(answer.Prompt.ExpiresAt) {
		t.Fatal(person)
	}
	before := e.snapshot()
	replay, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil || !reflect.DeepEqual(answer, replay) || port.writes != 1 || !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal(replay, err)
	}
	r.Rev = 1
	e.clock.t = answer.Prompt.ExpiresAt // equality is valid, matching existing stageTransition.
	extended, err := e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r)
	if err != nil || !extended.Prompt.Extended || extended.Prompt.Expired || !extended.Prompt.ExpiresAt.Equal(answer.Prompt.ExpiresAt.Add(30*time.Second)) {
		t.Fatal(extended, err)
	}
	e.clock.tick()
	e.clock.t = e.clock.t.Add(time.Hour)
	before = e.snapshot()
	replay, err = e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r)
	if err != nil || !replay.Prompt.Expired || port.writes != 2 || !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal(replay, err)
	}
	c.state.Yes = false
	if got, err := e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r); !errors.Is(err, ErrForbidden) || got != nil {
		t.Fatal("unsafe replay", got, err)
	}
}
func TestCallInPromptSecondInvitationAndOldIdentity(t *testing.T) {
	e, _, port, r := callerPromptEnv(t)
	first, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Rev = 1
	r.PromptID = "prompt-two"
	e.clock.t = first.Prompt.ExpiresAt
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrInvalidState) {
		t.Fatal("equality replaced live prompt", err)
	}
	e.clock.t = e.clock.t.Add(time.Nanosecond)
	second, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil || second.Prompt.Extended || e.person(viewer1.UserID).CallIn.Prompts != 2 {
		t.Fatal(second, err)
	}
	r.PromptID = "prompt-one"
	r.Rev = 2
	before := e.snapshot()
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err == nil || !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal("old ID restored", err)
	}
	port.st.Prompt = nil
	r.PromptID = "prompt-two"
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrStale) {
		t.Fatal("cleared prompt recreated", err)
	}
}

func TestCallInPromptSurvivesRealQuestionPresentation(t *testing.T) {
	for _, when := range []string{"before-prompt", "during-prompt"} {
		t.Run(when, func(t *testing.T) {
			e, _, _, r := callerPromptEnv(t)
			present := func() {
				e.clock.tick()
				if _, err := e.f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
					t.Fatal(err)
				}
				e.clock.tick()
			}
			if when == "before-prompt" {
				present()
				offers, err := e.f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
				if err != nil || len(offers.Offers) != 1 {
					t.Fatal("presenting offer disappeared", offers, err)
				}
			}
			prompted, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
			if err != nil {
				t.Fatal(err)
			}
			if when == "during-prompt" {
				present()
			}
			r.Rev = prompted.StageRev
			answer, err := e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r)
			if err != nil || !answer.Prompt.Extended {
				t.Fatal(answer, err)
			}
			e.clock.tick()
			if _, err := e.f.FinishQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
				t.Fatal(err)
			}
			if _, err := e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) {
				t.Fatal("finished question remained actionable", err)
			}
		})
	}
}

func TestCallInPromptRejectsUnsafeCommands(t *testing.T) {
	for _, extend := range []bool{false, true} {
		for _, mode := range []string{"signed-out", "bad-id", "negative-rev", "no-consent-port", "no-stage-port", "unknown-code", "wrong-user", "hidden", "refused", "consent-error", "withdrawn", "revoked", "stage-error", "write-error", "bad-result", "stale-rev", "wrong-stage", "bad-mirror", "expired", "rate-limit", "malformed-author"} {
			t.Run(fmt.Sprintf("%v/%s", extend, mode), func(t *testing.T) {
				e, c, port, r := callerPromptEnv(t)
				caller := hostUser
				if extend {
					if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
						t.Fatal(err)
					}
					r.Rev = 1
					caller = viewer1
					e.clock.tick()
				}
				switch mode {
				case "signed-out":
					caller = Caller{}
				case "bad-id":
					r.PromptID = "bad/id"
				case "negative-rev":
					r.Rev = -1
				case "no-consent-port":
					e.f.callInConsents = nil
				case "no-stage-port":
					e.f.callInPrompts = nil
				case "unknown-code":
					r.Code = "zzzzzz"
				case "wrong-user":
					caller = viewer2
				case "hidden":
					q := e.question(r.QuestionID)
					q.Status = dbo4askstage.QuestionHidden
					e.setRecord(questionKey(r.QuestionID), q)
				case "refused":
					q := e.question(r.QuestionID)
					v := "declinedConsent"
					q.CallIn.Outcome = &v
					e.setRecord(questionKey(r.QuestionID), q)
				case "consent-error":
					c.readErr = errFault
				case "withdrawn":
					c.state.Yes = false
				case "revoked":
					c.state.Revoked = true
				case "stage-error":
					port.readErr = errFault
				case "write-error":
					port.writeErr = errFault
				case "bad-result":
					port.bad = true
				case "stale-rev":
					r.Rev = 99
				case "wrong-stage":
					port.st.Prompt = &CallInRoomPrompt{UserID: viewer2.UserID, QuestionID: r.QuestionID, PromptID: "other", ExpiresAt: e.clock.now().Add(time.Minute)}
				case "bad-mirror":
					p := e.person(viewer1.UserID)
					if extend {
						p.CallIn.ExpiresAt = p.CallIn.ExpiresAt.Add(time.Second)
					} else {
						p.CallIn.Prompts = -1
					}
					e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
				case "expired":
					if extend {
						e.clock.t = port.st.Prompt.ExpiresAt.Add(time.Nanosecond)
					} else {
						p := e.person(viewer1.UserID)
						p.CallIn.State = "accepted"
						p.CallIn.Prompts = 1
						p.CallIn.PromptID = "old"
						p.CallIn.ExpiresAt = e.clock.now().Add(-time.Second)
						e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
					}
				case "rate-limit":
					var adm admission
					if err := e.f.admit(&adm, caller.UserID, "other"); err != nil {
						t.Fatal(err)
					}
				case "malformed-author":
					q := e.question(r.QuestionID)
					q.Author.UserID = "bad/user"
					e.setRecord(questionKey(r.QuestionID), q)
				}
				before := e.snapshot()
				var got *CallInPromptAnswer
				var err error
				if extend {
					got, err = e.f.ExtendCallInPromptByCode(t.Context(), caller, r)
				} else {
					got, err = e.f.PromptCallInByCode(t.Context(), caller, r)
				}
				if err == nil || got != nil || !reflect.DeepEqual(before, e.snapshot()) {
					t.Fatal("unsafe command wrote/succeeded", got, err)
				}
			})
		}
	}
}
func TestCallInPromptPrivateReads(t *testing.T) {
	for _, host := range []bool{false, true} {
		for _, mode := range []string{"valid", "empty", "other-caller", "signed-out", "unconfigured", "unknown-code", "ended", "stage-error", "bad-id", "bad-owner", "missing-question", "bad-mirror", "withdrawn", "presenting-mismatch", "outcome"} {
			t.Run(fmt.Sprintf("%v/%s", host, mode), func(t *testing.T) {
				e, c, port, r := callerPromptEnv(t)
				if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
					t.Fatal(err)
				}
				caller := viewer1
				if host {
					caller = hostUser
				}
				switch mode {
				case "empty":
					port.st.Prompt = nil
				case "other-caller":
					caller = viewer2
				case "signed-out":
					caller = Caller{}
				case "unconfigured":
					e.f.callInPrompts = nil
				case "unknown-code":
					r.Code = "zzzzzz"
				case "ended":
					controls := e.controls()
					now := e.clock.now()
					controls.EndedAt = &now
					e.setRecord(dal4askstage.NewControlsKey(testShow), controls)
				case "stage-error":
					port.readErr = errFault
				case "bad-id":
					port.st.Prompt.QuestionID = "bad"
				case "bad-owner":
					q := e.question(r.QuestionID)
					q.Author.UserID = viewer2.UserID
					e.setRecord(questionKey(r.QuestionID), q)
				case "missing-question":
					port.st.Prompt.QuestionID = "q_999999999999999999"
				case "bad-mirror":
					p := e.person(viewer1.UserID)
					p.CallIn.PromptID = "other"
					e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
				case "withdrawn":
					c.state.Yes = false
				case "outcome":
					q := e.question(r.QuestionID)
					outcome := "removed"
					q.CallIn.Outcome = &outcome
					e.setRecord(questionKey(r.QuestionID), q)
				case "presenting-mismatch":
					q := e.question(r.QuestionID)
					q.Status = dbo4askstage.QuestionPresenting
					e.setRecord(questionKey(r.QuestionID), q)
				}
				before := e.snapshot()
				var got *CallInPromptAnswer
				var err error
				if host {
					got, err = e.f.HostCallInPromptByCode(t.Context(), caller, r.Code)
				} else {
					got, err = e.f.MyCallInPromptByCode(t.Context(), caller, r.Code)
				}
				retired := host && (mode == "bad-id" || mode == "bad-owner" || mode == "missing-question" || mode == "bad-mirror" || mode == "withdrawn" || mode == "presenting-mismatch" || mode == "outcome")
				success := mode == "valid" || mode == "empty" || (mode == "other-caller" && !host) || retired
				if retired && (got == nil || got.StageRev != port.st.Rev) {
					t.Fatal("lost authoritative revision", got, err)
				}
				if (err == nil) != success {
					t.Fatal(got, err)
				}
				if mode == "valid" && (got.Prompt == nil || got.Prompt.PromptID != r.PromptID) {
					t.Fatal(got)
				}
				if success && mode != "valid" && got.Prompt != nil {
					t.Fatal("leaked another prompt", got)
				}
				if !reflect.DeepEqual(before, e.snapshot()) {
					t.Fatal("read mutated records")
				}
			})
		}
	}
}
func TestCallInPromptStorageFailures(t *testing.T) {
	for _, op := range []string{"prompt", "extend", "own", "host"} {
		t.Run(op, func(t *testing.T) {
			for n := 1; n < 20; n++ {
				e, c, port, r := callerPromptEnv(t)
				if op != "prompt" {
					if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
						t.Fatal(err)
					}
					r.Rev = 1
					e.clock.tick()
				}
				before := e.snapshot()
				db := callInROFault{&faultyDB{inner: e.db, failAt: n}}
				fac := e.facade(db)
				fac.callInConsents = c
				fac.callInWording = CallerBroadcastNoticeID
				fac.callInPrompts = port
				fac.callInTurns = e.f.callInTurns
				fac.callInEntitlements = e.f.callInEntitlements
				var err error
				switch op {
				case "prompt":
					_, err = fac.PromptCallInByCode(t.Context(), hostUser, r)
				case "extend":
					_, err = fac.ExtendCallInPromptByCode(t.Context(), viewer1, r)
				case "own":
					_, err = fac.MyCallInPromptByCode(t.Context(), viewer1, r.Code)
				case "host":
					_, err = fac.HostCallInPromptByCode(t.Context(), hostUser, r.Code)
				}
				if err == nil {
					return
				}
				if !errors.Is(err, errFault) || !reflect.DeepEqual(before, e.snapshot()) {
					t.Fatal(n, err)
				}
			}
			t.Fatal("fault walk exhausted")
		})
	}
}

func TestCallInPromptMirrorAndPresentingStorageFailures(t *testing.T) {
	t.Run("same-prompt-bad-mirror", func(t *testing.T) {
		e, _, port, r := callerPromptEnv(t)
		if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
			t.Fatal(err)
		}
		port.st.Prompt.ExpiresAt = port.st.Prompt.ExpiresAt.Add(time.Second)
		if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrInvalidState) {
			t.Fatal(err)
		}
	})
	t.Run("cleared-prompt-still-live-person", func(t *testing.T) {
		e, _, port, r := callerPromptEnv(t)
		if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
			t.Fatal(err)
		}
		port.st.Prompt = nil
		r.Rev = 1
		r.PromptID = "second"
		if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrInvalidState) {
			t.Fatal(err)
		}
	})
	for _, op := range []string{"prompt", "offers", "host-read"} {
		t.Run(op, func(t *testing.T) {
			for n := 1; n < 20; n++ {
				e, c, port, r := callerPromptEnv(t)
				if op == "host-read" {
					if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
						t.Fatal(err)
					}
				}
				e.clock.tick()
				if _, err := e.f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
					t.Fatal(err)
				}
				e.clock.tick()
				db := callInROFault{&faultyDB{inner: e.db, failAt: n}}
				fac := e.facade(db)
				fac.callInPrompts = port
				fac.callInTurns = e.f.callInTurns
				fac.callInEntitlements = e.f.callInEntitlements
				fac.callInConsents = c
				fac.callInWording = CallerBroadcastNoticeID
				var err error
				switch op {
				case "prompt":
					_, err = fac.PromptCallInByCode(t.Context(), hostUser, r)
				case "host-read":
					_, err = fac.HostCallInPromptByCode(t.Context(), hostUser, r.Code)
				default:
					_, err = fac.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
				}
				if err == nil {
					return
				}
				if !errors.Is(err, errFault) {
					t.Fatal(n, err)
				}
			}
			t.Fatal("no success")
		})
	}
}
func TestCallInExpiredFirstInvitationReturnsToHostQueue(t *testing.T) {
	e, _, _, r := callerPromptEnv(t)
	first, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, elapsed := range []time.Duration{0, time.Nanosecond} {
		e.clock.t = first.Prompt.ExpiresAt.Add(elapsed)
		queue, err := e.f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if elapsed > 0 {
			want = 1
		}
		if len(queue.Offers) != want {
			t.Fatal(queue, want)
		}
	}
	p := e.person(viewer1.UserID)
	p.CallIn.Prompts = 2
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	queue, err := e.f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
	if err != nil || len(queue.Offers) != 0 {
		t.Fatal("third invitation exposed", queue, err)
	}
}
