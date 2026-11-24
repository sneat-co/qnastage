package facade4qnastage

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Slice 9: the organiser's list and page also answer published shows
// (docs/slice9-plan.md).

// mix is a Space with every kind of show: two plans (one dated), a scheduled
// show, a live one, a cancelled one and an ended one.
type mix struct {
	e                                                 *env
	dated, undated, scheduled, live, cancelled, ended *PlannedShow
	// publishedAnswer is Publish's own answer for the scheduled and live shows.
	scheduledAnswer, liveAnswer *PlannedShow
}

func ref(p *PlannedShow) dal4qnastage.ShowRef {
	return dal4qnastage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}
}

func (e *env) dateAs(p *PlannedShow, slot ShowSchedule) {
	e.t.Helper()
	req := ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}
	if _, err := e.publisher().SetShowDate(context.Background(), organiser, ShowDateRequest{ShowRequest: req, Schedule: slot}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) publishAs(p *PlannedShow, slot ShowSchedule) *PlannedShow {
	e.t.Helper()
	e.dateAs(p, slot)
	e.clock.tick()
	out, err := e.publisher().PublishShow(context.Background(), organiser, ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func newMix(t *testing.T) *mix {
	t.Helper()
	e := datingEnv(t)
	e.spaceRoles = planRoles()
	e.f = e.facade(e.db)
	m := &mix{e: e}
	m.ended = e.plan(rid(10))
	m.cancelled = e.plan(rid(11))
	m.live = e.plan(rid(12))
	m.scheduled = e.plan(rid(13))
	m.undated = e.plan(rid(14))
	m.dated = e.plan(rid(15))
	e.publishAs(m.ended, fri)
	e.setState(ref(m.ended), dbo4qnastage.ShowStateEnded)
	e.publishAs(m.cancelled, fri)
	e.clock.tick()
	if _, err := e.f.CancelShow(context.Background(), organiser, ShowRequest{SpaceID: m.cancelled.SpaceID, ShowID: m.cancelled.ID}); err != nil {
		t.Fatal(err)
	}
	m.liveAnswer = e.publishAs(m.live, sat)
	e.setState(ref(m.live), dbo4qnastage.ShowStateLive)
	m.scheduledAnswer = e.publishAs(m.scheduled, fri)
	e.dateAs(m.dated, fri)
	return m
}

func ids(shows []*PlannedShow) string {
	var out []string
	for _, s := range shows {
		out = append(out, s.State+":"+s.ID)
	}
	return strings.Join(out, " ")
}

// The list holds the plans, the scheduled and the live shows, newest first,
// one list: never a cancelled or an ended show. Published shows are shaped as
// Publish answers them (state, publishedAt, start, durationMinutes); a plan as
// before.
func TestPlanningShows_AlsoPublishedShows(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	shows, err := m.e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil {
		t.Fatal(err)
	}
	// newest first: dated (made last), undated, scheduled, live
	want := "planning:" + m.dated.ID + " planning:" + m.undated.ID + " scheduled:" + m.scheduled.ID + " live:" + m.live.ID
	if got := ids(shows); got != want {
		t.Fatalf("list = %s\nwant %s", got, want)
	}
	byID := map[string]*PlannedShow{}
	for _, s := range shows {
		byID[s.ID] = s
	}
	wantStart(t, byID[m.dated.ID], friStart, 60)
	if u := byID[m.undated.ID]; u.Start != nil || u.DurationMinutes != 0 || u.PublishedAt != nil || u.State != "planning" {
		t.Fatalf("undated plan = %+v", u)
	}
	if d := byID[m.dated.ID]; d.PublishedAt != nil || d.State != "planning" {
		t.Fatalf("dated plan = %+v", d)
	}
	if got, w := jsonOf(t, byID[m.scheduled.ID]), jsonOf(t, m.scheduledAnswer); got != w || byID[m.scheduled.ID].State != "scheduled" || byID[m.scheduled.ID].PublishedAt == nil {
		t.Fatalf("scheduled:\n%s\nwant Publish's\n%s", got, w)
	}
	wantStart(t, byID[m.live.ID], satStart, 45)
	l := *byID[m.live.ID]
	l.State = "scheduled"
	if jsonOf(t, &l) != jsonOf(t, m.liveAnswer) || byID[m.live.ID].State != "live" {
		t.Fatalf("live = %+v, Publish answered %+v", byID[m.live.ID], m.liveAnswer)
	}
}

// Nothing but plans, scheduled and live: ended and cancelled are not listed,
// and no other Space's shows.
func TestPlanningShows_NotEndedNotCancelled(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	for _, c := range []Caller{organiser, planAdmin} {
		shows, err := m.e.f.PlanningShows(ctx, c, testShow.SpaceID)
		if err != nil || len(shows) != 4 {
			t.Fatalf("%s: %d shows, %v", c.UserID, len(shows), err)
		}
		for _, s := range shows {
			if s.ID == m.ended.ID || s.ID == m.cancelled.ID {
				t.Fatalf("listed: %+v", s)
			}
		}
	}
}

// A published show whose calendar entry is cancelled or gone is answered
// without a date, as Publish answers it; a plan's entry is read as before.
func TestPlanningShows_PublishedShowWithACancelledEntry(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	cancelledEntry := &calendariusmodels.HappeningBrief{Start: friStart, DurationMinutes: 60, Canceled: true}
	for name, port := range map[string]fakeHappenings{
		"cancelled": {brief: cancelledEntry},
		"gone":      {},
		"no start":  {brief: &calendariusmodels.HappeningBrief{}},
	} {
		f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: port})
		shows, err := f.PlanningShows(ctx, organiser, testShow.SpaceID)
		if err != nil || len(shows) != 4 {
			t.Fatalf("%s: %v, %v", name, ids(shows), err)
		}
		for _, s := range shows {
			if s.State != "planning" && (s.Start != nil || s.DurationMinutes != 0) {
				t.Fatalf("%s: a published show is dated %+v", name, s)
			}
		}
		if dated := shows[0]; name == "cancelled" && (dated.State != "planning" || dated.Start == nil) {
			t.Fatalf("a plan's entry is read as before: %+v", dated) // a plan keeps the date the port answers
		}
		got, err := f.ShowByCode(ctx, organiser, m.scheduled.Code)
		if err != nil || got.Start != nil || got.DurationMinutes != 0 || got.State != "scheduled" {
			t.Fatalf("%s by code: %+v, %v", name, got, err)
		}
	}
	// A failed calendar read leaves the date out and answers the shows.
	f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: fakeHappenings{err: errFault, brief: cancelledEntry}})
	if shows, err := f.PlanningShows(ctx, organiser, testShow.SpaceID); err != nil || len(shows) != 4 || shows[2].Start != nil {
		t.Fatalf("failing calendar: %v, %v", ids(shows), err)
	}
}

