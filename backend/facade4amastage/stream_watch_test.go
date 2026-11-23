package facade4amastage

import (
	"strings"
	"testing"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

func TestSetStreamWatchByCode(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t)
	show := e.createShow()
	f := e.byCode(defaultSpaceRoles())
	yt := dbo4amastage.StreamWatch{Platform: dbo4amastage.WatchYouTube, VideoID: "dQw4w9WgXcQ"}
	tw := dbo4amastage.StreamWatch{Platform: dbo4amastage.WatchTwitch, Channel: "thecreator"}
	req := func(w ...dbo4amastage.StreamWatch) SetStreamWatchByCodeRequest {
		e.clock.tick()
		return SetStreamWatchByCodeRequest{Code: show.Code, RequestID: "w1", Watch: w}
	}

	// Refusals before any read.
	_, err := f.SetStreamWatchByCode(ctx, Caller{}, req(yt))
	wantErr(t, err, ErrUnauthenticated)
	for _, rid := range []string{"", strings.Repeat("r", MaxRequestIDBytes+1)} {
		r := req(yt)
		r.RequestID = rid
		_, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), r)
		wantErr(t, err, ErrBadRequest)
	}
	r := req(yt)
	r.Code = "bad"
	_, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), r)
	wantErr(t, err, ErrShowNotFound)
	// Host only: a moderator and an audience member are refused.
	_, err = f.SetStreamWatchByCode(ctx, uidOnly(modUser), req(yt))
	wantErr(t, err, ErrForbidden)
	_, err = f.SetStreamWatchByCode(ctx, uidOnly(viewer1), req(yt))
	wantErr(t, err, ErrForbidden)

	// A text show has no watch links.
	_, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(yt))
	wantErr(t, err, ErrInvalidState)
	e.showUpdate(update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}))

	// The host sets the links; the server sets the source.
	got, err := f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(yt, tw))
	if err != nil || len(got) != 2 || got[0].Source != "host" || got[1].Source != "host" {
		t.Fatalf("set = %+v, %v", got, err)
	}
	if s := e.show().Stream; s == nil || len(s.Watch) != 2 || s.Watch[0] != got[0] || s.Watch[1] != got[1] {
		t.Fatalf("stored %+v", s)
	}
	// A client-sent source is overwritten.
	forged := yt
	forged.Source = "viewer"
	if got, err = f.SetStreamWatchByCode(ctx, uidOnly(organiser), req(forged)); err != nil || got[0].Source != "host" {
		t.Fatalf("forged source = %+v, %v", got, err)
	}

	// A bad list is a bad request and writes nothing.
	for _, bad := range [][]dbo4amastage.StreamWatch{
		{{Platform: "vimeo"}},
		{yt, yt},
		{{Platform: dbo4amastage.WatchYouTube, VideoID: "dQw4w9WgXcQ", Interval: 1}}, // not live yet
	} {
		_, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(bad...))
		wantErr(t, err, ErrBadRequest)
	}
	if s := e.show().Stream; len(s.Watch) != 1 {
		t.Fatalf("a refused list wrote: %+v", s)
	}

	// With intervals, a later interval is allowed.
	e.showUpdate(update.ByFieldPath([]string{"stream", "intervals"}, []dbo4amastage.StreamInterval{{}, {}}))
	later := yt
	later.Interval = 1
	if got, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(later)); err != nil || got[0].Interval != 1 {
		t.Fatalf("interval 1 = %+v, %v", got, err)
	}
	if s := e.show().Stream; len(s.Intervals) != 2 {
		t.Fatalf("the write touched the intervals: %+v", s)
	}

	// The staff board carries them too (never cached), for Studio's form.
	board, err := f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code)
	if err != nil || !board.Video || len(board.Watch) != 1 || board.Watch[0] != got[0] {
		t.Fatalf("host board = %+v, %v", board, err)
	}
	// The host role also gets the visibility (AP-6d); a moderator does not.
	if board.Visibility != dbo4amastage.ShowVisibilityUnlisted {
		t.Fatalf("host board visibility = %q", board.Visibility)
	}
	if mod, err := f.HostBoardByCode(ctx, uidOnly(modUser), show.Code); err != nil || mod.Visibility != "" {
		t.Fatalf("moderator board = %+v, %v", mod, err)
	}

	// The live answer carries the links.
	live, err := f.Live(ctx, testShow)
	if err != nil || len(live.Watch) != 1 || live.Watch[0] != got[0] {
		t.Fatalf("live = %+v, %v", live, err)
	}

	// A plan switched back to text keeps stored links, but live never serves them.
	e.showUpdate(update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelText}))
	if live, err := f.Live(ctx, testShow); err != nil || live.Watch != nil {
		t.Fatalf("text live = %+v, %v", live, err)
	}
	e.showUpdate(update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}))

	// An empty list clears the field.
	got, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req())
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("clear = %#v, %v", got, err)
	}
	if s := e.show().Stream; len(s.Watch) != 0 {
		t.Fatalf("not cleared: %+v", s)
	}
	if live, err = f.Live(ctx, testShow); err != nil || live.Watch != nil {
		t.Fatalf("live after clear = %+v, %v", live, err)
	}
	if board, err = f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code); err != nil || !board.Video || board.Watch != nil {
		t.Fatalf("host board after clear = %+v, %v", board, err)
	}
	e.showUpdate(update.ByFieldName("stream", nil))
	if board, err = f.HostBoardByCode(ctx, uidOnly(hostUser), show.Code); err != nil || board.Watch != nil {
		t.Fatalf("host board, no stream = %+v, %v", board, err)
	}

	// A cancelled show refuses, and its live answer carries no links.
	e.showUpdate(update.ByFieldName("state", dbo4amastage.ShowStateCancelled), update.ByFieldPath([]string{"stream", "watch"}, []dbo4amastage.StreamWatch{later}))
	_, err = f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(yt))
	wantErr(t, err, ErrInvalidState)
	if live, err = f.Live(ctx, testShow); err != nil || live.Watch != nil {
		t.Fatalf("cancelled live = %+v, %v", live, err)
	}

	// A failing read inside the step fails it.
	faulty := e.byCode(defaultSpaceRoles())
	faulty.db = &faultyDB{inner: e.db, failAt: 3}
	_, err = faulty.SetStreamWatchByCode(ctx, uidOnly(hostUser), req(yt))
	wantErr(t, err, errFault)

	// A role removed between a transaction's attempts refuses the retry.
	e.showUpdate(update.ByFieldName("state", dbo4amastage.ShowStateScheduled))
	roles := defaultSpaceRoles()
	retry := newFacade(&retryOnceDB{inner: e.db, armed: true, between: func() { roles.roles = nil }}, Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: roles})
	_, err = retry.SetStreamWatchByCode(ctx, uidOnly(organiser), req(yt))
	wantErr(t, err, ErrForbidden)
}

