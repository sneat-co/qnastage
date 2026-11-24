// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/stretchr/testify/require"
)

// Transfer only changes placement. An unexpected call into media fails the test.
type unusedTransferMedia struct{ FollowUpMedia }

type transferFixture struct {
	*env
	turns  *turnFake
	grants *entitlementFake
	req    FollowUpTransfer
}

func transferParticipant(uid string) string { return followUpHandle(testShow, "participant", uid) }

func newTransferFixture(t *testing.T) *transferFixture {
	t.Helper()
	e, turns, grants, prompt := acceptedEnv(t)
	e.f.followUpMedia = unusedTransferMedia{}
	e.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, uid string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, Contributor: true, ContactID: "contact-" + uid, Roles: defaultRoles().roles[uid]}, nil
	})
	e.f.roomStaffAccess = staffReadFunc(nil)
	turns.onAir = []string{viewer1.UserID, hostUser.UserID, viewer2.UserID}
	grants.roles[viewer1.UserID] = append(grants.roles[viewer1.UserID], ParticipantRoleModerator)
	return &transferFixture{env: e, turns: turns, grants: grants, req: FollowUpTransfer{Code: prompt.Code, StageVersion: turns.p.st.Rev,
		ParticipantIDs: []string{transferParticipant(viewer2.UserID), transferParticipant(viewer1.UserID)}, NewRoomName: "  Green room  ", RequestID: "transfer-request-01"}}
}

func (x *transferFixture) roomID() string {
	if x.req.RoomID != "" {
		return x.req.RoomID
	}
	return followUpHandle(testShow, "transfer", hostUser.UserID, x.req.RequestID)
}

func (x *transferFixture) roomKey() *record.Key {
	return dal4qnastage.NewFollowUpKey(testShow, x.roomID())
}

func (x *transferFixture) transfer(c Caller) (FollowUpDestination, error) {
	return x.f.TransferFollowUp(x.t.Context(), c, x.req)
}

func (x *transferFixture) existingRoom() *dbo4qnastage.FollowUpRoom {
	x.req.RoomID = strings.Repeat("a", 32)
	x.req.NewRoomName = ""
	return &dbo4qnastage.FollowUpRoom{OpenedAt: x.clock.now(), Open: true, Name: "QA", Members: map[string]dbo4qnastage.FollowUpMember{}, Transfers: map[string]string{}}
}

func TestFollowUpTransferGroupAndReplay(t *testing.T) {
	x := newTransferFixture(t)
	// The invitation for the host remains on the public stage.
	prompt := &CallInRoomPrompt{UserID: hostUser.UserID, PromptID: "host-invitation"}
	x.turns.p.st.Prompt = prompt
	first, err := x.transfer(hostUser)
	require.NoError(t, err)
	require.Equal(t, x.roomID(), first.RoomID)
	room := readRecord[dbo4qnastage.FollowUpRoom](t, x.db, x.roomKey())
	require.True(t, room.Open)
	require.Equal(t, "Green room", room.Name)
	require.True(t, room.OpenedAt.Equal(x.clock.now()))
	require.Len(t, room.Members, 2)
	require.Len(t, room.Transfers, 1)
	for _, uid := range []string{viewer1.UserID, viewer2.UserID} {
		p := x.person(uid)
		require.Equal(t, first.RoomID, p.FollowUpRoomID)
		require.Equal(t, 1, p.FollowUpRevision)
		require.True(t, room.Members[uid].SourceBlockedSince.Equal(x.clock.now()))
	}
	require.Nil(t, x.turns.turn)
	require.Equal(t, []string{hostUser.UserID}, x.turns.onAir)
	require.Equal(t, prompt, x.turns.p.st.Prompt)
	require.Equal(t, x.req.StageVersion+1, x.turns.p.st.Rev)
	require.Equal(t, 1, x.grants.ends)
	require.Equal(t, []string{ParticipantRoleModerator}, x.grants.roles[viewer1.UserID])
	s := x.show()
	s.State = dbo4qnastage.ShowStateEnded
	x.setRecord(dal4qnastage.NewShowKey(testShow), s)
	before := x.snapshot(x.roomKey())
	slices.Reverse(x.req.ParticipantIDs)
	x.clock.tick()
	replay, err := x.transfer(hostUser)
	if err != nil || replay != first || x.grants.ends != 1 || !reflect.DeepEqual(before, x.snapshot(x.roomKey())) {
		t.Fatal("retry after show ended", replay, err)
	}
	x.req.NewRoomName = "Other room"
	if _, err = x.transfer(hostUser); !errors.Is(err, ErrStale) {
		t.Fatal("changed payload", err)
	}
}

