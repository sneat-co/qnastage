// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/meetingus/backend/contract4meetingus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// fakeCaptions is Meetingus's caption store in memory: every change goes
// through Meetingus's own CaptionChange.Apply, and the store adds what the
// room does (the rev check, Rev+1, UpdatedAt, UpdatedBy, the rejoin stamp),
// so the fixtures pin the real rules.
type fakeCaptions struct {
	byUser map[string]contract4meetingus.Caption
	now    func() time.Time
	err    error
	calls  []string
}

func newFakeCaptions(now func() time.Time) *fakeCaptions {
	return &fakeCaptions{byUser: map[string]contract4meetingus.Caption{}, now: now}
}

// fromMeetingus is the port's Caption for userID's stored caption.
func fromMeetingus(userID string, c contract4meetingus.Caption) Caption {
	effective, _ := c.Effective()
	return Caption{UserID: userID, UserLine: c.UserLine, ModeratorLine: c.ModeratorLine, Agreed: c.Agreed, Effective: effective,
		State: string(c.State), Rev: c.Rev, UpdatedAt: c.UpdatedAt, UpdatedBy: c.UpdatedBy, RejoinRequestedAt: c.RejoinRequestedAt}
}

func (c *fakeCaptions) apply(ch contract4meetingus.CaptionChange) (Caption, error) {
	c.calls = append(c.calls, string(ch.Action)+":"+string(ch.Actor)+":"+ch.UserID)
	if c.err != nil {
		return Caption{}, c.err
	}
	cur, ok := c.byUser[ch.UserID]
	var stored *contract4meetingus.Caption
	if ok {
		stored = &cur
	}
	next, changed, err := ch.Apply(stored)
	if err != nil {
		return Caption{}, err
	}
	if !changed {
		return fromMeetingus(ch.UserID, cur), nil // a retried change is a no-op
	}
	if ch.Rev != cur.Rev {
		return Caption{}, contract4meetingus.ErrCaptionStale
	}
	next.Rev, next.UpdatedAt, next.UpdatedBy = cur.Rev+1, c.now(), ch.By
	if ch.Action == contract4meetingus.CaptionRequestRejoin {
		at := next.UpdatedAt
		next.RejoinRequestedAt = &at
	}
	c.byUser[ch.UserID] = next
	return fromMeetingus(ch.UserID, next), nil
}

func (c *fakeCaptions) Get(_ context.Context, _ dal4qnastage.ShowRef, userID string) (Caption, error) {
	c.calls = append(c.calls, "get:"+userID)
	if c.err != nil {
		return Caption{}, c.err
	}
	got, ok := c.byUser[userID]
	if !ok {
		return Caption{}, ErrCaptionNotFound
	}
	return fromMeetingus(userID, got), nil
}

func (c *fakeCaptions) List(context.Context, dal4qnastage.ShowRef) ([]Caption, error) {
	c.calls = append(c.calls, "list")
	if c.err != nil {
		return nil, c.err
	}
	var out []Caption
	for _, uid := range []string{guestID, hostUser.UserID, organiser.UserID, viewer1.UserID} {
		if got, ok := c.byUser[uid]; ok {
			out = append(out, fromMeetingus(uid, got))
		}
	}
	return out, nil
}

func (c *fakeCaptions) Set(_ context.Context, _ dal4qnastage.ShowRef, ch CaptionChange) (Caption, error) {
	return c.apply(contract4meetingus.CaptionChange{UserID: ch.UserID, By: ch.ActorUserID, Actor: contract4meetingus.CaptionActor(ch.Actor),
		Action: contract4meetingus.CaptionSetLine, Line: ch.Line, Rev: ch.Rev})
}

func (c *fakeCaptions) decide(d CaptionDecision, action contract4meetingus.CaptionAction) (Caption, error) {
	return c.apply(contract4meetingus.CaptionChange{UserID: d.UserID, By: d.ActorUserID, Actor: contract4meetingus.CaptionActor(d.Actor), Action: action, Rev: d.Rev})
}

