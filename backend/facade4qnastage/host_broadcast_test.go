// Copyright (c) 2026 Sneat.co.
package facade4qnastage

import (
	"context"
	"errors"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

type hostBroadcastFake struct {
	gate                          HostBroadcastGate
	gateErr, prepareErr, applyErr error
	nilApply                      bool
	prepared                      int
	turns                         *turnFake
	consent                       *withdrawalPortFake
	tx                            dal.ReadSession
}

func (p *hostBroadcastFake) Gate(_ context.Context, tx dal.ReadTransaction, _ dal4qnastage.ShowRef, _ string) (HostBroadcastGate, error) {
	p.tx = tx
	return p.gate, p.gateErr
}
func (p *hostBroadcastFake) Prepare(_ context.Context, tx dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, uid, wording string, rev int, next CallInTurnStage) (CallInStageWrite, error) {
	if p.tx != tx {
		panic("different transaction")
	}
	p.prepared++
	if p.prepareErr != nil {
		return CallInStageWrite{}, p.prepareErr
	}
	next.Rev = rev + 1
	w := CallInStageWrite{Stage: next}
	if !p.nilApply {
		w.Apply = func(context.Context) error {
			if p.applyErr != nil {
				return p.applyErr
			}
			p.turns.p.st = next.CallInStage
			p.turns.onAir = next.OnAir
			p.turns.turn = next.Turn
			p.consent.snapshot = BroadcastConsentSnapshot{Present: true, Answer: "yes", At: time.Date(2026, 11, 17, 1, 0, 0, 0, time.UTC), Wording: wording}
			return nil
		}
	}
	return w, nil
}
func hostBroadcastEnv(t *testing.T) (dal.DB, *Facade, *hostBroadcastFake, string) {
	db, f, _, r := staffSeed(t)
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4qnastage.NewShowKey(testShow), []update.Update{update.ByFieldName("level", &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo})})
	}))
	p := &hostBroadcastFake{gate: HostBroadcastGate{Epoch: 1, ContactID: "contact1"}, turns: &turnFake{p: &promptFake{}}, consent: &withdrawalPortFake{}}
	f.hostBroadcastRoom = p
	f.callInTurns = p.turns
	f.broadcastWithdrawal = p.consent
	f.callInConsents = &callInConsentFake{}
	f.hostBroadcastWording = "synthetic-v1"
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, ContactID: "contact1", Roles: []string{"host"}}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		panic("member fallback")
	})
	prohibitLegacyMember(f)
	return db, f, p, r.Code
}
func hostRequest(t *testing.T, f *Facade, code string) HostBroadcastEnterRequest {
	t.Helper()
	s, err := f.HostBroadcastStatusByCode(t.Context(), organiser, code)
	require.NoError(t, err)
	return HostBroadcastEnterRequest{Code: code, Wording: s.Wording, Token: s.Token, Affirmative: true}
}
func TestHostBroadcastEntryPreservesOtherStageAndRejectsReplay(t *testing.T) {
	_, f, p, code := hostBroadcastEnv(t)
	end := time.Now().UTC().Add(time.Minute)
	p.turns.onAir = []string{"cohost", "caller"}
	p.turns.turn = &CallInRoomTurn{UserID: "caller", PromptID: "turn", EndsAt: end}
	p.turns.p.st.Prompt = &CallInRoomPrompt{UserID: "next", PromptID: "prompt", QuestionID: "question", ExpiresAt: end, ExtendedAt: &end}
	r := hostRequest(t, f, code)
	hint := 0
	f.videoInvalidated = func(context.Context, dal4qnastage.ShowRef) { hint++ }
	a, err := f.HostBroadcastEnterByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, &HostBroadcastEnterAnswer{Consent: "yes", Selected: true}, a)
	require.Equal(t, []string{"cohost", "caller", organiser.UserID}, p.turns.onAir)
	require.Equal(t, &CallInRoomTurn{UserID: "caller", PromptID: "turn", EndsAt: end}, p.turns.turn)
	require.Equal(t, &CallInRoomPrompt{UserID: "next", PromptID: "prompt", QuestionID: "question", ExpiresAt: end, ExtendedAt: &end}, p.turns.p.st.Prompt)
	require.Equal(t, 1, hint)
	_, err = f.HostBroadcastEnterByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrHostBroadcastStale)
	require.Equal(t, 1, p.prepared)
	// A fresh explicit action is allowed and does not duplicate self.
	_, err = f.HostBroadcastEnterByCode(t.Context(), organiser, hostRequest(t, f, code))
	require.NoError(t, err)
	require.Len(t, p.turns.onAir, 3)
}
func TestHostBroadcastConsentFenceWithoutStageChange(t *testing.T) {
	_, f, p, code := hostBroadcastEnv(t)
	p.consent.snapshot = withdrawnFixture().snapshot
	p.consent.snapshot.Answer = "yes"
	r := hostRequest(t, f, code)
	p.consent.snapshot.Answer = "withdrawn" // native host withdrawal need not change stage rev
	_, err := f.HostBroadcastEnterByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrHostBroadcastStale)
	require.Zero(t, p.prepared)
	_, err = f.HostBroadcastEnterByCode(t.Context(), organiser, hostRequest(t, f, code))
	require.NoError(t, err)
}
func TestHostBroadcastAbsentWithdrawalCannotFenceIntent(t *testing.T) {
	_, f, p, code := hostBroadcastEnv(t)
	r := hostRequest(t, f, code)
	// Approved absence withdrawal is a no-op: no marker or new last-intent claim.
	after := hostRequest(t, f, code)
	require.Equal(t, r.Token, after.Token)
	_, err := f.HostBroadcastEnterByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, "yes", p.consent.snapshot.Answer)
}
func TestHostBroadcastTokenAllEvidence(t *testing.T) {
	v := hostBroadcastSnapshot{show: testShow, gate: HostBroadcastGate{Epoch: 1, ContactID: "c"}, consent: withdrawnFixture().snapshot}
	v.consent.Log = []BroadcastConsentLogEntry{{Purpose: "broadcast", Answer: "yes", At: v.consent.At.Add(-time.Second), Wording: "one"}, {Purpose: "broadcast", Answer: "withdrawn", At: v.consent.At, Wording: "two"}}
	original := hostBroadcastToken("u", "bbbbbb", "v1", v)
	for _, mode := range []string{"uid", "code", "wording", "epoch", "contact", "rev", "show", "space", "present", "answer", "at", "savedwording", "logpurpose", "loganswer", "logat", "logwording", "logorder", "loglen"} {
		t.Run(mode, func(t *testing.T) {
			x := v
			x.consent.Log = append([]BroadcastConsentLogEntry{}, v.consent.Log...)
			uid, code, word := "u", "bbbbbb", "v1"
			switch mode {
			case "uid":
				uid = "other"
			case "code":
				code = "cccccc"
			case "wording":
				word = "v2"
			case "epoch":
				x.gate.Epoch++
			case "contact":
				x.gate.ContactID = "other"
			case "rev":
				x.stage.Rev++
			case "show":
				x.show.ShowID = "other"
			case "space":
				x.show.SpaceID = "other"
			case "present":
				x.consent.Present = false
			case "answer":
				x.consent.Answer = "yes"
			case "at":
				x.consent.At = x.consent.At.Add(time.Nanosecond)
			case "savedwording":
				x.consent.Wording = "other"
			case "logpurpose":
				x.consent.Log[0].Purpose = "other"
			case "loganswer":
				x.consent.Log[0].Answer = "withdrawn"
			case "logat":
				x.consent.Log[0].At = x.consent.Log[0].At.Add(time.Nanosecond)
			case "logwording":
				x.consent.Log[0].Wording = "other"
			case "logorder":
				x.consent.Log[0], x.consent.Log[1] = x.consent.Log[1], x.consent.Log[0]
			case "loglen":
				x.consent.Log = x.consent.Log[:1]
			}
			require.NotEqual(t, original, hostBroadcastToken(uid, code, word, x))
		})
	}
	v.consent.At = v.consent.At.In(time.FixedZone("offset", 3600))
	for i := range v.consent.Log {
		v.consent.Log[i].At = v.consent.Log[i].At.In(time.FixedZone("offset", 3600))
	}
	require.Equal(t, original, hostBroadcastToken("u", "bbbbbb", "v1", v))
}
func TestHostBroadcastDenialsBeforePrepare(t *testing.T) {
	for _, mode := range []string{"unauth", "baduid", "badcode", "roomport", "memberport", "staffport", "turnport", "consentport", "readconsentport", "wordingconfig", "caller-notice", "notaffirmative", "badtoken", "badhex", "wrongwording", "owneronly", "moderator", "identityerror", "gateerror", "epoch", "contactmissing", "contactchanged", "removed", "revoked", "consentread", "evidence", "stageread", "rev", "overfull", "duplicate", "badid", "capacity", "ownturn", "ownprompt", "prepare", "apply", "nilapply", "terminal", "text", "missingcode"} {
		t.Run(mode, func(t *testing.T) {
			db, f, p, code := hostBroadcastEnv(t)
			r := hostRequest(t, f, code)
			actor := organiser
			switch mode {
			case "unauth":
				actor.UserID = ""
			case "baduid":
				actor.UserID = "/bad"
			case "badcode":
				r.Code = "!"
			case "roomport":
				f.hostBroadcastRoom = nil
			case "memberport":
				f.roomMemberAccess = nil
			case "staffport":
				f.roomStaffAccess = nil
			case "turnport":
				f.callInTurns = nil
			case "consentport":
				f.callInConsents = nil
			case "readconsentport":
				f.broadcastWithdrawal = nil
			case "caller-notice":
				f.hostBroadcastWording = CallerBroadcastNoticeID
			case "wordingconfig":
				f.hostBroadcastWording = ""
			case "notaffirmative":
				r.Affirmative = false
			case "badtoken":
				r.Token = "x"
			case "badhex":
				r.Token = "hb1-" + strings.Repeat("z", 64)
			case "wrongwording":
				r.Wording = "other"
			case "owneronly", "moderator":
				f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
					a := RoomMemberAccess{Member: true, ContactID: "contact1", Owner: true}
					if mode == "moderator" {
						a.Contributor = true
						a.Roles = []string{"moderator"}
					}
					return a, nil
				})
			case "identityerror":
				f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
					return RoomMemberAccess{}, errors.New("read")
				})
			case "gateerror":
				p.gateErr = ErrHostBroadcastNotReady
			case "epoch":
				p.gate.Epoch = 0
			case "contactmissing":
				p.gate.ContactID = ""
			case "contactchanged":
				p.gate.ContactID = "other"
			case "removed":
				f.callInConsents.(*callInConsentFake).state.Removed = true
			case "revoked":
				f.callInConsents.(*callInConsentFake).state.Revoked = true
			case "consentread":
				f.callInConsents.(*callInConsentFake).readErr = errors.New("read")
			case "evidence":
				p.consent.snapshot.Answer = "malformed"
			case "stageread":
				p.turns.p.readErr = errors.New("read")
			case "rev":
				p.turns.p.st.Rev = -1
			case "overfull":
				p.turns.onAir = []string{"a", "b", "c", "d", "e", "f", "g"}
			case "capacity":
				p.turns.onAir = []string{"a", "b", "c", "d", "e", "f"}
			case "duplicate":
				p.turns.onAir = []string{"a", "a"}
			case "badid":
				p.turns.onAir = []string{"/bad"}
			case "ownturn":
				p.turns.turn = &CallInRoomTurn{UserID: actor.UserID}
			case "ownprompt":
				p.turns.p.st.Prompt = &CallInRoomPrompt{UserID: actor.UserID}
			case "prepare":
				p.prepareErr = errors.New("prepare")
			case "apply":
				p.applyErr = errors.New("apply")
			case "nilapply":
				p.nilApply = true
			case "terminal", "text":
				field, value := "state", any("ended")
				if mode == "text" {
					field, value = "level", &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelText}
				}
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Update(ctx, dal4qnastage.NewShowKey(testShow), []update.Update{update.ByFieldName(field, value)})
				}))
			case "missingcode":
				r.Code = "cccccc"
			}
			a, err := f.HostBroadcastEnterByCode(t.Context(), actor, r)
			require.Error(t, err)
			require.Nil(t, a)
			require.False(t, p.consent.snapshot.Present)
		})
	}
}

