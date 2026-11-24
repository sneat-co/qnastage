package admin4qnastage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	t0      = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

type fakeUsers struct {
	people  map[string]UserFacts
	byEmail map[string]string
	err     error
	findErr error
	// failFrom fails ReadUsers from its failFrom-th call on (0: never).
	failFrom, calls int
}

func (u *fakeUsers) ReadUsers(_ context.Context, ids []string) (map[string]UserFacts, error) {
	u.calls++
	if u.err != nil || (u.failFrom > 0 && u.calls >= u.failFrom) {
		return nil, errBoom
	}
	out := map[string]UserFacts{}
	for _, id := range ids {
		if p, ok := u.people[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (u *fakeUsers) FindUserByEmail(_ context.Context, email string) (string, bool, error) {
	if u.findErr != nil {
		return "", false, u.findErr
	}
	id, ok := u.byEmail[email]
	return id, ok, nil
}

type fakeChannels struct {
	facts map[ChannelRef]ChannelFacts
	err   error
}

func (c *fakeChannels) ReadChannels(_ context.Context, refs []ChannelRef) (map[ChannelRef]ChannelFacts, error) {
	if c.err != nil {
		return nil, c.err
	}
	out := map[ChannelRef]ChannelFacts{}
	for _, r := range refs {
		if f, ok := c.facts[r]; ok {
			out[r] = f
		}
	}
	return out, nil
}

type fakeDiscounts struct {
	invites   []facade4invitus.InviteEntry
	claims    map[string][]dbo4invitus.CodeClaim
	user      map[string]referral4invitus.Record
	revoked   []string
	listErr   error
	claimsErr error
	revokeErr error
	userErr   error
}

func (d *fakeDiscounts) AdminListDiscounts(context.Context, string, int) ([]facade4invitus.InviteEntry, error) {
	return d.invites, d.listErr
}

func (d *fakeDiscounts) AdminCodeClaims(_ context.Context, codeID string, _ int) ([]dbo4invitus.CodeClaim, error) {
	return d.claims[codeID], d.claimsErr
}

func (d *fakeDiscounts) AdminRevokeDiscount(_ context.Context, _, id string) (facade4invitus.InviteEntry, error) {
	if d.revokeErr != nil {
		return facade4invitus.InviteEntry{}, d.revokeErr
	}
	d.revoked = append(d.revoked, id)
	return facade4invitus.InviteEntry{}, nil
}

func (d *fakeDiscounts) AdminUserDiscount(_ context.Context, _, uid string) (referral4invitus.Record, error) {
	return d.user[uid], d.userErr
}

type world struct {
	t   *testing.T
	ctx context.Context
	db  dal.DB
	u   *fakeUsers
	c   *fakeChannels
	d   *fakeDiscounts
	svc *Service
}

var (
	chBob  = ChannelRef{Platform: "youtube", ChannelID: "UCbob"}
	chGone = ChannelRef{Platform: "twitch", ChannelID: "404"}
)

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, ctx: context.Background(), db: sneatcoretesting.NewMemoryDB()}
	w.u = &fakeUsers{
		people: map[string]UserFacts{
			"u-bob":  {UserID: "u-bob", Email: "bob@example.com", EmailVerified: true, SpaceIDs: []string{"spbob"}},
			"u-cara": {UserID: "u-cara", Email: "cara@example.com"},
		},
		byEmail: map[string]string{"bob@example.com": "u-bob"},
	}
	w.c = &fakeChannels{facts: map[ChannelRef]ChannelFacts{
		chBob: {ChannelRef: chBob, Title: "Bob TV", Verified: true, OwnerUserIDs: []string{"u-bob", "u-nobody"}},
	}}
	w.d = &fakeDiscounts{claims: map[string][]dbo4invitus.CodeClaim{}, user: map[string]referral4invitus.Record{}}
	w.svc = NewService(w.db, Config{Users: w.u, Channels: w.c, Discounts: w.d, Now: func() time.Time { return t0 },
		Switches: Switches{PackMode: "test", SingleShowMode: "live"}})
	return w
}

func (w *world) set(key *record.Key, data any) {
	w.t.Helper()
	require.NoError(w.t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(key, data))
	}))
}

