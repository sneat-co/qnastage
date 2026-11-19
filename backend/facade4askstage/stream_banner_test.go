// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/sneat-co/meetingus/backend/contract4meetingus"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

type bannerStreamer struct {
	*fakeStreamer
	banners []StreamBanner
	err     error
}

func (b *bannerStreamer) SetStreamBanner(_ context.Context, _ dal4askstage.ShowRef, banner StreamBanner) error {
	b.banners = append(b.banners, banner)
	return b.err
}

// A16: the host features an on-air person: their agreed caption is the
// title, with no subtitle; hiding names nobody. The caller is authorized
// before the request is checked.
func TestSetStreamBanner(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	caps.byUser[guestID] = agreedCaption("Guest One - Chef", guestID)
	feature := func(userID string) StreamBannerRequest {
		return StreamBannerRequest{Code: v.code, UserID: userID, Visible: true}
	}
	hide := StreamBannerRequest{Code: v.code}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrInvalidState, "backstage: not on the picture")
	onStage(v, BroadcastConsentSnapshot{})
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrInvalidState, "on stage without consent: not broadcast")
	onStage(v, consentYes)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrInvalidState, "not live yet")
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrRoomUnavailable, "no capability")
	b := &bannerStreamer{fakeStreamer: v.stream}
	v.f.streamer = b
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)))
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, hide))
	require.Equal(t, []StreamBanner{{Title: "Guest One - Chef", Visible: true}, {}}, b.banners)
	require.Empty(t, v.f.banners.get(v.show), "hidden: nobody featured")
	b.err = errors.New("provider said key=secret")
	require.Equal(t, ErrStreamFailed, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)))
	require.Empty(t, v.f.banners.get(v.show), "a failed feature is not remembered")
	b.err = nil

	for _, bad := range []StreamBannerRequest{feature(""), feature("bad id!"), {Code: v.code, UserID: guestID}} {
		require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, bad), ErrBadRequest)
	}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(viewer1.UserID)), ErrInvalidState, "only an on-air-capable person")
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(hostUser.UserID)), ErrCaptionNotFound)
	caps.byUser[hostUser.UserID] = contract4meetingus.Caption{UserLine: "Host", ModeratorLine: "Host - Chef", State: contract4meetingus.CaptionAwaitingUser, Rev: 2, UpdatedAt: friStart, UpdatedBy: organiser.UserID}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(hostUser.UserID)), ErrInvalidState, "no agreed line yet")
	caps.byUser[hostUser.UserID] = agreedCaption("two\nlines", hostUser.UserID)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(hostUser.UserID)), ErrInvalidState, "a stored line breaking the banner rule")
	captions := v.f.captions
	v.f.captions = nil
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrCaptionsUnavailable)
	v.f.captions = captions

	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, Caller{}, feature(guestID)), ErrUnauthenticated)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: "zzzzzz"}), ErrShowNotFound)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, viewer1, feature("bad id!")), ErrForbidden, "authorized before the request is checked")
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, modUser, feature(guestID)), ErrForbidden, "moderators do not change the stream")
	roles := v.f.roles
	v.f.roles = fakeRoles{err: errFault}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, hostUser, feature(guestID)), errFault)
	v.f.roles = roles

	// A show live without a stream has no banner.
	n := newVideoEnv(t)
	nr := n.req()
	nr.Target = nil
	_, err = n.f.StartVideoShow(ctx, organiser, nr)
	require.NoError(t, err)
	require.ErrorIs(t, n.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: n.code}), ErrInvalidState)
	require.Equal(t, dbo4askstage.StreamModeNone, n.stored().Stream.Mode)
}

type bannerDriver struct {
	*coordinatorDriver
	banners []StreamBanner
	err     error
}

func (d *bannerDriver) SetStreamBanner(_ context.Context, _ dal4askstage.ShowRef, b StreamBanner) error {
	d.banners = append(d.banners, b)
	return d.err
}

func TestStreamCoordinatorBanner(t *testing.T) {
	x, d := newCoordinator(t)
	ctx := t.Context()
	require.ErrorIs(t, x.SetStreamBanner(ctx, testShow, StreamBanner{}), ErrRoomUnavailable)
	bd := &bannerDriver{coordinatorDriver: d}
	x.driver = bd
	require.ErrorIs(t, x.SetStreamBanner(ctx, testShow, StreamBanner{}), ErrStreamNotRunning)
	require.NoError(t, x.StartStream(ctx, testShow, coordinatorVideo()))
	require.NoError(t, x.SetStreamBanner(ctx, testShow, StreamBanner{Title: "t", Visible: true}))
	bd.err = errors.New("key=secret")
	err := x.SetStreamBanner(ctx, testShow, StreamBanner{})
	require.ErrorIs(t, err, ErrStreamOperation)
	require.NotContains(t, err.Error(), "secret")
	require.Zero(t, d.stop, "a banner failure never stops the stream")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, x.SetStreamBanner(canceled, testShow, StreamBanner{}), ErrVideoSyncUnresolved)
}

