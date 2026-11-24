package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// planner's invariant: on the Space-addressed staff steps a failed role lookup
// is returned before any read, the same for a dated plan and a show never
// made, whatever the failure.
func TestSpaceAddressedSteps_ARoleLookupFailureReadsNothing(t *testing.T) {
	ctx := context.Background()
	steps := map[string]func(f *Facade, id string) error{
		"create": func(f *Facade, _ string) error {
			_, _, err := f.CreateShow(ctx, organiser, createReq("rq-roles-fail-create"))
			return err
		},
		"edit": func(f *Facade, id string) error {
			_, err := f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: id}, Title: strp("New")})
			return err
		},
		"delete": func(f *Facade, id string) error {
			return f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: id})
		},
		"list": func(f *Facade, _ string) error {
			_, err := f.PlanningShows(ctx, organiser, testShow.SpaceID)
			return err
		},
		"set": func(f *Facade, id string) error {
			r := dateReq(sat)
			r.ShowID = id
			_, err := f.SetShowDate(ctx, organiser, r)
			return err
		},
		"change": func(f *Facade, id string) error {
			r := dateReq(sat)
			r.ShowID = id
			_, err := f.ChangeShowDate(ctx, organiser, r)
			return err
		},
		"remove": func(f *Facade, id string) error {
			_, err := f.RemoveShowDate(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: id})
			return err
		},
	}
	for name, step := range steps {
		for _, fault := range []error{errFault, context.DeadlineExceeded, context.Canceled} {
			t.Run(fmt.Sprintf("%s/%v", name, fault), func(t *testing.T) {
				e := datingEnv(t)
				e.datedPlan()
				counted := &faultyDB{inner: e.db}
				f := newFacade(counted, Options{Now: e.clock.now, SpaceRoles: &fakeSpaceRoles{err: fault}, ShowEntries: e.calendar, Happenings: e.calendar})
				calls := len(e.calendar.log())
				dated, never := step(f, testShow.ShowID), step(f, otherShow.ShowID)
				if !errors.Is(dated, fault) || !errors.Is(never, fault) || dated.Error() != never.Error() {
					t.Fatalf("a dated plan: %v; never made: %v; want %v", dated, never, fault)
				}
				if counted.ops != 0 || len(e.calendar.log()) != calls {
					t.Fatalf("%d storage operations and %d calendar calls after a failed role lookup", counted.ops, len(e.calendar.log())-calls)
				}
			})
		}
	}
}

// meetAtShow runs two dating steps at once, each through its own facade (two
// server instances), held together after both have read the show.
func (e *env) meetAtShow(run func(f *Facade, i int) error) (*meetingDB, [2]error) {
	e.t.Helper()
	d := newMeetingDB(e.db, dal4qnastage.NewShowKey(testShow))
	roles := anySpace{organiser.UserID: {SpaceRoleOwner}}
	var results [2]error
	var wg sync.WaitGroup
	for i := range 2 {
		f := newFacade(d, Options{Now: e.clock.now, SpaceRoles: roles, ShowEntries: e.calendar})
		wg.Go(func() { results[i] = run(f, i) })
	}
	wg.Wait()
	return d, results
}

// Two "Set date" requests at once: one wins, the other answers already_dated
// (Sheet 1b, Contention), and there is one entry.
func TestSetShowDate_TwoAtOnce(t *testing.T) {
	e := datingEnv(t)
	e.plan(testRequestID)
	d, results := e.meetAtShow(func(f *Facade, i int) error {
		_, err := f.SetShowDate(context.Background(), organiser, dateReq([2]ShowSchedule{fri, sat}[i]))
		return err
	})
	oneEach(t, results, ErrShowEntryExists)
	if entry := e.entryOf(); entry == nil || entry.Version != 1 || d.attempts.Load() < 3 {
		t.Fatalf("entry %+v after %d attempts", entry, d.attempts.Load())
	}
}

