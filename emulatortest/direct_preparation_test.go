//go:build emulator && directcharge_preparation

package emulatortest

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo2firestore"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/api4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/purchase4qnastage"
	"github.com/sneat-co/paymentus/backend/directcharge"
	"github.com/sneat-co/paymentus/backend/directcharge/dcport"
	"github.com/sneat-co/paymentus/backend/directcharge/dcstripe"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/security"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const prepProject = "demo-qnastage-direct-prepare"
const prepSpace coretypes.SpaceID = "testqnastage"
const prepUser = "local-organizer"
const prepBearer = "qnastage-local-organizer-test"
const prepSessionID = "cs_test_localRehearsal"
const prepCheckoutURL = "https://checkout.stripe.com/c/pay/" + prepSessionID
const prepSuccessURL = "https://qnastage.test/purchases?singleShowCheckout=success"
const prepCancelURL = "https://qnastage.test/purchases?singleShowCheckout=cancel"

// These are LOCAL TEST versions of the approved commercial rules, not final
// organizer legal terms. Sources are immutable Backstage records: Sheet B and
// decision 6 at 3ecb874eb2f4d8bf9b43f142416d32d6accd5ded.
func prepTerms() f.SingleShowCheckoutTerms {
	const source = "https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/qnastage/STORAGE_SHEETS.md"
	return f.SingleShowCheckoutTerms{
		Version: "test-show-terms-3ecb874e", RefundTerms: "test-show-refunds-3ecb874e",
		Text:       "LOCAL TEST REHEARSAL: no live purchase. One individual QnAStage.tv video show is charged once at the displayed fixed EUR price and audience level. The charge belongs to this show and its original payer. These TEST commercial terms come from approved Sheet B and decision 6; final organizer legal terms are not available.",
		RefundText: "LOCAL TEST REHEARSAL: the full original show charge is returned when the show is not delivered, cancelled before going live, does not start within 24 hours of its scheduled start, its calendar entry is deleted, or payment arrives after cancellation or the no-start deadline. A full refund cancels or ends the show; a partial refund leaves it. Paymentus owns refund execution. These are the approved decision 6 and Sheet B commercial rules.",
		TermsURL:   source + "#sheet-b--the-show-record-and-the-charge", RefundTermsURL: source + "#individual-show-charges",
	}
}

// Each selected physical test owns its fresh process, port, logs and clients.
// Missing explicitly requested tools fail; no ambient database is contacted.
func prepEmulator(t *testing.T) func() *firestore.Client {
	t.Helper()
	java, jar := os.Getenv("PAYMENTUS_EMULATOR_JAVA"), os.Getenv("PAYMENTUS_FIRESTORE_EMULATOR_JAR")
	if java == "" || jar == "" {
		t.Fatal("set PAYMENTUS_EMULATOR_JAVA and PAYMENTUS_FIRESTORE_EMULATOR_JAR for this explicit physical rehearsal")
	}
	java, err := exec.LookPath(java)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(jar)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("declared emulator jar: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()
	_, port, _ := net.SplitHostPort(addr)
	logPath := filepath.Join(t.TempDir(), "firestore.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(java, "-jar", jar, "--host", "127.0.0.1", "--port", port, "--project_id", prepProject)
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		_ = log.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = log.Close() })
	deadline := time.Now().Add(30 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if e == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			raw, _ := os.ReadFile(logPath)
			t.Fatalf("owned emulator startup: %v\n%s", e, raw)
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Setenv("FIRESTORE_EMULATOR_HOST", addr)
	return func() *firestore.Client {
		client, e := firestore.NewClient(context.Background(), prepProject, option.WithEndpoint(addr), option.WithoutAuthentication(), option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = client.Close() })
		return client
	}
}

type prepTime struct {
	mu sync.Mutex
	at time.Time
}

func (c *prepTime) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *prepTime) tick()          { c.mu.Lock(); c.at = c.at.Add(2 * time.Second); c.mu.Unlock() }

// This host adapter delegates to the existing native reciprocal Space/user
// owner/admin authority. It supplies the real owning transaction, not a role map.
type prepMembers struct{ db dal.DB }

