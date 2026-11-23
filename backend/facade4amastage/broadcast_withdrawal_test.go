// Copyright (c) 2026 Sneat Co.
package facade4amastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/const4amastage"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

type withdrawalPortFake struct {
	snapshot                      BroadcastConsentSnapshot
	prepareErr, readErr, applyErr error
	nilApply                      bool
	reads                         int
	readHook                      func(int, *withdrawalPortFake)
}

func (p *withdrawalPortFake) PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4amastage.ShowRef, string) (BroadcastWithdrawalWrite, error) {
	v := BroadcastWithdrawalWrite{Saved: p.snapshot}
	if !p.nilApply {
		v.Apply = func(context.Context) error { return p.applyErr }
	}
	return v, p.prepareErr
}
func (p *withdrawalPortFake) ReadOwnConsent(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (BroadcastConsentSnapshot, error) {
	p.reads++
	if p.readHook != nil {
		p.readHook(p.reads, p)
	}
	return p.snapshot, p.readErr
}
func withdrawnFixture() *withdrawalPortFake {
	return &withdrawalPortFake{snapshot: BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), Wording: "previous-wording"}}
}
func TestBroadcastWithdrawalPhaseOneRefusals(t *testing.T) {
	for _, mode := range []string{"unauth", "code", "uid", "unconfigured", "missingcode", "missing", "wrongcode", "tombstone", "target", "kind", "readslug", "readshow", "prepare", "apply", "nilapply", "malformed", "evidence", "yes"} {
		t.Run(mode, func(t *testing.T) {
			db, fac, _, r := staffSeed(t)
			p := withdrawnFixture()
			fac.broadcastWithdrawal = p
			actor := organiser
			switch mode {
			case "unauth":
				actor.UserID = ""
			case "code":
				r.Code = "!"
			case "uid":
				actor.UserID = "/bad"
			case "unconfigured":
				fac.broadcastWithdrawal = nil
			case "missingcode":
				r.Code = "cccccc"
			case "missing":
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Delete(ctx, dal4amastage.NewShowKey(testShow))
				}))
			case "wrongcode":
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Update(ctx, dal4amastage.NewShowKey(testShow), []update.Update{update.ByFieldName("code", "cccccc")})
				}))
			case "tombstone":
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return slugs.Release(ctx, tx, showSlugNamespace(), r.Code)
				}))
			case "target", "kind":
				r.Code = "dddddd"
				target, kind := string(testShow.SpaceID)+"/"+testShow.ShowID, const4amastage.ShowSlugKind
				if mode == "target" {
					target = "malformed"
				} else {
					kind = "other"
				}
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					_, err := slugs.Claim(ctx, tx, showSlugNamespace(), r.Code, target, slugs.TargetKind(kind))
					return err
				}))
			case "readslug", "readshow":
				key := "all"
				if mode == "readshow" {
					key = dal4amastage.NewShowKey(testShow).String()
				}
				fac.db = staffFaultDB{db, key, record.ErrRecordNotFound}
			case "prepare":
				p.prepareErr = ErrForbidden
			case "apply":
				p.applyErr = ErrShowNotFound
			case "nilapply":
				p.nilApply = true
			case "malformed":
				p.snapshot.Present = false
			case "evidence":
				p.snapshot.Log = []BroadcastConsentLogEntry{{Purpose: "invalid"}}
			case "yes":
				p.snapshot.Answer = "yes"
			}
			out, err := fac.WithdrawBroadcastConsentByCode(t.Context(), actor, r.Code)
			require.Nil(t, out)
			require.Error(t, err)
			if mode == "prepare" || mode == "apply" || strings.HasPrefix(mode, "read") {
				require.False(t, errors.Is(err, ErrForbidden))
				require.False(t, errors.Is(err, ErrShowNotFound))
				require.Equal(t, "broadcast withdrawal unavailable", err.Error())
			}
		})
	}
}
func TestBroadcastWithdrawalCleanupFailuresAndProofs(t *testing.T) {
	for _, mode := range []string{"readerror", "malformedread", "stageerror", "missingperson", "personerror", "badproof", "proofreaderror", "proofchangedconsent", "proofchangedstage", "proofchangedlayout", "prepare", "apply", "unavailable", "noentitlement"} {
		t.Run(mode, func(t *testing.T) {
			e, turn, roles, r := acceptedEnv(t)
			p := withdrawnFixture()
			e.f.broadcastWithdrawal = p
			switch mode {
			case "readerror":
				p.readErr = errFault
			case "malformedread":
				p.readHook = func(_ int, p *withdrawalPortFake) { p.snapshot.Log = []BroadcastConsentLogEntry{{Purpose: "invalid"}} }
			case "stageerror":
				turn.p.readErr = errFault
			case "missingperson":
				person := e.person(viewer1.UserID)
				person.CallIn = nil
				e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), person)
			case "personerror":
				e.f.db = withdrawalReadFaultDB{e.db, dal4amastage.NewPersonKey(testShow, viewer1.UserID).String()}
			case "badproof":
				roles.forgedProof = true
			case "proofreaderror":
				p.readHook = func(n int, p *withdrawalPortFake) {
					if n == 2 {
						p.readErr = errFault
					}
				}
			case "proofchangedconsent":
				p.readHook = func(n int, p *withdrawalPortFake) {
					if n == 2 {
						p.snapshot.Answer = "yes"
					}
				}
			case "proofchangedstage":
				p.readHook = func(n int, _ *withdrawalPortFake) {
					if n == 2 {
						turn.p.st.Rev++
					}
				}
			case "proofchangedlayout":
				p.readHook = func(n int, _ *withdrawalPortFake) {
					if n == 2 {
						turn.onAir = append(turn.onAir, "other")
					}
				}
			case "prepare":
				roles.prepareErr = errFault
			case "apply":
				turn.applyErr = errFault
			case "unavailable":
				roles.unavailable = true
			case "noentitlement":
				e.f.callInEntitlements = nil
			}
			out, err := e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, r.Code)
			require.NoError(t, err)
			require.Equal(t, "withdrawn", out.Consent)
			require.Equal(t, "pending", out.Cleanup.State)
		})
	}
}

