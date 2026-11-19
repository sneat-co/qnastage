package facade4askstage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

type fakeHandles struct {
	ch    ChannelHandle
	err   error
	asked []string
}

func (h *fakeHandles) ResolveHandle(_ context.Context, platform, handle string) (ChannelHandle, error) {
	h.asked = append(h.asked, platform+"/"+handle)
	return h.ch, h.err
}

const testChannelID = "UCabcdefghijklmnopqrstuv"

// updateShow applies field updates to a show record directly.
func (e *env) updateShow(show dal4askstage.ShowRef, updates ...update.Update) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4askstage.NewShowKey(show), updates)
	}); err != nil {
		e.t.Fatalf("update show: %v", err)
	}
}

// liveOnChannel makes show live and public on testChannelID.
func (e *env) liveOnChannel(show dal4askstage.ShowRef, visibility string) {
	e.t.Helper()
	e.updateShow(show,
		update.ByFieldName("state", dbo4askstage.ShowStateLive),
		update.ByFieldName("settings.visibility", visibility),
		update.ByFieldName("channel", &dbo4askstage.ShowChannel{Platform: "youtube", ChannelID: testChannelID, Handle: "@TheCreator"}))
}

func channelEnv(t *testing.T, h *fakeHandles) *env {
	t.Helper()
	e := newEnv(t)
	o := Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), ChannelHandles: h}
	e.f = newFacade(e.db, o)
	return e
}

func TestChannelDispatch(t *testing.T) {
	ctx := context.Background()
	h := &fakeHandles{ch: ChannelHandle{Platform: "youtube", ChannelID: testChannelID, Handle: "@TheCreator", Title: "The Creator",
		SpaceIDs: []string{string(testShow.SpaceID), "space2"}}}
	e := channelEnv(t, h)
	s := e.createShow()

	// Nothing live: the profile (no live code).
	a, err := e.f.ChannelDispatch(ctx, "youtube", "@TheCreator")
	if err != nil || a.LiveCode != "" || a.ChannelID != testChannelID || a.Handle != "@TheCreator" || a.Title != "The Creator" || a.Platform != "youtube" {
		t.Fatalf("no live show: %+v, %v", a, err)
	}
	if h.asked[0] != "youtube/@TheCreator" {
		t.Fatalf("asked %v", h.asked)
	}

	// Live but unlisted: never dispatched to.
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityUnlisted)
	if a, err = e.f.ChannelDispatch(ctx, "youtube", "TheCreator"); err != nil || a.LiveCode != "" {
		t.Fatalf("unlisted live show: %+v, %v", a, err)
	}

	// One live public show: dispatched to its code.
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
	if a, err = e.f.ChannelDispatch(ctx, "youtube", "thecreator"); err != nil || a.LiveCode != s.Code {
		t.Fatalf("one live public show: %+v, %v (code %s)", a, err, s.Code)
	}

	// Two live public shows: the profile.
	second, _ := e.createShowWith("second-request-0001")
	e.liveOnChannel(second, dbo4askstage.ShowVisibilityPublic)
	if a, err = e.f.ChannelDispatch(ctx, "youtube", "TheCreator"); err != nil || a.LiveCode != "" {
		t.Fatalf("two live public shows: %+v, %v", a, err)
	}
}

func TestChannelDispatch_SpacesBounded(t *testing.T) {
	spaces := make([]string, MaxDispatchSpaces+3)
	for i := range spaces {
		spaces[i] = "spaceX" + strings.Repeat("a", i+1)
	}
	spaces[MaxDispatchSpaces+1] = string(testShow.SpaceID) // beyond the bound: not read
	h := &fakeHandles{ch: ChannelHandle{ChannelID: testChannelID, SpaceIDs: spaces}}
	e := channelEnv(t, h)
	e.createShow()
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
	a, err := e.f.ChannelDispatch(context.Background(), "youtube", "TheCreator")
	if err != nil || a.LiveCode != "" {
		t.Fatalf("%+v, %v", a, err)
	}
}

