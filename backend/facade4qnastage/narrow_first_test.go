// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/stretchr/testify/require"
	"github.com/strongo/delaying"
)

// events is the order narrowing and writes happened in.
type events struct{ log []string }

func (e *events) add(s string) { e.log = append(e.log, s) }

// narrowFake is RoomNarrowing: it records each call.
type narrowFake struct {
	ev    *events
	calls [][]string
	shows []dal4qnastage.ShowRef
	err   error
}

func (n *narrowFake) NarrowNow(_ context.Context, show dal4qnastage.ShowRef, exclude []string) error {
	n.calls = append(n.calls, append([]string(nil), exclude...))
	n.shows = append(n.shows, show)
	if n.ev != nil {
		n.ev.add("narrow " + exclude[0])
	}
	return n.err
}

// retryFake is NarrowRetry: it records each task and delay.
type retryFake struct {
	tasks  []NarrowRetryTask
	delays []time.Duration
	err    error
}

func (r *retryFake) RetryNarrowWrite(_ context.Context, task NarrowRetryTask, delay time.Duration) error {
	r.tasks = append(r.tasks, task)
	r.delays = append(r.delays, delay)
	return r.err
}

// narrowStageEnv is a stage env with the guest on stage at rev 3, writes
// logged, and both L68 ports.
func narrowStageEnv(t *testing.T) (*stageEnv, *events, *narrowFake, *retryFake) {
	e := newStageEnv(t)
	e.stage.st.OnAir = []string{"u_host", guestUser.UserID}
	ev := &events{}
	n, r := &narrowFake{ev: ev}, &retryFake{}
	e.f.narrowing, e.f.narrowRetry = n, r
	e.stage.forge = func(w *CallInStageWrite) {
		apply := w.Apply
		w.Apply = func(ctx context.Context) error { ev.add("write"); return apply(ctx) }
	}
	return e, ev, n, r
}

// Off stage: the guest is narrowed out BEFORE the write, every time.
func TestOffStageNarrowsBeforeTheWrite(t *testing.T) {
	e, ev, n, r := narrowStageEnv(t)
	a, err := e.set(false, 3)
	require.NoError(t, err)
	require.False(t, a.OnStage)
	require.Equal(t, []string{"narrow " + guestUser.UserID, "write"}, ev.log)
	require.Equal(t, []dal4qnastage.ShowRef{testShow}, n.shows)
	require.Empty(t, r.tasks)
	// an idempotent repeat neither narrows nor writes
	_, err = e.set(false, 4)
	require.NoError(t, err)
	require.Len(t, n.calls, 1)
	// putting on stage never narrows
	_, err = e.set(true, 4)
	require.NoError(t, err)
	require.Len(t, n.calls, 1)
}

// A narrowing error is logged; the write still goes ahead.
func TestOffStageNarrowErrorStillWrites(t *testing.T) {
	e, ev, n, _ := narrowStageEnv(t)
	n.err = errFault
	_, err := e.set(false, 3)
	require.NoError(t, err)
	require.Equal(t, []string{"narrow " + guestUser.UserID, "write"}, ev.log)
}

// No narrowing when the write would not happen: a stale revision, a
// refusal, or a read fault in the pre-read.
func TestOffStageNoNarrowWithoutAWrite(t *testing.T) {
	e, _, n, r := narrowStageEnv(t)
	_, err := e.set(false, 2)
	require.ErrorIs(t, err, ErrStale)
	_, err = e.f.SetGuestStageByCode(t.Context(), guestUser, GuestStageRequest{Code: e.code, ContactID: guestContact, Rev: 3})
	require.ErrorIs(t, err, ErrForbidden)
	e.access.errs[hostUser.UserID] = errFault
	_, err = e.set(false, 3)
	require.ErrorIs(t, err, errFault)
	require.Empty(t, n.calls)
	require.Empty(t, r.tasks) // nothing was attempted
}

