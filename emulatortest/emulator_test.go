//go:build emulator

// Package emulatortest runs AskStage's steps on the local Firestore emulator
// through dalgo2firestore, the adapter sneat-go runs (docs/slice2-plan.md,
// section 4). It never reaches a real project: it refuses to start unless
// FIRESTORE_EMULATOR_HOST names a local address, and its project ID is a
// "demo-" project. Run it with:
//
//	firebase emulators:exec --only firestore --project demo-askstage 'go test -tags emulator -count=1 ./...'
package emulatortest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// projectID is a demo project: the emulator serves it and no real project
// can have this ID.
const projectID = "demo-askstage"

var (
	organiser = facade4askstage.Caller{UserID: "u_org", SpaceID: "space1", SpaceRoles: []string{facade4askstage.SpaceRoleOwner}}
	moderator = facade4askstage.Caller{UserID: "u_mod", SpaceID: "space1", SpaceRoles: []string{facade4askstage.SpaceRoleOwner}}
	host      = facade4askstage.Caller{UserID: "u_host", SpaceID: "space1", SpaceRoles: []string{facade4askstage.SpaceRoleOwner}}
)

func show(h string) dal4askstage.ShowRef {
	return dal4askstage.ShowRef{SpaceID: "space1", HappeningID: h}
}

// emulatorDB connects to the local emulator and empties it first.
func emulatorDB(t *testing.T) dal.DB {
	t.Helper()
	addr := os.Getenv("FIRESTORE_EMULATOR_HOST")
	hostname, _, err := net.SplitHostPort(addr)
	if err != nil || (hostname != "127.0.0.1" && hostname != "localhost" && hostname != "::1") {
		t.Fatalf("FIRESTORE_EMULATOR_HOST = %q: this test runs only against a local Firestore emulator", addr)
	}
	req, err := http.NewRequest(http.MethodDelete, "http://"+addr+"/emulator/v1/projects/"+projectID+"/databases/(default)/documents", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("emptying the emulator: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("emptying the emulator: %s", resp.Status)
	}
	client, err := firestore.NewClient(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return dalgo2firestore.NewDatabase("emulator", client)
}

// memoryDB is the in-memory database the backend's unit tests use
// (sneatcoretesting.NewMemoryDB).
func memoryDB() dal.DB {
	return dalgo2memory.New(dalgo2memory.FirestoreProfile())
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func (c *clock) tick()               { c.add(1100 * time.Millisecond) }

type roles struct{}

func (roles) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	return nil, nil
}

type happenings struct{}

func (happenings) HappeningBrief(_ context.Context, _ coretypes.SpaceID, id string) (*calendariusmodels.HappeningBrief, error) {
	return &calendariusmodels.HappeningBrief{ID: id, Title: "Studio Q&A"}, nil
}

func newFacade(db dal.DB, c *clock, random io.Reader) *facade4askstage.Facade {
	return facade4askstage.NewFacade(db, facade4askstage.Options{Now: c.now, Random: random, Roles: roles{}, Happenings: happenings{}})
}

func start() *clock { return &clock{t: time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)} }

// recordingDB records how each read-write transaction ended, and what each
// insert inside it returned.
type recordingDB struct {
	dal.DB
	txErrs     []error
	insertErrs []error
}

func (d *recordingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	err := d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, recordingTx{ReadwriteTransaction: tx, d: d})
	}, options...)
	d.txErrs = append(d.txErrs, err)
	return err
}

type recordingTx struct {
	dal.ReadwriteTransaction
	d *recordingDB
}

func (tx recordingTx) Insert(ctx context.Context, rec record.Record, opts ...dal.InsertOption) error {
	err := tx.ReadwriteTransaction.Insert(ctx, rec, opts...)
	tx.d.insertErrs = append(tx.d.insertErrs, err)
	return err
}

func read[T any](t *testing.T, db dal.DB, key *record.Key) *T {
	t.Helper()
	data := new(T)
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, data))
	}); err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return data
}

func fixed(b byte, n int) []byte { return bytes.Repeat([]byte{b}, n) }

