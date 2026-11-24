package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The sweep job (Sheet 1d, B and Storage; docs/slice11-plan.md).

// sweep runs one tick at the clock's time and fails the test on an error.
func (e *env) sweep() SweepSummary {
	e.t.Helper()
	sum, err := e.f.SweepShows(context.Background(), e.clock.now())
	if err != nil {
		e.t.Fatalf("SweepShows: %v", err)
	}
	return sum
}

// liveShow publishes testShow fri and makes it live at the start through
// StartShow (sweepAt = start + 6 h).
func (e *env) liveShow() {
	e.t.Helper()
	e.publishedShow()
	e.clock.t = friStart
	if _, err := e.f.StartShow(context.Background(), organiser, testReq); err != nil {
		e.t.Fatalf("StartShow: %v", err)
	}
}

// showAt writes a bare show record at key with sweepAt (nil: null).
func (e *env) showAt(key *record.Key, state string, sweepAt *time.Time) {
	e.t.Helper()
	e.setRecord(key, &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: state, SweepAt: sweepAt})
}

func at(t time.Time) *time.Time { return &t }

// retried reports whether the only change since before (e.state()) is
// testShow's sweepAt, moved from was to an hour past the clock (retryLater,
// writeRetryAt). It puts was back to compare the rest.
func (e *env) retried(before string, was time.Time) bool {
	e.t.Helper()
	if s := e.readShow(); s.SweepAt == nil || !s.SweepAt.Equal(e.clock.now().Add(sweepRetryAfter)) {
		return false
	}
	e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName(dbo4qnastage.FieldSweepAt, was))
	return e.state() == before
}

// The query of the approved index (kind + sweepAt on the collection group
// shows) on the in-memory adapter the unit tests use: it returns only shows
// whose sweepAt is a time not after now, never one whose sweepAt is null
// (planning, a cancel, a count), ordered by sweepAt; a record of another
// kind is not returned. The driver-level twin is emulatortest's
// TestDueShowsQuery_NeverReturnsNullSweepAt.
func TestQueryDue_NeverReturnsNullSweepAt(t *testing.T) {
	e := newEnv(t)
	now := e.clock.now()
	key := func(space, id string) *record.Key {
		return dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(space), ShowID: id})
	}
	e.showAt(key("space1", "planning"), dbo4qnastage.ShowStatePlanning, nil)
	e.showAt(key("space1", "cancelled"), dbo4qnastage.ShowStateCancelled, nil)
	e.showAt(key("space2", "counted"), dbo4qnastage.ShowStateEnded, nil)
	e.showAt(key("space2", "later"), dbo4qnastage.ShowStateScheduled, at(now.Add(time.Second)))
	e.showAt(key("space2", "due2"), dbo4qnastage.ShowStateLive, at(now))
	e.showAt(key("space1", "due1"), dbo4qnastage.ShowStateScheduled, at(now.Add(-time.Hour)))
	e.setRecord(key("space3", "other"), &dbo4qnastage.ShowDbo{Kind: "other", State: dbo4qnastage.ShowStateLive, SweepAt: at(now.Add(-time.Hour))})
	records, next, err := e.f.queryDue(context.Background(), now, "")
	if err != nil || next != "" {
		t.Fatalf("queryDue: %v, next %q", err, next)
	}
	var got []string
	for _, rec := range records {
		show, ok := showRefOf(rec.Key())
		got = append(got, fmt.Sprintf("%s/%s:%v", show.SpaceID, show.ShowID, ok))
	}
	if fmt.Sprint(got) != "[space1/due1:true space2/due2:true]" {
		t.Fatalf("due = %v", got)
	}
}

// A full page answers the reader's cursor; the in-memory adapter cannot
// continue a query ordered by a field, so the next page is a query failure
// there (Firestore continues it: emulatortest pages through the driver).
func TestQueryDue_AFullPageHasACursor(t *testing.T) {
	e := newEnv(t)
	now := e.clock.now()
	for i := range sweepPageSize + 1 {
		e.showAt(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: "space1", ShowID: fmt.Sprintf("s%03d", i)}),
			dbo4qnastage.ShowStateCancelled, at(now.Add(-time.Duration(i)*time.Second)))
	}
	records, next, err := e.f.queryDue(context.Background(), now, "")
	if err != nil || len(records) != sweepPageSize || next == "" {
		t.Fatalf("queryDue: %d records, next %q, %v", len(records), next, err)
	}
	if _, _, err := e.f.queryDue(context.Background(), now, next); err == nil {
		t.Fatal("the in-memory adapter continued a field-ordered query")
	}
	if _, err := e.f.SweepShows(context.Background(), now); err == nil || !strings.Contains(err.Error(), "the sweep query failed") {
		t.Fatalf("SweepShows over two pages in memory: %v", err)
	}
}

