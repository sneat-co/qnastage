//go:build emulator

// Package emulatortest runs AMAStage's steps on the local Firestore emulator
// through dalgo2firestore, the adapter sneat-go runs (docs/slice2-plan.md,
// section 4). It never reaches a real project: it refuses to start unless
// FIRESTORE_EMULATOR_HOST names a local address, and its project ID is a
// "demo-" project. Run it with:
//
//	firebase emulators:exec --only firestore --project demo-amastage 'go test -tags emulator -count=1 ./...'
package emulatortest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	"github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// projectID is a demo project: the emulator serves it and no real project
// can have this ID.
const projectID = "demo-amastage"

var (
	organiser = facade4amastage.Caller{UserID: "u_org", SpaceID: "space1", SpaceRoles: []string{facade4amastage.SpaceRoleOwner}}
	moderator = facade4amastage.Caller{UserID: "u_mod", SpaceID: "space1", SpaceRoles: []string{facade4amastage.SpaceRoleOwner}}
	host      = facade4amastage.Caller{UserID: "u_host", SpaceID: "space1", SpaceRoles: []string{facade4amastage.SpaceRoleOwner}}
)

// createReq is the owner's create request rid in space1: a text show,
// "small" (the defaults).
func createReq(rid string) facade4amastage.CreateShowRequest {
	return facade4amastage.CreateShowRequest{SpaceID: "space1", RequestID: rid, Title: "Studio Q&A", CallerSeconds: 120}
}

// friday is the date every published show of these tests gets: after the
// test clock (2026-11-20 18:00 UTC).
var friday = facade4amastage.ShowSchedule{Date: "2026-11-21", Time: "18:00", TimeZone: "Europe/Dublin", UTCOffset: "+00:00", DurationMinutes: 60}

// publish creates the owner's show of request rid, dates it and publishes it,
// through the real steps (Sheet 1c), and answers it with its stored record.
func publish(t *testing.T, ctx context.Context, f *facade4amastage.Facade, db dal.DB, rid string, schedule facade4amastage.ShowSchedule) (dal4amastage.ShowRef, *dbo4amastage.ShowDbo) {
	t.Helper()
	p, _, err := f.CreateShow(ctx, organiser, createReq(rid))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	req := facade4amastage.ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}
	if _, err := f.SetShowDate(ctx, organiser, facade4amastage.ShowDateRequest{ShowRequest: req, Schedule: schedule}); err != nil {
		t.Fatalf("set date: %v", err)
	}
	if _, err := f.PublishShow(ctx, organiser, req); err != nil {
		t.Fatalf("publish: %v", err)
	}
	ref := dal4amastage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}
	return ref, read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(ref))
}