func TestSetStreamWatchByCode_OneASecond(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t)
	show := e.createShow()
	e.showUpdate(update.ByFieldName("level", &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}))
	f := e.byCode(defaultSpaceRoles())
	yt := dbo4amastage.StreamWatch{Platform: dbo4amastage.WatchYouTube, VideoID: "dQw4w9WgXcQ"}
	e.clock.tick()
	req := SetStreamWatchByCodeRequest{Code: show.Code, RequestID: "w1", Watch: []dbo4amastage.StreamWatch{yt}}
	if _, err := f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req); err != nil {
		t.Fatal(err)
	}
	// The same request again (a retry) passes; another one in the same second does not.
	if _, err := f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req); err != nil {
		t.Fatalf("retry: %v", err)
	}
	req.RequestID = "w2"
	_, err := f.SetStreamWatchByCode(ctx, uidOnly(hostUser), req)
	wantErr(t, err, ErrTooFast)
}

func TestSetShowVisibilityByCode(t *testing.T) {
	ctx := t.Context()
	e := newEnv(t)
	show := e.createShow()
	f := e.byCode(defaultSpaceRoles())

	_, err := f.SetShowVisibilityByCode(ctx, Caller{}, show.Code, dbo4amastage.ShowVisibilityPublic)
	wantErr(t, err, ErrUnauthenticated)
	_, err = f.SetShowVisibilityByCode(ctx, uidOnly(organiser), "bad", dbo4amastage.ShowVisibilityPublic)
	wantErr(t, err, ErrShowNotFound)
	// Not the Space's owner or admin.
	_, err = f.SetShowVisibilityByCode(ctx, uidOnly(modUser), show.Code, dbo4amastage.ShowVisibilityPublic)
	if err == nil {
		t.Fatal("a moderator changed the visibility")
	}
	got, err := f.SetShowVisibilityByCode(ctx, uidOnly(organiser), show.Code, dbo4amastage.ShowVisibilityPublic)
	if err != nil || got != dbo4amastage.ShowVisibilityPublic || e.show().Settings.Visibility != dbo4amastage.ShowVisibilityPublic {
		t.Fatalf("public = %q, %v", got, err)
	}
	board, err := f.HostBoardByCode(ctx, uidOnly(organiser), show.Code)
	if err != nil || board.Visibility != dbo4amastage.ShowVisibilityPublic {
		t.Fatalf("board = %+v, %v", board, err)
	}
}
