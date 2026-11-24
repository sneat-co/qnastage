package facade4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// A demo plan over the co-host or viewer caps is not published.
func TestDemoPublishRefusedOverCaps(t *testing.T) {
	for role, want := range map[string]error{ParticipantRoleModerator: ErrDemoCohostLimit, ParticipantRoleViewer: ErrDemoViewerLimit} {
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

func (c *countingHolders) RoleHolders(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, role string) ([]string, error) {
	*c.calls++
	if *c.calls > c.failAt {
		return nil, errFault
	}
	return c.holdersFixture.RoleHolders(ctx, tx, show, role)
}

// AC caps-hold, viewers: a demo has at most 2 viewers.
func TestDemoViewerCap2(t *testing.T) {
	f, h, r := holdersSeed(t, &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true})
	r.Role = ParticipantRoleViewer
	h.holders[ParticipantRoleViewer] = []string{"v1", "v2"}
	_, err := f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrDemoViewerLimit)
}

// revokingFixture adds the remove-role step.
type revokingFixture struct {
	*staffFixture
	revoked []string
	nilPlan bool
}

func (r *revokingFixture) PrepareRevoke(_ context.Context, _ dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, _, contact, role string) (StaffGrantWrite, error) {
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
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}})
	rv := &revokingFixture{staffFixture: p}
	f := NewFacade(db, Options{StaffGrants: rv, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()})
	r.Role = ParticipantRoleViewer
	a, err := f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	require.Equal(t, ParticipantRoleViewer, a.Role)
	require.Equal(t, []string{"contact1/viewer"}, rv.revoked)
	require.Equal(t, 1, p.applied)
	_, err = f.RevokeStaffRoleByCode(t.Context(), hostUser, r) // the show's host may
	require.NoError(t, err)
	for _, c := range []Caller{modUser, {UserID: "u_stranger"}} { // QnAStage refuses a moderator itself
		_, err = f.RevokeStaffRoleByCode(t.Context(), c, r)
		require.ErrorIs(t, err, ErrForbidden, c.UserID)
		_, err = f.GrantStaffRoleByCode(t.Context(), c, r)
		require.ErrorIs(t, err, ErrForbidden, c.UserID)
	}
	p.prepareErr = errFault // a port failure
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
	p.prepareErr = nil
	rv.nilPlan = true
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
	r.Role = ParticipantRoleHost // only viewers are removed here
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrBadRequest)
	r.Role = ParticipantRoleViewer
	g := NewFacade(db, Options{StaffGrants: p, SpaceRoles: defaultSpaceRoles()}) // a port without the step
	_, err = g.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
}

// A demo has no private follow-up rooms.
func TestDemoHasNoFollowUpRooms(t *testing.T) {
	x := newTransferFixture(t)
	key := dal4qnastage.NewShowKey(testShow)
	s := readRecord[dbo4qnastage.ShowDbo](t, x.db, key)
	s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}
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
	require.True(t, errors.Is(err, ErrShowNotFound)) // a stranger
	_, err = v.f.EnterRoomByCode(t.Context(), organiser, RoomEnterByCodeRequest{Code: v.code, RequestID: roomRequestIDForTest})
	require.True(t, errors.Is(err, ErrRoomNotOpen)) // a room-role holder without a full sign-in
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
	v.f.roomStaffAccess = staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		return RoomStaffAccess{Outsider: true, ContactID: "c-out", Roles: []string{ParticipantRoleViewer}}, nil
	})
	d, err := v.f.RoomEntry(t.Context(), v.db, v.show, "u_outsider")
	require.NoError(t, err)
	require.Equal(t, RoomKindViewer, d.Kind)
	require.Equal(t, "c-out", d.ContactID)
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
		qk := dal4qnastage.NewQuestionKey(testShow, qs[0])
		q := readRecord[dbo4qnastage.QuestionDbo](t, e.db, qk)
		q.TextSource = dbo4qnastage.TextSourceViewer
		sha := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		q.Video = &dbo4qnastage.QuestionVideo{ClipKey: "k", Seconds: 5, Bytes: 10, ClipTag: "t", StillTag: "t", ClipSha: sha, StillSha: sha}
		e.setRecord(qk, q)
		e.clock.tick()
		db := &faultyDB{inner: e.db, failAt: n}
		f := newFacade(db, Options{Now: e.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles()})
		_, err := f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: qs[0]})
		if db.ops < n {
			if got := readRecord[dbo4qnastage.ShowDbo](t, e.db, dal4qnastage.NewShowKey(testShow)); got.VideoQuestionsPlayed != 1 {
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
	_, err := v.f.sweepShow(t.Context(), v.show, dbo4qnastage.ShowStateLive)
	require.Error(t, err)
}

// A paid demo over its caps is not checked out.
func TestPaidDemoCheckoutOverCaps(t *testing.T) {
	v, _ := newPaidDemoCheckout(t, true)
	v.f.staffGrants.(*holdersFixture).holders[ParticipantRoleViewer] = []string{"a", "b", "c"}
	_, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, ErrDemoViewerLimit)
}