type withdrawalReadFaultDB struct {
	dal.DB
	key string
}

func (d withdrawalReadFaultDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return fn(ctx, withdrawalReadFaultTx{tx, d.key})
	}, opts...)
}

type withdrawalReadFaultTx struct {
	dal.ReadwriteTransaction
	key string
}

func (tx withdrawalReadFaultTx) Get(ctx context.Context, r record.Record) error {
	if r.Key().String() == tx.key {
		return errFault
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func TestBroadcastWithdrawalReadFailures(t *testing.T) {
	for _, mode := range []string{"unauth", "invalid", "nilport", "missing", "readerror", "malformed", "readonly-error"} {
		t.Run(mode, func(t *testing.T) {
			db, fac, _, r := staffSeed(t)
			p := withdrawnFixture()
			fac.broadcastWithdrawal = p
			caller := organiser
			switch mode {
			case "unauth":
				caller.UserID = ""
			case "invalid":
				r.Code = "?"
			case "nilport":
				fac.broadcastWithdrawal = nil
			case "missing":
				r.Code = "cccccc"
			case "readerror":
				p.readErr = ErrShowNotFound
			case "malformed":
				p.snapshot.At = time.Time{}
			case "readonly-error":
				fac.db = withdrawalROError{DB: db}
			}
			out, err := fac.MyBroadcastConsentByCode(t.Context(), caller, r.Code)
			require.Nil(t, out)
			require.Error(t, err)
			if mode == "readerror" || mode == "readonly-error" {
				require.False(t, errors.Is(err, ErrShowNotFound))
			}
		})
	}
}

type withdrawalROError struct{ dal.DB }

func (withdrawalROError) RunReadonlyTransaction(context.Context, dal.ROTxWorker, ...dal.TransactionOption) error {
	return ErrShowNotFound
}

type queuedRemovalFake struct{ roles *entitlementFake }

func (p queuedRemovalFake) PrepareInvitationRemoval(ctx context.Context, tx dal.ReadwriteTransaction, s dal4amastage.ShowRef, uid string, proof CallInProof) (CallInEndRoles, error) {
	return p.roles.PrepareEnd(ctx, tx, s, uid, proof)
}
func TestBroadcastWithdrawalQueuedProofFailures(t *testing.T) {
	for _, mode := range []string{"badcontext", "consenterror", "reconsent", "showerror", "wrongcode", "stageerror", "changedstage", "ownturn", "personerror", "badperson", "questionerror", "wrongauthor", "roleserror", "nilroleplan", "stageprepare", "badstage", "stageapply", "roleapply"} {
		t.Run(mode, func(t *testing.T) {
			e, _, _, r := callerPromptEnv(t)
			_, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
			require.NoError(t, err)
			turns := e.f.callInTurns.(*turnFake)
			roles := e.f.callInEntitlements.(*entitlementFake)
			e.f.broadcastInvitationRemoval = queuedRemovalFake{roles}
			p := withdrawnFixture()
			e.f.broadcastWithdrawal = p
			saved := p.snapshot
			stage, err := turns.Read(t.Context(), nil, testShow)
			require.NoError(t, err)
			expected := cloneCallInTurnStage(stage)
			failKey := ""
			switch mode {
			case "badcontext":
				roles.forgedProof = true
			case "consenterror":
				p.readErr = errFault
			case "reconsent":
				p.snapshot.Answer = "yes"
			case "showerror":
				failKey = dal4amastage.NewShowKey(testShow).String()
			case "wrongcode":
				r.Code = "cccccc"
			case "stageerror":
				turns.p.readErr = errFault
			case "changedstage":
				turns.p.st.Rev++
			case "ownturn":
				turns.turn = &CallInRoomTurn{UserID: viewer1.UserID, PromptID: r.PromptID}
				expected.Turn = turns.turn
			case "personerror":
				failKey = dal4amastage.NewPersonKey(testShow, viewer1.UserID).String()
			case "badperson":
				v := e.person(viewer1.UserID)
				v.CallIn = nil
				e.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), v)
			case "questionerror":
				failKey = dal4amastage.NewQuestionKey(testShow, r.QuestionID).String()
			case "wrongauthor":
				v := e.question(r.QuestionID)
				v.Author.UserID = "other"
				e.setRecord(dal4amastage.NewQuestionKey(testShow, r.QuestionID), v)
			case "roleserror":
				roles.prepareErr = errFault
			case "nilroleplan":
				roles.nilWrite = true
			case "stageprepare":
				turns.prepareErr = errFault
			case "badstage":
				turns.bad = true
			case "stageapply":
				turns.applyErr = errFault
			case "roleapply":
				roles.applyErr = errFault
			}
			err = e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if failKey != "" {
					tx = withdrawalReadFaultTx{tx, failKey}
				}
				plan, err := e.f.prepareWithdrawnPrompt(ctx, tx, testShow, viewer1, r.Code, saved, expected)
				if err != nil {
					return err
				}
				return plan.Apply(ctx)
			})
			require.Error(t, err)
		})
	}
}