func (a prepMembers) ReadRoomMemberAccess(ctx context.Context, tx dal.ReadSession, show dal4qnastage.ShowRef, uid string) (f.RoomMemberAccess, error) {
	_, user, err := dal4spaceus.ReadSpaceManagerInSession(ctx, tx, show.SpaceID, uid)
	if err != nil {
		return f.RoomMemberAccess{}, f.ErrShowNotFound
	}
	brief := user.Data.GetUserSpaceInfoByID(show.SpaceID)
	return f.RoomMemberAccess{Member: true, ContactID: brief.UserContactID, Owner: brief.HasRole("owner"), Admin: brief.HasRole("admin")}, nil
}
func (a prepMembers) SpaceRoles(ctx context.Context, uid string, space coretypes.SpaceID) (roles []string, err error) {
	err = a.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		_, user, e := dal4spaceus.ReadSpaceManagerInSession(ctx, tx, space, uid)
		if e != nil {
			return f.ErrShowNotFound
		}
		roles = append([]string(nil), user.Data.GetUserSpaceInfoByID(space).Roles...)
		return nil
	})
	return
}

// The calendar is physically read through the supplied session. Rehearsal setup
// seeds its approved native location; unrelated mutation APIs fail closed.
type prepCalendar struct{ db dal.DB }

func prepEntryKey(show dal4qnastage.ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(coretypes.NewSpaceKey(show.SpaceID), "ext", "calendarius"), "happenings", show.ShowID)
}
func (a prepCalendar) ShowEntryBrief(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (*calendariusmodels.HappeningBrief, error) {
	b := new(calendariusmodels.HappeningBrief)
	err := tx.Get(ctx, record.NewRecordWithData(prepEntryKey(show), b))
	if record.IsNotFound(err) {
		return nil, f.ErrShowEntryNotFound
	}
	return b, err
}
func (a prepCalendar) HappeningBrief(ctx context.Context, space coretypes.SpaceID, id string) (out *calendariusmodels.HappeningBrief, err error) {
	err = a.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		out, err = a.ShowEntryBrief(ctx, tx, dal4qnastage.ShowRef{SpaceID: space, ShowID: id})
		return err
	})
	return
}
func (prepCalendar) CreateShowEntry(context.Context, dal.ReadwriteTransaction, string, dal4qnastage.ShowRef, string, f.ShowSchedule) error {
	return f.ErrCalendarUnavailable
}
func (prepCalendar) UpdateShowEntrySchedule(context.Context, dal.ReadwriteTransaction, string, dal4qnastage.ShowRef, f.ShowSchedule) error {
	return f.ErrCalendarUnavailable
}
func (prepCalendar) UpdateShowEntryTitle(context.Context, dal.ReadwriteTransaction, string, dal4qnastage.ShowRef, string) error {
	return f.ErrCalendarUnavailable
}
func (prepCalendar) DeleteShowEntry(context.Context, dal.ReadwriteTransaction, string, dal4qnastage.ShowRef) error {
	return f.ErrCalendarUnavailable
}
func (prepCalendar) CancelShowEntry(context.Context, dal.ReadwriteTransaction, string, dal4qnastage.ShowRef, string) error {
	return f.ErrCalendarUnavailable
}
func (prepCalendar) CancelShowEntryBySystem(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef, string) error {
	return f.ErrCalendarUnavailable
}

type prepWire struct {
	mu     sync.Mutex
	calls  int
	object map[string]any
	before func()
	server *httptest.Server
}

