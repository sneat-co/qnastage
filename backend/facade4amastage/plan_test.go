package facade4amastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// The identities of R5: only the Space's owner and admins see or change a plan.
var (
	planAdmin   = Caller{UserID: "u_admin"}
	planMember  = Caller{UserID: modUser.UserID} // a contributor of the Space
	planOutside = Caller{UserID: "u_outside"}
)

func planRoles() *fakeSpaceRoles {
	r := defaultSpaceRoles()
	r.roles[planAdmin.UserID] = []string{SpaceRoleAdmin}
	return r
}

func strp(s string) *string { return &s }

func TestEditShow(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}
	edited, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("AMA: home studios"), Description: strp("We talk about…")})
	if err != nil || edited.Title != "AMA: home studios" || edited.Description != "We talk about…" || edited.Code != p.Code {
		t.Fatalf("edit = %+v, %v", edited, err)
	}
	s := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(testShow))
	if s.Title != edited.Title || s.Description != edited.Description {
		t.Fatalf("stored = %+v", s)
	}
	// One field only; the other is kept. An unchanged value writes nothing.
	if edited, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Description: strp("")}); err != nil || edited.Title != "AMA: home studios" || edited.Description != "" {
		t.Fatalf("edit = %+v, %v", edited, err)
	}
	counted := &faultyDB{inner: e.db}
	f := e.facade(counted)
	if _, err = f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("AMA: home studios"), Description: strp("")}); err != nil {
		t.Fatal(err)
	}
	if counted.ops != 1 {
		t.Fatalf("an unchanged edit made %d storage operations, want the 1 read", counted.ops)
	}
	for name, tc := range map[string]struct {
		req  EditShowRequest
		want error
	}{
		"empty title":    {EditShowRequest{ShowRequest: req, Title: strp("")}, ErrBadRequest},
		"long title":     {EditShowRequest{ShowRequest: req, Title: strp(strings.Repeat("x", 101))}, ErrBadRequest},
		"long agenda":    {EditShowRequest{ShowRequest: req, Description: strp(strings.Repeat("x", 5001))}, ErrBadRequest},
		"bad space":      {EditShowRequest{ShowRequest: ShowRequest{SpaceID: "Bad Space", ShowID: p.ID}}, ErrBadRequest},
		"not a show ID":  {EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: "hp8Fz"}}, ErrShowNotFound},
		"no such show":   {EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: ShowIDFor("space1", "u_org", "rq-never-made-0000")}}, ErrShowNotFound},
		"another Space":  {EditShowRequest{ShowRequest: ShowRequest{SpaceID: "space2", ShowID: p.ID}}, ErrShowNotFound},
		"bounds pass at": {EditShowRequest{ShowRequest: req, Title: strp(strings.Repeat("x", 100)), Description: strp(strings.Repeat("x", 5000))}, nil},
	} {
		_, err := e.f.EditShow(ctx, organiser, tc.req)
		wantErrOrNil(t, name, err, tc.want)
	}
	// A show past planning: the same 404, for everyone.
	e.publishPlan(testShow)
	_, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("New")})
	wantErr(t, err, ErrShowNotFound)

	everyFault(t, func(e *env) { e.spaceRoles = defaultSpaceRoles(); e.f = e.facade(e.db); e.plan(testRequestID) }, func(e *env, f *Facade) error {
		_, err := f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}, Title: strp("New")})
		return err
	})
}

func wantErrOrNil(t *testing.T, name string, err, want error) {
	t.Helper()
	if want == nil {
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return
	}
	if !errors.Is(err, want) {
		t.Fatalf("%s: error = %v, want %v", name, err, want)
	}
}

func TestDeleteShow(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	keep := e.plan(otherRequestID)
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}
	if err := e.f.DeleteShow(ctx, organiser, req); err != nil {
		t.Fatal(err)
	}
	if exists(t, e.db, dal4amastage.NewShowKey(testShow)) {
		t.Fatal("the show is still there")
	}
	// The code is retired with a tombstone that keeps claimedBy; the other plan's is untouched.
	for _, c := range e.claims() {
		if string(c.Slug) == p.Code && (!c.Tombstoned || c.ClaimedBy != organiser.UserID || c.TargetID != "space1/"+p.ID) {
			t.Fatalf("retired claim = %+v", c)
		}
		if string(c.Slug) == keep.Code && c.Tombstoned {
			t.Fatal("another plan's code was retired")
		}
	}
	_, err := e.f.ResolveCode(ctx, p.Code)
	wantErr(t, err, ErrShowNotFound)
	// A repeat answers success and writes nothing.
	before := e.snapshot()
	if err := e.f.DeleteShow(ctx, organiser, req); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
		t.Fatal("a repeated delete wrote")
	}
	// Refusals.
	wantErr(t, e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: "Bad Space", ShowID: p.ID}), ErrBadRequest)
	wantErr(t, e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: "x"}), ErrShowNotFound)
	otherReq := ShowRequest{SpaceID: testShow.SpaceID, ShowID: keep.ID}
	other := dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: keep.ID}
	charged := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(other))
	charged.Charge = &dbo4amastage.ShowCharge{ID: "dc_x"}
	e.setRecord(dal4amastage.NewShowKey(other), charged)
	wantErr(t, e.f.DeleteShow(ctx, organiser, otherReq), ErrInvalidState)
	charged.Charge = nil
	e.setRecord(dal4amastage.NewShowKey(other), charged)
	e.publishPlan(other)
	wantErr(t, e.f.DeleteShow(ctx, organiser, otherReq), ErrShowNotFound)
	if !exists(t, e.db, dal4amastage.NewShowKey(other)) {
		t.Fatal("a refused delete deleted")
	}
}

