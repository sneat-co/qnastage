// Copyright 2026 Sneat.co
package facade4qnastage

// Narrow before the write (founder ruling L68, 2026-11-20, "Approve, accept
// the gap"). A guest withdrawing broadcast consent, the host taking a guest
// off stage (or removing them), or a call-in turn ending (the host's stop or
// the caller's leave) is a storage write, and that write can
// fail while reads keep working. Every reader would then go on serving the
// old state, and the guest's connection is a full sender. So, BEFORE the
// write, the step asks RoomNarrowing to narrow the room now, from the
// request's intent: the guest's live sessions stop sending and view-only
// viewers stop receiving them. The step then writes whatever the narrowing
// answered (no narrowing error is a reason to skip the write). When the
// write fails, the step answers the same error as before and enqueues a
// bounded delayed retry (NarrowRetry) carrying the intent; the retry narrows
// again and re-runs the same step until it lands, is already applied, or is
// superseded. Nothing new is stored.
//
// Accepted gap (i): until the write lands, storage says the old thing. A
// rejoining guest may be issued a sending entry from that stale state, and
// another instance's viewer sync may re-widen viewers to them. Both end when
// the write lands; each retry attempt narrows again first, which revokes a
// re-entered session too.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/delaying"
	"github.com/strongo/logus"
)

// RoomNarrowing narrows a show's video room now, without writing storage:
// the excluded users' live sessions stop sending and view-only viewers stop
// receiving them. The host binds it to Meetingus room4meetingus
// Service.NarrowNow for the show's subject. It never widens, is idempotent
// and fails closed. Its error is only logged: the write goes ahead.
type RoomNarrowing interface {
	NarrowNow(ctx context.Context, show dal4qnastage.ShowRef, exclude []string) error
}

// NarrowChange is the change a narrow retry carries.
type NarrowChange string

const (
	// NarrowConsentWithdraw is a guest's own broadcast consent withdrawal.
	NarrowConsentWithdraw NarrowChange = "consent_withdraw"
	// NarrowStageOff is the host taking a guest off stage.
	NarrowStageOff NarrowChange = "stage_off"
	// NarrowCallInEnd is a call-in turn ending: the host stopping it, or the
	// caller leaving it.
	NarrowCallInEnd NarrowChange = "call_in_end"
)

// MaxNarrowRetryAttempts bounds one retry chain.
const MaxNarrowRetryAttempts = 10

// maxNarrowRetryDelay caps the chain's growing delay.
const maxNarrowRetryDelay = time.Minute

// narrowRetryDelay is attempt n's delay: 1 s, 2 s, 4 s ... capped at a minute
// (a chain of 10 spans about 5 minutes).
func narrowRetryDelay(attempt int) time.Duration {
	if attempt < 1 || attempt > 7 {
		return maxNarrowRetryDelay
	}
	return min(time.Second<<(attempt-1), maxNarrowRetryDelay)
}

// NarrowRetryTask is the whole payload of one delayed narrow-and-write retry.
// It is not signed: the host's task endpoint must accept only its own delayed
// tasks (never a client request).
type NarrowRetryTask struct {
	SpaceID coretypes.SpaceID `json:"space"`
	ShowID  string            `json:"show"`
	// Code is the show code the step resolves (it must still name the show).
	Code string `json:"code"`
	// UserID is the user the change takes off the picture.
	UserID string       `json:"user"`
	Change NarrowChange `json:"change"`
	// Rev (stage_off, call_in_end) is the stage revision the request was
	// based on: a newer stage revision supersedes the intent.
	Rev int `json:"rev,omitempty"`
	// ContactID (stage_off) is the guest's contact.
	ContactID string `json:"contact,omitempty"`
	// By (stage_off, call_in_end) is who asked; the retry re-runs the step as
	// them. Host (call_in_end) tells a host's stop from the caller's leave.
	By   string `json:"by,omitempty"`
	Host bool   `json:"host,omitempty"`
	// QuestionID and PromptID (call_in_end) identify the turn: another turn
	// supersedes the intent.
	QuestionID string `json:"question,omitempty"`
	PromptID   string `json:"prompt,omitempty"`
	// At (consent_withdraw) is when the withdrawal was asked: a "yes" given
	// after it supersedes the intent.
	At time.Time `json:"at,omitzero"`
	// Attempt numbers the task in its chain, from 1 to MaxNarrowRetryAttempts.
	Attempt int `json:"attempt"`
}

func (t NarrowRetryTask) show() dal4qnastage.ShowRef {
	return dal4qnastage.ShowRef{SpaceID: t.SpaceID, ShowID: t.ShowID}
}

