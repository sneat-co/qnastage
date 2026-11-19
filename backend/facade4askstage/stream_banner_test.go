// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"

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

func TestSetStreamBanner(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	req := func(title string, visible bool) StreamBannerRequest {
		return StreamBannerRequest{Code: v.code, StreamBanner: StreamBanner{Title: title, Subtitle: " Founder of AskStage.tv ", Visible: visible}}
	}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, req("Alex T", true)), ErrInvalidState, "not live yet")
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, req("Alex T", true)), ErrRoomUnavailable, "no capability")
	b := &bannerStreamer{fakeStreamer: v.stream}
	v.f.streamer = b
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, req(" Alex T ", true)))
	require.NoError(t, v.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: v.code, StreamBanner: StreamBanner{Title: "ignored\n"}}))
	require.Equal(t, []StreamBanner{{Title: "Alex T", Subtitle: "Founder of AskStage.tv", Visible: true}, {}}, b.banners)
	b.err = errors.New("provider said key=secret")
	require.Equal(t, ErrStreamFailed, v.f.SetStreamBannerByCode(ctx, organiser, req("Alex T", true)))

	for _, bad := range []StreamBannerRequest{req("", true), req(strings.Repeat("a", 65), true), {Code: v.code, StreamBanner: StreamBanner{Title: "a", Subtitle: "b\nc", Visible: true}}} {
		require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, bad), ErrBadRequest)
	}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, Caller{}, req("a", true)), ErrUnauthenticated)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, organiser, StreamBannerRequest{Code: "zzzzzz"}), ErrShowNotFound)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, viewer1, req("a", true)), ErrForbidden)
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, modUser, req("a", true)), ErrForbidden, "moderators do not change the stream")
	v.f.roles = fakeRoles{err: errFault}
	require.ErrorIs(t, v.f.SetStreamBannerByCode(ctx, hostUser, req("a", true)), errFault)
	v.f.roles = defaultRoles()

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
