//go:build emulator

package emulatortest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/paymentus/backend/directcharge"
	"github.com/sneat-co/paymentus/backend/directcharge/dcport"
	"github.com/sneat-co/paymentus/backend/firstdiscount"
	"github.com/sneat-co/paymentus/backend/paymentustest"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

const discChannel = "UCaaaaaaaaaaaaaaaaaaaaaa"

// txDB hands out tracked transactions over the emulator: each records
// whether it has written yet, and the channel writes the D4 fake buffers in
// it are applied only once it commits (as a store on that transaction
// would), never on an aborted attempt.
type txDB struct {
	dal.DB
	t *testing.T
}

func (d txDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, options ...dal.TransactionOption) error {
	var last *trackedTx
	err := d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		last = &trackedTx{ReadwriteTransaction: tx, live: true}
		defer func() { last.live = false }()
		return work(ctx, last)
	}, options...)
	if err == nil && last != nil {
		for _, apply := range last.pending {
			apply()
		}
	}
	return err
}

func (d txDB) RunReadonlyTransaction(ctx context.Context, work dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ro := &trackedROTx{ReadTransaction: tx, live: true}
		defer func() { ro.live = false }()
		return work(ctx, ro)
	}, options...)
}

type trackedROTx struct {
	dal.ReadTransaction
	live bool
}

type trackedTx struct {
	dal.ReadwriteTransaction
	live, wrote bool
	pending     []func()
}

func (tx *trackedTx) Set(ctx context.Context, r record.Record) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Set(ctx, r)
}

func (tx *trackedTx) SetMulti(ctx context.Context, rs []record.Record) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.SetMulti(ctx, rs)
}

func (tx *trackedTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Insert(ctx, r, opts...)
}

func (tx *trackedTx) InsertMulti(ctx context.Context, rs []record.Record, opts ...dal.InsertOption) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.InsertMulti(ctx, rs, opts...)
}

func (tx *trackedTx) Update(ctx context.Context, key *record.Key, updates []update.Update, pre ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Update(ctx, key, updates, pre...)
}

func (tx *trackedTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, pre ...dal.Precondition) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, pre...)
}

func (tx *trackedTx) Delete(ctx context.Context, key *record.Key) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.Delete(ctx, key)
}

func (tx *trackedTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	tx.wrote = true
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}

// discChannels is the videostreaming channel discount fact (D4) on the
// facade's own transactions: a read must come through a live transaction
// of the fixture's database before that transaction writes anything
// (Firestore refuses a read after a write), a write is buffered in its
// transaction until it commits, and both name QnAStage's product.
type discChannels struct {
	t      *testing.T
	mu     sync.Mutex
	claims map[string]f.ChannelDiscountClaim
	reads  int
	writes int
}

func (c *discChannels) ReadChannelFirstDiscountTx(_ context.Context, tx dal.ReadSession, platform, channelID, productID string) (*f.ChannelDiscountClaim, bool, error) {
	switch s := tx.(type) {
	case *trackedTx:
		if !s.live || s.wrote {
			c.t.Errorf("channel read in a transaction that ended or already wrote (live %v, wrote %v)", s.live, s.wrote)
		}
	case *trackedROTx:
		if !s.live {
			c.t.Error("channel read in an ended read-only transaction")
		}
	default:
		c.t.Errorf("channel read outside the facade's transactions: %T", tx)
	}
	if productID != f.DiscountProductID {
		c.t.Errorf("channel read for product %q", productID)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	claim, ok := c.claims[platform+"/"+channelID]
	if !ok {
		return nil, true, nil
	}
	return &claim, true, nil
}

func (c *discChannels) WriteChannelFirstDiscountTx(_ context.Context, tx dal.ReadwriteTransaction, platform, channelID, productID string, claim f.ChannelDiscountClaim) error {
	s, ok := tx.(*trackedTx)
	if !ok || !s.live {
		c.t.Errorf("channel write outside a live transaction of the facade: %T", tx)
		return errors.New("untracked transaction")
	}
	if productID != f.DiscountProductID {
		c.t.Errorf("channel write for product %q", productID)
	}
	if err := claim.Validate(); err != nil {
		return err
	}
	s.wrote = true
	s.pending = append(s.pending, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.writes++
		c.claims[platform+"/"+channelID] = claim
	})
	return nil
}

func (c *discChannels) status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.claims["youtube/"+discChannel].Status
}

// discLinked lists the Space's linked YouTube channel; nothing else is used.
type discLinked struct{ f.StreamChannels }

