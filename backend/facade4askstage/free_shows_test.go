package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/admin4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type freeShowRoles struct {
	roles map[string][]string
	err   error
}

func (r freeShowRoles) SpaceRoles(_ context.Context, userID string, _ coretypes.SpaceID) ([]string, error) {
	return r.roles[userID], r.err
}

type freeShowChannels struct {
	facts map[admin4askstage.ChannelRef]admin4askstage.ChannelFacts
	err   error
}

func (c freeShowChannels) ReadChannels(_ context.Context, refs []admin4askstage.ChannelRef) (map[admin4askstage.ChannelRef]admin4askstage.ChannelFacts, error) {
	out := map[admin4askstage.ChannelRef]admin4askstage.ChannelFacts{}
	for _, r := range refs {
		if f, ok := c.facts[r]; ok {
			out[r] = f
		}
	}
	return out, c.err
}

type freeShowsWorld struct {
	t     *testing.T
	ctx   context.Context
	db    dal.DB
	svc   *discount4invitus.Service
	f     *Facade
	o     Options
	now   time.Time
	roles freeShowRoles
	chans freeShowChannels
	// who is what ClaimantEmail answers (set per call with as).
	who      FreeShowsClaimant
	whoErr   error
	whoAsked string // the user ID the last ClaimantEmail call named
}

// as sets the claimant's sign-in facts for the next claim.
func (w *freeShowsWorld) as(who FreeShowsClaimant) context.Context {
	w.who = who
	return w.ctx
}

var (
	ann   = Caller{UserID: "u-ann"}
	annID = FreeShowsClaimant{Email: "Ann@Example.com", EmailVerified: true}
	ytBob = admin4askstage.ChannelRef{Platform: "youtube", ChannelID: "UCbob"}
)

func newFreeShowsWorld(t *testing.T) *freeShowsWorld {
	w := &freeShowsWorld{t: t, db: sneatcoretesting.NewMemoryDB(), now: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
	w.ctx = facade.WithSneatDB(context.Background(), w.db)
	var err error
	w.svc, err = discount4invitus.NewService(discount4invitus.Config{IDKey: []byte(strings.Repeat("k", 32)), Now: func() time.Time { return w.now }})
	require.NoError(t, err)
	w.roles = freeShowRoles{roles: map[string][]string{"u-ann": {SpaceRoleOwner}, "u-bob": {SpaceRoleAdmin}}}
	w.chans = freeShowChannels{facts: map[admin4askstage.ChannelRef]admin4askstage.ChannelFacts{
		ytBob: {ChannelRef: ytBob, Verified: true, OwnerUserIDs: []string{"u-bob"}},
	}}
	w.o = Options{Now: func() time.Time { return w.now }, SpaceRoles: w.roles, FreeShows: w.svc, FirstPurchases: w.svc,
		StreamChannels: &fakeChannels{}, PurchasedShows: boundBookings{}, RedemptionAudience: &RedemptionAudience{MaxAge: time.Minute, Resolver: redemptionResolver(nil)},
		Admin: admin4askstage.Config{Channels: w.chans},
		ClaimantEmail: func(_ context.Context, userID string) (FreeShowsClaimant, error) {
			w.whoAsked = userID
			return w.who, w.whoErr
		}}
	w.f = NewFacade(w.db, w.o)
	return w
}

func (w *freeShowsWorld) code(target dbo4invitus.FreeShowsTarget) string {
	w.t.Helper()
	entry, err := w.svc.CreateFreeShows(w.ctx, dbo4invitus.AskStageProductID, "u-admin", target, 3, "2", func() dbmodels.RemoteClientInfo {
		return dbmodels.RemoteClientInfo{HostOrApp: "askstage", RemoteAddr: "server"}
	})
	require.NoError(w.t, err)
	return entry.ID
}

func (w *freeShowsWorld) grant(space coretypes.SpaceID, code string) *dbo4askstage.FreeShowGrantDbo {
	g := new(dbo4askstage.FreeShowGrantDbo)
	if err := w.db.Get(w.ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey(space, code), g)); err != nil {
		return nil
	}
	return g
}

func (w *freeShowsWorld) firstPurchase(uid string) *time.Time {
	var rec referral4invitus.Record
	require.NoError(w.t, w.db.Get(w.ctx, record.NewRecordWithData(referral4invitus.ProductRecordKey(uid, dbo4invitus.AskStageProductID), &rec)))
	return rec.FirstPurchaseAt
}