func (c *fakeCaptions) Accept(_ context.Context, _ dal4qnastage.ShowRef, d CaptionDecision) (Caption, error) {
	return c.decide(d, contract4meetingus.CaptionAccept)
}

func (c *fakeCaptions) Reject(_ context.Context, _ dal4qnastage.ShowRef, d CaptionDecision) (Caption, error) {
	return c.decide(d, contract4meetingus.CaptionReject)
}

func (c *fakeCaptions) RequestRejoin(_ context.Context, _ dal4qnastage.ShowRef, d CaptionDecision) (Caption, error) {
	return c.decide(d, contract4meetingus.CaptionRequestRejoin)
}

const guestID = "u_guest1"

// agreedCaption is a stored caption the person set themselves.
func agreedCaption(line, by string) contract4meetingus.Caption {
	return contract4meetingus.Caption{UserLine: line, Agreed: line, State: contract4meetingus.CaptionAgreed, Rev: 1, UpdatedAt: friStart, UpdatedBy: by}
}

// newCaptionEnv is a video show whose room admits guestID (an invited
// guest) and hostUser (a host): both may be on air. The organiser (the
// Space's owner) enters backstage, modUser is a moderator, viewer1 nobody.
func newCaptionEnv(t *testing.T) (*videoEnv, *fakeCaptions) {
	t.Helper()
	v := newVideoEnv(t)
	roles := defaultRoles()
	roles.roles[guestID] = []string{ParticipantRoleGuest}
	v.f.roles = roles
	spaceRoles := defaultSpaceRoles()
	spaceRoles.roles[hostUser.UserID] = []string{SpaceRoleContributor}
	spaceRoles.roles[guestID] = []string{SpaceRoleContributor}
	v.f.spaceRoles = spaceRoles
	contacts := allContacts()
	contacts.ids[guestID] = "c-guest"
	v.f.contacts = contacts
	caps := newFakeCaptions(v.clock.now)
	v.f.captions = caps
	v.f.callInTurns = &stageFake{st: CallInTurnStage{OnAir: []string{hostUser.UserID}}}
	v.f.broadcastWithdrawal = &consentFake{of: map[string]BroadcastConsentSnapshot{}}
	return v, caps
}

// onStage puts guestID on the stage (with the host) with the given broadcast
// consent.
func onStage(v *videoEnv, consent BroadcastConsentSnapshot) {
	v.f.callInTurns.(*stageFake).st.OnAir = []string{hostUser.UserID, guestID}
	v.f.broadcastWithdrawal.(*consentFake).of[guestID] = consent
}

func TestCaptionLineAndDefault(t *testing.T) {
	line, err := CaptionLine("  Alex T - Founder of QnAStage.tv ")
	require.NoError(t, err)
	require.Equal(t, "Alex T - Founder of QnAStage.tv", line)
	line, err = CaptionLine("René")
	require.NoError(t, err)
	require.Equal(t, "René", line, "NFC")
	for _, bad := range []string{"", "   ", strings.Repeat("a", 49), "two\nlines", "zero\u200bwidth", "---"} {
		_, err := CaptionLine(bad)
		require.ErrorIs(t, err, ErrBadRequest, bad)
	}
	_, err = CaptionLine("A" + strings.Repeat("👍🏽", 47))
	require.NoError(t, err, "48 grapheme clusters fit")
	require.Equal(t, "Alex Trakhimenok", DefaultCaption(" Alex\tTrakhimenok ", "u1"))
	require.Equal(t, "u1", DefaultCaption("", "u1"))
	require.Equal(t, "u1", DefaultCaption("\u200b", "u1"))
	require.Equal(t, strings.Repeat("é", 48), DefaultCaption(strings.Repeat("é", 60), "u1"))
	require.Equal(t, "A"+strings.Repeat("👍🏽", 47), DefaultCaption("A"+strings.Repeat("👍🏽", 50), "u1"), "cut on a grapheme boundary")
	require.Empty(t, DefaultCaption("", ""))
}

