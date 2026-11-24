// Copyright (c) 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"time"
)

func (f *Facade) MyCallInPromptByCode(ctx context.Context, caller Caller, code string) (*CallInPromptAnswer, error) {
	return f.readCallInPrompt(ctx, caller, code, false)
}
func (f *Facade) HostCallInPromptByCode(ctx context.Context, caller Caller, code string) (*CallInPromptAnswer, error) {
	return f.readCallInPrompt(ctx, caller, code, true)
}
func (f *Facade) readCallInPrompt(ctx context.Context, caller Caller, code string, host bool) (*CallInPromptAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if err := f.promptReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var answer *CallInPromptAnswer
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if host {
			if err := f.authorize(ctx, show, caller, levelHost); err != nil {
				return err
			}
		}
		if err := callInShow(ctx, tx, show, code); err != nil {
			return err
		}
		st, err := f.callInPrompts.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		now := f.clock()
		answer = promptAnswer(CallInStage{Rev: st.Rev}, now)
		if st.Prompt == nil || (!host && st.Prompt.UserID != caller.UserID) {
			return nil
		}
		if !validQuestionID(st.Prompt.QuestionID) || !callInID.MatchString(st.Prompt.UserID) {
			return promptReadRefusal(host, ErrInvalidState)
		}
		q := new(dbo4qnastage.QuestionDbo)
		exists, err := get(ctx, tx, record.NewRecordWithData(dal4qnastage.NewQuestionKey(show, st.Prompt.QuestionID), q))
		if err != nil {
			return err
		}
		if !exists {
			return promptReadRefusal(host, ErrQuestionNotFound)
		}
		if q.Author.UserID != st.Prompt.UserID {
			return promptReadRefusal(host, ErrInvalidState)
		}
		p, _, _, err := getPerson(ctx, tx, show, q.Author.UserID, time.Time{})
		if err != nil {
			return err
		}
		if !promptMatches(p.CallIn, st.Prompt, q.Author.UserID) {
			return promptReadRefusal(host, ErrInvalidState)
		}
		// Keep safety facts separate from read failures: a healthy host snapshot
		// may omit an unsafe old invitation, but storage/consent errors never
		// become a successful absent prompt (even domain-shaped errors).
		if callInStatus(st.Prompt.QuestionID, q, p) == nil || q.CallIn.Outcome != nil {
			return promptReadRefusal(host, ErrInvalidState)
		}
		active, err := callInQuestionActive(ctx, tx, show, q, st.Prompt.QuestionID)
		if err != nil {
			return err
		}
		if !active {
			return promptReadRefusal(host, ErrInvalidState)
		}
		consent, err := f.callInConsents.Read(ctx, tx, show, q.Author.UserID)
		if err != nil {
			return err
		}
		if consent.Removed || consent.Revoked || !consent.Yes || consent.Wording != f.callInWording {
			return promptReadRefusal(host, ErrForbidden)
		}
		answer = promptAnswer(st, now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}

// The host retains a successful room snapshot's revision without exposing a
// retired invitation. This is not a promise that another prompt can start:
// Prompt still enforces current revision, expiry and caller safety.
func promptReadRefusal(host bool, reason error) error {
	if host {
		return nil
	}
	return reason
}