// A storage fault reading the show is returned.
func TestSetStreamBannerReadFault(t *testing.T) {
	v := newVideoEnv(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	require.NoError(t, err)
	v.f.streamer = &bannerStreamer{fakeStreamer: v.stream}
	req := StreamBannerRequest{Code: v.code}
	faults := 0
	for n := 1; n <= 6; n++ {
		v.f.db = &faultyDB{inner: v.db, failAt: n}
		if errors.Is(v.f.SetStreamBannerByCode(t.Context(), organiser, req), errFault) {
			faults++
		}
	}
	require.Positive(t, faults)
}

// A featured guest who leaves the stage (or withdraws consent) loses the
// lower third on the Studio's next caption refresh; a failed hide is tried
// again on the following one.
func TestFeaturedBannerDrops(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	caps.byUser[guestID] = agreedCaption("Guest One", guestID)
	onStage(v, consentYes)
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	b := &bannerStreamer{fakeStreamer: v.stream}
	v.f.streamer = b
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: v.code, UserID: guestID, Visible: true}))
	rows, err := v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.True(t, rows[0].Featured)
	require.True(t, rows[0].OnStream)
	require.Len(t, b.banners, 1)

	v.f.callInTurns.(*stageFake).st.OnAir = nil // off stage
	b.err = errFault
	rows, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.False(t, rows[0].Featured)
	require.Equal(t, guestID, v.f.banners.get(v.show), "the hide failed: tried again next time")
	b.err = nil
	_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, StreamBanner{}, b.banners[len(b.banners)-1])
	require.Empty(t, v.f.banners.get(v.show))

	// A featured person whose caption is gone, on a streamer without the
	// capability, is simply forgotten.
	v.f.banners.set(v.show, "u_gone")
	v.f.streamer = v.stream
	_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Empty(t, v.f.banners.get(v.show))
	v.f.banners.set(v.show, "u_other")
	v.f.banners.clearIf(v.show, "u_gone")
	require.Equal(t, "u_other", v.f.banners.get(v.show))
}

// A8: the public show page names the people on the picture by their agreed
// caption; an answer is kept OnStreamTTL per show.
func TestOnStreamByCode(t *testing.T) {
	ctx := t.Context()
	v, caps := newCaptionEnv(t)
	later := func() { v.clock.t = v.clock.t.Add(OnStreamTTL) }
	caps.byUser[guestID] = agreedCaption("Guest One", guestID)
	caps.byUser[hostUser.UserID] = agreedCaption("Host One", hostUser.UserID)
	caps.byUser[organiser.UserID] = agreedCaption("Org", organiser.UserID)
	caps.byUser[viewer1.UserID] = contract4meetingus.Caption{}
	a, err := v.f.OnStreamByCode(ctx, v.code)
	require.NoError(t, err)
	require.Equal(t, []string{}, a.Lines, "not live")
	_, err = v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	a, _ = v.f.OnStreamByCode(ctx, v.code)
	require.Equal(t, []string{}, a.Lines, "kept for OnStreamTTL")
	later()
	a, err = v.f.OnStreamByCode(ctx, v.code)
	require.NoError(t, err)
	require.Equal(t, []string{"Host One"}, a.Lines, "the guest is backstage, the organiser too")
	onStage(v, consentYes)
	later()
	a, _ = v.f.OnStreamByCode(ctx, v.code)
	require.Equal(t, []string{"Guest One", "Host One"}, a.Lines)
	v.clock.t = v.clock.t.Add(-time.Second)
	a, _ = v.f.OnStreamByCode(ctx, v.code)
	require.Equal(t, []string{"Guest One", "Host One"}, a.Lines, "a clock step back reads again")

	_, err = v.f.OnStreamByCode(ctx, "zzzzzz")
	require.ErrorIs(t, err, ErrShowNotFound)
	later()
	v.f.broadcastWithdrawal.(*consentFake).err = errFault
	_, err = v.f.OnStreamByCode(ctx, v.code)
	require.ErrorIs(t, err, errFault)
	caps.err = errFault
	_, err = v.f.OnStreamByCode(ctx, v.code)
	require.ErrorIs(t, err, ErrCaptionsUnavailable)
	v.f.captions = nil
	a, err = v.f.OnStreamByCode(ctx, v.code)
	require.NoError(t, err)
	require.Empty(t, a.Lines)
	db := v.f.db
	faults := 0
	for n := 1; n <= 4; n++ {
		later()
		v.f.db = &faultyDB{inner: db, failAt: n}
		v.f.codes = newCodeMemory()
		if _, err := v.f.OnStreamByCode(ctx, v.code); errors.Is(err, errFault) {
			faults++
		}
	}
	require.Positive(t, faults)

	// Live without an RTMP stream: no stream, nobody on it.
	n, ncaps := newCaptionEnv(t)
	ncaps.byUser[hostUser.UserID] = agreedCaption("Host One", hostUser.UserID)
	nr := n.req()
	nr.Target = nil
	_, err = n.f.StartVideoShow(ctx, organiser, nr)
	require.NoError(t, err)
	a, err = n.f.OnStreamByCode(ctx, n.code)
	require.NoError(t, err)
	require.Empty(t, a.Lines)
}