// fakeReader serves records and then fails Next or Cursor.
type fakeReader struct {
	records   []record.Record
	nextErr   error
	cursorErr error
}

func (r *fakeReader) Next() (record.Record, error) {
	if len(r.records) == 0 {
		if r.nextErr != nil {
			return nil, r.nextErr
		}
		return nil, dal.ErrNoMoreRecords
	}
	rec := r.records[0]
	r.records = r.records[1:]
	return rec, nil
}

func (r *fakeReader) Cursor() (string, error) { return "c", r.cursorErr }
func (r *fakeReader) Close() error            { return nil }

// readerDB answers every query of its read-only transactions with reader.
type readerDB struct {
	dal.TransactionCoordinator
	reader dal.RecordsReader
}

func (d readerDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, readerTx{ReadTransaction: tx, reader: d.reader})
	}, options...)
}

type readerTx struct {
	dal.ReadTransaction
	reader dal.RecordsReader
}

func (tx readerTx) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	return tx.reader, nil
}

// The query's own failures are the sweep's error: the query itself, a
// record the reader cannot give, and the cursor of a full page.
func TestQueryDue_Failures(t *testing.T) {
	e := newEnv(t)
	now := e.clock.now()
	full := make([]record.Record, sweepPageSize)
	for i := range full {
		full[i] = record.NewRecordWithData(dal4qnastage.NewShowKey(testShow), new(dbo4qnastage.ShowDbo))
	}
	for name, db := range map[string]dal.TransactionCoordinator{
		"query":  &faultyDB{inner: e.db, failAt: 1},
		"next":   readerDB{TransactionCoordinator: e.db, reader: &fakeReader{nextErr: errFault}},
		"cursor": readerDB{TransactionCoordinator: e.db, reader: &fakeReader{records: full, cursorErr: errFault}},
	} {
		_, err := e.facade(db).SweepShows(context.Background(), now)
		if !errors.Is(err, errFault) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// The no-start rule: a scheduled show whose sweepAt (start + 24 h) is due is
// cancelled through Cancel's write: the show cancelled with sweepAt null, the
// note cancelled with submissions closed and removedAt, the list's v, the
// controls closed; the calendar entry is cancelled by QnAStage with reason
// no_start. The records are exactly the ones the host's Cancel writes.
func TestSweep_NoStartCancels(t *testing.T) {
	ctx := context.Background()
	// The same random bytes and clock steps: the same records before the
	// cancel in both.
	seeded := func() *env {
		e := datingEnv(t)
		e.random = repeat(7, 4096)
		e.f = e.facade(e.db)
		e.publishedShow()
		return e
	}
	byHost := seeded()
	byHost.clock.t = friStart.Add(24 * time.Hour)
	if _, err := byHost.f.CancelShow(ctx, organiser, testReq); err != nil {
		t.Fatal(err)
	}
	e := seeded()
	e.clock.t = friStart.Add(24*time.Hour - time.Second)
	if sum := e.sweep(); sum != (SweepSummary{}) {
		t.Fatalf("before the deadline: %+v", sum)
	}
	e.clock.t = friStart.Add(24 * time.Hour)
	calls := len(e.calendar.log())
	e.f.votes.shows[testShow] = &voteEntry{state: &voteState{}, usedAt: e.clock.now()}
	if sum := e.sweep(); sum != (SweepSummary{Cancelled: 1}) {
		t.Fatalf("summary = %+v", sum)
	}
	if _, ok := e.f.votes.shows[testShow]; ok {
		t.Fatal("the vote copy kept the cancelled show")
	}
	if s := e.readShow(); s.State != dbo4qnastage.ShowStateCancelled || s.SweepAt != nil {
		t.Fatalf("show = %+v", s)
	}
	if got := e.entryOf().Canceled; got == nil || *got != (fakeCancel{By: "qnastage", Reason: CancelReasonNoStart}) ||
		fmt.Sprint(e.calendar.log()[calls:]) != "[cancelBySystem]" {
		t.Fatalf("entry cancel %+v, calls %v", got, e.calendar.log()[calls:])
	}
	for k, v := range byHost.snapshot() {
		if got := e.snapshot()[k]; got != v && k != "claims" { // a claim's time is the platform's real clock
			t.Fatalf("%s differs from the host's Cancel:\nsweep %s\nhost  %s", k, got, v)
		}
	}
	// A second tick finds nothing to do.
	if sum := e.sweep(); sum != (SweepSummary{}) {
		t.Fatalf("second tick: %+v", sum)
	}
}

// An entry already gone or cancelled is no calendar change, and the show is
// still cancelled.
func TestSweep_NoStartWithoutAnActiveEntry(t *testing.T) {
	for name, entry := range map[string]func(e *env){
		"gone": func(e *env) { e.delete(entryKey(testShow)) },
		"cancelled": func(e *env) {
			e.update(entryKey(testShow), update.ByFieldName("canceled", map[string]any{"by": "u_x", "reason": "other"}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.publishedShow()
			entry(e)
			before := raw(t, e.db, entryKey(testShow))
			e.clock.t = friStart.Add(24 * time.Hour)
			if sum := e.sweep(); sum != (SweepSummary{Cancelled: 1}) || e.readShow().State != dbo4qnastage.ShowStateCancelled {
				t.Fatalf("summary = %+v", sum)
			}
			if raw(t, e.db, entryKey(testShow)) != before {
				t.Fatal("the entry was written")
			}
		})
	}
}

// Without the calendar port the no-start step fails: a show is never
// cancelled while its entry stays active. The failure is counted, the run
// goes on, and the show's sweepAt moves an hour on.
func TestSweep_NoStartWithoutTheCalendarFails(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart.Add(24 * time.Hour)
	before := e.state()
	sum, err := newFacade(e.db, Options{Now: e.clock.now}).SweepShows(context.Background(), e.clock.now())
	if err != nil || sum != (SweepSummary{Failed: 1}) || !e.retried(before, e.clock.now()) {
		t.Fatalf("summary = %+v, %v; sweepAt %v", sum, err, e.readShow().SweepAt)
	}
}

// The forgotten-End rule ends a live show 6 hours after it went live through
// End's write (stamp ending, controls closed with endedAt, the show ended
// with sweepAt = end + 60 s), on the clock read inside the transaction, not
// the tick's now; and the third rule then runs the count, which clears
// sweepAt. The vote copy forgets the show.
func TestSweep_ForgottenEndThenTheCount(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.liveShow()
	tick := friStart.Add(6 * time.Hour)
	e.clock.t = tick.Add(10 * time.Minute) // a slow tick: the clock has moved on
	e.f.votes.shows[testShow] = &voteEntry{state: &voteState{}, usedAt: e.clock.now()}
	sum, err := e.f.SweepShows(ctx, tick)
	if err != nil || sum != (SweepSummary{Ended: 1}) {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	end := e.clock.now()
	s := e.readShow()
	if s.State != dbo4qnastage.ShowStateEnded || !s.EndedAt.Equal(end) || !s.SweepAt.Equal(end.Add(countWait)) {
		t.Fatalf("show = state %s endedAt %v sweepAt %v", s.State, s.EndedAt, s.SweepAt)
	}
	if c, b := e.controls(), e.stamp(); !c.Ended() || !c.EndedAt.Equal(end) || b.State != dbo4qnastage.StampEnding || !b.At.Equal(end) {
		t.Fatalf("controls %+v, stamp %+v", c, b)
	}
	if _, ok := e.f.votes.shows[testShow]; ok {
		t.Fatal("the vote copy kept the ended show")
	}
	// Within the 60 s nothing is due; then the count finishes the End.
	e.clock.t = end.Add(countWait - time.Second)
	if sum := e.sweep(); sum != (SweepSummary{}) {
		t.Fatalf("before the count is due: %+v", sum)
	}
	e.clock.t = end.Add(countWait)
	if sum := e.sweep(); sum != (SweepSummary{Counted: 1}) {
		t.Fatalf("count tick: %+v", sum)
	}
	if s := e.readShow(); s.Usage == nil || s.SweepAt != nil || e.stamp().State != dbo4qnastage.StampEnded {
		t.Fatalf("after the count: usage %v sweepAt %v stamp %s", s.Usage, s.SweepAt, e.stamp().State)
	}
	if sum := e.sweep(); sum != (SweepSummary{}) {
		t.Fatalf("after the count: %+v", sum)
	}
}

// The guard: a show is acted on only if, re-read in its transaction, its
// state is still the one the query found and its sweepAt is set and not
// after the transaction's clock (the tick's now may be later); a paid show is
// logged and skipped, nothing written.
func TestSweep_Guards(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	due := friStart.Add(24 * time.Hour)
	e.clock.t = due.Add(-time.Second)
	before := e.state()
	// The tick's now is after sweepAt, the clock is not.
	if sum, err := e.f.SweepShows(ctx, due); err != nil || sum != (SweepSummary{}) || e.state() != before {
		t.Fatalf("not due by the clock: %+v, %v", sum, err)
	}
	e.clock.t = due
	for _, found := range []string{dbo4qnastage.ShowStateLive, dbo4qnastage.ShowStatePlanning} {
		if got, err := e.f.sweepShow(ctx, testShow, found); err != nil || got != sweepNothing || e.state() != before {
			t.Fatalf("found %s: %v, %v", found, got, err)
		}
	}
	for name, paid := range map[string]update.Update{
		"a charge": update.ByFieldName("charge", map[string]any{"id": "ch_1", "state": "paid"}),
		"a refund": update.ByFieldName("refund", map[string]any{"id": "rf_1"}),
		"video":    update.ByFieldPath([]string{dbo4qnastage.FieldLevel, dbo4qnastage.FieldKind}, dbo4qnastage.LevelVideo),
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.publishedShow()
			e.update(dal4qnastage.NewShowKey(testShow), paid)
			e.clock.t = due
			before := e.state()
			if sum := e.sweep(); sum != (SweepSummary{Skipped: 1}) || !e.retried(before, due) {
				t.Fatalf("summary = %+v, sweepAt %v", sum, e.readShow().SweepAt)
			}
		})
	}
}

// A due show in any other state (records written before slice 11: a
// cancelled show, a counted show, a plan) gets its sweepAt cleared and
// nothing else.
func TestSweep_OtherStatesClearSweepAt(t *testing.T) {
	for name, setup := range map[string]func(e *env){
		"cancelled": func(e *env) {
			e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("state", dbo4qnastage.ShowStateCancelled))
		},
		"counted": func(e *env) {
			e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("state", dbo4qnastage.ShowStateEnded),
				update.ByFieldName("usage", map[string]any{"questions": 1}))
		},
		"planning": func(e *env) {
			e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("state", dbo4qnastage.ShowStatePlanning))
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.publishedShow()
			setup(e)
			e.clock.t = friStart.Add(24 * time.Hour)
			want := e.snapshot(entryKey(testShow))
			s := e.readShow()
			s.SweepAt = nil
			want[dal4qnastage.NewShowKey(testShow).String()] = jsonOf(t, s)
			if sum := e.sweep(); sum != (SweepSummary{Cleared: 1}) {
				t.Fatalf("summary = %+v", sum)
			}
			got := e.snapshot(entryKey(testShow))
			got[dal4qnastage.NewShowKey(testShow).String()] = jsonOf(t, e.readShow())
			for k, v := range want {
				if got[k] != v {
					t.Fatalf("%s:\ngot  %s\nwant %s", k, got[k], v)
				}
			}
		})
	}
}

