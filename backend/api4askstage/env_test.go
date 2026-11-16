package api4askstage

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// Distinctive IDs, so a scan of every response can find any that leaks.
const (
	spaceID       = coretypes.SpaceID("spacezulu7q")
	seedRequestID = "rq-seed-show-00001"
)

// showID is the seeded show's ID, made from its create request (Sheet 1a,
// R1); its calendar entry would have the same ID (F11).
var (
	showID   = facade4askstage.ShowIDFor(spaceID, uidOwner, seedRequestID)
	testShow = dal4askstage.ShowRef{SpaceID: spaceID, ShowID: showID}
)

// Identities of the auth matrix, by user ID. Labels are neutral.
const (
	uidOutsider  = "uid-outsider-k2"
	uidMember    = "uid-member-m4"
	uidModerator = "uid-moderator-p6"
	uidHost      = "uid-host-r8"
	uidOwner     = "uid-owner-t1"
	uidAdmin     = "uid-admin-w2"
	uidViewerA   = "uid-viewer-a3"
	uidViewerB   = "uid-viewer-b5"
	uidAuthor    = "uid-author-f9" // the fixtures' author, in no identity of the matrix
)

var allUserIDs = []string{uidOutsider, uidMember, uidModerator, uidHost, uidOwner, uidAdmin, uidViewerA, uidViewerB, uidAuthor}

// Fixture texts: only the approved one is public; the waiting one is shown
// to staff (and to its author); the rejected and the hidden ones to nobody.
const (
	pendingText   = "Pending secret text?"
	rejectedText  = "Rejected secret text?"
	hiddenText    = "Hidden secret text?"
	approvedText  = "Approved public text?"
	withdrawnText = "Withdrawn secret text?"
)

// fixtures are the IDs of one question in each state, by another author.
type fixtures struct{ pending, rejected, withdrawn, hidden, approved string }

// populate adds the fixtures: a waiting, a rejected, a withdrawn, a hidden
// and an approved question of uidAuthor.
func (e *env) populate() fixtures {
	e.t.Helper()
	var fx fixtures
	fx.rejected = e.submit(uidAuthor, "fx-r", rejectedText)
	e.command(PathRejectQuestion, uidModerator, fx.rejected)
	fx.withdrawn = e.submit(uidAuthor, "fx-w", withdrawnText)
	e.command(PathWithdrawQuestion, uidAuthor, fx.withdrawn)
	fx.hidden = e.submit(uidAuthor, "fx-h", hiddenText)
	e.command(PathApproveQuestion, uidModerator, fx.hidden)
	e.command(PathHideQuestion, uidModerator, fx.hidden)
	fx.approved = e.submit(uidAuthor, "fx-a", approvedText)
	e.command(PathApproveQuestion, uidModerator, fx.approved)
	fx.pending = e.submit(uidAuthor, "fx-p", pendingText)
	return fx
}

// boardRev is the controls revision the staff board shows now.
func (e *env) boardRev() string {
	e.t.Helper()
	return jsonField(e.t, e.must(http.MethodGet, e.path(PathHostBoard), uidHost, "").Body.Bytes(), "rev")
}

// submissionsBody asks for state from the revision the board shows now.
func (e *env) submissionsBody(state string) string {
	return `{"code":"` + e.code + `","rev":` + e.boardRev() + `,"submissions":"` + state + `"}`
}

// token is the bearer token the fake verifier maps to uid.
func token(uid string) string { return "tok." + uid }

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }
func (c *clock) tick()          { c.t = c.t.Add(1100 * time.Millisecond) }

type participantRoles map[string][]string

func (r participantRoles) ParticipantRoles(_ context.Context, s coretypes.SpaceID, h, uid string) ([]string, error) {
	if s != spaceID || h != showID {
		return nil, nil
	}
	return r[uid], nil
}

type spaceRoles map[string][]string

func (r spaceRoles) SpaceRoles(_ context.Context, uid string, s coretypes.SpaceID) ([]string, error) {
	if s != spaceID {
		return nil, nil
	}
	return r[uid], nil
}

