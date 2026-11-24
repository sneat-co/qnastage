package facade4qnastage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// testRequestID is the create request of testShow, made by organiser.
const testRequestID = "rq-test-show-0001"

var (
	testShow  = dal4qnastage.ShowRef{SpaceID: "space1", ShowID: ShowIDFor("space1", "u_org", testRequestID)}
	organiser = Caller{UserID: "u_org", SpaceID: "space1", SpaceRoles: []string{SpaceRoleOwner}}
	hostUser  = Caller{UserID: "u_host"}
	modUser   = Caller{UserID: "u_mod", SpaceID: "space1", SpaceRoles: []string{SpaceRoleContributor}}
	viewer1   = Caller{UserID: "u_v1"}
	viewer2   = Caller{UserID: "u_v2"}
	errFault  = errors.New("injected fault")
)

// testClock is a manual clock; tick moves it past the one-a-second limit.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }
func (c *testClock) tick()          { c.t = c.t.Add(1100 * time.Millisecond) }

// fakeRoles answers Calendarius participant roles from a map.
type fakeRoles struct {
	roles map[string][]string
	err   error
}

func (r fakeRoles) ParticipantRoles(_ context.Context, _ coretypes.SpaceID, _, userID string) ([]string, error) {
	return r.roles[userID], r.err
}

func defaultRoles() fakeRoles {
	return fakeRoles{roles: map[string][]string{
		hostUser.UserID: {ParticipantRoleHost},
		modUser.UserID:  {ParticipantRoleModerator},
	}}
}

// fakeHappenings stands in for the Calendarius contract port.
type fakeHappenings struct {
	brief *calendariusmodels.HappeningBrief
	err   error
}

func (h fakeHappenings) HappeningBrief(context.Context, coretypes.SpaceID, string) (*calendariusmodels.HappeningBrief, error) {
	return h.brief, h.err
}

func existingHappening() fakeHappenings {
	return fakeHappenings{brief: &calendariusmodels.HappeningBrief{ID: testShow.ShowID, Title: "Studio Q&A"}}
}

type env struct {
	t     *testing.T
	db    dal.DB
	clock *testClock
	f     *Facade
	// random, when set, gives each facade the same fixed random bytes.
	random []byte
	// qids and users name the questions and people the snapshot reads.
	qids  []string
	users []string
	// spaceRoles, when set, is the SpaceRoles port of every facade the env
	// makes (e.facade): the planning steps need it.
	spaceRoles SpaceRoles
	// calendar, when set, is the ShowEntryPort and the Happenings port of
	// every facade the env makes: the dating steps need it.
	calendar *fakeCalendar
	// video, when set, switches video questions on in every facade the env
	// makes (video_test.go).
	video *VideoOptions
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, db: sneatcoretesting.NewMemoryDB(), clock: &testClock{t: time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)}}
	e.f = e.facade(e.db)
	return e
}

func (e *env) facade(db dal.TransactionCoordinator) *Facade {
	o := Options{Now: e.clock.now, Roles: defaultRoles(), Happenings: existingHappening(), SpaceRoles: e.spaceRoles, Video: e.video}
	if e.random != nil {
		o.Random = prefixReader(e.random)
	}
	if e.calendar != nil {
		o.ShowEntries, o.Happenings = e.calendar, e.calendar
	}
	return newFacade(db, o)
}

// createReq is organiser's create request rid in testShow's Space: a text
// show with 10 tallies, the defaults (Sheet 1c, P3, T-1).
func createReq(rid string) CreateShowRequest {
	return CreateShowRequest{SpaceID: testShow.SpaceID, RequestID: rid, Title: "Studio Q&A", CallerSeconds: 120}
}

// publisher is e.f with the Space roles port and a calendar port (e.calendar, or one of its
// own over e.db), drawing from e.f's random source: so a show it creates and
// publishes draws the code and the stamp ID e.f would.
func (e *env) publisher() *Facade {
	cal := e.calendar
	if cal == nil {
		cal = newFakeCalendar(e.db)
	}
	return newFacade(e.db, Options{Now: e.clock.now, Random: e.f.random, Roles: defaultRoles(), Happenings: existingHappening(),
		SpaceRoles: defaultSpaceRoles(), ShowEntries: cal})
}

// createShow makes testShow and publishes it through the real steps (create,
// set date, publish): slices 1–4's scheduled show with 10 tallies.
func (e *env) createShow() *dbo4qnastage.ShowDbo {
	e.t.Helper()
	_, show := e.createShowWith(testRequestID)
	return show
}

// createShowWith makes organiser's show of request rid, and publishes it.
func (e *env) createShowWith(rid string) (dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) {
	e.t.Helper()
	return e.createShowFrom(createReq(rid))
}

