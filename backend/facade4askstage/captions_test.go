// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// fakeCaptions is Meetingus's caption store in memory, with a minimal state
// machine: enough to see who acted and with which revision.
type fakeCaptions struct {
	byUser map[string]Caption
	err    error
	calls  []string
}

func newFakeCaptions() *fakeCaptions { return &fakeCaptions{byUser: map[string]Caption{}} }

func (c *fakeCaptions) Get(_ context.Context, _ dal4askstage.ShowRef, userID string) (Caption, error) {
	c.calls = append(c.calls, "get:"+userID)
	if c.err != nil {
		return Caption{}, c.err
	}
	got, ok := c.byUser[userID]
	if !ok {
		return Caption{}, ErrCaptionNotFound
	}
	return got, nil
}

func (c *fakeCaptions) List(context.Context, dal4askstage.ShowRef) ([]Caption, error) {
	c.calls = append(c.calls, "list")
	if c.err != nil {
		return nil, c.err
	}
	var out []Caption
	for _, v := range c.byUser {
		out = append(out, v)
	}
	return out, nil
}

func (c *fakeCaptions) Set(_ context.Context, _ dal4askstage.ShowRef, ch CaptionChange) (Caption, error) {
	c.calls = append(c.calls, "set:"+ch.Actor+":"+ch.UserID+":"+ch.ActorUserID)
	if c.err != nil {
		return Caption{}, c.err
	}
	cur := c.byUser[ch.UserID]
	if cur.Rev != ch.Rev {
		return Caption{}, ErrStale
	}
	cur.UserID, cur.Rev = ch.UserID, cur.Rev+1
	if ch.Actor == CaptionActorSelf {
		cur.UserLine, cur.State = ch.Line, CaptionAwaitingModerator
	} else {
		cur.ModeratorLine, cur.State = ch.Line, CaptionAwaitingUser
	}
	c.byUser[ch.UserID] = cur
	return cur, nil
}

func (c *fakeCaptions) decide(d CaptionDecision, state string) (Caption, error) {
	c.calls = append(c.calls, state+":"+d.Actor+":"+d.UserID)
	cur := c.byUser[d.UserID]
	if cur.Rev != d.Rev {
		return Caption{}, ErrStale
	}
	cur.Rev++
	cur.State = state
	c.byUser[d.UserID] = cur
	return cur, nil
}

func (c *fakeCaptions) Accept(_ context.Context, _ dal4askstage.ShowRef, d CaptionDecision) (Caption, error) {
	return c.decide(d, CaptionAgreed)
}

func (c *fakeCaptions) Reject(_ context.Context, _ dal4askstage.ShowRef, d CaptionDecision) (Caption, error) {
	return c.decide(d, CaptionRejectedByUser)
}

const guestID = "u_guest1"

func TestCaptionLineAndDefault(t *testing.T) {
	line, err := CaptionLine("  Alex T - Founder of AskStage.tv ")
	require.NoError(t, err)
	require.Equal(t, "Alex T - Founder of AskStage.tv", line)
	for _, bad := range []string{"", "   ", strings.Repeat("a", 49), "two\nlines"} {
		_, err := CaptionLine(bad)
		require.ErrorIs(t, err, ErrBadRequest, bad)
	}
	require.Equal(t, "Alex Trakhimenok", DefaultCaption(" Alex\tTrakhimenok ", "u1"))
	require.Equal(t, "u1", DefaultCaption("", "u1"))
	require.Equal(t, strings.Repeat("é", 48), DefaultCaption(strings.Repeat("é", 60), "u1"))
}

// R4d: the participant edits their own line, the show's staff anyone's; the
// moderator's proposal waits for the participant, whose rejection blocks
// entry (Meetingus's), and every change names its revision.
func TestShowCaptionFlow(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	caps := newFakeCaptions()
	caps.byUser[guestID] = Caption{UserID: guestID, Agreed: "Guest One", State: CaptionAgreed}
	v.f.captions = caps
	guest := Caller{UserID: guestID}

	c, err := v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
	require.NoError(t, err)
	require.Equal(t, "Guest One", c.Agreed)

	c, err = v.f.SetShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID, Line: "Guest One - Chef", Rev: 0})
	require.NoError(t, err)
	require.Equal(t, CaptionAwaitingUser, c.State)
	_, err = v.f.SetShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID, Line: "again", Rev: 0})
	require.ErrorIs(t, err, ErrStale, "a stale revision changes nothing")

	c, err = v.f.RejectShowCaption(ctx, guest, CaptionRequest{Code: v.code, Rev: 1})
	require.NoError(t, err)
	require.Equal(t, CaptionRejectedByUser, c.State)
	c, err = v.f.AcceptShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID, Rev: 2})
	require.NoError(t, err)
	require.Equal(t, CaptionAgreed, c.State)
	require.Equal(t, []string{"get:" + guestID, "set:moderator:" + guestID + ":" + organiser.UserID, "set:moderator:" + guestID + ":" + organiser.UserID,
		"rejected-by-user:self:" + guestID, "agreed:moderator:" + guestID}, caps.calls)

	list, err := v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Len(t, list, 1)
	c, err = v.f.ShowCaption(ctx, organiser, CaptionRequest{Code: v.code, UserID: guestID})
	require.NoError(t, err)
	require.Equal(t, guestID, c.UserID)
	caps.byUser = map[string]Caption{}
	list, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, []Caption{}, list)
}

