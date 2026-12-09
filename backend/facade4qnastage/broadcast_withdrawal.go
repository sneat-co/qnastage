// Copyright (c) 2026 Sneat Co.
package facade4qnastage

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/strongo/logus"
)

// BroadcastConsentSnapshot is detached owning evidence, never client input or
// stored product state. Log copies the complete existing bounded consent log;
// it is not a monotonic generation or proof against arbitrary historical ABA.
type BroadcastConsentSnapshot struct {
	Present bool
	Answer  string
	At      time.Time
	Wording string
	Log     []BroadcastConsentLogEntry
}

// BroadcastConsentLogEntry is a value-only copy of one owning consent log leaf.
type BroadcastConsentLogEntry struct {
	Purpose string
	Answer  string
	At      time.Time
	Wording string
}

func validBroadcastConsent(answer string, at time.Time, wording string) bool {
	return (answer == "yes" || answer == "withdrawn") && !at.IsZero() && at.Year() >= 1 && at.Year() <= 9999 && callInID.MatchString(wording)
}

func (v BroadcastConsentSnapshot) valid() bool {
	if len(v.Log) > 10 {
		return false
	}
	for _, entry := range v.Log {
		if entry.Purpose != "broadcast" || !validBroadcastConsent(entry.Answer, entry.At, entry.Wording) {
			return false
		}
	}
	if !v.Present {
		return v.Answer == "" && v.At.IsZero() && v.Wording == ""
	}
	return validBroadcastConsent(v.Answer, v.At, v.Wording)
}

// Compare timestamp instants, ignoring process-local monotonic/location data
// that cannot survive storage. Keep every bounded log leaf and its order.
func (v BroadcastConsentSnapshot) equal(other BroadcastConsentSnapshot) bool {
	if v.Present != other.Present || v.Answer != other.Answer || !v.At.Round(0).Equal(other.At.Round(0)) || v.Wording != other.Wording || len(v.Log) != len(other.Log) {
		return false
	}
	for i, entry := range v.Log {
		o := other.Log[i]
		if entry.Purpose != o.Purpose || entry.Answer != o.Answer || !entry.At.Round(0).Equal(o.At.Round(0)) || entry.Wording != o.Wording {
			return false
		}
	}
	return true
}

type BroadcastWithdrawalWrite struct {
	Saved BroadcastConsentSnapshot
	Apply func(context.Context) error
}

// BroadcastConsentWithdrawal owns consent reads/preparation through the supplied
// transaction. Withdrawal preserves absence: Saved.Present is true only for
// the caller's own existing consent. Apply is write-only and transaction-bound.
type BroadcastConsentWithdrawal interface {
	PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, string) (BroadcastWithdrawalWrite, error)
	ReadOwnConsent(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (BroadcastConsentSnapshot, error)
}
type BroadcastWithdrawalCleanup struct {
	Scope string `json:"scope"`
	State string `json:"state"`
}
type BroadcastWithdrawalAnswer struct {
	Consent string                     `json:"consent"`
	Cleanup BroadcastWithdrawalCleanup `json:"cleanup"`
}
type broadcastWithdrawalUnavailable struct{ cause error }

func (broadcastWithdrawalUnavailable) Error() string { return "broadcast withdrawal unavailable" }

// withdrawalCause peels the unavailable wrapping (which deliberately does not
// unwrap for callers) down to its cause, for retry classification only.
func withdrawalCause(err error) error {
	var u broadcastWithdrawalUnavailable
	for errors.As(err, &u) {
		err = u.cause
	}
	return err
}

// WithdrawBroadcastConsentByCode saves self-consent independently of stage,
// roles and provider operations. A cleanup failure cannot roll back this save.
// It takes no video/provider operation lock and imposes no privacy-action quota.
//
// Narrow first (L68, narrow_first.go): with RoomNarrowing configured, the
// caller is narrowed out of the show's room before the transaction; a failed
// write answers as before and, with NarrowRetry, enqueues a bounded retry.
func (f *Facade) WithdrawBroadcastConsentByCode(ctx context.Context, caller Caller, code string) (*BroadcastWithdrawalAnswer, error) {
	answer, _, err := f.withdrawBroadcastConsent(ctx, caller, code, nil)
	return answer, err
}

