// Copyright 2026 Sneat.co
package facade4amastage

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// my_guest_stage: the guest reads whether they are on stage now (N7).
func TestMyGuestStageByCode(t *testing.T) {
	e := newStageEnv(t)
	ctx := t.Context()
	a, err := e.f.MyGuestStageByCode(ctx, guestUser, e.code)
	require.NoError(t, err)
	require.Equal(t, &MyGuestStageAnswer{OnStage: false}, a)
	// the host put them on stage
	_, err = e.set(true, 3)
	require.NoError(t, err)
	a, err = e.f.MyGuestStageByCode(ctx, guestUser, e.code)
	require.NoError(t, err)
	require.True(t, a.OnStage)
	// and took them off again
	_, err = e.set(false, 4)
	require.NoError(t, err)
	a, err = e.f.MyGuestStageByCode(ctx, guestUser, e.code)
	require.NoError(t, err)
	require.False(t, a.OnStage)
	// no room yet: not on stage
	e.stage.readErr = ErrRoomUnavailable
	a, err = e.f.MyGuestStageByCode(ctx, guestUser, e.code)
	require.NoError(t, err)
	require.False(t, a.OnStage)
}

func TestMyGuestStageRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		caller Caller
		code   string
		setup  func(*stageEnv)
		want   error
	}{
		"unauthenticated": {caller: Caller{}, want: ErrUnauthenticated},
		"bad caller":      {caller: Caller{UserID: "bad id"}, want: ErrBadRequest},
		"bad code":        {code: "!", want: ErrBadRequest},
		"no turns port":   {setup: func(e *stageEnv) { e.f.callInTurns = nil }, want: ErrCallInUnavailable},
		"no access port":  {setup: func(e *stageEnv) { e.f.callInEntitlements = nil }, want: ErrCallInUnavailable},
		"unknown show":    {code: "zzzzzz", want: ErrShowNotFound},
		"not a guest":     {caller: hostUser, want: ErrForbidden},
		"removed":         {setup: func(e *stageEnv) { delete(e.access.of, guestUser.UserID) }, want: ErrForbidden},
		"access fault":    {setup: func(e *stageEnv) { e.access.errs[guestUser.UserID] = errFault }, want: errFault},
		"stage fault":     {setup: func(e *stageEnv) { e.stage.readErr = errFault }, want: errFault},
	} {
		t.Run(name, func(t *testing.T) {
			e := newStageEnv(t)
			if tc.setup != nil {
				tc.setup(e)
			}
			caller := guestUser
			if tc.caller.UserID != "" || name == "unauthenticated" {
				caller = tc.caller
			}
			code := e.code
			if tc.code != "" {
				code = tc.code
			}
			a, err := e.f.MyGuestStageByCode(t.Context(), caller, code)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, a)
		})
	}
}