// Failed outer commits never produce a success hint, even when the callback ran.
type hostCommitErrorDB struct {
	dal.TransactionCoordinator
	commit bool
}

func (d hostCommitErrorDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	err := d.TransactionCoordinator.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := fn(ctx, tx); err != nil {
			return err
		}
		if !d.commit {
			return errDiscardAttempt
		}
		return nil
	}, opts...)
	if err != nil {
		return err
	}
	return errDiscardAttempt
}
func TestHostBroadcastTransactionRetryOriginalEvidenceAndCommitHints(t *testing.T) {
	for _, mode := range []string{"retry unchanged", "retry withdrawal", "rollback", "unknown commit"} {
		t.Run(mode, func(t *testing.T) {
			db, f, p, code := hostBroadcastEnv(t)
			p.consent.snapshot = withdrawnFixture().snapshot
			p.consent.snapshot.Answer = "yes"
			r := hostRequest(t, f, code)
			before := p.consent.snapshot
			hints := 0
			f.videoInvalidated = func(context.Context, dal4qnastage.ShowRef) { hints++ }
			if strings.HasPrefix(mode, "retry") {
				f.db = &retryOnceDB{inner: db, armed: true, between: func() {
					// Restore isolated fake state for discarded callback; native composition tests prove database rollback.
					p.turns.p.st = CallInStage{}
					p.turns.onAir = nil
					p.consent.snapshot = before
					if mode == "retry withdrawal" {
						p.consent.snapshot.Answer = "withdrawn"
					}
				}}
			} else {
				f.db = hostCommitErrorDB{TransactionCoordinator: db, commit: mode == "unknown commit"}
			}
			a, err := f.HostBroadcastEnterByCode(t.Context(), organiser, r)
			if mode == "retry unchanged" {
				require.NoError(t, err)
				require.NotNil(t, a)
				require.Equal(t, 2, p.prepared)
				require.Equal(t, 1, hints)
			} else {
				require.Error(t, err)
				require.Nil(t, a)
				require.Zero(t, hints)
			}
			if mode == "retry withdrawal" {
				require.ErrorIs(t, err, ErrHostBroadcastStale)
				require.Equal(t, 1, p.prepared)
				require.Equal(t, "withdrawn", p.consent.snapshot.Answer)
			}
		})
	}
}