// calendar stands in for the host's Calendarius ports. The seeded show is
// dated at seeded through the port and published; its brief keeps that
// start with the entry's title of slices 1–4, so their goldens are unchanged.
// Every other show's entry is the one the dating routes keep through the
// ShowEntryPort. This HTTP-level fake keeps the port's
// answers (same ID, one create, missing entries) in a map; the facade's
// tests cover the transaction with a fake inside the database.
type calendar struct {
	seeded  time.Time
	mu      sync.Mutex
	entries map[string]facade4askstage.ShowSchedule
	titles  map[string]string
	// canceled holds each cancelled entry's reason.
	canceled map[string]string
	fail     error // every port operation answers it, when set
}

func newCalendar(seeded time.Time) *calendar {
	return &calendar{seeded: seeded, entries: map[string]facade4askstage.ShowSchedule{}, titles: map[string]string{}, canceled: map[string]string{}}
}

func (c *calendar) HappeningBrief(_ context.Context, _ coretypes.SpaceID, id string) (*calendariusmodels.HappeningBrief, error) {
	if id == showID {
		return &calendariusmodels.HappeningBrief{ID: showID, Title: "The calendar entry's title", Start: c.seeded, DurationMinutes: seededSlot.DurationMinutes}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.entries[id]
	if !ok {
		return nil, nil
	}
	start, err := time.Parse("2006-01-02 15:04 -07:00", s.Date+" "+s.Time+" "+s.UTCOffset)
	return &calendariusmodels.HappeningBrief{ID: id, Title: c.titles[id], Start: start, DurationMinutes: s.DurationMinutes, Canceled: c.canceled[id] != ""}, err
}

// change runs op on show's entry; must says whether it must exist (true) or
// must not (false). An entry the op would leave is checked as the real
// adapter checks it (the contract's EventHappeningSpec.Validate).
func (c *calendar) change(show dal4askstage.ShowRef, must bool, title *string, s *facade4askstage.ShowSchedule, op func()) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		return c.fail
	}
	if _, ok := c.entries[show.ShowID]; ok != must {
		if must {
			return facade4askstage.ErrShowEntryNotFound
		}
		return facade4askstage.ErrShowEntryExists
	}
	if title != nil || s != nil {
		t, slot := c.titles[show.ShowID], c.entries[show.ShowID]
		if title != nil {
			t = *title
		}
		if s != nil {
			slot = *s
		}
		spec := calendariusmodels.EventHappeningSpec{Title: t, Date: slot.Date, Time: slot.Time, TimeZone: slot.TimeZone, UTCOffset: slot.UTCOffset, DurationMinutes: slot.DurationMinutes}
		if err := spec.Validate(); err != nil {
			return err
		}
	}
	op()
	return nil
}

func (c *calendar) ShowEntryBrief(_ context.Context, _ dal.ReadwriteTransaction, show dal4askstage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		return nil, c.fail
	}
	s, ok := c.entries[show.ShowID]
	if !ok {
		return nil, facade4askstage.ErrShowEntryNotFound
	}
	start, err := time.Parse("2006-01-02 15:04 -07:00", s.Date+" "+s.Time+" "+s.UTCOffset)
	return &calendariusmodels.HappeningBrief{ID: show.ShowID, Title: c.titles[show.ShowID], Start: start, DurationMinutes: s.DurationMinutes, Canceled: c.canceled[show.ShowID] != ""}, err
}

func (c *calendar) CreateShowEntry(_ context.Context, _ dal.ReadwriteTransaction, _ string, show dal4askstage.ShowRef, title string, s facade4askstage.ShowSchedule) error {
	return c.change(show, false, &title, &s, func() { c.entries[show.ShowID], c.titles[show.ShowID] = s, title })
}

func (c *calendar) UpdateShowEntrySchedule(_ context.Context, _ dal.ReadwriteTransaction, _ string, show dal4askstage.ShowRef, s facade4askstage.ShowSchedule) error {
	return c.change(show, true, nil, &s, func() { c.entries[show.ShowID] = s })
}