var annEmail = dbo4invitus.FreeShowsTarget{Kind: "email", Email: "ann@example.com"}

func TestClaimFreeShows_Email(t *testing.T) {
	w := newFreeShowsWorld(t)
	code := w.code(annEmail)
	req := ClaimFreeShowsRequest{Code: code, SpaceID: "spann"}

	_, err := w.f.ClaimFreeShows(w.as(FreeShowsClaimant{Email: "eve@example.com"}), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsEmailUnverified, "unverified: refused before the email is compared")
	w.whoErr = errors.New("auth down")
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, req)
	assert.EqualError(t, err, "auth down")
	w.whoErr = nil
	noEmail := w.o
	noEmail.ClaimantEmail = nil
	_, err = NewFacade(w.db, noEmail).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "no verified-email port")
	_, err = w.f.ClaimFreeShows(w.as(FreeShowsClaimant{Email: "ann@example.com"}), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsEmailUnverified, "the right email, not verified yet")
	_, err = w.f.ClaimFreeShows(w.as(FreeShowsClaimant{Email: "eve@example.com", EmailVerified: true}), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsNotYours, "another email")
	_, err = w.f.ClaimFreeShows(w.as(annID), Caller{UserID: "u-eve"}, req)
	assert.ErrorIs(t, err, ErrForbidden, "not the Space's owner or admin")

	got, err := w.f.ClaimFreeShows(w.as(annID), ann, req)
	require.NoError(t, err)
	assert.Equal(t, FreeShowsClaimed{Code: code, SpaceID: "spann", Units: 3, Band: "2", PeriodEnd: w.now.Add(dbo4askstage.FreeShowGrantPeriod),
		Target: dbo4askstage.FreeShowTarget{Kind: "email", Email: "ann@example.com"}}, got)
	g := w.grant("spann", code)
	require.NotNil(t, g)
	assert.Equal(t, "u-admin", g.GrantedByUserID)
	assert.Equal(t, "u-ann", g.ClaimantUserID)
	assert.Equal(t, w.now, *w.firstPurchase("u-ann"), "the claim is the first purchase (founder ruling)")

	again, err := w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: " " + strings.ToLower(code) + " ", SpaceID: "spann"})
	require.NoError(t, err, "a replay answers the same claim; a typed code is trimmed and upper-cased")
	assert.Equal(t, got, again)
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: code, SpaceID: "spother"})
	assert.ErrorIs(t, err, discount4invitus.ErrFreeShowsClaimed, "into another Space: claimed")
}

func TestClaimFreeShows_Channel(t *testing.T) {
	w := newFreeShowsWorld(t)
	code := w.code(dbo4invitus.FreeShowsTarget{Kind: "youtube", ChannelID: "UCbob"})
	bob := Caller{UserID: "u-bob"}
	req := ClaimFreeShowsRequest{Code: code, SpaceID: "spbob"}

	_, err := w.f.ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsNotYours, "not an owner of the channel")
	_, err = w.f.ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, req)
	assert.ErrorIs(t, err, ErrFreeShowsChannelNotLinked, "the Space has no link to the channel")

	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewSpaceRecordKey("spbob"), &dbo4askstage.SpaceDbo{
			Channels: []dbo4askstage.SpaceChannel{{Platform: "youtube", ChannelID: "UCbob"}}}))
	}))
	w.whoErr = errors.New("auth down") // a channel code never reads the email
	got, err := w.f.ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, req)
	w.whoErr = nil
	require.NoError(t, err)
	assert.Equal(t, dbo4askstage.FreeShowTarget{Kind: "youtube", Platform: "youtube", ChannelID: "UCbob"}, got.Target)

	// An unverified channel, a missing one, a failing read, no port.
	w.chans.facts[ytBob] = admin4askstage.ChannelFacts{ChannelRef: ytBob, OwnerUserIDs: []string{"u-bob"}}
	w.o.Admin.Channels = w.chans
	f := NewFacade(w.db, w.o)
	code2 := w.code(dbo4invitus.FreeShowsTarget{Kind: "youtube", ChannelID: "UCbob"})
	_, err = f.ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, ClaimFreeShowsRequest{Code: code2, SpaceID: "spbob"})
	assert.ErrorIs(t, err, ErrFreeShowsNotYours)
	code3 := w.code(dbo4invitus.FreeShowsTarget{Kind: "twitch", ChannelID: "404"})
	_, err = f.ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, ClaimFreeShowsRequest{Code: code3, SpaceID: "spbob"})
	assert.ErrorIs(t, err, ErrFreeShowsNotYours)
	w.o.Admin.Channels = freeShowChannels{err: errors.New("down")}
	_, err = NewFacade(w.db, w.o).ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, ClaimFreeShowsRequest{Code: code2, SpaceID: "spbob"})
	assert.EqualError(t, err, "down")
	w.o.Admin.Channels = nil
	_, err = NewFacade(w.db, w.o).ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, ClaimFreeShowsRequest{Code: code2, SpaceID: "spbob"})
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable)
	w.o.Admin.Channels, w.o.StreamChannels = w.chans, nil
	_, err = NewFacade(w.db, w.o).ClaimFreeShows(w.as(FreeShowsClaimant{}), bob, ClaimFreeShowsRequest{Code: code2, SpaceID: "spbob"})
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "no stream channel port: publish could never verify the channel")
}