// countingHappenings counts the calendar reads.
type countingHappenings struct {
	inner *fakeCalendar
	mu    sync.Mutex
	asked []string
}

func (c *countingHappenings) HappeningBrief(ctx context.Context, s coretypes.SpaceID, id string) (*calendariusmodels.HappeningBrief, error) {
	c.mu.Lock()
	c.asked = append(c.asked, id)
	c.mu.Unlock()
	return c.inner.HappeningBrief(ctx, s, id)
}

// Read costs (the owner: reads cost money): the list is one equality query
// per state (planning, scheduled, live: 3 storage operations, each at most 20
// records) and one calendar read per plan, scheduled and live show it answers;
// before this slice 1 query and one calendar read per plan. The role check
// reads no storage. show_by_code is 2 reads and 1 calendar read, none for a
// cancelled show.
func TestPlanningShows_ReadCounts(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	cal := &countingHappenings{inner: m.e.calendar}
	counted := &faultyDB{inner: m.e.db}
	f := newFacade(counted, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: cal})
	if _, err := f.PlanningShows(ctx, organiser, testShow.SpaceID); err != nil {
		t.Fatal(err)
	}
	if counted.ops != 3 || len(cal.asked) != 4 {
		t.Fatalf("list: %d storage operations, %d calendar reads; want 3 and 4", counted.ops, len(cal.asked))
	}
	byCode := func(p *PlannedShow) (storage, calendar int) {
		counted, cal := &faultyDB{inner: m.e.db}, &countingHappenings{inner: m.e.calendar}
		f := newFacade(counted, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: cal})
		if _, err := f.ShowByCode(ctx, organiser, p.Code); err != nil {
			t.Fatal(err)
		}
		return counted.ops, len(cal.asked)
	}
	for name, p := range map[string]*PlannedShow{"plan": m.dated, "scheduled": m.scheduled, "live": m.live} {
		if s, c := byCode(p); s != 2 || c != 1 { // the claim and the show; the entry
			t.Fatalf("show_by_code of a %s: %d storage reads, %d calendar reads; want 2 and 1", name, s, c)
		}
	}
	if s, c := byCode(m.cancelled); s != 2 || c != 0 {
		t.Fatalf("show_by_code of a cancelled show: %d storage reads, %d calendar reads; want 2 and 0", s, c)
	}
	// A signed-out caller costs no storage read at all.
	anon := &faultyDB{inner: m.e.db}
	if _, err := newFacade(anon, Options{Now: m.e.clock.now, SpaceRoles: planRoles()}).ShowByCode(ctx, Caller{}, m.scheduled.Code); err != ErrShowNotFound || anon.ops != 0 {
		t.Fatalf("signed out: %d reads, %v", anon.ops, err)
	}
	// A refused caller reads nothing of the show's entry.
	for _, c := range []Caller{{}, planMember, planOutside} {
		cal := &countingHappenings{inner: m.e.calendar}
		f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: cal})
		_, _ = f.PlanningShows(ctx, c, testShow.SpaceID)
		_, _ = f.ShowByCode(ctx, c, m.scheduled.Code)
		if len(cal.asked) != 0 {
			t.Fatalf("%q: the calendar was read", c.UserID)
		}
	}
}