func newPrepWire(t *testing.T) *prepWire {
	w := new(prepWire)
	w.server = httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/checkout/sessions" {
			http.Error(out, "unexpected provider request", 500)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(out, "invalid form", 400)
			return
		}
		if user, _, _ := r.BasicAuth(); user != "sk_test_local_rehearsal" || r.Header.Get("Idempotency-Key") == "" {
			http.Error(out, "missing TEST binding", 400)
			return
		}
		if r.PostForm.Get("success_url") != prepSuccessURL || r.PostForm.Get("cancel_url") != prepCancelURL {
			t.Error("provider received a return URL outside the fixed same-origin TEST purchases paths")
			http.Error(out, "wrong TEST return URLs", http.StatusBadRequest)
			return
		}
		metadata := map[string]string{}
		for key, vals := range r.PostForm {
			if strings.HasPrefix(key, "metadata[") && strings.HasSuffix(key, "]") {
				metadata[strings.TrimSuffix(strings.TrimPrefix(key, "metadata["), "]")] = vals[0]
			}
		}
		expires, _ := strconv.ParseInt(r.PostForm.Get("expires_at"), 10, 64)
		amount, _ := strconv.ParseInt(r.PostForm.Get("line_items[0][price_data][unit_amount]"), 10, 64)
		w.mu.Lock()
		w.calls++
		before := w.before
		w.before = nil
		w.object = map[string]any{"id": prepSessionID, "object": "checkout.session", "url": prepCheckoutURL, "status": "open", "payment_status": "unpaid", "payment_intent": nil, "expires_at": expires, "currency": "eur", "mode": "payment", "amount_total": amount, "livemode": false, "metadata": metadata}
		obj := w.object
		w.mu.Unlock()
		if before != nil {
			before()
		}
		out.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(out).Encode(obj)
	}))
	t.Cleanup(w.server.Close)
	return w
}
func (w *prepWire) count() int { w.mu.Lock(); defer w.mu.Unlock(); return w.calls }

var errPrepCommitReplyLost = errors.New("physical native preparation commit reply lost")
var errPrepCommitAborted = errors.New("physical native preparation commit aborted")

type prepObservedDB struct {
	dal.DB
	mu          sync.Mutex
	client      *firestore.Client
	charge      string
	loseReply   bool
	prepared    bool
	abortCommit bool
}

type prepObservedTx struct {
	dal.ReadwriteTransaction
	charge      string
	wroteCharge bool
}

func (tx *prepObservedTx) Set(ctx context.Context, rec record.Record) error {
	if strings.Contains(rec.Key().String(), tx.charge) {
		tx.wroteCharge = true
	}
	return tx.ReadwriteTransaction.Set(ctx, rec)
}

func (d *prepObservedDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, opts ...dal.TransactionOption) error {
	err := d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		observed := &prepObservedTx{ReadwriteTransaction: tx, charge: d.charge}
		if err := work(ctx, observed); err != nil {
			return err
		}
		if d.abortCommit && d.charge != "" && observed.wroteCharge {
			return errPrepCommitAborted
		}
		return nil
	}, opts...)
	if err != nil || d.charge == "" {
		return err
	}
	snap, e := d.client.Doc("ext/paymentus/directCharges/" + d.charge).Get(ctx)
	if e == nil && snap.Data()["state"] == "lapsed" {
		d.mu.Lock()
		d.prepared = true
		if d.loseReply {
			d.loseReply = false
			d.mu.Unlock()
			return errPrepCommitReplyLost
		}
		d.mu.Unlock()
	}
	return err
}

type prepFixture struct {
	t         *testing.T
	client    *firestore.Client
	newClient func() *firestore.Client
	db        *prepObservedDB
	clock     *prepTime
	wire      *prepWire
	api       *api4qnastage.API
	options   f.Options
	show      dal4qnastage.ShowRef
	code      string
	charge    string
}