// R4d with Meetingus's rules: the moderator's line is effective at once and
// waits for the person; a rejection blocks entry, and then nobody asks the
// person to rejoin (B1); a moderator never rejects; only the host asks for
// a rejoin, and only for an agreed line.
func TestShowCaptionFlow(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	caps.byUser[guestID] = agreedCaption("Guest One", guestID)
	guest := Caller{UserID: guestID}
	at := func(rev int, userID ...string) CaptionRequest {
		r := CaptionRequest{Code: v.code, Rev: rev}
		if len(userID) > 0 {
			r.UserID = userID[0]
		}
		return r
	}

	own, err := v.f.ShowCaption(ctx, guest, at(0))
	require.NoError(t, err)
	require.Equal(t, "Guest One", own.Agreed)
	require.True(t, own.Mine)
	require.True(t, own.OnAir)
	require.False(t, own.OnStream, "backstage: not on the picture")

	set := at(1, guestID)
	set.Line = "Guest One - Chef"
	c, err := v.f.SetShowCaption(ctx, organiser, set)
	require.NoError(t, err)
	require.Equal(t, CaptionAwaitingUser, c.State)
	require.Equal(t, "Guest One - Chef", c.Effective, "the moderator's line is effective at once")
	c, err = v.f.SetShowCaption(ctx, organiser, set)
	require.NoError(t, err, "a retried change is a no-op")
	require.Equal(t, 2, c.Rev)
	v.clock.tick()
	stale := set
	stale.Line = "Guest One - Cook"
	_, err = v.f.SetShowCaption(ctx, organiser, stale)
	require.ErrorIs(t, err, ErrStale, "a stale revision changes nothing")

	c, err = v.f.RejectShowCaption(ctx, guest, at(2))
	require.NoError(t, err)
	require.Equal(t, CaptionRejectedByUser, c.State)
	v.clock.tick()
	_, err = v.f.RequestCaptionRejoin(ctx, organiser, at(3, guestID))
	require.ErrorIs(t, err, ErrInvalidState, "no rejoin while rejected: it would be a kick")
	_, err = v.f.RejectShowCaption(ctx, organiser, at(3, guestID))
	require.ErrorIs(t, err, ErrBadRequest, "a moderator proposes another line instead")

	v.clock.tick()
	c, err = v.f.AcceptShowCaption(ctx, organiser, at(3, guestID))
	require.NoError(t, err, "the moderator accepts the person's line")
	require.Equal(t, CaptionAgreed, c.State)
	require.Equal(t, "Guest One", c.Agreed)

	v.clock.tick()
	c, err = v.f.RequestCaptionRejoin(ctx, organiser, at(4, guestID))
	require.NoError(t, err)
	require.NotNil(t, c.RejoinRequestedAt)
	require.Equal(t, c.UpdatedAt, *c.RejoinRequestedAt)
	require.Equal(t, 5, c.Rev)
	again, err := v.f.RequestCaptionRejoin(ctx, organiser, at(4, guestID))
	require.NoError(t, err, "the same request again is a no-op")
	require.Equal(t, c, again)

	_, err = v.f.RequestCaptionRejoin(ctx, guest, at(5))
	require.ErrorIs(t, err, ErrBadRequest, "one's own Apply now is a client rejoin")
	_, err = v.f.RequestCaptionRejoin(ctx, guest, at(5, "u_other"))
	require.ErrorIs(t, err, ErrForbidden)
	_, err = v.f.RequestCaptionRejoin(ctx, modUser, at(5, guestID))
	require.ErrorIs(t, err, ErrForbidden, "R4f: the person or the host decides")
}