// withdrawBroadcastConsent is the withdrawal step; task is nil for a request
// and the retry's intent for a retry. retry reports whether a failure may
// pass (a fault rather than a refusal or a settled intent).
func (f *Facade) withdrawBroadcastConsent(ctx context.Context, caller Caller, code string, task *NarrowRetryTask) (_ *BroadcastWithdrawalAnswer, retry bool, _ error) {
	if caller.UserID == "" {
		return nil, false, ErrUnauthenticated
	}
	if !validCode(code) || !callInID.MatchString(caller.UserID) {
		return nil, false, ErrBadRequest
	}
	if f.broadcastWithdrawal == nil {
		return nil, false, broadcastWithdrawalUnavailable{ErrCallInUnavailable}
	}
	askedAt := f.clock()
	if f.narrowing != nil {
		f.narrowWithdrawal(ctx, caller, code, task)
	}
	var show dal4qnastage.ShowRef
	var saved BroadcastConsentSnapshot
	var attempted bool
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		show, saved, attempted = dal4qnastage.ShowRef{}, BroadcastConsentSnapshot{}, false
		var err error
		s := new(dbo4qnastage.ShowDbo)
		show, err = resolveBroadcastShow(ctx, tx, code, s)
		if err != nil {
			return err
		}
		if task != nil {
			if err = f.withdrawalIntentOpen(ctx, tx, show, caller.UserID, *task); err != nil {
				return err
			}
		}
		plan, err := f.broadcastWithdrawal.PrepareSelfWithdrawal(ctx, tx, show, caller.UserID)
		if err == nil && (!plan.Saved.valid() || (plan.Saved.Present && plan.Saved.Answer != "withdrawn") || plan.Apply == nil) {
			err = ErrInvalidState
		}
		if err != nil {
			if s.State == dbo4qnastage.ShowStatePlanning {
				// A failed preparation cannot attest that the caller has consent.
				// Only expose its diagnostic if a separate owning read proves it.
				own, readErr := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, caller.UserID)
				if readErr != nil || !own.valid() || !own.Present {
					return staffGrantRefusal{ErrShowNotFound}
				}
			}
			return broadcastWithdrawalUnavailable{err}
		}
		if s.State == dbo4qnastage.ShowStatePlanning && !plan.Saved.Present {
			return staffGrantRefusal{ErrShowNotFound}
		}
		attempted = true
		if err = plan.Apply(ctx); err != nil {
			return broadcastWithdrawalUnavailable{err}
		}
		saved = plan.Saved
		saved.Log = slices.Clone(plan.Saved.Log)
		return nil
	})
	if err != nil {
		if errors.Is(err, errNarrowSettled) {
			return nil, false, errNarrowSettled
		}
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return nil, false, refusal.cause
		}
		if attempted && task == nil {
			_ = f.enqueueNarrowRetry(ctx, NarrowRetryTask{SpaceID: show.SpaceID, ShowID: show.ShowID, Code: code, UserID: caller.UserID, Change: NarrowConsentWithdraw, At: askedAt, Attempt: 1})
		}
		// The same classification as set_guest_stage and the call-in end: a
		// failed write may pass, and so may a fault; a refusal may not.
		return nil, attempted || !narrowRefusal(withdrawalCause(err)), broadcastWithdrawalUnavailable{err}
	}
	answer := &BroadcastWithdrawalAnswer{Consent: "absent", Cleanup: BroadcastWithdrawalCleanup{Scope: "current_call_in", State: "not_needed"}}
	f.notifyVideoInvalidated(ctx, show)
	f.dropFeatured(ctx, show, caller.UserID) // no consent: off the picture now
	if saved.Present {
		answer.Consent = "withdrawn"
	}
	answer.Cleanup.State = f.cleanupWithdrawnTurn(ctx, show, caller, code, saved)
	return answer, false, nil
}

// narrowWithdrawal narrows the caller out of the show's room before the
// withdrawal's transaction. A read that cannot find the show narrows
// nothing (the transaction then answers). A retry first checks that its
// intent is still open, so a consent given again is never narrowed.
func (f *Facade) narrowWithdrawal(ctx context.Context, caller Caller, code string, task *NarrowRetryTask) {
	var show dal4qnastage.ShowRef
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		// The transaction's own resolver: both resolve the same show.
		if show, err = resolveBroadcastShow(ctx, tx, code, new(dbo4qnastage.ShowDbo)); err != nil || task == nil {
			return err
		}
		return f.withdrawalIntentOpen(ctx, tx, show, caller.UserID, *task)
	})
	if err != nil {
		logus.Infof(ctx, "qnastage narrow-first: withdrawal not narrowed: %v", err)
		return
	}
	f.narrow(ctx, show, caller.UserID)
}

