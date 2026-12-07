package facade4qnastage

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
)

func TestShowIDFor(t *testing.T) {
	// The vector is computed outside Go (Python hashlib and base64).
	if got := ShowIDFor("sp_k3v9q", "u_admin01", "0123456789abcdef"); got != "sh_6fkh4x2wlpqub2w4w2s6" {
		t.Fatalf("ShowIDFor = %q", got)
	}
	// Length-prefixed: "ab"+"c" and "a"+"bc" do not run together.
	a, b := ShowIDFor("ab", "c", "0123456789abcdef"), ShowIDFor("a", "bc", "0123456789abcdef")
	if a != "sh_bc57lqjh26lz5ty5zqes" || b != "sh_fxhlk65pagqytus2bto6" {
		t.Fatalf("ShowIDFor = %q, %q", a, b)
	}
	if !validShowID(a) || validShowID(a[:22]) || validShowID("xx"+a[2:]) || validShowID(a[:22]+"A") {
		t.Fatal("validShowID does not match ShowIDFor's form")
	}
}

// planEnv is an env whose facades have the Space roles port.
func planEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.spaceRoles = defaultSpaceRoles()
	e.f = e.facade(e.db)
	return e
}

// plan creates organiser's planning show of request rid.
func (e *env) plan(rid string) *PlannedShow {
	e.t.Helper()
	e.clock.tick()
	p, created, err := e.f.CreateShow(context.Background(), organiser, createReq(rid))
	if err != nil || !created {
		e.t.Fatalf("CreateShow %s: %v, created %v", rid, err, created)
	}
	return p
}

func (e *env) spaceRecord() *dbo4qnastage.SpaceDbo {
	return readRecord[dbo4qnastage.SpaceDbo](e.t, e.db, dal4qnastage.NewSpaceRecordKey(testShow.SpaceID))
}

func (e *env) claims() []slugs.ClaimInfo {
	e.t.Helper()
	claims, err := slugs.Enumerate(context.Background(), e.db, showSlugNamespace())
	if err != nil {
		e.t.Fatal(err)
	}
	return claims
}

func TestCreateShow_APlanAndItsCodeOnly(t *testing.T) {
	e := planEnv(t)
	e.clock.tick()
	req := createReq(testRequestID)
	req.Description = "We talk about home studios."
	req.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: "UCexample123", Handle: "@example-channel"}
	p, created, err := e.f.CreateShow(context.Background(), organiser, req)
	if err != nil || !created {
		t.Fatalf("CreateShow: %v, %v", err, created)
	}
	want := PlannedShow{ID: testShow.ShowID, SpaceID: testShow.SpaceID, State: "planning", Code: p.Code,
		Title: "Studio Q&A", Description: "We talk about home studios.", Level: ShowLevel{Kind: "text"}, CreatedBy: organiser.UserID, CreatedAt: e.clock.now(), Visibility: "unlisted"}
	if *p != want || !validCode(p.Code) {
		t.Fatalf("planned = %+v", p)
	}
	s := readRecord[dbo4qnastage.ShowDbo](t, e.db, dal4qnastage.NewShowKey(testShow))
	if s.Kind != dbo4qnastage.ShowKind || s.State != "planning" || s.Code != p.Code || s.StampID != "" ||
		*s.Channel != *req.Channel || s.Settings != (dbo4qnastage.ShowSettings{Visibility: "unlisted", CallerSeconds: 120, Counters: 10}) {
		t.Fatalf("stored show = %+v", s)
	}
	// The level is text, stored as its kind only (Sheet 1c, A), and the show
	// is not published.
	if !strings.Contains(raw(t, e.db, dal4qnastage.NewShowKey(testShow)), `"level":{"kind":"text"},`) || s.PublishedAt != nil {
		t.Fatalf("stored level %s, publishedAt %v", raw(t, e.db, dal4qnastage.NewShowKey(testShow)), s.PublishedAt)
	}
	// Every field of the sheet's show record is stored, null where unset.
	rawShow := raw(t, e.db, dal4qnastage.NewShowKey(testShow))
	for _, field := range []string{"kind", "title", "description", "channel", "level", "terms", "settings", "state", "outcome", "charge", "refund", "moves",
		"room", "stream", "callInsAired", "code", "stampID", "sweepAt", "happeningCheckedAt", "usage", "endedAt", "createdBy", "createdAt", "publishedAt"} {
		if !strings.Contains(rawShow, `"`+field+`":`) {
			t.Errorf("show record has no %q: %s", field, rawShow)
		}
	}
	// The claim in its approved shape, targeting {space}/{showID}.
	claims := e.claims()
	if len(claims) != 1 || string(claims[0].Slug) != p.Code || claims[0].TargetID != "space1/"+testShow.ShowID ||
		claims[0].TargetKind != "show" || claims[0].ClaimedBy != organiser.UserID || claims[0].Tombstoned {
		t.Fatalf("claims = %+v", claims)
	}
	if got := raw(t, e.db, dal4qnastage.NewSpaceRecordKey(testShow.SpaceID)); got != `{"showsCreated":{"count":1,"day":"2026-11-20"}}` {
		t.Fatalf("space record = %s", got)
	}
	// Nothing else: no controls, no list, no public note.
	for _, key := range []string{raw(t, e.db, dal4qnastage.NewControlsKey(testShow)), raw(t, e.db, dal4qnastage.NewOpenKey(testShow))} {
		if key != "absent" {
			t.Fatalf("a board record was made: %s", key)
		}
	}
}

