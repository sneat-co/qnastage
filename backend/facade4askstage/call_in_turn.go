// Copyright (c) 2026 Sneat.co
package facade4askstage

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

type PrivateCallInTurn struct {
	QuestionID string    `json:"questionID"`
	PromptID   string    `json:"promptID"`
	EndsAt     time.Time `json:"endsAt"`
	Expired    bool      `json:"expired"`
}

// CallInTurnAnswer reports database state, not a credential or disconnection.
type CallInTurnAnswer struct {
	ServerTime          time.Time          `json:"serverTime"`
	StageRev            int                `json:"stageRev"`
	RolesCleanupPending bool               `json:"rolesCleanupPending,omitempty"`
	Turn                *PrivateCallInTurn `json:"turn"`
}

func turnAnswer(st CallInTurnStage, qid string, now time.Time) *CallInTurnAnswer {
	a := &CallInTurnAnswer{ServerTime: now, StageRev: st.Rev}
	if st.Turn != nil {
		a.Turn = &PrivateCallInTurn{QuestionID: qid, PromptID: st.Turn.PromptID, EndsAt: st.Turn.EndsAt, Expired: !now.Before(st.Turn.EndsAt)}
	}
	return a
}
func (f *Facade) turnsReady() error {
	if f.callInTurns == nil || f.callInEntitlements == nil {
		return ErrCallInUnavailable
	}
	return nil
}
func acceptedTurnMatches(p *dbo4askstage.PersonCallIn, t *CallInRoomTurn, qid, uid string) bool {
	return p != nil && t != nil && p.State == "accepted" && p.QuestionID == qid && p.PromptID == t.PromptID && t.UserID == uid
}

type acceptSnapshot struct {
	stage        CallInTurnStage
	person       *dbo4askstage.PersonDbo
	personRecord record.Record
	show         *dbo4askstage.ShowDbo
	replay       bool
}

func (f *Facade) readAccept(ctx context.Context, tx dal.ReadwriteTransaction, show dal4askstage.ShowRef, uid string, r CallInPromptRequest) (acceptSnapshot, error) {
	var v acceptSnapshot
	if err := callInShow(ctx, tx, show, r.Code); err != nil {
		return v, err
	}
	q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: r.QuestionID})
	if err != nil {
		return v, err
	}
	if q.Author.UserID != uid {
		return v, ErrQuestionNotFound
	}
	v.person, v.personRecord, _, err = getPerson(ctx, tx, show, uid, time.Time{})
	if err != nil {
		return v, err
	}
	if err = f.promptSafe(ctx, tx, show, q, v.person, r.QuestionID); err != nil {
		return v, err
	}
	v.stage, err = f.callInTurns.Read(ctx, tx, show)
	if err != nil {
		return v, err
	}
	access, err := f.callInEntitlements.Read(ctx, tx, show, uid)
	if err != nil {
		return v, err
	}
	if access.ContactID == "" {
		return v, ErrForbidden
	}
	if acceptedTurnMatches(v.person.CallIn, v.stage.Turn, r.QuestionID, uid) && v.stage.Turn.PromptID == r.PromptID {
		if !f.clock().Before(v.stage.Turn.EndsAt) || !slices.Contains(v.stage.OnAir, uid) || !slices.Contains(access.Roles, ParticipantRoleSpeaker) {
			return v, ErrInvalidState
		}
		v.replay = true
		return v, nil
	}
	if v.stage.Rev != r.Rev {
		return v, ErrStale
	}
	if !promptMatches(v.person.CallIn, v.stage.Prompt, uid) || v.stage.Prompt.PromptID != r.PromptID || v.stage.Prompt.QuestionID != r.QuestionID {
		return v, ErrStale
	}
	if f.clock().After(v.stage.Prompt.ExpiresAt) {
		return v, ErrInvalidState
	}
	if !slices.Contains(access.Roles, "caller") {
		return v, ErrForbidden
	}
	v.show, err = readShow(ctx, tx, show)
	if err != nil {
		return v, err
	}
	if v.show.Settings.CallerSeconds <= 0 || v.show.Settings.CallerSeconds > 14400 {
		return v, ErrInvalidState
	}
	return v, nil
}

type expiredTurnReconciliation struct {
	turn   CallInRoomTurn
	prompt *CallInRoomPrompt
	rev    int
}

