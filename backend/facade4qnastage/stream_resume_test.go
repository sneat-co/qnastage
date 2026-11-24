// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// resumingDriver is a coordinator driver that can resume a running stream.
type resumingDriver struct {
	verticalTestDriver
	resumes   []StreamResume
	resumeErr error
}

func (d *resumingDriver) ResumeStream(_ context.Context, _ dal4qnastage.ShowRef, r StreamResume) error {
	d.resumes = append(d.resumes, r)
	return d.resumeErr
}

// liveThenRestarted goes live with a plain streamer, then binds a fresh
// coordinator over driver: the process restarted while the stream runs.
func liveThenRestarted(t *testing.T, driver StreamDriver, req func(v *videoEnv) VideoStartRequest) (*videoEnv, *StreamCoordinator) {
	t.Helper()
	v, _ := newPictureEnv(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, req(v))
	require.NoError(t, err)
	x, err := NewStreamCoordinator(driver, StreamCoordinatorLimits{MaxTrackedLocations: 2, CleanupBudget: endStreamStopTimeout})
	require.NoError(t, err)
	v.f.streamer, v.f.videoSynchronizer = x, x
	return v, x
}

func verticalChannelReq(v *videoEnv) VideoStartRequest {
	r := v.channelReq("d7Qa2m", "dV3r9x")
	r.Vertical, r.Background = true, BackgroundChoice{Preset: "coral-calm"}
	return r
}

// Without a resumer a restarted process keeps today's answer.
func TestVideoSyncAfterRestartWithoutResumer(t *testing.T) {
	d := &coordinatorDriver{}
	v, _ := liveThenRestarted(t, d, verticalChannelReq)
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamNotRunning)
	require.Zero(t, d.update)
	require.Zero(t, d.stop)
}

// With a resumer the running stream is adopted once: its stored picture is
// resumed (no key), then synced; it is never stopped.
func TestVideoSyncAfterRestartAdoptsTheStream(t *testing.T) {
	d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}}
	v, x := liveThenRestarted(t, d, verticalChannelReq)
	require.NoError(t, v.f.SyncVideoStream(t.Context(), v.show))
	require.NoError(t, v.f.SyncVideoStream(t.Context(), v.show))
	// The background URLs stored at go-live (the port's), not re-resolved.
	require.Equal(t, []StreamResume{{Mark: "QnAStage.tv/show/" + v.code + " @alexlive", Background: bgURLs, Vertical: true}}, d.resumes)
	require.Equal(t, 2, d.update)
	require.Zero(t, d.stop)
	require.Equal(t, StreamRunning, x.Snapshot().Obligations[0].State)
	require.True(t, x.isVertical(v.show))
}

// A failed resume is a failed start: stopped, and answered.
func TestVideoSyncAfterRestartResumeFails(t *testing.T) {
	d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}, resumeErr: errors.New("key=secret")}
	v, x := liveThenRestarted(t, d, verticalChannelReq)
	err := v.f.SyncVideoStream(t.Context(), v.show)
	require.ErrorIs(t, err, ErrStreamOperation)
	require.NotContains(t, err.Error(), "secret")
	require.Equal(t, 1, d.stop)
	require.Zero(t, d.update)
	require.Empty(t, x.Snapshot().Obligations)

	// Remembered: the next syncs neither resume, update nor stop again.
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamNotRunning)
	require.Len(t, d.resumes, 1)
	require.Equal(t, 1, d.stop)
	// A successful start forgets the failure.
	d.resumeErr = nil
	_, err = v.f.StartVideoShow(t.Context(), organiser, verticalChannelReq(v))
	require.NoError(t, err)
	require.False(t, x.adoptionFailed(v.show))
}

// A stream whose last start failed is not running: nothing is adopted.
func TestVideoSyncAfterFailedStartAdoptsNothing(t *testing.T) {
	d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}}
	v, _ := liveThenRestarted(t, d, verticalChannelReq)
	s := v.stored()
	s.Stream.LastError = StreamErrorStart
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamNotRunning)
	require.Empty(t, d.resumes)
}