func (c *calendar) UpdateShowEntryTitle(_ context.Context, _ dal.ReadwriteTransaction, _ string, show dal4askstage.ShowRef, title string) error {
	return c.change(show, true, &title, nil, func() { c.titles[show.ShowID] = title })
}

func (c *calendar) DeleteShowEntry(_ context.Context, _ dal.ReadwriteTransaction, _ string, show dal4askstage.ShowRef) error {
	return c.change(show, true, nil, nil, func() { delete(c.entries, show.ShowID) })
}

// CancelShowEntry marks the entry cancelled with its reason (D5); only the
// organiser's reason is accepted, and a cancelled entry is left as it is.
func (c *calendar) CancelShowEntry(_ context.Context, _ dal.ReadwriteTransaction, _ string, show dal4askstage.ShowRef, reason string) error {
	if reason != facade4askstage.CancelReasonCancelledBeforeLive {
		return errors.New("not the organiser's cancel reason: " + reason)
	}
	return c.change(show, true, nil, nil, func() { c.canceled[show.ShowID] = reason })
}

func (c *calendar) CancelShowEntryBySystem(context.Context, dal.ReadwriteTransaction, dal4askstage.ShowRef, string) error {
	panic("no built step cancels a show entry")
}

type env struct {
	t     *testing.T
	db    dal.DB
	clock *clock
	api   *API
	code  string
	stamp string
	// cal is the API's calendar ports.
	cal *calendar
	// noTick sends the next requests without moving the clock (a replay
	// within the second).
	noTick bool
}

var start = time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)

func options(c *clock, seed uint64) facade4askstage.Options {
	cal := newCalendar(start.Add(2 * time.Hour))
	var key [32]byte
	key[0] = byte(seed)
	return facade4askstage.Options{
		Now:         c.now,
		Random:      rand.NewChaCha8(key),
		Roles:       participantRoles{uidModerator: {facade4askstage.ParticipantRoleModerator}, uidHost: {facade4askstage.ParticipantRoleHost}},
		Happenings:  cal,
		ShowEntries: cal,
		SpaceRoles:  spaceRoles{uidOwner: {facade4askstage.SpaceRoleOwner}, uidAdmin: {facade4askstage.SpaceRoleAdmin}, uidModerator: {facade4askstage.SpaceRoleContributor}, uidMember: {facade4askstage.SpaceRoleContributor}},
	}
}

// seededSlot is the seeded show's date: start + 2 h, as its brief says.
var seededSlot = facade4askstage.ShowSchedule{Date: "2026-11-20", Time: "20:00", TimeZone: "Europe/Dublin", UTCOffset: "+00:00", DurationMinutes: 60}

// newEnv makes a database with one scheduled show (10 tallies, listen mode,
// titled "Studio questions"), created by its Space owner, dated and
// published through the real steps, and the API over it. The clock, the
// random bytes and so the code, the stamp ID and every question ID are fixed.
func newEnv(t *testing.T) *env {
	t.Helper()
	useFakeVerifier(t)
	e := &env{t: t, db: sneatcoretesting.NewMemoryDB(), clock: &clock{t: start}}
	o := options(e.clock, 2)
	e.cal = o.ShowEntries.(*calendar)
	seedOptions := options(e.clock, 1)
	seedOptions.ShowEntries, seedOptions.Happenings = e.cal, e.cal
	seed := facade4askstage.NewFacade(e.db, seedOptions)
	ctx, owner := context.Background(), facade4askstage.Caller{UserID: uidOwner}
	if _, _, err := seed.CreateShow(ctx, owner, facade4askstage.CreateShowRequest{SpaceID: spaceID, RequestID: seedRequestID, Title: "Studio questions",
		Description: "Home studios: microphones, rooms and cables.", CallerSeconds: 120}); err != nil {
		t.Fatal(err)
	}
	ref := facade4askstage.ShowRequest{SpaceID: spaceID, ShowID: showID}
	if _, err := seed.SetShowDate(ctx, owner, facade4askstage.ShowDateRequest{ShowRequest: ref, Schedule: seededSlot}); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.PublishShow(ctx, owner, ref); err != nil {
		t.Fatal(err)
	}
	show := new(dbo4askstage.ShowDbo)
	if err := e.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewShowKey(testShow), show))
	}); err != nil {
		t.Fatal(err)
	}
	e.code, e.stamp = show.Code, show.StampID
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	return e
}

