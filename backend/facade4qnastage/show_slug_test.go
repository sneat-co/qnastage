package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type multiSpaceRoles map[coretypes.SpaceID]map[string][]string

func (m multiSpaceRoles) SpaceRoles(_ context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error) {
	return m[spaceID][userID], nil
}

func slugTestEnv(t *testing.T, ownerID string, spaceIDs ...coretypes.SpaceID) *env {
	t.Helper()
	e := newEnv(t)
	e.calendar = newFakeCalendar(e.db)
	roles := multiSpaceRoles{}
	for _, sid := range spaceIDs {
		roles[sid] = map[string][]string{ownerID: {SpaceRoleOwner}}
	}
	e.spaceRoles = roles
	e.f = e.facade(e.db)
	return e
}

func TestNormalizeShowSlugAndPath(t *testing.T) {
	got, err := normalizeShowSlug("  2026-12-20 ")
	require.NoError(t, err)
	require.Equal(t, "2026-12-20", got)

	got, err = normalizeShowSlug("Friday Q&A!")
	require.NoError(t, err)
	require.Equal(t, "friday-q-a", got)

	for _, bad := range []string{"", "a", strings.Repeat("a", 61), "live", "next", "q", "new", "new-show", "edit", "shows", "profile", "settings", "channels", "questions"} {
		_, err := normalizeShowSlug(bad)
		require.ErrorIs(t, err, ErrBadRequest, "expected bad slug: %q", bad)
	}

	require.Equal(t, "/ask/alex/2026-12-20/q/q_123", AskQuestionPath("alex", "2026-12-20", "q_123", ""))
	require.Equal(t, "/ask/alex/2026-12-20/q/q_123/how-now", AskQuestionPath("alex", "2026-12-20", "q_123", "how-now"))
}

func TestCreateAndEditShowSlugsAndAskHandles(t *testing.T) {
	ctx := t.Context()
	sid := testShow.SpaceID
	e := slugTestEnv(t, "owner-slug", sid, teamAskHandle)
	manager := seedAskSpace(t, e, sid, "owner-slug")
	_, err := e.f.ClaimAskPage(ctx, manager, sid, "alex")
	require.NoError(t, err)

	// Invalid explicit slug refused on CreateShow.
	_, _, err = e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-bad-slug-0001", Title: "Bad slug", CallerSeconds: 60, Slug: "live",
	})
	require.ErrorIs(t, err, ErrBadRequest)

	// Default slug = YYYY-MM-DD (clock date), second show on same day gets -2.
	e.clock.tick()
	first, created, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-default-slug-1", Title: "First show", CallerSeconds: 60,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, e.clock.now().UTC().Format(time.DateOnly), first.Slug)

	// Repeat create returns same show.
	repeat, created, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-default-slug-1", Title: "First show", CallerSeconds: 60,
	})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.Slug, repeat.Slug)

	e.clock.tick()
	second, created, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-default-slug-2", Title: "Second show", CallerSeconds: 60,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, first.Slug+"-2", second.Slug)

	// Explicit slug succeeds; duplicate explicit slug conflicts.
	e.clock.tick()
	custom, created, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-custom-slug-01", Title: "Friday AMA", CallerSeconds: 60, Slug: "Friday AMA",
	})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, "friday-ama", custom.Slug)

	e.clock.tick()
	_, _, err = e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-custom-slug-02", Title: "Friday AMA dup", CallerSeconds: 60, Slug: "friday-ama",
	})
	require.ErrorIs(t, err, ErrShowSlugTaken)

	// EditShow: invalid slug refused, colliding slug refused, valid slug updated.
	bad := "next"
	_, err = e.f.EditShow(ctx, manager, EditShowRequest{
		ShowRequest: ShowRequest{SpaceID: sid, ShowID: second.ID}, Slug: &bad,
	})
	require.ErrorIs(t, err, ErrBadRequest)

	dup := "friday-ama"
	_, err = e.f.EditShow(ctx, manager, EditShowRequest{
		ShowRequest: ShowRequest{SpaceID: sid, ShowID: second.ID}, Slug: &dup,
	})
	require.ErrorIs(t, err, ErrShowSlugTaken)

	renamed := "saturday-qa"
	edited, err := e.f.EditShow(ctx, manager, EditShowRequest{
		ShowRequest: ShowRequest{SpaceID: sid, ShowID: second.ID}, Slug: &renamed,
	})
	require.NoError(t, err)
	require.Equal(t, "saturday-qa", edited.Slug)

	// PlanningShows, EndedShows, ShowByCode all carry Slug.
	listed, err := e.f.PlanningShows(ctx, manager, sid)
	require.NoError(t, err)
	require.Len(t, listed, 3)

	byCode, err := e.f.ShowByCode(ctx, manager, second.Code)
	require.NoError(t, err)
	require.Equal(t, "saturday-qa", byCode.Slug)

	// Team Space handle canonicalizes qnastage -> askstage via readSpaceAskHandle; unset space returns "".
	teamMgr := seedAskSpace(t, e, teamAskHandle, "team-owner-slug")
	require.NoError(t, e.f.ProvisionTeamAskPage(ctx, teamMgr.UserID))
	var teamHandle, unsetHandle string
	require.NoError(t, e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var err error
		teamHandle, err = readSpaceAskHandle(ctx, tx, teamAskHandle)
		if err != nil {
			return err
		}
		unsetHandle, err = readSpaceAskHandle(ctx, tx, coretypes.SpaceID("neverexists1"))
		return err
	}))
	require.Equal(t, canonicalTeamAskHandle, teamHandle)
	require.Empty(t, unsetHandle)
}