// A claim that is missing, already retired or names another show (a fault):
// the show is still deleted and no tombstone is written.
func TestDeleteShow_AFaultyClaimGetsNoTombstone(t *testing.T) {
	ctx := context.Background()
	for _, fault := range []string{"missing", "retired", "elsewhere"} {
		t.Run(fault, func(t *testing.T) {
			e := planEnv(t)
			p := e.plan(testRequestID)
			s := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(testShow))
			switch fault {
			case "missing":
				s.Code = "zzzzzz"
			case "retired":
				e.retire(p.Code)
			case "elsewhere":
				e.claim("yyyyyy", "space1/sh_another")
				s.Code = "yyyyyy"
			}
			e.setRecord(dal4amastage.NewShowKey(testShow), s)
			claims := fmt.Sprint(e.claims())
			if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}); err != nil {
				t.Fatal(err)
			}
			if exists(t, e.db, dal4amastage.NewShowKey(testShow)) {
				t.Fatal("the show is still there")
			}
			if fault != "retired" && fmt.Sprint(e.claims()) != claims {
				t.Fatalf("a claim changed: %v", e.claims())
			}
		})
	}
}

func TestDeleteShow_EveryStorageFault(t *testing.T) {
	everyFault(t, func(e *env) { e.spaceRoles = defaultSpaceRoles(); e.f = e.facade(e.db); e.plan(testRequestID) }, func(e *env, f *Facade) error {
		return f.DeleteShow(context.Background(), organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID})
	})
}

func TestPlanningShows(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	shows, err := e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || shows == nil || len(shows) != 0 {
		t.Fatalf("no plans = %v, %v", shows, err)
	}
	a := e.plan(rid(0))
	b := e.plan(rid(1))
	c := e.plan(rid(2))
	// Earlier, and at the same createdAt (ordered by ID), by an admin: the
	// one-a-second limit is per person.
	planAs := func(at time.Time, rid string) *PlannedShow {
		e.clock.t = at
		p, _, err := e.f.CreateShow(ctx, planAdmin, createReq(rid))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	d := planAs(a.CreatedAt.Add(-time.Hour), rid(3))
	sameAsC := planAs(c.CreatedAt, rid(4))
	e.publishPlan(dal4amastage.ShowRef{SpaceID: b.SpaceID, ShowID: b.ID})
	shows, err = e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil {
		t.Fatal(err)
	}
	newest := []string{c.ID, sameAsC.ID}
	if strings.Compare(sameAsC.ID, c.ID) > 0 {
		newest = []string{sameAsC.ID, c.ID}
	}
	want := append(newest, b.ID, a.ID, d.ID) // b is published (scheduled), and listed since slice 9
	var got []string
	for _, s := range shows {
		got = append(got, s.ID)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) || *shows[3] != *a {
		t.Fatalf("plans = %v, want %v", got, want)
	}
	_, err = e.f.PlanningShows(ctx, organiser, "Bad Space")
	wantErr(t, err, ErrBadRequest)
	if shows, err := e.f.PlanningShows(ctx, organiser, "space2"); err == nil {
		t.Fatalf("another Space's plans: %v", shows)
	}
	everyFault(t, func(e *env) { e.spaceRoles = defaultSpaceRoles(); e.f = e.facade(e.db); e.plan(testRequestID) }, func(e *env, f *Facade) error {
		_, err := f.PlanningShows(ctx, organiser, testShow.SpaceID)
		return err
	})
}

func TestPlanningListReturnsOnlyDraftVideoChannelLocators(t *testing.T) {
	e := planEnv(t)
	p := e.plan(testRequestID)
	ref := dal4amastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: p.ID}
	show := readRecord[dbo4amastage.ShowDbo](t, e.db, dal4amastage.NewShowKey(ref))
	channel := dbo4amastage.ShowChannel{Platform: "youtube", Handle: "@organizer"}
	show.Channel = &channel
	for _, tc := range []struct {
		kind  string
		state string
		want  bool
	}{
		{dbo4amastage.LevelVideo, dbo4amastage.ShowStatePlanning, true},
		{dbo4amastage.LevelText, dbo4amastage.ShowStatePlanning, false},
		{dbo4amastage.LevelVideo, dbo4amastage.ShowStateScheduled, false},
	} {
		show.Level = &dbo4amastage.ShowLevel{Kind: tc.kind}
		show.State = tc.state
		putShow(t, e.db, ref, show)
		list, err := e.f.PlanningShows(t.Context(), organiser, ref.SpaceID)
		if err != nil || len(list) != 1 {
			t.Fatalf("planning list: %v %v", list, err)
		}
		got := list[0].Channel
		if (got != nil) != tc.want || got != nil && *got != channel {
			t.Fatalf("%s/%s locator=%v", tc.kind, tc.state, got)
		}
	}
	if _, err := e.f.PlanningShows(t.Context(), planOutside, ref.SpaceID); !errors.Is(err, ErrShowNotFound) {
		t.Fatalf("unrelated account: %v", err)
	}
}