// showOf is the show the owner's request rid makes in space1.
func showOf(rid string) dal4amastage.ShowRef {
	return dal4amastage.ShowRef{SpaceID: "space1", ShowID: facade4amastage.ShowIDFor("space1", organiser.UserID, rid)}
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

// spaceRoles is the host's Space roles port. It answers the roles the
// callers above carry (owner of space1 for u_org, u_mod and u_host), and
// u_adm is an admin. Once the port is wired, the facade asks it instead of
// a caller's own roles.
type spaceRoles struct{}

func (spaceRoles) SpaceRoles(_ context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error) {
	if spaceID != "space1" {
		return nil, nil
	}
	switch userID {
	case organiser.UserID, moderator.UserID, host.UserID:
		return []string{facade4amastage.SpaceRoleOwner}, nil
	case "u_adm":
		return []string{facade4amastage.SpaceRoleAdmin}, nil
	}
	return nil, nil
}

type happenings struct{}

func (happenings) HappeningBrief(_ context.Context, _ coretypes.SpaceID, id string) (*calendariusmodels.HappeningBrief, error) {
	return &calendariusmodels.HappeningBrief{ID: id, Title: "Studio Q&A"}, nil
}

func newFacade(db dal.DB, c *clock, random io.Reader) *facade4amastage.Facade {
	return facade4amastage.NewFacade(db, facade4amastage.Options{Now: c.now, Random: random, Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{}})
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
// when the transaction commits, not from the insert. A code already claimed
// is seen by T0's read of its claim, so T0 draws again in the same
// transaction. A stamp ID already taken surfaces at Publish's commit as
// "already exists", and the step retries with a new stamp ID.
func TestCreateShow_ClashesDrawAgain(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		second []byte // the second show's first code bytes, then its stamp ID bytes
		// stampRetry: Publish's first commit clashes.
		stampRetry bool
	}{
		{"the code", append(fixed(0, 6), fixed(1, 26)...), false},
		{"the stamp ID", append(fixed(1, 6), fixed(0, 20)...), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := emulatorDB(t)
			c := start()
			firstRef, first := publish(t, ctx, newFacade(db, c, bytes.NewReader(fixed(0, 26))), db, "rq-emulator-clash-a", friday)
			if first.Code != "222222" || first.StampID != "st_00000000000000000000" {
				t.Fatalf("first show code %q stamp %q", first.Code, first.StampID)
			}
			stampBefore := read[dbo4amastage.StampDbo](t, db, dal4amastage.NewStampKey(first.StampID))

			c.tick()
			rec := &recordingDB{DB: db}
			secondRef, second := publish(t, ctx, newFacade(rec, c, io.MultiReader(bytes.NewReader(tc.second), rand.Reader)), db, "rq-emulator-clash-b", friday)
			want := 3 // T0, set date, then Publish
			if tc.stampRetry {
				want = 4
			}
			if len(rec.txErrs) != want || rec.txErrs[0] != nil || rec.txErrs[1] != nil || rec.txErrs[want-1] != nil ||
				(tc.stampRetry && !record.IsAlreadyExists(rec.txErrs[2])) {
				t.Fatalf("transactions ended with %v", rec.txErrs)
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
			if got, err := reader.ResolveCode(ctx, first.Code); err != nil || got != firstRef {
				t.Fatalf("the first code resolves to %+v, %v", got, err)
			}
			if got, err := reader.ResolveCode(ctx, second.Code); err != nil || got != secondRef {
				t.Fatalf("the second code resolves to %+v, %v", got, err)
			}
			stampAfter := read[dbo4amastage.StampDbo](t, db, dal4amastage.NewStampKey(first.StampID))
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
	c.tick()
	sh, created := publish(t, ctx, f, db, "rq-emulator-scenario", friday)
	var ids []string
	submit := func(u, requestID string) string {
		t.Helper()
		c.tick()
		r, err := f.SubmitQuestion(ctx, facade4amastage.Caller{UserID: u}, facade4amastage.SubmitQuestionRequest{
			Show: sh, RequestID: requestID, Text: "Question " + requestID + "?", DisplayName: "Viewer " + u})
		if err != nil {
			t.Fatalf("submit %s/%s: %v", u, requestID, err)
		}
		ids = append(ids, r.ID)
		return r.ID
	}
	step := func(name string, run func(q facade4amastage.QuestionRequest) error, q string) {
		t.Helper()
		c.tick()
		if err := run(facade4amastage.QuestionRequest{Show: sh, QuestionID: q}); err != nil {
			t.Fatalf("%s %s: %v", name, q, err)
		}
	}
	approve := func(q facade4amastage.QuestionRequest) error {
		_, err := f.ApproveQuestion(ctx, moderator, q)
		return err
	}
	users := []string{"u_a", "u_b"}
	// u_a's three questions share one person record: the second and third
	// update pending.q and mine.q by field path.
	a1, a2, a3 := submit("u_a", "1"), submit("u_a", "2"), submit("u_a", "3")
	b1 := submit("u_b", "1")
	step("approve", approve, a1)
	step("reject", func(q facade4amastage.QuestionRequest) error {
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
		if _, err := f.Vote(ctx, facade4amastage.Caller{UserID: u}, facade4amastage.VoteRequest{Show: sh, QuestionID: q}); err != nil {
			t.Fatalf("vote %s %s: %v", u, q, err)
		}
	}
	vote("u_v1", a1)
	vote("u_v1", a2)
	vote("u_v2", a1)
	vote("u_a", a2)
	users = append(users, "u_v1", "u_v2")
	hide := func(q facade4amastage.QuestionRequest) error { _, err := f.HideQuestion(ctx, moderator, q); return err }
	step("hide on the closed page", hide, ids[5])
	step("hide in open", hide, a2)
	present := func(q facade4amastage.QuestionRequest) error { _, err := f.PresentQuestion(ctx, host, q); return err }
	step("present", present, ids[10])
	// Slice 3: presenting over the one on air (two question records and
	// statusOf.X and statusOf.Y in one transaction), hiding the one on air
	// (C.current and O.current cleared to null with C.rev), pause and reopen.
	step("present over the one on air", present, ids[11])
	step("hide the one on air", hide, ids[11])
	step("present again", present, ids[12])
	for _, state := range []string{dbo4amastage.SubmissionsPaused, dbo4amastage.SubmissionsOpen} {
		c.tick()
		rev := read[dbo4amastage.ControlsDbo](t, db, dal4amastage.NewControlsKey(sh)).Rev // slice 4: from the revision the host saw
		if _, err := f.SetSubmissions(ctx, host, facade4amastage.SetSubmissionsRequest{Show: sh, Rev: rev, Submissions: state}); err != nil {
			t.Fatalf("submissions %s: %v", state, err)
		}
	}
	step("remove a waiting question", func(q facade4amastage.QuestionRequest) error {
		_, err := f.RemoveOwnQuestion(ctx, facade4amastage.Caller{UserID: "u_a"}, q)
		return err
	}, a3)
	step("remove from the closed page", func(q facade4amastage.QuestionRequest) error {
		_, err := f.RemoveOwnQuestion(ctx, facade4amastage.Caller{UserID: "u_a"}, q)
		return err
	}, a1)
	// Going live is not designed (U9): the state is set directly, as the
	// backend's tests do, so End accepts the show.
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4amastage.NewShowKey(sh), []update.Update{update.ByFieldName("state", dbo4amastage.ShowStateLive)})
	}); err != nil {
		t.Fatal(err)
	}
	c.tick()
	if _, err := f.EndShow(ctx, host, sh); err != nil {
		t.Fatal(err)
	}
	c.add(60 * time.Second)
	// A discarded recording and a follow-up visit create real person documents;
	// neither contributes to the final asked-or-voted total checked below.
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for uid, person := range map[string]*dbo4amastage.PersonDbo{"u_recorded_only": {Recordings: 1}, "u_follow_up_only": {FollowUpRevision: 1}} {
			if err := tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewPersonKey(sh, uid), person)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.CountUsage(ctx, sh); err != nil {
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
	k := dal4amastage.NewShowKey(sh)
	put(k, read[dbo4amastage.ShowDbo](t, db, k))
	k = dal4amastage.NewControlsKey(sh)
	put(k, read[dbo4amastage.ControlsDbo](t, db, k))
	k = dal4amastage.NewOpenKey(sh)
	put(k, read[dbo4amastage.OpenDbo](t, db, k))
	k = dal4amastage.NewPageKey(sh, 0)
	put(k, read[dbo4amastage.PageDbo](t, db, k))
	k = dal4amastage.NewStampKey(created.StampID)
	put(k, read[dbo4amastage.StampDbo](t, db, k))
	for _, q := range ids {
		k = dal4amastage.NewQuestionKey(sh, q)
		put(k, read[dbo4amastage.QuestionDbo](t, db, k))
	}
	for _, u := range users {
		k = dal4amastage.NewPersonKey(sh, u)
		put(k, read[dbo4amastage.PersonDbo](t, db, k))
	}
	for n := range 10 {
		k = dal4amastage.NewVoteCountKey(sh, n)
		tally := new(dbo4amastage.VoteCountDbo)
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
	var counted dbo4amastage.ShowDbo
	if err := json.Unmarshal([]byte(onEmulator[dal4amastage.NewShowKey(showOf("rq-emulator-scenario")).String()]), &counted); err != nil {
		t.Fatal(err)
	}
	want := dbo4amastage.ShowUsage{Questions: 104, Approved: 102, Votes: 4, CallIns: 0, Participants: 104}
	if counted.Usage == nil || *counted.Usage != want {
		t.Fatalf("usage on the emulator = %+v, want %+v", counted.Usage, want)
	}
}

// Two creates at once, by the owner and an admin through two facades (two
// server instances), for the last slot of a limit: on Firestore the space
// record both read and write serialises them, so one passes and the other
// is refused, and the counter moves once.
func TestCreateShow_LimitsHoldWhenTwoRace(t *testing.T) {
	ctx := context.Background()
	race := func(t *testing.T, db dal.DB, c *clock, want error) {
		t.Helper()
		admin := facade4amastage.Caller{UserID: "u_adm"}
		reqs := []facade4amastage.CreateShowRequest{createReq("rq-emulator-race-a"), createReq("rq-emulator-race-b")}
		callers := []facade4amastage.Caller{organiser, admin}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range 2 {
			f := newFacade(db, c, rand.Reader)
			wg.Go(func() { _, _, errs[i] = f.CreateShow(ctx, callers[i], reqs[i]) })
		}
		wg.Wait()
		ok, refused := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, want):
				refused++
			}
		}
		if ok != 1 || refused != 1 {
			t.Fatalf("results %v: want one success and one %v", errs, want)
		}
	}
	counter := func(t *testing.T, db dal.DB) dbo4amastage.ShowsCreated {
		t.Helper()
		return *read[dbo4amastage.SpaceDbo](t, db, dal4amastage.NewSpaceRecordKey("space1")).ShowsCreated
	}
	t.Run("the 20th not started", func(t *testing.T) {
		db := emulatorDB(t)
		c := start()
		f := newFacade(db, c, rand.Reader)
		for n := range 19 {
			c.tick()
			if _, _, err := f.CreateShow(ctx, organiser, createReq(fmt.Sprintf("rq-emulator-limit-%04d", n))); err != nil {
				t.Fatal(err)
			}
		}
		c.tick()
		race(t, db, c, facade4amastage.ErrNotStartedLimit)
		if got := counter(t, db); got.Count != 20 {
			t.Fatalf("counter = %+v, want 20", got)
		}
	})
	t.Run("the 50th of the day", func(t *testing.T) {
		db := emulatorDB(t)
		c := start()
		f := newFacade(db, c, rand.Reader)
		for n := range 49 {
			c.tick()
			p, _, err := f.CreateShow(ctx, organiser, createReq(fmt.Sprintf("rq-emulator-limit-%04d", n)))
			if err != nil {
				t.Fatal(err)
			}
			c.tick()
			if err := f.DeleteShow(ctx, organiser, facade4amastage.ShowRequest{SpaceID: p.SpaceID, ShowID: p.ID}); err != nil {
				t.Fatal(err)
			}
		}
		c.tick()
		race(t, db, c, facade4amastage.ErrPerDayLimit)
		if got := counter(t, db); got != (dbo4amastage.ShowsCreated{Day: "2026-11-20", Count: 50}) {
			t.Fatalf("counter = %+v, want 50 on 2026-11-20", got)
		}
	})
}

// showEntries is the calendar port written through the step's own
// transaction, at Calendarius's happening path (the record's ID is the
// show's), as the host's adapter does. It keeps only the slot: enough for a
// published show's moves on the emulator.
type showEntries struct{ facade4amastage.ShowEntryPort }

type showEntry struct {
	Title    string                       `json:"title" firestore:"title"`
	Schedule facade4amastage.ShowSchedule `json:"schedule" firestore:"schedule"`
	// Canceled is the cancel's reason (D5), once the entry is cancelled.
	Canceled string `json:"canceled,omitempty" firestore:"canceled,omitempty"`
}

func entryKey(show dal4amastage.ShowRef) *record.Key {
	ext := record.NewKeyWithParentAndID(coretypes.NewSpaceKey(show.SpaceID), "ext", "calendarius")
	return record.NewKeyWithParentAndID(ext, "happenings", show.ShowID)
}

func (showEntries) CreateShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, _ string, show dal4amastage.ShowRef, title string, s facade4amastage.ShowSchedule) error {
	return tx.Insert(ctx, record.NewRecordWithData(entryKey(show), &showEntry{Title: title, Schedule: s}))
}