func TestOnStreamCacheBound(t *testing.T) {
	c := newOnStreamCache()
	for i := range onStreamCacheMax + 1 {
		c.put(dal4askstage.ShowRef{SpaceID: "s", ShowID: strconv.Itoa(i)}, friStart, &OnStreamAnswer{})
	}
	require.Len(t, c.byShow, 1)
}

// Where a guest leaves the picture the lower third drops at once: taken off
// stage, or broadcast consent withdrawn, and the show's kept on_stream
// answer is forgotten. A failed hide stays remembered (logged) and the next
// caption list read retries it.
func TestFeaturedBannerDropsAtTheChange(t *testing.T) {
	ctx := t.Context()
	e := newStageEnv(t)
	b := &bannerStreamer{fakeStreamer: &fakeStreamer{}}
	e.f.streamer = b
	kept := func() bool { _, ok := e.f.onStream.get(testShow, e.f.clock()); return ok }
	_, err := e.set(true, 3)
	require.NoError(t, err)
	e.f.banners.set(testShow, guestUser.UserID)
	e.f.onStream.put(testShow, e.f.clock(), &OnStreamAnswer{Lines: []string{"Guest"}})
	b.err = errFault
	_, err = e.set(false, 4)
	require.NoError(t, err)
	require.False(t, kept(), "the stage changed: on_stream reads again")
	require.Equal(t, guestUser.UserID, e.f.banners.get(testShow), "the failed hide is remembered")
	b.err = nil
	e.f.captions = newFakeCaptions(e.f.clock)
	_, err = e.f.ShowCaptionsByCode(ctx, organiser, e.code)
	require.NoError(t, err)
	require.Empty(t, e.f.banners.get(testShow), "the next list read retried the hide")
	require.Equal(t, []StreamBanner{{}, {}}, b.banners)

	_, err = e.set(true, 5)
	require.NoError(t, err)
	e.f.banners.set(testShow, guestUser.UserID)
	_, err = e.set(false, 6)
	require.NoError(t, err)
	require.Empty(t, e.f.banners.get(testShow), "hidden at once")
	require.Len(t, b.banners, 3)
	e.f.banners.set(testShow, "u_someone_else")
	_, err = e.set(true, 7)
	require.NoError(t, err)
	_, err = e.set(false, 8)
	require.NoError(t, err)
	require.Len(t, b.banners, 3, "another person's banner stays")

	w, _, _, r := callerPromptEnv(t)
	_, err = w.f.PromptCallInByCode(ctx, hostUser, r)
	require.NoError(t, err)
	w.f.broadcastWithdrawal = withdrawnFixture()
	show, err := w.f.ResolveCode(ctx, r.Code)
	require.NoError(t, err)
	wb := &bannerStreamer{fakeStreamer: &fakeStreamer{}}
	w.f.streamer = wb
	w.f.banners.set(show, viewer1.UserID)
	w.f.onStream.put(show, w.f.clock(), &OnStreamAnswer{})
	_, err = w.f.WithdrawBroadcastConsentByCode(ctx, viewer1, r.Code)
	require.NoError(t, err)
	require.Empty(t, w.f.banners.get(show))
	require.Equal(t, []StreamBanner{{}}, wb.banners)
	_, ok := w.f.onStream.get(show, w.f.clock())
	require.False(t, ok, "consent withdrawn: on_stream reads again")

	var none *onStreamCache
	none.forget(show) // a Facade built without newFacade

	// Removing the featured guest's role hides it at once too.
	g := newStageEnv(t)
	g.f.staffGrants = &revokingFixture{staffFixture: g.b.staffFixture}
	gb := &bannerStreamer{fakeStreamer: &fakeStreamer{}}
	g.f.streamer = gb
	g.stage.st.OnAir = append(g.stage.st.OnAir, guestUser.UserID)
	g.f.banners.set(testShow, guestUser.UserID)
	_, err = g.f.RevokeStaffRoleByCode(ctx, hostUser, StaffGrantRequest{Code: g.code, ContactID: guestContact, Role: ParticipantRoleGuest})
	require.NoError(t, err)
	require.Empty(t, g.f.banners.get(testShow))
	require.Equal(t, []StreamBanner{{}}, gb.banners)
}