// Each query is bounded by the not-started limit: more than 20 live shows
// are cut at 20 by the query, not read in full. It proves the cut and
// nothing else: the 20 kept are the first 20 by the index's own order
// (document name), NOT the 20 newest. With C-3 live shows count inside the
// same limit, so the extra shows are written directly (no create could add
// them past the limit).
func TestPlanningShows_QueriesAreBounded(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.f = e.facade(e.db)
	var created []*PlannedShow
	for n := range const4qnastage.ShowsNotStarted {
		created = append(created, e.plan(rid(n)))
	}
	// Make every plan live.
	for _, p := range created {
		e.setState(ref(p), dbo4qnastage.ShowStateLive)
	}
	// Five more live shows, written directly: no step would let a Space hold
	// more than 20 planning, scheduled or live shows at once.
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for n := range 5 {
			ref := dal4qnastage.ShowRef{SpaceID: testShow.SpaceID, ShowID: ShowIDFor(testShow.SpaceID, "u_seed", rid(100+n))}
			s := &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateLive, CreatedAt: e.clock.t}
			if err := tx.Insert(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(ref), s)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	shows, err := e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(shows) != const4qnastage.ShowsNotStarted {
		t.Fatalf("%d live shows listed, %v; want %d", len(shows), err, const4qnastage.ShowsNotStarted)
	}
}

