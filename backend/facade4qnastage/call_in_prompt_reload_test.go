// Copyright (c) 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"strings"
	"testing"
	"time"
)

func TestHostPromptReloadOmitsUnsafeIdentityButKeepsRevision(t *testing.T) {
	e, _, port, r := callerPromptEnv(t)
	first, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	if err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err = e.f.RemoveOwnQuestion(t.Context(), viewer1, QuestionRequest{Show: testShow, QuestionID: r.QuestionID}); err != nil {
		t.Fatal(err)
	}
	e.clock.t = first.Prompt.ExpiresAt.Add(time.Second)
	view, err := e.f.HostCallInPromptByCode(t.Context(), hostUser, r.Code)
	if err != nil || view.Prompt != nil || view.StageRev != first.StageRev {
		t.Fatal("unsafe old invitation hid revision", view, err)
	}
	if own, err := e.f.MyCallInPromptByCode(t.Context(), viewer1, r.Code); !errors.Is(err, ErrInvalidState) || own != nil {
		t.Fatal("own unsafe read", own, err)
	}
	next := e.submitAs(viewer2, "new-caller-question", "Another question")
	e.approve(next)
	e.clock.tick()
	if _, err = e.f.OfferCallInByCode(t.Context(), viewer2, OfferCallInRequest{Code: r.Code, QuestionID: next, RequestID: "offer-two", Wording: CallerBroadcastNoticeID}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, CallInPromptRequest{Code: r.Code, QuestionID: next, PromptID: "prompt-two", Rev: view.StageRev})
	if err != nil || answer.Prompt == nil || answer.Prompt.QuestionID != next || port.st.Prompt.UserID != viewer2.UserID {
		t.Fatal(answer, err)
	}
}
func TestHostPromptReloadDoesNotMaskConsentReadFailure(t *testing.T) {
	for _, fault := range []error{errFault, ErrInvalidState, ErrForbidden} {
		e, c, _, r := callerPromptEnv(t)
		if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
			t.Fatal(err)
		}
		c.readErr = fault
		if got, err := e.f.HostCallInPromptByCode(t.Context(), hostUser, r.Code); !errors.Is(err, fault) || got != nil {
			t.Fatal("read failure hidden", got, err)
		}
	}
}

// A storage failure that happens to equal the domain missing-question error
// is not evidence of an absent record.
type promptQuestionReadFault struct {
	dal.TransactionCoordinator
	fault error
}

func (d promptQuestionReadFault) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, promptQuestionFaultTx{tx, d.fault})
	}, opts...)
}

type promptQuestionFaultTx struct {
	dal.ReadTransaction
	fault error
}

func (tx promptQuestionFaultTx) Get(ctx context.Context, r record.Record) error {
	if strings.Contains(r.Key().String(), "/questions/") {
		return tx.fault
	}
	return tx.ReadTransaction.Get(ctx, r)
}
func TestHostPromptReloadDoesNotMaskQuestionReadFailure(t *testing.T) {
	e, c, port, r := callerPromptEnv(t)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
		t.Fatal(err)
	}
	fac := e.facade(promptQuestionReadFault{e.db, ErrQuestionNotFound})
	fac.callInPrompts = port
	fac.callInConsents = c
	fac.callInWording = CallerBroadcastNoticeID
	if got, err := fac.HostCallInPromptByCode(t.Context(), hostUser, r.Code); !errors.Is(err, ErrQuestionNotFound) || got != nil {
		t.Fatal("storage failure masked as absent", got, err)
	}
}