func (discLinked) SpaceChannels(context.Context, string, string) ([]f.StreamChannel, error) {
	return []f.StreamChannel{{Platform: "youtube", ChannelID: discChannel, Handle: "@studio_q"}}, nil
}

// discMembers makes the organiser the show's owning member.
type discMembers struct{}

func (discMembers) ReadRoomMemberAccess(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, uid string) (f.RoomMemberAccess, error) {
	if uid != organiser.UserID {
		return f.RoomMemberAccess{}, nil
	}
	return f.RoomMemberAccess{Member: true, Owner: true, ContactID: "organizer-contact"}, nil
}

type discTier struct{}

func (discTier) AudienceTier(context.Context, dal.ReadTransaction, dal4qnastage.ShowRef, *dbo4qnastage.ShowDbo) (string, error) {
	return "0", nil
}

type discFeedback struct{}

func (discFeedback) HandleDirectChargeEvent(context.Context, directcharge.FeedbackEvent) (string, error) {
	return "accepted", nil
}

type discFixture struct {
	t        *testing.T
	ctx      context.Context
	db       dal.DB
	clock    *clock
	f        *f.Facade
	invitus  *discount4invitus.Service
	channels *discChannels
	provider *paymentustest.DirectChargeFake
	store    directcharge.DalgoStore
	show     dal4qnastage.ShowRef
	quote    f.SingleShowCheckoutQuote // the last open's
	chargeID string                    // the last charge() read's
}

// newDiscFixture is a dated video plan in space1 on its linked YouTube
// channel, with discounts on (a real Invitus discount service) and the
// single-show checkout over Paymentus v0.87.0's own directcharge consumer
// (#235) on the emulator, its provider paymentustest's fake.
func newDiscFixture(t *testing.T) *discFixture {
	t.Helper()
	db := txDB{DB: emulatorDB(t), t: t}
	c := start()
	ctx := facade.WithSneatDB(t.Context(), db)
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: bytes.Repeat([]byte("k"), 32), Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	provider := paymentustest.NewDirectChargeFake(dcport.Test, c.now())
	store := directcharge.DalgoStore{DB: db}
	rule := firstdiscount.QnAStageRule()
	n := 0
	service, err := directcharge.New(directcharge.Config{DB: projectID + "/(default)", Store: store, Now: c.now,
		Providers: map[dcport.Mode]dcport.Provider{dcport.Test: provider},
		Registrations: []directcharge.Registration{{Tag: f.SingleShowChargeConsumer, DisplayName: "QnAStage show", TaxCode: "txcd_10000000",
			SuccessURL: "https://qnastage.test/paid", CancelURL: "https://qnastage.test/cancel", Currency: "EUR", MaxAmount: 5900,
			CheckoutLife: f.DirectCheckoutLife, Modes: []dcport.Mode{dcport.Test}, Handler: discFeedback{}, FirstDiscountRule: &rule, FirstDiscountUnits: 1}},
		Token: func() string { n++; return fmt.Sprintf("token-%d", n) }})
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := service.Handle(f.SingleShowChargeConsumer)
	if err != nil {
		t.Fatal(err)
	}
	channels := &discChannels{t: t, claims: map[string]f.ChannelDiscountClaim{}}
	x := &discFixture{t: t, ctx: ctx, db: db, clock: c, invitus: svc, channels: channels, provider: provider, store: store}
	x.f = f.NewFacade(db, f.Options{Now: c.now, Random: seededReader(), Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{},
		StreamChannels: discLinked{}, RoomMemberAccess: discMembers{}, SingleShowAudience: discTier{}, FirstDiscounts: svc, ChannelDiscounts: channels,
		SingleShowCheckout: &f.SingleShowCheckoutConfig{Preparation: consumer, TaxCode: "txcd_10000000", Terms: prepTermsLocal()}})
	k := dbo4qnastage.LevelVideo
	req := createReq("discount-open-0001")
	req.Level = &k
	req.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "studio_q"}
	planned, _, err := x.f.CreateShow(ctx, organiser, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	x.show = dal4qnastage.ShowRef{SpaceID: planned.SpaceID, ShowID: planned.ID}
	if _, err = x.f.SetShowDate(ctx, organiser, f.ShowDateRequest{ShowRequest: x.req(), Schedule: friday}); err != nil {
		t.Fatalf("set date: %v", err)
	}
	if err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f.LinkSpaceChannel(ctx, tx, "space1", dbo4qnastage.SpaceChannel{Platform: "youtube", ChannelID: discChannel})
	}); err != nil {
		t.Fatalf("link: %v", err)
	}
	return x
}

