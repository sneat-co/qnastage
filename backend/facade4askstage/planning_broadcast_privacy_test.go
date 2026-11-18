// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

type privateConsentStore struct {
	grants                        map[string]BroadcastConsentSnapshot
	readErr, prepareErr, applyErr error
	writes                        int
}

func (p *privateConsentStore) ReadOwnConsent(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, uid string) (BroadcastConsentSnapshot, error) {
	return p.grants[uid], p.readErr
}

func (p *privateConsentStore) PrepareSelfWithdrawal(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, uid string) (BroadcastWithdrawalWrite, error) {
	v := p.grants[uid]
	if v.Present {
		v.Answer = "withdrawn"
	}
	return BroadcastWithdrawalWrite{Saved: v, Apply: func(context.Context) error {
		if p.applyErr != nil {
			return p.applyErr
		}
		if v.Present {
			p.grants[uid] = v
			p.writes++
		}
		return nil
	}}, p.prepareErr
}

func TestPlanningBroadcastRefusesUntilPublished(t *testing.T) {
	db, f, room, code := hostBroadcastEnv(t)
	r := hostRequest(t, f, code)
	for _, state := range []string{dbo4askstage.ShowStatePlanning, dbo4askstage.ShowStateEnded, dbo4askstage.ShowStateCancelled, dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive} {
		putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: code, State: state, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
		status, err := f.HostBroadcastStatusByCode(t.Context(), organiser, code)
		switch state {
		case dbo4askstage.ShowStatePlanning:
			require.ErrorIs(t, err, ErrShowNotFound)
			require.Nil(t, status)
			for _, actor := range []Caller{organiser, viewer1} {
				for _, target := range []string{code, "cccccc"} {
					r.Code = target
					answer, err := f.HostBroadcastEnterByCode(t.Context(), actor, r)
					require.Nil(t, answer)
					require.ErrorIs(t, err, ErrShowNotFound)
				}
			}
			require.Zero(t, room.prepared)
		case dbo4askstage.ShowStateEnded, dbo4askstage.ShowStateCancelled:
			require.ErrorIs(t, err, ErrInvalidState)
			require.Nil(t, status)
		default:
			require.NoError(t, err)
			require.NotEmpty(t, status.Token)
		}
	}
}

func TestPlanningPersonalConsentUnknownAbsentAndRetained(t *testing.T) {
	db, f, _, req := staffSeed(t)
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: req.Code, State: dbo4askstage.ShowStatePlanning})
	consent := withdrawnFixture().snapshot
	consent.Answer = "yes"
	p := &privateConsentStore{grants: map[string]BroadcastConsentSnapshot{viewer1.UserID: consent}}
	f.broadcastWithdrawal = p
	for _, target := range []string{"cccccc", req.Code} {
		status, err := f.MyBroadcastConsentByCode(t.Context(), viewer2, target)
		require.Nil(t, status)
		require.ErrorIs(t, err, ErrShowNotFound)
		result, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer2, target)
		require.Nil(t, result)
		require.ErrorIs(t, err, ErrShowNotFound)
	}
	require.Zero(t, p.writes)
	status, err := f.MyBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "yes", status.Consent)
	p.prepareErr = errors.New("withdrawal temporarily offline")
	res, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer2, req.Code)
	require.Nil(t, res)
	require.ErrorIs(t, err, ErrShowNotFound)
	res, err = f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.Nil(t, res)
	require.ErrorAs(t, err, new(broadcastWithdrawalUnavailable))
	p.readErr = errors.New("status offline")
	status, err = f.MyBroadcastConsentByCode(t.Context(), viewer2, req.Code)
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Nil(t, status)
	res, err = f.WithdrawBroadcastConsentByCode(t.Context(), viewer2, req.Code)
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Nil(t, res)
	p.prepareErr = nil
	p.applyErr = errors.New("write failed")
	res, err = f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.Nil(t, res)
	require.ErrorAs(t, err, new(broadcastWithdrawalUnavailable))
	require.Equal(t, "yes", p.grants[viewer1.UserID].Answer)
	p.applyErr = nil
	res, err = f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", res.Consent)
	p.readErr = nil
	status, err = f.MyBroadcastConsentByCode(t.Context(), viewer1, req.Code)
	require.NoError(t, err)
	require.Equal(t, "withdrawn", status.Consent)
	require.Len(t, p.grants, 1)
}

func TestPublishedPersonalConsentStillReturnsAbsent(t *testing.T) {
	db, f, _, req := staffSeed(t)
	f.broadcastWithdrawal = &privateConsentStore{}
	for _, state := range []string{dbo4askstage.ShowStateScheduled, dbo4askstage.ShowStateLive, dbo4askstage.ShowStateCancelled, dbo4askstage.ShowStateEnded} {
		putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: req.Code, State: state})
		status, err := f.MyBroadcastConsentByCode(t.Context(), viewer1, req.Code)
		require.NoError(t, err)
		require.Equal(t, "absent", status.Consent)
		result, err := f.WithdrawBroadcastConsentByCode(t.Context(), viewer1, req.Code)
		require.NoError(t, err)
		require.Equal(t, "absent", result.Consent)
	}
}
