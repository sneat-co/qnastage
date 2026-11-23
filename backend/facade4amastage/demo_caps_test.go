package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// holdersFixture is a staff-grant port that counts role holders.
type holdersFixture struct {
	*staffFixture
	holders map[string][]string
	err     error
}

func (h *holdersFixture) RoleHolders(_ context.Context, _ dal.ReadSession, _ dal4amastage.ShowRef, role string) ([]string, error) {
	return h.holders[role], h.err
}

func holdersSeed(t *testing.T, level *dbo4amastage.ShowLevel) (*Facade, *holdersFixture, StaffGrantRequest) {
	db, _, p, r := staffSeed(t)
	h := &holdersFixture{staffFixture: p, holders: map[string][]string{}}
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{Code: r.Code, State: dbo4amastage.ShowStateScheduled, Level: level})
	return NewFacade(db, Options{StaffGrants: h, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()}), h, r
}

func holderIDs(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

// AC viewer-cap-20 (amastage-video-without-stream).
func TestAC_ViewerCap20(t *testing.T) {
	f, h, r := holdersSeed(t, &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo})
	r.Role = ParticipantRoleViewer
	h.holders[ParticipantRoleViewer] = holderIDs("v", 19)
	_, err := f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	h.holders[ParticipantRoleViewer] = holderIDs("v", 20)
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrViewerLimit)
	require.Equal(t, 1, h.applied) // the 21st wrote nothing
	r.ContactID = "v3"             // already a viewer: a repeat
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	h.err = errors.New("read failed")
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrViewerLimit)
	// without a holder count the cap fails closed
	g, _, r2 := holdersSeed(t, &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo})
	g.staffGrants = h.staffFixture
	r2.Role = ParticipantRoleViewer
	_, err = g.GrantStaffRoleByCode(t.Context(), organiser, r2)
	require.Error(t, err)
	// a text show has no viewers
	tf, _, r3 := holdersSeed(t, nil)
	r3.Role = ParticipantRoleViewer
	_, err = tf.GrantStaffRoleByCode(t.Context(), organiser, r3)
	require.ErrorIs(t, err, ErrInvalidState)
}

// AC caps-hold, co-host part: a demo has the host and one co-host or
// moderator; a regular show has no such limit.
func TestAC_CapsHold_Cohost(t *testing.T) {
	f, h, r := holdersSeed(t, &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo, Demo: true})
	h.holders[ParticipantRoleHost] = []string{"host0"}
	_, err := f.GrantStaffRoleByCode(t.Context(), organiser, r) // the co-host
	require.NoError(t, err)
	h.holders[ParticipantRoleHost] = []string{"host0", r.ContactID}
	r2 := r
	r2.ContactID, r2.Role = "mod1", ParticipantRoleModerator
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r2)
	require.ErrorIs(t, err, ErrDemoCohostLimit)
	r.Role = ParticipantRoleModerator // the co-host becomes the moderator: still one
	_, err = f.GrantStaffRoleByCode(t.Context(), organiser, r)
	require.NoError(t, err)
	g, gh, gr := holdersSeed(t, &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo})
	gh.holders[ParticipantRoleHost] = holderIDs("h", 5)
	_, err = g.GrantStaffRoleByCode(t.Context(), organiser, gr)
	require.NoError(t, err)
}

