package facade4qnastage

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestE3OfferLimitsAndCaps(t *testing.T) {
	require.Equal(t, 3, MaxDailyParticipantsForOffer(showpurchase.OfferSoloV1, false))
	require.Equal(t, 6, MaxDailyParticipantsForOffer(showpurchase.OfferStudioV1, false))
	require.Equal(t, DemoMaxRoomConnections, MaxDailyParticipantsForOffer(showpurchase.OfferStudioV1, true))
	require.Equal(t, 0, MaxDailyParticipantsForOffer("", false))

	require.Equal(t, 0, MaxViewersForOffer(showpurchase.OfferSoloV1, false))
	require.Equal(t, 0, MaxViewersForOffer(showpurchase.OfferStudioV1, false))
	require.Equal(t, DemoMaxViewers, MaxViewersForOffer(showpurchase.OfferSoloV1, true))
	require.Equal(t, MaxViewers, MaxViewersForOffer("", false))
}

func TestVersionedShowRejectsUnbilledInRoomViewers(t *testing.T) {
	ctx := t.Context()
	db, _, p, _ := staffSeed(t)
	f := NewFacade(db, Options{StaffGrants: p, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()})
	show := testShow
	s := &dbo4qnastage.ShowDbo{
		Level:      &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo},
		PurchaseID: "pur_studio",
	}
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewPurchaseKey(testShow.SpaceID, "pur_studio"), &dbo4qnastage.PurchaseDbo{
			OfferVersion: showpurchase.OfferStudioV1,
		}))
	})
	require.NoError(t, err)

	err = db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f.checkStaffCaps(ctx, tx, show, s, StaffGrantRequest{
			Role:      ParticipantRoleViewer,
			ContactID: "viewer1",
		})
	})
	require.Equal(t, staffGrantRefusal{ErrVersionedViewerLimit}, err)

	// showOfferVersion missing purchase returns "" cleanly.
	missingShow := &dbo4qnastage.ShowDbo{PurchaseID: "pur_missing"}
	require.Empty(t, showOfferVersion(ctx, db, show, missingShow))

	// ReadRoomSchedule uses Studio/Solo cap when non-demo show carries PurchaseDbo.OfferVersion.
	v := newVideoEnv(t)
	err = v.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		sRec := record.NewRecordWithData(dal4qnastage.NewShowKey(v.show), &dbo4qnastage.ShowDbo{})
		if err := tx.Get(ctx, sRec); err != nil {
			return err
		}
		sd := sRec.Data().(*dbo4qnastage.ShowDbo)
		sd.PurchaseID = "pur_solo_sched"
		if err := tx.Set(ctx, sRec); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewPurchaseKey(v.show.SpaceID, "pur_solo_sched"), &dbo4qnastage.PurchaseDbo{
			OfferVersion: showpurchase.OfferSoloV1,
		}))
	})
	require.NoError(t, err)
	sched, err := ReadRoomSchedule(ctx, v.db, v.show, &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}})
	require.NoError(t, err)
	require.Equal(t, SoloMaxDailyParticipants, sched.MaxConnections)
}
