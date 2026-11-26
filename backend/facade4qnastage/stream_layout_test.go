package facade4qnastage

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/stretchr/testify/require"
)

type layoutStreamer struct {
	*fakeStreamer
	preset StreamLayoutPreset
	err    error
}

func (*layoutStreamer) StreamLayoutAvailable() bool { return true }

func (s *layoutStreamer) CurrentStreamLayout(dal4qnastage.ShowRef) StreamLayoutPreset {
	return s.preset
}

func (s *layoutStreamer) SetStreamLayout(_ context.Context, _ dal4qnastage.ShowRef, preset StreamLayoutPreset) error {
	s.preset = preset
	return s.err
}

func TestSetStreamLayoutRequiresLiveHost(t *testing.T) {
	v := newVideoEnv(t)
	ctx := t.Context()
	apply := func(caller Caller, preset StreamLayoutPreset) error {
		return v.f.SetStreamLayoutByCode(ctx, caller, v.code, preset)
	}
	require.ErrorIs(t, apply(Caller{}, StreamLayoutSpeaker), ErrUnauthenticated)
	require.ErrorIs(t, v.f.SetStreamLayoutByCode(ctx, organiser, "zzzzzz", StreamLayoutSpeaker), ErrShowNotFound)
	require.ErrorIs(t, apply(modUser, StreamLayoutSpeaker), ErrForbidden)
	require.ErrorIs(t, apply(organiser, "unknown"), ErrBadRequest)
	require.ErrorIs(t, apply(organiser, StreamLayoutSpeaker), ErrInvalidState)
	roles := v.f.roles
	v.f.roles = fakeRoles{err: errFault}
	require.ErrorIs(t, apply(hostUser, StreamLayoutSpeaker), errFault)
	v.f.roles = roles

	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	require.ErrorIs(t, apply(organiser, StreamLayoutSpeaker), ErrRoomUnavailable)
	stream := &layoutStreamer{fakeStreamer: v.stream}
	v.f.streamer = stream
	board, err := v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.True(t, board.StreamLayoutAvailable)
	require.False(t, board.StreamQuestionFocusAvailable)
	require.ErrorIs(t, apply(organiser, StreamLayoutQuestion), ErrRoomUnavailable)
	require.NoError(t, apply(organiser, StreamLayoutSpeaker))
	require.Equal(t, StreamLayoutSpeaker, stream.preset)
	board, err = v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, StreamLayoutSpeaker, board.CurrentStreamLayout)
	board, err = v.f.HostBoardByCode(ctx, modUser, v.code)
	require.NoError(t, err)
	require.Empty(t, board.CurrentStreamLayout)
	stream.err = ErrVerticalStreamFailed
	require.ErrorIs(t, apply(organiser, StreamLayoutSideBySide), ErrVerticalStreamFailed)
	stream.err = errors.New("private provider diagnostic")
	require.Equal(t, ErrStreamFailed, apply(organiser, StreamLayoutAutomatic))

	for n := 1; n <= 6; n++ {
		v.f.db = &faultyDB{inner: v.db, failAt: n}
		err := apply(organiser, StreamLayoutSpeaker)
		require.True(t, errors.Is(err, errFault) || errors.Is(err, ErrStreamFailed), "operation %d: %v", n, err)
	}
}

type focusLayoutStreamer struct{ *layoutStreamer }

func (*focusLayoutStreamer) StreamQuestionFocusAvailable() bool { return true }
func (*focusLayoutStreamer) SetStreamQuestionFocus(context.Context, dal4qnastage.ShowRef, string) error {
	return nil
}

func TestQuestionFocusRefusesCancellationAndReadFaults(t *testing.T) {
	v := newVideoEnv(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	v.f.streamer = &focusLayoutStreamer{&layoutStreamer{fakeStreamer: v.stream}}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, v.f.SetStreamLayoutByCode(cancelled, organiser, v.code, StreamLayoutQuestion), context.Canceled)

	reads := &faultyDB{inner: v.db}
	v.f.db = reads
	require.NoError(t, v.f.SetStreamLayoutByCode(ctx, organiser, v.code, StreamLayoutQuestion))
	v.f.db = &faultyDB{inner: v.db, failAt: reads.ops}
	require.ErrorIs(t, v.f.SetStreamLayoutByCode(ctx, organiser, v.code, StreamLayoutQuestion), errFault)
}

type layoutCoordinatorDriver struct {
	*coordinatorDriver
	preset StreamLayoutPreset
	err    error
}

func (*layoutCoordinatorDriver) StreamLayoutAvailable() bool { return true }

func (d *layoutCoordinatorDriver) SetStreamLayout(_ context.Context, _ dal4qnastage.ShowRef, preset StreamLayoutPreset) error {
	d.preset = preset
	return d.err
}