// The count rule: a count not yet due (an old record whose sweepAt is due
// while End was just now) does nothing; a count that fails (here: the
// instance is shutting down) is a failed show.
func TestSweep_TheCountRule(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.liveShow()
	e.clock.t = friStart.Add(time.Hour)
	if _, err := e.f.EndShow(ctx, organiser, testShow); err != nil {
		t.Fatal(err)
	}
	e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName("sweepAt", e.clock.now()))
	if sum := e.sweep(); sum != (SweepSummary{}) || e.readShow().Usage != nil {
		t.Fatalf("not due: %+v", sum)
	}
	e.clock.t = e.clock.t.Add(countWait)
	if err := e.f.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	before := e.state()
	if sum := e.sweep(); sum != (SweepSummary{Failed: 1}) || !e.retried(before, e.clock.now().Add(-countWait)) {
		t.Fatalf("after Shutdown: %+v, sweepAt %v", sum, e.readShow().SweepAt)
	}
}

// A fault at any storage operation of a show's transaction is that show's
// failure, logged and counted; nothing is left half written (only the
// show's sweepAt moves an hour on, in its own transaction), and the run goes
// on to the next show.
func TestSweep_EveryStorageFaultIsAFailedShow(t *testing.T) {
	for name, setup := range map[string]func(e *env){
		"no start": func(e *env) { e.clock.t = friStart.Add(24 * time.Hour) },
		"forgotten end": func(e *env) {
			e.clock.t = friStart
			if _, err := e.f.StartShow(context.Background(), organiser, testReq); err != nil {
				e.t.Fatal(err)
			}
			e.clock.t = friStart.Add(6 * time.Hour)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for n := 2; ; n++ { // operation 1 is the query
				e := datingEnv(t)
				e.publishedShow()
				setup(e)
				before, was := e.state(), *e.readShow().SweepAt
				db := &faultyDB{inner: e.db, failAt: n}
				sum, err := e.facade(db).SweepShows(context.Background(), e.clock.now())
				if err != nil {
					t.Fatalf("fault at %d: %v", n, err)
				}
				if db.ops < n {
					if sum.Failed != 0 || (sum.Cancelled+sum.Ended) != 1 {
						t.Fatalf("without a fault: %+v", sum)
					}
					return
				}
				if sum != (SweepSummary{Failed: 1}) || !e.retried(before, was) {
					t.Fatalf("fault at %d: %+v, sweepAt %v", n, sum, e.readShow().SweepAt)
				}
			}
		})
	}
}

