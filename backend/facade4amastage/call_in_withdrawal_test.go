// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"errors"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"reflect"
	"testing"
)

func TestCallInWithdrawalBeforeOffer(t *testing.T) {
	e, c, r := callInEnv(t)
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	before := e.snapshot()
	if got, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) || got != nil {
		t.Fatal("withdrawn question offered", got, err)
	}
	if c.prepares != 0 || !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal("withdrawal caused consent/write")
	}
}
func TestCallInWithdrawalAfterOffer(t *testing.T) {
	e, _, r := callInEnv(t)
	if _, err := e.f.OfferCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	before := e.snapshot()
	own, err := e.f.MyCallInByCode(t.Context(), viewer1, r.Code)
	if err != nil || own.CallIn == nil || own.CallIn.Eligible {
		t.Fatal("withdrawn own offer eligible", own, err)
	}
	retry, err := e.f.OfferCallInByCode(t.Context(), viewer1, r)
	if err != nil || retry == nil || retry.Eligible {
		t.Fatal("withdrawn retry eligible", retry, err)
	}
	queue, err := e.f.CallInOffersByCode(t.Context(), hostUser, r.Code, "")
	if err != nil || len(queue.Offers) != 0 {
		t.Fatal("withdrawn host offer", queue, err)
	}
	if !reflect.DeepEqual(before, e.snapshot()) {
		t.Fatal("read/retry mutated withdrawal")
	}
}
func TestCallInWithdrawalRejectsPromptAndExtension(t *testing.T) {
	for _, prompted := range []bool{false, true} {
		t.Run(map[bool]string{false: "before-prompt", true: "during-prompt"}[prompted], func(t *testing.T) {
			e, _, port, r := callerPromptEnv(t)
			if prompted {
				answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
				if err != nil {
					t.Fatal(err)
				}
				r.Rev = answer.StageRev
			}
			e.clock.tick()
			if _, err := e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
				t.Fatal(err)
			}
			e.clock.tick()
			before := e.snapshot()
			writes := port.writes
			if prompted {
				if got, err := e.f.ExtendCallInPromptByCode(t.Context(), viewer1, r); !errors.Is(err, ErrInvalidState) || got != nil {
					t.Fatal("withdrawn extension", got, err)
				}
			} else {
				if got, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrInvalidState) || got != nil {
					t.Fatal("withdrawn prompt", got, err)
				}
			}
			if !reflect.DeepEqual(before, e.snapshot()) || port.writes != writes {
				t.Fatal("withdrawn invitation wrote")
			}
		})
	}
}
func TestCallInLiteralRemovedTextIsNotWithdrawal(t *testing.T) {
	e, _, r := callInEnv(t)
	e.clock.tick()
	r.QuestionID = e.submitAs(viewer1, "literal-removed-text", dbo4amastage.RemovedText)
	e.approve(r.QuestionID)
	e.clock.tick()
	got, err := e.f.OfferCallInByCode(t.Context(), viewer1, r)
	if err != nil || !got.Eligible {
		t.Fatal("legal text treated as withdrawal", got, err)
	}
}