func TestKnownFollowUpReferencesConferNoAccess(t *testing.T) {
	x := newTransferFixture(t)
	ctx := t.Context()
	dest, err := x.transfer(hostUser)
	require.NoError(t, err)
	hostBoard, err := x.f.FollowUpStatusByCode(ctx, hostUser, x.req.Code)
	require.NoError(t, err)
	require.Len(t, hostBoard.OnAir, 1)
	require.Equal(t, transferParticipant(hostUser.UserID), hostBoard.OnAir[0].ID)

	spectator := Caller{UserID: "spectator"}
	board, err := x.f.FollowUpStatusByCode(ctx, spectator, x.req.Code)
	require.NoError(t, err)
	require.False(t, board.CanTransfer)
	require.False(t, board.CanFollowUp)
	require.Empty(t, board.OnAir)
	require.Empty(t, board.Rooms)
	require.Nil(t, board.Invitation)

	v := board.PlacementVersion
	pass, err := x.f.EnterFollowUpByCode(ctx, spectator, FollowUpEnterRequest{
		Code: x.req.Code, RoomID: dest.RoomID, DeviceID: "spectator-device-01", PlacementVersion: &v,
	})
	require.ErrorIs(t, err, ErrForbidden)
	require.Empty(t, pass.Token)
	req := FollowUpTransfer{Code: x.req.Code, RoomID: dest.RoomID, StageVersion: hostBoard.StageVersion,
		RequestID: "spectator-request-01", ParticipantIDs: []string{hostBoard.OnAir[0].ID}}
	before := x.snapshot(x.roomKey())
	_, err = x.f.TransferFollowUp(ctx, spectator, req)
	require.ErrorIs(t, err, ErrForbidden)
	require.Equal(t, before, x.snapshot(x.roomKey()))
	require.Equal(t, []string{hostUser.UserID}, x.turns.onAir)
}

func TestFollowUpTransferReplayAfterAllMembersLeave(t *testing.T) {
	x := newTransferFixture(t)
	destination, err := x.transfer(hostUser)
	require.NoError(t, err)
	x.f.followUpMedia = mediaDispatchProbe{leave: func(int) error { return nil }}
	for _, caller := range []Caller{viewer1, viewer2} {
		visit := x.person(caller.UserID).FollowUpRevision
		require.NoError(t, x.f.LeaveFollowUpByCode(t.Context(), caller, FollowUpLeaveRequest{
			Code: x.req.Code, RoomID: destination.RoomID, PlacementVersion: &visit,
		}))
	}
	replay, err := x.transfer(hostUser)
	require.NoError(t, err)
	require.Equal(t, destination, replay)
	room := readRecord[dbo4qnastage.FollowUpRoom](t, x.db, x.roomKey())
	require.Empty(t, room.Members)
	require.Len(t, room.Transfers, 1)
	require.Equal(t, 1, x.grants.ends)
	for _, caller := range []Caller{viewer1, viewer2} {
		require.Empty(t, x.person(caller.UserID).FollowUpRoomID)
	}
}

func TestFollowUpExistingRoomPreservesOtherTurnAndGrant(t *testing.T) {
	x := newTransferFixture(t)
	room := x.existingRoom()
	room.OpenedAt = x.clock.now().Add(-6*time.Hour + time.Millisecond)
	// One new member and one receipt can fit exactly.
	for i := 0; i < maxFollowUpEntries-2; i++ {
		room.Transfers[fmt.Sprint(i)] = "old"
	}
	x.setRecord(x.roomKey(), room)
	x.req.ParticipantIDs = []string{transferParticipant(viewer2.UserID)}
	x.turns.p.st.Prompt = &CallInRoomPrompt{UserID: viewer2.UserID, PromptID: "second-invite"}
	original := *x.turns.turn
	grants := slices.Clone(x.grants.roles[viewer1.UserID])
	x.f.callInEntitlements = nil
	dest, err := x.transfer(modUser)
	if err != nil || dest.RoomID != x.req.RoomID {
		t.Fatal(dest, err)
	}
	saved := readRecord[dbo4qnastage.FollowUpRoom](t, x.db, x.roomKey())
	require.Equal(t, maxFollowUpEntries, len(saved.Transfers)+len(saved.Members))
	require.Equal(t, room.Name, saved.Name)
	require.True(t, saved.OpenedAt.Equal(room.OpenedAt))
	require.Equal(t, &original, x.turns.turn)
	require.Nil(t, x.turns.p.st.Prompt)
	require.Equal(t, []string{viewer1.UserID, hostUser.UserID}, x.turns.onAir)
	require.Equal(t, grants, x.grants.roles[viewer1.UserID])
}