func (t NarrowRetryTask) valid() bool {
	if t.SpaceID == "" || t.ShowID == "" || !validCode(t.Code) || !callInID.MatchString(t.UserID) || t.Attempt < 1 || t.Attempt > MaxNarrowRetryAttempts {
		return false
	}
	switch t.Change {
	case NarrowConsentWithdraw:
		return !t.At.IsZero()
	case NarrowStageOff:
		return t.Rev >= 0 && t.ContactID != "" && callInID.MatchString(t.By)
	case NarrowCallInEnd:
		return callInID.MatchString(t.By) && validPromptRequest(t.callInRequest())
	}
	return false
}

func (t NarrowRetryTask) callInRequest() CallInPromptRequest {
	return CallInPromptRequest{Code: t.Code, QuestionID: t.QuestionID, PromptID: t.PromptID, Rev: t.Rev}
}

// NarrowRetry is the port through which a step asks the host to run
// Facade.RunNarrowRetry(task) after delay. Delivery is at least once; the
// run is idempotent. An error means nothing was enqueued (it is logged).
type NarrowRetry interface {
	RetryNarrowWrite(ctx context.Context, task NarrowRetryTask, delay time.Duration) error
}

// errNarrowSettled: a retry found its intent already applied or superseded.
var errNarrowSettled = errors.New("qnastage: the narrowed change is already applied or superseded")

// narrow asks the room to narrow uids now; its error is logged, never
// returned (the caller writes whatever it answered).
func (f *Facade) narrow(ctx context.Context, show dal4qnastage.ShowRef, uids ...string) {
	if f.narrowing == nil || len(uids) == 0 {
		return
	}
	if err := f.narrowing.NarrowNow(ctx, show, uids); err != nil {
		logus.Errorf(ctx, "qnastage narrow-first: NarrowNow failed (the write goes ahead): show=%s users=%v: %v", show.ShowID, uids, err)
	}
}

// enqueueNarrowRetry asks for the next attempt of task, if any is left. Its
// error is only a failed enqueue (logged): no port and a chain past its
// bound are not errors.
func (f *Facade) enqueueNarrowRetry(ctx context.Context, task NarrowRetryTask) error {
	if f.narrowRetry == nil {
		return nil
	}
	if task.Attempt > MaxNarrowRetryAttempts {
		logus.Errorf(ctx, "qnastage narrow-first: giving up after %d attempts: the %s of user=%s on show=%s is NOT saved", MaxNarrowRetryAttempts, task.Change, task.UserID, task.ShowID)
		return nil
	}
	err := f.narrowRetry.RetryNarrowWrite(ctx, task, narrowRetryDelay(task.Attempt))
	if err != nil {
		logus.Errorf(ctx, "qnastage narrow-first: retry not enqueued: %s of user=%s on show=%s attempt=%d: %v", task.Change, task.UserID, task.ShowID, task.Attempt, err)
	}
	return err
}

// RunNarrowRetry runs one delayed retry: narrow again and re-run the same
// step. It stops when the write lands, when the intent is already applied or
// superseded, or on a refusal; otherwise it enqueues the next attempt (an
// ERROR is logged when the last one fails). It answers nil for every outcome
// but one: when the next attempt could not be enqueued, it answers that
// error, so the task queue redelivers this same attempt (the run is
// idempotent, and redelivery does not grow Attempt, so the bound holds).
func (f *Facade) RunNarrowRetry(ctx context.Context, task NarrowRetryTask) error {
	if !task.valid() {
		logus.Errorf(ctx, "qnastage narrow-first: malformed retry task dropped: %+v", task)
		return nil
	}
	var retry bool
	var err error
	switch task.Change {
	case NarrowConsentWithdraw:
		_, retry, err = f.withdrawBroadcastConsent(ctx, Caller{UserID: task.UserID}, task.Code, &task)
	case NarrowStageOff:
		_, retry, err = f.setGuestStage(ctx, Caller{UserID: task.By}, GuestStageRequest{Code: task.Code, ContactID: task.ContactID, Rev: task.Rev}, &task)
	default: // NarrowCallInEnd (valid)
		_, retry, err = f.endCallInStep(ctx, Caller{UserID: task.By}, task.callInRequest(), task.Host, &task)
	}
	switch {
	case err == nil:
		logus.Infof(ctx, "qnastage narrow-first: %s of user=%s on show=%s saved on attempt %d", task.Change, task.UserID, task.ShowID, task.Attempt)
	case !retry:
		logus.Infof(ctx, "qnastage narrow-first: %s of user=%s on show=%s stopped on attempt %d: %v", task.Change, task.UserID, task.ShowID, task.Attempt, err)
	default:
		logus.Warningf(ctx, "qnastage narrow-first: %s of user=%s on show=%s failed on attempt %d: %v", task.Change, task.UserID, task.ShowID, task.Attempt, err)
		next := task
		next.Attempt++
		return f.enqueueNarrowRetry(ctx, next)
	}
	return nil
}