func TestCoordinatorAdoptEdges(t *testing.T) {
	d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}}
	x, err := NewStreamCoordinator(d, StreamCoordinatorLimits{MaxTrackedLocations: 1, CleanupBudget: endStreamStopTimeout})
	require.NoError(t, err)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, x.adopt(canceled, testShow, StreamResume{}), ErrVideoSyncUnresolved)
	require.NoError(t, x.adopt(t.Context(), testShow, StreamResume{}))
	require.NoError(t, x.adopt(t.Context(), testShow, StreamResume{}), "tracked: no-op")
	// No room to track it: fail closed, stopped, and remembered.
	other := dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "sh_bbbbbbbbbbbbbbbbbbbb"}
	require.ErrorIs(t, x.adopt(t.Context(), other, StreamResume{}), ErrStreamCoordinatorCapacity)
	require.Equal(t, 1, d.stop)
	require.ErrorIs(t, x.adopt(t.Context(), other, StreamResume{}), ErrStreamNotRunning)
	require.Equal(t, 1, d.stop)
	require.Len(t, d.resumes, 1)
	// The memory is bounded: past MaxTrackedLocations it starts over.
	third := dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "sh_cccccccccccccccccccc"}
	x.markAdoptionFailed(third)
	require.False(t, x.adoptionFailed(other))
	require.True(t, x.adoptionFailed(third))
}

func TestStreamResumeOfStoredShow(t *testing.T) {
	def := presetURLs(DefaultBackgroundPreset)
	require.Equal(t, StreamResume{Mark: "m", Background: def}, streamResume(&dbo4qnastage.ShowDbo{}, "m"))
	s := &dbo4qnastage.ShowDbo{Stream: &dbo4qnastage.ShowStream{Vertical: true, VerticalStatus: dbo4qnastage.VerticalStatusFailed}}
	require.Equal(t, StreamResume{Mark: "m", Background: def}, streamResume(s, "m"), "a failed vertical feed is not resumed")
	s.Stream.Background = &dbo4qnastage.StreamBackground{Preset: "sand-dune"}
	require.Equal(t, presetURLs("sand-dune"), streamResume(s, "m").Background, "older show: its preset")
	s.Stream.Background = &dbo4qnastage.StreamBackground{BackgroundID: "bg1"}
	require.Equal(t, def, streamResume(s, "m").Background, "older show, channel background: the default")
	s.Stream.BackgroundURLs = &dbo4qnastage.StreamBackgroundURLs{Landscape: "https://l", Portrait: "https://p"}
	require.Equal(t, StreamBackgroundURLs{Landscape: "https://l", Portrait: "https://p"}, streamResume(s, "m").Background)
}

// No resume where the show has nothing running to adopt.
func TestVideoSyncAdoptsNothingOffAir(t *testing.T) {
	for name, setup := range map[string]func(v *videoEnv){
		"none mode": nil,
		"ended": func(v *videoEnv) {
			s := v.stored()
			s.State = dbo4qnastage.ShowStateEnded
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
		},
		"late stop pending": func(v *videoEnv) {
			s := v.stored()
			s.State, s.Stream.LastError = dbo4qnastage.ShowStateEnded, lateStopWithSweep
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
		},
		"cancelled": func(v *videoEnv) {
			v.f.showEntries = dispatchCalendar{ShowEntryPort: v.f.showEntries, mode: "calendar_cancel"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}}
			req := verticalChannelReq
			if setup == nil {
				req = func(v *videoEnv) VideoStartRequest { return v.channelReq() }
			}
			v, _ := liveThenRestarted(t, d, req)
			if setup != nil {
				setup(v)
			}
			_ = v.f.SyncVideoStream(t.Context(), v.show)
			require.Empty(t, d.resumes)
		})
	}
}

// A7: an adopted stream whose Sync then fails closed (nobody on air) is
// stopped once and not adopted again on the next Sync; a start forgets it.
func TestVideoSyncAdoptedStreamFailingClosedIsNotReadopted(t *testing.T) {
	d := &resumingDriver{verticalTestDriver: verticalTestDriver{&coordinatorDriver{}}}
	v, x := liveThenRestarted(t, d, verticalChannelReq)
	d.syncErr = errors.New("nobody on air")
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamOperation)
	require.Len(t, d.resumes, 1)
	require.Equal(t, 1, d.stop)
	for range 2 {
		require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamNotRunning)
	}
	require.Len(t, d.resumes, 1, "no resume loop")
	require.Equal(t, 1, d.stop, "no stop loop")
	require.Equal(t, 1, d.update)
	require.True(t, x.adoptionFailed(v.show))

	// A stream this process started is not "adopted": its fail-closed Sync
	// stops it and a later adoption may try again.
	d.syncErr = nil
	_, err := v.f.StartVideoShow(t.Context(), organiser, verticalChannelReq(v))
	require.NoError(t, err)
	require.False(t, x.wasAdopted(v.show))
	d.syncErr = errors.New("nobody on air")
	require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), ErrStreamOperation)
	require.False(t, x.adoptionFailed(v.show))
	x.setAdopted(dal4qnastage.ShowRef{SpaceID: "none", ShowID: "none"}, true) // no entry: no effect
}