// stubFreeShows wraps the real service: second rewrites the second read
// (the one in the claim's transaction); acceptErr fails the acceptance.
type stubFreeShows struct {
	FreeShows
	reads     int
	second    func(facade4invitus.InviteEntry) (facade4invitus.InviteEntry, error)
	acceptErr error
}

func (c *stubFreeShows) ReadFreeShowsTx(ctx context.Context, tx dal.ReadSession, id string) (facade4invitus.InviteEntry, error) {
	c.reads++
	entry, err := c.FreeShows.ReadFreeShowsTx(ctx, tx, id)
	if err == nil && c.reads > 1 && c.second != nil {
		return c.second(entry)
	}
	return entry, err
}

func (c *stubFreeShows) AcceptFreeShowsTx(ctx context.Context, tx dal.ReadwriteTransaction, e facade4invitus.InviteEntry, uid string, at time.Time) error {
	if c.acceptErr != nil {
		return c.acceptErr
	}
	return c.FreeShows.AcceptFreeShowsTx(ctx, tx, e, uid, at)
}

// spaceFaultDB fails reads of Space records inside read-write transactions.
type spaceFaultDB struct{ dal.DB }

func (d spaceFaultDB) RunReadwriteTransaction(ctx context.Context, fn dal.RWTxWorker, o ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return fn(ctx, spaceFaultTx{tx})
	}, o...)
}

type spaceFaultTx struct{ dal.ReadwriteTransaction }

