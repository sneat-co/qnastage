package facade4askstage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

// A demo plan over the co-host or viewer caps is not published.
func TestDemoPublishRefusedOverCaps(t *testing.T) {
	for role, want := range map[string]error{ParticipantRoleModerator: ErrDemoCohostLimit, ParticipantRoleViewer: ErrViewerLimit} {
		v := newPlannedDemo(t)
		h := v.f.staffGrants.(*holdersFixture)
		h.holders[role] = []string{"a", "b", "c"}
		_, err := v.f.PublishShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
		require.ErrorIs(t, err, want)
		h.err = errFault
		h.holders = map[string][]string{}
		_, err = v.f.PublishShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
		require.ErrorIs(t, err, ErrCalendarUnavailable)
	}
	v := newPlannedDemo(t)
	v.f.staffGrants.(*holdersFixture).holders[ParticipantRoleViewer] = nil
	h := v.f.staffGrants.(*holdersFixture)
	calls := 0
	v.f.staffGrants = &countingHolders{holdersFixture: h, failAt: 2, calls: &calls}
	_, err := v.f.PublishShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
	require.ErrorIs(t, err, ErrCalendarUnavailable) // the viewer read fails
}

// countingHolders fails its failAt-th RoleHolders call.
type countingHolders struct {
	*holdersFixture
	failAt int
	calls  *int
}

func (c *countingHolders) RoleHolders(ctx context.Context, tx dal.ReadSession, show dal4askstage.ShowRef, role string) ([]string, error) {
	*c.calls++
	if *c.calls > c.failAt {
		return nil, errFault
	}
	return c.holdersFixture.RoleHolders(ctx, tx, show, role)
}

// AC caps-hold, viewers: a demo has at most 2 viewers.
func TestDemoViewerCap2(t *testing.T) {
	f, h, r := holdersSeed(t, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true})
	r.Role = ParticipantRoleViewer
	h.holders[ParticipantRoleViewer] = []string{"v1", "v2"}
	_, err := f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrViewerLimit)
}

// revokingFixture adds the remove-role step.
type revokingFixture struct {
	*staffFixture
	revoked []string
	nilPlan bool
}

func (r *revokingFixture) PrepareRevoke(_ context.Context, _ dal.ReadwriteTransaction, _ dal4askstage.ShowRef, _, contact, role string) (StaffGrantWrite, error) {
	if r.nilPlan {
		return nil, nil
	}
	r.revoked = append(r.revoked, contact+"/"+role)
	return r.staffFixture, r.prepareErr
}

// AC viewer-grant-authority and viewer-role-removed: the remove step goes
// through the port, which applies Calendarius's authority.
func TestRevokeViewerRole(t *testing.T) {
	db, _, p, r := staffSeed(t)
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: r.Code, State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	rv := &revokingFixture{staffFixture: p}
	f := NewFacade(db, Options{StaffGrants: rv})
	r.Role = ParticipantRoleViewer
	a, err := f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, ParticipantRoleViewer, a.Role)
	require.Equal(t, []string{"contact1/viewer"}, rv.revoked)
	require.Equal(t, 1, p.applied)
	p.prepareErr = ErrForbidden // the port's authority refusal
	_, err = f.RevokeStaffRoleByCode(t.Context(), Caller{UserID: "u_stranger"}, r)
	require.Error(t, err)
	p.prepareErr = nil
	rv.nilPlan = true
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
	r.Role = ParticipantRoleHost // only viewers are removed here
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrBadRequest)
	r.Role = ParticipantRoleViewer
	g := NewFacade(db, Options{StaffGrants: p}) // a port without the step
	_, err = g.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
}

// A demo has no private follow-up rooms.
func TestDemoHasNoFollowUpRooms(t *testing.T) {
	x := newTransferFixture(t)
	key := dal4askstage.NewShowKey(testShow)
	s := readRecord[dbo4askstage.ShowDbo](t, x.db, key)
	s.Level = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}
	x.setRecord(key, s)
	_, err := x.transfer(hostUser)
	require.ErrorIs(t, err, ErrInvalidState)
	st, err := x.f.FollowUpStatusByCode(t.Context(), hostUser, x.req.Code)
	require.NoError(t, err)
	require.True(t, st.Demo)
	require.False(t, st.CanTransfer)
}