func TestShowByCode(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	got, err := e.f.ShowByCode(ctx, organiser, p.Code)
	if err != nil || *got != *p {
		t.Fatalf("show_by_code = %+v, %v", got, err)
	}
	// Never the memory: a retired code is refused at once.
	for _, code := range []string{"", "bad", "zzzzzz"} {
		_, err := e.f.ShowByCode(ctx, organiser, code)
		wantErr(t, err, ErrShowNotFound)
	}
	// A role lookup that fails answers as an unknown code does (logged), for
	// a plan the code names: the answer never tells that the plan exists.
	for _, fault := range []error{errFault, context.DeadlineExceeded, context.Canceled} {
		f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: &fakeSpaceRoles{err: fault}})
		_, err = f.ShowByCode(ctx, organiser, p.Code)
		wantErr(t, err, ErrShowNotFound)
	}
	// A published show is answered too (slice 9): state and publishedAt.
	e.publishPlan(testShow)
	published, err := e.f.ShowByCode(ctx, organiser, p.Code)
	if err != nil || published.State != dbo4amastage.ShowStateScheduled || published.PublishedAt == nil || published.ID != p.ID {
		t.Fatalf("a published show = %+v, %v", published, err)
	}
	everyFault(t, func(e *env) {
		e.spaceRoles = defaultSpaceRoles()
		e.random = repeat(0, 6)
		e.f = e.facade(e.db)
		e.plan(testRequestID)
	}, func(e *env, f *Facade) error {
		_, err := f.ShowByCode(ctx, organiser, "222222")
		return err
	})
}

// R5: the five staff steps × {anonymous, a signed-in non-member, a member, an
// admin, the owner}, and the port unwired. Only the owner and admins pass;
// everyone else gets ErrShowNotFound, exactly as for a show that does not
// exist.
func TestPlanningSteps_WhoMayAct(t *testing.T) {
	ctx := context.Background()
	steps := map[string]func(f *Facade, c Caller, p *PlannedShow) error{
		"create": func(f *Facade, c Caller, p *PlannedShow) error {
			_, _, err := f.CreateShow(ctx, c, createReq("rq-matrix-create-01"))
			return err
		},
		"edit": func(f *Facade, c Caller, p *PlannedShow) error {
			_, err := f.EditShow(ctx, c, EditShowRequest{ShowRequest: ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}, Title: strp("New")})
			return err
		},
		"delete": func(f *Facade, c Caller, p *PlannedShow) error {
			return f.DeleteShow(ctx, c, ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID})
		},
		"list": func(f *Facade, c Caller, p *PlannedShow) error {
			_, err := f.PlanningShows(ctx, c, p.SpaceID)
			return err
		},
		"show_by_code": func(f *Facade, c Caller, p *PlannedShow) error {
			_, err := f.ShowByCode(ctx, c, p.Code)
			return err
		},
	}
	for name, step := range steps {
		for _, who := range []struct {
			name   string
			caller Caller
			unwire bool
			pass   bool
		}{
			{"anonymous", Caller{}, false, false},
			{"non-member", planOutside, false, false},
			{"member", planMember, false, false},
			{"a host of a show", hostUser, false, false},
			{"admin", planAdmin, false, true},
			{"owner", Caller{UserID: organiser.UserID}, false, true},
			{"owner, port unwired", organiser, true, false},
		} {
			t.Run(name+"/"+who.name, func(t *testing.T) {
				e := planEnv(t)
				e.spaceRoles = planRoles()
				e.f = e.facade(e.db)
				p := e.plan(testRequestID)
				f := e.f
				if who.unwire {
					f = newFacade(e.db, Options{Now: e.clock.now})
				}
				e.clock.tick()
				before := e.snapshot()
				err := step(f, who.caller, p)
				if who.pass {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				wantErr(t, err, ErrShowNotFound)
				if fmt.Sprint(e.snapshot()) != fmt.Sprint(before) {
					t.Fatal("a refused step wrote")
				}
			})
		}
	}
}

