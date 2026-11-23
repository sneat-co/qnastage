// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/stretchr/testify/require"
)

func TestPlanningFollowUpControlsArePrivateAndPersistThanks(t *testing.T) {
	db, f, _, code := hostBroadcastEnv(t)
	f.followUpMedia = unusedTransferMedia{}
	ctx := t.Context()
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: code, State: dbo4amastage.ShowStatePlanning, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
	f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, uid string) (RoomMemberAccess, error) {
		if uid == organiser.UserID {
			return RoomMemberAccess{Member: true, ContactID: "host", Roles: []string{ParticipantRoleHost}}, nil
		}
		return RoomMemberAccess{Member: true, ContactID: "admin", Admin: true}, nil
	})
	_, err := f.ResolveCode(ctx, code)
	require.ErrorIs(t, err, ErrShowNotFound)
	status, err := f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.True(t, status.CanEditThanks)
	require.False(t, status.CanTransfer)
	require.Equal(t, DefaultThankYouMessage, status.ThankYouMessage)
	message := "Thanks for your question!\nWe'll follow up."
	req := FollowUpThanksRequest{Code: code, Message: "  " + message + "  "}
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, req))
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, req))
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.Equal(t, message, status.ThankYouMessage)
	status, err = f.FollowUpStatusByCode(ctx, viewer1, code)
	require.NoError(t, err)
	require.True(t, status.CanGrantFollowUpper)
	require.False(t, status.CanEditThanks)
	require.Empty(t, status.ThankYouMessage)
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrShowNotFound)
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: code}))
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.Equal(t, DefaultThankYouMessage, status.ThankYouMessage)
}

func TestFollowUpThanksValidationAndPermissions(t *testing.T) {
	db, f, _, code := hostBroadcastEnv(t)
	f.followUpMedia = unusedTransferMedia{}
	ctx := t.Context()
	req := FollowUpThanksRequest{Code: code, Message: "Thanks"}
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, Caller{}, req), ErrUnauthenticated)
	for _, invalid := range []FollowUpThanksRequest{{Code: "/"}, {Code: code, Message: strings.Repeat("é", 301)}, {Code: code, Message: "a\x00b"}} {
		require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, invalid), ErrBadRequest)
	}
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: code, Message: strings.Repeat("é", 300)}))
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: "cccccc"}), ErrShowNotFound)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, nil
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrForbidden)
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "guest-host", Roles: []string{ParticipantRoleHost}}, nil
	})
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, req))
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: code, State: dbo4amastage.ShowStateEnded, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidState)
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: code, State: dbo4amastage.ShowStatePlanning})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidState)
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, nil
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrShowNotFound)
	f.roomStaffAccess = nil
	status, err := f.FollowUpStatusByCode(ctx, viewer1, code)
	require.Nil(t, status)
	require.ErrorIs(t, err, ErrShowNotFound)
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrShowNotFound)
}

func TestFollowUpSettingsRequiresVerifiedRoleReaders(t *testing.T) {
	_, f, _, code := hostBroadcastEnv(t)
	ctx := t.Context()
	req := FollowUpThanksRequest{Code: code, Message: "thanks"}
	fault := errors.New("identity read failed")
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, fault
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), fault)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true}, nil
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidRoomMemberAccess)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, fault
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), fault)
	f.roomStaffAccess = nil
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrRoomUnavailable)
}

// A cached code-to-show reference cannot authorize a transfer after the show
// record was removed, changed its code, or changed to a text-only show.
func TestFollowUpShowRechecksResolvedReference(t *testing.T) {
	db, _, _, code := hostBroadcastEnv(t)
	for _, tc := range []struct {
		name  string
		code  string
		level string
		want  error
	}{
		{"same video show", code, dbo4amastage.LevelVideo, nil},
		{"code changed", "cccccc", dbo4amastage.LevelVideo, ErrShowNotFound},
		{"text only", code, dbo4amastage.LevelText, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: tc.code, Level: &dbo4amastage.ShowLevel{Kind: tc.level}})
			require.NoError(t, db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
				show, err := followUpShow(ctx, tx, testShow, code)
				require.ErrorIs(t, err, tc.want)
				if tc.want == nil {
					require.Equal(t, code, show.Code)
				} else {
					require.Nil(t, show)
				}
				missing := testShow
				missing.ShowID = "removed"
				_, err = followUpShow(ctx, tx, missing, code)
				require.ErrorIs(t, err, ErrShowNotFound)
				return nil
			}))
		})
	}
}