func prepVerify(t *testing.T) {
	before := apicore.GetAuthTokenFromHttpRequest
	t.Cleanup(func() { apicore.GetAuthTokenFromHttpRequest = before })
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, required bool) (*sneatauth.Token, error) {
		switch r.Header.Get("Authorization") {
		case "Bearer " + prepBearer:
			return &sneatauth.Token{UID: prepUser}, nil
		case "Bearer qnastage-local-admin-test":
			return &sneatauth.Token{UID: "local-admin"}, nil
		case "Bearer local-outsider":
			return &sneatauth.Token{UID: "local-outsider"}, nil
		default:
			return nil, errors.New("synthetic local fixture identity required")
		}
	}
}
func newPrepFixture(t *testing.T) *prepFixture {
	t.Helper()
	prepVerify(t)
	newClient := prepEmulator(t)
	client := newClient()
	db := dalgo2firestore.NewDatabase(prepProject, client)
	x := &prepFixture{t: t, client: client, newClient: newClient, db: &prepObservedDB{DB: db, client: client}, clock: &prepTime{at: time.Date(2026, 11, 25, 12, 0, 0, 123456789, time.UTC)}, wire: newPrepWire(t)}
	x.seedMembers()
	x.configure()
	body := map[string]any{"spaceID": prepSpace, "requestID": "local-direct-prepare-show-0001", "title": "Local TEST organizer show", "settings": map[string]any{"callerSeconds": 120}, "level": map[string]string{"kind": "video"}, "channel": map[string]string{"platform": "youtube", "handle": "@local-fixture"}}
	reply := x.call("create_show", prepBearer, body)
	if reply.Code != http.StatusCreated {
		t.Fatalf("fixture create: %d %s", reply.Code, reply.Body)
	}
	var made struct{ Show struct{ ID, Code string } }
	if err := json.Unmarshal(reply.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	x.show = dal4qnastage.ShowRef{SpaceID: prepSpace, ShowID: made.Show.ID}
	x.code = made.Show.Code
	x.charge = directcharge.ChargeID(dcport.Test, f.SingleShowChargeConsumer, "show:"+string(prepSpace)+":"+x.show.ShowID+":pay")
	x.db.charge = x.charge
	show := x.readShow()
	subs := int64(250)
	show.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Band: "Up to 999", Source: "read", Subscribers: &subs, ReadAt: x.clock.now()}
	entry := &calendariusmodels.HappeningBrief{ID: x.show.ShowID, Title: show.Title, Start: x.clock.now().Add(2 * time.Hour), DurationMinutes: 60}
	if err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(x.show), show)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(prepEntryKey(x.show), entry))
	}); err != nil {
		t.Fatal(err)
	}
	return x
}
func (x *prepFixture) seedMembers() {
	space := dbo4spaceus.NewSpaceEntry(prepSpace)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "Local TEST QnAStage"
	space.Data.Status = dbmodels.StatusActive
	space.Data.Modules = []string{"qnastage"}
	space.Data.UserIDs = []string{prepUser, "local-admin"}
	space.Data.CreatedAt = x.clock.now()
	space.Data.CreatedBy = prepUser
	space.Data.UpdatedAt = x.clock.now()
	space.Data.UpdatedBy = prepUser
	space.Data.Version = 1
	err := x.db.DB.RunReadwriteTransaction(x.t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, space.Record); err != nil {
			return err
		}
		for _, id := range []string{prepUser, "local-admin"} {
			u := dbo4userus.NewUserEntry(id)
			u.Data.Type = briefs4contactus.ContactTypePerson
			u.Data.Status = dbmodels.StatusActive
			u.Data.Names = &person.NameFields{FirstName: "Local TEST"}
			u.Data.Gender = "unknown"
			u.Data.AgeGroup = "unknown"
			u.Data.CountryID = with.UnknownCountryID
			u.Data.CreatedAt = x.clock.now()
			u.Data.CreatedBy = id
			u.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "local-test", RemoteAddr: "127.0.0.1"}}
			role := "owner"
			if id == "local-admin" {
				role = "admin"
			}
			u.Data.SetSpaceBrief(prepSpace, &dbo4userus.UserSpaceBrief{SpaceBrief: space.Data.SpaceBrief, UserContactID: id + "-contact", Roles: []string{role}})
			if err := tx.Set(ctx, u.Record); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		x.t.Fatal(err)
	}
}
func prepLoopback(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("TEST provider dial is not loopback")
	}
	return (&net.Dialer{}).DialContext(ctx, network, addr)
}
func (x *prepFixture) configure() {
	provider, err := dcstripe.New(dcstripe.Config{Mode: dcport.Test, SecretKey: dcstripe.NewSecret("sk_test_local_rehearsal"), APIBase: x.wire.server.URL, Now: x.clock.now, Dial: prepLoopback})
	if err != nil {
		x.t.Fatal(err)
	}
	reg := directcharge.Registration{Tag: f.SingleShowChargeConsumer, DisplayName: "QnAStage.tv local TEST show", TaxCode: "txcd_10000000", SuccessURL: "https://qnastage.test/purchases?singleShowCheckout=success", CancelURL: "https://qnastage.test/purchases?singleShowCheckout=cancel", Currency: "EUR", MaxAmount: 6900, CheckoutLife: time.Hour, Modes: []dcport.Mode{dcport.Test}, Handler: prepUnusedFeedback{}}
	service, err := directcharge.New(directcharge.Config{DB: prepProject + "/(default)", Registrations: []directcharge.Registration{reg}, Providers: map[dcport.Mode]dcport.Provider{dcport.Test: provider}, Store: directcharge.DalgoStore{DB: x.db}, Now: x.clock.now})
	if err != nil {
		x.t.Fatal(err)
	}
	consumer, err := service.Handle(f.SingleShowChargeConsumer)
	if err != nil {
		x.t.Fatal(err)
	}
	member := prepMembers{db: x.db}
	calendar := prepCalendar{db: x.db}
	x.options = f.Options{Now: x.clock.now, SpaceRoles: member, RoomMemberAccess: member, ShowEntries: calendar, Happenings: calendar, SingleShowAudience: purchase4qnastage.RecordedShowEvidence{Now: x.clock.now, MaxAudienceAge: time.Hour}, SingleShowCheckout: &f.SingleShowCheckoutConfig{Preparation: consumer, TaxCode: reg.TaxCode, Terms: prepTerms()}}
	x.api = api4qnastage.New(func(context.Context) (dal.DB, error) { return x.db, nil }, x.options)
}