// ShowEntryBrief reads the entry in the step's transaction, as the host's
// adapter must (Publish's read of E).
func (showEntries) ShowEntryBrief(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	e := new(showEntry)
	if err := tx.Get(ctx, record.NewRecordWithData(entryKey(show), e)); err != nil {
		if record.IsNotFound(err) {
			return nil, facade4amastage.ErrShowEntryNotFound
		}
		return nil, err
	}
	start, err := time.Parse("2006-01-02 15:04 -07:00", e.Schedule.Date+" "+e.Schedule.Time+" "+e.Schedule.UTCOffset)
	return &calendariusmodels.HappeningBrief{ID: show.ShowID, Title: e.Title, Start: start, DurationMinutes: e.Schedule.DurationMinutes, Canceled: e.Canceled != ""}, err
}

// CancelShowEntry cancels the entry with its reason in the step's
// transaction; a cancelled entry is left as it is (the organiser's cancel).
func (showEntries) CancelShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, _ string, show dal4amastage.ShowRef, reason string) error {
	e := new(showEntry)
	rec := record.NewRecordWithData(entryKey(show), e)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return facade4amastage.ErrShowEntryNotFound
		}
		return err
	}
	if e.Canceled != "" {
		return nil
	}
	e.Canceled = reason
	return tx.Set(ctx, rec)
}

