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
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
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

// discChannels is the videostreaming channel discount fact (D4) in memory:
// the channel is linked and verified.
type discChannels struct {
	mu     sync.Mutex
	claims map[string]f.ChannelDiscountClaim
}

func (c *discChannels) ReadChannelFirstDiscountTx(_ context.Context, _ dal.ReadSession, platform, channelID, _ string) (*f.ChannelDiscountClaim, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	claim, ok := c.claims[platform+"/"+channelID]
	if !ok {
		return nil, true, nil
	}
	return &claim, true, nil
}

func (c *discChannels) WriteChannelFirstDiscountTx(_ context.Context, _ dal.ReadwriteTransaction, platform, channelID, _ string, claim f.ChannelDiscountClaim) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.claims[platform+"/"+channelID] = claim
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

func (discMembers) ReadRoomMemberAccess(_ context.Context, _ dal.ReadSession, _ dal4askstage.ShowRef, uid string) (f.RoomMemberAccess, error) {
	if uid != organiser.UserID {
		return f.RoomMemberAccess{}, nil
	}
	return f.RoomMemberAccess{Member: true, Owner: true, ContactID: "organizer-contact"}, nil
}

type discTier struct{}

func (discTier) AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error) {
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
	show     dal4askstage.ShowRef
}

// newDiscFixture is a dated video plan in space1 on its linked YouTube
// channel, with discounts on (a real Invitus discount service) and the
// single-show checkout over Paymentus v0.87.0's own directcharge consumer
// (#235) on the emulator, its provider paymentustest's fake.
func newDiscFixture(t *testing.T) *discFixture {
	t.Helper()
	db := emulatorDB(t)
	c := start()
	ctx := facade.WithSneatDB(t.Context(), db)
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: bytes.Repeat([]byte("k"), 32), Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	provider := paymentustest.NewDirectChargeFake(dcport.Test, c.now())
	store := directcharge.DalgoStore{DB: db}
	rule := firstdiscount.AskStageRule()
	n := 0
	service, err := directcharge.New(directcharge.Config{DB: projectID + "/(default)", Store: store, Now: c.now,
		Providers: map[dcport.Mode]dcport.Provider{dcport.Test: provider},
		Registrations: []directcharge.Registration{{Tag: f.SingleShowChargeConsumer, DisplayName: "AskStage show", TaxCode: "txcd_10000000",
			SuccessURL: "https://askstage.test/paid", CancelURL: "https://askstage.test/cancel", Currency: "EUR", MaxAmount: 5900,
			CheckoutLife: f.DirectCheckoutLife, Modes: []dcport.Mode{dcport.Test}, Handler: discFeedback{}, FirstDiscountRule: &rule, FirstDiscountUnits: 1}},
		Token: func() string { n++; return fmt.Sprintf("token-%d", n) }})
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := service.Handle(f.SingleShowChargeConsumer)
	if err != nil {
		t.Fatal(err)
	}
	channels := &discChannels{claims: map[string]f.ChannelDiscountClaim{}}
	x := &discFixture{t: t, ctx: ctx, db: db, clock: c, invitus: svc, channels: channels, provider: provider, store: store}
	x.f = f.NewFacade(db, f.Options{Now: c.now, Random: seededReader(), Roles: roles{}, Happenings: happenings{}, SpaceRoles: spaceRoles{}, ShowEntries: showEntries{},
		StreamChannels: discLinked{}, RoomMemberAccess: discMembers{}, SingleShowAudience: discTier{}, FirstDiscounts: svc, ChannelDiscounts: channels,
		SingleShowCheckout: &f.SingleShowCheckoutConfig{Preparation: consumer, TaxCode: "txcd_10000000", Terms: prepTermsLocal()}})
	k := dbo4askstage.LevelVideo
	req := createReq("discount-open-0001")
	req.Level = &k
	req.Channel = &dbo4askstage.ShowChannel{Platform: "youtube", Handle: "studio_q"}
	planned, _, err := x.f.CreateShow(ctx, organiser, req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	x.show = dal4askstage.ShowRef{SpaceID: planned.SpaceID, ShowID: planned.ID}
	if _, err = x.f.SetShowDate(ctx, organiser, f.ShowDateRequest{ShowRequest: x.req(), Schedule: friday}); err != nil {
		t.Fatalf("set date: %v", err)
	}
	if err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f.LinkSpaceChannel(ctx, tx, "space1", dbo4askstage.SpaceChannel{Platform: "youtube", ChannelID: discChannel})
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
		TermsURL:   "https://github.com/sneat-co/backstage/blob/3ecb874eb2f4d8bf9b43f142416d32d6accd5ded/docs/askstage/STORAGE_SHEETS.md#sheet-b--the-show-record-and-the-charge"}
}