func TestChannelDispatch_Refusals(t *testing.T) {
	ctx := context.Background()
	h := &fakeHandles{}
	e := channelEnv(t, h)
	for _, c := range []struct{ platform, handle string }{
		{"twitch", "TheCreator"}, {"youtube", "ab"}, {"youtube", strings.Repeat("a", 31)}, {"youtube", "a b c"}, {"youtube", "@@abc"},
	} {
		if _, err := e.f.ChannelDispatch(ctx, c.platform, c.handle); !errors.Is(err, ErrChannelHandleNotFound) {
			t.Fatalf("%v: %v", c, err)
		}
	}
	if len(h.asked) != 0 {
		t.Fatalf("a refused handle reached the port: %v", h.asked)
	}
	h.err = ErrChannelHandleNotFound
	if _, err := e.f.ChannelDispatch(ctx, "youtube", "TheCreator"); !errors.Is(err, ErrChannelHandleNotFound) {
		t.Fatal(err)
	}
	unbound := newEnv(t)
	if _, err := unbound.f.ChannelDispatch(ctx, "youtube", "TheCreator"); !errors.Is(err, ErrChannelsUnavailable) {
		t.Fatal(err)
	}
}

func TestChannelDispatch_QueryFault(t *testing.T) {
	h := &fakeHandles{ch: ChannelHandle{ChannelID: testChannelID, SpaceIDs: []string{string(testShow.SpaceID)}}}
	e := channelEnv(t, h)
	f := newFacade(&faultyDB{inner: e.db, failAt: 1}, Options{Now: e.clock.now, ChannelHandles: h})
	if _, err := f.ChannelDispatch(context.Background(), "youtube", "TheCreator"); !errors.Is(err, errFault) {
		t.Fatal(err)
	}
}

func TestPublicPage(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	s := e.createShow()
	a, err := e.f.PublicPage(ctx, s.Code)
	if err != nil || a.Show.Code != s.Code || a.Show.Title != s.Title || a.Show.State != dbo4askstage.ShowStateScheduled ||
		a.Show.Visibility != dbo4askstage.ShowVisibilityUnlisted || a.Show.Handle != "" || a.Question != nil {
		t.Fatalf("%+v, %v", a, err)
	}
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
	if a, err = e.f.PublicPage(ctx, s.Code); err != nil || a.Show.Visibility != "public" || a.Show.Handle != "@TheCreator" {
		t.Fatalf("%+v, %v", a, err)
	}
	if _, err := e.f.PublicPage(ctx, "zzzzzz"); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	e.updateShow(testShow, update.ByFieldName("state", dbo4askstage.ShowStatePlanning))
	if _, err := e.f.PublicPage(ctx, s.Code); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
}

var t0 = time.Date(2026, 11, 21, 17, 0, 3, 0, time.UTC)

func atSec(sec float64) *time.Time {
	t := t0.Add(time.Duration(sec * float64(time.Second)))
	return &t
}

// airedQuestion stores question id presented at t0+sec.
func (e *env) airedQuestion(id string, status string, sec float64, finished *time.Time, text string) {
	e.t.Helper()
	n := 3
	e.setRecord(questionKey(id), &dbo4askstage.QuestionDbo{Text: text, Status: status, Number: &n,
		Author: dbo4askstage.Author{UserID: "u_asker", DisplayName: "Secret Asker"}, PresentedAt: atSec(sec), FinishedAt: finished})
}

const (
	qA = "q_AbCdEf0123456789xY"
	qB = "q_bbbbbbbbbbbbbbbbbb"
)