// M4: a person who rejected the moderator's line accepts it later.
func TestShowCaptionAcceptAfterReject(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	caps.byUser[guestID] = contract4meetingus.Caption{UserLine: "Guest", ModeratorLine: "Guest - Chef", State: contract4meetingus.CaptionRejectedByUser, Rev: 3, UpdatedAt: friStart, UpdatedBy: guestID}
	c, err := v.f.AcceptShowCaption(ctx, Caller{UserID: guestID}, CaptionRequest{Code: v.code, Rev: 3})
	require.NoError(t, err)
	require.Equal(t, CaptionAgreed, c.State)
	require.Equal(t, "Guest - Chef", c.Agreed)
	v.clock.tick()
	_, err = v.f.AcceptShowCaption(ctx, Caller{UserID: guestID}, CaptionRequest{Code: v.code, Rev: 1})
	require.NoError(t, err, "accepting again is a no-op")
	v.clock.tick()
	_, err = v.f.RejectShowCaption(ctx, Caller{UserID: guestID}, CaptionRequest{Code: v.code, Rev: 4})
	require.ErrorIs(t, err, ErrInvalidState, "nothing to reject once agreed")
}

// M1, M10: who may write whose caption.
func TestShowCaptionWriters(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	line := func(userID, l string) CaptionRequest {
		return CaptionRequest{Code: v.code, UserID: userID, Line: l}
	}
	c, err := v.f.SetShowCaption(ctx, hostUser, line("", "Host One"))
	require.NoError(t, err, "a host is on air and sets their own line")
	require.Equal(t, CaptionAgreed, c.State)
	_, err = v.f.SetShowCaption(ctx, modUser, CaptionRequest{Code: v.code, UserID: hostUser.UserID, Line: "Host", Rev: 1})
	require.ErrorIs(t, err, ErrForbidden, "a moderator does not change a host's line")
	_, err = v.f.SetShowCaption(ctx, modUser, line(guestID, "Guest - Chef"))
	require.NoError(t, err, "a moderator sets a guest's line")
	_, err = v.f.SetShowCaption(ctx, modUser, line("", "Mod"))
	require.ErrorIs(t, err, ErrForbidden, "a moderator works backstage: no caption")
	_, err = v.f.SetShowCaption(ctx, organiser, line(viewer1.UserID, "Viewer"))
	require.ErrorIs(t, err, ErrForbidden, "a viewer is never on air")
	v.clock.tick()
	_, err = v.f.SetShowCaption(ctx, organiser, line(hostUser.UserID, "Host One - Founder"))
	require.ErrorIs(t, err, ErrStale, "a host may change a co-host's line (rev 0 is stale)")
	v.clock.tick()
	_, err = v.f.SetShowCaption(ctx, organiser, line(guestID, "Guest - Cook"))
	require.ErrorIs(t, err, ErrStale)
	_, err = v.f.SetShowCaption(ctx, organiser, line(guestID, "Guest - Baker"))
	require.ErrorIs(t, err, ErrTooFast, "one caption change a second")

	rows, err := v.f.ShowCaptionsByCode(ctx, hostUser, v.code)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, guestID, rows[0].UserID)
	require.True(t, rows[0].OnAir)
	require.False(t, rows[0].Host)
	require.False(t, rows[0].Mine)
	require.True(t, rows[1].Mine)
	require.True(t, rows[1].Host)
	require.True(t, rows[1].OnAir)
	caps.byUser[organiser.UserID] = agreedCaption("Org", organiser.UserID)
	rows, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.False(t, rows[2].OnAir, "the organiser works backstage")
	require.True(t, rows[2].Host)
	caps.byUser = map[string]contract4meetingus.Caption{viewer1.UserID: {}}
	rows, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, []CaptionRow{}, rows, "only stored captions")
}

// m5: without both role ports a person counts as host level, so a
// moderator's write fails closed.
func TestIsHostLevelFailsClosed(t *testing.T) {
	v, _ := newCaptionEnv(t)
	v.f.spaceRoles = nil
	host, err := v.f.isHostLevel(t.Context(), v.show, guestID)
	require.NoError(t, err)
	require.True(t, host)
	v, _ = newCaptionEnv(t)
	v.f.roles = nil
	host, _ = v.f.isHostLevel(t.Context(), v.show, guestID)
	require.True(t, host)
}