// CancelShowEntryBySystem is AMAStage's own cancel (the sweep's no_start):
// the same write, with no person.
func (p showEntries) CancelShowEntryBySystem(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, reason string) error {
	return p.CancelShowEntry(ctx, tx, "", show, reason)
}

// DeleteShowEntry deletes the entry, if any (a plan's delete).
func (showEntries) DeleteShowEntry(ctx context.Context, tx dal.ReadwriteTransaction, _ string, show dal4amastage.ShowRef) error {
	if err := tx.Get(ctx, record.NewRecordWithData(entryKey(show), new(showEntry))); err != nil {
		if record.IsNotFound(err) {
			return facade4amastage.ErrShowEntryNotFound
		}
		return err
	}
	return tx.Delete(ctx, entryKey(show))
}

func (showEntries) UpdateShowEntrySchedule(ctx context.Context, tx dal.ReadwriteTransaction, _ string, show dal4amastage.ShowRef, s facade4amastage.ShowSchedule) error {
	e := new(showEntry)
	rec := record.NewRecordWithData(entryKey(show), e)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return facade4amastage.ErrShowEntryNotFound
		}
		return err
	}
	e.Schedule = s
	return tx.Set(ctx, rec)
}

// moves publishes a show dated 2026-11-25 (sweepAt a day later), moves its
// start twice through ChangeShowDate (moves.count and sweepAt by field path),
// changes only its length, and has a third start move refused. It returns the show and entry records' JSON.
func moves(t *testing.T, db dal.DB) map[string]string {
	t.Helper()
	ctx := context.Background()
	c := start()
	f := facade4amastage.NewFacade(db, facade4amastage.Options{Now: c.now, Random: seededReader(), Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{}})
	c.tick()
	slot := func(date, at string, minutes int) facade4amastage.ShowSchedule {
		return facade4amastage.ShowSchedule{Date: date, Time: at, TimeZone: "Europe/Dublin", UTCOffset: "+00:00", DurationMinutes: minutes}
	}
	sh, _ := publish(t, ctx, f, db, "rq-emulator-moves", slot("2026-11-25", "18:00", 60))
	move := func(s facade4amastage.ShowSchedule) facade4amastage.ShowDateRequest {
		return facade4amastage.ShowDateRequest{ShowRequest: facade4amastage.ShowRequest{SpaceID: sh.SpaceID, ShowID: sh.ShowID}, Schedule: s}
	}
	for _, r := range []facade4amastage.ShowDateRequest{move(slot("2026-11-26", "18:00", 60)), move(slot("2026-11-26", "18:00", 90)), move(slot("2026-11-27", "19:30", 90))} {
		c.tick()
		if _, err := f.ChangeShowDate(ctx, organiser, r); err != nil {
			t.Fatalf("move to %+v: %v", r.Schedule, err)
		}
	}
	c.tick()
	if _, err := f.ChangeShowDate(ctx, organiser, move(slot("2026-11-28", "18:00", 90))); !errors.Is(err, facade4amastage.ErrMovesLimit) {
		t.Fatalf("a third move: %v", err)
	}
	out := map[string]string{}
	for k, v := range map[*record.Key]any{dal4amastage.NewShowKey(sh): read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(sh)), entryKey(sh): read[showEntry](t, db, entryKey(sh))} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k.String()] = string(b)
	}
	return out
}