// Two start moves at once on a published show that has moved once: one
// passes (moves.count 2), the other is refused, and sweepAt follows the
// winner's start.
func TestChangeShowDate_TwoMovesAtOnce(t *testing.T) {
	e := datingEnv(t)
	e.published(false)
	e.showUpdate(update.ByFieldPath([]string{dbo4qnastage.FieldMoves, dbo4qnastage.FieldCount}, 1))
	moves := [2]ShowSchedule{sat, with(sat, func(s *ShowSchedule) { s.Time = "09:00" })}
	d, results := e.meetAtShow(func(f *Facade, i int) error {
		_, err := f.ChangeShowDate(context.Background(), organiser, dateReq(moves[i]))
		return err
	})
	oneEach(t, results, ErrMovesLimit)
	winner := moves[0]
	if results[0] != nil {
		winner = moves[1]
	}
	brief, _ := e.calendar.HappeningBrief(context.Background(), testShow.SpaceID, testShow.ShowID)
	if s := e.show(); s.Moves.Count != 2 || e.entryOf().Schedule != winner || !s.SweepAt.Equal(brief.Start.Add(24*time.Hour)) || d.attempts.Load() < 3 {
		t.Fatalf("show %+v, entry %+v, %d attempts", s, e.entryOf(), d.attempts.Load())
	}
}

// A dated plan whose entry has host and moderator role holders is still an
// unknown code on every by-code step, for everyone, owners and admins
// included; nothing is written and the code is not remembered.
func TestByCode_ADatedPlanIsAnUnknownCodeForEveryone(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db) // defaultRoles: hostUser hosts and modUser moderates every entry
	p := e.datedPlan()
	roles, err := e.f.roles.ParticipantRoles(ctx, testShow.SpaceID, p.ID, hostUser.UserID)
	if err != nil || len(roles) == 0 {
		t.Fatalf("the dated plan's host roles: %v, %v", roles, err)
	}
	q := questionID("u", "r")
	steps := byCodeSteps(e, q)
	before := e.state()
	for name, step := range steps {
		for _, c := range []Caller{{UserID: organiser.UserID}, planAdmin, planMember, planOutside, hostUser, modUser} {
			got, unknown := step(c, p.Code), step(c, "zzzzzz")
			if !errors.Is(got, ErrShowNotFound) || fmt.Sprint(got) != fmt.Sprint(unknown) {
				t.Fatalf("%s as %s: a dated plan %v, an unknown code %v", name, c.UserID, got, unknown)
			}
		}
	}
	if _, ok := e.f.codes.get(p.Code, e.clock.now()); ok {
		t.Fatal("a dated plan's code was remembered")
	}
	if e.state() != before {
		t.Fatal("a by-code step wrote for a dated plan")
	}
}

// The by-code steps of TestByCode_APlanIsAnUnknownCodeForEveryone.
func byCodeSteps(e *env, q string) map[string]func(c Caller, code string) error {
	ctx := context.Background()
	return map[string]func(c Caller, code string) error{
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
		"reject": func(c Caller, code string) error {
			_, err := e.f.RejectQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"hide": func(c Caller, code string) error {
			_, err := e.f.HideQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"present": func(c Caller, code string) error {
			_, err := e.f.PresentQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"finish": func(c Caller, code string) error {
			_, err := e.f.FinishQuestionByCode(ctx, c, QuestionByCodeRequest{Code: code, QuestionID: q})
			return err
		},
		"set_submissions": func(c Caller, code string) error {
			_, err := e.f.SetSubmissionsByCode(ctx, c, SetSubmissionsByCodeRequest{Code: code, Submissions: "paused"})
			return err
		},
		"end": func(c Caller, code string) error { _, err := e.f.EndShowByCode(ctx, c, code); return err },
	}
}

// A published move (moves.count and sweepAt) and a dated plan's rename
// change only their own fields: a field nobody knows stays.
func TestDatingStepsPreserveFieldsTheyDoNotKnow(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		setup func(e *env)
		run   func(e *env) error
	}{
		"published ChangeShowDate": {func(e *env) { e.published(false) }, func(e *env) error {
			_, err := e.f.ChangeShowDate(ctx, organiser, dateReq(sat))
			return err
		}},
		"EditShow of a dated plan": {func(e *env) { e.datedPlan() }, func(e *env) error {
			_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID},
				Title: strp("Renamed"), Description: strp("New agenda")})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			tc.setup(e)
			keys := e.plant()
			if len(keys) < 2 {
				t.Fatalf("planted on %d records only", len(keys))
			}
			e.clock.tick()
			if err := tc.run(e); err != nil {
				t.Fatal(err)
			}
			for _, k := range keys {
				if got := raw(t, e.db, k); !strings.Contains(got, `"zzFuture":"keep me"`) {
					t.Fatalf("%s lost a field it does not know: %s", k, got)
				}
			}
			if s := e.show(); s.Title != "Renamed" && s.Moves.Count != 1 {
				t.Fatalf("the step did not write: %+v", s)
			}
		})
	}
}