func TestFreeShowSlugExhaustionAndErrorPropagation(t *testing.T) {
	ctx := t.Context()
	sid := testShow.SpaceID
	e := slugTestEnv(t, "err-owner", sid, coretypes.SpaceID("errspace01"))
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for i := 1; i <= maxAutoSlugSuffix; i++ {
			slug := "2026-12-20"
			if i > 1 {
				slug = fmt.Sprintf("2026-12-20-%d", i)
			}
			ref := dal4qnastage.ShowRef{SpaceID: sid, ShowID: fmt.Sprintf("sh_%020d", i)}
			s := &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, Slug: slug}
			if err := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(ref), s)); err != nil {
				return err
			}
		}
		return nil
	}))
	err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := freeShowSlug(ctx, tx, sid, "2026-12-20")
		return err
	})
	require.ErrorIs(t, err, ErrShowSlugTaken)

	err = e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, err := freeShowSlug(ctx, &failingTx{ReadTransaction: tx, queryErr: errors.New("qboom")}, sid, "2026-12-20")
		return err
	})
	require.ErrorContains(t, err, "qboom")

	// Also cover CreateShow & EditShow slug query error branches.
	manager := seedAskSpace(t, e, coretypes.SpaceID("errspace01"), "err-owner")
	e.clock.tick()
	createdShow, _, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: "errspace01", RequestID: "req-err-space-0001", Title: "Err show", CallerSeconds: 60, Slug: "err-1",
	})
	require.NoError(t, err)

	e.f.db = &failingQueryOnFieldDB{DB: e.db, field: dbo4qnastage.FieldSlug, err: errors.New("slug query failed")}
	e.clock.tick()
	_, _, err = e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: "errspace01", RequestID: "req-err-space-0002", Title: "Err show 2", CallerSeconds: 60, Slug: "err-2",
	})
	require.ErrorContains(t, err, "slug query failed")
	e.clock.tick()
	_, _, err = e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: "errspace01", RequestID: "req-err-space-0003", Title: "Err show 3", CallerSeconds: 60,
	})
	require.ErrorContains(t, err, "slug query failed")
	newSlug := "err-renamed"
	_, err = e.f.EditShow(ctx, manager, EditShowRequest{
		ShowRequest: ShowRequest{SpaceID: "errspace01", ShowID: createdShow.ID}, Slug: &newSlug,
	})
	require.ErrorContains(t, err, "slug query failed")
}