func (w *world) show(space, id, by string, at time.Time, mut func(*dbo4qnastage.ShowDbo)) {
	s := &dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, Title: "Show " + id, State: "scheduled", Code: "c" + id, CreatedBy: by, CreatedAt: at}
	if mut != nil {
		mut(s)
	}
	w.set(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(space), ShowID: id}), s)
}

func (w *world) purchase(space, id, payer string, at time.Time, mut func(*dbo4qnastage.PurchaseDbo)) {
	p := &dbo4qnastage.PurchaseDbo{PayerUserID: payer, Plan: "pack5", Units: 5, PaidCents: 9900, PaidAt: at, Uses: []dbo4qnastage.PurchaseUse{}}
	if mut != nil {
		mut(p)
	}
	w.set(dal4qnastage.NewPurchaseKey(coretypes.SpaceID(space), id), p)
}

// seed: Bob's Space with a channel, three shows (one paid single show) and
// two packs; Cara's Space with one show; an unrelated "shows" collection.
func (w *world) seed() {
	w.set(dal4qnastage.NewSpaceRecordKey("spbob"), &dbo4qnastage.SpaceDbo{Channels: []dbo4qnastage.SpaceChannel{
		{Platform: chBob.Platform, ChannelID: chBob.ChannelID}, {Platform: chGone.Platform, ChannelID: chGone.ChannelID},
	}})
	w.show("spbob", "s1", "u-bob", t0.Add(-3*time.Hour), nil)
	w.show("spbob", "s2", "u-bob", t0.Add(-2*time.Hour), func(s *dbo4qnastage.ShowDbo) {
		s.Level = &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, PriceMinor: 2900, Currency: "EUR"}
		s.Charge = &dbo4qnastage.ShowCharge{ID: "ch-s2", State: "checkout", DiscountCents: 1500, DiscountCode: "V7K2QX9MPA"}
		s.Stream = &dbo4qnastage.ShowStream{LastError: "stream_start_failed", VerticalStatus: dbo4qnastage.VerticalStatusFailed}
	})
	w.show("spbob", "s3", "u-dan", t0.Add(-time.Hour), func(s *dbo4qnastage.ShowDbo) {
		s.Charge = &dbo4qnastage.ShowCharge{ID: "ch-s3", State: "paid"}
		s.Refund = &dbo4qnastage.ShowRefund{State: "requested"}
		failed := t0.Add(-30 * time.Minute)
		s.Stream = &dbo4qnastage.ShowStream{VerticalStatus: dbo4qnastage.VerticalStatusFailed, VerticalFailedAt: &failed}
	})
	w.show("spcara", "s4", "u-cara", t0.Add(-10*time.Minute), nil)
	w.show("spcara", "s5", "", t0.Add(-5*time.Minute), nil) // no creator: not a creator row
	w.purchase("spbob", "inv1", "u-bob", t0.Add(-4*time.Hour), func(p *dbo4qnastage.PurchaseDbo) {
		p.DiscountCents, p.DiscountCode = 1000, "ASK7QX2P"
	})
	w.purchase("spbob", "inv2", "u-bob", t0.Add(-90*time.Minute), func(p *dbo4qnastage.PurchaseDbo) {
		p.Plan = "weekly"
		p.ReturnReceipt = &dbo4qnastage.PurchaseReturn{RefundCents: 500}
	})
	w.purchase("spbob", "inv3", "u-dan", t0.Add(-80*time.Minute), func(p *dbo4qnastage.PurchaseDbo) {
		p.PendingReturn = &dbo4qnastage.PurchaseReturn{RefundCents: 700}
	})
	w.purchase("spbob", "inv4", "u-dan", t0.Add(-70*time.Minute), func(p *dbo4qnastage.PurchaseDbo) { p.Closed = true })
	w.purchase("spbob", "inv5", "u-dan", t0.Add(-61*time.Minute), func(p *dbo4qnastage.PurchaseDbo) { p.Restricted = true })
	// Same collection IDs outside ext/qnastage are not QnAStage's.
	other := record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithID("spaces", "spbob"), "ext", "other"), "purchases", "x")
	w.set(other, &dbo4qnastage.PurchaseDbo{PayerUserID: "u-x", PaidAt: t0})
}