type prepUnusedFeedback struct{}

func (prepUnusedFeedback) HandleDirectChargeEvent(context.Context, directcharge.FeedbackEvent) (string, error) {
	return "", errors.New("no feedback task belongs to preparation rehearsal")
}
func (x *prepFixture) call(path, bearer string, body any) *httptest.ResponseRecorder {
	x.t.Helper()
	x.clock.tick()
	raw, err := json.Marshal(body)
	if err != nil {
		x.t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, api4qnastage.RoutePrefix+path, strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	x.api.ServeHTTP(w, r)
	return w
}
func (x *prepFixture) readShow() *dbo4qnastage.ShowDbo {
	x.t.Helper()
	out := new(dbo4qnastage.ShowDbo)
	if err := x.db.DB.RunReadonlyTransaction(x.t.Context(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(x.show), out))
	}); err != nil {
		x.t.Fatal(err)
	}
	return out
}
func (x *prepFixture) chargeRecord() *directcharge.Record {
	x.t.Helper()
	out, err := (directcharge.DalgoStore{DB: x.db.DB}).Get(x.t.Context(), x.charge)
	if err != nil {
		x.t.Fatal(err)
	}
	return out
}

type prepQuote struct {
	SpaceID       coretypes.SpaceID         `json:"spaceID"`
	ShowID        string                    `json:"showID"`
	Channel       dbo4qnastage.ShowChannel  `json:"channel"`
	Tier          string                    `json:"tier"`
	PriceCents    int                       `json:"priceCents"`
	Currency      string                    `json:"currency"`
	QuoteRevision string                    `json:"quoteRevision"`
	Terms         f.SingleShowCheckoutTerms `json:"terms"`
}

func (x *prepFixture) quote() prepQuote {
	x.t.Helper()
	reply := x.call("single_show_offer", prepBearer, map[string]any{"spaceID": prepSpace, "showID": x.show.ShowID})
	if reply.Code != 200 {
		x.t.Fatalf("quote: %d %s", reply.Code, reply.Body)
	}
	var q prepQuote
	if err := json.Unmarshal(reply.Body.Bytes(), &q); err != nil {
		x.t.Fatal(err)
	}
	if q.Terms != prepTerms() || q.QuoteRevision == "" {
		x.t.Fatal("quote omitted meaningful exact TEST terms", q)
	}
	return q
}
func prepBody(q prepQuote) map[string]any {
	return map[string]any{"spaceID": q.SpaceID, "showID": q.ShowID, "channel": q.Channel, "tier": q.Tier, "priceCents": q.PriceCents, "currency": q.Currency, "quoteRevision": q.QuoteRevision, "terms": map[string]any{"accepted": true, "version": q.Terms.Version, "refundTerms": q.Terms.RefundTerms, "withdrawal": map[string]any{"accepted": true, "version": showpurchase.WithdrawalConsentVersion}}}
}

