// Copyright 2026 Sneat.app

package api4askstage

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/meetingus/backend/contract4meetingus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
)

// apiCaptions is Meetingus's caption store in memory: each change goes
// through Meetingus's CaptionChange.Apply, and the store adds the rev check,
// Rev+1, UpdatedAt, UpdatedBy and the rejoin stamp, as the room does.
type apiCaptions struct {
	byUser map[string]contract4meetingus.Caption
	err    error
}

var captionAt = time.Date(2026, 11, 21, 17, 55, 0, 0, time.UTC)

func apiCaption(userID string, c contract4meetingus.Caption) facade4askstage.Caption {
	effective, _ := c.Effective()
	return facade4askstage.Caption{UserID: userID, UserLine: c.UserLine, ModeratorLine: c.ModeratorLine, Agreed: c.Agreed, Effective: effective,
		State: string(c.State), Rev: c.Rev, UpdatedAt: c.UpdatedAt, UpdatedBy: c.UpdatedBy, RejoinRequestedAt: c.RejoinRequestedAt}
}

func (c *apiCaptions) Get(_ context.Context, _ dal4askstage.ShowRef, userID string) (facade4askstage.Caption, error) {
	got, ok := c.byUser[userID]
	if !ok {
		return facade4askstage.Caption{}, facade4askstage.ErrCaptionNotFound
	}
	return apiCaption(userID, got), c.err
}

func (c *apiCaptions) List(context.Context, dal4askstage.ShowRef) ([]facade4askstage.Caption, error) {
	var out []facade4askstage.Caption
	for _, uid := range slices.Sorted(maps.Keys(c.byUser)) {
		out = append(out, apiCaption(uid, c.byUser[uid]))
	}
	return out, c.err
}

func (c *apiCaptions) apply(ch contract4meetingus.CaptionChange) (facade4askstage.Caption, error) {
	cur, ok := c.byUser[ch.UserID]
	var stored *contract4meetingus.Caption
	if ok {
		stored = &cur
	}
	next, changed, err := ch.Apply(stored)
	if err != nil || !changed {
		return apiCaption(ch.UserID, cur), err
	}
	if ch.Rev != cur.Rev {
		return facade4askstage.Caption{}, contract4meetingus.ErrCaptionStale
	}
	next.Rev, next.UpdatedAt, next.UpdatedBy = cur.Rev+1, captionAt, ch.By
	if ch.Action == contract4meetingus.CaptionRequestRejoin {
		at := next.UpdatedAt
		next.RejoinRequestedAt = &at
	}
	c.byUser[ch.UserID] = next
	return apiCaption(ch.UserID, next), nil
}

func (c *apiCaptions) Set(_ context.Context, _ dal4askstage.ShowRef, ch facade4askstage.CaptionChange) (facade4askstage.Caption, error) {
	return c.apply(contract4meetingus.CaptionChange{UserID: ch.UserID, By: ch.ActorUserID, Actor: contract4meetingus.CaptionActor(ch.Actor),
		Action: contract4meetingus.CaptionSetLine, Line: ch.Line, Rev: ch.Rev})
}

func (c *apiCaptions) decide(d facade4askstage.CaptionDecision, action contract4meetingus.CaptionAction) (facade4askstage.Caption, error) {
	return c.apply(contract4meetingus.CaptionChange{UserID: d.UserID, By: d.ActorUserID, Actor: contract4meetingus.CaptionActor(d.Actor), Action: action, Rev: d.Rev})
}

func (c *apiCaptions) Accept(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	return c.decide(d, contract4meetingus.CaptionAccept)
}

func (c *apiCaptions) RequestRejoin(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	return c.decide(d, contract4meetingus.CaptionRequestRejoin)
}

func (c *apiCaptions) Reject(_ context.Context, _ dal4askstage.ShowRef, d facade4askstage.CaptionDecision) (facade4askstage.Caption, error) {
	return c.decide(d, contract4meetingus.CaptionReject)
}

// captionRoles makes uidViewerA an invited guest of any show (on air
// capable) and uidHost a host.
type captionRoles struct{}

func (captionRoles) ParticipantRoles(_ context.Context, _ coretypes.SpaceID, _, uid string) ([]string, error) {
	switch uid {
	case uidViewerA:
		return []string{facade4askstage.ParticipantRoleGuest}, nil
	case uidModerator:
		return []string{facade4askstage.ParticipantRoleModerator}, nil
	case uidHost:
		return []string{facade4askstage.ParticipantRoleHost}, nil
	}
	return nil, nil
}