// show_by_code answers a show in scheduled, live or cancelled: for the Space's
// owner and admins only, as Publish and Cancel answer them; ended and
// everything else is the unknown code.
func TestShowByCode_PublishedShows(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	for _, c := range []Caller{organiser, planAdmin} {
		got, err := m.e.f.ShowByCode(ctx, c, m.scheduled.Code)
		if err != nil || jsonOf(t, got) != jsonOf(t, m.scheduledAnswer) {
			t.Fatalf("scheduled = %+v, %v", got, err)
		}
		got, err = m.e.f.ShowByCode(ctx, c, m.live.Code)
		if err != nil || got.State != "live" || got.PublishedAt == nil || got.ID != m.live.ID {
			t.Fatalf("live = %+v, %v", got, err)
		}
		wantStart(t, got, satStart, 45)
		got, err = m.e.f.ShowByCode(ctx, c, m.cancelled.Code)
		if err != nil || got.State != "cancelled" || got.PublishedAt == nil || got.Start != nil || got.DurationMinutes != 0 || got.ID != m.cancelled.ID || got.Code != m.cancelled.Code {
			t.Fatalf("cancelled = %+v, %v", got, err)
		}
		_, err = m.e.f.ShowByCode(ctx, c, m.ended.Code)
		wantErr(t, err, ErrShowNotFound)
		got, err = m.e.f.ShowByCode(ctx, c, m.dated.Code)
		if err != nil || got.State != "planning" {
			t.Fatalf("plan = %+v, %v", got, err)
		}
	}
}

// Everyone else gets the unknown code's error for every state, so the answer
// never tells that a show exists: the same error value as for a code that was
// never made, and nothing is read of the entry.
func TestShowByCode_PublishedShowsAreHiddenFromEveryoneElse(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	unknown, unknownErr := m.e.f.ShowByCode(ctx, planOutside, "zzzzzz")
	if unknown != nil {
		t.Fatal("an unknown code answered")
	}
	for _, p := range []*PlannedShow{m.dated, m.scheduled, m.live, m.cancelled, m.ended} {
		for _, c := range []Caller{{}, planOutside, planMember, hostUser, modUser} {
			got, err := m.e.f.ShowByCode(ctx, c, p.Code)
			if got != nil || err != unknownErr {
				t.Fatalf("%s as %q: %+v, %v; want %v", p.State, c.UserID, got, err, unknownErr)
			}
		}
	}
	// A failing role lookup is the same unknown code, whatever the state.
	f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: &fakeSpaceRoles{err: errFault}, Happenings: m.e.calendar})
	for _, p := range []*PlannedShow{m.scheduled, m.live, m.cancelled} {
		if _, err := f.ShowByCode(ctx, organiser, p.Code); err != unknownErr {
			t.Fatalf("%s: %v", p.State, err)
		}
	}
	// And the list: only the owner and admins.
	for _, c := range []Caller{{}, planOutside, planMember, hostUser} {
		shows, err := m.e.f.PlanningShows(ctx, c, testShow.SpaceID)
		if shows != nil || err != unknownErr {
			t.Fatalf("list as %q: %v, %v", c.UserID, shows, err)
		}
	}
}

// retryingDB runs each read-only transaction's worker twice, as a database
// that retries a transaction does.
type retryingDB struct{ dal.TransactionCoordinator }

func (d retryingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if err := d.TransactionCoordinator.RunReadonlyTransaction(ctx, f, options...); err != nil {
		return err
	}
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, f, options...)
}

// A retried transaction does not list a show twice.
func TestPlanningShows_ARetriedTransactionListsEachShowOnce(t *testing.T) {
	m := newMix(t)
	f := newFacade(retryingDB{m.e.db}, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: m.e.calendar})
	shows, err := f.PlanningShows(context.Background(), organiser, testShow.SpaceID)
	if err != nil || len(shows) != 4 {
		t.Fatalf("%d shows, %v", len(shows), err)
	}
}

// "Not yet" comes before "not found": a page out of range at a version the
// show has not reached is "not yet", as it always was.
func TestPage_NotYetComesBeforeOutOfRange(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	v := e.open().V
	for _, k := range []int{-1, 0, 5} {
		p, err := e.f.Page(context.Background(), testShow, k, v+1)
		if err != nil || !p.NotYet || p.NotFound {
			t.Fatalf("page %d: %+v, %v", k, p, err)
		}
	}
	// A page out of range at a version it has reached is "not found".
	p, err := e.f.Page(context.Background(), testShow, 0, v)
	if err != nil || p.NotYet || !p.NotFound {
		t.Fatalf("page 0: %+v, %v", p, err)
	}
}