func TestDirectCheckoutAdmissionStopPhysical(t *testing.T) {
	x := newPrepFixture(t)
	q := x.quote()
	body := prepBody(q)
	restart := func(stopped bool) {
		x.options.PurchaseAdmission.Stopped = stopped
		x.api = api4qnastage.New(func(context.Context) (dal.DB, error) { return x.db, nil }, x.options)
	}
	refused := func() {
		t.Helper()
		before, money, writes := x.readShow(), x.chargeRecord(), x.wire.count()
		for _, request := range []struct {
			path string
			body any
		}{
			{"single_show_offer", map[string]any{"spaceID": q.SpaceID, "showID": q.ShowID}},
			{"open_single_show_checkout", body},
		} {
			reply := x.call(request.path, prepBearer, request.body)
			if reply.Code != http.StatusServiceUnavailable || !strings.Contains(reply.Body.String(), "purchase_admission_stopped") || strings.Contains(reply.Body.String(), prepCheckoutURL) {
				t.Fatalf("%s during stop: %d %s", request.path, reply.Code, reply.Body)
			}
		}
		if writes != x.wire.count() || !reflect.DeepEqual(before, x.readShow()) || !reflect.DeepEqual(money, x.chargeRecord()) {
			t.Fatal("stopped checkout changed the show, charge or provider")
		}
	}
	restart(true)
	refused()
	if x.chargeRecord() != nil {
		t.Fatal("stopped quote created a charge")
	}
	restart(false)
	reply := x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), prepCheckoutURL) || x.wire.count() != 1 {
		t.Fatalf("reopened: %d %s", reply.Code, reply.Body)
	}
	restart(true)
	refused() // No reissue of the existing URL.
	restart(false)
	reply = x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), prepCheckoutURL) || x.wire.count() != 1 {
		t.Fatalf("original checkout recovery: %d %s", reply.Code, reply.Body)
	}
}