// captionContacts answers a member contact for everyone.
type captionContacts struct{}

func (captionContacts) MemberContactID(_ context.Context, _ coretypes.SpaceID, userID string) (string, error) {
	return "c-" + userID, nil
}

// onAirOptions lets uidViewerA enter the room as a guest.
func onAirOptions(opts facade4askstage.Options) facade4askstage.Options {
	opts.Roles, opts.Contacts = captionRoles{}, captionContacts{}
	sr := spaceRoles{}
	for k, v := range opts.SpaceRoles.(spaceRoles) {
		sr[k] = v
	}
	sr[uidViewerA] = []string{facade4askstage.SpaceRoleContributor}
	sr[uidHost] = []string{facade4askstage.SpaceRoleContributor}
	opts.SpaceRoles = sr
	return opts
}

func captionsEnv(t *testing.T) (*env, *apiCaptions, string) {
	t.Helper()
	e, _, opts, id, _ := videoStartEnv(t)
	caps := &apiCaptions{byUser: map[string]contract4meetingus.Caption{
		uidViewerA: {UserLine: "Viewer A", Agreed: "Viewer A", State: contract4meetingus.CaptionAgreed, Rev: 1, UpdatedAt: captionAt, UpdatedBy: uidViewerA},
	}}
	opts = onAirOptions(opts)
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
		{"error_caption_stale", e.do(http.MethodPost, PathSetCaption, uidViewerA, body("", "Viewer A - Cook", 3))},
		{"error_caption_not_found", e.do(http.MethodGet, PathShowCaption+"?code="+code, uidViewerB, "")},
	}
}

func TestCaptionRoutesHTTP(t *testing.T) {
	e, caps, code := captionsEnv(t)
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathSetCaption, uidViewerA, fmt.Sprintf(`{"code":%q,"line":"x"}`, code)).Code, "rev is required")
	require.Equal(t, http.StatusForbidden, e.do(http.MethodGet, PathShowCaptions+"?code="+code, uidViewerB, "").Code)
	e.must(http.MethodPost, PathSetCaption, uidOwner, fmt.Sprintf(`{"code":%q,"userID":%q,"line":"Viewer A - Chef","rev":1}`, code, uidViewerA))
	require.Equal(t, http.StatusBadRequest, e.do(http.MethodPost, PathRejectCaption, uidOwner, fmt.Sprintf(`{"code":%q,"userID":%q,"rev":2}`, code, uidViewerA)).Code, "a moderator never rejects")
	e.must(http.MethodPost, PathRejectCaption, uidViewerA, fmt.Sprintf(`{"code":%q,"rev":2}`, code))
	w := e.do(http.MethodPost, PathRequestCaptionRejoin, uidOwner, fmt.Sprintf(`{"code":%q,"userID":%q,"rev":3}`, code, uidViewerA))
	require.Equal(t, http.StatusConflict, w.Code, "no rejoin while the person rejects the line")
	require.Contains(t, w.Body.String(), "invalid_state")
	caps.err = errors.New("store text key=secret")
	w = e.do(http.MethodGet, PathShowCaption+"?code="+code, uidViewerA, "")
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
	opts = onAirOptions(opts)
	opts.Streamer = bannerPorts{videoStartPorts: ports}
	opts.Captions = &apiCaptions{byUser: map[string]contract4meetingus.Caption{
		uidHost: {UserLine: "Host - Chef", Agreed: "Host - Chef", State: contract4meetingus.CaptionAgreed, Rev: 1, UpdatedAt: captionAt, UpdatedBy: uidHost},
	}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	e.must(http.MethodPost, PathStartVideoShow, uidOwner, start)
	// Live: the host is on the stage (the stage read gates the picture).
	opts.CallInTurns = &httpStage{st: facade4askstage.CallInTurnStage{OnAir: []string{uidHost}}}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	code := e.storedShow(id).Code
	return []recorded{{"set_stream_banner", e.must(http.MethodPost, PathSetStreamBanner, uidOwner,
		fmt.Sprintf(`{"code":%q,"userID":%q,"visible":true}`, code, uidHost))},
		{"on_stream", e.must(http.MethodGet, "board/"+code+"/on_stream", "", "")}}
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

func TestOnStreamHTTP(t *testing.T) {
	e, _, _ := captionsEnv(t)
	w := e.do(http.MethodGet, "board/zzzzzz/on_stream", "", "")
	require.Equal(t, http.StatusNotFound, w.Code)
}