// pagedQuery serves pages of records in order, each with a cursor naming the
// next page, and records the cursors it was given.
type pagedQuery struct {
	pages  [][]record.Record
	after  []dal.Cursor
	onPage func(n int)
}

func (q *pagedQuery) query(_ context.Context, _ time.Time, after dal.Cursor) ([]record.Record, dal.Cursor, error) {
	n := len(q.after)
	q.after = append(q.after, after)
	if q.onPage != nil {
		q.onPage(n)
	}
	var next dal.Cursor
	if n+1 < len(q.pages) {
		next = dal.Cursor(fmt.Sprintf("p%d", n+1))
	}
	if n >= len(q.pages) {
		return nil, "", nil
	}
	return q.pages[n], next, nil
}

// badKeyRecords are query results whose keys are not
// spaces/{spaceID}/ext/qnastage/shows/{showID}.
func badKeyRecords() []record.Record {
	space := coretypes.NewSpaceKey("space1")
	ext := record.NewKeyWithParentAndID(space, const4qnastage.ExtCollection, const4qnastage.ExtensionIDString)
	other := record.NewKeyWithParentAndID(space, const4qnastage.ExtCollection, "other")
	keys := []*record.Key{
		record.NewKeyWithID(const4qnastage.ShowsCollection, "root"),
		record.NewKeyWithParentAndID(other, const4qnastage.ShowsCollection, "s1"),
		record.NewKeyWithParentAndID(ext, "notShows", "s1"),
		record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithID("x", "y"), "spaces", "space1"), "ext", "qnastage").Parent(),
		record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithID("x", "y"), "spaces", "space1"), "ext", "qnastage"), const4qnastage.ShowsCollection, "s1"),
		record.NewKeyWithParentAndID(ext, const4qnastage.ShowsCollection, 7),
	}
	records := make([]record.Record, len(keys))
	for i, k := range keys {
		records[i] = record.NewRecordWithData(k, new(dbo4qnastage.ShowDbo))
	}
	return records
}

