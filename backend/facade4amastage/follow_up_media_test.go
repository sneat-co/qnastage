// Copyright 2026 Sneat.co
package facade4amastage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/stretchr/testify/require"
)

const privateRoomID = "0123456789abcdef0123456789abcdef"
const privateShowCode = "bbbbbb"
const privateDevice = "device0123456789"

type mediaDispatchProbe struct {
	enter func(int) (RoomPass, error)
	leave func(int) error
}

func (m mediaDispatchProbe) EnterFollowUp(_ context.Context, _ dal4amastage.ShowRef, _, _, _ string, visit int) (RoomPass, error) {
	return m.enter(visit)
}
func (m mediaDispatchProbe) LeaveFollowUp(_ context.Context, _ dal4amastage.ShowRef, _, _ string, visit int) error {
	return m.leave(visit)
}

type privateMediaEnv struct {
	*env
	room  dbo4amastage.FollowUpRoom
	staff RoomMemberAccess
	turns *turnFake
	media *mediaDispatchProbe
}

func newPrivateMediaEnv(t *testing.T) *privateMediaEnv {
	t.Helper()
	e := newEnv(t)
	e.claim(privateShowCode, string(testShow.SpaceID)+"/"+testShow.ShowID)
	putShow(t, e.db, testShow, &dbo4amastage.ShowDbo{Code: privateShowCode, State: dbo4amastage.ShowStateLive, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
	x := &privateMediaEnv{env: e, staff: RoomMemberAccess{Member: true, ContactID: "staffContact", Roles: []string{ParticipantRoleFollowUpper}}, turns: &turnFake{p: &promptFake{}}, media: &mediaDispatchProbe{
		enter: func(int) (RoomPass, error) { return RoomPass{Outcome: RoomPending}, nil },
		leave: func(int) error { return nil },
	}}
	x.room = dbo4amastage.FollowUpRoom{Name: "Thank-you", Open: true, OpenedAt: e.clock.now(), Members: map[string]dbo4amastage.FollowUpMember{viewer1.UserID: {SourceBlockedSince: e.clock.now()}}}
	x.saveRoom()
	x.place(viewer1.UserID, 1)
	e.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, u string) (RoomMemberAccess, error) {
		if u == modUser.UserID {
			return x.staff, nil
		}
		return RoomMemberAccess{}, nil
	})
	e.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{}, nil
	})
	e.f.callInEntitlements = &entitlementFake{skipHostLookup: true}
	e.f.followUpMedia = x.media
	e.f.callInTurns = x.turns
	return x
}
func (x *privateMediaEnv) saveRoom() {
	x.t.Helper()
	x.setRecord(dal4amastage.NewFollowUpKey(testShow, privateRoomID), &x.room)
}
func (x *privateMediaEnv) place(uid string, v int) {
	x.t.Helper()
	x.setRecord(dal4amastage.NewPersonKey(testShow, uid), &dbo4amastage.PersonDbo{FollowUpRoomID: privateRoomID, FollowUpRevision: v})
}
func (x *privateMediaEnv) enter(c Caller, v int, device string) (RoomPass, error) {
	return x.f.EnterFollowUpByCode(x.t.Context(), c, FollowUpEnterRequest{Code: privateShowCode, RoomID: privateRoomID, DeviceID: device, PlacementVersion: &v})
}
func (x *privateMediaEnv) leave(c Caller, v int) error {
	return x.f.LeaveFollowUpByCode(x.t.Context(), c, FollowUpLeaveRequest{Code: privateShowCode, RoomID: privateRoomID, PlacementVersion: &v})
}
func (x *privateMediaEnv) read(fn func(context.Context, dal.ReadSession) error) error {
	return x.f.db.RunReadonlyTransaction(x.t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error { return fn(ctx, tx) })
}

