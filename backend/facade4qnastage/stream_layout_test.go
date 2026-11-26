package facade4qnastage

import (
	"context"
	"errors"
	"testing"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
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