// A transactional insert is only queued; on Firestore the clash surfaces
// when the transaction commits, not from the insert. It must come out as
// "already exists", and T0 must retry with a new code and stamp ID.
func TestCreateShow_ClashInsideTheTransactionRetries(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		second []byte // the second show's first code bytes, then its first stamp ID bytes
	}{
		{"the code", append(fixed(0, 6), fixed(1, 20)...)},
		{"the stamp ID", append(fixed(1, 6), fixed(0, 20)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := emulatorDB(t)
			c := start()
			first, err := newFacade(db, c, bytes.NewReader(fixed(0, 26))).CreateShow(ctx, organiser,
				facade4askstage.CreateShowRequest{Show: show("hpA"), Counters: 10, CallerSeconds: 120})
			if err != nil {
				t.Fatal(err)
			}
			if first.Code != "222222" || first.StampID != "st_00000000000000000000" {
				t.Fatalf("first show code %q stamp %q", first.Code, first.StampID)
			}
			stampBefore := read[dbo4askstage.StampDbo](t, db, dal4askstage.NewStampKey(first.StampID))

			c.tick()
			rec := &recordingDB{DB: db}
			second, err := newFacade(rec, c, io.MultiReader(bytes.NewReader(tc.second), rand.Reader)).CreateShow(ctx, organiser,
				facade4askstage.CreateShowRequest{Show: show("hpB"), Counters: 10, CallerSeconds: 120})
			if err != nil {
				t.Fatalf("the second show: %v", err)
			}
			if len(rec.txErrs) != 2 || !record.IsAlreadyExists(rec.txErrs[0]) || rec.txErrs[1] != nil {
				t.Fatalf("transactions ended with %v; want already exists, then success", rec.txErrs)
			}
			for i, err := range rec.insertErrs {
				if err != nil {
					t.Fatalf("insert %d returned %v: the clash was expected at commit", i, err)
				}
			}
			if second.Code == first.Code || second.StampID == first.StampID {
				t.Fatalf("second show code %q stamp %q: no new draw", second.Code, second.StampID)
			}
			reader := newFacade(db, c, rand.Reader) // a fresh code memory
			if got, err := reader.ResolveCode(ctx, first.Code); err != nil || got != show("hpA") {
				t.Fatalf("the first code resolves to %+v, %v", got, err)
			}
			if got, err := reader.ResolveCode(ctx, second.Code); err != nil || got != show("hpB") {
				t.Fatalf("the second code resolves to %+v, %v", got, err)
			}
			stampAfter := read[dbo4askstage.StampDbo](t, db, dal4askstage.NewStampKey(first.StampID))
			if *stampAfter != *stampBefore {
				t.Fatalf("the first show's stamp changed: %+v -> %+v", stampBefore, stampAfter)
			}
		})
	}
}

// seededReader gives the same bytes on every run, so the two databases see
// the same codes, stamp IDs and tally picks.
func seededReader() io.Reader {
	b := make([]byte, 1<<16)
	for i := range b {
		b[i] = byte(i*7 + 3)
	}
	return bytes.NewReader(b)
}