// narrowRefusal reports a definite answer a retry must not repeat (as opposed to
// a fault that may pass).
func narrowRefusal(err error) bool {
	for _, r := range []error{errNarrowSettled, ErrBadRequest, ErrUnauthenticated, ErrForbidden, ErrShowNotFound, ErrShowEnded, ErrInvalidState, ErrStale, ErrGuestNotFound, ErrStageFull, ErrCallInUnavailable, ErrGuestInvitesUnavailable, ErrRoomUnavailable} {
		if errors.Is(err, r) {
			return true
		}
	}
	return false
}

// withdrawalSettled: the consent shows the withdrawal asked at at is already
// applied (withdrawn) or superseded (a "yes" given after it).
func withdrawalSettled(c BroadcastConsentSnapshot, at time.Time) bool {
	return c.valid() && c.Present && (c.Answer == "withdrawn" || c.At.After(at))
}

// NarrowRetryTaskKey is the stable delayed-function key of the narrow retry
// (DelayedNarrowRetry.Register).
const NarrowRetryTaskKey = "qnastage-narrow-retry"

var (
	errNarrowRetryNotRegistered = errors.New("qnastage: the narrow retry task is not registered with the host")
	errNarrowRetryNoFacade      = errors.New("qnastage: no facade runs narrow retry tasks")
	errNarrowRetryNoQueue       = errors.New("qnastage: the narrow retry needs a queue")
)

// DelayedNarrowRetry is the NarrowRetry port backed by the host's delayed
// tasks (github.com/strongo/delaying), in the style of Meetingus
// room4meetingus.DelayedReceiveRetry. Pass it as Options.NarrowRetry,
// register it once with the host's delayed-function registry, and bind the
// facade getter that runs its tasks (qnastageext.NewRuntime binds its own
// lazy Runtime.Facade, so a task runs on a cold instance before any HTTP
// request).
type DelayedNarrowRetry struct {
	queue   string
	mu      sync.Mutex
	delayer delaying.Delayer
	facade  func(context.Context) (*Facade, error)
	context func(context.Context) context.Context
}

var _ NarrowRetry = (*DelayedNarrowRetry)(nil)

// NewDelayedNarrowRetry enqueues on the host's delayed-task queue (required).
func NewDelayedNarrowRetry(queue string) (*DelayedNarrowRetry, error) {
	if strings.TrimSpace(queue) == "" {
		return nil, errNarrowRetryNoQueue
	}
	return &DelayedNarrowRetry{queue: queue}, nil
}

// Register registers the task handler with the host's delayed-function
// registry (extension.RegistrationArgs.MustRegisterDelayFunc) under
// NarrowRetryTaskKey. Call it once.
func (d *DelayedNarrowRetry) Register(mustRegister func(key string, fn any) delaying.Delayer) {
	dl := mustRegister(NarrowRetryTaskKey, d.run)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.delayer = dl
}

// BindFacade sets how a task finds the facade that runs it: a getter that
// builds it on first use (for example qnastageext Runtime.Facade). Its
// error fails the task, so the queue redelivers it.
func (d *DelayedNarrowRetry) BindFacade(get func(context.Context) (*Facade, error)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.facade = get
}

// SetContext sets how a task's context is prepared before it runs (for
// example the host's database selection); nil runs it as delivered.
func (d *DelayedNarrowRetry) SetContext(fn func(context.Context) context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.context = fn
}

// RetryNarrowWrite implements NarrowRetry: one task, the payload as JSON.
func (d *DelayedNarrowRetry) RetryNarrowWrite(ctx context.Context, task NarrowRetryTask, delay time.Duration) error {
	d.mu.Lock()
	dl := d.delayer
	d.mu.Unlock()
	if dl == nil {
		return errNarrowRetryNotRegistered
	}
	b, _ := json.Marshal(task) // plain fields only: cannot fail
	return dl.EnqueueWork(ctx, delaying.With(d.queue, NarrowRetryTaskKey, max(delay, 0)), string(b))
}

// run is the registered delayed function.
func (d *DelayedNarrowRetry) run(ctx context.Context, payload string) error {
	var task NarrowRetryTask
	if err := json.Unmarshal([]byte(payload), &task); err != nil {
		logus.Errorf(ctx, "qnastage narrow-first: malformed retry task dropped: %v", err)
		return nil
	}
	d.mu.Lock()
	get, prepare := d.facade, d.context
	d.mu.Unlock()
	if get == nil {
		return errNarrowRetryNoFacade
	}
	if prepare != nil {
		ctx = prepare(ctx)
	}
	f, err := get(ctx)
	if err != nil {
		return err
	}
	return f.RunNarrowRetry(ctx, task)
}
