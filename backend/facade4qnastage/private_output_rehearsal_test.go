//go:build mediarehearsal

package facade4qnastage

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The offline receiver rehearsal takes its synthetic mixer membership from
// the same organizer status and transfer operations used by the dashboard.
func TestPrivateOutputRehearsalGroup(t *testing.T) {
	x := newTransferFixture(t)
	ctx := t.Context()
	started := x.clock.now()
	names := map[string]string{
		transferParticipant(hostUser.UserID): "host",
		transferParticipant(viewer1.UserID):  "caller-a",
		transferParticipant(viewer2.UserID):  "caller-b",
	}
	readStage := func() ([]string, *FollowUpStatus) {
		board, err := x.f.FollowUpStatusByCode(ctx, hostUser, x.req.Code)
		require.NoError(t, err)
		require.True(t, board.CanTransfer)
		var result []string
		for _, member := range board.OnAir {
			name, ok := names[member.ID]
			require.True(t, ok)
			result = append(result, name)
		}
		slices.Sort(result)
		return result, board
	}
	before, board := readStage()
	require.Equal(t, []string{"caller-a", "caller-b", "host"}, before)
	x.req.StageVersion = board.StageVersion
	x.req.ParticipantIDs = nil
	for _, member := range board.OnAir {
		if names[member.ID] != "host" {
			x.req.ParticipantIDs = append(x.req.ParticipantIDs, member.ID)
		}
	}
	x.clock.t = started.Add(3 * time.Second)
	dest, err := x.transfer(hostUser)
	require.NoError(t, err)
	after, _ := readStage()
	require.Equal(t, []string{"host"}, after)
	for _, caller := range []Caller{viewer1, viewer2} {
		status, err := x.f.FollowUpStatusByCode(ctx, caller, x.req.Code)
		require.NoError(t, err)
		require.NotNil(t, status.Invitation)
		require.Equal(t, dest.RoomID, status.Invitation.RoomID)
	}
	evidence, err := json.Marshal(map[string]any{
		"before": before, "after": after, "cutSeconds": x.clock.now().Sub(started).Seconds(),
	})
	require.NoError(t, err)
	fmt.Printf("REHEARSAL_STAGE %s\n", evidence)
}