// On the stream: the host always; a guest only on stage with consent "yes".
func TestCaptionPeopleOnStream(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	caps.byUser[guestID] = agreedCaption("Guest", guestID)
	people := func() map[string]captionPerson {
		p, err := v.f.captionPeople(ctx, v.show, []string{hostUser.UserID, guestID, viewer1.UserID})
		require.NoError(t, err)
		return p
	}
	require.Equal(t, map[string]captionPerson{hostUser.UserID: {true, true}, guestID: {true, false}, viewer1.UserID: {}}, people())
	onStage(v, BroadcastConsentSnapshot{})
	require.False(t, people()[guestID].onStream, "on stage without consent: not broadcast")
	onStage(v, consentYes)
	require.True(t, people()[guestID].onStream)
	stage := v.f.callInTurns.(*stageFake)
	stage.st.OnAir = []string{guestID}
	require.False(t, people()[hostUser.UserID].onStream, "a host off the stage is not on the picture")
	stage.st.OnAir = []string{hostUser.UserID, guestID}
	stage.readErr = ErrRoomUnavailable
	require.False(t, people()[guestID].onStream, "no room yet: nobody on stage")
	stage.readErr = errFault
	_, err := v.f.captionPeople(ctx, v.show, []string{guestID})
	require.ErrorIs(t, err, errFault)
	stage.readErr = nil
	v.f.broadcastWithdrawal.(*consentFake).err = errFault
	_, err = v.f.captionPeople(ctx, v.show, []string{guestID})
	require.ErrorIs(t, err, errFault)
	_, err = v.f.ShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID})
	require.ErrorIs(t, err, errFault)
	v.f.broadcastWithdrawal = nil
	require.False(t, people()[guestID].onStream, "no consent port: not on the stream")
	require.True(t, people()[hostUser.UserID].onStream)
	v.f.callInTurns = nil
	require.False(t, people()[hostUser.UserID].onStream, "no stage port: nobody on the picture")
}

// failingRoles answers like inner for the first ok calls, then fails.
type failingRoles struct {
	inner ParticipantRoles
	ok    int
	n     *int
}

func (r failingRoles) ParticipantRoles(ctx context.Context, s coretypes.SpaceID, show, uid string) ([]string, error) {
	*r.n++
	if *r.n > r.ok {
		return nil, errFault
	}
	return r.inner.ParticipantRoles(ctx, s, show, uid)
}

// Every port read a caption step makes may fail: the step answers it.
func TestShowCaptionPortFaults(t *testing.T) {
	ctx := t.Context()
	for ok := 0; ok < 8; ok++ {
		v, caps := newCaptionEnv(t)
		caps.byUser[guestID] = agreedCaption("Guest", guestID)
		caps.byUser[hostUser.UserID] = agreedCaption("Host", hostUser.UserID)
		roles := v.f.roles
		n := 0
		fail := func() { n = 0; v.f.roles = failingRoles{inner: roles, ok: ok, n: &n} }
		steps := []func() error{
			func() error { _, err := v.f.ShowCaptionsByCode(ctx, organiser, v.code); return err },
			func() error {
				_, err := v.f.SetShowCaption(ctx, modUser, CaptionRequest{Code: v.code, UserID: guestID, Line: "G", Rev: 1})
				return err
			},
			func() error {
				_, err := v.f.RequestCaptionRejoin(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID, Rev: 1})
				return err
			},
			func() error {
				return v.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: v.code, UserID: guestID, Visible: true})
			},
		}
		for i, step := range steps {
			fail()
			v.clock.tick()
			err := step()
			require.Truef(t, err == nil || errors.Is(err, errFault) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrInvalidState), "ok=%d step %d: %v", ok, i, err)
		}
	}
}