// A plan's code is refused by every by-code step for every identity, with the
// unknown-code error, owners and admins included (they use ShowByCode).
func TestByCode_APlanIsAnUnknownCodeForEveryone(t *testing.T) {
	e := planEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	p := e.plan(testRequestID)
	q := questionID("u", "r")
	steps := byCodeSteps(e, q)
	for name, step := range steps {
		for _, c := range []Caller{{UserID: organiser.UserID}, planAdmin, planMember, planOutside, hostUser} {
			for _, code := range []string{p.Code, "zzzzzz"} {
				wantErrOrNil(t, name+" "+c.UserID+" "+code, step(c, code), ErrShowNotFound)
			}
		}
	}
	if _, ok := e.f.codes.get(p.Code, e.clock.now()); ok {
		t.Fatal("a plan's code was remembered")
	}
	// Nothing was written under the plan.
	if raw(t, e.db, dal4amastage.NewControlsKey(testShow)) != "absent" || len(e.claims()) != 1 {
		t.Fatal("a by-code step wrote for a plan")
	}
}

func TestEditPlanningVideoReplacesLocatorAndClearsPriorEvidence(t *testing.T) {
	e := planEnv(t)
	p := e.plan(testRequestID)
	req := EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}, Channel: &dbo4amastage.ShowChannel{Platform: "youtube", Handle: "@next"}}
	key := dal4amastage.NewShowKey(testShow)
	obj := readRecord[dbo4amastage.ShowDbo](t, e.db, key)
	prior := &dbo4amastage.ShowChannel{Platform: "youtube", Handle: "@prior"}
	count := int64(950)
	obj.Channel = prior
	obj.Level = &dbo4amastage.ShowLevel{Kind: "video", Subscribers: &count, Band: "0", Source: "manual", PriceMinor: 1900, Currency: "EUR"}
	store := func() { e.setRecord(key, obj) }
	edit := func(c Caller, r EditShowRequest, want error) {
		t.Helper()
		_, err := e.f.EditShow(t.Context(), c, r)
		wantErrOrNil(t, "edit", err, want)
	}
	store()
	edit(planOutside, req, ErrShowNotFound)
	bad := req
	bad.Channel = &dbo4amastage.ShowChannel{Handle: "@next"}
	edit(organiser, bad, ErrBadRequest)
	same := req
	same.Channel = prior
	edit(organiser, same, nil)
	if after := readRecord[dbo4amastage.ShowDbo](t, e.db, key); after.Level.Subscribers == nil {
		t.Fatal("unchanged locator lost its evidence")
	}
	for _, state := range []string{"booked", "charged", "scheduled", "text"} {
		switch state {
		case "booked":
			obj.PurchaseID = "purchase"
		case "charged":
			obj.Charge = &dbo4amastage.ShowCharge{ID: "dc"}
		case "scheduled":
			obj.State = "scheduled"
		case "text":
			obj.Level.Kind = "text"
		}
		store()
		want := ErrInvalidState
		if state == "scheduled" {
			want = ErrShowNotFound
		}
		edit(organiser, req, want)
		obj.PurchaseID = ""
		obj.Charge = nil
		obj.State = "planning"
		obj.Level.Kind = "video"
	}
	store()
	edit(organiser, req, nil)
	after := readRecord[dbo4amastage.ShowDbo](t, e.db, key)
	if *after.Channel != *req.Channel || *after.Level != (dbo4amastage.ShowLevel{Kind: "video"}) {
		t.Fatalf("edited channel evidence: %+v, %+v", after.Channel, after.Level)
	}
	// A plan never sets channel.channelID (go live does, from a verified channel).
	spoof := req
	spoof.Channel = &dbo4amastage.ShowChannel{Platform: "youtube", ChannelID: "UCfake000000000000000000", Handle: "@spoof"}
	edit(organiser, spoof, nil)
	if after := readRecord[dbo4amastage.ShowDbo](t, e.db, key); after.Channel.ChannelID != "" || after.Channel.Handle != "@spoof" {
		t.Fatalf("a plan's channel kept a sent channelID: %+v", after.Channel)
	}
}
