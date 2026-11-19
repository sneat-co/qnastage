// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

func TestColdCoordinatorRecoversTerminalRoomEpochs(t *testing.T) {
	for _, mode := range []string{"known", "unknown", "no allocated room", "tracked without allocation", "malformed absence"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			ctx := t.Context()
			_, err := v.f.StartVideoShow(ctx, organiser, v.req())
			require.NoError(t, err)
			cold, driver := newCoordinator(t)
			if mode == "tracked without allocation" {
				require.NoError(t, cold.StartStream(ctx, v.show, coordinatorVideo()))
			}
			v.f.streamer = cold
			v.f.terminalRoom = terminalTestPort(func(context.Context, dal4askstage.ShowRef) (TerminalRoomOutcome, error) {
				switch mode {
				case "no allocated room", "tracked without allocation":
					return TerminalRoomOutcome{State: TerminalNoAllocatedRoom}, nil
				case "unknown":
					return TerminalRoomOutcome{}, errFault
				case "malformed absence":
					return TerminalRoomOutcome{State: TerminalNoAllocatedRoom, Epoch: 1}, nil
				default:
					return TerminalRoomOutcome{State: TerminalCurrentEpochClosed, Epoch: 1}, nil
				}
			})
			_, err = v.f.EndShow(ctx, hostUser, v.show)
			require.NoError(t, err)
			switch mode {
			case "no allocated room":
				require.Zero(t, driver.stop)
				require.Zero(t, driver.recover)
			case "tracked without allocation":
				require.Equal(t, 1, driver.stop)
				require.Zero(t, driver.recover)
			default:
				require.Equal(t, 1, driver.recover)
			}
		})
	}
}

func TestColdLateStopKeepsDueWorkUntilOriginalEpochsRecovered(t *testing.T) {
	v := newVideoEnv(t)
	ctx := t.Context()
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	live := v.stored()
	_, err = v.f.EndShow(ctx, hostUser, v.show)
	require.NoError(t, err)
	v.clock.t = v.clock.t.Add(countWait)
	_, err = v.f.CountUsage(ctx, v.show)
	require.NoError(t, err)
	_, err = v.f.verifyVideoStartResult(ctx, v.show, live, false)
	require.NoError(t, err)
	cold, driver := newCoordinator(t)
	driver.recoverErr = errFault // The driver's transactional epoch/locator validation failed.
	worker := newFacade(v.db, Options{Now: v.clock.now, Streamer: cold})
	_, err = worker.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
	require.ErrorIs(t, err, ErrStreamFailed)
	require.True(t, pendingLateStop(v.stored()))
	require.Zero(t, driver.stop)
	require.Equal(t, 1, driver.recover)
	v.clock.t = v.clock.t.Add(time.Hour)
	cold2, driver2 := newCoordinator(t)
	worker = newFacade(v.db, Options{Now: v.clock.now, Streamer: cold2})
	_, err = worker.sweepShow(ctx, v.show, dbo4askstage.ShowStateEnded)
	require.NoError(t, err)
	require.Equal(t, 1, driver2.recover)
	require.Zero(t, driver2.stop)
	require.Nil(t, v.stored().SweepAt)
}

type changeBeforeDispatch func(context.Context, dal4askstage.ShowRef, time.Time) error

func (c changeBeforeDispatch) SetRoomClose(ctx context.Context, show dal4askstage.ShowRef, at time.Time) error {
	return c(ctx, show, at)
}

func TestMalformedOrReplacedShowCannotDispatchStream(t *testing.T) {
	for _, change := range []string{"legacy kind", "missing stamp", "other stamp before dispatch"} {
		t.Run(change, func(t *testing.T) {
			v := newVideoEnv(t)
			s := v.stored()
			key := dal4askstage.NewShowKey(v.show)
			switch change {
			case "legacy kind":
				s.Kind = ""
				v.setRecord(key, s)
			case "missing stamp":
				s.StampID = ""
				v.setRecord(key, s)
			case "other stamp before dispatch":
				v.f.showRoom = changeBeforeDispatch(func(context.Context, dal4askstage.ShowRef, time.Time) error {
					s := v.stored()
					s.StampID = "st_replacement"
					v.setRecord(key, s)
					return nil
				})
			}
			_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.ErrorIs(t, err, ErrInvalidState)
			require.Empty(t, v.stream.starts)
			require.Zero(t, v.stream.stops)
			if change != "other stamp before dispatch" {
				require.Empty(t, v.room.closes)
				require.Equal(t, dbo4askstage.ShowStateScheduled, v.stored().State)
			}
		})
	}
}