// createShowFrom makes organiser's show of req, and publishes it.
func (e *env) createShowFrom(req CreateShowRequest) (dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) {
	e.t.Helper()
	e.clock.tick()
	p, _, err := e.publisher().CreateShow(context.Background(), organiser, req)
	if err != nil {
		e.t.Fatalf("CreateShow: %v", err)
	}
	ref := dal4qnastage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}
	return ref, e.publishPlan(ref)
}

// publishPlan publishes the plan show through the real steps, as the
// organiser: dated fri first unless it has a date. It answers the stored show.
func (e *env) publishPlan(show dal4qnastage.ShowRef) *dbo4qnastage.ShowDbo {
	e.t.Helper()
	ctx := context.Background()
	f := e.publisher()
	req := ShowRequest{SpaceID: show.SpaceID, ShowID: show.ShowID}
	if _, err := f.SetShowDate(ctx, organiser, ShowDateRequest{ShowRequest: req, Schedule: fri}); err != nil && !errors.Is(err, ErrShowEntryExists) {
		e.t.Fatalf("SetShowDate: %v", err)
	}
	if _, err := f.PublishShow(ctx, organiser, req); err != nil {
		e.t.Fatalf("PublishShow: %v", err)
	}
	return readRecord[dbo4qnastage.ShowDbo](e.t, e.db, dal4qnastage.NewShowKey(show))
}

func readRecord[T any](t *testing.T, db dal.DB, key *record.Key) *T {
	t.Helper()
	data := new(T)
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, data))
	}); err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return data
}

// raw reads a stored record as JSON, or "absent".
func raw(t *testing.T, db dal.DB, key *record.Key) string {
	t.Helper()
	data := map[string]any{}
	var found bool
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		found, err = get(ctx, tx, record.NewRecordWithData(key, &data))
		return err
	}); err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	if !found {
		return "absent"
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(t *testing.T, db dal.DB, key *record.Key) bool {
	t.Helper()
	return raw(t, db, key) != "absent"
}

// snapshotKeys names every record a step of this slice can touch.
func (e *env) snapshotKeys() []*record.Key {
	e.t.Helper()
	keys := []*record.Key{
		dal4qnastage.NewSpaceRecordKey(testShow.SpaceID), dal4qnastage.NewShowKey(testShow), dal4qnastage.NewControlsKey(testShow), dal4qnastage.NewOpenKey(testShow),
		dal4qnastage.NewPageKey(testShow, 0), dal4qnastage.NewPageKey(testShow, 1), dal4qnastage.NewPageKey(testShow, 2),
	}
	if exists(e.t, e.db, dal4qnastage.NewShowKey(testShow)) {
		show := readRecord[dbo4qnastage.ShowDbo](e.t, e.db, dal4qnastage.NewShowKey(testShow))
		keys = append(keys, dal4qnastage.NewStampKey(show.StampID))
	}
	for _, q := range e.qids {
		keys = append(keys, questionKey(q))
	}
	for _, u := range append([]string{viewer1.UserID, viewer2.UserID, organiser.UserID, hostUser.UserID, modUser.UserID}, e.users...) {
		keys = append(keys, dal4qnastage.NewPersonKey(testShow, u))
	}
	for n := range 10 {
		keys = append(keys, dal4qnastage.NewVoteCountKey(testShow, n))
	}
	return keys
}

// snapshot reads every record a step of this slice can touch: the show, the
// board, its first pages, the stamp, the claims, every question and person
// the test made, the tallies, and any extra keys.
func (e *env) snapshot(extra ...*record.Key) map[string]string {
	e.t.Helper()
	keys := append(e.snapshotKeys(), extra...)
	snap := make(map[string]string, len(keys)+1)
	for _, k := range keys {
		snap[k.String()] = raw(e.t, e.db, k)
	}
	claims, err := slugs.Enumerate(context.Background(), e.db, showSlugNamespace())
	if err != nil {
		e.t.Fatal(err)
	}
	snap["claims"] = fmt.Sprint(claims)
	return snap
}

func (e *env) open() *dbo4qnastage.OpenDbo {
	return readRecord[dbo4qnastage.OpenDbo](e.t, e.db, dal4qnastage.NewOpenKey(testShow))
}

func (e *env) controls() *dbo4qnastage.ControlsDbo {
	return readRecord[dbo4qnastage.ControlsDbo](e.t, e.db, dal4qnastage.NewControlsKey(testShow))
}

func (e *env) stamp() *dbo4qnastage.StampDbo {
	o := e.open()
	return readRecord[dbo4qnastage.StampDbo](e.t, e.db, dal4qnastage.NewStampKey(o.StampID))
}

func (e *env) question(q string) *dbo4qnastage.QuestionDbo {
	return readRecord[dbo4qnastage.QuestionDbo](e.t, e.db, dal4qnastage.NewQuestionKey(testShow, q))
}

func (e *env) person(u string) *dbo4qnastage.PersonDbo {
	return readRecord[dbo4qnastage.PersonDbo](e.t, e.db, dal4qnastage.NewPersonKey(testShow, u))
}

func (e *env) page(k int) *dbo4qnastage.PageDbo {
	return readRecord[dbo4qnastage.PageDbo](e.t, e.db, dal4qnastage.NewPageKey(testShow, k))
}

// setRecord writes a record directly, to put a show in a state the slice's
// steps cannot reach (for example cancelled).
func (e *env) setRecord(key *record.Key, data any) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, data))
	}); err != nil {
		e.t.Fatalf("set %s: %v", key, err)
	}
}