func TestCreateShow_KeepsTheSpaceRecordsOtherFields(t *testing.T) {
	e := planEnv(t)
	e.setRecord(dal4qnastage.NewSpaceRecordKey(testShow.SpaceID), &dbo4qnastage.SpaceDbo{AutoRefunds: map[string]int{"2026-11": 1}})
	e.plan(testRequestID)
	if got := raw(t, e.db, dal4qnastage.NewSpaceRecordKey(testShow.SpaceID)); got != `{"autoRefunds":{"2026-11":1},"showsCreated":{"count":1,"day":"2026-11-20"}}` {
		t.Fatalf("space record = %s", got)
	}
	e.plan("rq-second-plan-0002")
	if c := e.spaceRecord().ShowsCreated; *c != (dbo4qnastage.ShowsCreated{Day: "2026-11-20", Count: 2}) {
		t.Fatalf("counter = %+v", c)
	}
}

func TestCreateShow_ARepeatReturnsTheFirstShowAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	first := e.plan(testRequestID)
	before := e.snapshot()
	// The same request ID with other content, within the same second.
	other := createReq(testRequestID)
	other.Title, other.Counters, other.Level = "Another title", new(200), new("video")
	again, created, err := e.f.CreateShow(ctx, organiser, other)
	if err != nil || created || *again != *first {
		t.Fatalf("repeat = %+v, %v, created %v", again, err, created)
	}
	if after := e.snapshot(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("a repeat wrote:\n%v\n%v", before, after)
	}
	// Content a new show would refuse is not checked on a repeat ("different
	// content returns the first show"); the request ID still is.
	refusable := createReq(testRequestID)
	refusable.Title, refusable.Description, refusable.Counters, refusable.CallerSeconds, refusable.Visibility, refusable.Level = "", strings.Repeat("x", 5001), new(5), 0, "public", new("audio")
	again, created, err = e.f.CreateShow(ctx, organiser, refusable)
	if err != nil || created || *again != *first {
		t.Fatalf("repeat with refusable content = %+v, %v, created %v", again, err, created)
	}
	if after := e.snapshot(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("a repeat with refusable content wrote:\n%v\n%v", before, after)
	}
	// The same request ID from another admin is another show.
	e.clock.tick()
	admin := Caller{UserID: "u_admin"}
	e.spaceRoles.(*fakeSpaceRoles).roles[admin.UserID] = []string{SpaceRoleAdmin}
	third, created, err := e.f.CreateShow(ctx, admin, createReq(testRequestID))
	if err != nil || !created || third.ID == first.ID || third.Code == first.Code {
		t.Fatalf("admin's show = %+v, %v", third, err)
	}
	// A repeat answers the show in whatever state it is now.
	e.publishPlan(testShow)
	again, created, err = e.f.CreateShow(ctx, organiser, other)
	if err != nil || created || again.State != dbo4qnastage.ShowStateScheduled || e.spaceRecord().ShowsCreated.Count != 2 {
		t.Fatalf("repeat after the state changed = %+v, %v", again, err)
	}
}