func TestShowCaptionRefusals(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	guest := Caller{UserID: guestID}
	other := CaptionRequest{Code: v.code, UserID: "u_someone"}

	_, err := v.f.ShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = v.f.ShowCaptionsByCode(ctx, Caller{}, v.code)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrCaptionNotFound)
	_, err = v.f.SetShowCaption(ctx, guest, CaptionRequest{Code: v.code, Line: ""})
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = v.f.ShowCaption(ctx, guest, other)
	require.ErrorIs(t, err, ErrForbidden, "only staff act on someone else's caption")
	_, err = v.f.ShowCaptionsByCode(ctx, guest, v.code)
	require.ErrorIs(t, err, ErrForbidden)
	_, err = v.f.ShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: "bad id!"})
	require.ErrorIs(t, err, ErrBadRequest)
	_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: "zzzzzz"})
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = v.f.ShowCaptionsByCode(ctx, organiser, "zzzzzz")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = v.f.RejectShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrUnauthenticated)

	for in, want := range map[error]error{
		errors.New("store said key=x"):          ErrCaptionsUnavailable,
		context.Canceled:                        ErrTryAgain,
		context.DeadlineExceeded:                ErrTryAgain,
		ErrBadRequest:                           ErrBadRequest,
		contract4meetingus.ErrCaptionStale:      ErrStale,
		contract4meetingus.ErrCaptionTransition: ErrInvalidState,
		contract4meetingus.ErrCaptionInvalid:    ErrBadRequest,
		ErrStale:                                ErrStale,
		ErrCaptionNotFound:                      ErrCaptionNotFound,
	} {
		caps.err = in
		_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
		require.ErrorIs(t, err, want)
		_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
		require.ErrorIs(t, err, want)
		v.clock.tick()
		_, err = v.f.SetShowCaption(ctx, guest, CaptionRequest{Code: v.code, Line: "x"})
		require.ErrorIs(t, err, want)
		v.clock.tick()
		_, err = v.f.AcceptShowCaption(ctx, guest, CaptionRequest{Code: v.code})
		require.ErrorIs(t, err, want)
		v.clock.tick()
		_, err = v.f.RequestCaptionRejoin(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID})
		require.ErrorIs(t, err, want)
	}
	caps.err = nil
	caps.byUser[guestID] = agreedCaption("Guest", guestID)
	_, err = v.f.SetShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code, Line: "x"})
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = v.f.AcceptShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrUnauthenticated)

	// The rejoin request itself fails at the store.
	v.clock.tick()
	v.f.captions = rejoinFails{caps}
	_, err = v.f.RequestCaptionRejoin(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID, Rev: 1})
	require.ErrorIs(t, err, ErrCaptionsUnavailable)

	v.f.captions = nil
	_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrCaptionsUnavailable)
	_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.ErrorIs(t, err, ErrCaptionsUnavailable)
}

type rejoinFails struct{ *fakeCaptions }

func (rejoinFails) RequestRejoin(context.Context, dal4qnastage.ShowRef, CaptionDecision) (Caption, error) {
	return Caption{}, errFault
}

type fakeTitles struct {
	title string
	err   error
}

func (t fakeTitles) UserTitle(context.Context, string) (string, error) { return t.title, t.err }