// prepTermsLocal are LOCAL TEST single-show terms (as the unit tests').
func prepTermsLocal() f.SingleShowCheckoutTerms {
	return f.SingleShowCheckoutTerms{Version: "test-show-terms-3ecb874e", RefundTerms: "test-show-refunds-3ecb874e",
		Text:       "LOCAL TEST ONLY. One individually charged video show at the displayed fixed EUR price. No live purchase or production legal approval.",
		RefundText: "LOCAL TEST ONLY. The original show charge is returned in full if not delivered, cancelled before live, not started within 24 hours, its calendar entry deleted, or paid late after cancellation. A full return ends the show.",
		TermsURL:   "https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/qnastage/STORAGE_SHEETS.md#sheet-b--the-show-record-and-the-charge"}
}

func (x *discFixture) req() f.ShowRequest {
	return f.ShowRequest{SpaceID: x.show.SpaceID, ShowID: x.show.ShowID}
}

// code is a €10 code of another creator.
func (x *discFixture) code() string {
	x.t.Helper()
	entry, err := x.invitus.CreateDiscountCode(facade.NewContextWithUserID(x.ctx, "uAnn"), f.DiscountProductID, "youtube",
		func() dbmodels.RemoteClientInfo {
			return dbmodels.RemoteClientInfo{HostOrApp: "qnastage.test", RemoteAddr: "127.0.0.1"}
		})
	if err != nil {
		x.t.Fatal(err)
	}
	return entry.ID
}

// open quotes the show with code and opens its checkout.
func (x *discFixture) open(code string) (f.SingleShowCheckoutAnswer, error) {
	x.t.Helper()
	q, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, x.req(), "", []string{code})
	if err != nil {
		x.t.Fatalf("quote: %v", err)
	}
	if q.Discount == nil || q.Discount.DiscountCents != 1000 || q.Discount.ListCents != q.PriceCents || q.Discount.PaidCents != q.PriceCents-1000 {
		x.t.Fatalf("quote %d, discount %+v", q.PriceCents, q.Discount)
	}
	x.quote = q
	return x.f.OpenSingleShowCheckout(x.ctx, organiser, f.OpenSingleShowCheckoutRequest{ShowRequest: x.req(), Tier: q.Tier, PriceCents: q.PriceCents, Currency: q.Currency,
		QuoteRevision: q.QuoteRevision, Channel: q.Channel, DiscountCodes: []string{code},
		Terms: f.SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: q.Terms.Version, RefundTerms: q.Terms.RefundTerms}})
}

func (x *discFixture) state(code string) *discount4invitus.FirstDiscountState {
	x.t.Helper()
	var st *discount4invitus.FirstDiscountState
	if err := x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		st, err = x.invitus.ReadFirstDiscountTx(ctx, tx, f.DiscountProductID, organiser.UserID, code)
		return err
	}); err != nil {
		x.t.Fatal(err)
	}
	return st
}

// wantClaims asserts the payer's claim (D3), the code's claim (D2c, not yet
// counted) and the channel's (D4) are all in status, and the checkout left
// the code's counters unwritten (only the counting task writes them).
func (x *discFixture) wantClaims(code, status string) *dbo4invitus.DiscountClaim {
	x.t.Helper()
	st := x.state(code)
	c := st.User.DiscountClaim
	if c == nil || c.Status != status || c.CodeID != code {
		x.t.Fatalf("payer claim %+v, want %s", c, status)
	}
	if st.CodeClaim == nil || st.CodeClaim.Status != status || st.CodeClaim.ChargeRef != c.ChargeRef || st.CodeClaim.Counted {
		x.t.Fatalf("code claim %+v, want %s of %s, uncounted", st.CodeClaim, status, c.ChargeRef)
	}
	if st.Invite == nil || st.Invite.ReservedCount != 0 || st.Invite.AcceptedCount != 0 {
		x.t.Fatalf("code counters %+v", st.Invite)
	}
	if got := x.channels.status(); got != status {
		x.t.Fatalf("channel claim %s, want %s", got, status)
	}
	return c
}

func (x *discFixture) charge() *directcharge.Record {
	x.t.Helper()
	show := read[dbo4qnastage.ShowDbo](x.t, x.db, dal4qnastage.NewShowKey(x.show))
	if show.Charge == nil {
		x.t.Fatal("the show names no charge")
	}
	x.chargeID = show.Charge.ID
	r, err := x.store.Get(x.ctx, show.Charge.ID)
	if err != nil || r == nil {
		x.t.Fatalf("charge %s: %v", show.Charge.ID, err)
	}
	return r
}

