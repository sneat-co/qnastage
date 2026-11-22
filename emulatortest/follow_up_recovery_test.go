//go:build emulator

package emulatortest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askmic/backend/dal4askmic"
	"github.com/sneat-co/askmic/backend/dbo4askmic"
	f "github.com/sneat-co/askmic/backend/facade4askmic"
	"github.com/stretchr/testify/require"
)

type departureProbe struct {
	f.FollowUpMedia
	leave func(context.Context, dal4askmic.ShowRef, string, string, int) error
}

func (p departureProbe) LeaveFollowUp(ctx context.Context, show dal4askmic.ShowRef, roomID, uid string, version int) error {
	return p.leave(ctx, show, roomID, uid, version)
}

func TestFollowUpCronReleasesOnlyProvedOriginalDeparturesOnFirestore(t *testing.T) {
	ctx := t.Context()
	db := emulatorDB(t)
	now := time.Date(2026, 11, 19, 12, 0, 0, 123456789, time.UTC)
	c := start()
	producer := newFacade(db, c, nil)
	show, _ := publish(t, ctx, producer, db, "recover-followup", friday)
	s := read[dbo4askmic.ShowDbo](t, db, dal4askmic.NewShowKey(show))
	s.State = dbo4askmic.ShowStateEnded
	s.SweepAt = nil
	const roomID = "03210123456789abcdeffedcba987654"
	const original = "caller-with-a-dash"
	roomKey := dal4askmic.NewFollowUpKey(show, roomID)
	personKey := dal4askmic.NewPersonKey(show, original)
	foreign := show
	foreign.ShowID = "other"
	room := &dbo4askmic.FollowUpRoom{Open: true, Name: "Room", OpenedAt: now, Members: map[string]dbo4askmic.FollowUpMember{
		original: {SourceBlockedSince: now}, "otherguest": {SourceBlockedSince: now},
	}, Transfers: map[string]string{"original": "receipt"}}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, rec := range []record.Record{
			record.NewRecordWithData(dal4askmic.NewShowKey(show), s),
			record.NewRecordWithData(roomKey, room),
			record.NewRecordWithData(personKey, &dbo4askmic.PersonDbo{FollowUpRoomID: roomID, FollowUpRevision: 7}),
			record.NewRecordWithData(dal4askmic.NewPersonKey(show, "otherguest"), &dbo4askmic.PersonDbo{FollowUpRoomID: roomID, FollowUpRevision: 2}),
			record.NewRecordWithData(dal4askmic.NewPersonKey(show, "unplaced"), &dbo4askmic.PersonDbo{}),
			record.NewRecordWithData(dal4askmic.NewPersonKey(foreign, original), &dbo4askmic.PersonDbo{FollowUpRoomID: roomID, FollowUpRevision: 7}),
		} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		return nil
	}))
	cfg := f.Options{Now: func() time.Time { return now }, FollowUpRecoveryShows: []dal4askmic.ShowRef{show}}
	offline := f.NewFacade(db, cfg)
	version := 7
	err := offline.LeaveFollowUpByCode(ctx, f.Caller{UserID: original}, f.FollowUpLeaveRequest{Code: s.Code, RoomID: roomID, PlacementVersion: &version})
	require.ErrorIs(t, err, f.ErrRoomUnavailable)
	written := read[dbo4askmic.FollowUpRoom](t, db, roomKey).Members[original].PrivateBlockedSince
	require.Equal(t, now.Truncate(time.Microsecond), written)
	attempts := 0
	unknown := errors.New("physical absence unconfirmed")
	cfg.FollowUpCleanupOnly = true
	cfg.FollowUpMedia = departureProbe{leave: func(_ context.Context, ref dal4askmic.ShowRef, room, user string, v int) error {
		require.Equal(t, show, ref)
		require.Equal(t, roomID, room)
		require.Equal(t, original, user)
		require.Equal(t, version, v)
		attempts++
		if attempts == 1 {
			return unknown
		}
		return nil
	}}
	restarted := f.NewFacade(db, cfg)
	sum, err := restarted.SweepShows(ctx, now)
	require.NoError(t, err)
	require.Equal(t, 1, sum.FollowUpFailures)
	require.Equal(t, roomID, read[dbo4askmic.PersonDbo](t, db, personKey).FollowUpRoomID)
	sum, err = restarted.SweepShows(ctx, now)
	require.NoError(t, err)
	require.Zero(t, sum.FollowUpFailures)
	require.Equal(t, 2, attempts)
	final := read[dbo4askmic.PersonDbo](t, db, personKey)
	require.Empty(t, final.FollowUpRoomID)
	require.Equal(t, 8, final.FollowUpRevision)
	left := read[dbo4askmic.FollowUpRoom](t, db, roomKey)
	require.True(t, left.Open)
	require.Len(t, left.Members, 1)
	require.Contains(t, left.Members, "otherguest")
	require.Equal(t, "receipt", left.Transfers["original"])
	require.Equal(t, roomID, read[dbo4askmic.PersonDbo](t, db, dal4askmic.NewPersonKey(foreign, original)).FollowUpRoomID)
}