// useFakeVerifier stands in for the host's token verifier: a known bearer
// token is its user, a missing one is anonymous, any other is refused.
func useFakeVerifier(t *testing.T) {
	t.Helper()
	before := apicore.GetAuthTokenFromHttpRequest
	t.Cleanup(func() { apicore.GetAuthTokenFromHttpRequest = before })
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, required bool) (*sneatauth.Token, error) {
		h := r.Header.Get("Authorization")
		if h == "" {
			if required {
				return nil, errors.New("no token")
			}
			return nil, nil
		}
		uid, ok := strings.CutPrefix(strings.TrimPrefix(h, "Bearer "), "tok.")
		if !ok {
			return nil, errors.New("invalid token")
		}
		return &sneatauth.Token{UID: uid}, nil
	}
}

// do sends one request as uid ("" for anonymous). The clock moves past the
// one-a-second limit first, unless noTick is set.
func (e *env) do(method, path, uid, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	if !e.noTick {
		e.clock.tick()
	}
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, RoutePrefix+path, nil)
	} else {
		r = httptest.NewRequest(method, RoutePrefix+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	if uid != "" {
		r.Header.Set("Authorization", "Bearer "+token(uid))
	}
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, r)
	return w
}

// must sends a request that must answer 200.
func (e *env) must(method, path, uid, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	w := e.do(method, path, uid, body)
	if w.Code != http.StatusOK {
		e.t.Fatalf("%s %s as %q: %d %s", method, path, uid, w.Code, w.Body)
	}
	return w
}

func (e *env) path(p string) string { return strings.ReplaceAll(p, "{code}", e.code) }

// update writes fields of a stored record directly, for states no built step
// reaches (going live is not designed, U9).
func (e *env) update(key *record.Key, updates ...update.Update) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, key, updates)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// goLive sets the show and its stamp live.
func (e *env) goLive() {
	e.t.Helper()
	e.update(dal4askstage.NewShowKey(testShow), update.ByFieldName(dbo4askstage.FieldState, dbo4askstage.ShowStateLive))
	e.update(dal4askstage.NewStampKey(e.stamp), update.ByFieldName(dbo4askstage.FieldState, dbo4askstage.StampLive))
}

// submit asks a question as uid and returns its ID.
func (e *env) submit(uid, requestID, text string) string {
	e.t.Helper()
	w := e.must(http.MethodPost, PathSubmitQuestion, uid, `{"code":"`+e.code+`","requestID":"`+requestID+`","text":"`+text+`","displayName":"Viewer `+requestID+`"}`)
	return jsonField(e.t, w.Body.Bytes(), "id")
}

// command runs a question command as uid and returns the status.
func (e *env) command(path, uid, q string) string {
	e.t.Helper()
	w := e.must(http.MethodPost, path, uid, e.questionBody(q))
	return jsonField(e.t, w.Body.Bytes(), "status")
}

func (e *env) questionBody(q string) string {
	return `{"code":"` + e.code + `","questionID":"` + q + `","requestID":"rq-1"}`
}

// approved submits and approves a question as viewer A.
func (e *env) approved(requestID string) string {
	e.t.Helper()
	q := e.submit(uidViewerA, requestID, "Question "+requestID+"?")
	if s := e.command(PathApproveQuestion, uidModerator, q); s != dbo4askstage.QuestionApproved {
		e.t.Fatalf("approve: %s", s)
	}
	return q
}

// countUsage runs the count after End, once its 60 s have passed.
func (e *env) countUsage() {
	e.t.Helper()
	e.clock.t = e.clock.t.Add(61 * time.Second)
	f := facade4askstage.NewFacade(e.db, options(e.clock, 3))
	if _, err := f.CountUsage(context.Background(), testShow); err != nil {
		e.t.Fatal(err)
	}
}