// wantMoney asserts the charge Paymentus stored charges the list price less
// the code's €10 once, and the payer's claim says the same, with the code's
// creator as its referrer.
func (x *discFixture) wantMoney(r *directcharge.Record, c *dbo4invitus.DiscountClaim, code string) {
	x.t.Helper()
	list := int64(x.quote.PriceCents)
	if d := r.Discount; d == nil || d.Kind != "code" || d.CodeID != code || d.ListMinor != list || d.AmountOffMinor != 1000 || r.Amount != list-1000 {
		x.t.Fatalf("charge amount %d, discount %+v, list %d", r.Amount, r.Discount, list)
	}
	if c.ListMinor != list || c.AmountOffMinor != 1000 || c.PaidMinor != list-1000 || c.ReferrerUserID != "uAnn" || c.ChargeRef != x.chargeID {
		x.t.Fatalf("payer claim %+v for charge %s", c, x.chargeID)
	}
}

// A first discounted open answers awaiting_payment: its one generation stores
// a non-zero expiry, the checkout's full life under the claim's Until (hold
// less ReleaseSkew); the claim stays reserved, on a re-open too.
func TestDiscountedFirstOpenAwaitsPaymentAndKeepsItsClaim(t *testing.T) {
	x := newDiscFixture(t)
	code := x.code()
	out, err := x.open(code)
	if err != nil || out.URL == "" || out.State != directcharge.StateAwaitingPayment {
		t.Fatalf("open: %+v %v", out, err)
	}
	r := x.charge()
	if r.State != directcharge.StateAwaitingPayment || len(r.Checkouts) != 1 {
		t.Fatalf("charge %s with %d checkouts", r.State, len(r.Checkouts))
	}
	expires := r.Checkouts[0].ExpiresAt
	if want := x.clock.now().Add(f.DirectCheckoutLife); !expires.Equal(want) {
		t.Fatalf("checkout expires %v, want %v", expires, want)
	}
	if r.Discount == nil || !r.Discount.ClaimExpiresAt.After(expires) {
		t.Fatalf("discount %+v", r.Discount)
	}
	if got := r.Discount.ClaimExpiresAt.Sub(x.clock.now()); got.Truncate(time.Second) != f.SingleShowDiscountHold-f.ReleaseSkew || got < directcharge.MinCheckoutLife+30*time.Minute {
		t.Fatalf("Until is %v after open", got)
	}
	x.wantMoney(r, x.wantClaims(code, dbo4invitus.DiscountClaimReserved), code)
	again, err := x.open(code)
	if err != nil || again.URL != out.URL {
		t.Fatalf("re-open: %+v %v", again, err)
	}
	x.wantClaims(code, dbo4invitus.DiscountClaimReserved)
	if x.channels.reads == 0 || x.channels.writes != 1 {
		t.Fatalf("channel reads %d, writes %d", x.channels.reads, x.channels.writes)
	}
}

// A rejected generation leaves no session: Paymentus answers exhausted with
// a zero CheckoutExpiresAt and every claim (D3, D2c, D4) is released at once.
// A fresh quote then takes the same code again: a new charge, awaiting
// payment, with every claim reserved for it.
func TestDiscountedRejectedOpenGoesExhaustedAndReleasesItsClaim(t *testing.T) {
	x := newDiscFixture(t)
	code := x.code()
	x.provider.SaveNextRejection()
	if _, err := x.open(code); !errors.Is(err, showpurchase.ErrPurchaseQuoteChanged) {
		t.Fatalf("open: %v", err)
	}
	// The clock has not moved: a non-zero expiry (now + 1h) would hold the
	// claim; it is released, so Paymentus answered a zero one.
	rejected, rejectedID := x.charge(), x.chargeID
	if rejected.State != directcharge.StateExhausted || len(rejected.Checkouts) != 1 || rejected.Checkouts[0].State != directcharge.GenRejected {
		t.Fatalf("charge %s, checkouts %+v", rejected.State, rejected.Checkouts)
	}
	x.wantClaims(code, dbo4invitus.DiscountClaimReleased)

	x.clock.tick()
	out, err := x.open(code)
	if err != nil || out.URL == "" || out.State != directcharge.StateAwaitingPayment {
		t.Fatalf("retry: %+v %v", out, err)
	}
	r := x.charge()
	if x.chargeID == rejectedID || r.State != directcharge.StateAwaitingPayment || len(r.Checkouts) != 1 || r.Checkouts[0].ExpiresAt.IsZero() {
		t.Fatalf("retry charge %s (%s), checkouts %+v", x.chargeID, r.State, r.Checkouts)
	}
	x.wantMoney(r, x.wantClaims(code, dbo4invitus.DiscountClaimReserved), code)
}