func TestFollowUpTransferRejectsInvalidRequests(t *testing.T) {
	x := newTransferFixture(t)
	for _, edit := range []func(*FollowUpTransfer){
		func(r *FollowUpTransfer) { r.Code = "!" },
		func(r *FollowUpTransfer) { r.StageVersion = -1 },
		func(r *FollowUpTransfer) { r.RequestID = "short" },
		func(r *FollowUpTransfer) { r.ParticipantIDs = nil },
		func(r *FollowUpTransfer) { r.ParticipantIDs = make([]string, 7) },
		func(r *FollowUpTransfer) { r.NewRoomName = "" },
		func(r *FollowUpTransfer) { r.RoomID = strings.Repeat("a", 32) },
		func(r *FollowUpTransfer) { r.NewRoomName = ""; r.RoomID = "wrong" },
		func(r *FollowUpTransfer) { r.NewRoomName = "  " },
		func(r *FollowUpTransfer) { r.NewRoomName = strings.Repeat("é", 61) },
		func(r *FollowUpTransfer) { r.NewRoomName = "two\nlines" },
		func(r *FollowUpTransfer) { r.ParticipantIDs = []string{"private-user-id"} },
		func(r *FollowUpTransfer) { r.ParticipantIDs = []string{r.ParticipantIDs[0], r.ParticipantIDs[0]} },
	} {
		req := x.req
		edit(&req)
		if dest, err := x.f.TransferFollowUp(t.Context(), hostUser, req); !errors.Is(err, ErrBadRequest) || dest.RoomID != "" {
			t.Fatalf("%+v: %v %v", req, dest, err)
		}
	}
}

func TestFollowUpTransferRefusesWholeGroup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*transferFixture)
		caller Caller
		want   error
	}{
		{"signed out", nil, Caller{}, ErrUnauthenticated},
		{"participant", nil, viewer1, ErrForbidden},
		{"no stage", func(x *transferFixture) { x.f.callInTurns = nil }, hostUser, ErrRoomUnavailable},
		{"no private media", func(x *transferFixture) { x.f.followUpMedia = nil }, hostUser, ErrRoomUnavailable},
		{"unknown code", func(x *transferFixture) { x.req.Code = "bcdfgh" }, hostUser, ErrShowNotFound},
		{"roles unavailable", func(x *transferFixture) { x.f.roomMemberAccess = nil }, hostUser, ErrRoomUnavailable},
		{"ended", func(x *transferFixture) {
			s := x.show()
			s.State = dbo4qnastage.ShowStateEnded
			x.setRecord(dal4qnastage.NewShowKey(testShow), s)
		}, hostUser, ErrInvalidState},
		{"existing destination missing", func(x *transferFixture) { x.existingRoom() }, hostUser, ErrInvalidState},
		{"new destination collision", func(x *transferFixture) { x.setRecord(x.roomKey(), &dbo4qnastage.FollowUpRoom{}) }, hostUser, ErrStale},
		{"stale stage", func(x *transferFixture) { x.req.StageVersion++ }, hostUser, ErrStale},
		{"unknown participant", func(x *transferFixture) { x.req.ParticipantIDs[0] = transferParticipant("elsewhere") }, hostUser, ErrStale},
		{"second person already invited", func(x *transferFixture) {
			x.setRecord(dal4qnastage.NewPersonKey(testShow, viewer2.UserID), &dbo4qnastage.PersonDbo{FollowUpRoomID: strings.Repeat("a", 32), FollowUpRevision: 4})
		}, hostUser, ErrStale},
		{"overfull stage", func(x *transferFixture) { x.turns.onAir = make([]string, 7) }, hostUser, ErrInvalidState},
		{"duplicate stage entry", func(x *transferFixture) { x.turns.onAir = append(x.turns.onAir, viewer1.UserID) }, hostUser, ErrInvalidState},
		{"malformed stage user", func(x *transferFixture) { x.turns.onAir = append(x.turns.onAir, "bad/user") }, hostUser, ErrInvalidState},
		{"missing grant port", func(x *transferFixture) { x.f.callInEntitlements = nil }, hostUser, ErrCallInUnavailable},
		{"failed stage read", func(x *transferFixture) { x.turns.p.readErr = errFault }, hostUser, errFault},
		{"wrong grant owner", func(x *transferFixture) { x.grants.forgedProof = true }, hostUser, ErrForbidden},
		{"proof read fault", func(x *transferFixture) { x.turns.readAfter = x.turns.reads + 2; x.turns.readAfterErr = errFault }, hostUser, errFault},
		{"proof no longer matches", func(x *transferFixture) { x.grants.beforeProof = func() { x.turns.p.st.Rev++ } }, hostUser, ErrStale},
		{"missing grant write", func(x *transferFixture) { x.grants.nilWrite = true }, hostUser, ErrCallInUnavailable},
		{"unknown grant identity", func(x *transferFixture) { x.grants.unavailable = true }, hostUser, ErrCallInUnavailable},
		{"stage preparation failed", func(x *transferFixture) { x.turns.prepareErr = errFault }, hostUser, errFault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newTransferFixture(t)
			if tc.setup != nil {
				tc.setup(x)
			}
			before := x.snapshot(x.roomKey())
			if dest, err := x.transfer(tc.caller); !errors.Is(err, tc.want) || dest.RoomID != "" {
				t.Fatal(dest, err)
			}
			if !reflect.DeepEqual(before, x.snapshot(x.roomKey())) {
				t.Fatal("part of group persisted")
			}
		})
	}
}