func TestReadStudioAskPageAndStudioShowBySlug(t *testing.T) {
	ctx := t.Context()
	sid := testShow.SpaceID
	e := slugTestEnv(t, "studio-owner", sid)
	manager := seedAskSpace(t, e, sid, "studio-owner")
	outsider := Caller{UserID: "outsider-1", FullSignIn: true}

	// Unauthenticated / half sign-in refused.
	_, err := e.f.ReadStudioAskPage(ctx, Caller{}, "alex")
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.ReadStudioAskPage(ctx, Caller{UserID: manager.UserID}, "alex")
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = e.f.ReadStudioAskPage(ctx, manager, "unknown")
	require.ErrorIs(t, err, ErrAskPageNotFound)

	_, err = e.f.ClaimAskPage(ctx, manager, sid, "alex")
	require.NoError(t, err)
	_, err = e.f.SetSpaceChannels(ctx, manager, sid, []dbo4qnastage.PageChannel{
		{Platform: "youtube", Handle: "@AlexGotQuestions", URL: "https://www.youtube.com/@AlexGotQuestions"},
	})
	require.NoError(t, err)

	// Outsider gets ErrAskPageNotFound.
	_, err = e.f.ReadStudioAskPage(ctx, outsider, "alex")
	require.ErrorIs(t, err, ErrAskPageNotFound)

	state, err := e.f.ReadStudioAskPage(ctx, manager, "alex")
	require.NoError(t, err)
	require.Equal(t, sid, state.SpaceID)
	require.Equal(t, "alex", state.AskPage.Handle)
	require.Len(t, state.Channels, 1)

	// StudioShowBySlug checks.
	show, _, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
		SpaceID: sid, RequestID: "req-studio-slug-01", Title: "Studio Plan", CallerSeconds: 60, Slug: "2026-12-20",
	})
	require.NoError(t, err)

	_, err = e.f.StudioShowBySlug(ctx, Caller{}, "alex", "2026-12-20")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "live")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.StudioShowBySlug(ctx, manager, "unknown", "2026-12-20")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "missing-slug")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.StudioShowBySlug(ctx, outsider, "alex", "2026-12-20")
	require.ErrorIs(t, err, ErrShowNotFound)

	got, err := e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.NoError(t, err)
	require.Equal(t, show.ID, got.ID)
	require.Equal(t, "alex", got.AskHandle)

	// Cancelled skips date lookup; ended returns ErrShowNotFound.
	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: show.ID}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateCancelled))
	got, err = e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.NoError(t, err)
	require.Equal(t, dbo4qnastage.ShowStateCancelled, got.State)

	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: show.ID}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateEnded))
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.ErrorIs(t, err, ErrShowNotFound)

	// Error propagation in StudioShowBySlug (resolveAskPage DB fault, showBySlug DB fault, and role lookup fault) and ReadStudioAskPage.
	e.f.db = &failingQueryOnFieldDB{DB: e.db, field: dbo4qnastage.FieldSlug, err: errors.New("studio slug err")}
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.ErrorContains(t, err, "studio slug err")

	e.f.db = &failingExtSecondGetDB{DB: e.db, err: errors.New("read space err")}
	_, err = e.f.ReadStudioAskPage(ctx, manager, "alex")
	require.ErrorContains(t, err, "read space err")

	// Transient DB error in resolveAskPage inside StudioShowBySlug propagates (not swallowed as 404).
	e.f.db = &failingFirstExtGetDB{DB: e.db, err: errors.New("resolve ask err")}
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.ErrorContains(t, err, "resolve ask err")

	// Role-lookup failure in StudioShowBySlug logs and returns ErrShowNotFound.
	e.f.db = e.db
	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: show.ID}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStatePlanning))
	e.f.spaceRoles = &fakeSpaceRoles{err: errors.New("roles outage")}
	_, err = e.f.StudioShowBySlug(ctx, manager, "alex", "2026-12-20")
	require.ErrorIs(t, err, ErrShowNotFound)
}