// goLive sets the show's state to live directly: going live is not designed
// (U9), and End needs a show that went live.
func (e *env) goLive() {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4qnastage.NewShowKey(testShow), []update.Update{update.ByFieldName("state", dbo4qnastage.ShowStateLive)})
	}); err != nil {
		e.t.Fatalf("go live: %v", err)
	}
}

// endShow sets the show live and runs T7 as the organiser.
func (e *env) endShow() {
	e.t.Helper()
	e.goLive()
	e.clock.tick()
	if _, err := e.f.EndShow(context.Background(), organiser, testShow); err != nil {
		e.t.Fatalf("EndShow: %v", err)
	}
}

// faultyDB fails the n-th storage operation of its transactions.
type faultyDB struct {
	inner  dal.TransactionCoordinator
	failAt int
	ops    int
}

func (d *faultyDB) hit() error {
	d.ops++
	if d.ops == d.failAt {
		return errFault
	}
	return nil
}

func (d *faultyDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, faultyTx{ReadwriteTransaction: tx, d: d})
	}, options...)
}

func (d *faultyDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.inner.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, faultyROTx{ReadTransaction: tx, d: d})
	}, options...)
}

type faultyTx struct {
	dal.ReadwriteTransaction
	d *faultyDB
}

func (tx faultyTx) Get(ctx context.Context, rec record.Record) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Get(ctx, rec)
}

func (tx faultyTx) Set(ctx context.Context, rec record.Record) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Set(ctx, rec)
}

func (tx faultyTx) Insert(ctx context.Context, rec record.Record, opts ...dal.InsertOption) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Insert(ctx, rec, opts...)
}

func (tx faultyTx) Delete(ctx context.Context, key *record.Key) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Delete(ctx, key)
}

func (tx faultyTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (tx faultyTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := tx.d.hit(); err != nil {
		return nil, err
	}
	return tx.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

type faultyROTx struct {
	dal.ReadTransaction
	d *faultyDB
}

func (tx faultyROTx) Get(ctx context.Context, rec record.Record) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadTransaction.Get(ctx, rec)
}

// everyFault runs step against a fresh state once per storage operation,
// failing that operation. Each time the step must return the fault (no error
// is swallowed) and every record must be exactly as before the step: a step
// writes all of its records in one transaction or none. extra names records
// the snapshot cannot find by itself.
func everyFault(t *testing.T, setup func(e *env), step func(e *env, f *Facade) error, extra ...*record.Key) {
	t.Helper()
	for n := 1; ; n++ {
		e := newEnv(t)
		setup(e)
		e.clock.tick()
		before := e.snapshot(extra...)
		db := &faultyDB{inner: e.db, failAt: n}
		err := step(e, e.facade(db))
		if db.ops < n {
			if err != nil {
				t.Fatalf("without a fault (after %d operations) the step failed: %v", db.ops, err)
			}
			if n == 1 {
				t.Fatal("the step made no storage operation")
			}
			return
		}
		if !errors.Is(err, errFault) {
			t.Fatalf("fault at operation %d: got %v, want the injected fault", n, err)
		}
		after := e.snapshot(extra...)
		for k, v := range before {
			if after[k] != v {
				t.Fatalf("fault at operation %d left a partial write in %s:\nbefore %s\nafter  %s", n, k, v, after[k])
			}
		}
	}
}

// prefixReader serves fixed bytes first, then crypto randomness.
func prefixReader(prefix ...[]byte) io.Reader {
	return io.MultiReader(bytes.NewReader(bytes.Join(prefix, nil)), rand.Reader)
}

func repeat(b byte, n int) []byte {
	return bytes.Repeat([]byte{b}, n)
}

type failingReader struct{ after int }

func (r *failingReader) Read(p []byte) (int, error) {
	if r.after <= 0 {
		return 0, errFault
	}
	n := min(len(p), r.after)
	for i := range n {
		p[i] = 0
	}
	r.after -= n
	return n, nil
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func questionKey(q string) *record.Key { return dal4qnastage.NewQuestionKey(testShow, q) }

func (tx faultyROTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if err := tx.d.hit(); err != nil {
		return nil, err
	}
	return tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, query)
}