func TestRecentCreators(t *testing.T) {
	w := newWorld(t)
	w.seed()
	creators, err := w.svc.RecentCreators(w.ctx)
	require.NoError(t, err)
	require.Len(t, creators, 3)
	assert.Equal(t, "u-cara", creators[0].User.UserID, "newest first")
	assert.Equal(t, "u-dan", creators[1].User.UserID)
	assert.Empty(t, creators[1].User.Email, "an unknown person shows by ID")
	bob := creators[2]
	assert.Equal(t, "bob@example.com", bob.User.Email)
	assert.Equal(t, 2, bob.ShowsCreated)
	assert.Equal(t, t0.Add(-2*time.Hour), bob.LastShowAt)
	require.Len(t, bob.Channels, 2)
	assert.True(t, bob.Channels[0].Verified)
	assert.Equal(t, chGone, bob.Channels[1].ChannelRef, "a channel record not found still shows")
	assert.Len(t, bob.Purchases, 3, "the single show and Bob's two packs")
	assert.Equal(t, "bob@example.com", bob.Purchases[0].PayerEmail)
}

func TestRecentCreators_Limits(t *testing.T) {
	w := newWorld(t)
	for i := range MaxCreators + 1 {
		space := coretypes.SpaceID("sp" + string(rune('a'+i/26)) + string(rune('a'+i%26)))
		w.show(string(space), "s", "u-"+string(space), t0.Add(time.Duration(i)*time.Second), nil)
	}
	creators, err := w.svc.RecentCreators(w.ctx)
	require.NoError(t, err)
	assert.Len(t, creators, MaxCreators)
}

func TestRecentPurchases(t *testing.T) {
	w := newWorld(t)
	w.seed()
	rows, err := w.svc.RecentPurchases(w.ctx)
	require.NoError(t, err)
	require.Len(t, rows, 7)
	byID := map[string]PurchaseRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	assert.Equal(t, "ch-s3", rows[0].ID, "newest first")
	assert.Equal(t, PurchaseRow{Kind: "single", SpaceID: "spbob", ID: "ch-s2", ShowID: "s2", PayerUserID: "u-bob", PayerEmail: "bob@example.com",
		ListCents: 2900, DiscountCents: 1500, DiscountCode: "V7K2QX9MPA", Status: "checkout", Mode: "live", At: t0.Add(-2 * time.Hour)}, byID["ch-s2"],
		"an open checkout paid nothing")
	assert.Equal(t, "refund_requested", byID["ch-s3"].Status)
	assert.Zero(t, byID["ch-s3"].PaidCents, "no level: no price")
	assert.Equal(t, PurchaseRow{Kind: "pack", SpaceID: "spbob", ID: "inv1", PayerUserID: "u-bob", PayerEmail: "bob@example.com", Plan: "pack5", Units: 5,
		ListCents: 10900, DiscountCents: 1000, DiscountCode: "ASK7QX2P", PaidCents: 9900, Status: "active", Mode: "test", At: t0.Add(-4 * time.Hour)}, byID["inv1"])
	assert.Equal(t, "plan", byID["inv2"].Kind)
	assert.Equal(t, "refunded", byID["inv2"].Status)
	assert.Equal(t, int64(500), byID["inv2"].RefundCents)
	assert.Equal(t, "refund_pending", byID["inv3"].Status)
	assert.Equal(t, "closed", byID["inv4"].Status)
	assert.Equal(t, "restricted", byID["inv5"].Status)
}