// Reads OK, writes fail: the error is today's, the retry carries the intent,
// and it applies the write once storage recovers, idempotently.
func TestOffStageWriteFailureRetries(t *testing.T) {
	e, ev, n, r := narrowStageEnv(t)
	e.stage.applyErr = errFault
	_, err := e.set(false, 3)
	require.ErrorIs(t, err, errFault)
	require.Equal(t, []string{"narrow " + guestUser.UserID, "write"}, ev.log)
	require.Empty(t, e.notified)
	want := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: e.code, UserID: guestUser.UserID, Change: NarrowStageOff, Rev: 3, ContactID: guestContact, By: hostUser.UserID, Attempt: 1}
	require.Equal(t, []NarrowRetryTask{want}, r.tasks)
	require.Equal(t, []time.Duration{time.Second}, r.delays)

	// still failing: the next attempt, later
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), want))
	require.Len(t, n.calls, 2) // narrowed again: a rejoined session too
	require.Len(t, r.tasks, 2)
	require.Equal(t, 2, r.tasks[1].Attempt)
	require.Equal(t, 2*time.Second, r.delays[1])

	// storage recovers: the write lands once
	e.stage.applyErr = nil
	ev.log = nil
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), r.tasks[1]))
	require.Equal(t, []string{"narrow " + guestUser.UserID, "write"}, ev.log)
	require.Equal(t, []string{"u_host"}, e.stage.st.OnAir)
	require.Equal(t, 1, e.stage.writes)
	require.Equal(t, []dal4qnastage.ShowRef{testShow}, e.notified)
	require.Len(t, r.tasks, 2)
	// a duplicate delivery: already applied, no write, no narrowing, no retry
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), r.tasks[1]))
	require.Equal(t, 1, e.stage.writes)
	require.Len(t, n.calls, 3)
	require.Len(t, r.tasks, 2)
}

// A newer stage revision (the host put the guest back) supersedes the
// intent: no narrowing, no write, the chain stops.
func TestOffStageRetrySuperseded(t *testing.T) {
	e, _, n, r := narrowStageEnv(t)
	task := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: e.code, UserID: guestUser.UserID, Change: NarrowStageOff, Rev: 2, ContactID: guestContact, By: hostUser.UserID, Attempt: 3}
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, n.calls)
	require.Zero(t, e.stage.writes)
	require.Empty(t, r.tasks)
	// the code names another show now: stop
	task.Rev, task.ShowID = 3, "other"
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, n.calls)
	require.Empty(t, r.tasks)
}

// The last attempt gives up (ERROR logged); an enqueue failure is logged.
func TestOffStageRetryBounded(t *testing.T) {
	e, _, _, r := narrowStageEnv(t)
	e.stage.applyErr = errFault
	task := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: e.code, UserID: guestUser.UserID, Change: NarrowStageOff, Rev: 3, ContactID: guestContact, By: hostUser.UserID, Attempt: MaxNarrowRetryAttempts}
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, r.tasks)
	// the next attempt could not be enqueued: the error goes back to the
	// queue, which redelivers this same attempt
	r.err = errFault
	task.Attempt = 1
	require.ErrorIs(t, e.f.RunNarrowRetry(t.Context(), task), errFault)
	require.Len(t, r.tasks, 1)
	require.Equal(t, 2, r.tasks[0].Attempt)
}

// Nil ports: exactly today's behaviour (the error, no narrowing, no retry).
func TestOffStageNilPortsAsBefore(t *testing.T) {
	e := newStageEnv(t)
	e.stage.st.OnAir = []string{"u_host", guestUser.UserID}
	e.stage.applyErr = errFault
	_, err := e.set(false, 3)
	require.ErrorIs(t, err, errFault)
	// a retry port alone still retries the write
	r := &retryFake{}
	e.f.narrowRetry = r
	_, err = e.set(false, 3)
	require.ErrorIs(t, err, errFault)
	require.Len(t, r.tasks, 1)
}