// A published show's moves write moves.count and sweepAt by field path; on
// the emulator they leave the same records as in memory, and the count holds.
func TestPublishedMovesMatchTheInMemoryDatabase(t *testing.T) {
	onEmulator, inMemory := moves(t, emulatorDB(t)), moves(t, memoryDB())
	for k, want := range inMemory {
		if got := onEmulator[k]; got != want {
			t.Errorf("%s differs:\nemulator  %s\nin memory %s", k, got, want)
		}
	}
	var s dbo4amastage.ShowDbo
	if err := json.Unmarshal([]byte(inMemory[dal4amastage.NewShowKey(showOf("rq-emulator-moves")).String()]), &s); err != nil {
		t.Fatal(err)
	}
	if s.Moves.Count != 2 || s.SweepAt == nil || !s.SweepAt.Equal(time.Date(2026, 11, 28, 19, 30, 0, 0, time.UTC)) {
		t.Fatalf("show after the moves: moves %+v, sweepAt %v", s.Moves, s.SweepAt)
	}
}

// freeTextShow runs a free text show end to end through the real steps only
// (Sheet 1c): create a plan (text and "small" by default), date it, publish
// it, then, by its code, submit a question, approve it, vote, present and
// finish it. End answers ErrShowNotStarted: no step takes a show live yet.
// It returns every record the run wrote, as JSON.
func freeTextShow(t *testing.T, db dal.DB) map[string]string {
	t.Helper()
	ctx := context.Background()
	c := start()
	f := newFacade(db, c, seededReader())
	if _, err := f.ResolveCode(ctx, "zzzzzz"); !errors.Is(err, facade4amastage.ErrShowNotFound) {
		t.Fatalf("an unknown code: %v", err)
	}
	c.tick()
	sh, s := publish(t, ctx, f, db, "rq-emulator-free-text", friday)
	if ref, err := f.ResolveCode(ctx, s.Code); err != nil || ref != sh {
		t.Fatalf("the published code resolves to %+v, %v", ref, err)
	}
	viewer := facade4amastage.Caller{UserID: "u_viewer"}
	c.tick()
	q, err := f.SubmitQuestionByCode(ctx, viewer, facade4amastage.SubmitByCodeRequest{Code: s.Code, RequestID: "rq-1", Text: "What mic do you use?", DisplayName: "Viewer"})
	if err != nil {
		t.Fatal(err)
	}
	byCode := facade4amastage.QuestionByCodeRequest{Code: s.Code, QuestionID: q.ID}
	steps := []func() error{
		func() error { _, err := f.ApproveQuestionByCode(ctx, organiser, byCode); return err },
		func() error {
			_, err := f.VoteByCode(ctx, facade4amastage.Caller{UserID: "u_voter"}, facade4amastage.VoteByCodeRequest{Code: s.Code, QuestionID: q.ID})
			return err
		},
		func() error { _, err := f.PresentQuestionByCode(ctx, organiser, byCode); return err },
		func() error { _, err := f.FinishQuestionByCode(ctx, organiser, byCode); return err },
	}
	for i, step := range steps {
		c.tick()
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	c.tick()
	if _, err := f.EndShowByCode(ctx, organiser, s.Code); !errors.Is(err, facade4amastage.ErrShowNotStarted) {
		t.Fatalf("End of a show not started: %v", err)
	}
	out := map[string]string{}
	put := func(key *record.Key, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		out[key.String()] = string(b)
	}
	put(dal4amastage.NewShowKey(sh), read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(sh)))
	put(dal4amastage.NewControlsKey(sh), read[dbo4amastage.ControlsDbo](t, db, dal4amastage.NewControlsKey(sh)))
	put(dal4amastage.NewOpenKey(sh), read[dbo4amastage.OpenDbo](t, db, dal4amastage.NewOpenKey(sh)))
	put(dal4amastage.NewStampKey(s.StampID), read[dbo4amastage.StampDbo](t, db, dal4amastage.NewStampKey(s.StampID)))
	put(dal4amastage.NewQuestionKey(sh, q.ID), read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(sh, q.ID)))
	put(entryKey(sh), read[showEntry](t, db, entryKey(sh)))
	return out
}