func TestReadFailures(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.u.err = errBoom
	_, err := w.svc.RecentPurchases(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	_, err = w.svc.RecentCreators(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	w.u.err = nil
	w.u.failFrom, w.u.calls = 2, 0
	_, err = w.svc.RecentCreators(w.ctx)
	assert.ErrorIs(t, err, errBoom, "a Space's purchase emails fail")
	w.u.failFrom = 0
	w.c.err = errBoom
	_, err = w.svc.RecentCreators(w.ctx)
	assert.ErrorIs(t, err, errBoom)

	broken := NewService(&failingDB{DB: w.db}, Config{})
	_, err = broken.RecentCreators(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	_, err = broken.RecentPurchases(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	_, err = broken.Problems(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	// The collection-group read passes; a per-Space read fails.
	_, err = NewService(&failingDB{DB: w.db, after: 1}, Config{}).RecentPurchases(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	for n := 1; n <= 3; n++ {
		_, err = NewService(&failingDB{DB: w.db, after: n, getFails: n == 1}, Config{}).RecentCreators(w.ctx)
		assert.ErrorIs(t, err, errBoom, "fault %d", n)
	}
	_, err = w.svc.spaceRecord(w.ctx, "Not A Space")
	assert.ErrorIs(t, err, ErrBadRequest)
}

func TestDiscountsAndProblems(t *testing.T) {
	w := newWorld(t)
	w.seed()
	consumed := t0.Add(-time.Hour)
	w.d.invites = []facade4invitus.InviteEntry{
		facade4invitus.NewInviteEntryWithDbo("V7K2QX9MPA", &dbo4invitus.InviteDbo{
			TargetType: dbo4invitus.TargetTypeQnAStageVoucher, FromUserID: "u-cara", Status: dbo4invitus.InviteStatusAccepted, CreatedAt: t0.Add(-24 * time.Hour),
			DiscountClaim: &dbo4invitus.DiscountClaim{PayerUserID: "u-bob", Channel: dbo4invitus.DiscountChannel{Platform: "youtube", ChannelID: "UCbob"},
				Status: dbo4invitus.DiscountClaimConsumed, AmountOffMinor: 1500, ConsumedAt: &consumed, ExpiresAt: t0.Add(time.Hour)},
		}),
		facade4invitus.NewInviteEntryWithDbo("V0NOCLAIM", &dbo4invitus.InviteDbo{TargetType: dbo4invitus.TargetTypeQnAStageVoucher, FromUserID: "u-bob"}),
		facade4invitus.NewInviteEntryWithDbo("V0HELDNOW", &dbo4invitus.InviteDbo{TargetType: dbo4invitus.TargetTypeQnAStageVoucher, FromUserID: "u-bob",
			DiscountClaim: &dbo4invitus.DiscountClaim{PayerUserID: "u-gil", Status: dbo4invitus.DiscountClaimReserved, ExpiresAt: t0.Add(time.Minute)}}),
		facade4invitus.NewInviteEntryWithDbo("ASK7QX2P", &dbo4invitus.InviteDbo{
			TargetType: dbo4invitus.TargetTypeQnAStageDiscountCode, TargetIDs: []string{"u-cara", "youtube"}, FromUserID: "u-cara",
			Status: dbo4invitus.InviteStatusPending, ReservedCount: 1, AcceptedCount: 1,
		}),
		facade4invitus.NewInviteEntryWithDbo("ASKBADIDS", &dbo4invitus.InviteDbo{TargetType: dbo4invitus.TargetTypeQnAStageDiscountCode}),
	}
	w.d.claims["ASK7QX2P"] = []dbo4invitus.CodeClaim{
		{DiscountClaim: dbo4invitus.DiscountClaim{PayerUserID: "u-dan", SpaceID: "spdan", Channel: dbo4invitus.DiscountChannel{Platform: "youtube", ChannelID: "UCdan"},
			Status: dbo4invitus.DiscountClaimReserved, ExpiresAt: t0.Add(-time.Minute)}},
		{DiscountClaim: dbo4invitus.DiscountClaim{PayerUserID: "u-eve", Status: dbo4invitus.DiscountClaimReleased,
			Channel: dbo4invitus.DiscountChannel{Platform: "youtube", ChannelID: "UCeve"}}},
		{DiscountClaim: dbo4invitus.DiscountClaim{PayerUserID: "u-fay", Status: dbo4invitus.DiscountClaimConsumed}},
	}
	view, err := w.svc.ListDiscounts(w.ctx)
	require.NoError(t, err)
	require.Len(t, view.Codes, 5)
	assert.Equal(t, "voucher", view.Codes[0].Kind)
	assert.Equal(t, "cara@example.com", view.Codes[0].CreatorEmail)
	assert.Equal(t, "bob@example.com", view.Codes[0].Claims[0].PayerEmail)
	assert.Equal(t, 1, view.Codes[0].Used, "a voucher's counts are its claim's")
	assert.Empty(t, view.Codes[1].Claims)
	assert.Equal(t, [2]int{1, 0}, [2]int{view.Codes[2].Reserved, view.Codes[2].Used}, "a live hold is reserved")
	code := view.Codes[3]
	assert.Equal(t, "youtube", code.Source)
	assert.Equal(t, 1, code.Used)
	require.Len(t, code.Claims, 3)
	assert.True(t, code.Claims[0].Expired)
	assert.Len(t, view.Channels, 2, "released claims and claims without a channel are not channel uses")

	problems, err := w.svc.Problems(w.ctx)
	require.NoError(t, err)
	kinds := map[string]int{}
	for _, p := range problems {
		kinds[p.Kind]++
	}
	assert.Equal(t, map[string]int{"stuck_checkout": 1, "stream_failed": 1, "vertical_failed": 2, "discount_hold_expired": 1}, kinds)
	assert.Equal(t, "discount_hold_expired", problems[0].Kind, "newest first")

	w.u.err = errBoom
	_, err = w.svc.Problems(w.ctx)
	assert.NoError(t, err, "problems need no emails")
	w.u.err = nil
	w.d.claimsErr = errBoom
	_, err = w.svc.ListDiscounts(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	_, err = w.svc.Problems(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	w.d.claimsErr = nil
	w.u.err = errBoom
	_, err = w.svc.ListDiscounts(w.ctx)
	assert.ErrorIs(t, err, errBoom)
	w.u.err = nil
	w.d.listErr = errBoom
	_, err = w.svc.ListDiscounts(w.ctx)
	assert.ErrorIs(t, err, errBoom)

	none := NewService(w.db, Config{})
	_, err = none.ListDiscounts(w.ctx)
	assert.ErrorIs(t, err, ErrUnavailable)
	problems, err = none.Problems(w.ctx)
	require.NoError(t, err)
	assert.Len(t, problems, 4, "without discounts: the show problems only")
}

func TestDisableDiscount(t *testing.T) {
	w := newWorld(t)
	assert.ErrorIs(t, NewService(w.db, Config{}).DisableDiscount(w.ctx, "ASK7QX2P"), ErrUnavailable)
	assert.ErrorIs(t, w.svc.DisableDiscount(w.ctx, ""), ErrBadRequest)
	require.NoError(t, w.svc.DisableDiscount(w.ctx, "ASK7QX2P"))
	assert.Equal(t, []string{"ASK7QX2P"}, w.d.revoked)
	w.d.revokeErr = errBoom
	assert.ErrorIs(t, w.svc.DisableDiscount(w.ctx, "ASK7QX2P"), errBoom)
}

func TestLookup(t *testing.T) {
	w := newWorld(t)
	w.seed()
	first := t0.Add(-time.Hour)
	w.d.user["u-bob"] = referral4invitus.Record{FirstPurchaseAt: &first,
		DiscountClaim: &dbo4invitus.DiscountClaim{CodeID: "V7K2QX9MPA", Status: dbo4invitus.DiscountClaimConsumed}}

	out, err := w.svc.LookupEmail(w.ctx, " Bob@Example.com ")
	require.NoError(t, err)
	require.Len(t, out.Users, 1)
	bob := out.Users[0]
	assert.Equal(t, "V7K2QX9MPA", bob.DiscountCode)
	assert.Equal(t, &first, bob.FirstPurchaseAt)
	require.Len(t, bob.Spaces, 1)
	assert.Len(t, bob.Spaces[0].Shows, 3, "a lookup shows every show of the Space")
	assert.Len(t, bob.Spaces[0].Purchases, 7)

	out, err = w.svc.LookupEmail(w.ctx, "nobody@example.com")
	require.NoError(t, err)
	assert.Empty(t, out.Users)
	_, err = w.svc.LookupEmail(w.ctx, "not-an-email")
	assert.ErrorIs(t, err, ErrBadRequest)

	out, err = w.svc.LookupChannel(w.ctx, chBob)
	require.NoError(t, err)
	require.NotNil(t, out.Channel)
	require.Len(t, out.Users, 2)
	assert.Equal(t, "u-nobody", out.Users[1].User.UserID, "an owner without a user record")
	out, err = w.svc.LookupChannel(w.ctx, chGone)
	require.NoError(t, err)
	assert.Nil(t, out.Channel)
	_, err = w.svc.LookupChannel(w.ctx, ChannelRef{Platform: "youtube"})
	assert.ErrorIs(t, err, ErrBadRequest)

	// Failures.
	w.u.findErr = errBoom
	_, err = w.svc.LookupEmail(w.ctx, "bob@example.com")
	assert.ErrorIs(t, err, errBoom)
	w.u.findErr = nil
	w.d.userErr = errBoom
	_, err = w.svc.LookupEmail(w.ctx, "bob@example.com")
	assert.ErrorIs(t, err, errBoom)
	w.d.userErr = nil
	w.u.err = errBoom
	_, err = w.svc.LookupEmail(w.ctx, "bob@example.com")
	assert.ErrorIs(t, err, errBoom)
	w.u.err = nil
	w.c.err = errBoom
	_, err = w.svc.LookupChannel(w.ctx, chBob)
	assert.ErrorIs(t, err, errBoom)
	_, err = w.svc.LookupEmail(w.ctx, "bob@example.com")
	assert.ErrorIs(t, err, errBoom, "a Space's channel read fails")

	none := NewService(w.db, Config{})
	_, err = none.LookupEmail(w.ctx, "bob@example.com")
	assert.ErrorIs(t, err, ErrUnavailable)
	_, err = none.LookupChannel(w.ctx, chBob)
	assert.ErrorIs(t, err, ErrUnavailable)

	// Without a Discounts port, and with more Spaces than are read.
	many := make([]string, MaxLookupSpaces+2)
	for i := range many {
		many[i] = "sp" + string(rune('a'+i))
	}
	w.u.people["u-bob"] = UserFacts{UserID: "u-bob", SpaceIDs: many}
	out, err = NewService(w.db, Config{Users: w.u}).LookupEmail(w.ctx, "bob@example.com")
	require.NoError(t, err)
	assert.Len(t, out.Users[0].Spaces, MaxLookupSpaces)
	assert.Nil(t, out.Users[0].DiscountClaim)
}

func TestSwitchesAndHelpers(t *testing.T) {
	sw := NewService(nil, Config{}).GetSwitches()
	assert.Equal(t, []string{}, sw.LiveVideoSpaceIDs)
	assert.Equal(t, []string{}, sw.UnpaidVideoSpaceIDs)
	sw = NewService(nil, Config{Switches: Switches{LiveVideoSpaceIDs: []string{"a"}, UnpaidVideoSpaceIDs: []string{"b"}}}).GetSwitches()
	assert.Equal(t, []string{"a"}, sw.LiveVideoSpaceIDs)
	assert.Equal(t, []string{"b"}, sw.UnpaidVideoSpaceIDs)

	assert.Equal(t, "", qnastageSpace(record.NewKeyWithID("shows", "x")))
	assert.Equal(t, "", qnastageSpace(record.NewKeyWithParentAndID(record.NewKeyWithID("other", "sp"), "ext", "qnastage")))
	nested := record.NewKeyWithParentAndID(record.NewKeyWithParentAndID(record.NewKeyWithID("root", "r"), "spaces", "sp"), "ext", "qnastage")
	assert.Equal(t, "", qnastageSpace(record.NewKeyWithParentAndID(nested, "shows", "s")))
	for _, bad := range []string{"", "@x", "x@", "a b@c", string(make([]byte, 255)) + "@x"} {
		_, err := NormalizeEmail(bad)
		assert.ErrorIs(t, err, ErrBadRequest, bad)
	}
}

// failingDB fails every read-only transaction after the first `after`
// ones, and every Get when getFails.
type failingDB struct {
	dal.DB
	after    int
	getFails bool
	n        int
}

func (d *failingDB) Get(ctx context.Context, r record.Record) error {
	if d.getFails {
		return errBoom
	}
	return d.DB.Get(ctx, r)
}

func (d *failingDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, opts ...dal.TransactionOption) error {
	d.n++
	if d.n > d.after {
		return errBoom
	}
	return d.DB.RunReadonlyTransaction(ctx, f, opts...)
}