func (x *discFixture) req() f.ShowRequest {
	return f.ShowRequest{SpaceID: x.show.SpaceID, ShowID: x.show.ShowID}
}

// code is a €10 code of another creator.
func (x *discFixture) code() string {
	x.t.Helper()
	entry, err := x.invitus.CreateDiscountCode(facade.NewContextWithUserID(x.ctx, "uAnn"), f.DiscountProductID, "youtube",
		func() dbmodels.RemoteClientInfo {
			return dbmodels.RemoteClientInfo{HostOrApp: "askstage.test", RemoteAddr: "127.0.0.1"}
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
	if q.Discount == nil || q.Discount.DiscountCents != 1000 {
		x.t.Fatalf("quote discount: %+v", q.Discount)
	}
	return x.f.OpenSingleShowCheckout(x.ctx, organiser, f.OpenSingleShowCheckoutRequest{ShowRequest: x.req(), Tier: q.Tier, PriceCents: q.PriceCents, Currency: q.Currency,
		QuoteRevision: q.QuoteRevision, Channel: q.Channel, DiscountCodes: []string{code},
		Terms: f.SingleShowConsent{Accepted: true, Version: q.Terms.Version, RefundTerms: q.Terms.RefundTerms}})
}

func (x *discFixture) claim(code string) *dbo4invitus.DiscountClaim {
	x.t.Helper()
	var st *discount4invitus.FirstDiscountState
	if err := x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		st, err = x.invitus.ReadFirstDiscountTx(ctx, tx, f.DiscountProductID, organiser.UserID, code)
		return err
	}); err != nil {
		x.t.Fatal(err)
	}
	return st.User.DiscountClaim
}

func (x *discFixture) charge() *directcharge.Record {
	x.t.Helper()
	show := read[dbo4askstage.ShowDbo](x.t, x.db, dal4askstage.NewShowKey(x.show))
	if show.Charge == nil {
		x.t.Fatal("the show names no charge")
	}
	r, err := x.store.Get(x.ctx, show.Charge.ID)
	if err != nil || r == nil {
		x.t.Fatalf("charge %s: %v", show.Charge.ID, err)
	}
	return r
}

// A first discounted open answers awaiting_payment: its one generation stores
// a non-zero expiry, the checkout's full life under the claim's Until (hold
// less ReleaseSkew); the claim stays reserved, on a re-open too.
func TestDiscountedFirstOpenAwaitsPaymentAndKeepsItsClaim(t *testing.T) {
	x := newDiscFixture(t)
	code := x.code()
	out, err := x.open(code)
	if err != nil || out.URL == "" {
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
	if c := x.claim(code); c == nil || c.Status != dbo4invitus.DiscountClaimReserved {
		t.Fatalf("claim %+v", c)
	}
	again, err := x.open(code)
	if err != nil || again.URL != out.URL {
		t.Fatalf("re-open: %+v %v", again, err)
	}
	if c := x.claim(code); c.Status != dbo4invitus.DiscountClaimReserved || x.channels.status() != dbo4invitus.DiscountClaimReserved {
		t.Fatalf("after re-open: claim %s, channel %s", c.Status, x.channels.status())
	}
}

// A rejected generation leaves no session: Paymentus answers exhausted with
// a zero CheckoutExpiresAt, and the claim is released at once.
func TestDiscountedRejectedOpenGoesExhaustedAndReleasesItsClaim(t *testing.T) {
	x := newDiscFixture(t)
	code := x.code()
	x.provider.SaveNextRejection()
	if _, err := x.open(code); !errors.Is(err, showpurchase.ErrPurchaseQuoteChanged) {
		t.Fatalf("open: %v", err)
	}
	// The clock has not moved: a non-zero expiry (now + 1h) would hold the
	// claim; it is released, so Paymentus answered a zero one.
	r := x.charge()
	if r.State != directcharge.StateExhausted || len(r.Checkouts) != 1 || r.Checkouts[0].State != directcharge.GenRejected {
		t.Fatalf("charge %s, checkouts %+v", r.State, r.Checkouts)
	}
	if c := x.claim(code); c == nil || c.Status != dbo4invitus.DiscountClaimReleased {
		t.Fatalf("claim %+v", c)
	}
	if s := x.channels.status(); s != dbo4invitus.DiscountClaimReleased {
		t.Fatalf("channel %s", s)
	}
}