// The free text show end to end leaves the same records on the emulator as
// in memory, and is published as Sheet 1c says: scheduled, text, no charge,
// sweepAt the start + 24 h.
func TestFreeTextShowEndToEnd(t *testing.T) {
	onEmulator, inMemory := freeTextShow(t, emulatorDB(t)), freeTextShow(t, memoryDB())
	if len(inMemory) != 6 || len(onEmulator) != len(inMemory) {
		t.Fatalf("%d records on the emulator, %d in memory", len(onEmulator), len(inMemory))
	}
	for k, want := range inMemory {
		if got := onEmulator[k]; got != want {
			t.Errorf("%s differs:\nemulator  %s\nin memory %s", k, got, want)
		}
	}
	var s dbo4amastage.ShowDbo
	if err := json.Unmarshal([]byte(inMemory[dal4amastage.NewShowKey(showOf("rq-emulator-free-text")).String()]), &s); err != nil {
		t.Fatal(err)
	}
	if s.State != dbo4amastage.ShowStateScheduled || s.LevelKind() != dbo4amastage.LevelText || s.Charge != nil || s.Settings.Counters != 10 ||
		s.SweepAt == nil || !s.SweepAt.Equal(time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC)) || s.PublishedAt == nil {
		t.Fatalf("the published show: %+v", s)
	}
}

// cancelledShow runs the organiser's cancel of a free text show end to end
// through the real steps only (docs/slice8-plan.md): create, date, publish,
// a question submitted, approved and voted, then cancel; the public page
// reads cancelled with no counts, a new question is refused at once and a
// vote once T2's copy is refreshed. It returns every record the run wrote,
// as JSON.
func cancelledShow(t *testing.T, db dal.DB) map[string]string {
	t.Helper()
	ctx := context.Background()
	c := start()
	f := newFacade(db, c, seededReader())
	c.tick()
	sh, s := publish(t, ctx, f, db, "rq-emulator-cancel", friday)
	viewer := facade4amastage.Caller{UserID: "u_viewer"}
	c.tick()
	q, err := f.SubmitQuestionByCode(ctx, viewer, facade4amastage.SubmitByCodeRequest{Code: s.Code, RequestID: "rq-1", Text: "What mic do you use?", DisplayName: "Viewer"})
	if err != nil {
		t.Fatal(err)
	}
	c.tick()
	if _, err := f.ApproveQuestionByCode(ctx, organiser, facade4amastage.QuestionByCodeRequest{Code: s.Code, QuestionID: q.ID}); err != nil {
		t.Fatal(err)
	}
	c.tick()
	if _, err := f.VoteByCode(ctx, facade4amastage.Caller{UserID: "u_voter"}, facade4amastage.VoteByCodeRequest{Code: s.Code, QuestionID: q.ID}); err != nil {
		t.Fatal(err)
	}
	c.tick()
	cancelled, err := f.CancelShow(ctx, organiser, facade4amastage.ShowRequest{SpaceID: sh.SpaceID, ShowID: sh.ShowID})
	if err != nil || cancelled.State != dbo4amastage.ShowStateCancelled || cancelled.Start != nil {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	live, err := f.LiveByCode(ctx, s.Code)
	if err != nil || live.State != dbo4amastage.StampCancelled || len(live.Counts) != 0 || live.PollSeconds != 0 || live.Header.Title != "Studio Q&A" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	c.tick()
	if _, err := f.SubmitQuestionByCode(ctx, viewer, facade4amastage.SubmitByCodeRequest{Code: s.Code, RequestID: "rq-2", Text: "Still on?", DisplayName: "Viewer"}); !errors.Is(err, facade4amastage.ErrSubmissionsClosed) {
		t.Fatalf("a question after the cancel: %v", err)
	}
	c.tick() // within T2's 5 s: the cancel dropped this instance's copy
	if _, err := f.VoteByCode(ctx, viewer, facade4amastage.VoteByCodeRequest{Code: s.Code, QuestionID: q.ID}); !errors.Is(err, facade4amastage.ErrNotVotable) {
		t.Fatalf("a vote after the cancel: %v", err)
	}
	out := map[string]string{}
	put := func(key *record.Key, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		out[key.String()] = string(b)
	}
	put(dal4amastage.NewShowKey(sh), read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(sh)))
	put(dal4amastage.NewControlsKey(sh), read[dbo4amastage.ControlsDbo](t, db, dal4amastage.NewControlsKey(sh)))
	put(dal4amastage.NewOpenKey(sh), read[dbo4amastage.OpenDbo](t, db, dal4amastage.NewOpenKey(sh)))
	put(dal4amastage.NewStampKey(s.StampID), read[dbo4amastage.StampDbo](t, db, dal4amastage.NewStampKey(s.StampID)))
	put(dal4amastage.NewQuestionKey(sh, q.ID), read[dbo4amastage.QuestionDbo](t, db, dal4amastage.NewQuestionKey(sh, q.ID)))
	put(entryKey(sh), read[showEntry](t, db, entryKey(sh)))
	return out
}