// scenario runs one show through every step that writes a map field path:
// submits (pending.q, mine.q), approvals with a page rollover
// (pageChangedAt.0), rejects, votes (votes.q, counts.q, total), a hide on
// the closed page and in open (statusOf.q), present, present over the one on
// air, hide on air, pause and reopen, removals (a waiting one deletes
// pending.q and sets mine.q in one update), End and the count (its keys-only
// queries). It returns every record's JSON.
func scenario(t *testing.T, db dal.DB) map[string]string {
	t.Helper()
	ctx := context.Background()
	c := start()
	f := newFacade(db, c, seededReader())
	sh := show("hpS")
	c.tick()
	created, err := f.CreateShow(ctx, organiser, facade4askstage.CreateShowRequest{Show: sh, Counters: 10, CallerSeconds: 120})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	submit := func(u, requestID string) string {
		t.Helper()
		c.tick()
		r, err := f.SubmitQuestion(ctx, facade4askstage.Caller{UserID: u}, facade4askstage.SubmitQuestionRequest{
			Show: sh, RequestID: requestID, Text: "Question " + requestID + "?", DisplayName: "Viewer " + u})
		if err != nil {
			t.Fatalf("submit %s/%s: %v", u, requestID, err)
		}
		ids = append(ids, r.ID)
		return r.ID
	}
	step := func(name string, run func(q facade4askstage.QuestionRequest) error, q string) {
		t.Helper()
		c.tick()
		if err := run(facade4askstage.QuestionRequest{Show: sh, QuestionID: q}); err != nil {
			t.Fatalf("%s %s: %v", name, q, err)
		}
	}
	approve := func(q facade4askstage.QuestionRequest) error {
		_, err := f.ApproveQuestion(ctx, moderator, q)
		return err
	}
	users := []string{"u_a", "u_b"}
	// u_a's three questions share one person record: the second and third
	// update pending.q and mine.q by field path.
	a1, a2, a3 := submit("u_a", "1"), submit("u_a", "2"), submit("u_a", "3")
	b1 := submit("u_b", "1")
	step("approve", approve, a1)
	step("reject", func(q facade4askstage.QuestionRequest) error {
		_, err := f.RejectQuestion(ctx, moderator, q)
		return err
	}, b1)
	for i := range 100 { // a1 and these 100 roll 100 entries into page 0
		u := fmt.Sprintf("u_%03d", i)
		users = append(users, u)
		step("approve", approve, submit(u, "1"))
	}
	step("approve", approve, a2)
	vote := func(u, q string) {
		t.Helper()
		c.tick()
		if _, err := f.Vote(ctx, facade4askstage.Caller{UserID: u}, facade4askstage.VoteRequest{Show: sh, QuestionID: q}); err != nil {
			t.Fatalf("vote %s %s: %v", u, q, err)
		}
	}
	vote("u_v1", a1)
	vote("u_v1", a2)
	vote("u_v2", a1)
	vote("u_a", a2)
	users = append(users, "u_v1", "u_v2")
	hide := func(q facade4askstage.QuestionRequest) error { _, err := f.HideQuestion(ctx, moderator, q); return err }
	step("hide on the closed page", hide, ids[5])
	step("hide in open", hide, a2)
	present := func(q facade4askstage.QuestionRequest) error { _, err := f.PresentQuestion(ctx, host, q); return err }
	step("present", present, ids[10])
	// Slice 3: presenting over the one on air (two question records and
	// statusOf.X and statusOf.Y in one transaction), hiding the one on air
	// (C.current and O.current cleared to null with C.rev), pause and reopen.
	step("present over the one on air", present, ids[11])
	step("hide the one on air", hide, ids[11])
	step("present again", present, ids[12])
	for _, state := range []string{dbo4askstage.SubmissionsPaused, dbo4askstage.SubmissionsOpen} {
		c.tick()
		if _, err := f.SetSubmissions(ctx, host, facade4askstage.SetSubmissionsRequest{Show: sh, Submissions: state}); err != nil {
			t.Fatalf("submissions %s: %v", state, err)
		}
	}
	step("remove a waiting question", func(q facade4askstage.QuestionRequest) error {
		_, err := f.RemoveOwnQuestion(ctx, facade4askstage.Caller{UserID: "u_a"}, q)
		return err
	}, a3)
	step("remove from the closed page", func(q facade4askstage.QuestionRequest) error {
		_, err := f.RemoveOwnQuestion(ctx, facade4askstage.Caller{UserID: "u_a"}, q)
		return err
	}, a1)
	// Going live is not designed (U9): the state is set directly, as the
	// backend's tests do, so End accepts the show.
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4askstage.NewShowKey(sh), []update.Update{update.ByFieldName("state", dbo4askstage.ShowStateLive)})
	}); err != nil {
		t.Fatal(err)
	}
	c.tick()
	if _, err := f.EndShow(ctx, host, sh); err != nil {
		t.Fatal(err)
	}
	c.add(60 * time.Second)
	if _, err := f.CountUsage(ctx, sh); err != nil { // the keys-only queries
		t.Fatal(err)
	}

	out := map[string]string{}
	put := func(key *record.Key, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		out[key.String()] = string(b)
	}
	k := dal4askstage.NewShowKey(sh)
	put(k, read[dbo4askstage.ShowDbo](t, db, k))
	k = dal4askstage.NewControlsKey(sh)
	put(k, read[dbo4askstage.ControlsDbo](t, db, k))
	k = dal4askstage.NewOpenKey(sh)
	put(k, read[dbo4askstage.OpenDbo](t, db, k))
	k = dal4askstage.NewPageKey(sh, 0)
	put(k, read[dbo4askstage.PageDbo](t, db, k))
	k = dal4askstage.NewStampKey(created.StampID)
	put(k, read[dbo4askstage.StampDbo](t, db, k))
	for _, q := range ids {
		k = dal4askstage.NewQuestionKey(sh, q)
		put(k, read[dbo4askstage.QuestionDbo](t, db, k))
	}
	for _, u := range users {
		k = dal4askstage.NewPersonKey(sh, u)
		put(k, read[dbo4askstage.PersonDbo](t, db, k))
	}
	for n := range 10 {
		k = dal4askstage.NewVoteCountKey(sh, n)
		tally := new(dbo4askstage.VoteCountDbo)
		if err := db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
			return tx.Get(ctx, record.NewRecordWithData(k, tally))
		}); err != nil && !record.IsNotFound(err) {
			t.Fatal(err)
		}
		put(k, tally)
	}
	return out
}

// Field-path updates on the person, tally and open maps (pending.q, mine.q,
// votes.q, counts.q, statusOf.q, pageChangedAt.0, and the deletes of
// pending.q) must leave the same records on the emulator as on the in-memory
// database the unit tests use.
func TestFieldPathUpdatesMatchTheInMemoryDatabase(t *testing.T) {
	onEmulator := scenario(t, emulatorDB(t))
	inMemory := scenario(t, memoryDB())
	if len(inMemory) < 200 {
		t.Fatalf("compared %d records only", len(inMemory))
	}
	if len(onEmulator) != len(inMemory) {
		t.Fatalf("%d records on the emulator, %d in memory", len(onEmulator), len(inMemory))
	}
	for k, want := range inMemory {
		if got := onEmulator[k]; got != want {
			t.Errorf("%s differs:\nemulator  %s\nin memory %s", k, got, want)
		}
	}
	// The scenario reached the count on the emulator: its keys-only queries
	// ran there.
	var counted dbo4askstage.ShowDbo
	if err := json.Unmarshal([]byte(onEmulator[dal4askstage.NewShowKey(show("hpS")).String()]), &counted); err != nil {
		t.Fatal(err)
	}
	want := dbo4askstage.ShowUsage{Questions: 104, Approved: 102, Votes: 4, CallIns: 0, Participants: 104}
	if counted.Usage == nil || *counted.Usage != want {
		t.Fatalf("usage on the emulator = %+v, want %+v", counted.Usage, want)
	}
}
