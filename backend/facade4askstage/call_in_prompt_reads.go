// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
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
			return ErrInvalidState
		}
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: st.Prompt.QuestionID})
		if err != nil {
			return err
		}
		if q.Author.UserID != st.Prompt.UserID {
			return ErrInvalidState
		}
		p, _, _, err := getPerson(ctx, tx, show, q.Author.UserID, time.Time{})
		if err != nil {
			return err
		}
		if !promptMatches(p.CallIn, st.Prompt, q.Author.UserID) {
			return ErrInvalidState
		}
		if err := f.promptSafe(ctx, tx, show, q, p, st.Prompt.QuestionID); err != nil {
			return err
		}
		answer = promptAnswer(st, now)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}
