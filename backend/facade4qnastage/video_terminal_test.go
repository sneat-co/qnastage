// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

type terminalTestPort func(context.Context, dal4qnastage.ShowRef) (TerminalRoomOutcome, error)

func (p terminalTestPort) CloseTerminalRoom(ctx context.Context, s dal4qnastage.ShowRef) (TerminalRoomOutcome, error) {
	return p(ctx, s)
}
func TestTerminalOutcomeValidationAndEnd(t *testing.T) {
	cases := []struct {
		o       TerminalRoomOutcome
		valid   bool
		pending bool
	}{
		{TerminalRoomOutcome{}, false, false},
		{TerminalRoomOutcome{State: TerminalNoAllocatedRoom}, true, false},
		{TerminalRoomOutcome{State: TerminalNoAllocatedRoom, Epoch: 1}, false, false},
		{TerminalRoomOutcome{State: TerminalNoAllocatedRoom, NextDueAt: time.Now()}, false, false},
		{TerminalRoomOutcome{State: TerminalCurrentEpochClosed, Epoch: 1}, true, false},
		{TerminalRoomOutcome{State: TerminalCurrentEpochClosed}, false, false},
		{TerminalRoomOutcome{State: TerminalCurrentEpochClosed, Epoch: 1, CleanupPending: true}, false, false},
		{TerminalRoomOutcome{State: TerminalCleanupPending}, false, false},
		{TerminalRoomOutcome{State: TerminalCleanupPending, Epoch: 1}, true, true},
	}
	for _, tc := range cases {
		v := newVideoEnv(t)
		if _, err := v.f.StartVideoShow(t.Context(), organiser, v.req()); err != nil {
			t.Fatal(err)
		}
		v.clock.tick()
		v.f.terminalRoom = terminalTestPort(func(context.Context, dal4qnastage.ShowRef) (TerminalRoomOutcome, error) { return tc.o, nil })
		if _, err := v.f.EndShow(t.Context(), hostUser, v.show); err != nil {
			t.Fatal(err)
		}
		want := error(nil)
		if !tc.valid {
			want = ErrRoomUnavailable
		} else if tc.pending {
			want = ErrRoomCleanupPending
		}
		if want == nil && len(v.failed) != 0 || want != nil && (len(v.failed) != 1 || v.failed[0] != want) || v.stream.stops != 1 || len(v.room.closes) != 1 {
			t.Fatal(tc.o, v.failed)
		}
	}
}
