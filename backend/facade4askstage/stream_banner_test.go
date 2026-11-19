// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"testing"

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
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrInvalidState, "not live yet")
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)), ErrRoomUnavailable, "no capability")
	b := &bannerStreamer{fakeStreamer: v.stream}
	v.f.streamer = b
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)))
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, hide))
	require.Equal(t, []StreamBanner{{Title: "Guest One - Chef", Visible: true}, {}}, b.banners)
	b.err = errors.New("provider said key=secret")
	require.Equal(t, ErrStreamFailed, v.f.SetStreamBannerByCode(ctx, organiser, feature(guestID)))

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
