package facade4askstage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

var (
	testShow  = dal4askstage.ShowRef{SpaceID: "space1", HappeningID: "hp8Fz"}
	organiser = Caller{UserID: "u_org", SpaceRoles: []string{SpaceRoleOwner}}
	hostUser  = Caller{UserID: "u_host"}
	modUser   = Caller{UserID: "u_mod", SpaceRoles: []string{SpaceRoleContributor}}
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

type env struct {
	t     *testing.T
	db    dal.DB
	clock *testClock
	f     *Facade
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, db: sneatcoretesting.NewMemoryDB(), clock: &testClock{t: time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)}}
	e.f = e.facade(e.db)
	return e
}

func (e *env) facade(db dal.TransactionCoordinator) *Facade {
	return newFacade(db, Options{Now: e.clock.now, Roles: defaultRoles()})
}

// createShow runs T0 for testShow with 10 tallies.
func (e *env) createShow() *dbo4askstage.ShowDbo {
	e.t.Helper()
	e.clock.tick()
	show, err := e.f.CreateShow(context.Background(), organiser, CreateShowRequest{Show: testShow, Counters: 10, CallerSeconds: 120})
	if err != nil {
		e.t.Fatalf("CreateShow: %v", err)
	}
	return show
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

func exists(t *testing.T, db dal.DB, key *record.Key) bool {
	t.Helper()
	var found bool
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		found, err = get(ctx, tx, record.NewRecordWithData(key, &map[string]any{}))
		return err
	}); err != nil {
		t.Fatalf("exists %s: %v", key, err)
	}
	return found
}

func (e *env) open() *dbo4askstage.OpenDbo {
	return readRecord[dbo4askstage.OpenDbo](e.t, e.db, dal4askstage.NewOpenKey(testShow))
}

func (e *env) controls() *dbo4askstage.ControlsDbo {
	return readRecord[dbo4askstage.ControlsDbo](e.t, e.db, dal4askstage.NewControlsKey(testShow))
}

func (e *env) stamp() *dbo4askstage.StampDbo {
	o := e.open()
	return readRecord[dbo4askstage.StampDbo](e.t, e.db, dal4askstage.NewStampKey(o.StampID))
}

func (e *env) question(q string) *dbo4askstage.QuestionDbo {
	return readRecord[dbo4askstage.QuestionDbo](e.t, e.db, dal4askstage.NewQuestionKey(testShow, q))
}

func (e *env) person(u string) *dbo4askstage.PersonDbo {
	return readRecord[dbo4askstage.PersonDbo](e.t, e.db, dal4askstage.NewPersonKey(testShow, u))
}

func (e *env) page(k int) *dbo4askstage.PageDbo {
	return readRecord[dbo4askstage.PageDbo](e.t, e.db, dal4askstage.NewPageKey(testShow, k))
}

// setRecord writes a record directly, to put a show in a state the slice's
// steps cannot reach (for example ended, since T7 is not built).
func (e *env) setRecord(key *record.Key, data any) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, data))
	}); err != nil {
		e.t.Fatalf("set %s: %v", key, err)
	}
}

func (e *env) endShow() {
	e.t.Helper()
	c := e.controls()
	at := e.clock.now()
	c.EndedAt = &at
	e.setRecord(dal4askstage.NewControlsKey(testShow), c)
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

func (tx faultyTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if err := tx.d.hit(); err != nil {
		return err
	}
	return tx.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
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
// failing that operation, and checks the step returns the fault each time:
// no error is swallowed. setup builds the state; step runs on a facade over
// the faulty database.
func everyFault(t *testing.T, setup func(e *env), step func(e *env, f *Facade) error) {
	t.Helper()
	for n := 1; ; n++ {
		e := newEnv(t)
		setup(e)
		e.clock.tick()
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

func questionKey(q string) *record.Key { return dal4askstage.NewQuestionKey(testShow, q) }