func (t spaceFaultTx) Get(ctx context.Context, r record.Record) error {
	if r.Key().Parent() != nil && r.Key().Parent().Collection() == "spaces" {
		return errors.New("space read down")
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}

type markFailing struct{ FirstPurchaseRecorder }

func (markFailing) MarkFirstPurchase(context.Context, dal.ReadwriteTransaction, *discount4invitus.FirstDiscountState, time.Time) error {
	return errors.New("mark down")
}

type failingFirstPurchases struct{ FirstPurchaseRecorder }

func (failingFirstPurchases) ReadFirstDiscountTx(context.Context, dal.ReadwriteTransaction, string, string, string) (*discount4invitus.FirstDiscountState, error) {
	return nil, errors.New("d3 down")
}

func TestClaimFreeShows_Refusals(t *testing.T) {
	w := newFreeShowsWorld(t)
	code := w.code(annEmail)
	req := ClaimFreeShowsRequest{Code: code, SpaceID: "spann"}

	none := w.o
	none.FreeShows = nil
	_, err := NewFacade(w.db, none).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable)
	none = w.o
	none.PurchasedShows = nil
	_, err = NewFacade(w.db, none).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "no purchase reservation: a grant could fund no show")
	none = w.o
	none.PurchasedShows = (*showReservations)(nil)
	_, err = NewFacade(w.db, none).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "a typed nil is unbound")
	none = w.o
	none.FirstPurchases, none.FirstDiscounts = nil, nil
	assert.False(t, FreeShowsRedeemable(none), "a claim must record the first purchase")
	none.FirstDiscounts = w.svc
	assert.True(t, FreeShowsRedeemable(none), "the discount service records it")
	none = w.o
	none.RedemptionAudience = nil
	_, err = NewFacade(w.db, none).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "no redemption audience")
	none = w.o
	none.FirstPurchases = nil
	_, err = NewFacade(w.db, none).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrFreeShowsUnavailable, "a claim must record the first purchase")

	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: "bad", SpaceID: "spann"})
	assert.ErrorIs(t, err, discount4invitus.ErrFreeShowsNotFound, "a mistyped code is no such code")
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: code, SpaceID: "Bad Space"})
	assert.ErrorIs(t, err, ErrBadRequest)
	roles := w.o
	roles.SpaceRoles = freeShowRoles{err: errors.New("roles down")}
	_, err = NewFacade(w.db, roles).ClaimFreeShows(w.as(annID), ann, req)
	assert.EqualError(t, err, "roles down")
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: "ZZZZZZZZZZ", SpaceID: "spann"})
	assert.ErrorIs(t, err, discount4invitus.ErrFreeShowsNotFound)

	stub := func(o Options, st *stubFreeShows) *Facade {
		st.FreeShows = w.svc
		o.FreeShows = st
		return NewFacade(w.db, o)
	}
	changed := func(e facade4invitus.InviteEntry) (facade4invitus.InviteEntry, error) {
		e.Data.TargetIDs[1] = "email:eve@example.com"
		return e, nil
	}
	_, err = stub(w.o, &stubFreeShows{second: changed}).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrTryAgain, "the code changed between the reads")
	_, err = stub(w.o, &stubFreeShows{second: func(facade4invitus.InviteEntry) (facade4invitus.InviteEntry, error) {
		return facade4invitus.InviteEntry{}, errors.New("read down")
	}}).ClaimFreeShows(w.as(annID), ann, req)
	assert.EqualError(t, err, "read down")
	_, err = stub(w.o, &stubFreeShows{second: func(e facade4invitus.InviteEntry) (facade4invitus.InviteEntry, error) {
		e.Data.GrantUnits = 0
		return e, nil
	}}).ClaimFreeShows(w.as(annID), ann, req)
	assert.ErrorIs(t, err, ErrBadRequest, "an invalid grant is not written")
	_, err = stub(w.o, &stubFreeShows{acceptErr: errors.New("accept down")}).ClaimFreeShows(w.as(annID), ann, req)
	assert.EqualError(t, err, "accept down")

	// A concurrent claim by the same caller into the same Space: answered.
	raced := w.code(annEmail)
	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		g := &dbo4askstage.FreeShowGrantDbo{CodeID: raced, GrantedByUserID: "u-admin", ClaimantUserID: "u-ann", Target: dbo4askstage.FreeShowTarget{Kind: "email", Email: "ann@example.com"},
			Units: 3, Band: "2", Uses: []dbo4askstage.PurchaseUse{}, Revision: 1, ClaimedAt: w.now, PeriodEnd: w.now.Add(time.Hour)}
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spann", raced), g))
	}))
	got, err := stub(w.o, &stubFreeShows{second: func(facade4invitus.InviteEntry) (facade4invitus.InviteEntry, error) {
		return facade4invitus.InviteEntry{}, discount4invitus.ErrFreeShowsClaimed
	}}).ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: raced, SpaceID: "spann"})
	require.NoError(t, err)
	assert.Equal(t, raced, got.Code)

	// A channel code: the Space record can't be read.
	chCode := w.code(dbo4invitus.FreeShowsTarget{Kind: "youtube", ChannelID: "UCbob"})
	_, err = NewFacade(spaceFaultDB{w.db}, w.o).ClaimFreeShows(w.as(FreeShowsClaimant{}), Caller{UserID: "u-bob"}, ClaimFreeShowsRequest{Code: chCode, SpaceID: "spbob"})
	assert.EqualError(t, err, "space read down")

	// The first purchase can't be written.
	mark := w.o
	mark.FirstPurchases = markFailing{w.svc}
	_, err = NewFacade(w.db, mark).ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: w.code(annEmail), SpaceID: "spann"})
	assert.EqualError(t, err, "mark down")

	d3 := w.o
	d3.FirstPurchases = failingFirstPurchases{w.svc}
	_, err = NewFacade(w.db, d3).ClaimFreeShows(w.as(annID), ann, req)
	assert.EqualError(t, err, "d3 down")

	// A grant already stored for the code (insert fails).
	dup := w.code(annEmail)
	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		g := &dbo4askstage.FreeShowGrantDbo{CodeID: dup, GrantedByUserID: "u", ClaimantUserID: "u-x", Target: dbo4askstage.FreeShowTarget{Kind: "email", Email: "x@y.z"},
			Units: 1, Band: "0", Uses: []dbo4askstage.PurchaseUse{}, Revision: 1, ClaimedAt: w.now, PeriodEnd: w.now.Add(time.Hour)}
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spann", dup), g))
	}))
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: dup, SpaceID: "spann"})
	assert.Error(t, err)

	// A replay by someone else is refused as claimed.
	claimedCode := w.code(annEmail)
	w.whoAsked = ""
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: claimedCode, SpaceID: "spann"})
	require.NoError(t, err)
	assert.Equal(t, "u-ann", w.whoAsked, "the email is the caller's, by user ID")
	_, err = w.f.ClaimFreeShows(w.as(annID), Caller{UserID: "u-bob"}, ClaimFreeShowsRequest{Code: claimedCode, SpaceID: "spann"})
	assert.ErrorIs(t, err, discount4invitus.ErrFreeShowsClaimed)

	// A replay whose grant read fails, or whose stored grant is invalid, is
	// the server's fault, never "claimed".
	_, err = NewFacade(readFaultDB{DB: w.db, failAfter: 1, n: new(int)}, w.o).ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: claimedCode, SpaceID: "spann"})
	assert.EqualError(t, err, "read down")
	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spann", claimedCode),
			map[string]any{"codeID": claimedCode, "claimantUserID": "u-ann", "units": 0}))
	}))
	_, err = w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: claimedCode, SpaceID: "spann"})
	require.Error(t, err)
	assert.NotErrorIs(t, err, discount4invitus.ErrFreeShowsClaimed)
	assert.Contains(t, err.Error(), "is invalid")
}