func TestShowRefOf(t *testing.T) {
	for _, rec := range badKeyRecords() {
		if show, ok := showRefOf(rec.Key()); ok {
			t.Fatalf("%v accepted as %+v", rec.Key(), show)
		}
	}
	if show, ok := showRefOf(dal4qnastage.NewShowKey(testShow)); !ok || show != testShow {
		t.Fatalf("the show key: %+v, %v", show, ok)
	}
	bad := dal4qnastage.ShowRef{SpaceID: "Bad Space", ShowID: "s1"}
	key := record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithID("spaces", string(bad.SpaceID)),
		const4qnastage.ExtCollection, const4qnastage.ExtensionIDString), const4qnastage.ShowsCollection, bad.ShowID)
	if _, ok := showRefOf(key); ok {
		t.Fatal("an invalid Space ID accepted")
	}
}

// Paging: each page's cursor continues the next query, at most 5 pages a
// tick; a key of another shape is logged and skipped, a failing show is
// counted, and neither stops the run.
func TestSweep_Paging(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart.Add(24 * time.Hour)
	good := record.NewRecordWithData(dal4qnastage.NewShowKey(testShow), &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStateScheduled})
	missing := record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: "space1", ShowID: "gone"}),
		&dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStateScheduled})
	bad := badKeyRecords()
	q := &pagedQuery{pages: [][]record.Record{bad[:2], bad[2:], {missing}, nil, {good}, {good}}}
	e.f.sweepQuery = q.query
	sum := e.sweep()
	if sum != (SweepSummary{Cancelled: 1, Skipped: len(bad), Failed: 1}) {
		t.Fatalf("summary = %+v", sum)
	}
	if fmt.Sprint(q.after) != "[ p1 p2 p3 p4]" {
		t.Fatalf("cursors = %q", q.after)
	}
	// A short page ends the run.
	q = &pagedQuery{pages: [][]record.Record{{missing}}}
	e.f.sweepQuery = q.query
	if sum := e.sweep(); sum != (SweepSummary{Failed: 1}) || len(q.after) != 1 {
		t.Fatalf("one page: %+v, %d queries", sum, len(q.after))
	}
}