func TestStreamCoordinatorSerializesLayoutWithStreamChanges(t *testing.T) {
	x, inner := newCoordinator(t)
	ctx := t.Context()
	require.False(t, x.StreamLayoutAvailable())
	require.ErrorIs(t, x.SetStreamLayout(ctx, testShow, StreamLayoutSpeaker), ErrRoomUnavailable)
	driver := &layoutCoordinatorDriver{coordinatorDriver: inner}
	x.driver = driver
	require.True(t, x.StreamLayoutAvailable())
	require.ErrorIs(t, x.SetStreamLayout(ctx, testShow, StreamLayoutSpeaker), ErrStreamNotRunning)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, x.SetStreamLayout(cancelled, testShow, StreamLayoutSpeaker), ErrVideoSyncUnresolved)
	require.False(t, x.StreamQuestionFocusAvailable())
	require.ErrorIs(t, x.SetStreamQuestionFocus(cancelled, testShow, ""), ErrVideoSyncUnresolved)
	require.ErrorIs(t, x.SetStreamQuestionFocus(ctx, testShow, ""), ErrRoomUnavailable)
	require.Empty(t, x.CurrentStreamLayout(testShow))
	require.NoError(t, x.StartStream(ctx, testShow, coordinatorVideo()))
	require.Equal(t, StreamLayoutAutomatic, x.CurrentStreamLayout(testShow))
	require.NoError(t, x.SetStreamLayout(ctx, testShow, StreamLayoutSpeaker))
	require.Equal(t, StreamLayoutSpeaker, driver.preset)
	require.Equal(t, StreamLayoutSpeaker, x.CurrentStreamLayout(testShow))
	driver.err = errors.New("private provider diagnostic")
	err := x.SetStreamLayout(ctx, testShow, StreamLayoutAutomatic)
	require.ErrorIs(t, err, ErrStreamOperation)
	require.NotContains(t, err.Error(), "private")
	require.Equal(t, 1, inner.stop)
	require.Empty(t, x.CurrentStreamLayout(testShow))
}

type focusDriver struct {
	workerDriver
	questions chan string
}

func (*focusDriver) StreamLayoutAvailable() bool { return true }
func (*focusDriver) SetStreamLayout(context.Context, dal4qnastage.ShowRef, StreamLayoutPreset) error {
	return nil
}
func (*focusDriver) StreamQuestionFocusAvailable() bool { return true }
func (d *focusDriver) SetStreamQuestionFocus(_ context.Context, _ dal4qnastage.ShowRef, question string) error {
	d.questions <- question
	return nil
}

func TestQuestionFocusFollowsCommittedPresentation(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	var elapsed atomic.Int64
	start := v.f.clock()
	v.f.now = func() time.Time { return start.Add(time.Duration(elapsed.Load()) * time.Second) }
	d := &focusDriver{questions: make(chan string, 32)}
	x, err := NewStreamCoordinator(d, StreamCoordinatorLimits{MaxTrackedLocations: 2, CleanupBudget: time.Second})
	require.NoError(t, err)
	worker, err := newStreamWorker(x, workerLimits(), newWorkerClock())
	require.NoError(t, err)
	v.f.streamer, v.f.videoSynchronizer = x, x
	require.NoError(t, worker.BindRuntime(workerRuntimeFunc(func(context.Context) (*Facade, error) { return v.f, nil })))
	require.NoError(t, worker.Start(ctx))
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = x.Shutdown(stop)
	})
	awaitQuestion := func(want string) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case got := <-d.questions:
				if got == want {
					return
				}
			case <-timer.C:
				t.Fatalf("no broadcast update for %q", want)
			}
		}
	}
	_, err = v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	const question = "What should we change?"
	pending, err := v.f.SubmitQuestion(ctx, viewer1, SubmitQuestionRequest{
		Show: v.show, RequestID: "rq-focus-question", Text: question, DisplayName: "Viewer",
	})
	require.NoError(t, err)
	req := QuestionRequest{Show: v.show, QuestionID: pending.ID}
	require.NoError(t, v.f.SetStreamLayoutByCode(ctx, organiser, v.code, StreamLayoutQuestion))
	require.Equal(t, "", <-d.questions, "a pending question must stay private")
	board, err := v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.True(t, board.StreamQuestionFocusAvailable)
	require.Equal(t, StreamLayoutQuestion, board.CurrentStreamLayout)

	_, err = v.f.ApproveQuestion(ctx, modUser, req)
	require.NoError(t, err)
	_, err = v.f.PresentQuestion(ctx, organiser, req)
	require.NoError(t, err)
	awaitQuestion(question)
	elapsed.Add(2)
	_, err = v.f.RemoveOwnQuestion(ctx, viewer1, req)
	require.NoError(t, err)
	awaitQuestion("")
	require.NoError(t, v.f.SyncVideoStream(ctx, v.show))
	awaitQuestion("")

	elapsed.Add(2)
	const next = "What comes next?"
	second, err := v.f.SubmitQuestion(ctx, viewer2, SubmitQuestionRequest{
		Show: v.show, RequestID: "rq-focus-question-next", Text: next, DisplayName: "Viewer",
	})
	require.NoError(t, err)
	nextReq := QuestionRequest{Show: v.show, QuestionID: second.ID}
	_, err = v.f.ApproveQuestion(ctx, modUser, nextReq)
	require.NoError(t, err)
	_, err = v.f.PresentQuestion(ctx, organiser, nextReq)
	require.NoError(t, err)
	awaitQuestion(next)
	_, err = v.f.HideQuestion(ctx, hostUser, nextReq)
	require.NoError(t, err)
	awaitQuestion("")
}

func TestCurrentStreamQuestionRejectsStalePointerAndReadFailure(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	id := e.approvedQuestions(1)[0]
	ctx := t.Context()
	read := func(db dal.TransactionCoordinator) (question string, err error) {
		err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			question, err = currentStreamQuestion(ctx, tx, testShow)
			return err
		})
		return
	}
	setCurrent := func(id string) {
		t.Helper()
		require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return write(ctx, tx, dal4qnastage.NewControlsKey(testShow), set(dbo4qnastage.Str(id), dbo4qnastage.FieldCurrent))
		}))
	}
	setCurrent("missing-question")
	question, err := read(e.db)
	require.NoError(t, err)
	require.Empty(t, question)
	setCurrent(id)
	question, err = read(e.db)
	require.NoError(t, err)
	require.Empty(t, question, "an approved question is private to the card until presented")
	for _, failAt := range []int{1, 2} {
		question, err = read(&faultyDB{inner: e.db, failAt: failAt})
		require.ErrorIs(t, err, errFault)
		require.Empty(t, question)
	}
}
