// Copyright (c) 2026 Sneat.co
package facade4amastage

import (
	"context"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// CallInRoomPrompt is private port data. UserID is never returned by HTTP.
type CallInRoomPrompt struct {
	UserID, QuestionID, PromptID string
	ExpiresAt                    time.Time
	ExtendedAt                   *time.Time
}
type CallInStage struct {
	Rev    int
	Prompt *CallInRoomPrompt
}

// CallInPrompts preserves every other stage field. All operations use tx;
// Prompt/Extend may read before their write, so product writes follow them.
type CallInPrompts interface {
	Read(context.Context, dal.ReadSession, dal4amastage.ShowRef) (CallInStage, error)
	Prompt(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, int, string, CallInRoomPrompt) (CallInStage, error)
	Extend(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, int, string, CallInRoomPrompt) (CallInStage, error)
}
type CallInPromptRequest struct {
	Code, QuestionID, PromptID string
	Rev                        int
}
type PrivateCallInPrompt struct {
	QuestionID string    `json:"questionID"`
	PromptID   string    `json:"promptID"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Extended   bool      `json:"extended"`
	Expired    bool      `json:"expired"`
}
type CallInPromptAnswer struct {
	ServerTime time.Time            `json:"serverTime"`
	StageRev   int                  `json:"stageRev"`
	Prompt     *PrivateCallInPrompt `json:"prompt"`
}

func promptAnswer(st CallInStage, now time.Time) *CallInPromptAnswer {
	a := &CallInPromptAnswer{ServerTime: now, StageRev: st.Rev}
	if p := st.Prompt; p != nil {
		a.Prompt = &PrivateCallInPrompt{QuestionID: p.QuestionID, PromptID: p.PromptID, ExpiresAt: p.ExpiresAt, Extended: p.ExtendedAt != nil, Expired: now.After(p.ExpiresAt)}
	}
	return a
}
func (f *Facade) promptReady() error {
	if err := f.callInReady(); err != nil {
		return err
	}
	if f.callInPrompts == nil {
		return ErrCallInUnavailable
	}
	return nil
}
func validPromptRequest(r CallInPromptRequest) bool {
	return validQuestionID(r.QuestionID) && callInID.MatchString(r.PromptID) && r.Rev >= 0
}
func promptMatches(p *dbo4amastage.PersonCallIn, pr *CallInRoomPrompt, uid string) bool {
	return p != nil && pr != nil && p.State == "prompted" && p.PromptID == pr.PromptID && p.QuestionID == pr.QuestionID && pr.UserID == uid && p.ExpiresAt.Equal(pr.ExpiresAt)
}
func (f *Facade) promptSafe(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, q *dbo4amastage.QuestionDbo, p *dbo4amastage.PersonDbo, id string) error {
	if p.FollowUpRoomID != "" {
		return ErrForbidden
	}
	if callInStatus(id, q, p) == nil || q.CallIn.Outcome != nil || !callInID.MatchString(q.Author.UserID) {
		return ErrInvalidState
	}
	active, err := callInQuestionActive(ctx, tx, show, q, id)
	if err != nil {
		return err
	}
	if !active {
		return ErrInvalidState
	}
	consent, err := f.callInConsents.Read(ctx, tx, show, q.Author.UserID)
	if err != nil {
		return err
	}
	if consent.Removed || consent.Revoked || !consent.Yes || consent.Wording != f.callInWording {
		return ErrForbidden
	}
	return nil
}

// PromptCallInByCode creates one host invitation. PromptID is its stable retry
// identity. The owning Calendar caller grant and stage/person mirror commit
// atomically; this is not speaker acceptance or room admission.
func (f *Facade) PromptCallInByCode(ctx context.Context, caller Caller, r CallInPromptRequest) (*CallInPromptAnswer, error) {
	return f.changeCallInPrompt(ctx, caller, r, false)
}
func (f *Facade) ExtendCallInPromptByCode(ctx context.Context, caller Caller, r CallInPromptRequest) (*CallInPromptAnswer, error) {
	return f.changeCallInPrompt(ctx, caller, r, true)
}
func (f *Facade) changeCallInPrompt(ctx context.Context, caller Caller, r CallInPromptRequest, extend bool) (*CallInPromptAnswer, error) {
	if err := callInCaller(caller); err != nil {
		return nil, err
	}
	if !validPromptRequest(r) {
		return nil, ErrBadRequest
	}
	if err := f.promptReady(); err != nil {
		return nil, err
	}
	if !extend {
		if err := f.turnsReady(); err != nil {
			return nil, err
		}
	}
	show, err := f.ResolveCode(ctx, r.Code)
	if err != nil {
		return nil, err
	}
	var answer *CallInPromptAnswer
	var adm admission
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if !extend {
			access, err := f.callInEntitlements.Read(ctx, tx, show, caller.UserID)
			if err != nil {
				return err
			}
			if !access.CanHost {
				return ErrForbidden
			}
		}
		if err := callInShow(ctx, tx, show, r.Code); err != nil {
			return err
		}
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if err := checkDemoGuest(s); err != nil {
			return err // a demo's third guest is refused at prompt too
		}
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: r.QuestionID})
		if err != nil {
			return err
		}
		if extend && q.Author.UserID != caller.UserID {
			return ErrQuestionNotFound
		}
		if !callInID.MatchString(q.Author.UserID) {
			return ErrInvalidState
		}
		p, pr, _, err := getPerson(ctx, tx, show, q.Author.UserID, time.Time{})
		if err != nil {
			return err
		}
		if err := f.promptSafe(ctx, tx, show, q, p, r.QuestionID); err != nil {
			return err
		}
		st, err := f.callInPrompts.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		now := f.clock()
		match := st.Prompt != nil && st.Prompt.PromptID == r.PromptID && st.Prompt.QuestionID == r.QuestionID && st.Prompt.UserID == q.Author.UserID
		if extend {
			if !match || !promptMatches(p.CallIn, st.Prompt, caller.UserID) {
				return ErrStale
			}
			if st.Prompt.ExtendedAt != nil {
				answer = promptAnswer(st, now)
				return nil
			}
			if st.Rev != r.Rev {
				return ErrStale
			}
			if now.After(st.Prompt.ExpiresAt) {
				return ErrInvalidState
			}
		} else {
			if match {
				if !promptMatches(p.CallIn, st.Prompt, q.Author.UserID) {
					return ErrInvalidState
				}
				access, err := f.callInEntitlements.Read(ctx, tx, show, q.Author.UserID)
				if err != nil {
					return err
				}
				if access.ContactID == "" || !slices.Contains(access.Roles, "caller") {
					return ErrForbidden
				}
				answer = promptAnswer(st, now)
				return nil
			}
			// A cleared/replaced invitation must never be recreated by an old retry.
			if p.CallIn.PromptID == r.PromptID {
				return ErrStale
			}
			if st.Rev != r.Rev {
				return ErrStale
			}
			if st.Prompt != nil && !now.After(st.Prompt.ExpiresAt) {
				return ErrInvalidState
			}
			if p.CallIn.Prompts >= 2 || p.CallIn.State == "accepted" {
				return ErrInvalidState
			}
			if p.CallIn.Prompts > 0 && !now.After(p.CallIn.ExpiresAt) {
				return ErrInvalidState
			}
		}
		if err := f.admit(&adm, caller.UserID, actionToken(show, "call-in-prompt", r.QuestionID, r.PromptID)); err != nil {
			return err
		}
		desired := CallInRoomPrompt{UserID: q.Author.UserID, QuestionID: r.QuestionID, PromptID: r.PromptID}
		if extend {
			st, err = f.callInPrompts.Extend(ctx, tx, show, r.Rev, caller.UserID, desired)
		} else {
			st, err = f.prepareCallerPrompt(ctx, tx, show, r.Rev, caller.UserID, desired)
		}
		if err != nil {
			return err
		}
		// The port guarantees the same identified prompt; guard malformed adapters
		// before mirroring their result so the preceding room write rolls back too.
		if st.Prompt == nil || st.Prompt.UserID != desired.UserID || st.Prompt.QuestionID != desired.QuestionID || st.Prompt.PromptID != desired.PromptID {
			return ErrInvalidState
		}
		p.CallIn.ExpiresAt = st.Prompt.ExpiresAt
		if !extend {
			p.CallIn.State = "prompted"
			p.CallIn.PromptID = r.PromptID
			p.CallIn.Prompts++
		}
		if err := tx.Update(ctx, pr.Key(), []update.Update{set(p.CallIn, "callIn")}); err != nil {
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

// Initial Offer creation is approved-only; an already offered question remains
// actionable while the host presents it, until it is finished or removed.
func callInQuestionActive(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, q *dbo4amastage.QuestionDbo, id string) (bool, error) {
	if !callInQuestionNamed(q) {
		return false, nil
	}
	if q.Status == dbo4amastage.QuestionApproved {
		return true, nil
	}
	if q.Status != dbo4amastage.QuestionPresenting {
		return false, nil
	}
	controls, _, err := getControls(ctx, tx, show)
	if err != nil {
		return false, err
	}
	return dbo4amastage.Value(controls.Current) == id, nil
}