// betweenAttemptsDB runs each read-only transaction's worker twice and runs
// between after the first attempt: a database that retries a transaction
// after the data moved on.
type betweenAttemptsDB struct {
	dal.TransactionCoordinator
	between func()
}

func (d betweenAttemptsDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if err := d.TransactionCoordinator.RunReadonlyTransaction(ctx, f, options...); err != nil {
		return err
	}
	d.between()
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, f, options...)
}

// A retried transaction answers from its last attempt alone: "not yet" set by
// an attempt that read an older version is not carried into the attempt that
// read the version asked for.
func TestListAndPage_ARetryAnswersFromItsLastAttemptAlone(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	for i := range const4qnastage.EntriesPerPage + 2 {
		e.approvedQ(fmt.Sprintf("rq-retry-%03d", i), fmt.Sprintf("Question %d?", i))
	}
	v := e.open().V
	retried := func() *Facade {
		return e.facade(betweenAttemptsDB{e.db, func() {
			e.showUpdateOpen(update.ByFieldName(dbo4qnastage.FieldV, v+1))
		}})
	}
	list, err := retried().List(ctx, testShow, v+1)
	if err != nil || list.NotYet || list.V != v+1 || len(list.Entries) == 0 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	e.showUpdateOpen(update.ByFieldName(dbo4qnastage.FieldV, v)) // as before
	page, err := retried().Page(ctx, testShow, 0, v+1)
	if err != nil || page.NotYet || page.NotFound || page.V != v+1 || len(page.Entries) == 0 {
		t.Fatalf("page = %+v, %v", page, err)
	}
}

func (e *env) showUpdateOpen(updates ...update.Update) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4qnastage.NewOpenKey(testShow), updates)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// The state is checked before the role lookup: a show that is ended, or in a
// state the route does not know (corrupt data), is the unknown code for
// everyone, whoever asks, and costs no role lookup. Everyone gets the same
// error value, so the answer reveals nothing the claim and show reads did not
// already cost (the timing of the two reads is the same for every state).
func TestShowByCode_AnUnansweredStateIsTheUnknownCodeWithoutARoleLookup(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	for _, state := range []string{dbo4qnastage.ShowStateEnded, "", "paid"} {
		m.e.setState(ref(m.scheduled), state)
		for _, c := range []Caller{organiser, planAdmin, planMember, planOutside, {}} {
			roles := planRoles()
			f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: roles, Happenings: m.e.calendar})
			got, err := f.ShowByCode(ctx, c, m.scheduled.Code)
			if got != nil || err != ErrShowNotFound || roles.calls != 0 {
				t.Fatalf("state %q as %q: %+v, %v, %d role lookups", state, c.UserID, got, err, roles.calls)
			}
		}
	}
	// A failing role port is never reached for them either (no spurious error).
	f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: &fakeSpaceRoles{err: errFault}})
	if _, err := f.ShowByCode(ctx, organiser, m.scheduled.Code); err != ErrShowNotFound {
		t.Fatal(err)
	}
	// And the states it answers do look the role up, once.
	m.e.setState(ref(m.scheduled), dbo4qnastage.ShowStateScheduled)
	roles := planRoles()
	if _, err := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: roles, Happenings: m.e.calendar}).ShowByCode(ctx, organiser, m.scheduled.Code); err != nil || roles.calls != 1 {
		t.Fatalf("%d role lookups, %v", roles.calls, err)
	}
}

