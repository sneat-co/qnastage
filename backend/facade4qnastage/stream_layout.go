package facade4qnastage

import (
	"context"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// StreamLayoutPreset changes the arrangement of the server-selected stage.
type StreamLayoutPreset string

const (
	StreamLayoutAutomatic  StreamLayoutPreset = "automatic"
	StreamLayoutSideBySide StreamLayoutPreset = "side-by-side"
	StreamLayoutSpeaker    StreamLayoutPreset = "speaker-focus"
)

// StreamLayoutSetter is the optional provider capability for a running stream.
type StreamLayoutSetter interface {
	StreamLayoutAvailable() bool
	SetStreamLayout(context.Context, dal4qnastage.ShowRef, StreamLayoutPreset) error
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
	case StreamLayoutAutomatic, StreamLayoutSideBySide, StreamLayoutSpeaker:
	default:
		return ErrBadRequest
	}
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
	err = setter.SetStreamLayout(ctx, show, preset)
	if verticalOnly(err, true) {
		return ErrVerticalStreamFailed
	}
	if err != nil {
		return ErrStreamFailed
	}
	return nil
}