// Guest removal narrows the guest's users out before any of its writes.
func TestGuestRemovalNarrowsFirst(t *testing.T) {
	e, ev, n, _ := narrowStageEnv(t)
	e.f.guestInvites = revokeLog{GuestInvites: e.f.guestInvites, ev: ev}
	rv := &revokingFixture{staffFixture: &staffFixture{exists: true}}
	e.f.staffGrants = rv
	r := StaffGrantRequest{Code: e.code, ContactID: guestContact, Role: ParticipantRoleGuest}
	// not a manager of the show: refused before anything, nothing narrowed
	_, err := e.f.RevokeStaffRoleByCode(t.Context(), guestUser, r)
	require.Error(t, err)
	require.Empty(t, ev.log)
	a, err := e.f.RevokeStaffRoleByCode(t.Context(), hostUser, r)
	require.NoError(t, err)
	require.Equal(t, ParticipantRoleGuest, a.Role)
	// narrowed first, then the invite revocation, then the removal's stage write
	require.Equal(t, []string{"narrow " + guestUser.UserID, "revoke " + e.ref.InviteID, "write"}, ev.log)
	require.Equal(t, [][]string{{guestUser.UserID}}, n.calls)
	require.Equal(t, []string{guestUser.UserID}, e.stage.removed)
}

// revokeLog records invite revocations in the event order.
type revokeLog struct {
	GuestInvites
	ev *events
}

func (r revokeLog) Revoke(ctx context.Context, show dal4qnastage.ShowRef, inviteID string) error {
	r.ev.add("revoke " + inviteID)
	return r.GuestInvites.Revoke(ctx, show, inviteID)
}

// consentStore is a BroadcastConsentWithdrawal whose withdrawal really
// changes the stored consent, so a retry can see it applied.
type consentStore struct {
	cur        BroadcastConsentSnapshot
	ev         *events
	prepareErr error
	applyErr   error
	readErr    error
	applied    int
}

func (c *consentStore) PrepareSelfWithdrawal(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, string) (BroadcastWithdrawalWrite, error) {
	if c.prepareErr != nil {
		return BroadcastWithdrawalWrite{}, c.prepareErr
	}
	saved := BroadcastConsentSnapshot{}
	if c.cur.Present {
		saved = BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: c.cur.At.Add(time.Minute), Wording: c.cur.Wording}
	}
	return BroadcastWithdrawalWrite{Saved: saved, Apply: func(context.Context) error {
		c.ev.add("write")
		if c.applyErr != nil {
			return c.applyErr
		}
		c.cur = saved
		c.applied++
		return nil
	}}, nil
}

func (c *consentStore) ReadOwnConsent(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (BroadcastConsentSnapshot, error) {
	return c.cur, c.readErr
}

var withdrawAsked = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func narrowWithdrawEnv(t *testing.T) (*Facade, string, *consentStore, *events, *narrowFake, *retryFake) {
	_, f, _, r := staffSeed(t)
	ev := &events{}
	c := &consentStore{ev: ev, cur: BroadcastConsentSnapshot{Present: true, Answer: "yes", At: withdrawAsked.Add(-time.Hour), Wording: "previous-wording"}}
	n, rt := &narrowFake{ev: ev}, &retryFake{}
	f.broadcastWithdrawal, f.narrowing, f.narrowRetry = c, n, rt
	f.now = func() time.Time { return withdrawAsked }
	return f, r.Code, c, ev, n, rt
}

// Withdrawal: the caller is narrowed out BEFORE the write.
func TestWithdrawalNarrowsBeforeTheWrite(t *testing.T) {
	f, code, c, ev, n, rt := narrowWithdrawEnv(t)
	a, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", a.Consent)
	require.Equal(t, []string{"narrow " + viewer1.UserID, "write"}, ev.log)
	require.Equal(t, []dal4qnastage.ShowRef{testShow}, n.shows)
	require.Equal(t, 1, c.applied)
	require.Empty(t, rt.tasks)
	// an unknown code narrows nothing
	_, err = f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, "cccccc")
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Len(t, n.calls, 1)
}