func TestPrivateMediaScopeAndExpiry(t *testing.T) {
	x := newPrivateMediaEnv(t)
	ctx := t.Context()
	_, err := x.f.FollowUpSchedule(ctx, nil, testShow, privateRoomID)
	require.ErrorIs(t, err, ErrBadRequest)
	_, _, _, err = x.f.FollowUpFence(ctx, nil, testShow, privateRoomID, viewer1.UserID)
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = x.f.FollowUpAccess(ctx, nil, testShow, privateRoomID, viewer1.UserID)
	require.ErrorIs(t, err, ErrBadRequest)
	schedule := func() (v RoomSchedule, err error) {
		err = x.read(func(ctx context.Context, tx dal.ReadSession) error {
			v, err = x.f.FollowUpSchedule(ctx, tx, testShow, privateRoomID)
			return err
		})
		return
	}
	access := func(uid string) (v RoomEntryDecision, err error) {
		err = x.read(func(ctx context.Context, tx dal.ReadSession) error {
			v, err = x.f.FollowUpAccess(ctx, tx, testShow, privateRoomID, uid)
			return err
		})
		return
	}
	fence := func(uid string) (src, priv time.Time, rev int, err error) {
		err = x.read(func(ctx context.Context, tx dal.ReadSession) error {
			src, priv, rev, err = x.f.FollowUpFence(ctx, tx, testShow, privateRoomID, uid)
			return err
		})
		return
	}
	sch, err := schedule()
	require.NoError(t, err)
	require.Equal(t, privateRoomID, sch.OccurrenceRevision)
	require.False(t, sch.Cancelled)
	src, priv, rev, err := fence(viewer1.UserID)
	require.NoError(t, err)
	require.Equal(t, x.room.OpenedAt, src)
	require.True(t, priv.IsZero())
	require.Equal(t, 1, rev)
	_, _, _, err = fence(viewer2.UserID)
	require.ErrorIs(t, err, ErrForbidden)
	outsider, err := access(viewer2.UserID)
	require.NoError(t, err)
	require.False(t, outsider.Allowed)
	x.clock.t = sch.EndsAt.Add(-time.Second)
	a, err := access(viewer1.UserID)
	require.NoError(t, err)
	require.True(t, a.Allowed)
	require.Equal(t, RoomKindSpeaker, a.Kind)
	require.Equal(t, sch.EndsAt, a.ValidUntil)
	x.clock.t = sch.EndsAt
	a, err = access(viewer1.UserID)
	require.NoError(t, err)
	require.False(t, a.Allowed)
	_, err = x.enter(modUser, 0, privateDevice)
	require.ErrorIs(t, err, ErrInvalidState)
	x.clock.t = sch.StartsAt
	x.f.callInEntitlements = nil
	_, err = access(viewer1.UserID)
	require.ErrorIs(t, err, ErrCalendarUnavailable)
	x.f.callInEntitlements = &entitlementFake{readErr: errFault}
	_, err = access(viewer1.UserID)
	require.ErrorIs(t, err, errFault)
	x.f.callInEntitlements = &entitlementFake{skipHostLookup: true, noContact: true}
	a, err = access(viewer1.UserID)
	require.NoError(t, err)
	require.False(t, a.Allowed)
	x.room.Members[modUser.UserID] = dbo4amastage.FollowUpMember{Staff: true, SourceBlockedSince: x.clock.now()}
	x.saveRoom()
	x.place(modUser.UserID, 7)
	a, err = access(modUser.UserID)
	require.NoError(t, err)
	require.True(t, a.Allowed)
	require.Equal(t, RoomKindOrganizer, a.Kind)
	x.staff.Roles = nil
	a, err = access(modUser.UserID)
	require.NoError(t, err)
	require.False(t, a.Allowed)
	x.f.roomStaffAccess = nil
	_, err = access(modUser.UserID)
	require.ErrorIs(t, err, ErrRoomUnavailable)
	delete(x.room.Members, viewer1.UserID)
	x.saveRoom()
	_, _, _, err = fence(viewer1.UserID)
	require.ErrorIs(t, err, ErrForbidden)
	x.room.OpenedAt = time.Time{}
	x.saveRoom()
	_, err = schedule()
	require.ErrorIs(t, err, ErrInvalidState)
	x.delete(dal4amastage.NewFollowUpKey(testShow, privateRoomID))
	_, err = schedule()
	require.ErrorIs(t, err, ErrShowNotFound)
}