func TestPublicAskShowAndLiveNextAndQuestionAndChannelDispatch(t *testing.T) {
	ctx := t.Context()
	sid := testShow.SpaceID
	e := slugTestEnv(t, "public-owner", sid)
	manager := seedAskSpace(t, e, sid, "public-owner")
	_, err := e.f.ClaimAskPage(ctx, manager, sid, "alex")
	require.NoError(t, err)

	// Unknown Ask page or invalid slug.
	_, err = e.f.PublicAskShow(ctx, "nobody", "2026-12-20")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.PublicAskShow(ctx, "alex", "x")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.PublicAskShow(ctx, "nobody", "live")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.PublicAskShow(ctx, "nobody", "next")
	require.ErrorIs(t, err, ErrAskPageNotFound)

	// No live / no upcoming show returns clean status (not 404).
	res, err := e.f.PublicAskShow(ctx, "alex", "live")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusNoLive, res.Status)
	require.Nil(t, res.Show)

	res, err = e.f.PublicAskShow(ctx, "alex", "next")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusNoUpcoming, res.Status)
	require.Nil(t, res.Show)

	createOne := func(rid, title, slug, vis string) *PlannedShow {
		t.Helper()
		e.clock.tick()
		p, _, err := e.f.CreateShow(ctx, manager, CreateShowRequest{
			SpaceID: sid, RequestID: rid, Title: title, CallerSeconds: 60, Slug: slug, Visibility: vis,
		})
		require.NoError(t, err)
		return p
	}
	// Planning show is hidden publicly.
	planShow := createOne("req-pub-plan-0001", "Draft", "draft-show", dbo4qnastage.ShowVisibilityPublic)
	_, err = e.f.PublicAskShow(ctx, "alex", "draft-show")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.PublicAskShow(ctx, "alex", "missing-show")
	require.ErrorIs(t, err, ErrShowNotFound)

	// Seed multiple scheduled shows (unlisted ignored, future sorted before past and undated).
	schedUnlisted := createOne("req-pub-sched-001", "Unlisted Sched", "unlisted-sched", "")
	schedPastOld := createOne("req-pub-sched-002", "Past Sched Old", "past-sched-old", dbo4qnastage.ShowVisibilityPublic)
	schedPastNew := createOne("req-pub-sched-007", "Past Sched New", "past-sched-new", dbo4qnastage.ShowVisibilityPublic)
	schedLater := createOne("req-pub-sched-003", "Later Sched", "later-sched", dbo4qnastage.ShowVisibilityPublic)
	schedSoon := createOne("req-pub-sched-004", "Soon Sched", "soon-sched", dbo4qnastage.ShowVisibilityPublic)
	schedUndated1 := createOne("req-pub-sched-005", "Undated 1", "undated-1", dbo4qnastage.ShowVisibilityPublic)
	schedUndated2 := createOne("req-pub-sched-006", "Undated 2", "undated-2", dbo4qnastage.ShowVisibilityPublic)

	now := e.clock.now()
	schedFor := func(t time.Time) ShowSchedule {
		u := t.UTC()
		return ShowSchedule{Date: u.Format("2006-01-02"), Time: u.Format("15:04"), TimeZone: "UTC", UTCOffset: "+00:00", DurationMinutes: 60}
	}
	_, err = e.f.SetShowDate(ctx, manager, ShowDateRequest{ShowRequest: ShowRequest{SpaceID: sid, ShowID: schedLater.ID}, Schedule: schedFor(now.Add(48 * time.Hour))})
	require.NoError(t, err)
	_, err = e.f.SetShowDate(ctx, manager, ShowDateRequest{ShowRequest: ShowRequest{SpaceID: sid, ShowID: schedSoon.ID}, Schedule: schedFor(now.Add(2 * time.Hour))})
	require.NoError(t, err)
	// Seed two past dated shows by setting dates then advancing clock past both.
	_, err = e.f.SetShowDate(ctx, manager, ShowDateRequest{ShowRequest: ShowRequest{SpaceID: sid, ShowID: schedPastOld.ID}, Schedule: schedFor(now.Add(15 * time.Minute))})
	require.NoError(t, err)
	_, err = e.f.SetShowDate(ctx, manager, ShowDateRequest{ShowRequest: ShowRequest{SpaceID: sid, ShowID: schedPastNew.ID}, Schedule: schedFor(now.Add(30 * time.Minute))})
	require.NoError(t, err)
	e.clock.t = now.Add(1 * time.Hour)

	for _, id := range []string{schedUnlisted.ID, schedPastOld.ID, schedPastNew.ID, schedLater.ID, schedSoon.ID, schedUndated1.ID, schedUndated2.ID} {
		e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: id}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateScheduled))
	}

	// /ask/alex/next picks soon-sched (soonest future public scheduled show).
	res, err = e.f.PublicAskShow(ctx, "alex", "next")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusFound, res.Status)
	require.Equal(t, "soon-sched", res.Show.Slug)
	require.Equal(t, "alex", res.Show.AskHandle)

	// Direct /ask/alex/unlisted-sched works for anyone with the link.
	res, err = e.f.PublicAskShow(ctx, "alex", "unlisted-sched")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusFound, res.Status)
	require.Equal(t, dbo4qnastage.ShowVisibilityUnlisted, res.Show.Visibility)

	// Cover past-vs-past (picks most recent overdue), past-vs-undated, and undated-vs-undated branches.
	for _, id := range []string{schedLater.ID, schedSoon.ID} {
		e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: id}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateEnded))
	}
	res, err = e.f.PublicAskShow(ctx, "alex", "next")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusFound, res.Status)
	require.Equal(t, "past-sched-new", res.Show.Slug)

	for _, id := range []string{schedPastOld.ID, schedPastNew.ID} {
		e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: id}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateEnded))
	}
	res, err = e.f.PublicAskShow(ctx, "alex", "next")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusFound, res.Status)
	require.Contains(t, []string{"undated-1", "undated-2"}, res.Show.Slug)

	// Unlisted-only live show is never leaked via /ask/alex/live.
	unlistedLive := createOne("req-pub-live-0000", "Unlisted Live", "unlisted-live", "")
	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: unlistedLive.ID}, update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateLive))
	res, err = e.f.PublicAskShow(ctx, "alex", "live")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusNoLive, res.Status)
	require.Nil(t, res.Show)

	// Seed 2 public live shows; /ask/alex/live picks newest LiveAt public show.
	live1 := createOne("req-pub-live-0001", "Live 1", "live-one", dbo4qnastage.ShowVisibilityPublic)
	live2 := createOne("req-pub-live-0002", "Live 2", "live-two", dbo4qnastage.ShowVisibilityPublic)
	live1At := now.Add(-10 * time.Minute)
	live2At := now.Add(-2 * time.Minute)
	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: live1.ID},
		update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateLive),
		update.ByFieldName(dbo4qnastage.FieldLiveAt, &live1At))
	e.updateShow(dal4qnastage.ShowRef{SpaceID: sid, ShowID: live2.ID},
		update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateLive),
		update.ByFieldName(dbo4qnastage.FieldLiveAt, &live2At),
		update.ByFieldName(dbo4qnastage.FieldChannel, &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: testChannelID, Handle: "@AlexGotQuestions"}))

	res, err = e.f.PublicAskShow(ctx, "alex", "live")
	require.NoError(t, err)
	require.Equal(t, AskShowStatusFound, res.Status)
	require.Equal(t, "live-two", res.Show.Slug)

	// ChannelDispatch populates LiveAskHandle & LiveShowSlug when single live public show has slug + ask handle.
	e.f.channelHandles = &fakeHandles{ch: ChannelHandle{
		Platform: "youtube", ChannelID: testChannelID, Handle: "@AlexGotQuestions", Title: "Alex", SpaceIDs: []string{string(sid)},
	}}
	chAns, err := e.f.ChannelDispatch(ctx, "youtube", "@alexgotquestions")
	require.NoError(t, err)
	require.Equal(t, live2.Code, chAns.LiveCode)
	require.Equal(t, "alex", chAns.LiveAskHandle)
	require.Equal(t, "live-two", chAns.LiveShowSlug)

	// PublicAskQuestionPage checks.
	_, err = e.f.PublicAskQuestionPage(ctx, "alex", "live-two", "bad-qid")
	require.ErrorIs(t, err, ErrQuestionNotFound)
	_, err = e.f.PublicAskQuestionPage(ctx, "alex", "x", "q_AbCdEf0123456789xY")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.PublicAskQuestionPage(ctx, "nobody", "live-two", "q_AbCdEf0123456789xY")
	require.ErrorIs(t, err, ErrAskPageNotFound)
	_, err = e.f.PublicAskQuestionPage(ctx, "alex", "missing-slug", "q_AbCdEf0123456789xY")
	require.ErrorIs(t, err, ErrShowNotFound)
	_, err = e.f.PublicAskQuestionPage(ctx, "alex", planShow.Slug, "q_AbCdEf0123456789xY")
	require.ErrorIs(t, err, ErrShowNotFound)

	qid := "q_AbCdEf0123456789xY"
	presented := now.Add(-1 * time.Minute)
	num := 1
	require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q := &dbo4qnastage.QuestionDbo{
			Text:        "How do URLs work?",
			Status:      dbo4qnastage.QuestionFinished,
			PresentedAt: &presented,
			Number:      &num,
		}
		return tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewQuestionKey(dal4qnastage.ShowRef{SpaceID: sid, ShowID: live2.ID}, qid), q))
	}))
	qa, err := e.f.PublicAskQuestionPage(ctx, "alex", "live-two", qid)
	require.NoError(t, err)
	require.Equal(t, "/ask/alex/live-two/q/"+qid+"/how-do-urls-work", qa.Question.Path)
	require.Equal(t, "alex", qa.Show.AskHandle)
	require.Equal(t, "live-two", qa.Show.Slug)

	// Query error propagation on PublicAskShow and PublicAskQuestionPage.
	e.f.db = &failingQueryOnFieldDB{DB: e.db, field: dbo4qnastage.FieldSlug, err: errors.New("pub slug err")}
	_, err = e.f.PublicAskShow(ctx, "alex", "live-two")
	require.ErrorContains(t, err, "pub slug err")
	_, err = e.f.PublicAskQuestionPage(ctx, "alex", "live-two", qid)
	require.ErrorContains(t, err, "pub slug err")
}