// AC viewer-cannot-send and viewer-role-removed: a viewer enters as kind
// viewer (Meetingus issues the no-send token for it); without the role the
// next entry is refused.
func TestAC_ViewerRoomEntry(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	putShow(t, db, testShow, &dbo4amastage.ShowDbo{State: dbo4amastage.ShowStateLive, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
	access := RoomMemberAccess{Member: true, ContactID: "c-viewer", Roles: []string{ParticipantRoleViewer}}
	f := NewFacade(db, Options{RoomMemberAccess: memberReadFunc(func(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) (RoomMemberAccess, error) {
		return access, nil
	})})
	d, err := f.RoomEntry(t.Context(), db, testShow, "u-viewer")
	require.NoError(t, err)
	require.True(t, d.Allowed)
	require.Equal(t, RoomKindViewer, d.Kind)
	require.NoError(t, d.Validate())
	access.Roles = nil
	d, err = f.RoomEntry(t.Context(), db, testShow, "u-viewer")
	require.NoError(t, err)
	require.False(t, d.Allowed)
	for state, reason := range map[string]string{dbo4amastage.ShowStateEnded: RoomRefusedEnded, dbo4amastage.ShowStateCancelled: RoomRefusedCancelled} {
		access.Roles = []string{ParticipantRoleViewer}
		putShow(t, db, testShow, &dbo4amastage.ShowDbo{State: state, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})
		d, err = f.RoomEntry(t.Context(), db, testShow, "u-viewer")
		require.NoError(t, err)
		require.Equal(t, reason, d.Reason)
	}
	require.Empty(t, viewerContact([]string{ParticipantRoleViewer}, ""))
}

// demoCaps reads the show's counters only.
func TestDemoCapsLeft(t *testing.T) {
	live := &dbo4amastage.ShowDbo{State: dbo4amastage.ShowStateLive, CallInsAired: 1, VideoQuestionsPlayed: 3, Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo, Demo: true}}
	require.Equal(t, &DemoCaps{VideoQuestionsLeft: 0, GuestsLeft: 1}, demoCaps(live))
	require.Nil(t, demoCaps(&dbo4amastage.ShowDbo{State: dbo4amastage.ShowStateLive}))
	withDemoCaps(nil, live) // no answer, no panic
}

// AC demo-one-destination (L38): a demo with a second destination is a bad
// request and nothing is written.
func TestAC_DemoOneDestination(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	v.f.streamer = simulcastStreamer{v.stream}
	second := StreamTarget{URL: "rtmp://b.example.test/live", Key: "other-key"}
	r := v.req()
	r.SecondTarget = &second
	if _, err := v.f.StartVideoShow(t.Context(), organiser, r); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	if s := v.stored(); s.State != dbo4amastage.ShowStateScheduled || len(v.room.closes) != 0 {
		t.Fatalf("%+v", s)
	}
}

type simulcastStreamer struct{ *fakeStreamer }

func (simulcastStreamer) ValidateSimulcast(_, _ StreamTarget) error { return nil }

// AC caps-hold, guests part: a demo airs at most 2 call-in guests; each
// accepted turn increments callInsAired.
func TestAC_CapsHold_Guests(t *testing.T) {
	e, _, p, r := callerPromptEnv(t)
	key := dal4amastage.NewShowKey(testShow)
	s := readRecord[dbo4amastage.ShowDbo](t, e.db, key)
	s.Level, s.CallInsAired = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo, Demo: true}, DemoMaxGuests
	e.setRecord(key, s)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); !errors.Is(err, ErrDemoGuestLimit) {
		t.Fatal("prompt:", err)
	}
	s.CallInsAired = 1
	e.setRecord(key, s)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
		t.Fatal(err)
	}
	r.Rev = p.st.Rev
	s.CallInsAired = DemoMaxGuests // another guest aired meanwhile: accept checks again
	e.setRecord(key, s)
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrDemoGuestLimit) {
		t.Fatal(err)
	}
	if got := readRecord[dbo4amastage.ShowDbo](t, e.db, key); got.CallInsAired != DemoMaxGuests || e.person(viewer1.UserID).CallIn.State == "accepted" {
		t.Fatal("a refused accept changed the show")
	}
	s.CallInsAired = 1
	e.setRecord(key, s)
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal(err)
	}
	if got := readRecord[dbo4amastage.ShowDbo](t, e.db, key); got.CallInsAired != 2 {
		t.Fatal(got.CallInsAired)
	}
}

// AC caps-hold through PresentQuestion: the third clip of a demo is refused
// and the board is unchanged.
func TestAC_CapsHold_PresentThirdClip(t *testing.T) {
	e := newEnv(t)
	e.createShow()
	e.goLive()
	qs := e.approvedQuestions(3)
	key := dal4amastage.NewShowKey(testShow)
	s := readRecord[dbo4amastage.ShowDbo](t, e.db, key)
	s.Level = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo, Demo: true}
	e.setRecord(key, s)
	sha := strings.Repeat("b", 64)
	for _, id := range qs {
		qk := dal4amastage.NewQuestionKey(testShow, id)
		q := readRecord[dbo4amastage.QuestionDbo](t, e.db, qk)
		q.TextSource = dbo4amastage.TextSourceViewer
		q.Video = &dbo4amastage.QuestionVideo{ClipKey: "k", Seconds: 5, Bytes: 10, ClipTag: "t", StillTag: "t", ClipSha: sha, StillSha: sha}
		e.setRecord(qk, q)
	}
	for _, id := range qs[:2] {
		e.clock.tick()
		if _, err := e.f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if got := readRecord[dbo4amastage.ShowDbo](t, e.db, key); got.VideoQuestionsPlayed != 2 {
		t.Fatal(got.VideoQuestionsPlayed)
	}
	e.clock.tick()
	if _, err := e.f.HideQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: qs[1]}); err != nil {
		t.Fatal(err)
	}
	e.clock.tick()
	if _, err := e.f.PresentQuestion(t.Context(), hostUser, QuestionRequest{Show: testShow, QuestionID: qs[2]}); !errors.Is(err, ErrDemoVideoQuestionLimit) {
		t.Fatal(err)
	}
	if got := readRecord[dbo4amastage.ShowDbo](t, e.db, key); got.VideoQuestionsPlayed != 2 {
		t.Fatal("hiding or a refusal changed the count", got.VideoQuestionsPlayed)
	}
	// a fault reading the show is returned
	_ = e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := presentClip(ctx, tx, dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "sh_aaaaaaaaaaaaaaaaaaaa"}, &dbo4amastage.QuestionDbo{Video: &dbo4amastage.QuestionVideo{}})
		require.ErrorIs(t, err, ErrShowNotFound)
		return nil
	})
}