// withdrawalIntentOpen answers errNarrowSettled when the retry's show is not
// the code's any more, or the consent is already withdrawn or given again
// after the withdrawal was asked.
func (f *Facade) withdrawalIntentOpen(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, uid string, task NarrowRetryTask) error {
	if show != task.show() {
		return errNarrowSettled
	}
	c, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, uid)
	if err != nil {
		return err
	}
	if withdrawalSettled(c, task.At) {
		return errNarrowSettled
	}
	return nil
}

// Observers are best-effort hints only. Assembly must make them nonblocking;
// a panic cannot undo a committed privacy change or turn it into HTTP failure.
// It also forgets the show's kept on_stream answer: every stage or consent
// change passes here.
func (f *Facade) notifyVideoInvalidated(ctx context.Context, show dal4qnastage.ShowRef) {
	f.onStream.forget(show)
	if f.videoInvalidated == nil {
		return
	}
	defer func() { _ = recover() }()
	f.videoInvalidated(ctx, show)
}

func (f *Facade) cleanupWithdrawnTurn(ctx context.Context, show dal4qnastage.ShowRef, caller Caller, code string, saved BroadcastConsentSnapshot) string {
	if f.callInTurns == nil {
		return "pending"
	}
	state := "pending"
	var target *CallInTurnStage
	var targetQuestion string
	var deselected bool
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		state, deselected = "pending", false
		current, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, caller.UserID)
		if err != nil {
			return err
		}
		if !current.valid() {
			return ErrInvalidState
		}
		if !current.equal(saved) {
			state = "superseded"
			return nil
		}
		stage, err := f.callInTurns.Read(ctx, tx, show)
		if err != nil {
			return err
		}
		if target != nil && !reflect.DeepEqual(*target, stage) {
			state = "superseded"
			return nil
		}
		if target == nil {
			captured := cloneCallInTurnStage(stage)
			target = &captured
		}
		if stage.Turn == nil || stage.Turn.UserID != caller.UserID {
			state = "not_needed"
			if stage.Prompt != nil && stage.Prompt.UserID == caller.UserID {
				plan, err := f.prepareWithdrawnPrompt(ctx, tx, show, caller, code, saved, *target)
				if err != nil {
					return err
				}
				if err = plan.Apply(ctx); err != nil {
					return err
				}
				state = "complete"
				if plan.CleanupPending {
					state = "pending"
				}
			} else if slices.Contains(stage.OnAir, caller.UserID) {
				if err := f.removeWithdrawnSelection(ctx, tx, show, stage, caller.UserID); err != nil {
					return err
				}
				deselected = true
			}
			return nil
		}
		if f.callInEntitlements == nil {
			return ErrCallInUnavailable
		}
		req := CallInPromptRequest{Code: code, PromptID: stage.Turn.PromptID, Rev: stage.Rev}
		p, _, _, err := getPerson(ctx, tx, show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		if p.CallIn == nil {
			return ErrInvalidState
		}
		req.QuestionID = p.CallIn.QuestionID
		if targetQuestion != "" && targetQuestion != req.QuestionID {
			state = "superseded"
			return nil
		}
		targetQuestion = req.QuestionID
		proof := func(ctx context.Context, actual dal.ReadwriteTransaction, ref dal4qnastage.ShowRef, uid string) error {
			if actual != tx || ref != show || uid != caller.UserID {
				return ErrForbidden
			}
			consent, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, actual, show, uid)
			if err != nil {
				return err
			}
			if !consent.valid() || !consent.equal(saved) {
				return ErrStale
			}
			st, _, err := f.endSnapshot(ctx, actual, show, caller, req, false, nil)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(st, *target) {
				return ErrStale
			}
			return nil
		}
		// Explicitly prove before preparation; the Calendar port repeats this proof
		// in its supplied transaction before exposing removal identity outcomes.
		if err = proof(ctx, tx, show, caller.UserID); err != nil {
			return err
		}
		plan, err := f.prepareCallInEndWrites(ctx, tx, show, stage, caller.UserID, caller.UserID, proof)
		if err != nil {
			return err
		}
		if err = plan.Apply(ctx); err != nil {
			return err
		}
		state = "complete"
		if plan.CleanupPending {
			state = "pending"
		}
		return nil
	})
	if err != nil {
		return "pending"
	}
	if deselected || state == "complete" || state == "pending" {
		f.notifyVideoInvalidated(ctx, show)
	}
	return state
}