func TestPublicQuestionPage(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	s := e.createShow()
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
	e.updateShow(testShow, update.ByFieldName("stream", &dbo4askstage.ShowStream{
		Intervals: []dbo4askstage.StreamInterval{{Start: t0}},
		Watch:     []dbo4askstage.StreamWatch{{Platform: "youtube", VideoID: "dQw4w9WgXcQ", OffsetSec: 4, Source: "host"}},
	}))
	e.airedQuestion(qA, dbo4askstage.QuestionFinished, 125.4, atSec(170), "What's your #1 tip for new streamers?")
	e.airedQuestion(qB, dbo4askstage.QuestionPresenting, 181.2, nil, "Next one")

	a, err := e.f.PublicQuestionPage(ctx, s.Code, qA)
	if err != nil {
		t.Fatal(err)
	}
	q := a.Question
	if q.ID != qA || q.Text != "What's your #1 tip for new streamers?" || q.Number != 3 || !q.PresentedAt.Equal(*atSec(125.4)) ||
		q.Slug != "what-s-your-1-tip-for-new-streamers" || q.Path != "/show/"+s.Code+"/q/"+qA+"/what-s-your-1-tip-for-new-streamers" {
		t.Fatalf("%+v", q)
	}
	// start = floor(125.4) + 4 − 5 = 124; end = ceil(181.2) + 4 = 186.
	if c := q.Clip; c == nil || c.Platform != "youtube" || c.VideoID != "dQw4w9WgXcQ" || c.Start != 124 || c.End != 186 {
		t.Fatalf("clip %+v", q.Clip)
	}
	if a.Show.Visibility != "public" {
		t.Fatalf("%+v", a.Show)
	}

	// The last question: no next, no finish, open interval: no end.
	if a, err = e.f.PublicQuestionPage(ctx, s.Code, qB); err != nil || a.Question.Clip.End != 0 || a.Question.Clip.Start != 180 {
		t.Fatalf("%+v, %v", a.Question.Clip, err)
	}

	// The ID is case-sensitive: the lowercased ID is another question.
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, strings.ToLower(qA)); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatal(err)
	}
}

func TestPublicQuestionPage_Refusals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	s := e.createShow()
	e.airedQuestion(qA, dbo4askstage.QuestionFinished, 10, nil, "Unlisted show question")
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, qA); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatalf("unlisted show: %v", err)
	}
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, "q_short"); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatal(err)
	}
	if _, err := e.f.PublicQuestionPage(ctx, "zzzzzz", qA); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, qB); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatalf("missing question: %v", err)
	}
	for _, c := range []struct {
		status string
		sec    float64
		text   string
	}{
		{dbo4askstage.QuestionApproved, 10, "approved, not aired"},
		{dbo4askstage.QuestionHidden, 10, "hidden"},
		{dbo4askstage.QuestionFinished, 10, dbo4askstage.RemovedText},
	} {
		e.airedQuestion(qA, c.status, c.sec, nil, c.text)
		if _, err := e.f.PublicQuestionPage(ctx, s.Code, qA); !errors.Is(err, ErrQuestionNotFound) {
			t.Fatalf("%v: %v", c, err)
		}
	}
	e.setRecord(questionKey(qA), &dbo4askstage.QuestionDbo{Text: "never presented", Status: dbo4askstage.QuestionFinished})
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, qA); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatal(err)
	}
	// Aired, no stream and no number: no clip, number left out.
	e.setRecord(questionKey(qA), &dbo4askstage.QuestionDbo{Text: "!!!", Status: dbo4askstage.QuestionFinished, PresentedAt: atSec(1)})
	a, err := e.f.PublicQuestionPage(ctx, s.Code, qA)
	if err != nil || a.Question.Clip != nil || a.Question.Number != 0 || a.Question.Slug != "" || a.Question.Path != "/show/"+s.Code+"/q/"+qA {
		t.Fatalf("%+v, %v", a, err)
	}
	// Cancelled: none of its questions has a page, even one presented before.
	e.updateShow(testShow, update.ByFieldName("state", dbo4askstage.ShowStateCancelled))
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, qA); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatal(err)
	}
	// A plan answers as an unknown code does (R5), not "question not found".
	e.updateShow(testShow, update.ByFieldName("state", dbo4askstage.ShowStatePlanning))
	if _, err := e.f.PublicQuestionPage(ctx, s.Code, qA); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
}