// The tick's deadline stops the run between pages and between shows, with
// no error: the rest waits for the next tick.
func TestSweep_StopsAtTheDeadline(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart.Add(24 * time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	good := record.NewRecordWithData(dal4qnastage.NewShowKey(testShow), &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStateScheduled})
	q := &pagedQuery{pages: [][]record.Record{{good}, {good}}, onPage: func(int) { cancel() }}
	e.f.sweepQuery = q.query
	before := e.state()
	if sum, err := e.f.SweepShows(ctx, e.clock.now()); err != nil || sum != (SweepSummary{}) || len(q.after) != 1 || e.state() != before {
		t.Fatalf("summary = %+v, %v, %d queries", sum, err, len(q.after))
	}
	if sum, err := e.f.SweepShows(ctx, e.clock.now()); err != nil || sum != (SweepSummary{}) || len(q.after) != 1 {
		t.Fatalf("an ended context queried again: %+v, %v", sum, err)
	}
}

// DueShowsQuery is the collection-group query on kind and sweepAt, ordered by
// sweepAt and then the document, at most limit, after the cursor.
func TestDueShowsQuery(t *testing.T) {
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	q := DueShowsQuery(now, 100, "c1").(dal.StructuredQuery)
	if from, ok := q.From().Base().(dal.CollectionGroupRef); !ok || from.Name() != const4qnastage.ShowsCollection {
		t.Fatalf("from = %#v", q.From().Base())
	}
	if q.Limit() != 100 || q.StartAfter() != "c1" || len(q.OrderBy()) != 2 || !q.OrderBy()[1].Expression().(dal.FieldRef).IsID() {
		t.Fatalf("query = %v", q)
	}
	if w := fmt.Sprint(q.Where()); !strings.Contains(w, "kind") || !strings.Contains(w, "sweepAt") {
		t.Fatalf("where = %s", w)
	}
	if q := DueShowsQuery(now, 100, "").(dal.StructuredQuery); q.StartAfter() != "" {
		t.Fatal("a cursor without one")
	}
	if reflect.TypeOf(q.IntoRecord().Data()) != reflect.TypeOf(new(dbo4qnastage.ShowDbo)) {
		t.Fatal("into")
	}
}