func TestBroadcastWithdrawalQueuedFailedApplyRemainsSaved(t *testing.T) {
	e, _, _, r := callerPromptEnv(t)
	_, err := e.f.PromptCallInByCode(t.Context(), hostUser, r)
	require.NoError(t, err)
	turns := e.f.callInTurns.(*turnFake)
	turns.applyErr = errFault
	e.f.broadcastWithdrawal = withdrawnFixture()
	e.f.broadcastInvitationRemoval = queuedRemovalFake{e.f.callInEntitlements.(*entitlementFake)}
	out, err := e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, r.Code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", out.Consent)
	require.Equal(t, "pending", out.Cleanup.State)
}

func TestBroadcastWithdrawalConsentEvidence(t *testing.T) {
	at := time.Now()
	base := BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: at, Wording: "v1", Log: []BroadcastConsentLogEntry{{Purpose: "broadcast", Answer: "yes", At: at.Add(-time.Second), Wording: "v1"}, {Purpose: "broadcast", Answer: "withdrawn", At: at, Wording: "v1"}}}
	require.True(t, base.valid())
	clone := func() BroadcastConsentSnapshot {
		v := base
		v.Log = append([]BroadcastConsentLogEntry(nil), base.Log...)
		return v
	}
	normalized := clone()
	normalized.At = at.Round(0).In(time.FixedZone("different", 3600))
	for i := range normalized.Log {
		normalized.Log[i].At = normalized.Log[i].At.Round(0).UTC()
	}
	require.True(t, base.equal(normalized), "storage loses monotonic clock and location metadata")
	for _, mode := range []string{"answer", "stamp", "wording", "loganswer", "logstamp", "logwording", "logpurpose", "logorder", "loglength"} {
		t.Run(mode, func(t *testing.T) {
			changed := clone()
			switch mode {
			case "answer":
				changed.Answer = "yes"
			case "stamp":
				changed.At = at.Add(time.Nanosecond)
			case "wording":
				changed.Wording = "v2"
			case "loganswer":
				changed.Log[0].Answer = "withdrawn"
			case "logstamp":
				changed.Log[0].At = at.Add(time.Nanosecond)
			case "logwording":
				changed.Log[0].Wording = "v2"
			case "logpurpose":
				changed.Log[0].Purpose = "other"
			case "logorder":
				changed.Log[0], changed.Log[1] = changed.Log[1], changed.Log[0]
			case "loglength":
				changed.Log = changed.Log[:1]
			}
			require.False(t, base.equal(changed))
		})
	}
	for _, mode := range []string{"answer", "zero", "date", "wording", "logpurpose", "loganswer", "logzero", "logdate", "logwording", "logbound", "absentfields"} {
		t.Run("invalid_"+mode, func(t *testing.T) {
			changed := clone()
			switch mode {
			case "answer":
				changed.Answer = "declined"
			case "zero":
				changed.At = time.Time{}
			case "date":
				changed.At = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			case "wording":
				changed.Wording = "/bad"
			case "logpurpose":
				changed.Log[0].Purpose = "other"
			case "loganswer":
				changed.Log[0].Answer = "declined"
			case "logzero":
				changed.Log[0].At = time.Time{}
			case "logdate":
				changed.Log[0].At = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			case "logwording":
				changed.Log[0].Wording = "/bad"
			case "logbound":
				changed.Log = make([]BroadcastConsentLogEntry, 11)
			case "absentfields":
				changed.Present = false
			}
			require.False(t, changed.valid())
		})
	}
	absent := BroadcastConsentSnapshot{Log: clone().Log}
	require.True(t, absent.valid())
	require.False(t, absent.equal(BroadcastConsentSnapshot{}), "absence does not discard existing history evidence")
}

func TestBroadcastWithdrawalChangedLogFencesCleanup(t *testing.T) {
	e, turn, _, req := acceptedEnv(t)
	p := withdrawnFixture()
	p.snapshot.Log = []BroadcastConsentLogEntry{{Purpose: "broadcast", Answer: "withdrawn", At: p.snapshot.At, Wording: p.snapshot.Wording}}
	// Mutate the producer-owned slice after phase one. Saved evidence must be
	// detached, or this mutation would also silently change the comparison base.
	p.readHook = func(_ int, p *withdrawalPortFake) { p.snapshot.Log[0].Wording = "different-wording" }
	e.f.broadcastWithdrawal = p
	before := cloneCallInTurnStage(CallInTurnStage{CallInStage: CallInStage{Rev: turn.p.st.Rev}, Turn: turn.turn, OnAir: turn.onAir})
	out, err := e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "superseded", out.Cleanup.State)
	require.Equal(t, before.Turn, turn.turn)
	require.Equal(t, before.OnAir, turn.onAir)
}
