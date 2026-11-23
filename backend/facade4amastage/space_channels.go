// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// The Space record's "channels" (videostreaming storage proposal, approved
// 2026-11-19): the channels linked to the Space, at most 5. The
// videostreaming module's link and unlink transactions call these, inside
// their own transaction, after their own reads (each reads the Space record,
// then writes it), so the channel's "spaces" and this list change together.

func validSpaceChannel(spaceID coretypes.SpaceID, ch dbo4amastage.SpaceChannel) error {
	if err := checkSpaceID(spaceID); err != nil {
		return err
	}
	if ch.Platform == "" || !pickerID(ch.Platform) || !pickerID(ch.ChannelID) {
		return fmt.Errorf("%w: the channel is not valid", ErrBadRequest)
	}
	return nil
}

func readSpaceRecord(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID) (*dbo4amastage.SpaceDbo, record.Record, bool, error) {
	space := new(dbo4amastage.SpaceDbo)
	rec := record.NewRecordWithData(dal4amastage.NewSpaceRecordKey(spaceID), space)
	exists, err := get(ctx, tx, rec)
	return space, rec, exists, err
}

// LinkSpaceChannel adds the channel to the Space record's channels in tx
// (creating the record if the Space has none yet). Linking a linked channel
// writes nothing; a sixth answers ErrTooManySpaceChannels.
func LinkSpaceChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, ch dbo4amastage.SpaceChannel) error {
	if err := validSpaceChannel(spaceID, ch); err != nil {
		return err
	}
	space, rec, exists, err := readSpaceRecord(ctx, tx, spaceID)
	if err != nil {
		return err
	}
	if slices.Contains(space.Channels, ch) {
		return nil
	}
	if len(space.Channels) >= dbo4amastage.MaxSpaceChannels {
		return ErrTooManySpaceChannels
	}
	space.Channels = append(space.Channels, ch)
	if !exists {
		return tx.Insert(ctx, rec)
	}
	return write(ctx, tx, rec.Key(), set(space.Channels, dbo4amastage.FieldChannels))
}

// UnlinkSpaceChannel removes the channel from the Space record's channels in
// tx; an unlinked channel (or a Space without a record) writes nothing.
// Shows keep their channel reference: go-live then answers
// ErrChannelNotLinked.
func UnlinkSpaceChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, ch dbo4amastage.SpaceChannel) error {
	if err := validSpaceChannel(spaceID, ch); err != nil {
		return err
	}
	space, rec, exists, err := readSpaceRecord(ctx, tx, spaceID)
	if err != nil || !exists || !slices.Contains(space.Channels, ch) {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(space.Channels), func(c dbo4amastage.SpaceChannel) bool { return c == ch })
	return write(ctx, tx, rec.Key(), set(left, dbo4amastage.FieldChannels))
}

// SpaceChannelUnlinker is the videostreaming side of a Space deletion,
// bound by the host to videostreaming's PrepareSpaceDataCleanup and
// DeleteSpaceData. Both run inside the given cleanup transaction (never a new
// one): PrepareSpaceUnlink only reads (in tx), finds every channel linking the
// Space by its own spaceIDs query (channels is the Space record's hint), and
// answers the writes (run in the same tx) that drop the Space from each
// channel's "spaces"; the channel records survive.
type SpaceChannelUnlinker interface {
	// actorUserID is the Space's deleter (contract4spaceus request), for the
	// channel's space_unlinked audit row.
	PrepareSpaceUnlink(ctx context.Context, tx dal.ReadwriteTransaction, spaceID coretypes.SpaceID, actorUserID string, channels []dbo4amastage.SpaceChannel) (func(context.Context, dal.ReadwriteTransaction) error, error)
}

// SpaceDataCleanupParticipant is AMAStage's part of a Space deletion
// (contract4spaceus; the host registers it under const4amastage.ExtensionID).
// AMAStage cannot yet delete shows or purchases, so a Space holding any
// refuses the deletion (IsEmpty false, nothing written). Otherwise the Space
// record is deleted and, through unlinker, the Space is unlinked from every
// channel that links it. A nil unlinker refuses a Space with linked
// channels, so no channel keeps a dangling Space.
func SpaceDataCleanupParticipant(unlinker SpaceChannelUnlinker) contract4spaceus.SpaceDataCleanupParticipant {
	return spaceCleanup{unlinker: unlinker}
}

type spaceCleanup struct{ unlinker SpaceChannelUnlinker }

type spaceCleanupPlan struct {
	empty  bool
	key    *record.Key
	unlink func(context.Context, dal.ReadwriteTransaction) error
}

func (p spaceCleanup) PrepareSpaceDataCleanup(ctx context.Context, tx dal.ReadwriteTransaction, req contract4spaceus.SpaceDataCleanupRequest) (contract4spaceus.SpaceDataCleanup, error) {
	if err := checkSpaceID(req.SpaceID); err != nil {
		return nil, err
	}
	for _, ref := range []dal.CollectionRef{dal4amastage.NewShowsRef(req.SpaceID), dal4amastage.NewPurchasesRef(req.SpaceID)} {
		has, err := anyRecord(ctx, tx, ref)
		if err != nil {
			return nil, err
		}
		if has {
			return spaceCleanupPlan{}, nil
		}
	}
	space, rec, exists, err := readSpaceRecord(ctx, tx, req.SpaceID)
	if err != nil {
		return nil, err
	}
	plan := spaceCleanupPlan{empty: true}
	if exists {
		plan.key = rec.Key()
	}
	if p.unlinker == nil {
		if len(space.Channels) > 0 {
			return spaceCleanupPlan{}, nil
		}
		return plan, nil
	}
	// The unlinker finds the channels by its own Space query too: the Space
	// record's list is a hint, never the only source.
	if plan.unlink, err = p.unlinker.PrepareSpaceUnlink(ctx, tx, req.SpaceID, req.ActorUserID, slices.Clone(space.Channels)); err != nil {
		return nil, err
	}
	return plan, nil
}

func (p spaceCleanupPlan) IsEmpty() bool { return p.empty }

func (p spaceCleanupPlan) DeleteSpaceData(ctx context.Context, tx dal.ReadwriteTransaction) error {
	if p.unlink != nil {
		if err := p.unlink(ctx, tx); err != nil {
			return err
		}
	}
	if p.key == nil {
		return nil
	}
	return tx.Delete(ctx, p.key)
}

// anyRecord reports whether the collection holds at least one record.
func anyRecord(ctx context.Context, tx dal.ReadTransaction, ref dal.CollectionRef) (bool, error) {
	query := dal.NewQueryBuilder(dal.From(ref)).Limit(1).SelectKeysOnly(reflect.String)
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	return len(records) > 0, err
}