// A selected host or guest may have no temporary call-in role to clean up.
// Remove only that person's selection, against the consent and stage revision
// already read in this transaction.
func (f *Facade) removeWithdrawnSelection(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, stage CallInTurnStage, uid string) error {
	next := cloneCallInTurnStage(stage)
	next.OnAir = slices.DeleteFunc(next.OnAir, func(id string) bool { return id == uid })
	w, err := f.callInTurns.Prepare(ctx, tx, show, stage.Rev, uid, next)
	if err != nil {
		return err
	}
	if w.Apply == nil || w.Stage.Rev != stage.Rev+1 || !slices.Equal(w.Stage.OnAir, next.OnAir) ||
		!reflect.DeepEqual(w.Stage.Turn, stage.Turn) || !reflect.DeepEqual(w.Stage.Prompt, stage.Prompt) {
		return ErrInvalidState
	}
	return w.Apply(ctx)
}

func resolveBroadcastShow(ctx context.Context, tx dal.ReadSession, code string, s *dbo4qnastage.ShowDbo) (dal4qnastage.ShowRef, error) {
	show, err := resolvePrivateShow(ctx, tx, code, s)
	if err == ErrShowNotFound {
		return show, staffGrantRefusal{err}
	}
	if err != nil {
		return show, broadcastWithdrawalUnavailable{err}
	}
	return show, nil
}

func resolvePrivateShow(ctx context.Context, tx dal.ReadSession, code string, s *dbo4qnastage.ShowDbo) (dal4qnastage.ShowRef, error) {
	info, err := slugs.Resolve(ctx, staffSlugGetter{tx}, showSlugNamespace(), code)
	if slugs.IsSlugNotFound(err) {
		return dal4qnastage.ShowRef{}, ErrShowNotFound
	}
	if err != nil {
		return dal4qnastage.ShowRef{}, err
	}
	if info.Tombstoned {
		return dal4qnastage.ShowRef{}, ErrShowNotFound
	}
	space, id, ok := cutTarget(info.TargetID)
	if !ok || info.TargetKind != const4qnastage.ShowSlugKind {
		return dal4qnastage.ShowRef{}, errMalformedTarget
	}
	show := dal4qnastage.ShowRef{SpaceID: space, ShowID: id}
	rec := record.NewRecordWithData(dal4qnastage.NewShowKey(show), s)
	if err = tx.GetMulti(ctx, []record.Record{rec}); err != nil {
		return dal4qnastage.ShowRef{}, err
	}
	if !rec.Exists() || s.Code != code {
		return dal4qnastage.ShowRef{}, ErrShowNotFound
	}
	return show, nil
}

type MyBroadcastConsentAnswer struct {
	Consent string `json:"consent"`
}

// MyBroadcastConsentByCode is a private owning read with no affirmative-wording,
// membership or live-show gate and no consent/history mutations.
func (f *Facade) MyBroadcastConsentByCode(ctx context.Context, caller Caller, code string) (*MyBroadcastConsentAnswer, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if !validCode(code) || !callInID.MatchString(caller.UserID) {
		return nil, ErrBadRequest
	}
	if f.broadcastWithdrawal == nil {
		return nil, broadcastWithdrawalUnavailable{ErrCallInUnavailable}
	}
	var answer *MyBroadcastConsentAnswer
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		answer = nil
		s := new(dbo4qnastage.ShowDbo)
		show, err := resolveBroadcastShow(ctx, tx, code, s)
		if err != nil {
			return err
		}
		v, err := f.broadcastWithdrawal.ReadOwnConsent(ctx, tx, show, caller.UserID)
		if s.State == dbo4qnastage.ShowStatePlanning && (err != nil || !v.valid() || !v.Present) {
			return staffGrantRefusal{ErrShowNotFound}
		}
		if err != nil {
			return broadcastWithdrawalUnavailable{err}
		}
		if !v.valid() {
			return broadcastWithdrawalUnavailable{ErrInvalidState}
		}
		answer = &MyBroadcastConsentAnswer{Consent: "absent"}
		if v.Present {
			answer.Consent = v.Answer
		}
		return nil
	})
	if err != nil {
		var refusal staffGrantRefusal
		if errors.As(err, &refusal) {
			return nil, refusal.cause
		}
		return nil, broadcastWithdrawalUnavailable{err}
	}
	return answer, nil
}