func TestDirectPreparationPhysicalAuthenticatedOriginal(t *testing.T) {
	x := newPrepFixture(t)
	q := x.quote()
	body := prepBody(q)
	before := x.readShow()
	disabled := x.options
	disabled.SingleShowCheckout = nil
	x.api = api4qnastage.New(func(context.Context) (dal.DB, error) { return x.db, nil }, disabled)
	if reply := x.call("open_single_show_checkout", prepBearer, body); reply.Code != 404 {
		t.Fatalf("default-off: %d %s", reply.Code, reply.Body)
	}
	x.api = api4qnastage.New(func(context.Context) (dal.DB, error) { return x.db, nil }, x.options)
	for _, scenario := range []string{"anonymous", "outsider", "missing consent", "old terms", "old refunds", "stale revision", "wrong tier", "wrong amount", "wrong currency", "wrong channel"} {
		t.Run(scenario, func(t *testing.T) {
			bad := prepBody(q)
			bearer := prepBearer
			switch scenario {
			case "anonymous":
				bearer = ""
			case "outsider":
				bearer = "local-outsider"
			case "missing consent":
				bad["terms"].(map[string]any)["accepted"] = false
			case "old terms":
				bad["terms"].(map[string]any)["version"] = "stale"
			case "old refunds":
				bad["terms"].(map[string]any)["refundTerms"] = "stale"
			case "stale revision":
				bad["quoteRevision"] = "stale"
			case "wrong tier":
				bad["tier"] = "1"
			case "wrong amount":
				bad["priceCents"] = 1
			case "wrong currency":
				bad["currency"] = "USD"
			case "wrong channel":
				bad["channel"] = dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "@different"}
			}
			reply := x.call("open_single_show_checkout", bearer, bad)
			if reply.Code == 200 || strings.Contains(reply.Body.String(), "\"url\"") {
				t.Fatalf("unsafe refusal: %d %s", reply.Code, reply.Body)
			}
			if !reflect.DeepEqual(before, x.readShow()) || x.chargeRecord() != nil || x.wire.count() != 0 {
				t.Fatal("refused input wrote product/money or contacted provider")
			}
		})
	}
	// The real native transaction has buffered both Show and S1 writes. An
	// injected final error rolls both back, instead of leaving a partial link.
	x.db.abortCommit = true
	aborted := x.call("open_single_show_checkout", prepBearer, body)
	x.db.abortCommit = false
	if aborted.Code == http.StatusOK || !reflect.DeepEqual(before, x.readShow()) || x.chargeRecord() != nil || x.wire.count() != 0 {
		t.Fatalf("aborted outer native commit was partial: %d %s", aborted.Code, aborted.Body)
	}
	// An actual commit succeeded, but its response is lost before the API can
	// enter the separate provider step. Both native records remain resumable.
	x.db.loseReply = true
	reply := x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code == 200 || strings.Contains(reply.Body.String(), "\"url\"") {
		t.Fatalf("lost commit reply: %d %s", reply.Code, reply.Body)
	}
	original := x.readShow()
	money := x.chargeRecord()
	if !x.db.prepared || original.Charge == nil || original.Charge.ID != x.charge || original.Charge.State != "checkout" || original.Charge.LastSeq != 0 || original.Charge.CancelEpisode != 0 || original.Terms == nil || original.Terms.By != prepUser || original.Terms.Version != q.Terms.Version || original.Terms.RefundTerms != q.Terms.RefundTerms || original.Level.PriceMinor != int64(q.PriceCents) || original.Level.Currency != "EUR" || money == nil || money.State != "lapsed" || len(money.Checkouts) != 0 || x.wire.count() != 0 {
		t.Fatalf("preparation not atomic or provider ran: show=%+v money=%+v calls=%d", original, money, x.wire.count())
	}
	if original.Terms.At.Nanosecond()%1000 != 0 || money.Mode != dcport.Test || money.DB != prepProject+"/(default)" || money.Consumer != f.SingleShowChargeConsumer || money.PayerUserID != prepUser || money.SpaceID != string(prepSpace) || money.ProductKey != "show:"+string(prepSpace)+":"+x.show.ShowID+":pay" || money.ProductRefs["quote"] != q.QuoteRevision || money.ProductRefs["spaceID"] != string(prepSpace) || money.ProductRefs["showID"] != x.show.ShowID || money.Amount != int64(q.PriceCents) || money.Currency != "EUR" {
		t.Fatalf("prepared original identity or microsecond consent changed: show=%+v S1=%+v", original, money)
	}
	// Recreate the client, native store, Paymentus consumer and actual API.
	x.client = x.newClient()
	x.db = &prepObservedDB{DB: dalgo2firestore.NewDatabase(prepProject, x.client), client: x.client, charge: x.charge}
	x.configure()
	reply = x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code != 200 || !strings.Contains(reply.Body.String(), prepCheckoutURL) || x.wire.count() != 1 {
		t.Fatalf("restart did not resume original: %d %s calls=%d", reply.Code, reply.Body, x.wire.count())
	}
	if !reflect.DeepEqual(original, x.readShow()) {
		t.Fatal("resuming changed original level, terms or charge link")
	}
	// Even a current admin cannot reuse the original payer's prepared checkout.
	for _, bearer := range []string{"", "local-outsider", "qnastage-local-admin-test"} {
		leak := x.call("open_single_show_checkout", bearer, body)
		if leak.Code == 200 || strings.Contains(leak.Body.String(), "\"url\"") {
			t.Fatalf("checkout URL leaked: %d %s", leak.Code, leak.Body)
		}
	}
	if x.wire.count() != 1 {
		t.Fatal("unauthorized retry contacted provider")
	}
	repeated := x.call("open_single_show_checkout", prepBearer, body)
	if repeated.Code != 200 || !strings.Contains(repeated.Body.String(), prepCheckoutURL) || x.wire.count() != 1 {
		t.Fatalf("same original opened twice: %d %s calls=%d", repeated.Code, repeated.Body, x.wire.count())
	}
}

func (x *prepFixture) writeShow(show *dbo4qnastage.ShowDbo) {
	x.t.Helper()
	if err := x.db.DB.RunReadwriteTransaction(x.t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(x.show), show))
	}); err != nil {
		x.t.Fatal(err)
	}
}

