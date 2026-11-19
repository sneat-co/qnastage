// Copyright 2026 Sneat.app

package api4askstage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// apiCaptions is a minimal caption store: Set/Accept/Reject check the
// revision and move the state the way Meetingus does for these cases.
type apiCaptions struct {
	byUser map[string]facade4askstage.Caption
	err    error
}

func (c *apiCaptions) Get(_ context.Context, _ dal4askstage.ShowRef, userID string) (facade4askstage.Caption, error) {
	got, ok := c.byUser[userID]
	if !ok {
		return got, facade4askstage.ErrCaptionNotFound
	}
	return got, c.err
}

func (c *apiCaptions) List(context.Context, dal4askstage.ShowRef) ([]facade4askstage.Caption, error) {
	return []facade4askstage.Caption{c.byUser[uidViewerA]}, c.err
}

var captionAt = time.Date(2026, 11, 21, 17, 55, 0, 0, time.UTC)

func (c *apiCaptions) Set(_ context.Context, _ dal4askstage.ShowRef, ch facade4askstage.CaptionChange) (facade4askstage.Caption, error) {
	cur := c.byUser[ch.UserID]
	if cur.Rev != ch.Rev {
		return cur, facade4askstage.ErrStale
	}
	cur.Rev++
	cur.UpdatedAt, cur.UpdatedBy = captionAt, ch.ActorUserID
	if ch.Actor == facade4askstage.CaptionActorModerator {
		cur.ModeratorLine, cur.State, cur.Effective = ch.Line, facade4askstage.CaptionAwaitingUser, ch.Line
	} else {
		cur.UserLine, cur.State = ch.Line, facade4askstage.CaptionAwaitingModerator
	}
	c.byUser[ch.UserID] = cur
	return cur, nil
}

func (c *apiCaptions) decide(d facade4askstage.CaptionDecision, state, agreed func(facade4askstage.Caption) string) (facade4askstage.Caption, error) {
	cur := c.byUser[d.UserID]
	if cur.Rev != d.Rev {
		return cur, facade4askstage.ErrStale
	}
	cur.Rev++
	cur.State, cur.Agreed = state(cur), agreed(cur)
	cur.UpdatedBy = d.ActorUserID
	c.byUser[d.UserID] = cur
	return cur, nil
}

func (c *apiCaptions) Accept(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	return c.decide(d, func(facade4askstage.Caption) string { return facade4askstage.CaptionAgreed },
		func(cur facade4askstage.Caption) string { return cur.ModeratorLine })
}

func (c *apiCaptions) RequestRejoin(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	got, err := c.decide(d, func(cur facade4askstage.Caption) string { return cur.State }, func(cur facade4askstage.Caption) string { return cur.Agreed })
	got.RejoinRequestedAt = &captionAt
	c.byUser[d.UserID] = got
	return got, err
}

func (c *apiCaptions) Reject(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	return c.decide(d, func(facade4askstage.Caption) string { return facade4askstage.CaptionRejectedByUser },
		func(cur facade4askstage.Caption) string { return cur.Agreed })
}

func captionsEnv(t *testing.T) (*env, *apiCaptions, string) {
	t.Helper()
	e, _, opts, id, _ := videoStartEnv(t)
	caps := &apiCaptions{byUser: map[string]facade4askstage.Caption{
		uidViewerA: {UserID: uidViewerA, UserLine: "Viewer A", Agreed: "Viewer A", Effective: "Viewer A", State: facade4askstage.CaptionAgreed, Rev: 1, UpdatedAt: captionAt, UpdatedBy: uidViewerA},
	}}
	opts.Captions = caps
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	e.noTick = false
	return e, caps, e.storedShow(id).Code
}

// captionScenario pins every caption route's answer.
func captionScenario(t *testing.T) []recorded {
	e, _, code := captionsEnv(t)
	body := func(userID, line string, rev int) string {
		return fmt.Sprintf(`{"code":%q,"userID":%q,"line":%q,"rev":%d}`, code, userID, line, rev)
	}
	return []recorded{
		{"show_caption", e.must(http.MethodGet, PathShowCaption+"?code="+code, uidViewerA, "")},
		{"show_captions", e.must(http.MethodGet, PathShowCaptions+"?code="+code, uidOwner, "")},
		{"set_caption", e.must(http.MethodPost, PathSetCaption, uidOwner, body(uidViewerA, "Viewer A - Chef", 1))},
		{"reject_caption", e.must(http.MethodPost, PathRejectCaption, uidViewerA, body("", "", 2))},
		{"accept_caption", e.must(http.MethodPost, PathAcceptCaption, uidViewerA, body("", "", 3))},
		{"request_caption_rejoin", e.must(http.MethodPost, PathRequestCaptionRejoin, uidOwner, body(uidViewerA, "", 4))},
		{"error_caption_stale", e.do(http.MethodPost, PathAcceptCaption, uidViewerA, body("", "", 3))},
		{"error_caption_not_found", e.do(http.MethodGet, PathShowCaption+"?code="+code, uidViewerB, "")},
	}
}

func TestCaptionRoutesHTTP(t *testing.T) {
	e, caps, code := captionsEnv(t)
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathSetCaption, uidViewerA, fmt.Sprintf(`{"code":%q,"line":"x"}`, code)).Code, "rev is required")
	require.Equal(t, http.StatusForbidden, e.do(http.MethodGet, PathShowCaptions+"?code="+code, uidViewerB, "").Code)
	caps.err = errors.New("store text key=secret")
	w := e.do(http.MethodGet, PathShowCaption+"?code="+code, uidViewerA, "")
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "secret")
}

type bannerPorts struct {
	*videoStartPorts
	err error
}

func (b bannerPorts) SetStreamBanner(context.Context, dal4askstage.ShowRef, facade4askstage.StreamBanner) error {
	return b.err
}

// bannerScenario pins set_stream_banner on a live streaming show.
func bannerScenario(t *testing.T) []recorded {
	e, ports, opts, id, start := videoStartEnv(t)
	opts.Streamer = bannerPorts{videoStartPorts: ports}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	e.must(http.MethodPost, PathStartVideoShow, uidOwner, start)
	code := e.storedShow(id).Code
	return []recorded{{"set_stream_banner", e.must(http.MethodPost, PathSetStreamBanner, uidOwner,
		fmt.Sprintf(`{"code":%q,"title":"Alex T","subtitle":"Founder of AskStage.tv","visible":true}`, code))}}
}

func TestStreamBannerHTTP(t *testing.T) {
	e, ports, opts, id, start := videoStartEnv(t)
	opts.Streamer = bannerPorts{videoStartPorts: ports, err: errors.New("key=secret")}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	e.must(http.MethodPost, PathStartVideoShow, uidOwner, start)
	body := fmt.Sprintf(`{"code":%q,"visible":false}`, e.storedShow(id).Code)
	w := e.do(http.MethodPost, PathSetStreamBanner, uidOwner, body)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "secret")
	opts.Streamer = ports
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	require.Equal(t, http.StatusServiceUnavailable, e.do(http.MethodPost, PathSetStreamBanner, uidOwner, body).Code)
}