// The organiser's cancel leaves the same records on the emulator as in
// memory: the show cancelled, submissions closed on the controls and the
// note, the list's version raised once, the entry cancelled with reason
// cancelled_before_live.
func TestCancelledShowEndToEnd(t *testing.T) {
	onEmulator, inMemory := cancelledShow(t, emulatorDB(t)), cancelledShow(t, memoryDB())
	if len(inMemory) != 6 || len(onEmulator) != len(inMemory) {
		t.Fatalf("%d records on the emulator, %d in memory", len(onEmulator), len(inMemory))
	}
	for k, want := range inMemory {
		if got := onEmulator[k]; got != want {
			t.Errorf("%s differs:\nemulator  %s\nin memory %s", k, got, want)
		}
	}
	sh := showOf("rq-emulator-cancel")
	var s dbo4amastage.ShowDbo
	var b dbo4amastage.StampDbo
	var e showEntry
	for v, key := range map[any]*record.Key{&s: dal4amastage.NewShowKey(sh), &e: entryKey(sh)} {
		if err := json.Unmarshal([]byte(inMemory[key.String()]), v); err != nil {
			t.Fatal(err)
		}
	}
	if err := json.Unmarshal([]byte(inMemory[dal4amastage.NewStampKey(s.StampID).String()]), &b); err != nil {
		t.Fatal(err)
	}
	if s.State != dbo4amastage.ShowStateCancelled || s.Charge != nil || s.Refund != nil || b.State != dbo4amastage.StampCancelled ||
		b.Submissions != dbo4amastage.SubmissionsClosed || b.V != 2 || e.Canceled != facade4amastage.CancelReasonCancelledBeforeLive {
		t.Fatalf("show %+v, stamp %+v, entry %+v", s, b, e)
	}
}

// dueShows runs the sweep's query (facade4amastage.DueShowsQuery, on the
// index kind + sweepAt) and answers the paths it returns, in order.
func dueShows(t *testing.T, db dal.DB, now time.Time) []string {
	t.Helper()
	var paths []string
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, facade4amastage.DueShowsQuery(now, 100, ""), tx)
		paths = paths[:0]
		for _, rec := range records {
			paths = append(paths, rec.Key().String())
		}
		return err
	}); err != nil {
		t.Fatalf("the due query: %v", err)
	}
	return paths
}

// nullSweepAt writes, through the real steps, a plan (sweepAt null from
// create), a cancelled show (Cancel clears it) and a published show (sweepAt
// = start + 24 h), plus a show of the shape a count leaves (ended, sweepAt
// null), and answers what the sweep's query returns at the published show's
// deadline and a second before it.
func nullSweepAt(t *testing.T, db dal.DB) (atDeadline, before []string) {
	t.Helper()
	ctx := context.Background()
	c := start()
	f := newFacade(db, c, seededReader())
	c.tick()
	if _, _, err := f.CreateShow(ctx, organiser, createReq("rq-emulator-null-plan")); err != nil {
		t.Fatal(err)
	}
	c.tick()
	cancelled, _ := publish(t, ctx, f, db, "rq-emulator-null-cancelled", friday)
	c.tick()
	if _, err := f.CancelShow(ctx, organiser, facade4amastage.ShowRequest{SpaceID: cancelled.SpaceID, ShowID: cancelled.ShowID}); err != nil {
		t.Fatal(err)
	}
	c.tick()
	_, s := publish(t, ctx, f, db, "rq-emulator-null-due", friday)
	counted := dal4amastage.ShowRef{SpaceID: "space2", ShowID: "counted"}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(counted),
			&dbo4amastage.ShowDbo{Kind: dbo4amastage.ShowKind, State: dbo4amastage.ShowStateEnded, Usage: &dbo4amastage.ShowUsage{}}))
	}); err != nil {
		t.Fatal(err)
	}
	return dueShows(t, db, *s.SweepAt), dueShows(t, db, s.SweepAt.Add(-time.Second))
}