func TestCreateShow_Refusals(t *testing.T) {
	ctx := context.Background()
	with := func(edit func(r *CreateShowRequest)) CreateShowRequest {
		r := createReq(testRequestID)
		edit(&r)
		return r
	}
	long := func(n int) string { return strings.Repeat("x", n) }
	member := Caller{UserID: modUser.UserID}
	for _, tc := range []struct {
		name   string
		caller Caller
		req    CreateShowRequest
		want   error
	}{
		{"bad space", organiser, with(func(r *CreateShowRequest) { r.SpaceID = "Bad Space" }), ErrBadRequest},
		{"signed out", Caller{}, createReq(testRequestID), ErrShowNotFound},
		{"a member", member, createReq(testRequestID), ErrShowNotFound},
		{"a host of a show", hostUser, createReq(testRequestID), ErrShowNotFound},
		{"own roles are not used", Caller{UserID: "u_x", SpaceID: "space1", SpaceRoles: []string{SpaceRoleOwner}}, createReq(testRequestID), ErrShowNotFound},
		{"request ID too short", organiser, with(func(r *CreateShowRequest) { r.RequestID = long(15) }), ErrBadRequest},
		{"request ID too long", organiser, with(func(r *CreateShowRequest) { r.RequestID = long(65) }), ErrBadRequest},
		{"no title", organiser, with(func(r *CreateShowRequest) { r.Title = "" }), ErrBadRequest},
		{"title too long", organiser, with(func(r *CreateShowRequest) { r.Title = long(101) }), ErrBadRequest},
		{"agenda too long", organiser, with(func(r *CreateShowRequest) { r.Description = long(5001) }), ErrBadRequest},
		{"no channel platform", organiser, with(func(r *CreateShowRequest) { r.Channel = &dbo4qnastage.ShowChannel{Handle: "@a"} }), ErrBadRequest},
		{"channel handle too long", organiser, with(func(r *CreateShowRequest) {
			r.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", Handle: long(101)}
		}), ErrBadRequest},
		{"channel ID too long", organiser, with(func(r *CreateShowRequest) {
			r.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", ChannelID: long(101), Handle: "@a"}
		}), ErrBadRequest},
		{"visibility", organiser, with(func(r *CreateShowRequest) { r.Visibility = "private" }), ErrBadRequest},
		{"tallies", organiser, with(func(r *CreateShowRequest) { r.Counters = new(5) }), ErrBadRequest},
		{"no tallies", organiser, with(func(r *CreateShowRequest) { r.Counters = new(0) }), ErrBadRequest},
		{"level", organiser, with(func(r *CreateShowRequest) { r.Level = new("audio") }), ErrBadRequest},
		{"empty level", organiser, with(func(r *CreateShowRequest) { r.Level = new("") }), ErrBadRequest},
		{"caller seconds", organiser, with(func(r *CreateShowRequest) { r.CallerSeconds = 0 }), ErrBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := planEnv(t)
			_, _, err := e.f.CreateShow(ctx, tc.caller, tc.req)
			wantErr(t, err, tc.want)
			if exists(t, e.db, dal4qnastage.NewShowKey(testShow)) || len(e.claims()) != 0 {
				t.Fatal("a refused create wrote")
			}
		})
	}
	// The bounds themselves pass: 16 and 64 characters, 100 and 5,000 bytes.
	for _, r := range []CreateShowRequest{
		with(func(r *CreateShowRequest) { r.RequestID = long(16) }),
		with(func(r *CreateShowRequest) { r.RequestID = strings.Repeat("é", 64) }),
		with(func(r *CreateShowRequest) {
			r.Title, r.Description, r.Visibility, r.Counters, r.Level = long(100), long(5000), "unlisted", new(200), new("video")
			r.Channel = &dbo4qnastage.ShowChannel{Platform: long(100), Handle: long(100)}
		}),
	} {
		e := planEnv(t)
		e.clock.tick()
		if _, _, err := e.f.CreateShow(ctx, organiser, r); err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	// Without the port every caller is refused (fail closed); a failing port fails.
	e := newEnv(t)
	_, _, err := e.f.CreateShow(ctx, organiser, createReq(testRequestID))
	wantErr(t, err, ErrShowNotFound)
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: &fakeSpaceRoles{err: errFault}})
	_, _, err = f.CreateShow(ctx, organiser, createReq(testRequestID))
	wantErr(t, err, errFault)
	// An unsigned caller is refused before the port is asked, whatever it answers.
	f = newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: anySpace{"": {SpaceRoleOwner}}})
	_, _, err = f.CreateShow(ctx, Caller{}, createReq(testRequestID))
	wantErr(t, err, ErrShowNotFound)
}