// Read costs of the refused and unanswered cases: the facts the plan states.
func TestShowByCode_ReadCostsOfRefusedAndUnansweredCodes(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	cost := func(c Caller, code string) (storage, calendar, roles int) {
		counted, cal, r := &faultyDB{inner: m.e.db}, &countingHappenings{inner: m.e.calendar}, planRoles()
		f := newFacade(counted, Options{Now: m.e.clock.now, SpaceRoles: r, Happenings: cal})
		_, _ = f.ShowByCode(ctx, c, code)
		return counted.ops, len(cal.asked), r.calls
	}
	want := func(name string, c Caller, code string, storage, calendar, roles int) {
		t.Helper()
		if s, k, r := cost(c, code); s != storage || k != calendar || r != roles {
			t.Fatalf("%s: %d storage reads, %d calendar reads, %d role lookups; want %d, %d, %d", name, s, k, r, storage, calendar, roles)
		}
	}
	want("ended, owner", organiser, m.ended.Code, 2, 0, 0)
	want("ended, outsider", planOutside, m.ended.Code, 2, 0, 0)
	want("unknown code (the claim only)", organiser, "zzzzzz", 1, 0, 0)
	want("bad code (none)", organiser, "bad", 0, 0, 0)
	want("scheduled, outsider (claim, show, role)", planOutside, m.scheduled.Code, 2, 0, 1)
	want("scheduled, member", planMember, m.scheduled.Code, 2, 0, 1)
	want("scheduled, signed out", Caller{}, m.scheduled.Code, 0, 0, 0)
	want("scheduled, owner", organiser, m.scheduled.Code, 2, 1, 1)
	// The list: a refused caller reads no storage and no calendar.
	for _, c := range []Caller{{}, planOutside, planMember} {
		counted, cal, r := &faultyDB{inner: m.e.db}, &countingHappenings{inner: m.e.calendar}, planRoles()
		_, _ = newFacade(counted, Options{Now: m.e.clock.now, SpaceRoles: r, Happenings: cal}).PlanningShows(ctx, c, testShow.SpaceID)
		if counted.ops != 0 || len(cal.asked) != 0 {
			t.Fatalf("list as %q: %d storage reads, %d calendar reads", c.UserID, counted.ops, len(cal.asked))
		}
	}
}

// A failing calendar read leaves the date out and answers the show, the same
// for a scheduled and a live show: no error that differs by state.
func TestShowByCode_AFailingCalendarAnswersWithoutADate(t *testing.T) {
	ctx := context.Background()
	m := newMix(t)
	f := newFacade(m.e.db, Options{Now: m.e.clock.now, SpaceRoles: planRoles(), Happenings: fakeHappenings{err: errFault, brief: &calendariusmodels.HappeningBrief{Start: friStart, DurationMinutes: 60}}})
	for state, p := range map[string]*PlannedShow{"scheduled": m.scheduled, "live": m.live, "planning": m.dated} {
		got, err := f.ShowByCode(ctx, organiser, p.Code)
		if err != nil || got.State != state || got.Start != nil || got.DurationMinutes != 0 || got.ID != p.ID {
			t.Fatalf("%s: %+v, %v", state, got, err)
		}
	}
}

// The show record missing while the list's record exists (a fault): what
// List and Page answer. A future version is "not yet" and an out-of-range
// page "not found", each from open alone; an answer that needs the show says
// ErrShowNotFound.
func TestListAndPage_AMissingShowRecord(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow() // open: v 0, removedAt 0, page 0: the show would be read
	if err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4qnastage.NewShowKey(testShow))
	}); err != nil {
		t.Fatal(err)
	}
	if l, err := e.f.List(ctx, testShow, 1); err != nil || !l.NotYet {
		t.Fatalf("list, future version: %+v, %v", l, err)
	}
	if _, err := e.f.List(ctx, testShow, 0); err != ErrShowNotFound {
		t.Fatalf("list, reached version: %v", err)
	}
	if p, err := e.f.Page(ctx, testShow, 0, 1); err != nil || !p.NotYet {
		t.Fatalf("page, future version: %+v, %v", p, err)
	}
	if p, err := e.f.Page(ctx, testShow, 0, 0); err != nil || !p.NotFound || p.NotYet {
		t.Fatalf("page, out of range: %+v, %v", p, err)
	}
}