func TestDirectPreparationPhysicalCurrentAuthority(t *testing.T) {
	x := newPrepFixture(t)
	q := x.quote()
	body := prepBody(q)
	original := x.readShow()
	for _, scenario := range []string{"revoked reciprocal membership", "changed channel", "higher current tier", "stale audience evidence"} {
		t.Run(scenario, func(t *testing.T) {
			changed := x.readShow()
			switch scenario {
			case "revoked reciprocal membership":
				if _, err := x.client.Doc("spaces/"+string(prepSpace)).Update(t.Context(), []firestore.Update{{Path: "userIDs", Value: []string{"local-admin"}}}); err != nil {
					t.Fatal(err)
				}
			case "changed channel":
				changed.Channel.Handle = "@changed-channel"
			case "higher current tier":
				subs := int64(2000)
				changed.Level.Subscribers, changed.Level.Band = &subs, "1,000–9,999"
			case "stale audience evidence":
				changed.Level.ReadAt = x.clock.now().Add(-2 * time.Hour)
			}
			x.writeShow(changed)
			reply := x.call("open_single_show_checkout", prepBearer, body)
			if reply.Code == http.StatusOK || strings.Contains(reply.Body.String(), "\"url\"") || x.chargeRecord() != nil || x.wire.count() != 0 {
				t.Fatalf("stale authority prepared or opened checkout: %d %s", reply.Code, reply.Body)
			}
			x.writeShow(original)
			x.seedMembers()
		})
	}
	// The real provider transport receives work only after Show/S1 commit.
	// Revoke membership while its reply is in flight: no URL may cross the
	// authenticated product boundary, even though Paymentus safely kept S1.
	x.wire.before = func() {
		show, money := x.readShow(), x.chargeRecord()
		if show.Charge == nil || show.Terms == nil || show.Level.PriceMinor != int64(q.PriceCents) || money == nil || money.State != directcharge.StateOpening || len(money.Checkouts) != 1 {
			t.Error("provider ran before atomic native preparation")
		}
		if _, err := x.client.Doc("spaces/"+string(prepSpace)).Update(context.Background(), []firestore.Update{{Path: "userIDs", Value: []string{"local-admin"}}}); err != nil {
			t.Error(err)
		}
	}
	reply := x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code == http.StatusOK || strings.Contains(reply.Body.String(), "\"url\"") || x.wire.count() != 1 {
		t.Fatalf("removed owner received in-flight checkout: %d %s calls=%d", reply.Code, reply.Body, x.wire.count())
	}
	linked := x.readShow()
	x.seedMembers()
	reply = x.call("open_single_show_checkout", prepBearer, body)
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), prepCheckoutURL) || x.wire.count() != 1 || !reflect.DeepEqual(linked, x.readShow()) {
		t.Fatalf("restored original could not recover same checkout: %d %s", reply.Code, reply.Body)
	}
}

// Keep a real API+native database alive only when an explicit local rehearsal
// controller asks. The controller owns the stop file and the ephemeral URL.
func TestDirectPreparationBrowserFixture(t *testing.T) {
	infoPath := os.Getenv("QNASTAGE_PREPARATION_INFO_FILE")
	if infoPath == "" {
		t.Skip("explicit local organizer browser rehearsal only")
	}
	// This dedicated process is the local test host. Configure its one exact
	// browser origin through the supported host API; keep origin verification.
	security.AddKnownHosts("qnastage.test")
	x := newPrepFixture(t)
	server := httptest.NewServer(x.api)
	t.Cleanup(server.Close)
	info := map[string]any{"apiOrigin": server.URL, "bearer": prepBearer, "spaceID": prepSpace, "showID": x.show.ShowID, "code": x.code, "terms": prepTerms(), "stopFile": infoPath + ".stop", "checkoutURL": prepCheckoutURL, "successURL": prepSuccessURL, "cancelURL": prepCancelURL}
	raw, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(infoPath+".tmp", raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(infoPath+".tmp", infoPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(infoPath); _ = os.Remove(infoPath + ".stop") })
	t.Logf("owned LOCAL TEST organizer rehearsal ready: %s; teardown: create %s.stop or end this test process", infoPath, infoPath)
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-deadline.C:
			t.Fatal("local browser fixture lease expired")
		case <-poll.C:
			if _, err := os.Stat(infoPath + ".stop"); err == nil {
				show, money := x.readShow(), x.chargeRecord()
				if show.State != dbo4qnastage.ShowStatePlanning || show.PublishedAt != nil || show.Charge == nil || show.Charge.State != "checkout" || money == nil || money.State != directcharge.StateAwaitingPayment || len(money.Payments) != 0 || x.wire.count() != 1 {
					t.Fatalf("browser return/cancel changed payment or publication authority: show=%+v S1=%+v calls=%d", show, money, x.wire.count())
				}
				t.Log("browser success/cancel returned to original planning show; native TEST S1 remains awaiting_payment with zero payments and one provider opening")
				return
			}
		}
	}
}