// Reads OK, writes fail: today's error, a retry with the intent, applied
// once storage recovers, then idempotent.
func TestWithdrawalWriteFailureRetries(t *testing.T) {
	f, code, c, ev, n, rt := narrowWithdrawEnv(t)
	c.applyErr = errFault
	_, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, code)
	require.Error(t, err)
	require.Equal(t, "broadcast withdrawal unavailable", err.Error())
	require.Equal(t, []string{"narrow " + viewer1.UserID, "write"}, ev.log)
	want := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: code, UserID: viewer1.UserID, Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 1}
	require.Equal(t, []NarrowRetryTask{want}, rt.tasks)

	// the task survives its JSON payload
	b, err := json.Marshal(want)
	require.NoError(t, err)
	var back NarrowRetryTask
	require.NoError(t, json.Unmarshal(b, &back))
	require.Equal(t, want, back)

	require.NoError(t, f.RunNarrowRetry(t.Context(), want))
	require.Len(t, n.calls, 2)
	require.Len(t, rt.tasks, 2)

	c.applyErr = nil
	require.NoError(t, f.RunNarrowRetry(t.Context(), rt.tasks[1]))
	require.Equal(t, 1, c.applied)
	require.Equal(t, "withdrawn", c.cur.Answer)
	require.Len(t, n.calls, 3)
	require.Len(t, rt.tasks, 2)
	// already applied: no narrowing, no write
	require.NoError(t, f.RunNarrowRetry(t.Context(), rt.tasks[1]))
	require.Equal(t, 1, c.applied)
	require.Len(t, n.calls, 3)
	require.Len(t, rt.tasks, 2)
}

// Consent given again after the withdrawal was asked supersedes it.
func TestWithdrawalRetrySuperseded(t *testing.T) {
	f, code, c, _, n, rt := narrowWithdrawEnv(t)
	c.cur.At = withdrawAsked.Add(time.Minute)
	task := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: code, UserID: viewer1.UserID, Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 2}
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, n.calls)
	require.Zero(t, c.applied)
	require.Empty(t, rt.tasks)
	// without narrowing, the transaction's own check stops it too
	f.narrowing = nil
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Zero(t, c.applied)
	require.Empty(t, rt.tasks)
	// another show behind the code: stop
	task.ShowID = "other"
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, rt.tasks)
	// a consent read fault: not narrowed, and the attempt is retried
	f.narrowing = n
	task.ShowID = testShow.ShowID
	c.cur.At, c.readErr = withdrawAsked.Add(-time.Hour), errFault
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, n.calls)
	require.Len(t, rt.tasks, 1)
	require.Equal(t, 3, rt.tasks[0].Attempt)
}

// Refusals stop a withdrawal retry; nil ports behave as before.
func TestWithdrawalRetryRefusedAndNilPorts(t *testing.T) {
	f, code, c, ev, _, rt := narrowWithdrawEnv(t)
	task := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: "cccccc", UserID: viewer1.UserID, Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 1}
	require.NoError(t, f.RunNarrowRetry(t.Context(), task)) // unknown code: refusal
	require.Empty(t, rt.tasks)
	f.narrowing, f.narrowRetry = nil, nil
	c.applyErr = errFault
	_, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, code)
	require.Error(t, err)
	require.Equal(t, []string{"write"}, ev.log)
}