func TestFollowUpTransferRefusesUnusableRoom(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*dbo4qnastage.FollowUpRoom)
	}{
		{"closed", func(r *dbo4qnastage.FollowUpRoom) { r.Open = false }},
		{"at expiry", func(r *dbo4qnastage.FollowUpRoom) { r.OpenedAt = r.OpenedAt.Add(-6 * time.Hour) }},
		{"missing members", func(r *dbo4qnastage.FollowUpRoom) { r.Members = nil }},
		{"missing receipts", func(r *dbo4qnastage.FollowUpRoom) { r.Transfers = nil }},
		{"room limit", func(r *dbo4qnastage.FollowUpRoom) {
			for i := 0; i < maxFollowUpEntries-2; i++ {
				r.Transfers[fmt.Sprint(i)] = "old"
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newTransferFixture(t)
			room := x.existingRoom()
			tc.change(room)
			x.setRecord(x.roomKey(), room)
			before := x.snapshot(x.roomKey())
			if dest, err := x.transfer(hostUser); !errors.Is(err, ErrInvalidState) || dest.RoomID != "" {
				t.Fatal(dest, err)
			}
			if !reflect.DeepEqual(before, x.snapshot(x.roomKey())) {
				t.Fatal("room or placement changed")
			}
		})
	}
}

// Immutable stage previews let the facade reject a contradictory adapter before
// the owning stage write is applied.
type alteredTransferStage struct {
	CallInTurns
	alter func(*CallInStageWrite)
}

func (a alteredTransferStage) Prepare(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, rev int, user string, next CallInTurnStage) (CallInStageWrite, error) {
	plan, err := a.CallInTurns.Prepare(ctx, tx, show, rev, user, next)
	a.alter(&plan)
	return plan, err
}

func TestFollowUpTransferRejectsContradictoryStagePlans(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*CallInStageWrite)
	}{
		{"missing write", func(p *CallInStageWrite) { p.Apply = nil }},
		{"wrong revision", func(p *CallInStageWrite) { p.Stage.Rev++ }},
		{"wrong selection", func(p *CallInStageWrite) { p.Stage.OnAir = []string{viewer1.UserID} }},
		{"turn reappeared", func(p *CallInStageWrite) { p.Stage.Turn = &CallInRoomTurn{UserID: viewer1.UserID} }},
		{"prompt reappeared", func(p *CallInStageWrite) { p.Stage.Prompt = &CallInRoomPrompt{UserID: viewer1.UserID} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newTransferFixture(t)
			before := x.snapshot(x.roomKey())
			rev := x.turns.p.st.Rev
			grants := slices.Clone(x.grants.roles[viewer1.UserID])
			x.f.callInTurns = alteredTransferStage{x.turns, tc.alter}
			if dest, err := x.transfer(hostUser); !errors.Is(err, ErrInvalidState) || dest.RoomID != "" {
				t.Fatal(dest, err)
			}
			if rev != x.turns.p.st.Rev || !slices.Equal(grants, x.grants.roles[viewer1.UserID]) || !reflect.DeepEqual(before, x.snapshot(x.roomKey())) {
				t.Fatal("rejected plan changed stage, grants or placement")
			}
		})
	}
}