func TestPrivateMediaFirstStaffAdmissionAndRefusals(t *testing.T) {
	cases := []struct {
		name   string
		change func(*privateMediaEnv)
		want   error
	}{
		{"signed out", nil, ErrUnauthenticated},
		{"missing media", func(x *privateMediaEnv) { x.f.followUpMedia = nil }, ErrRoomUnavailable},
		{"unknown show", func(x *privateMediaEnv) { x.retire(privateShowCode) }, ErrShowNotFound},
		{"show not live", func(x *privateMediaEnv) { x.setState(testShow, dbo4amastage.ShowStateScheduled) }, ErrInvalidState},
		{"missing reciprocal roles", func(x *privateMediaEnv) { x.f.roomMemberAccess = nil }, ErrRoomUnavailable},
		{"role revoked", func(x *privateMediaEnv) { x.staff.Roles = nil }, ErrForbidden},
		{"another placement", func(x *privateMediaEnv) {
			x.setRecord(dal4amastage.NewPersonKey(testShow, modUser.UserID), &dbo4amastage.PersonDbo{FollowUpRoomID: "other"})
		}, ErrInvalidState},
		{"unreadable stage", func(x *privateMediaEnv) { x.turns.p.readErr = errFault }, errFault},
		{"still on air", func(x *privateMediaEnv) { x.turns.onAir = []string{modUser.UserID} }, ErrInvalidState},
		{"closed room", func(x *privateMediaEnv) { x.room.Open = false; x.saveRoom() }, ErrInvalidState},
		{"missing membership map", func(x *privateMediaEnv) { x.room.Members = nil; x.saveRoom() }, ErrInvalidState},
		{"full room", func(x *privateMediaEnv) {
			x.room.Transfers = make(map[string]string)
			for i := 1; i < maxFollowUpEntries; i++ {
				x.room.Transfers[fmt.Sprint(i)] = "used"
			}
			x.saveRoom()
		}, ErrInvalidState},
		{"malformed provider response", func(x *privateMediaEnv) { x.media.enter = func(int) (RoomPass, error) { return RoomPass{}, nil } }, ErrRoomUnavailable},
		{"provider unavailable", func(x *privateMediaEnv) { x.media.enter = func(int) (RoomPass, error) { return RoomPass{}, errFault } }, errFault},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x := newPrivateMediaEnv(t)
			c := modUser
			if tc.change != nil {
				tc.change(x)
			} else {
				c = Caller{}
			}
			_, err := x.enter(c, 0, privateDevice)
			require.ErrorIs(t, err, tc.want)
		})
	}
	x := newPrivateMediaEnv(t)
	_, err := x.enter(modUser, -1, privateDevice)
	require.ErrorIs(t, err, ErrBadRequest)
	require.ErrorIs(t, x.leave(Caller{}, 0), ErrUnauthenticated)
	require.ErrorIs(t, x.leave(modUser, -1), ErrBadRequest)
	require.NoError(t, x.leave(modUser, 0))
	x.f.followUpMedia = nil
	require.NoError(t, x.leave(modUser, 0), "an already absent visit is idempotent even during an outage")
	x.f.followUpMedia = x.media
	x.retire(privateShowCode)
	x.f.codes = newCodeMemory()
	require.ErrorIs(t, x.leave(modUser, 0), ErrShowNotFound)
}