// failingTx wraps a dal.ReadTransaction to inject a query error.
type failingTx struct {
	dal.ReadTransaction
	queryErr error
}

func (f *failingTx) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return nil, f.queryErr
}

// failingExtSecondGetDB fails the second Get on the "ext" collection inside a readonly transaction
// (so resolveAskPage succeeds on the first read and ReadStudioAskPage's readSpaceRecord fails on the second).
type failingExtSecondGetDB struct {
	dal.DB
	err error
}

func (f *failingExtSecondGetDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, &failingExtSecondGetTx{ReadTransaction: tx, err: f.err})
	}, opts...)
}

type failingExtSecondGetTx struct {
	dal.ReadTransaction
	err   error
	count int
}

func (f *failingExtSecondGetTx) Get(ctx context.Context, rec record.Record) error {
	if rec.Key().Collection() == "ext" {
		f.count++
		if f.count == 2 {
			return f.err
		}
	}
	return f.ReadTransaction.Get(ctx, rec)
}

type failingFirstExtGetDB struct {
	dal.DB
	err error
}

func (f *failingFirstExtGetDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, &failingFirstExtGetTx{ReadTransaction: tx, err: f.err})
	}, opts...)
}

type failingFirstExtGetTx struct {
	dal.ReadTransaction
	err error
}

func (f *failingFirstExtGetTx) Get(ctx context.Context, rec record.Record) error {
	if rec.Key().Collection() == "ext" {
		return f.err
	}
	return f.ReadTransaction.Get(ctx, rec)
}

// failingQueryOnFieldDB fails queries filtering on a specific field.
type failingQueryOnFieldDB struct {
	dal.DB
	field string
	err   error
}

func (f *failingQueryOnFieldDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return fn(ctx, &failingFieldReadTx{ReadTransaction: tx, field: f.field, err: f.err})
	}, opts...)
}

func (f *failingQueryOnFieldDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return f.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return fn(ctx, &failingFieldRWTx{ReadwriteTransaction: tx, field: f.field, err: f.err})
	}, opts...)
}

type failingFieldReadTx struct {
	dal.ReadTransaction
	field string
	err   error
}

func (f *failingFieldReadTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if strings.Contains(q.String(), f.field) {
		return nil, f.err
	}
	return f.ReadTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

type failingFieldRWTx struct {
	dal.ReadwriteTransaction
	field string
	err   error
}

func (f *failingFieldRWTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if strings.Contains(q.String(), f.field) {
		return nil, f.err
	}
	return f.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