// cursorQuery is the due query on the in-memory database with Firestore's
// cursor meaning: each page reads the due shows as they are now, ordered by
// sweepAt and then the document, and continues strictly after the last
// position returned (the in-memory adapter cannot continue a field-ordered
// query itself).
func cursorQuery(db dal.DB) func(context.Context, time.Time, dal.Cursor) ([]record.Record, dal.Cursor, error) {
	position := func(rec record.Record) string {
		return fmt.Sprintf("%020d|%s", rec.Data().(*dbo4qnastage.ShowDbo).SweepAt.UnixNano(), rec.Key())
	}
	return func(ctx context.Context, now time.Time, after dal.Cursor) ([]record.Record, dal.Cursor, error) {
		var all []record.Record
		err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			all, err = dal.ExecuteQueryAndReadAllToRecords(ctx, DueShowsQuery(now, 1_000_000, ""), tx)
			return err
		})
		var page []record.Record
		for _, rec := range all {
			if position(rec) > string(after) && len(page) < sweepPageSize {
				page = append(page, rec)
			}
		}
		var next dal.Cursor
		if len(page) == sweepPageSize {
			next = dal.Cursor(position(page[len(page)-1]))
		}
		return page, next, err
	}
}

// More than 500 due shows that never leave the due set by themselves (paid
// shows, which the job skips, and shows whose step fails: here their
// controls are missing) are due before a free show. Each skipped or failed
// show's sweepAt moves one hour on, so the free show is still swept within
// two runs at the same time (the VM's ruling on qnastage#37, DeepSeek's
// major), and the next runs find nothing more due.
func TestSweep_ShowsThatNeverLeaveCannotStarveTheRest(t *testing.T) {
	e := datingEnv(t)
	e.publishedShow()
	due := friStart.Add(24 * time.Hour)
	earlier := due.Add(-time.Hour)
	stuck := func(i int) dal4qnastage.ShowRef {
		return dal4qnastage.ShowRef{SpaceID: "space2", ShowID: fmt.Sprintf("stuck%03d", i)}
	}
	for i := range 550 {
		s := &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateScheduled, SweepAt: at(earlier)}
		if i%2 == 0 {
			s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo} // paid: skipped
		} // else free, with no controls: its step fails
		e.setRecord(dal4qnastage.NewShowKey(stuck(i)), s)
	}
	e.clock.t = due
	e.f.sweepQuery = cursorQuery(e.db)
	var runs []SweepSummary
	for len(runs) < 2 && e.readShow().State != dbo4qnastage.ShowStateCancelled {
		runs = append(runs, e.sweep())
	}
	if e.readShow().State != dbo4qnastage.ShowStateCancelled {
		t.Fatalf("the free show was not swept in %d runs: %+v", len(runs), runs)
	}
	if runs[0] != (SweepSummary{Skipped: 250, Failed: 250}) || runs[1] != (SweepSummary{Cancelled: 1, Skipped: 25, Failed: 25}) {
		t.Fatalf("runs = %+v", runs)
	}
	for _, i := range []int{0, 1, 548, 549} {
		if s := readRecord[dbo4qnastage.ShowDbo](t, e.db, dal4qnastage.NewShowKey(stuck(i))); s.SweepAt == nil || !s.SweepAt.Equal(due.Add(time.Hour)) ||
			s.State != dbo4qnastage.ShowStateScheduled {
			t.Fatalf("stuck %d: state %s sweepAt %v", i, s.State, s.SweepAt)
		}
	}
	if sum := e.sweep(); sum != (SweepSummary{}) {
		t.Fatalf("a third run at the same time: %+v", sum)
	}
}

// retryLater answers the step's failure. It moves nothing when the show
// changed since it was found, and a failure of its own write is joined to
// the step's.
func TestRetryLater(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart.Add(24 * time.Hour)
	before := e.state()
	if err := e.f.retryLater(ctx, testShow, dbo4qnastage.ShowStateLive, errFault); err != errFault || e.state() != before {
		t.Fatalf("changed since found: %v, state changed %v", err, e.state() != before)
	}
	e.clock.t = friStart
	if err := e.f.retryLater(ctx, testShow, dbo4qnastage.ShowStateScheduled, errFault); err != errFault || e.state() != before {
		t.Fatalf("not due: %v", err)
	}
	stepErr := errors.New("the step")
	err := e.facade(&faultyDB{inner: e.db, failAt: 1}).retryLater(ctx, testShow, dbo4qnastage.ShowStateScheduled, stepErr)
	if !errors.Is(err, stepErr) || !errors.Is(err, errFault) || e.state() != before {
		t.Fatalf("its own failure: %v", err)
	}
}