// A guest entering a demo room before the host opened it is refused with
// ErrRoomNotOpen, and the room is not asked.
func TestEnterRoomByCodeBeforeDemoOpened(t *testing.T) {
	v := newDemoEnv(t)
	gate := &fakeGate{pass: admitted}
	v.f.room = gate
	_, err := v.f.EnterRoomByCode(t.Context(), Caller{UserID: "u_guest", FullSignIn: true}, RoomEnterByCodeRequest{Code: v.code, RequestID: roomRequestIDForTest})
	require.True(t, errors.Is(err, ErrRoomNotOpen))
	require.Empty(t, gate.got)
	_, err = v.f.EnterRoomByCode(t.Context(), fullOrganiser, RoomEnterByCodeRequest{Code: v.code, RequestID: roomRequestIDForTest})
	require.NoError(t, err)
	require.Len(t, gate.got, 1)
}

// An outsider contact holding the viewer role enters an opened demo as a
// viewer; a claim read fault is returned.
func TestOutsiderViewerAndClaimReadFault(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	v.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "c-out", Roles: []string{ParticipantRoleViewer}}, nil
	})
	d, err := v.f.RoomEntry(t.Context(), v.db, v.show, "u_outsider")
	require.NoError(t, err)
	require.Equal(t, RoomKindViewer, d.Kind)
	require.Equal(t, "c-out", d.ContactID)
	_, err = v.f.RoomEntry(t.Context(), faultySession{v.db}, v.show, "u_outsider")
	require.ErrorIs(t, err, errFault)
}

// Every storage fault of an opened demo's go-live is returned.
func TestDemoGoLiveEveryStorageFault(t *testing.T) {
	for n := 1; ; n++ {
		v := newDemoEnv(t)
		v.openDemo(t)
		db := &faultyDB{inner: v.db, failAt: n}
		f := newFacade(db, Options{Now: v.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(), ShowEntries: v.calendar,
			RoomMemberAccess: demoMembers, ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream})
		_, err := f.StartVideoShow(t.Context(), organiser, v.noStreamReq())
		if db.ops < n {
			break
		}
		require.ErrorIs(t, err, errFault, n)
	}
}

// Every storage fault of presenting a clip is returned (the count included).
func TestPresentClipEveryStorageFault(t *testing.T) {
	for n := 1; ; n++ {
		e := newEnv(t)
		e.createShow()
		e.goLive()
		qs := e.approvedQuestions(1)
		qk := dal4askstage.NewQuestionKey(testShow, qs[0])
		q := readRecord[dbo4askstage.QuestionDbo](t, e.db, qk)
		q.TextSource = dbo4askstage.TextSourceViewer
		sha := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		q.Video = &dbo4askstage.QuestionVideo{ClipKey: "k", Seconds: 5, Bytes: 10, ClipTag: "t", StillTag: "t", ClipSha: sha, StillSha: sha}
		e.setRecord(qk, q)
		e.clock.tick()
		db := &faultyDB{inner: e.db, failAt: n}
		f := newFacade(db, Options{Now: e.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles()})
		_, err := f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: qs[0]})
		if db.ops < n {
			if got := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)); got.VideoQuestionsPlayed != 1 {
				t.Fatal(got.VideoQuestionsPlayed)
			}
			break
		}
		require.ErrorIs(t, err, errFault, n)
	}
}

// A sweep end whose room close fails is retried later.
func TestDemoSweepEndFailureRetries(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	if _, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq()); err != nil {
		t.Fatal(err)
	}
	v.room.err = errFault
	v.clock.t = friStart.Add(12 * time.Minute)
	_, err := v.f.sweepShow(t.Context(), v.show, dbo4askstage.ShowStateLive)
	require.Error(t, err)
}

// A paid demo over its caps is not checked out.
func TestPaidDemoCheckoutOverCaps(t *testing.T) {
	v, _ := newPaidDemoCheckout(t, true)
	v.f.staffGrants.(*holdersFixture).holders[ParticipantRoleViewer] = []string{"a", "b", "c"}
	_, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, ErrViewerLimit)
}
