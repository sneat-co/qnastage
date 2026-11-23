// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

func ytChannel(id string) dbo4amastage.SpaceChannel {
	return dbo4amastage.SpaceChannel{Platform: "youtube", ChannelID: id}
}

func inTx(t *testing.T, db dal.TransactionCoordinator, fn func(ctx context.Context, tx dal.ReadwriteTransaction) error) error {
	t.Helper()
	return db.RunReadwriteTransaction(t.Context(), fn)
}

func linked(t *testing.T, e *env, space coretypes.SpaceID) []dbo4amastage.SpaceChannel {
	t.Helper()
	return readRecord[dbo4amastage.SpaceDbo](t, e.db, dal4amastage.NewSpaceRecordKey(space)).Channels
}

func TestLinkAndUnlinkSpaceChannel(t *testing.T) {
	e := newEnv(t)
	space := coretypes.SpaceID("space9")
	link := func(ch dbo4amastage.SpaceChannel) error {
		return inTx(t, e.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return LinkSpaceChannel(ctx, tx, space, ch)
		})
	}
	unlink := func(ch dbo4amastage.SpaceChannel) error {
		return inTx(t, e.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return UnlinkSpaceChannel(ctx, tx, space, ch)
		})
	}
	require.NoError(t, unlink(ytChannel("UC1")), "no record: nothing to unlink")
	require.ErrorIs(t, link(dbo4amastage.SpaceChannel{ChannelID: "UC1"}), ErrBadRequest)
	require.ErrorIs(t, unlink(ytChannel("UC 1")), ErrBadRequest)
	require.ErrorIs(t, inTx(t, e.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return LinkSpaceChannel(ctx, tx, "bad space", ytChannel("UC1"))
	}), ErrBadRequest)
	for _, id := range []string{"UC1", "UC2", "UC1", "UC3", "UC4", "UC5"} {
		require.NoError(t, link(ytChannel(id)))
	}
	require.Equal(t, []dbo4amastage.SpaceChannel{ytChannel("UC1"), ytChannel("UC2"), ytChannel("UC3"), ytChannel("UC4"), ytChannel("UC5")}, linked(t, e, space))
	require.ErrorIs(t, link(ytChannel("UC6")), ErrTooManySpaceChannels)
	require.NoError(t, unlink(ytChannel("UC9")))
	require.NoError(t, unlink(ytChannel("UC2")))
	require.Equal(t, []dbo4amastage.SpaceChannel{ytChannel("UC1"), ytChannel("UC3"), ytChannel("UC4"), ytChannel("UC5")}, linked(t, e, space))
	require.ErrorIs(t, inTx(t, &faultyDB{inner: e.db, failAt: 1}, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return LinkSpaceChannel(ctx, tx, space, ytChannel("UC7"))
	}), errFault)
}

type fakeUnlinker struct {
	got        []dbo4amastage.SpaceChannel
	actor      string
	prepareErr error
	writeErr   error
	wrote      bool
}

func (u *fakeUnlinker) PrepareSpaceUnlink(_ context.Context, _ dal.ReadwriteTransaction, _ coretypes.SpaceID, actor string, channels []dbo4amastage.SpaceChannel) (func(context.Context, dal.ReadwriteTransaction) error, error) {
	u.got, u.actor = channels, actor
	return func(context.Context, dal.ReadwriteTransaction) error { u.wrote = true; return u.writeErr }, u.prepareErr
}

func cleanup(t *testing.T, db dal.TransactionCoordinator, p contract4spaceus.SpaceDataCleanupParticipant, space coretypes.SpaceID) (bool, error) {
	t.Helper()
	empty := false
	err := inTx(t, db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		c, err := p.PrepareSpaceDataCleanup(ctx, tx, contract4spaceus.SpaceDataCleanupRequest{SpaceID: space, ModuleID: "amastage", ActorUserID: "u1"})
		if err != nil {
			return err
		}
		if empty = c.IsEmpty(); !empty {
			return nil
		}
		return c.DeleteSpaceData(ctx, tx)
	})
	return empty, err
}

func TestSpaceDataCleanupParticipant(t *testing.T) {
	e := newEnv(t)
	space := coretypes.SpaceID("space9")
	u := &fakeUnlinker{}
	p := SpaceDataCleanupParticipant(u)

	_, err := cleanup(t, e.db, p, "bad space")
	require.ErrorIs(t, err, ErrBadRequest)
	empty, err := cleanup(t, e.db, p, space)
	require.NoError(t, err)
	require.True(t, empty, "no record")
	require.True(t, u.wrote, "the unlinker finds channels by its own query")
	require.Empty(t, u.got)
	u.wrote = false
	empty, err = cleanup(t, e.db, SpaceDataCleanupParticipant(nil), space)
	require.NoError(t, err)
	require.True(t, empty, "no record and no unlinker")

	e.setRecord(dal4amastage.NewSpaceRecordKey(space), &dbo4amastage.SpaceDbo{})
	empty, err = cleanup(t, e.db, p, space)
	require.True(t, empty)
	require.NoError(t, err)
	require.False(t, exists(t, e.db, dal4amastage.NewSpaceRecordKey(space)))
	u.wrote = false

	e.setRecord(dal4amastage.NewSpaceRecordKey(space), &dbo4amastage.SpaceDbo{Channels: []dbo4amastage.SpaceChannel{ytChannel("UC1")}})
	empty, _ = cleanup(t, e.db, SpaceDataCleanupParticipant(nil), space)
	require.False(t, empty, "linked channels and no unlinker")
	u.prepareErr = errFault
	_, err = cleanup(t, e.db, p, space)
	require.ErrorIs(t, err, errFault)
	u.prepareErr, u.writeErr = nil, errFault
	_, err = cleanup(t, e.db, p, space)
	require.ErrorIs(t, err, errFault)
	u.writeErr = nil
	empty, err = cleanup(t, e.db, p, space)
	require.NoError(t, err)
	require.True(t, empty && u.wrote)
	require.Equal(t, []dbo4amastage.SpaceChannel{ytChannel("UC1")}, u.got)
	require.Equal(t, "u1", u.actor, "the Space's deleter")
	require.False(t, exists(t, e.db, dal4amastage.NewSpaceRecordKey(space)))

	// Shows or purchases refuse the deletion; storage faults are returned.
	e.setRecord(dal4amastage.NewPurchaseKey(space, "pu1"), &dbo4amastage.SpaceDbo{})
	empty, err = cleanup(t, e.db, p, space)
	require.NoError(t, err)
	require.False(t, empty)
	e.setRecord(dal4amastage.NewShowKey(dal4amastage.ShowRef{SpaceID: space, ShowID: "sh1"}), &dbo4amastage.ShowDbo{})
	empty, _ = cleanup(t, e.db, p, space)
	require.False(t, empty)
	for failAt := 1; failAt <= 4; failAt++ {
		other := coretypes.SpaceID("space8")
		e.setRecord(dal4amastage.NewSpaceRecordKey(other), &dbo4amastage.SpaceDbo{})
		_, err = cleanup(t, &faultyDB{inner: e.db, failAt: failAt}, p, other)
		require.ErrorIs(t, err, errFault, failAt)
	}
}
