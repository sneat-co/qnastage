package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// holdersFixture is a staff-grant port that counts role holders.
type holdersFixture struct {
	*staffFixture
	holders map[string][]string
	err     error
}

func (h *holdersFixture) RoleHolders(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, role string) ([]string, error) {
	return h.holders[role], h.err
}

func holdersSeed(t *testing.T, level *dbo4askstage.ShowLevel) (*Facade, *holdersFixture, StaffGrantRequest) {
	db, _, p, r := staffSeed(t)
	h := &holdersFixture{staffFixture: p, holders: map[string][]string{}}
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{Code: r.Code, State: dbo4askstage.ShowStateScheduled, Level: level})
	return NewFacade(db, Options{StaffGrants: h}), h, r
}

func holderIDs(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

// AC viewer-cap-20 (askstage-video-without-stream).
func TestAC_ViewerCap20(t *testing.T) {
	f, h, r := holdersSeed(t, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo})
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
	g, _, r2 := holdersSeed(t, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo})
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
	f, h, r := holdersSeed(t, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true})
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
	g, gh, gr := holdersSeed(t, &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo})
	gh.holders[ParticipantRoleHost] = holderIDs("h", 5)
	_, err = g.GrantStaffRoleByCode(t.Context(), organiser, gr)
	require.NoError(t, err)
}

// AC viewer-cannot-send and viewer-role-removed: a viewer enters as kind
// viewer (Meetingus issues the no-send token for it); without the role the
// next entry is refused.
func TestAC_ViewerRoomEntry(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	access := RoomMemberAccess{Member: true, ContactID: "c-viewer", Roles: []string{ParticipantRoleViewer}}
	f := NewFacade(db, Options{RoomMemberAccess: memberReadFunc(func(context.Context, dal.ReadSession, dal4askstage.ShowRef, string) (RoomMemberAccess, error) {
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
	for state, reason := range map[string]string{dbo4askstage.ShowStateEnded: RoomRefusedEnded, dbo4askstage.ShowStateCancelled: RoomRefusedCancelled} {
		access.Roles = []string{ParticipantRoleViewer}
		putShow(t, db, testShow, &dbo4askstage.ShowDbo{State: state, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
		d, err = f.RoomEntry(t.Context(), db, testShow, "u-viewer")
		require.NoError(t, err)
		require.Equal(t, reason, d.Reason)
	}
	require.Empty(t, viewerContact([]string{ParticipantRoleViewer}, ""))
}

// AC caps-hold, video question part: a demo's third clip is refused and
// nothing changes; a typed question is not counted.
func TestAC_CapsHold_VideoQuestions(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	ctx := t.Context()
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}})
	now := time.Now()
	sha := strings.Repeat("a", 64)
	clip := &dbo4askstage.QuestionVideo{ClipKey: "k", Seconds: 5, Bytes: 10, ClipTag: "t", StillTag: "t", ClipSha: sha, StillSha: sha}
	o := &dbo4askstage.OpenDbo{StatusOf: map[string]string{"q1": dbo4askstage.StatusOfFinished, "q2": dbo4askstage.StatusOfHidden, "q3": dbo4askstage.StatusOfFinished, "gone": dbo4askstage.StatusOfFinished}}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for id, q := range map[string]*dbo4askstage.QuestionDbo{
			"q1": {Text: "Q?", TextSource: dbo4askstage.TextSourceViewer, PresentedAt: &now, Video: clip}, "q2": {Text: "Q?", TextSource: dbo4askstage.TextSourceViewer, PresentedAt: &now, Video: clip}, "q3": {Text: "Q?", PresentedAt: &now},
		} {
			if err := tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewQuestionKey(testShow, id), q)); err != nil {
				return err
			}
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewOpenKey(testShow), o))
	}))
	check := func(q *dbo4askstage.QuestionDbo) (err error) {
		_ = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			err = checkDemoClip(ctx, tx, testShow, o, q, "q9")
			return nil
		})
		return err
	}
	require.ErrorIs(t, check(&dbo4askstage.QuestionDbo{Video: clip}), ErrDemoVideoQuestionLimit)
	require.NoError(t, check(&dbo4askstage.QuestionDbo{}))
	f := NewFacade(db, Options{})
	caps := f.demoCaps(ctx, testShow, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive, CallInsAired: 1, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}})
	require.Equal(t, &DemoCaps{VideoQuestionsLeft: 0, GuestsLeft: 1}, caps)
	require.Nil(t, f.demoCaps(ctx, testShow, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive}))
	// only one played: one left
	delete(o.StatusOf, "q2")
	require.NoError(t, check(&dbo4askstage.QuestionDbo{Video: clip}))
	// a regular show plays any number
	putShow(t, db, testShow, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo}})
	o.StatusOf["q2"] = dbo4askstage.StatusOfHidden
	require.NoError(t, check(&dbo4askstage.QuestionDbo{Video: clip}))
	n, err := playedClips(ctx, db, testShow, &dbo4askstage.OpenDbo{}, "")
	require.NoError(t, err)
	require.Zero(t, n)
	// a demo without its open record answers no caps
	other := dal4askstage.ShowRef{SpaceID: testShow.SpaceID, ShowID: "sh_aaaaaaaaaaaaaaaaaaaa"}
	require.Nil(t, f.demoCaps(ctx, other, &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStateLive, Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}}))
}

// AC demo-one-destination (L38): a demo with a second destination is a bad
// request and nothing is written.
func TestAC_DemoOneDestination(t *testing.T) {
	v := newDemoEnv(t)
	v.f.streamer = simulcastStreamer{v.stream}
	second := StreamTarget{URL: "rtmp://b.example.test/live", Key: "other-key"}
	r := v.req()
	r.SecondTarget = &second
	if _, err := v.f.StartVideoShow(t.Context(), organiser, r); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	if s := v.stored(); s.State != dbo4askstage.ShowStateScheduled || len(v.room.closes) != 0 {
		t.Fatalf("%+v", s)
	}
}

type simulcastStreamer struct{ *fakeStreamer }

func (simulcastStreamer) ValidateSimulcast(_, _ StreamTarget) error { return nil }

// AC caps-hold, guests part: a demo airs at most 2 call-in guests; each
// accepted turn increments callInsAired.
func TestAC_CapsHold_Guests(t *testing.T) {
	e, _, p, r := callerPromptEnv(t)
	key := dal4askstage.NewShowKey(testShow)
	s := readRecord[dbo4askstage.ShowDbo](t, e.db, key)
	s.Level, s.CallInsAired = &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Demo: true}, DemoMaxGuests
	e.setRecord(key, s)
	if _, err := e.f.PromptCallInByCode(t.Context(), hostUser, r); err != nil {
		t.Fatal(err)
	}
	r.Rev = p.st.Rev
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); !errors.Is(err, ErrDemoGuestLimit) {
		t.Fatal(err)
	}
	if got := readRecord[dbo4askstage.ShowDbo](t, e.db, key); got.CallInsAired != DemoMaxGuests || e.person(viewer1.UserID).CallIn.State == "accepted" {
		t.Fatal("a refused accept changed the show")
	}
	s.CallInsAired = 1
	e.setRecord(key, s)
	if _, err := e.f.AcceptCallInByCode(t.Context(), viewer1, r); err != nil {
		t.Fatal(err)
	}
	if got := readRecord[dbo4askstage.ShowDbo](t, e.db, key); got.CallInsAired != 2 {
		t.Fatal(got.CallInsAired)
	}
}