func TestPrivateMediaLeaveRechecksExactVisitAfterProvider(t *testing.T) {
	for _, outcome := range []string{"provider failed", "same room revisited", "already completed", "fence replaced", "room missing", "normal"} {
		t.Run(outcome, func(t *testing.T) {
			x := newPrivateMediaEnv(t)
			x.media.leave = func(visit int) error {
				require.Equal(t, 1, visit)
				require.NoError(t, x.read(func(ctx context.Context, tx dal.ReadSession) error {
					src, priv, rev, err := x.f.FollowUpFence(ctx, tx, testShow, privateRoomID, viewer1.UserID)
					require.NoError(t, err)
					require.False(t, src.IsZero())
					require.False(t, priv.IsZero())
					require.Equal(t, visit, rev)
					return nil
				}))
				switch outcome {
				case "provider failed":
					return errFault
				case "same room revisited":
					x.place(viewer1.UserID, 3)
				case "already completed":
					x.setRecord(dal4amastage.NewPersonKey(testShow, viewer1.UserID), &dbo4amastage.PersonDbo{FollowUpRevision: 2})
				case "room missing":
					x.delete(dal4amastage.NewFollowUpKey(testShow, privateRoomID))
				case "fence replaced":
					x.room.Members[viewer1.UserID] = dbo4amastage.FollowUpMember{SourceBlockedSince: x.clock.now(), PrivateBlockedSince: x.clock.now().Add(time.Second)}
					x.saveRoom()
				}
				return nil
			}
			err := x.leave(viewer1, 1)
			switch outcome {
			case "provider failed":
				require.ErrorIs(t, err, errFault)
				require.Equal(t, 1, x.person(viewer1.UserID).FollowUpRevision)
				x.media.leave = func(int) error { return nil }
				require.NoError(t, x.leave(viewer1, 1))
			case "same room revisited":
				require.ErrorIs(t, err, ErrStale)
				require.Equal(t, 3, x.person(viewer1.UserID).FollowUpRevision)
			case "room missing", "fence replaced":
				require.ErrorIs(t, err, ErrStale)
				require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
			default:
				require.NoError(t, err)
				require.Equal(t, 2, x.person(viewer1.UserID).FollowUpRevision)
			}
		})
	}
}

