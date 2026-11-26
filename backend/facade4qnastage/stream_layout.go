package facade4qnastage

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/meetingus/backend/contract4meetingus"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// StreamLayoutPreset changes the arrangement of the server-selected stage.
type StreamLayoutPreset string

const (
	StreamLayoutAutomatic  StreamLayoutPreset = "automatic"
	StreamLayoutSideBySide StreamLayoutPreset = "side-by-side"
	StreamLayoutSpeaker    StreamLayoutPreset = "speaker-focus"
	StreamLayoutQuestion   StreamLayoutPreset = "question-focus"
)

// StreamLayoutSetter is the optional provider capability for a running stream.
type StreamLayoutSetter interface {
	StreamLayoutAvailable() bool
	SetStreamLayout(context.Context, dal4qnastage.ShowRef, StreamLayoutPreset) error
}

// StreamQuestionFocusSetter accepts only text read from the show's current question.
type StreamQuestionFocusSetter interface {
	StreamQuestionFocusAvailable() bool
	SetStreamQuestionFocus(context.Context, dal4qnastage.ShowRef, string) error
}

func currentStreamQuestion(ctx context.Context, tx dal.Getter, show dal4qnastage.ShowRef) (string, error) {
	controls, _, err := getRunningControls(ctx, tx, show)
	if err != nil {
		return "", err
	}
	id := dbo4qnastage.Value(controls.Current)
	if id == "" {
		return "", nil
	}
	question, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: id})
	if errors.Is(err, ErrQuestionNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if question.Status != dbo4qnastage.QuestionPresenting || question.Text == dbo4qnastage.RemovedText {
		return "", nil
	}
	// This bound matches the Meetingus question card renderer.
	return contract4meetingus.SanitizeLine(question.Text, 160), nil
}

// SetStreamLayoutByCode applies a preset to a live broadcast for its host or co-host.
func (f *Facade) SetStreamLayoutByCode(ctx context.Context, caller Caller, code string, preset StreamLayoutPreset) error {
	if err := signedIn(caller); err != nil {
		return err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return err
	}
	level, err := f.staffLevelOf(ctx, show, caller)
	if err != nil {
		return err
	}
	if level < levelHost {
		return ErrForbidden
	}
	switch preset {
	case StreamLayoutAutomatic, StreamLayoutSideBySide, StreamLayoutSpeaker, StreamLayoutQuestion:
	default:
		return ErrBadRequest
	}
	release, err := f.videoOps.acquire(ctx, show)
	if err != nil {
		return err
	}
	defer release()
	s, err := f.readShowOnly(ctx, show)
	if err != nil {
		return err
	}
	if s.State != dbo4qnastage.ShowStateLive || s.LevelKind() != dbo4qnastage.LevelVideo || s.StreamMode() != dbo4qnastage.StreamModeRTMP {
		return ErrInvalidState
	}
	setter, ok := f.streamer.(StreamLayoutSetter)
	if !ok || !setter.StreamLayoutAvailable() {
		return ErrRoomUnavailable
	}
	if preset == StreamLayoutQuestion {
		focus, ok := setter.(StreamQuestionFocusSetter)
		if !ok || !focus.StreamQuestionFocusAvailable() {
			return ErrRoomUnavailable
		}
		var question string
		if err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			var readErr error
			question, readErr = currentStreamQuestion(ctx, tx, show)
			return readErr
		}); err != nil {
			return err
		}
		err = focus.SetStreamQuestionFocus(ctx, show, question)
		f.hintStreamQuestion(ctx, show)
	} else {
		err = setter.SetStreamLayout(ctx, show, preset)
	}
	if verticalOnly(err, true) {
		return ErrVerticalStreamFailed
	}
	if err != nil {
		return ErrStreamFailed
	}
	return nil
}

// hintStreamQuestion wakes the stream worker after a committed question change.
func (f *Facade) hintStreamQuestion(ctx context.Context, show dal4qnastage.ShowRef) {
	owner, ok := f.videoSynchronizer.(*StreamCoordinator)
	if !ok || owner.CurrentStreamLayout(show) != StreamLayoutQuestion {
		return
	}
	owner.mu.Lock()
	worker := owner.worker
	owner.mu.Unlock()
	if worker != nil {
		worker.Hint(ctx, show)
	}
}