// The sweep's query at the driver level (Sheet 1d, "Not verified"): kind =
// amastageShow and sweepAt <= now never returns a show whose sweepAt is null
// (a plan, a cancelled show, a counted show), on the emulator as in memory.
func TestDueShowsQuery_NeverReturnsNullSweepAt(t *testing.T) {
	// The emulator can execute an unindexed query. Verify the actual driver
	// query uses the group and field order declared in firebase/policy.json.
	now := time.Unix(1, 0)
	actual, ok := facade4amastage.DueShowsQuery(now, 1, "").(dal.StructuredQuery)
	if !ok {
		t.Fatal("the AMAStage sweep must be a structured Firestore query")
	}
	expected := dal.NewQueryBuilder(dal.From(dal.NewCollectionGroupRef("shows", ""))).
		WhereField("kind", dal.Equal, "amastageShow").
		WhereField("sweepAt", dal.LessOrEqual, now).
		OrderBy(dal.AscendingField("sweepAt"), dal.Ascending(dal.DocumentID())).
		SelectIntoRecord(func() record.Record { return nil })
	if !reflect.DeepEqual(actual.From().Base(), expected.From().Base()) ||
		!reflect.DeepEqual(actual.Where(), expected.Where()) ||
		!reflect.DeepEqual(actual.OrderBy(), expected.OrderBy()) {
		t.Fatalf("AMAStage sweep index contract changed: %v", actual)
	}
	due := dal4amastage.NewShowKey(showOf("rq-emulator-null-due")).String()
	for name, db := range map[string]dal.DB{"emulator": emulatorDB(t), "memory": memoryDB()} {
		atDeadline, before := nullSweepAt(t, db)
		if len(atDeadline) != 1 || atDeadline[0] != due || len(before) != 0 {
			t.Errorf("%s: at the deadline %v, a second before %v; want only %s", name, atDeadline, before, due)
		}
	}
}

// The sweep pages with Firestore's cursor, and shows that never leave the due
// set cannot starve the rest: 501 paid shows due at the same instant
// (skipped) fill all 5 pages of the first run, and each skipped show's
// sweepAt moves an hour on; the second run at the same time reaches the
// free show due after them and cancels it by the no-start rule, its entry
// cancelled with reason no_start.
func TestSweepShows_PagesPastSkippedShows(t *testing.T) {
	ctx := context.Background()
	db := emulatorDB(t)
	c := start()
	f := newFacade(db, c, seededReader())
	c.tick()
	sh, s := publish(t, ctx, f, db, "rq-emulator-sweep-paged", friday)
	paidDue := s.SweepAt.Add(-time.Hour)
	paid := func(i int) dal4amastage.ShowRef {
		return dal4amastage.ShowRef{SpaceID: "space3", ShowID: fmt.Sprintf("paid%03d", i)}
	}
	for from := 0; from < 501; from += 250 { // a transaction writes at most 500 records
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			for i := from; i < min(from+250, 501); i++ {
				if err := tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(paid(i)), &dbo4amastage.ShowDbo{
					Kind: dbo4amastage.ShowKind, State: dbo4amastage.ShowStateScheduled, SweepAt: &paidDue,
					Level: &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}})); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	c.t = *s.SweepAt
	first, err := f.SweepShows(ctx, c.t)
	if err != nil || first != (facade4amastage.SweepSummary{Skipped: 500}) {
		t.Fatalf("first run = %+v, %v", first, err)
	}
	second, err := f.SweepShows(ctx, c.t)
	if err != nil || second != (facade4amastage.SweepSummary{Cancelled: 1, Skipped: 1}) {
		t.Fatalf("second run = %+v, %v", second, err)
	}
	got := read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(sh))
	if got.State != dbo4amastage.ShowStateCancelled || got.SweepAt != nil || read[showEntry](t, db, entryKey(sh)).Canceled != facade4amastage.CancelReasonNoStart {
		t.Fatalf("show %+v", got)
	}
	for _, i := range []int{0, 499, 500} {
		if p := read[dbo4amastage.ShowDbo](t, db, dal4amastage.NewShowKey(paid(i))); p.SweepAt == nil || !p.SweepAt.Equal(c.t.Add(time.Hour)) || p.State != dbo4amastage.ShowStateScheduled {
			t.Fatalf("paid %d: %+v", i, p)
		}
	}
}
