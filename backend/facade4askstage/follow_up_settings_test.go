// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

func TestPlanningFollowUpControlsArePrivateAndPersistThanks(t *testing.T) {
	db, f, _, code := hostBroadcastEnv(t)
	ctx := t.Context()
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: code, State: dbo4askstage.ShowStatePlanning, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, uid string) (RoomMemberAccess, error) {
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
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Nil(t, status)
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrShowNotFound)
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: code}))
	status, err = f.FollowUpStatusByCode(ctx, organiser, code)
	require.NoError(t, err)
	require.Equal(t, DefaultThankYouMessage, status.ThankYouMessage)
}

func TestFollowUpThanksValidationAndPermissions(t *testing.T) {
	db, f, _, code := hostBroadcastEnv(t)
	ctx := t.Context()
	req := FollowUpThanksRequest{Code: code, Message: "Thanks"}
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, Caller{}, req), ErrUnauthenticated)
	for _, invalid := range []FollowUpThanksRequest{{Code: "/"}, {Code: code, Message: strings.Repeat("é", 301)}, {Code: code, Message: "a\x00b"}} {
		require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, invalid), ErrBadRequest)
	}
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: code, Message: strings.Repeat("é", 300)}))
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, FollowUpThanksRequest{Code: "cccccc"}), ErrShowNotFound)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, nil
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, viewer1, req), ErrForbidden)
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "guest-host", Roles: []string{ParticipantRoleHost}}, nil
	})
	require.NoError(t, f.SetFollowUpThanks(ctx, organiser, req))
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: code, State: dbo4askstage.ShowStateEnded, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidState)
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: code, State: dbo4askstage.ShowStatePlanning})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidState)
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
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
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, fault
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), fault)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true}, nil
	})
	require.ErrorIs(t, f.SetFollowUpThanks(ctx, organiser, req), ErrInvalidRoomMemberAccess)
	f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil
	})
	f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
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
		{"same video show", code, dbo4askstage.LevelVideo, nil},
		{"code changed", "cccccc", dbo4askstage.LevelVideo, ErrShowNotFound},
		{"text only", code, dbo4askstage.LevelText, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: tc.code, Level: &dbo4askstage.ShowLevel{Kind: tc.level}})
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