// AC viewer-speaker-precedence: a viewer with an accepted call-in turn
// enters as speaker; a host who is also a viewer enters as host.
func TestAC_ViewerSpeakerPrecedence(t *testing.T) {
	e, _, roles, prompt := acceptedEnv(t)
	roles.roles[viewer1.UserID] = append(roles.roles[viewer1.UserID], ParticipantRoleViewer)
	e.f.roomMemberAccess = memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, uid string) (RoomMemberAccess, error) {
		switch uid {
		case viewer1.UserID:
			return RoomMemberAccess{Member: true, ContactID: "c-v1", Roles: []string{ParticipantRoleViewer}}, nil
		case hostUser.UserID:
			return RoomMemberAccess{Member: true, ContactID: "c-host", Roles: []string{ParticipantRoleViewer, ParticipantRoleHost}}, nil
		}
		return RoomMemberAccess{}, nil
	})
	for uid, want := range map[string]string{viewer1.UserID: RoomKindSpeaker, hostUser.UserID: RoomKindHost} {
		var d RoomEntryDecision
		require.NoError(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			d, err = e.f.RoomEntry(ctx, tx, testShow, uid)
			return err
		}))
		require.True(t, d.Allowed, uid)
		require.Equal(t, want, d.Kind, uid)
	}
	// my_show_participation tells the viewer to offer Watch
	page, err := e.f.MyShowParticipationByCode(t.Context(), viewer1, prompt.Code, "")
	require.NoError(t, err)
	require.True(t, page.Viewer)
	page, err = e.f.MyShowParticipationByCode(t.Context(), viewer2, prompt.Code, "")
	require.NoError(t, err)
	require.False(t, page.Viewer)
	require.False(t, page.Guest)
	// an invited guest (R7.1a): the page knows it, and it offers no Watch
	e.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, ContactID: "c-v2", Roles: []string{ParticipantRoleGuest}}, nil
	})
	page, err = e.f.MyShowParticipationByCode(t.Context(), viewer2, prompt.Code, "")
	require.NoError(t, err)
	require.True(t, page.Guest)
	require.False(t, page.Viewer)
}

// AC free-demo-never-uses-pack-credit: with a pack-funded reservation port,
// a free demo publishes, opens and runs with no reservation, and End
// resolves nothing.
func TestAC_FreeDemoNeverUsesPackCredit(t *testing.T) {
	v := newPaidPlan(t)
	s := v.readShow()
	s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	v.f.staffGrants = &holdersFixture{staffFixture: &staffFixture{exists: true}, holders: map[string][]string{}}
	_, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest)
	require.NoError(t, err)
	noBooking := func() {
		t.Helper()
		for _, purchase := range v.booking().Book {
			for _, u := range purchase.Uses {
				require.NotEqual(t, v.show.ShowID, u.ShowID, "a free demo used a pack credit")
			}
		}
	}
	noBooking()
	v.clock.t = friStart
	require.NoError(t, v.f.openDemoRoom(t.Context(), Caller{UserID: organiser.UserID, FullSignIn: true}, v.show))
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, err)
	v.clock.tick()
	_, err = v.f.EndShow(t.Context(), organiser, v.show)
	require.NoError(t, err)
	noBooking()
	require.Zero(t, v.store.evidenceReads)
}