// A transaction attempt that loses to another step is run again from the
// start: the outcome of the lost attempt is not kept (StartShow won between
// the attempts here, so the retry finds the show live, not the scheduled
// show it was found as, and does nothing: no cancel counted, the vote copy
// kept), and the retry reads the clock again (an End's stamp at, endedAt and
// sweepAt are the retry's time).
func TestSweep_ARetriedAttemptStartsAfresh(t *testing.T) {
	ctx := context.Background()
	e := datingEnv(t)
	e.publishedShow()
	e.clock.t = friStart.Add(24 * time.Hour)
	d := &retryOnceDB{inner: e.db, armed: true, between: func() {
		e.update(dal4qnastage.NewShowKey(testShow), update.ByFieldName(dbo4qnastage.FieldState, dbo4qnastage.ShowStateLive))
	}}
	f := e.facade(d)
	f.votes.shows[testShow] = &voteEntry{state: &voteState{}, usedAt: e.clock.now()}
	if sum, err := f.SweepShows(ctx, e.clock.now()); err != nil || sum != (SweepSummary{}) {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	if _, ok := f.votes.shows[testShow]; !ok || e.readShow().State != dbo4qnastage.ShowStateLive {
		t.Fatal("the lost attempt's cancel was kept")
	}

	e = datingEnv(t)
	e.liveShow()
	e.clock.t = friStart.Add(6 * time.Hour)
	d = &retryOnceDB{inner: e.db, armed: true, between: func() { e.clock.t = e.clock.t.Add(time.Second) }}
	if sum, err := e.facade(d).SweepShows(ctx, friStart.Add(6*time.Hour)); err != nil || sum != (SweepSummary{Ended: 1}) {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	retry := e.clock.now()
	if s, b := e.readShow(), e.stamp(); !s.EndedAt.Equal(retry) || !s.SweepAt.Equal(retry.Add(countWait)) || !b.At.Equal(retry) {
		t.Fatalf("endedAt %v sweepAt %v stamp at %v, want the retry's %v", s.EndedAt, s.SweepAt, b.At, retry)
	}
}

// Two sweeps at once, and a sweep at once with the host's End, held
// together after both read the show: the show is ended once (one bump),
// and the sweeps count it once between them.
func TestSweep_ForgottenEndRaces(t *testing.T) {
	for name, other := range map[string]func(f *Facade) (int, error){
		"a second sweep": func(f *Facade) (int, error) {
			sum, err := f.SweepShows(context.Background(), friStart.Add(6*time.Hour))
			return sum.Ended, err
		},
		"the host's End": func(f *Facade) (int, error) {
			_, err := f.EndShow(context.Background(), organiser, testShow)
			return 0, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := datingEnv(t)
			e.liveShow()
			e.clock.t = friStart.Add(6 * time.Hour)
			v := e.open().V
			d := newMeetingDB(e.db, dal4qnastage.NewShowKey(testShow))
			fs := e.raceFacades(d)
			var sum SweepSummary
			var ended int
			var errs [2]error
			var wg sync.WaitGroup
			wg.Go(func() { sum, errs[0] = fs[0].SweepShows(context.Background(), e.clock.now()) })
			wg.Go(func() { ended, errs[1] = other(fs[1]) })
			wg.Wait()
			if errs[0] != nil || errs[1] != nil || sum.Failed != 0 || sum.Ended+ended > 1 {
				t.Fatalf("summary %+v, other ended %d, %v", sum, ended, errs)
			}
			if name == "a second sweep" && sum.Ended+ended != 1 {
				t.Fatalf("ended %d times", sum.Ended+ended)
			}
			if e.readShow().State != dbo4qnastage.ShowStateEnded || e.open().V != v+1 {
				t.Fatalf("state %s, open v %d -> %d", e.readShow().State, v, e.open().V)
			}
			if n := d.attempts.Load(); n < 3 || d.timedOut.Load() {
				t.Fatalf("attempts = %d, timed out %v: the two did not compete", n, d.timedOut.Load())
			}
		})
	}
}
