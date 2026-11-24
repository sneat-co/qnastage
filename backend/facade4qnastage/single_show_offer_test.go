package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/stretchr/testify/require"
)

type singleTierEvidence struct {
	tier string
	err  error
}

func (e singleTierEvidence) AudienceTier(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) (string, error) {
	return e.tier, e.err
}

func TestSingleShowOfferForOrganizer(t *testing.T) {
	v := newPaidPlan(t)
	before := raw(t, v.db, dal4qnastage.NewShowKey(v.show))
	for tier := range 6 {
		selected := fmt.Sprint(tier)
		got, err := v.f.QuoteSingleShow(t.Context(), organiser, testReq, selected, singleTierEvidence{tier: selected})
		require.NoError(t, err)
		require.Equal(t, SingleShowOffer{
			Show: v.show, PayerUserID: organiser.UserID, ProductKey: "show:" + string(v.show.SpaceID) + ":" + v.show.ShowID + ":pay",
			Tier: selected, Currency: "EUR", PriceCents: 1900 + tier*1000, ScheduledStart: friStart.UTC(),
		}, got)
	}
	require.Equal(t, before, raw(t, v.db, dal4qnastage.NewShowKey(v.show)))
}

func TestSingleShowPreparationRequiresTheVerifiedTier(t *testing.T) {
	v := newPaidPlan(t)
	evidence := singleTierEvidence{tier: "2"}
	offer, err := v.f.QuoteSingleShow(t.Context(), organiser, testReq, "", evidence)
	require.NoError(t, err)
	require.Equal(t, "2", offer.Tier)
	require.Equal(t, 3900, offer.PriceCents)
	require.NoError(t, v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := v.f.SingleShowOfferTx(ctx, tx, organiser, testReq, "", evidence)
		require.ErrorIs(t, err, ErrBadRequest)
		_, err = v.f.SingleShowOfferTx(ctx, tx, organiser, testReq, "0", evidence)
		require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
		return nil
	}))
}

func TestSingleShowOfferRefusals(t *testing.T) {
	failure := errors.New("tier lookup unavailable")
	for _, name := range []string{"actor", "removed organizer", "unbound membership", "missing", "tier", "mismatch", "authority", "tier error", "invalid evidence tier", "founder", "calendar", "wrong entry", "cancelled entry", "past", "text", "closed", "charged", "covered", "refund"} {
		t.Run(name, func(t *testing.T) {
			v := newPaidPlan(t)
			req, user, selected := testReq, organiser, "0"
			var evidence ShowAudienceTier = singleTierEvidence{tier: "0"}
			var want error
			switch name {
			case "actor":
				user = Caller{}
				want = ErrShowNotFound
			case "removed organizer":
				v.f.roomMemberAccess = memberReadFunc(func(_ context.Context, session dal.ReadSession, _ dal4qnastage.ShowRef, _ string) (RoomMemberAccess, error) {
					_, actualTransaction := session.(dal.ReadwriteTransaction)
					require.True(t, actualTransaction)
					return RoomMemberAccess{}, nil
				})
				want = ErrShowNotFound
			case "unbound membership":
				v.f.roomMemberAccess = nil
				want = ErrVideoNotAvailable
			case "missing":
				req.ShowID = "sh_aaaaaaaaaaaaaaaaaaaa"
				want = ErrShowNotFound
			case "tier":
				selected = "-1"
				want = ErrBadRequest
			case "mismatch":
				selected = "1"
				want = showpurchase.ErrPurchaseQuoteChanged
			case "invalid evidence tier":
				evidence = singleTierEvidence{tier: "6"}
				want = showpurchase.ErrAudienceUnverified
			case "authority":
				evidence = nil
				want = ErrVideoNotAvailable
			case "tier error":
				evidence = singleTierEvidence{err: failure}
				want = failure
			case "founder":
				v.f.unpaidVideoSpaces = append(v.f.unpaidVideoSpaces, v.show.SpaceID)
				want = ErrVideoNotAvailable
			case "calendar":
				v.f.showEntries = briefPort{}
				want = ErrShowEntryNotFound
			case "wrong entry":
				v.f.showEntries = briefPort{brief: &calendariusmodels.HappeningBrief{ID: "foreign", Start: friStart}}
				want = ErrCalendarUnavailable
			case "cancelled entry":
				v.f.showEntries = briefPort{brief: &calendariusmodels.HappeningBrief{ID: v.show.ShowID, Start: friStart, Canceled: true}}
				want = ErrInvalidState
			case "past":
				v.clock.t = friStart
				want = ErrStartPassed
			default:
				s := v.readShow()
				switch name {
				case "text":
					s.Level.Kind = dbo4qnastage.LevelText
				case "closed":
					s.State = dbo4qnastage.ShowStateCancelled
				case "charged":
					s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_other"}
				case "covered":
					s.PurchaseID = "in_existing"
				case "refund":
					s.Refund = &dbo4qnastage.ShowRefund{}
				}
				v.setRecord(dal4qnastage.NewShowKey(v.show), s)
				want = ErrInvalidState
			}
			got, err := v.f.QuoteSingleShow(t.Context(), user, req, selected, evidence)
			require.Equal(t, SingleShowOffer{}, got)
			require.ErrorIs(t, err, want)
		})
	}
}
