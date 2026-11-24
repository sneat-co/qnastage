package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/showclock4qnastage"
	"github.com/stretchr/testify/require"
)

type failingReservationRead struct {
	PurchasedShows
}

func (failingReservationRead) CheckReserved(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, time.Time) error {
	return errFault
}

func TestLiveVideoRechecksReservationBeforeDispatchOrSync(t *testing.T) {
	for _, mode := range []string{"unavailable", "read failure"} {
		t.Run(mode, func(t *testing.T) {
			v := newVideoEnv(t)
			_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
			require.NoError(t, err)
			v.f.unpaidVideoSpaces = nil
			want := ErrInvalidState
			if mode == "read failure" {
				v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
					return RoomMemberAccess{Member: true, ContactID: "organizer-contact", Owner: true}, nil
				})
				v.f.purchasedShows = failingReservationRead{}
				want = errFault
			}
			s := v.stored()
			clock := showclock4qnastage.ShowClock{Planned: friStart, LiveAt: *s.LiveAt, Extensions: s.Extensions}
			_, planned, err := v.f.videoDispatchSnapshot(t.Context(), organiser, v.show, clock)
			require.ErrorIs(t, err, want)
			require.Nil(t, planned)
			v.f.videoSynchronizer = videoSyncFunc(func(context.Context, dal4qnastage.ShowRef, string) error {
				t.Fatal("dispatched an update without a verified reservation")
				return nil
			})
			require.ErrorIs(t, v.f.SyncVideoStream(t.Context(), v.show), want)
			require.Equal(t, 1, v.stream.stops)
		})
	}
}

func TestWallStreamClockTimer(t *testing.T) {
	clock := wallStreamClock{}
	start := clock.Now()
	timer := clock.NewTimer(0)
	defer timer.Stop()
	select {
	case fired := <-timer.C():
		require.False(t, fired.Before(start))
	case <-time.After(time.Second):
		t.Fatal("immediate stream timer did not fire")
	}
}