func TestPublicShowHandle(t *testing.T) {
	for stored, want := range map[string]string{"TheCreator": "@TheCreator", "@TheCreator": "@TheCreator", "": "", "@": "",
		"https://youtube.com/@x": "", "UCa1B2c3D4e5F6g7H8i9J0kL": "@UCa1B2c3D4e5F6g7H8i9J0kL"} {
		got := publicShow(&dbo4askstage.ShowDbo{Channel: &dbo4askstage.ShowChannel{Platform: "youtube", ChannelID: testChannelID, Handle: stored}}).Handle
		if got != want {
			t.Errorf("%q: %q, want %q", stored, got, want)
		}
	}
	// A plan's typed channel (no verified channel ID) is never credited.
	if h := publicShow(&dbo4askstage.ShowDbo{Channel: &dbo4askstage.ShowChannel{Platform: "youtube", Handle: "@MrBeast"}}).Handle; h != "" {
		t.Fatalf("unverified handle %q", h)
	}
}

func TestPublicQuestionPage_Faults(t *testing.T) {
	for n := 2; n <= 4; n++ { // 1–2: the code's claim and show; 3: the question; 4: the next query
		e := newEnv(t)
		s := e.createShow()
		e.liveOnChannel(testShow, dbo4askstage.ShowVisibilityPublic)
		e.airedQuestion(qA, dbo4askstage.QuestionFinished, 10, nil, "q")
		f := e.facade(&faultyDB{inner: e.db, failAt: n})
		if _, err := f.PublicQuestionPage(context.Background(), s.Code, qA); !errors.Is(err, errFault) {
			t.Fatalf("fault at %d: %v", n, err)
		}
	}
}

func TestQuestionClip(t *testing.T) {
	yt := func(interval, offset int) dbo4askstage.StreamWatch {
		return dbo4askstage.StreamWatch{Platform: "youtube", VideoID: "dQw4w9WgXcQ", Interval: interval, OffsetSec: offset, Source: "host"}
	}
	twitch := dbo4askstage.StreamWatch{Platform: "twitch", Channel: "thecreator", Source: "host"}
	restart := t0.Add(time.Hour)
	stop0 := atSec(600)
	st := &dbo4askstage.ShowStream{
		Intervals: []dbo4askstage.StreamInterval{{Start: t0, Stop: stop0}, {Start: restart}},
		Watch:     []dbo4askstage.StreamWatch{twitch, yt(1, 0), yt(0, 2)},
	}
	cases := []struct {
		name         string
		st           *dbo4askstage.ShowStream
		presented    *time.Time
		next, finish *time.Time
		start, end   int
		nilClip      bool
	}{
		{name: "no stream", st: nil, presented: atSec(10), nilClip: true},
		{name: "before any interval", st: st, presented: atSec(-1), nilClip: true},
		{name: "between intervals", st: st, presented: atSec(700), nilClip: true},
		{name: "no youtube entry for the interval", st: &dbo4askstage.ShowStream{Intervals: st.Intervals, Watch: []dbo4askstage.StreamWatch{twitch}}, presented: atSec(10), nilClip: true},
		{name: "next in the interval", st: st, presented: atSec(100), next: atSec(150.5), start: 97, end: 153},
		{name: "start never negative", st: st, presented: atSec(1), next: atSec(30), start: 0, end: 32},
		{name: "next after the stop: the stop", st: st, presented: atSec(500), next: atSec(4000), start: 497, end: 602},
		{name: "finished: finish + pad", st: st, presented: atSec(500), finish: atSec(520), start: 497, end: 527},
		{name: "finished past the stop: the stop", st: st, presented: atSec(590), finish: atSec(599), start: 587, end: 602},
		{name: "second interval, open, unfinished", st: st, presented: atSec(3700), start: 95, end: 0},
		{name: "second interval, next", st: st, presented: atSec(3700), next: atSec(3760), start: 95, end: 160},
		{name: "end not after start: left out", st: &dbo4askstage.ShowStream{Intervals: st.Intervals, Watch: []dbo4askstage.StreamWatch{yt(0, -20)}}, presented: atSec(30), next: atSec(31), start: 5, end: 11},
		{name: "end not after start: left out (zero)", st: &dbo4askstage.ShowStream{Intervals: st.Intervals, Watch: []dbo4askstage.StreamWatch{yt(0, -40)}}, presented: atSec(30), next: atSec(31), start: 0, end: 0},
	}
	for _, c := range cases {
		got := questionClip(c.st, *c.presented, c.next, c.finish)
		if c.nilClip {
			if got != nil {
				t.Errorf("%s: %+v, want nil", c.name, got)
			}
			continue
		}
		if got == nil || got.Start != c.start || got.End != c.end || got.VideoID != "dQw4w9WgXcQ" {
			t.Errorf("%s: %+v, want start %d end %d", c.name, got, c.start, c.end)
		}
	}
}