func TestNarrowRetryTaskValidity(t *testing.T) {
	ok := NarrowRetryTask{SpaceID: "s", ShowID: "x", Code: "bbbbbb", UserID: "u_1", Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 1}
	require.True(t, ok.valid())
	stage := NarrowRetryTask{SpaceID: "s", ShowID: "x", Code: "bbbbbb", UserID: "u_1", Change: NarrowStageOff, ContactID: "c", By: "u_2", Attempt: 1}
	require.True(t, stage.valid())
	for name, mutate := range map[string]func(*NarrowRetryTask){
		"space":   func(t *NarrowRetryTask) { t.SpaceID = "" },
		"show":    func(t *NarrowRetryTask) { t.ShowID = "" },
		"code":    func(t *NarrowRetryTask) { t.Code = "!" },
		"user":    func(t *NarrowRetryTask) { t.UserID = "/x" },
		"attempt": func(t *NarrowRetryTask) { t.Attempt = 0 },
		"over":    func(t *NarrowRetryTask) { t.Attempt = MaxNarrowRetryAttempts + 1 },
		"change":  func(t *NarrowRetryTask) { t.Change = "other" },
		"at":      func(t *NarrowRetryTask) { t.At = time.Time{} },
	} {
		v := ok
		mutate(&v)
		require.False(t, v.valid(), name)
	}
	for name, mutate := range map[string]func(*NarrowRetryTask){
		"rev":     func(t *NarrowRetryTask) { t.Rev = -1 },
		"contact": func(t *NarrowRetryTask) { t.ContactID = "" },
		"by":      func(t *NarrowRetryTask) { t.By = "" },
	} {
		v := stage
		mutate(&v)
		require.False(t, v.valid(), name)
	}
	f := NewFacade(nil, Options{})
	require.NoError(t, f.RunNarrowRetry(t.Context(), NarrowRetryTask{})) // dropped
	require.NoError(t, f.enqueueNarrowRetry(t.Context(), ok))            // no port: nothing
	f.narrow(t.Context(), testShow)                                      // no port, no users
}

func TestNarrowRetryDelay(t *testing.T) {
	var got []time.Duration
	for a := 0; a <= 11; a++ {
		got = append(got, narrowRetryDelay(a))
	}
	s := time.Second
	require.Equal(t, []time.Duration{time.Minute, s, 2 * s, 4 * s, 8 * s, 16 * s, 32 * s, time.Minute, time.Minute, time.Minute, time.Minute, time.Minute}, got)
}

func TestNarrowRefusal(t *testing.T) {
	require.True(t, narrowRefusal(ErrStale))
	require.True(t, narrowRefusal(errNarrowSettled))
	require.False(t, narrowRefusal(errFault))
	require.True(t, withdrawalSettled(BroadcastConsentSnapshot{Present: true, Answer: "withdrawn", At: withdrawAsked, Wording: "w1"}, withdrawAsked))
	require.False(t, withdrawalSettled(BroadcastConsentSnapshot{}, withdrawAsked))
}

// delayerFake is a delaying.Delayer recording each enqueue.
type delayerFake struct {
	delaying.Delayer
	params []delaying.Params
	args   [][]any
	err    error
}

func (d *delayerFake) EnqueueWork(_ context.Context, p delaying.Params, args ...any) error {
	d.params, d.args = append(d.params, p), append(d.args, args)
	return d.err
}