func TestCreateShow_OneActionASecond(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	first := e.plan(testRequestID)
	again, _, err := e.f.CreateShow(ctx, organiser, createReq(testRequestID))
	if err != nil || again.Code != first.Code {
		t.Fatalf("retry = %+v, %v", again, err)
	}
	_, _, err = e.f.CreateShow(ctx, organiser, createReq(otherRequestID))
	wantErr(t, err, ErrTooFast)
}

// setState writes a show's state directly, for states no built step reaches.
func (e *env) setState(show dal4qnastage.ShowRef, state string) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4qnastage.NewShowKey(show), []update.Update{update.ByFieldName(dbo4qnastage.FieldState, state)})
	}); err != nil {
		e.t.Fatal(err)
	}
}

func rid(n int) string { return fmt.Sprintf("rq-limit-test-%04d", n) }

func TestCreateShow_TwentyNotStarted(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	var ids []string
	for n := range 20 {
		ids = append(ids, e.plan(rid(n)).ID)
	}
	// Scheduled (the code's "paid") counts as not started too.
	e.publishPlan(dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ids[0]})
	e.clock.tick()
	before := e.snapshot()
	_, _, err := e.f.CreateShow(ctx, organiser, createReq(rid(20)))
	wantErr(t, err, ErrNotStartedLimit)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) || len(e.claims()) != 20 {
		t.Fatal("a refused create wrote")
	}
	// Live shows count inside the same limit (Sheet 1d, C-3): going live
	// changes no count, so the limit still refuses.
	e.setState(dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ids[0]}, dbo4qnastage.ShowStateLive)
	_, _, err = e.f.CreateShow(ctx, organiser, createReq(rid(20)))
	wantErr(t, err, ErrNotStartedLimit)
	// Ended and cancelled shows do not count: each frees one slot.
	e.setState(dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ids[0]}, dbo4qnastage.ShowStateEnded)
	e.plan(rid(20))
	e.setState(dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ids[1]}, dbo4qnastage.ShowStateCancelled)
	e.plan(rid(21))
	// Another Space's shows do not count.
	e.clock.tick()
	other := createReq(rid(30))
	other.SpaceID = "space2"
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: anySpace{organiser.UserID: {SpaceRoleOwner}}})
	if _, _, err := f.CreateShow(ctx, organiser, other); err != nil {
		t.Fatalf("another Space: %v", err)
	}
}