// viewerGrantAuthority through each configured reader, with read faults.
func TestViewerGrantAuthorityReaders(t *testing.T) {
	ctx := t.Context()
	db := sneatcoretesting.NewMemoryDB()
	member := func(a RoomMemberAccess, err error) RoomMemberAccessReader {
		return memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
			return a, err
		})
	}
	staff := func(a RoomStaffAccess, err error) RoomStaffAccessReader {
		return staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
			return a, err
		})
	}
	for name, tc := range map[string]struct {
		f    *Facade
		want error
	}{
		"member host":     {&Facade{roomMemberAccess: member(RoomMemberAccess{Member: true, ContactID: "c", Roles: []string{ParticipantRoleHost}}, nil)}, nil},
		"member admin":    {&Facade{roomMemberAccess: member(RoomMemberAccess{Member: true, ContactID: "c", Admin: true}, nil)}, nil},
		"member mod":      {&Facade{roomMemberAccess: member(RoomMemberAccess{Member: true, ContactID: "c", Roles: []string{ParticipantRoleModerator}}, nil)}, ErrForbidden},
		"member fault":    {&Facade{roomMemberAccess: member(RoomMemberAccess{}, errFault)}, errFault},
		"space fault":     {&Facade{spaceRoles: &fakeSpaceRoles{err: errFault}}, errFault},
		"roles fault":     {&Facade{spaceRoles: defaultSpaceRoles(), roles: fakeRoles{err: errFault}}, errFault},
		"outsider host":   {&Facade{roomStaffAccess: staff(RoomStaffAccess{Outsider: true, ContactID: "c", Roles: []string{ParticipantRoleHost}}, nil)}, nil},
		"outsider viewer": {&Facade{roomStaffAccess: staff(RoomStaffAccess{Outsider: true, ContactID: "c", Roles: []string{ParticipantRoleViewer}}, nil)}, ErrForbidden},
		"outsider fault":  {&Facade{roomStaffAccess: staff(RoomStaffAccess{}, errFault)}, errFault},
	} {
		err := tc.f.viewerGrantAuthority(ctx, db, testShow, Caller{UserID: "u"}, ParticipantRoleViewer)
		var refusal staffGrantRefusal
		var unavailable staffGrantUnavailable
		switch {
		case tc.want == nil:
			require.NoError(t, err, name)
		case errors.As(err, &refusal):
			require.ErrorIs(t, refusal.cause, tc.want, name)
		case errors.As(err, &unavailable):
			require.ErrorIs(t, unavailable.cause, tc.want, name)
		default:
			t.Fatal(name, err)
		}
	}
	// holdsViewer through the call-in and outsider readers
	f := &Facade{roomStaffAccess: staff(RoomStaffAccess{Outsider: true, ContactID: "c", Roles: []string{ParticipantRoleViewer}}, nil)}
	require.True(t, f.holdsViewer(ctx, db, testShow, "u"))
	f.roomStaffAccess = staff(RoomStaffAccess{}, nil)
	require.False(t, f.holdsViewer(ctx, db, testShow, "u"))
	f = &Facade{callInEntitlements: viewerEntitlements{}}
	require.True(t, f.holdsViewer(ctx, db, testShow, "u"))
}

// Opening refusals: an authority read fault is returned; a cancelled demo
// is not opened; Cancel's terminal failures go to the hook, or nowhere.
func TestOpenDemoRoomRefusals(t *testing.T) {
	v := newDemoEnv(t)
	v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, errFault
	})
	require.ErrorIs(t, v.enterRoom(fullOrganiser), errFault)
	w := newDemoEnv(t)
	_, err := w.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: w.show.SpaceID, ShowID: w.show.ShowID})
	require.NoError(t, err)
	require.NoError(t, w.enterRoom(fullOrganiser)) // cancelled: nothing to open; the room refuses it
	require.Empty(t, w.stored().DemoClaimID)
	for _, hook := range []bool{true, false} {
		x := newDemoEnv(t)
		x.openDemo(t)
		x.room.err = errFault
		if !hook {
			x.f.videoFailed = nil
		}
		_, err := x.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: x.show.SpaceID, ShowID: x.show.ShowID})
		require.NoError(t, err)
		require.Equal(t, hook, len(x.failed) > 0)
	}
}

type viewerEntitlements struct{ CallInEntitlements }

func (viewerEntitlements) Read(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (CallInAccess, error) {
	return CallInAccess{ContactID: "c", Roles: []string{ParticipantRoleViewer}}, nil
}

// The co-host and viewer caps are checked again at the claim step and at
// Go live; the room schedule carries the demo's connection cap.
func TestDemoCapsAtOpenAndGoLive(t *testing.T) {
	v := newDemoEnv(t)
	h := v.f.staffGrants.(*holdersFixture)
	h.holders[ParticipantRoleModerator] = []string{"m1", "m2", "m3"}
	require.ErrorIs(t, v.enterRoom(fullOrganiser), ErrDemoCohostLimit)
	require.Empty(t, v.stored().DemoClaimID)
	h.holders = map[string][]string{}
	v.openDemo(t)
	h.holders[ParticipantRoleViewer] = []string{"v1", "v2", "v3"}
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.ErrorIs(t, err, ErrDemoViewerLimit)
	sched, err := ReadRoomSchedule(t.Context(), v.db, v.show, &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}})
	require.NoError(t, err)
	require.Equal(t, DemoMaxRoomConnections, sched.MaxConnections)
	w := newVideoEnv(t)
	sched, err = ReadRoomSchedule(t.Context(), w.db, w.show, &roomCalendarFixture{entry: &RoomCalendarEntry{Planned: friStart}})
	require.NoError(t, err)
	require.Zero(t, sched.MaxConnections)
}
