package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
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
	s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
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
	if _, err := e.f.prepareForPublish(ctx, testShow); err != nil {
		t.Fatal(err)
	}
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
	if exists(t, e.db, dal4askstage.NewShowKey(testShow)) {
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
	other := dal4askstage.ShowRef{SpaceID: testShow.SpaceID, ShowID: keep.ID}
	charged := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(other))
	charged.Charge = &dbo4askstage.ShowCharge{ID: "dc_x"}
	e.setRecord(dal4askstage.NewShowKey(other), charged)
	wantErr(t, e.f.DeleteShow(ctx, organiser, otherReq), ErrInvalidState)
	charged.Charge = nil
	e.setRecord(dal4askstage.NewShowKey(other), charged)
	if _, err := e.f.prepareForPublish(ctx, other); err != nil {
		t.Fatal(err)
	}
	wantErr(t, e.f.DeleteShow(ctx, organiser, otherReq), ErrShowNotFound)
	if !exists(t, e.db, dal4askstage.NewShowKey(other)) {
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
			s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow))
			switch fault {
			case "missing":
				s.Code = "zzzzzz"
			case "retired":
				e.retire(p.Code)
			case "elsewhere":
				e.claim("yyyyyy", "space1/sh_another")
				s.Code = "yyyyyy"
			}
			e.setRecord(dal4askstage.NewShowKey(testShow), s)
			claims := fmt.Sprint(e.claims())
			if err := e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}); err != nil {
				t.Fatal(err)
			}
			if exists(t, e.db, dal4askstage.NewShowKey(testShow)) {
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
	if _, err := e.f.prepareForPublish(ctx, dal4askstage.ShowRef{SpaceID: b.SpaceID, ShowID: b.ID}); err != nil {
		t.Fatal(err)
	}
	shows, err = e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil {
		t.Fatal(err)
	}
	newest := []string{c.ID, sameAsC.ID}
	if strings.Compare(sameAsC.ID, c.ID) > 0 {
		newest = []string{sameAsC.ID, c.ID}
	}
	want := append(newest, a.ID, d.ID)
	var got []string
	for _, s := range shows {
		got = append(got, s.ID)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) || *shows[2] != *a {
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
	if _, err := e.f.prepareForPublish(ctx, testShow); err != nil {
		t.Fatal(err)
	}
	_, err = e.f.ShowByCode(ctx, organiser, p.Code)
	wantErr(t, err, ErrShowNotFound)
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
	ctx := context.Background()
	e := planEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	p := e.plan(testRequestID)
	q := questionID("u", "r")
	steps := map[string]func(c Caller, code string) error{
		"live": func(_ Caller, code string) error { _, err := e.f.LiveByCode(ctx, code); return err },
		"list": func(_ Caller, code string) error { _, err := e.f.ListByCode(ctx, code, 0); return err },
		"page": func(_ Caller, code string) error { _, err := e.f.PageByCode(ctx, code, 0, 0); return err },
		"my_questions": func(c Caller, code string) error {
			_, err := e.f.MyQuestionsByCode(ctx, c, code)
			return err
		},
		"host_board": func(c Caller, code string) error { _, err := e.f.HostBoardByCode(ctx, c, code); return err },
		"submit": func(c Caller, code string) error {
			_, err := e.f.SubmitQuestionByCode(ctx, c, SubmitByCodeRequest{Code: code, RequestID: "r1", Text: "Hi?", DisplayName: "V"})
			return err
		},
		"vote": func(c Caller, code string) error {
			_, err := e.f.VoteByCode(ctx, c, VoteByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"withdraw": func(c Caller, code string) error {
			_, err := e.f.RemoveOwnQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"approve": func(c Caller, code string) error {
			_, err := e.f.ApproveQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"set_submissions": func(c Caller, code string) error {
			_, err := e.f.SetSubmissionsByCode(ctx, c, SetSubmissionsByCodeRequest{Code: code, Submissions: "paused"})
			return err
		},
		"end": func(c Caller, code string) error { _, err := e.f.EndShowByCode(ctx, c, code); return err },
	}
	for name, step := range steps {
		for _, c := range []Caller{{UserID: organiser.UserID}, planAdmin, planMember, planOutside} {
			for _, code := range []string{p.Code, "zzzzzz"} {
				wantErrOrNil(t, name+" "+c.UserID+" "+code, step(c, code), ErrShowNotFound)
			}
		}
	}
	if _, ok := e.f.codes.get(p.Code, e.clock.now()); ok {
		t.Fatal("a plan's code was remembered")
	}
	// Nothing was written under the plan.
	if raw(t, e.db, dal4askstage.NewControlsKey(testShow)) != "absent" || len(e.claims()) != 1 {
		t.Fatal("a by-code step wrote for a plan")
	}
}