type hostBroadcastReadFaultDB struct {
	dal.DB
	at int
}

func (d hostBroadcastReadFaultDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, &hostBroadcastReadFaultTx{ReadTransaction: tx, at: d.at})
	}, opts...)
}

type hostBroadcastReadFaultTx struct {
	dal.ReadTransaction
	at, count int
}

func (tx *hostBroadcastReadFaultTx) GetMulti(ctx context.Context, rs []record.Record) error {
	tx.count++
	if tx.count == tx.at {
		return errors.New("read failed")
	}
	return tx.ReadTransaction.GetMulti(ctx, rs)
}
func TestHostBroadcastStatusReadFailures(t *testing.T) {
	for _, mode := range []string{"unconfigured", "slug", "show", "snapshot", "gate"} {
		t.Run(mode, func(t *testing.T) {
			db, f, p, code := hostBroadcastEnv(t)
			switch mode {
			case "unconfigured":
				f.hostBroadcastRoom = nil
			case "slug":
				f.db = hostBroadcastReadFaultDB{db, 1}
			case "show":
				f.db = hostBroadcastReadFaultDB{db, 3}
			case "snapshot":
				p.consent.readErr = errors.New("read failed")
			case "gate":
				p.gateErr = ErrForbidden
			}
			a, err := f.HostBroadcastStatusByCode(t.Context(), organiser, code)
			require.Error(t, err)
			require.Nil(t, a)
			require.Zero(t, p.prepared)
		})
	}
}

