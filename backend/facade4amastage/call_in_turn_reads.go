// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"slices"
	"time"
)

func (f *Facade) MyCallInTurnByCode(ctx context.Context, caller Caller, code string) (*CallInTurnAnswer, error) {
	return f.readCallInTurn(ctx, caller, code, false)
}
func (f *Facade) HostCallInTurnByCode(ctx context.Context, caller Caller, code string) (*CallInTurnAnswer, error) {
	return f.readCallInTurn(ctx, caller, code, true)
}
func (f *Facade) readCallInTurn(ctx context.Context, caller Caller, code string, host bool) (*CallInTurnAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if err := f.turnsReady(); err != nil {
		return nil, err
	}
	if !host {
		if err := f.callInReady(); err != nil {
			return nil, err
		}
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var answer *CallInTurnAnswer
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer = nil
		if host {
			a, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
			if err != nil {
				return err
			}
			if !a.CanHost {
				return ErrForbidden
			}
		}
		if host {
			s := new(dbo4amastage.ShowDbo)
			if err := mustGet(ctx, tx, record.NewRecordWithData(dal4amastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
				return err
			}
			if s.Code != code || s.LevelKind() != dbo4amastage.LevelVideo {
				return ErrInvalidState
			}
		} else if err := callInShow(ctx, tx, show, code); err != nil {
			return err
		}
		st, err := f.callInTurns.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		answer = turnAnswer(CallInTurnStage{CallInStage: CallInStage{Rev: st.Rev}}, "", f.clock())
		if st.Turn == nil || (!host && st.Turn.UserID != caller.UserID) {
			return nil
		}
		if !callInID.MatchString(st.Turn.UserID) || !callInID.MatchString(st.Turn.PromptID) || st.Turn.EndsAt.IsZero() || (!host && !slices.Contains(st.OnAir, st.Turn.UserID)) {
			return ErrInvalidState
		}
		p, _, _, err := getPerson(ctx, tx, show, st.Turn.UserID, time.Time{})
		if err != nil {
			return err
		}
		if p.CallIn == nil || !validQuestionID(p.CallIn.QuestionID) || !acceptedTurnMatches(p.CallIn, st.Turn, p.CallIn.QuestionID, st.Turn.UserID) {
			return ErrInvalidState
		}
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: p.CallIn.QuestionID})
		if err != nil {
			return err
		}
		if q.Author.UserID != st.Turn.UserID || callInStatus(p.CallIn.QuestionID, q, p) == nil {
			return ErrInvalidState
		}
		// The authorized host can inspect a current turn to stop it even after
		// consent loss. A caller's read is not authority after that safety loss.
		if !host {
			if err = f.promptSafe(ctx, tx, show, q, p, p.CallIn.QuestionID); err != nil {
				return err
			}
			a, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
			if err != nil {
				return err
			}
			if a.ContactID == "" || !slices.Contains(a.Roles, ParticipantRoleSpeaker) {
				return ErrForbidden
			}
		}
		answer = turnAnswer(st, p.CallIn.QuestionID, f.clock())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}