func TestDelayedNarrowRetry(t *testing.T) {
	_, err := NewDelayedNarrowRetry(" ")
	require.ErrorIs(t, err, errNarrowRetryNoQueue)
	d, err := NewDelayedNarrowRetry("q")
	require.NoError(t, err)
	task := NarrowRetryTask{SpaceID: "s", ShowID: "x", Code: "bbbbbb", UserID: "u_1", Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 1}
	require.ErrorIs(t, d.RetryNarrowWrite(t.Context(), task, time.Second), errNarrowRetryNotRegistered)
	require.ErrorIs(t, d.run(t.Context(), "{}"), errNarrowRetryNoFacade)

	dl := &delayerFake{}
	var key string
	var fn func(context.Context, string) error
	d.Register(func(k string, f any) delaying.Delayer {
		key, fn = k, f.(func(context.Context, string) error)
		return dl
	})
	require.Equal(t, NarrowRetryTaskKey, key)
	require.NoError(t, d.RetryNarrowWrite(t.Context(), task, -time.Second))
	require.Equal(t, "q", dl.params[0].Queue())
	require.Equal(t, NarrowRetryTaskKey, dl.params[0].Path())
	require.Zero(t, dl.params[0].Delay())
	payload := dl.args[0][0].(string)

	// the bound getter builds the facade on demand; its error fails the task
	d.BindFacade(func(context.Context) (*Facade, error) { return nil, errFault })
	require.ErrorIs(t, d.run(t.Context(), payload), errFault)
	db, _, _, _ := staffSeed(t)
	f := NewFacade(db, Options{NarrowRetry: d, BroadcastConsentWithdrawal: &consentStore{ev: &events{}}})
	d.BindFacade(func(context.Context) (*Facade, error) { return f, nil })
	prepared := 0
	d.SetContext(func(ctx context.Context) context.Context { prepared++; return ctx })
	require.NoError(t, fn(t.Context(), payload)) // another show behind the code: stops
	require.Equal(t, 1, prepared)
	require.NoError(t, fn(t.Context(), "not json")) // malformed: dropped
	d.SetContext(nil)
	require.NoError(t, d.run(t.Context(), payload))
	require.Equal(t, 1, prepared)
	dl.err = errFault
	require.ErrorIs(t, d.RetryNarrowWrite(t.Context(), task, 0), errFault)
}

// narrowSeen is RoomNarrowing calling back when asked.
type narrowSeen func(exclude []string) error

func (n narrowSeen) NarrowNow(_ context.Context, _ dal4qnastage.ShowRef, exclude []string) error {
	return n(exclude)
}

// A host stopping a call-in turn (and a caller leaving it) narrows the caller
// out BEFORE the write.
func TestCallInEndNarrowsBeforeTheWrite(t *testing.T) {
	for _, host := range []bool{true, false} {
		e, turns, _, r := acceptedEnv(t)
		var calls [][]string
		e.f.narrowing = narrowSeen(func(exclude []string) error {
			require.NotNil(t, turns.turn, "narrowed after the write")
			calls = append(calls, exclude)
			return errFault // logged; the write goes ahead
		})
		r.Rev = turns.p.st.Rev
		var a *CallInTurnAnswer
		var err error
		if host {
			a, err = e.f.HostStopCallInByCode(t.Context(), hostUser, r)
		} else {
			a, err = e.f.LeaveCallInByCode(t.Context(), viewer1, r)
		}
		require.NoError(t, err)
		require.Nil(t, a.Turn)
		require.Nil(t, turns.turn)
		require.Equal(t, [][]string{{viewer1.UserID}}, calls)
		// cleanup only (no turn now): nobody to narrow
		r.Rev = a.StageRev
		e.clock.tick()
		_, _ = e.f.LeaveCallInByCode(t.Context(), viewer1, r)
		require.Len(t, calls, 1)
		// stale: nothing narrowed
		r.Rev = 0
		_, err = e.f.HostStopCallInByCode(t.Context(), hostUser, r)
		require.ErrorIs(t, err, ErrStale)
		require.Len(t, calls, 1)
	}
}

// Reads OK, writes fail: today's error, a retry with the intent, applied once
// storage recovers, then superseded (a newer revision).
func TestCallInEndWriteFailureRetries(t *testing.T) {
	e, turns, _, r := acceptedEnv(t)
	n, rt := &narrowFake{}, &retryFake{}
	e.f.narrowing, e.f.narrowRetry = n, rt
	r.Rev = turns.p.st.Rev
	turns.applyErr = errFault
	_, err := e.f.HostStopCallInByCode(t.Context(), hostUser, r)
	require.ErrorIs(t, err, errFault)
	want := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: r.Code, UserID: viewer1.UserID, Change: NarrowCallInEnd, Rev: r.Rev, QuestionID: r.QuestionID, PromptID: r.PromptID, By: hostUser.UserID, Host: true, Attempt: 1}
	require.Equal(t, []NarrowRetryTask{want}, rt.tasks)
	require.True(t, want.valid())
	bad := want
	bad.PromptID = ""
	require.False(t, bad.valid())

	e.clock.tick()
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), want))
	require.Len(t, rt.tasks, 2) // still failing: the next attempt
	require.Len(t, n.calls, 2)

	turns.applyErr = nil
	e.clock.tick()
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), rt.tasks[1]))
	require.Nil(t, turns.turn)
	require.Len(t, n.calls, 3)
	require.Len(t, rt.tasks, 2)
	// a duplicate: the revision moved on, so it stops without narrowing
	e.clock.tick()
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), rt.tasks[1]))
	require.Len(t, n.calls, 3)
	require.Len(t, rt.tasks, 2)
	// the code names another show now: stop
	other := want
	other.ShowID = "other"
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), other))
	require.Len(t, rt.tasks, 2)
}