func (tx *hostBroadcastReadFaultTx) Get(ctx context.Context, r record.Record) error {
	if tx.at == 3 && r.Key().String() == dal4qnastage.NewShowKey(testShow).String() {
		return errors.New("show read failed")
	}
	return tx.ReadTransaction.Get(ctx, r)
}

func TestSelectedHostWithdrawsWithoutCalendar(t *testing.T) {
	_, f, room, code := hostBroadcastEnv(t)
	turn := &CallInRoomTurn{UserID: "caller", PromptID: "p1", EndsAt: time.Now().UTC().Add(time.Minute)}
	prompt := &CallInRoomPrompt{UserID: "next", PromptID: "p2", QuestionID: "q2"}
	room.turns.turn, room.turns.p.st.Prompt = turn, prompt
	room.turns.onAir = []string{"caller"}
	_, err := f.HostBroadcastEnterByCode(t.Context(), organiser, hostRequest(t, f, code))
	require.NoError(t, err)
	room.consent.snapshot = withdrawnFixture().snapshot
	f.callInEntitlements = nil
	answer, err := f.WithdrawBroadcastConsentByCode(t.Context(), organiser, code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", answer.Consent)
	require.Equal(t, []string{"caller"}, room.turns.onAir)
	require.Equal(t, turn, room.turns.turn)
	require.Equal(t, prompt, room.turns.p.st.Prompt)
	rev := room.turns.p.st.Rev
	_, err = f.WithdrawBroadcastConsentByCode(t.Context(), organiser, code)
	require.NoError(t, err)
	require.Equal(t, rev, room.turns.p.st.Rev)
}

func TestWithdrawnHostRetriesStageFailure(t *testing.T) {
	for _, failure := range []string{"prepare", "invalid plan", "apply"} {
		t.Run(failure, func(t *testing.T) {
			_, f, room, code := hostBroadcastEnv(t)
			room.turns.onAir = []string{organiser.UserID}
			room.consent.snapshot = withdrawnFixture().snapshot
			switch failure {
			case "prepare":
				room.turns.prepareErr = errFault
			case "invalid plan":
				room.turns.bad = true
			case "apply":
				room.turns.applyErr = errFault
			}
			answer, err := f.WithdrawBroadcastConsentByCode(t.Context(), organiser, code)
			require.NoError(t, err)
			require.Equal(t, "withdrawn", answer.Consent)
			require.Equal(t, "pending", answer.Cleanup.State)
			require.Contains(t, room.turns.onAir, organiser.UserID)
			room.turns.prepareErr, room.turns.applyErr, room.turns.bad = nil, nil, false
			answer, err = f.WithdrawBroadcastConsentByCode(t.Context(), organiser, code)
			require.NoError(t, err)
			require.Equal(t, "not_needed", answer.Cleanup.State)
			require.Empty(t, room.turns.onAir)
		})
	}
}

func TestWithdrawalSavesConsentWhileCalendarCleanupIsPending(t *testing.T) {
	e, turn, roles, req := acceptedEnv(t)
	e.f.broadcastWithdrawal = withdrawnFixture()
	roles.prepareErr = errFault
	answer, err := e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", answer.Consent)
	require.Equal(t, "pending", answer.Cleanup.State)
	require.Contains(t, turn.onAir, viewer1.UserID)
	stored, err := e.f.MyBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", stored.Consent)
	roles.prepareErr = nil
	answer, err = e.f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "complete", answer.Cleanup.State)
	require.NotContains(t, turn.onAir, viewer1.UserID)
}