func TestFollowUpGrantCapabilityUsesCurrentCalendarAndMedia(t *testing.T) {
	db, f, _, code := hostBroadcastEnv(t)
	port := f.staffGrants.(*staffFixture)
	ctx := t.Context()
	req := StaffGrantRequest{Code: code, ContactID: "recipient", Role: ParticipantRoleFollowUpper}
	status, err := f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.False(t, status.CanGrantFollowUpper)
	require.False(t, status.CanEditThanks)
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: code}), ErrRoomUnavailable)
	_, err = f.GrantStaffRoleByCode(ctx, organiser, req)
	require.ErrorIs(t, err, ErrRoomUnavailable)
	require.Zero(t, port.applied)
	f.followUpMedia = unusedTransferMedia{}
	for _, actor := range []RoomMemberAccess{
		{Member: true, ContactID: "own", Owner: true}, {Member: true, ContactID: "adm", Admin: true},
		{Member: true, ContactID: "hst", Roles: []string{ParticipantRoleHost}},
		{Member: true, ContactID: "mod", Contributor: true, Roles: []string{ParticipantRoleModerator}},
		{Member: true, ContactID: "team", Roles: []string{ParticipantRoleFollowUpper}},
		{Member: true, ContactID: "guest"},
	} {
		f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
			return actor, nil
		})
		status, err = f.FollowUpStatusByCode(ctx, organiser, code)
		require.NoError(t, err)
		require.Equal(t, actor.Owner || actor.Admin || actor.ContactID == "hst", status.CanGrantFollowUpper, actor)
	}
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "outside", Roles: []string{ParticipantRoleHost}}, nil
	})
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.True(t, status.CanEditThanks)
	require.False(t, status.CanGrantFollowUpper)

	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, ContactID: "own", Owner: true}, nil
	})
	_, err = f.GrantStaffRoleByCode(ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, 1, port.applied)
	port.canceled = true
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.False(t, status.CanGrantFollowUpper)
	port.canceled = false
	port.readErr = errFault
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.False(t, status.CanGrantFollowUpper)
	s := &dbo4amastage.ShowDbo{Code: code, State: dbo4amastage.ShowStatePlanning, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}}
	putShow(t, db, testShow, s)
	_, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.ErrorIs(t, err, ErrShowNotFound)
	port.readErr = nil
	port.exists = false
	_, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.ErrorIs(t, err, ErrShowNotFound)
	s.State = dbo4amastage.ShowStateScheduled
	s.Level = nil
	putShow(t, db, testShow, s)
	_, err = f.GrantStaffRoleByCode(ctx, organiser, req)
	require.ErrorIs(t, err, ErrRoomUnavailable)
	require.Equal(t, 1, port.applied)
}

func TestFollowUpClosingReflectsPersonalAcceptedTurnAndDeparture(t *testing.T) {
	e, _, stage, req := callerPromptEnv(t)
	f := e.f
	f.followUpMedia = unusedTransferMedia{}
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, nil
	})
	check := func(c Caller, on, ended bool) {
		t.Helper()
		status, err := f.FollowUpStatusByCode(t.Context(), c, req.Code)
		require.NoError(t, err)
		require.NotNil(t, status.OwnOnAir)
		require.Equal(t, on, *status.OwnOnAir)
		require.Equal(t, ended, status.CallerTurnEnded)
	}
	_, err := f.PromptCallInByCode(t.Context(), hostUser, req)
	require.NoError(t, err)
	check(viewer1, false, false)
	req.Rev = stage.st.Rev
	_, err = f.AcceptCallInByCode(t.Context(), viewer1, req)
	require.NoError(t, err)
	check(viewer1, true, false)
	check(viewer2, false, false)
	e.clock.tick()
	req.Rev = stage.st.Rev
	_, err = f.LeaveCallInByCode(t.Context(), viewer1, req)
	require.NoError(t, err)
	check(viewer1, false, true)
	f.followUpMedia = nil
	check(viewer1, false, false)
}