// A call-in end retry never takes its person's one-a-second slot (R2-1): the
// host's real action in the same second as the retry is admitted.
func TestCallInEndRetryKeepsAdmissionSlot(t *testing.T) {
	e, turns, _, r := acceptedEnv(t)
	rt := &retryFake{}
	e.f.narrowing, e.f.narrowRetry = &narrowFake{}, rt
	r.Rev = turns.p.st.Rev
	turns.applyErr = errFault
	_, err := e.f.HostStopCallInByCode(t.Context(), hostUser, r)
	require.ErrorIs(t, err, errFault)
	require.Len(t, rt.tasks, 1)

	turns.applyErr = nil
	e.clock.tick() // the original request's second has passed
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), rt.tasks[0]))
	require.Nil(t, turns.turn) // the retry landed
	// the same second as the retry: another action by the host is admitted
	require.NoError(t, e.f.limiter.allow(hostUser.UserID, "another-action", e.clock.now()))
}

// The other order (R2-1): the host takes their one-a-second slot first,
// then the delayed retry fires in the same second and still lands.
func TestCallInEndRetryAfterHostActionSameSecond(t *testing.T) {
	e, turns, _, r := acceptedEnv(t)
	rt := &retryFake{}
	e.f.narrowing, e.f.narrowRetry = &narrowFake{}, rt
	r.Rev = turns.p.st.Rev
	turns.applyErr = errFault
	_, err := e.f.HostStopCallInByCode(t.Context(), hostUser, r)
	require.ErrorIs(t, err, errFault)
	require.Len(t, rt.tasks, 1)

	turns.applyErr = nil
	e.clock.tick()
	// the host's real action takes this second's slot
	require.NoError(t, e.f.limiter.allow(hostUser.UserID, "another-action", e.clock.now()))
	require.NoError(t, e.f.RunNarrowRetry(t.Context(), rt.tasks[0]))
	require.Nil(t, turns.turn)  // the retry landed, not refused as too fast
	require.Len(t, rt.tasks, 1) // and enqueued nothing more
}

// A retry stops on a refusal before the write (the same classification as
// the off-stage and call-in end retries), and keeps going on a fault.
func TestWithdrawalRetryClassification(t *testing.T) {
	f, code, c, ev, _, rt := narrowWithdrawEnv(t)
	task := NarrowRetryTask{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID, Code: code, UserID: viewer1.UserID, Change: NarrowConsentWithdraw, At: withdrawAsked, Attempt: 1}
	c.prepareErr = ErrInvalidState
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Empty(t, rt.tasks) // a refusal: stopped
	c.prepareErr = errFault
	require.NoError(t, f.RunNarrowRetry(t.Context(), task))
	require.Len(t, rt.tasks, 1) // a fault: the next attempt
	// a request never enqueues when the write was not reached
	c.prepareErr = errFault
	_, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, code)
	require.Error(t, err)
	require.Len(t, rt.tasks, 1)
	require.NotContains(t, ev.log, "write")
	require.ErrorIs(t, withdrawalCause(broadcastWithdrawalUnavailable{broadcastWithdrawalUnavailable{ErrStale}}), ErrStale)
}