// readFaultDB fails read-only transactions after the first failAfter.
type readFaultDB struct {
	dal.DB
	failAfter int
	n         *int
}

func (d readFaultDB) RunReadonlyTransaction(ctx context.Context, fn dal.ROTxWorker, o ...dal.TransactionOption) error {
	if *d.n >= d.failAfter {
		return errors.New("read down")
	}
	*d.n++
	return d.DB.RunReadonlyTransaction(ctx, fn, o...)
}

func TestGrantChannelGate(t *testing.T) {
	w := newFreeShowsWorld(t)
	show := dal4askstage.ShowRef{SpaceID: "spbob", ShowID: "sh_a"}
	at := w.now
	seed := func(code string, target dbo4askstage.FreeShowTarget) {
		require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spbob", code), &dbo4askstage.FreeShowGrantDbo{
				CodeID: code, GrantedByUserID: "u-admin", ClaimantUserID: "u-bob", Target: target, Units: 1, Band: "0",
				Uses: []dbo4askstage.PurchaseUse{}, Revision: 1, ClaimedAt: at, PeriodEnd: at.Add(time.Hour)}))
		}))
	}
	seed("EMAILGRANT", dbo4askstage.FreeShowTarget{Kind: "email", Email: "bob@example.com"})
	seed("CHANLGRANT", dbo4askstage.FreeShowTarget{Kind: "youtube", Platform: "youtube", ChannelID: "UCbob"})
	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var g dbo4askstage.FreeShowGrantDbo // EMAILGRANT's body under another key
		if err := tx.Get(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spbob", "EMAILGRANT"), &g)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(dal4askstage.NewFreeShowGrantKey("spbob", "SWAPPEDGRA"), &g))
	}))
	failing := errors.New("get down")
	require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		err := grantChannelGate(ctx, getFaultTx{tx, failing}, show, &dbo4askstage.ShowDbo{PurchaseID: "fsg_CHANLGRANT"}, VideoStartRequest{DestinationIDs: []string{"dest1"}})
		assert.ErrorIs(t, err, failing)
		return nil
	}))
	saved := []string{"dest1"}
	gate := func(purchaseID string, asked VideoStartRequest) error {
		var err error
		require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			err = grantChannelGate(ctx, tx, show, &dbo4askstage.ShowDbo{PurchaseID: purchaseID}, asked)
			return nil
		}))
		return err
	}
	bobCh := &ChannelChoice{Platform: "youtube", ChannelID: "UCbob"}
	assert.NoError(t, gate("in_paid", VideoStartRequest{DestinationIDs: saved}), "not a grant")
	assert.NoError(t, gate("fsg_CHANLGRANT", VideoStartRequest{}), "no stream")
	assert.NoError(t, gate("fsg_EMAILGRANT", VideoStartRequest{Target: &StreamTarget{}}), "an email grant: any channel")
	assert.NoError(t, gate("fsg_CHANLGRANT", VideoStartRequest{Channel: bobCh, DestinationIDs: saved}))
	assert.ErrorIs(t, gate("fsg_CHANLGRANT", VideoStartRequest{Channel: bobCh, Target: &StreamTarget{}}), ErrGrantChannel, "a pasted key")
	assert.ErrorIs(t, gate("fsg_CHANLGRANT", VideoStartRequest{Channel: &ChannelChoice{Platform: "youtube", ChannelID: "UCother"}, DestinationIDs: saved}), ErrGrantChannel)
	assert.ErrorIs(t, gate("fsg_CHANLGRANT", VideoStartRequest{DestinationIDs: saved}), ErrGrantChannel, "no channel named")
	for name, id := range map[string]string{"missing": "fsg_MISSINGGRA", "not a code": "fsg_", "swapped": "fsg_SWAPPEDGRA"} {
		err := gate(id, VideoStartRequest{DestinationIDs: saved})
		require.Error(t, err, name)
		assert.False(t, record.IsNotFound(err), "%s: a broken invariant, never 'no such show'", name)
	}
}