// R4b: an admitted on-air person's default caption is their title, else
// their ID; a backstage kind gets none.
func TestRoomEntryDefaultCaption(t *testing.T) {
	v, _ := newCaptionEnv(t)
	decide := func(userID string) RoomEntryDecision {
		var d RoomEntryDecision
		require.NoError(t, v.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			var err error
			d, err = v.f.RoomEntry(ctx, tx, v.show, userID)
			return err
		}))
		require.True(t, d.Allowed)
		require.NoError(t, d.Validate())
		return d
	}
	require.Empty(t, decide(hostUser.UserID).DefaultCaption, "no titles port: Meetingus starts from the user ID")
	v.f.userTitles = fakeTitles{title: "Alex Trakhimenok"}
	require.Equal(t, "Alex Trakhimenok", decide(hostUser.UserID).DefaultCaption)
	require.Empty(t, decide(organiser.UserID).DefaultCaption, "the organiser works backstage")
	v.f.userTitles = fakeTitles{err: errFault}
	require.Equal(t, guestID, decide(guestID).DefaultCaption)

	long := RoomEntryDecision{Allowed: true, Kind: RoomKindHost, ContactID: "c", ValidUntil: friStart, MaxDevices: 1, DefaultCaption: strings.Repeat("a", 49)}
	require.ErrorIs(t, long.Validate(), ErrInvalidRoomDecision)
	long.DefaultCaption = "two\nlines"
	require.ErrorIs(t, long.Validate(), ErrInvalidRoomDecision)
	require.ErrorIs(t, RoomEntryDecision{Reason: RoomRefusedNotFound, DefaultCaption: "x"}.Validate(), ErrInvalidRoomDecision)
}

type fakeInstances struct {
	ids StreamInstanceIDs
	err error
}

func (d fakeInstances) StreamInstanceIDs(context.Context, dal4qnastage.ShowRef) (StreamInstanceIDs, error) {
	return d.ids, d.err
}

const (
	landscapeInstance = "6f1c3e2a-4444-5aaa-8bbb-0123456789ab"
	portraitInstance  = "6f1c3e2a-5555-5aaa-8bbb-0123456789ab"
)

// A15: the host board names the live stream's instances; the portrait one
// only for a vertical show; a failed read or a non-UUID leaves it out.
func TestHostBoardStreamInstances(t *testing.T) {
	ctx := t.Context()
	v, _ := newPictureEnv(t)
	r := v.channelReq("d7Qa2m", "dV3r9x")
	r.Vertical = true
	_, err := v.f.StartVideoShow(ctx, organiser, r)
	require.NoError(t, err)
	board, err := v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Nil(t, board.StreamInstances, "no port")
	v.f.streamInstances = fakeInstances{ids: StreamInstanceIDs{Landscape: landscapeInstance, Portrait: portraitInstance}}
	board, err = v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, &StreamInstanceIDs{Landscape: landscapeInstance, Portrait: portraitInstance}, board.StreamInstances)
	v.f.streamInstances = fakeInstances{ids: StreamInstanceIDs{Landscape: landscapeInstance, Portrait: "rtmp://x"}}
	board, _ = v.f.HostBoardByCode(ctx, organiser, v.code)
	require.Equal(t, &StreamInstanceIDs{Landscape: landscapeInstance}, board.StreamInstances)
	for _, bad := range []fakeInstances{{err: errFault}, {ids: StreamInstanceIDs{Landscape: "nope"}}} {
		v.f.streamInstances = bad
		board, err = v.f.HostBoardByCode(ctx, organiser, v.code)
		require.NoError(t, err)
		require.Nil(t, board.StreamInstances)
	}

	// Not vertical: no portrait ID; live without a stream: nothing.
	p := newVideoEnv(t)
	p.f.streamInstances = fakeInstances{ids: StreamInstanceIDs{Landscape: landscapeInstance, Portrait: portraitInstance}}
	_, err = p.f.StartVideoShow(ctx, organiser, p.req())
	require.NoError(t, err)
	board, _ = p.f.HostBoardByCode(ctx, organiser, p.code)
	require.Equal(t, &StreamInstanceIDs{Landscape: landscapeInstance}, board.StreamInstances)
	n := newVideoEnv(t)
	n.f.streamInstances = p.f.streamInstances
	nr := n.req()
	nr.Target = nil
	_, err = n.f.StartVideoShow(ctx, organiser, nr)
	require.NoError(t, err)
	board, err = n.f.HostBoardByCode(ctx, organiser, n.code)
	require.NoError(t, err)
	require.Nil(t, board.StreamInstances)
	require.Equal(t, dbo4qnastage.StreamModeNone, board.StreamMode)
}