func TestSlug(t *testing.T) {
	long := strings.Repeat("word ", 30)
	for in, want := range map[string]string{
		"How do you price a sponsorship?": "how-do-you-price-a-sponsorship",
		"  Ünïcode — café 2026  ":         "n-code-caf-2026",
		"!!!":                             "",
		long:                              strings.TrimSuffix(strings.Repeat("word-", 16), "-"),
		strings.Repeat("x", 100):          strings.Repeat("x", 80),
	} {
		if got := Slug(in); got != want || len(got) > MaxSlugBytes {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSetShowVisibility(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	e.createShowWith(testRequestID)
	req := SetShowVisibilityRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Visibility: "public"}
	e.calendar = newFakeCalendar(e.db) // the publisher's calendar, which holds the date
	e.createShowWith("dated-visibility-01")
	dated := SetShowVisibilityRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: ShowIDFor("space1", "u_org", "dated-visibility-01")}, Visibility: "public"}
	if p, err := e.facade(e.db).SetShowVisibility(ctx, organiser, dated); err != nil || p.Start == nil || p.DurationMinutes == 0 {
		t.Fatalf("the answer keeps the date: %+v, %v", p, err)
	}
	p, err := e.f.SetShowVisibility(ctx, organiser, req)
	if err != nil || p.Visibility != "public" {
		t.Fatalf("the answer keeps the date: %+v, %v", p, err)
	}
	if s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)); s.Settings.Visibility != "public" || s.Settings.CallerSeconds != 120 {
		t.Fatalf("stored %+v", s.Settings)
	}
	// A repeat writes nothing and answers the same.
	if p, err = e.f.SetShowVisibility(ctx, organiser, req); err != nil || p.Visibility != "public" {
		t.Fatalf("%+v, %v", p, err)
	}
	req.Visibility = "unlisted"
	if p, err = e.f.SetShowVisibility(ctx, organiser, req); err != nil || p.Visibility != "unlisted" {
		t.Fatalf("%+v, %v", p, err)
	}

	req.Visibility = "private"
	if _, err := e.f.SetShowVisibility(ctx, organiser, req); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	req.Visibility = "public"
	if _, err := e.f.SetShowVisibility(ctx, Caller{UserID: "u_stranger"}, req); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	gone := req
	gone.ShowID = ShowIDFor("space1", "u_org", "never-created-00001")
	if _, err := e.f.SetShowVisibility(ctx, organiser, gone); !errors.Is(err, ErrShowNotFound) {
		t.Fatal(err)
	}
	e.updateShow(testShow, update.ByFieldName("state", dbo4askstage.ShowStateCancelled))
	if _, err := e.f.SetShowVisibility(ctx, organiser, req); !errors.Is(err, ErrInvalidState) {
		t.Fatal(err)
	}
}

func TestSetShowVisibility_Faults(t *testing.T) {
	req := SetShowVisibilityRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Visibility: "public"}
	everyFault(t, func(e *env) { e.createShow() }, func(e *env, f *Facade) error {
		f.spaceRoles = defaultSpaceRoles()
		_, err := f.SetShowVisibility(context.Background(), organiser, req)
		return err
	})
}

func TestCreateShow_PublicVisibility(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	req := createReq("public-request-0001")
	req.Visibility = "public"
	p, _, err := e.f.CreateShow(ctx, organiser, req)
	if err != nil || p.Visibility != "public" {
		t.Fatalf("%+v, %v", p, err)
	}
	req = createReq("bad-visibility-0001")
	req.Visibility = "private"
	if _, _, err := e.f.CreateShow(ctx, organiser, req); !errors.Is(err, ErrBadRequest) {
		t.Fatal(err)
	}
	if p := e.plan("default-request-001"); p.Visibility != "unlisted" {
		t.Fatalf("default %q", p.Visibility)
	}
	_ = coretypes.SpaceID("")
}