type getFaultTx struct {
	dal.ReadwriteTransaction
	err error
}

func (t getFaultTx) Get(context.Context, record.Record) error { return t.err }

// boundBookings is a bound purchase reservation: the claim only checks it is.
type boundBookings struct{ PurchasedShows }

func TestDiscountHeldNilState(t *testing.T) {
	assert.False(t, discountHeld(nil, time.Now()))
}

// A claimant holding a live reserved first-purchase discount (an open
// discounted checkout) can not claim: the claim would be the first purchase
// and that checkout's payment would still consume the discount (no
// stacking). The checkout stays payable ReleaseSkew past its hold, so the
// claim waits that long too. A released claim does not block.
func TestClaimFreeShows_DiscountHeld(t *testing.T) {
	for name, tc := range map[string]struct {
		status  string
		expires time.Duration
		refused bool
	}{
		"reserved, live":               {dbo4invitus.DiscountClaimReserved, time.Hour, true},
		"reserved, hold ended":         {dbo4invitus.DiscountClaimReserved, 0, true},
		"reserved, within ReleaseSkew": {dbo4invitus.DiscountClaimReserved, -showpurchase.ReleaseSkew + time.Second, true},
		"reserved, past ReleaseSkew":   {dbo4invitus.DiscountClaimReserved, -showpurchase.ReleaseSkew, false},
		"released":                     {dbo4invitus.DiscountClaimReleased, time.Hour, false},
	} {
		for _, desk := range []bool{false, true} { // discounts off (the marker) and on (the desk)
			t.Run(fmt.Sprintf("%s, desk %v", name, desk), func(t *testing.T) {
				w := newFreeShowsWorld(t)
				if desk {
					w.o.FirstDiscounts, w.o.ChannelDiscounts = w.svc, &channelFake{claims: map[string]ChannelDiscountClaim{}}
					w.f = NewFacade(w.db, w.o)
					require.NotNil(t, w.f.discounts)
				}
				code := w.code(annEmail)
				claim := &dbo4invitus.DiscountClaim{
					Kind: dbo4invitus.DiscountKindVoucher, CodeID: "VOUCHER222", ReferrerUserID: "u-cara", PayerUserID: "u-ann",
					Channel: dbo4invitus.DiscountChannel{Platform: "youtube", ChannelID: "UCann"}, SpaceID: "spann",
					AmountOffMinor: 1500, ListMinor: 2900, PaidMinor: 1400, Units: 1,
					Rail: dbo4invitus.DiscountRailHosted, ChargeRef: "ch1", Status: tc.status,
					ReservedAt: w.now.Add(-time.Hour), ExpiresAt: w.now.Add(tc.expires),
				}
				if tc.status == dbo4invitus.DiscountClaimReleased {
					at := w.now.Add(-time.Minute)
					claim.ReleasedAt = &at
				}
				require.NoError(t, w.db.RunReadwriteTransaction(w.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					return tx.Set(ctx, record.NewRecordWithData(referral4invitus.ProductRecordKey("u-ann", dbo4invitus.AskStageProductID),
						&referral4invitus.Record{DiscountClaim: claim}))
				}))
				_, err := w.f.ClaimFreeShows(w.as(annID), ann, ClaimFreeShowsRequest{Code: code, SpaceID: "spann"})
				if tc.refused {
					assert.ErrorIs(t, err, ErrFreeShowsDiscountHeld)
					assert.Nil(t, w.grant("spann", code), "nothing is written")
					assert.Nil(t, w.firstPurchase("u-ann"))
					return
				}
				require.NoError(t, err)
				assert.Equal(t, w.now, *w.firstPurchase("u-ann"))
			})
		}
	}
}