// The in-memory stage and role records are test stand-ins for the two owning
// modules. Their mutations and the product writes participate in the same DAL
// transaction, so a fault on the final receipt must undo even the first write.
type transferStoredStage struct{ key *record.Key }

func (s transferStoredStage) Read(ctx context.Context, tx dal.ReadSession, _ dal4qnastage.ShowRef) (CallInTurnStage, error) {
	var stage CallInTurnStage
	err := tx.Get(ctx, record.NewRecordWithData(s.key, &stage))
	return stage, err
}

func (s transferStoredStage) Prepare(_ context.Context, tx dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, rev int, _ string, next CallInTurnStage) (CallInStageWrite, error) {
	next.Rev = rev + 1
	return CallInStageWrite{Stage: next, Apply: func(ctx context.Context) error { return tx.Set(ctx, record.NewRecordWithData(s.key, &next)) }}, nil
}

type transferStoredGrants struct {
	CallInEntitlements
	key *record.Key
}

type transferGrantRecord struct {
	User  string
	Roles []string
}

func (g transferStoredGrants) PrepareEnd(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, uid string, proof CallInProof) (CallInEndRoles, error) {
	var roles transferGrantRecord
	rec := record.NewRecordWithData(g.key, &roles)
	if err := tx.Get(ctx, rec); err != nil {
		return CallInEndRoles{}, err
	}
	if roles.User != uid {
		return CallInEndRoles{}, ErrForbidden
	}
	if err := proof(ctx, tx, show, uid); err != nil {
		return CallInEndRoles{}, err
	}
	roles.Roles = slices.DeleteFunc(roles.Roles, func(v string) bool { return v == "caller" || v == "speaker" })
	return CallInEndRoles{Write: roleWriteFunc(func(ctx context.Context) error { return tx.Set(ctx, rec) })}, nil
}

func TestFollowUpTransferRollsBackEveryWrite(t *testing.T) {
	stageKey := record.NewKeyWithID("transfer_test", "stage")
	grantKey := record.NewKeyWithID("transfer_test", "grants")
	for n := 1; ; n++ {
		x := newTransferFixture(t)
		stage, err := x.turns.Read(t.Context(), nil, testShow)
		if err != nil {
			t.Fatal(err)
		}
		x.setRecord(stageKey, &stage)
		x.setRecord(grantKey, &transferGrantRecord{User: viewer1.UserID, Roles: x.grants.roles[viewer1.UserID]})
		x.f.callInTurns = transferStoredStage{stageKey}
		x.f.callInEntitlements = transferStoredGrants{key: grantKey}
		faults := &faultyDB{inner: x.db, failAt: n}
		x.f.db = faults
		before := x.snapshot(x.roomKey(), stageKey, grantKey)
		var notifications int
		x.f.videoInvalidated = func(context.Context, dal4qnastage.ShowRef) { notifications++ }
		dest, err := x.transfer(hostUser)
		if faults.ops < n {
			if err != nil || dest.RoomID != x.roomID() || notifications != 1 {
				t.Fatalf("control transfer: %v %v, notifications %d", dest, err, notifications)
			}
			saved := readRecord[CallInTurnStage](t, x.db, stageKey)
			roles := readRecord[transferGrantRecord](t, x.db, grantKey)
			if saved.Rev != stage.Rev+1 || saved.Turn != nil || !slices.Equal(saved.OnAir, []string{hostUser.UserID}) || !slices.Equal(roles.Roles, []string{ParticipantRoleModerator}) {
				t.Fatal("committed control", saved, roles)
			}
			return
		}
		if !errors.Is(err, errFault) || dest.RoomID != "" || notifications != 0 {
			t.Fatalf("operation %d returned %v %v, notifications %d", n, dest, err, notifications)
		}
		after := x.snapshot(x.roomKey(), stageKey, grantKey)
		for key, original := range before {
			if after[key] != original {
				t.Fatalf("operation %d left a partial write to %s: %s -> %s", n, key, original, after[key])
			}
		}
	}
}