// anySpace answers the same roles in every Space.
type anySpace map[string][]string

func (r anySpace) SpaceRoles(_ context.Context, userID string, _ coretypes.SpaceID) ([]string, error) {
	return r[userID], nil
}

func TestCreateShow_FiftyADayIncludingDeleted(t *testing.T) {
	ctx := context.Background()
	// The machine's zone is not the day's: days are UTC (M-5).
	local := time.Local
	time.Local = time.FixedZone("UTC+3", 3*3600)
	t.Cleanup(func() { time.Local = local })
	e := planEnv(t)
	e.clock.t = time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)
	for n := range 50 {
		p := e.plan(rid(n))
		e.clock.tick()
		if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if c := e.spaceRecord().ShowsCreated; *c != (dbo4qnastage.ShowsCreated{Day: "2026-11-20", Count: 50}) {
		t.Fatalf("counter = %+v", c)
	}
	e.clock.t = time.Date(2026, 11, 20, 23, 59, 59, 0, time.UTC)
	before := e.snapshot()
	_, _, err := e.f.CreateShow(ctx, organiser, createReq(rid(50)))
	wantErr(t, err, ErrPerDayLimit)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) || len(e.claims()) != 50 {
		t.Fatal("a refused create wrote")
	}
	// The UTC day turns: the counter starts again at 1.
	e.clock.t = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	e.plan(rid(50))
	if c := e.spaceRecord().ShowsCreated; *c != (dbo4qnastage.ShowsCreated{Day: "2026-11-21", Count: 1}) {
		t.Fatalf("counter after the day turned = %+v", c)
	}
	// A clock in another zone counts UTC days.
	e.clock.t = time.Date(2026, 11, 21, 20, 0, 0, 0, time.FixedZone("UTC-5", -5*3600)) // 01:00 UTC on the 22nd
	e.plan(rid(51))
	if c := e.spaceRecord().ShowsCreated; c.Day != "2026-11-22" || c.Count != 1 {
		t.Fatalf("counter = %+v", c)
	}
}

func TestCreateShow_AfterADeleteARepeatCreatesAgain(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	first := e.plan(testRequestID)
	e.clock.tick()
	if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: first.ID}); err != nil {
		t.Fatal(err)
	}
	again := e.plan(testRequestID)
	if again.ID != first.ID || again.Code == first.Code || e.spaceRecord().ShowsCreated.Count != 2 {
		t.Fatalf("again = %+v (first %+v)", again, first)
	}
}

func TestCreateShow_CodeClashes(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	at := func(random ...[]byte) *Facade {
		return newFacade(e.db, Options{Now: e.clock.now, Random: prefixReader(random...), SpaceRoles: defaultSpaceRoles()})
	}
	e.clock.tick()
	a, _, err := at(repeat(0, 6)).CreateShow(ctx, organiser, createReq(rid(0)))
	if err != nil || a.Code != "222222" {
		t.Fatalf("first show: %+v, %v", a, err)
	}
	// A retired code is a claim too: it is never drawn again.
	e.clock.tick()
	b, _, err := at(repeat(1, 6)).CreateShow(ctx, organiser, createReq(rid(1)))
	if err != nil || b.Code != "333333" {
		t.Fatalf("second show: %+v, %v", b, err)
	}
	e.clock.tick()
	if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: b.SpaceID, ShowID: b.ID}); err != nil {
		t.Fatal(err)
	}
	// Two clashes, then a free code, in one transaction.
	e.clock.tick()
	c, _, err := at(repeat(0, 6), repeat(1, 6), repeat(2, 6)).CreateShow(ctx, organiser, createReq(rid(2)))
	if err != nil || c.Code != "444444" {
		t.Fatalf("third show: %+v, %v", c, err)
	}
	// Five clashes: 503, nothing written, nothing counted.
	e.clock.tick()
	before := e.snapshot()
	_, _, err = at(repeat(0, 6*5)).CreateShow(ctx, organiser, createReq(rid(3)))
	wantErr(t, err, ErrNoFreeCode)
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) || e.spaceRecord().ShowsCreated.Count != 3 {
		t.Fatal("five clashes wrote")
	}
}