func TestPrivateMediaInterleavedProviderDispatchUsesOriginalPlacement(t *testing.T) {
	x := newPrivateMediaEnv(t)
	firstDispatched := make(chan struct{})
	finishFirst := make(chan struct{})
	firstResult := make(chan error, 1)
	x.media.enter = func(visit int) (RoomPass, error) {
		switch visit {
		case 1:
			close(firstDispatched)
			select {
			case <-finishFirst:
			case <-t.Context().Done():
				return RoomPass{}, t.Context().Err()
			}
			// The host's media authority rejects the old grant after physical exclusion.
			err := x.read(func(ctx context.Context, tx dal.ReadSession) error {
				_, _, current, err := x.f.FollowUpFence(ctx, tx, testShow, privateRoomID, modUser.UserID)
				if err == nil && current != visit {
					return ErrStale
				}
				return err
			})
			if err != nil {
				return RoomPass{}, err
			}
		case 3:
		default:
			return RoomPass{}, fmt.Errorf("unexpected committed visit %d", visit)
		}
		return RoomPass{Outcome: RoomPending}, nil
	}
	go func() { _, err := x.enter(modUser, 0, privateDevice); firstResult <- err }()
	select {
	case <-firstDispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("first admission never reached provider")
	}
	releaseFirst := func() {
		select {
		case <-finishFirst:
		default:
			close(finishFirst)
		}
	}
	t.Cleanup(releaseFirst)
	require.NoError(t, x.leave(modUser, 1))
	_, err := x.enter(modUser, 2, "newdevice01234567")
	require.NoError(t, err)
	releaseFirst()
	select {
	case result := <-firstResult:
		require.ErrorIs(t, result, ErrStale)
	case <-time.After(3 * time.Second):
		t.Fatal("stale provider admission did not finish")
	}
	require.Equal(t, 3, x.person(modUser.UserID).FollowUpRevision)
	_, err = x.enter(modUser, 0, privateDevice)
	require.ErrorIs(t, err, ErrStale)
	_, err = x.enter(modUser, 2, "wrongdevice123456")
	require.ErrorIs(t, err, ErrStale)
	_, err = x.enter(modUser, 2, "newdevice01234567")
	require.NoError(t, err)
	require.ErrorIs(t, x.leave(modUser, 1), ErrStale)
}
func TestPrivateMediaBrokenMembershipDoesNotCallProvider(t *testing.T) {
	x := newPrivateMediaEnv(t)
	x.media.enter = func(int) (RoomPass, error) { t.Fatal("untrusted placement reached provider"); return RoomPass{}, nil }
	x.media.leave = func(int) error { t.Fatal("untrusted placement reached provider"); return nil }
	delete(x.room.Members, viewer1.UserID)
	x.saveRoom()
	_, err := x.enter(viewer1, 1, privateDevice)
	require.ErrorIs(t, err, ErrForbidden)
	require.ErrorIs(t, x.leave(viewer1, 1), ErrInvalidState)
	x.delete(dal4amastage.NewFollowUpKey(testShow, privateRoomID))
	_, err = x.enter(viewer1, 0, privateDevice)
	require.ErrorIs(t, err, ErrStale)
}
func TestPrivateMediaStorageFailuresAreRetryableAndKeepOriginalBinding(t *testing.T) {
	ops := map[string]func(*privateMediaEnv) error{
		"schedule": func(x *privateMediaEnv) error {
			return x.read(func(ctx context.Context, tx dal.ReadSession) error {
				_, err := x.f.FollowUpSchedule(ctx, tx, testShow, privateRoomID)
				return err
			})
		},
		"fence": func(x *privateMediaEnv) error {
			return x.read(func(ctx context.Context, tx dal.ReadSession) error {
				_, _, _, err := x.f.FollowUpFence(ctx, tx, testShow, privateRoomID, viewer1.UserID)
				return err
			})
		},
		"access": func(x *privateMediaEnv) error {
			return x.read(func(ctx context.Context, tx dal.ReadSession) error {
				_, err := x.f.FollowUpAccess(ctx, tx, testShow, privateRoomID, viewer1.UserID)
				return err
			})
		},
		"first staff entry":        func(x *privateMediaEnv) error { _, err := x.enter(modUser, 0, privateDevice); return err },
		"caller admission":         func(x *privateMediaEnv) error { _, err := x.enter(viewer1, 1, privateDevice); return err },
		"recover same staff claim": func(x *privateMediaEnv) error { _, err := x.enter(modUser, 0, privateDevice); return err },
		"release caller":           func(x *privateMediaEnv) error { return x.leave(viewer1, 1) },
	}
	for name, step := range ops {
		t.Run(name, func(t *testing.T) {
			for n := 1; ; n++ {
				x := newPrivateMediaEnv(t)
				if name == "recover same staff claim" {
					_, err := x.enter(modUser, 0, privateDevice)
					require.NoError(t, err)
				}
				fault := &faultyDB{inner: x.db, failAt: n}
				x.f.db = fault
				err := step(x)
				if fault.ops < n {
					require.NoError(t, err)
					require.Greater(t, fault.ops, 0)
					break
				}
				require.ErrorIs(t, err, errFault, "failed read/write %d", n)
				require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
				require.Equal(t, 1, x.person(viewer1.UserID).FollowUpRevision)
				x.f.db = x.db
				require.NoError(t, step(x), "retry at original placement after fault %d", n)
			}
		})
	}
}

func TestPrivateMediaExpiredVisitCanStillCompletePhysicalDeparture(t *testing.T) {
	x := newPrivateMediaEnv(t)
	_, err := x.enter(modUser, 0, privateDevice)
	require.NoError(t, err)
	x.clock.t = followUpDeadline(&x.room)
	x.staff.Roles = nil
	_, err = x.enter(modUser, 1, privateDevice)
	require.ErrorIs(t, err, ErrForbidden)
	var releases []int
	x.media.leave = func(v int) error { releases = append(releases, v); return nil }
	require.NoError(t, x.leave(modUser, 1))
	require.NoError(t, x.leave(modUser, 1))
	require.Equal(t, []int{1}, releases)
	require.Empty(t, x.person(modUser.UserID).FollowUpRoomID)
	require.Equal(t, 2, x.person(modUser.UserID).FollowUpRevision)
	require.Equal(t, privateRoomID, x.person(viewer1.UserID).FollowUpRoomID)
}