func TestShowCaptionRefusals(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	caps := newFakeCaptions()
	v.f.captions = caps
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

	for in, want := range map[error]error{errors.New("store said key=x"): ErrCaptionsUnavailable, context.Canceled: ErrTryAgain, ErrBadRequest: ErrBadRequest} {
		caps.err = in
		_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
		require.ErrorIs(t, err, want)
		_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
		require.ErrorIs(t, err, want)
		_, err = v.f.SetShowCaption(ctx, guest, CaptionRequest{Code: v.code, Line: "x"})
		require.ErrorIs(t, err, want)
	}
	caps.err = nil
	_, err = v.f.AcceptShowCaption(ctx, guest, CaptionRequest{Code: v.code, Rev: 5})
	require.ErrorIs(t, err, ErrStale)
	_, err = v.f.SetShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code, Line: "x"})
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = v.f.AcceptShowCaption(ctx, Caller{}, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrUnauthenticated)

	v.f.captions = nil
	_, err = v.f.ShowCaption(ctx, guest, CaptionRequest{Code: v.code})
	require.ErrorIs(t, err, ErrCaptionsUnavailable)
	_, err = v.f.ShowCaptionsByCode(ctx, organiser, v.code)
	require.ErrorIs(t, err, ErrCaptionsUnavailable)
}

type fakeTitles struct {
	title string
	err   error
}

func (t fakeTitles) UserTitle(context.Context, string) (string, error) { return t.title, t.err }

// R4b: an admitted person's default caption is their title, else their ID.
func TestRoomEntryDefaultCaption(t *testing.T) {
	v := newVideoEnv(t)
	v.f.contacts = allContacts()
	decide := func() RoomEntryDecision {
		var d RoomEntryDecision
		require.NoError(t, v.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
			var err error
			d, err = v.f.RoomEntry(ctx, tx, v.show, organiser.UserID)
			return err
		}))
		require.True(t, d.Allowed)
		require.NoError(t, d.Validate())
		return d
	}
	require.Empty(t, decide().DefaultCaption, "no titles port: Meetingus starts from the user ID")
	v.f.userTitles = fakeTitles{title: "Alex Trakhimenok"}
	require.Equal(t, "Alex Trakhimenok", decide().DefaultCaption)
	v.f.userTitles = fakeTitles{err: errFault}
	require.Equal(t, organiser.UserID, decide().DefaultCaption)

	long := RoomEntryDecision{Allowed: true, Kind: RoomKindHost, ContactID: "c", ValidUntil: friStart, MaxDevices: 1, DefaultCaption: strings.Repeat("a", 49)}
	require.ErrorIs(t, long.Validate(), ErrInvalidRoomDecision)
	require.ErrorIs(t, RoomEntryDecision{Reason: RoomRefusedNotFound, DefaultCaption: "x"}.Validate(), ErrInvalidRoomDecision)
}

type fakeDestinations struct {
	list []DestinationStatus
	err  error
}

func (d fakeDestinations) DestinationStatuses(context.Context, dal4askstage.ShowRef) ([]DestinationStatus, error) {
	return d.list, d.err
}

// A15: the host board relays each destination's state while live; unknown
// shapes are dropped, unknown codes cleared, a failed read leaves it out.
func TestHostBoardDestinationStatuses(t *testing.T) {
	ctx := t.Context()
	v := newVideoEnv(t)
	_, err := v.f.StartVideoShow(ctx, organiser, v.req())
	require.NoError(t, err)
	board, err := v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Nil(t, board.Destinations, "no port")
	v.f.destinations = fakeDestinations{list: []DestinationStatus{
		{Orientation: OrientationLandscape, State: DestinationStarted, At: friStart},
		{Orientation: OrientationLandscape, Index: 1, State: DestinationWarning, Code: "Provider said key=secret"},
		{Orientation: OrientationPortrait, State: DestinationError, Code: "rtmp_rejected"},
		{Orientation: "square", State: DestinationStarted},
		{Orientation: OrientationLandscape, State: "exploded"},
		{Orientation: OrientationLandscape, Index: 2, State: DestinationStarted},
	}}
	board, err = v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Equal(t, []DestinationStatus{
		{Orientation: OrientationLandscape, State: DestinationStarted, At: friStart},
		{Orientation: OrientationLandscape, Index: 1, State: DestinationWarning},
		{Orientation: OrientationPortrait, State: DestinationError, Code: "rtmp_rejected"},
	}, board.Destinations)
	v.f.destinations = fakeDestinations{err: errFault}
	board, err = v.f.HostBoardByCode(ctx, organiser, v.code)
	require.NoError(t, err)
	require.Nil(t, board.Destinations)

	// A show live without a stream has no destinations to report.
	n := newVideoEnv(t)
	n.f.destinations = fakeDestinations{list: []DestinationStatus{{Orientation: OrientationLandscape, State: DestinationStarted}}}
	r := n.req()
	r.Target = nil
	_, err = n.f.StartVideoShow(ctx, organiser, r)
	require.NoError(t, err)
	board, err = n.f.HostBoardByCode(ctx, organiser, n.code)
	require.NoError(t, err)
	require.Nil(t, board.Destinations)
	require.Equal(t, dbo4askstage.StreamModeNone, board.StreamMode)
}