func TestFollowUpTransferRefusesOtherShowsRoom(t *testing.T) {
	x := newTransferFixture(t)
	room := x.existingRoom()
	otherShow := testShow
	otherShow.ShowID = ShowIDFor(testShow.SpaceID, organiser.UserID, "another-show-0001")
	otherKey := dal4qnastage.NewFollowUpKey(otherShow, x.req.RoomID)
	x.setRecord(otherKey, room)
	before := x.snapshot(otherKey, x.roomKey())
	dest, err := x.transfer(hostUser)
	require.ErrorIs(t, err, ErrInvalidState)
	require.Empty(t, dest.RoomID)
	require.Equal(t, before, x.snapshot(otherKey, x.roomKey()))
}

func TestFollowUpTransferSelfSelectionCreatesOnlyPersonalInvitations(t *testing.T) {
	x := newTransferFixture(t)
	x.turns.onAir = []string{modUser.UserID, viewer1.UserID, hostUser.UserID}
	x.req.ParticipantIDs = []string{transferParticipant(viewer1.UserID), transferParticipant(modUser.UserID)}
	dest, err := x.transfer(modUser)
	require.NoError(t, err)
	room := readRecord[dbo4qnastage.FollowUpRoom](t, x.db, dal4qnastage.NewFollowUpKey(testShow, dest.RoomID))
	require.Len(t, room.Members, 2)
	for _, uid := range []string{viewer1.UserID, modUser.UserID} {
		member, ok := room.Members[uid]
		require.True(t, ok)
		require.False(t, member.Staff)
		require.Empty(t, member.EntryRequest)
		require.Equal(t, dest.RoomID, x.person(uid).FollowUpRoomID)
	}
	require.Equal(t, []string{hostUser.UserID}, x.turns.onAir)
}

func TestTransferredStaffCannotReenterSourceRoom(t *testing.T) {
	x := newTransferFixture(t)
	readEntry := func(user string) RoomEntryDecision {
		var decision RoomEntryDecision
		err := x.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			var err error
			decision, err = x.f.RoomEntry(ctx, tx, testShow, user)
			return err
		})
		require.NoError(t, err)
		return decision
	}
	host := readEntry(hostUser.UserID)
	require.True(t, host.Allowed)
	require.Equal(t, RoomKindHost, host.Kind)
	moderator := readEntry(modUser.UserID)
	require.True(t, moderator.Allowed)
	x.req.ParticipantIDs = []string{transferParticipant(hostUser.UserID)}
	_, err := x.transfer(modUser)
	require.NoError(t, err)
	require.Equal(t, RoomEntryDecision{Reason: RoomRefusedNotFound}, readEntry(hostUser.UserID))
	require.Equal(t, moderator, readEntry(modUser.UserID))
}

func TestPrivatePlacementBlocksPublicCallInPrompts(t *testing.T) {
	for _, tc := range []struct {
		name            string
		alreadyPrompted bool
	}{
		{"new invitation", false},
		{"replay and extension", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, stage, req := callerPromptEnv(t)
			if tc.alreadyPrompted {
				answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, req)
				require.NoError(t, err)
				require.NotNil(t, answer.Prompt)
				req.Rev = answer.StageRev
			}
			p := e.person(viewer1.UserID)
			p.FollowUpRoomID = followUpHandle(testShow, "transfer", hostUser.UserID, "private-follow-up")
			p.FollowUpRevision++
			e.setRecord(dal4qnastage.NewPersonKey(testShow, viewer1.UserID), p)
			before := e.snapshot()
			writes := stage.writes
			grants := e.f.callInEntitlements.(*entitlementFake)
			beforeRoles := slices.Clone(grants.roles[viewer1.UserID])
			answer, err := e.f.PromptCallInByCode(t.Context(), hostUser, req)
			require.ErrorIs(t, err, ErrForbidden)
			require.Nil(t, answer)
			if tc.alreadyPrompted {
				answer, err = e.f.ExtendCallInPromptByCode(t.Context(), viewer1, req)
				require.ErrorIs(t, err, ErrForbidden)
				require.Nil(t, answer)
			}
			require.Equal(t, before, e.snapshot())
			require.Equal(t, writes, stage.writes)
			require.Equal(t, beforeRoles, grants.roles[viewer1.UserID])
		})
	}
}