// AcceptCallInByCode accepts only the original identified invitation. A different
// expired turn is actually ended in its own atomic transaction, then the original
// invitation is retried once using only that transaction's preserved revision.
func (f *Facade) AcceptCallInByCode(ctx context.Context, caller Caller, r CallInPromptRequest) (*CallInTurnAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if !validPromptRequest(r) {
		return nil, ErrBadRequest
	}
	if err := f.promptReady(); err != nil {
		return nil, err
	}
	if err := f.turnsReady(); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return nil, err
	}
	var adm admission
	for attempt := 0; ; attempt++ {
		var answer *CallInTurnAnswer
		var reconcile *expiredTurnReconciliation
		err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			answer = nil
			reconcile = nil
			v, err := f.readAccept(ctx, tx, show, caller.UserID, r)
			if err != nil {
				return err
			}
			now := f.clock()
			if v.replay {
				answer = turnAnswer(v.stage, r.QuestionID, now)
				return nil
			}
			if old := v.stage.Turn; old != nil {
				if now.Before(old.EndsAt) {
					return ErrInvalidState
				}
				reconcile = &expiredTurnReconciliation{turn: *old, prompt: v.stage.Prompt, rev: v.stage.Rev}
				return nil
			}
			if len(v.stage.OnAir) >= 6 && !slices.Contains(v.stage.OnAir, caller.UserID) {
				return ErrInvalidState
			}
			if v.show.IsDemo() && v.show.CallInsAired >= DemoMaxGuests {
				return ErrDemoGuestLimit
			}
			proof := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4askstage.ShowRef, uid string) error {
				if actual != tx || ref != show || uid != caller.UserID {
					return ErrForbidden
				}
				current, err := f.readAccept(ctx, actual, show, uid, r)
				if err != nil {
					return err
				}
				if current.replay || current.stage.Turn != nil {
					return ErrStale
				}
				return nil
			}
			roles, err := f.callInEntitlements.PrepareAccept(ctx, tx, show, caller.UserID, proof)
			if err != nil {
				return err
			}
			if roles == nil {
				return ErrCallInUnavailable
			}
			next := v.stage
			next.Prompt = nil
			next.OnAir = slices.Clone(v.stage.OnAir)
			if !slices.Contains(next.OnAir, caller.UserID) {
				next.OnAir = append(next.OnAir, caller.UserID)
			}
			next.Turn = &CallInRoomTurn{UserID: caller.UserID, PromptID: r.PromptID, EndsAt: now.Add(time.Duration(v.show.Settings.CallerSeconds) * time.Second)}
			sw, err := f.callInTurns.Prepare(ctx, tx, show, r.Rev, caller.UserID, next)
			if err != nil {
				return err
			}
			if sw.Apply == nil || sw.Stage.Rev != r.Rev+1 || sw.Stage.Prompt != nil || !reflect.DeepEqual(sw.Stage.Turn, next.Turn) || !reflect.DeepEqual(sw.Stage.OnAir, next.OnAir) {
				return ErrInvalidState
			}
			if err = f.admit(&adm, caller.UserID, actionToken(show, "accept-call-in", r.QuestionID, r.PromptID)); err != nil {
				return err
			}
			if err = sw.Apply(ctx); err != nil {
				return err
			}
			if err = roles.Apply(ctx); err != nil {
				return err
			}
			v.person.CallIn.State = "accepted"
			if err = tx.Update(ctx, v.personRecord.Key(), []update.Update{set(v.person.CallIn, "callIn")}); err != nil {
				return err
			}
			// Guests on air: each accepted turn counts (usage, and the demo cap).
			if err = tx.Update(ctx, dal4askstage.NewShowKey(show), []update.Update{set(v.show.CallInsAired+1, "callInsAired")}); err != nil {
				return err
			}
			answer = turnAnswer(sw.Stage, r.QuestionID, now)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if reconcile == nil {
			f.notifyVideoInvalidated(ctx, show)
			return answer, nil
		}
		if attempt != 0 {
			return nil, ErrStale
		}
		ended, err := f.endExpiredCallIn(ctx, show, r.Code, caller.UserID, *reconcile)
		if err != nil {
			return nil, err
		}
		if ended.RolesCleanupPending {
			return ended, nil
		}
		r.Rev = ended.StageRev
	}
}