func TestCreateShow_RandomSourceFails(t *testing.T) {
	e := planEnv(t)
	f := newFacade(e.db, Options{Now: e.clock.now, Random: &failingReader{}, SpaceRoles: defaultSpaceRoles()})
	_, _, err := f.CreateShow(context.Background(), organiser, createReq(testRequestID))
	wantErr(t, err, errFault)
}

func TestCreateShow_EveryStorageFault(t *testing.T) {
	plan := func(e *env) { e.spaceRoles = defaultSpaceRoles() }
	step := func(e *env, f *Facade) error {
		_, _, err := f.CreateShow(context.Background(), organiser, createReq(testRequestID))
		return err
	}
	everyFault(t, plan, step)
	// With the space record there already, and with a clash.
	everyFault(t, func(e *env) {
		plan(e)
		e.random = repeat(0, 6)
		e.f = e.facade(e.db)
		e.clock.tick()
		if _, _, err := e.f.CreateShow(context.Background(), organiser, createReq(otherRequestID)); err != nil {
			e.t.Fatal(err)
		}
	}, func(e *env, f *Facade) error {
		f.random = prefixReader(repeat(0, 6))
		return step(e, f)
	})
	// A repeat: one read.
	everyFault(t, func(e *env) { plan(e); e.f = e.facade(e.db); e.plan(testRequestID) }, step)
}

func TestResolveCode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	for _, code := range []string{"", "abc", "aaaaaa", "999999"} {
		_, err := e.f.ResolveCode(ctx, code)
		wantErr(t, err, ErrShowNotFound)
	}
	claim := func(code, target string) {
		if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, target, "show")
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for code, target := range map[string]string{"bbbbbb": "no-slash", "cccccc": "Bad Space/sh_x", "dddddd": "space1/"} {
		claim(code, target)
		if _, err := e.f.ResolveCode(ctx, code); err == nil || err == ErrShowNotFound {
			t.Fatalf("a malformed target %q resolved: %v", target, err)
		}
	}
	// A claim whose show is gone answers the unknown-code error.
	claim("ffffff", "space1/sh_gone")
	_, err := e.f.ResolveCode(ctx, "ffffff")
	wantErr(t, err, ErrShowNotFound)
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return slugs.Release(ctx, tx, showSlugNamespace(), show.Code)
	}); err != nil {
		t.Fatal(err)
	}
	_, err = e.f.ResolveCode(ctx, show.Code)
	wantErr(t, err, ErrShowNotFound)

	everyFault(t, func(e *env) {
		e.random = repeat(0, 26)
		e.f = e.facade(e.db)
		e.createShow()
	}, func(e *env, f *Facade) error {
		_, err := f.ResolveCode(ctx, "222222")
		return err
	})
}

// A plan's code is refused for everyone, with the unknown-code error, and is
// never remembered: once the show is past planning, the next lookup finds it.
func TestResolveCode_RefusesAPlanAndDoesNotRememberIt(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	for range 2 {
		_, err := e.f.ResolveCode(ctx, p.Code)
		wantErr(t, err, ErrShowNotFound)
	}
	if _, ok := e.f.codes.get(p.Code, e.clock.now()); ok {
		t.Fatal("a plan's code was remembered")
	}
	e.publishPlan(testShow)
	if ref, err := e.f.ResolveCode(ctx, p.Code); err != nil || ref != testShow {
		t.Fatalf("after planning: %+v, %v", ref, err)
	}
	if _, ok := e.f.codes.get(p.Code, e.clock.now()); !ok {
		t.Fatal("a show past planning was not remembered")
	}
}
