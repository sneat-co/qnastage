package facade4qnastage

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// existsOnceDB fails the first insert as a duplicate key, as a concurrent
// same-second opening's commit would.
type existsOnceDB struct {
	dal.DB
	failed bool
}

func (d *existsOnceDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, existsOnceTx{ReadwriteTransaction: tx, d: d})
	}, options...)
}

type existsOnceTx struct {
	dal.ReadwriteTransaction
	d *existsOnceDB
}

func (tx existsOnceTx) Insert(ctx context.Context, rec record.Record, opts ...dal.InsertOption) error {
	if !tx.d.failed {
		tx.d.failed = true
		return record.ErrRecordExists
	}
	return tx.ReadwriteTransaction.Insert(ctx, rec, opts...)
}

// A same-second concurrent opening is retried once and enters against one
// claim (Carbon 7); at the promised next-free instant the opening succeeds.
func TestOpenDemoRoomRetriesDuplicateAndBoundary(t *testing.T) {
	v := newDemoEnv(t)
	db := &existsOnceDB{DB: v.db}
	v.f.db = db
	v.openDemo(t)
	require.True(t, db.failed)
	require.NotEmpty(t, v.stored().DemoClaimID)

	w := newDemoEnv(t)
	w.clock.t = friStart.Add(-5 * time.Minute)
	seedClaim(t, w.db, organiser.UserID, w.clock.t.Add(-DemoAccountWindow), false) // expires exactly now
	require.NoError(t, w.enterRoom(fullOrganiser))
}

// Opening refusals for calendar, funding and the non-free, unfunded show.
func TestOpenDemoRoomFailsClosed(t *testing.T) {
	v := newDemoEnv(t)
	v.f.showEntries = nil
	require.ErrorIs(t, v.enterRoom(fullOrganiser), ErrCalendarUnavailable)
	w := newDemoEnv(t)
	s := w.stored()
	s.PurchaseID = "pack-1" // neither free nor funded by a single charge
	w.setRecord(dal4qnastage.NewShowKey(w.show), s)
	require.ErrorIs(t, w.enterRoom(fullOrganiser), ErrVideoNotAvailable)
	require.Empty(t, w.stored().DemoClaimID)
	// in a founder test Space the purchase gate admits it; the claim step
	// still refuses a demo that is neither free nor funded
	w.f.unpaidVideoSpaces = []coretypes.SpaceID{w.show.SpaceID}
	require.ErrorIs(t, w.enterRoom(fullOrganiser), ErrVideoNotAvailable)
}

// The paid demo's checkout serves and records the demo terms (L40); without
// them no paid demo is offered; the tier is not taken for a demo.
func TestPaidDemoTerms(t *testing.T) {
	v, port := newPaidDemoCheckout(t, true)
	quote, err := v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.NoError(t, err)
	require.Equal(t, "test-demo-terms-l40", quote.Terms.Version)
	req := OpenSingleShowCheckoutRequest{ShowRequest: testReq, Channel: quote.Channel, PriceCents: quote.PriceCents, Currency: quote.Currency, QuoteRevision: quote.QuoteRevision, Demo: true,
		Terms: SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms}}
	tiered := req
	tiered.Tier = "3"
	_, err = v.f.OpenSingleShowCheckout(t.Context(), organiser, tiered)
	require.ErrorIs(t, err, showpurchase.ErrPurchaseQuoteChanged)
	_, err = v.f.OpenSingleShowCheckout(t.Context(), organiser, req)
	require.NoError(t, err)
	require.Equal(t, "test-demo-terms-l40", v.readShow().Terms.Version)
	require.NotEmpty(t, port.prepared.Original.ProductRefs["consent"])
	_, err = v.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "") // the open charge keeps its demo consent
	require.NoError(t, err)

	w, _ := newPaidDemoCheckout(t, true)
	w.f.singleShowCheckout.DemoTerms = nil
	_, err = w.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, ErrVideoNotAvailable)
	bad := unitSingleTerms()
	bad.Version = ""
	w.f.singleShowCheckout.DemoTerms = &bad
	require.False(t, w.f.singleShowCheckout.valid())
	bad = unitSingleTerms()
	bad.TermsURL = "http://insecure.test/terms"
	require.False(t, bad.valid())
}

// SingleShowOfferTx quotes a tierless demo, refuses a tierless single show,
// and a demo quote checks the demo's caps and code without audience evidence.
func TestSingleShowOfferTxDemo(t *testing.T) {
	v, _ := newPaidDemoCheckout(t, true)
	quote := func(tier string, evidence ShowAudienceTier) (SingleShowOffer, error) {
		var offer SingleShowOffer
		err := v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			offer, err = v.f.SingleShowOfferTx(ctx, tx, organiser, testReq, tier, evidence)
			return err
		})
		return offer, err
	}
	offer, err := quote("", nil)
	require.NoError(t, err)
	require.True(t, offer.Demo)
	_, err = quote("x", nil)
	require.ErrorIs(t, err, ErrBadRequest)
	v.f.staffGrants.(*holdersFixture).holders[ParticipantRoleModerator] = []string{"a", "b", "c"}
	_, err = quote("", nil)
	require.ErrorIs(t, err, ErrDemoCohostLimit)
	v.f.staffGrants.(*holdersFixture).holders = map[string][]string{}
	s := v.readShow()
	s.Code = "bad"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	_, err = quote("", nil)
	require.ErrorIs(t, err, ErrInvalidState)

	r := newPaidPlan(t) // a priced single show
	run := func(tier string, evidence ShowAudienceTier) error {
		return r.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, err := r.f.SingleShowOfferTx(ctx, tx, organiser, testReq, tier, evidence)
			return err
		})
	}
	require.ErrorIs(t, run("", singleTierEvidence{tier: "0"}), ErrBadRequest)
	require.ErrorIs(t, run("0", nil), ErrVideoNotAvailable)
	_, err = r.f.QuoteSingleShowCheckout(t.Context(), organiser, testReq, "")
	require.ErrorIs(t, err, ErrVideoNotAvailable) // no checkout configured
}

// An outsider viewer whose call-in turn ended still watches (Carbon 6), and
// a legacy viewer (role and contact ports only) enters as viewer.
func TestViewerFallbacks(t *testing.T) {
	e, turns, roles, prompt := acceptedEnv(t)
	roles.roles[viewer1.UserID] = append(roles.roles[viewer1.UserID], ParticipantRoleViewer)
	e.clock.t = turns.turn.EndsAt.Add(time.Second) // the turn is over; speaker is still held
	var d RoomEntryDecision
	require.NoError(t, e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = e.f.RoomEntry(ctx, tx, testShow, viewer1.UserID)
		return err
	}))
	require.True(t, d.Allowed)
	require.Equal(t, RoomKindViewer, d.Kind)
	_ = prompt

	db := sneatcoretesting.NewMemoryDB()
	putShow(t, db, videoShow, &dbo4qnastage.ShowDbo{State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}})
	legacyRoles := fakeRoles{roles: map[string][]string{"u_plain": {ParticipantRoleViewer}}}
	f := NewFacade(db, Options{Roles: legacyRoles, SpaceRoles: &fakeSpaceRoles{roles: map[string][]string{"u_plain": {SpaceRoleContributor}}}, Contacts: allContacts()})
	d, err := f.RoomEntry(t.Context(), db, videoShow, "u_plain")
	require.NoError(t, err)
	require.Equal(t, RoomKindViewer, d.Kind)
	require.Equal(t, "c-plain", d.ContactID)
	require.True(t, f.holdsViewer(t.Context(), db, videoShow, "u_plain"))
	f.contacts = fakeContacts{ids: map[string]string{}, err: errFault}
	_, err = f.RoomEntry(t.Context(), db, videoShow, "u_plain")
	require.ErrorIs(t, err, errFault)
}

// Revoke refuses a text show and reports a missing or cancelled entry; the
// authority does not fall through for a plain member, validates member
// access, and reads show roles without the Space-roles port.
func TestRevokeAndAuthorityEdges(t *testing.T) {
	db, _, p, r := staffSeed(t)
	rv := &revokingFixture{staffFixture: p}
	f := NewFacade(db, Options{StaffGrants: rv, SpaceRoles: defaultSpaceRoles(), Roles: defaultRoles()})
	r.Role = ParticipantRoleViewer
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelText}})
	_, err := f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrInvalidState)
	putShow(t, db, testShow, &dbo4qnastage.ShowDbo{Code: r.Code, State: dbo4qnastage.ShowStateLive, Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo}})
	p.exists = false
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrShowEntryNotFound)
	p.exists, p.canceled = true, true
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.ErrorIs(t, err, ErrInvalidState)
	p.canceled, p.readErr = false, errFault
	_, err = f.RevokeStaffRoleByCode(t.Context(), organiser, r)
	require.Error(t, err)

	ctx := t.Context()
	plain := &Facade{roomMemberAccess: memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true, ContactID: "c"}, nil
	}), roomStaffAccess: staffReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomStaffAccess, error) {
		t.Fatal("a plain member fell through to the outsider reader")
		return RoomStaffAccess{}, nil
	})}
	var refusal staffGrantRefusal
	require.ErrorAs(t, plain.viewerGrantAuthority(ctx, db, testShow, Caller{UserID: "u"}, ParticipantRoleViewer), &refusal)
	invalid := &Facade{roomMemberAccess: memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{Member: true}, nil // a member without a contact
	})}
	var unavailable staffGrantUnavailable
	require.ErrorAs(t, invalid.viewerGrantAuthority(ctx, db, testShow, Caller{UserID: "u"}, ParticipantRoleViewer), &unavailable)
	rolesOnly := &Facade{roles: defaultRoles()}
	require.NoError(t, rolesOnly.viewerGrantAuthority(ctx, db, testShow, hostUser, ParticipantRoleViewer))
}

// An ended show without endedAt is refused, never a panic (Neon 4); a paid
// show delivered by time needs no destination observer (Carbon 10).
func TestDeliveryGuards(t *testing.T) {
	v, a := individualVideo(t)
	v.f.singleShowLifecycle.Cancellation = &testedServiceCancellation{funding: a, saved: map[string]p.DirectChargeCancelRequest{}}
	s := v.stored()
	now := v.clock.now()
	s.State, s.Usage, s.LiveAt, s.EndedAt = dbo4qnastage.ShowStateEnded, &dbo4qnastage.ShowUsage{}, &now, nil
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	require.ErrorIs(t, v.f.resolveIndividualDelivery(t.Context(), v.show), ErrInvalidState)
}

// A failed room close at a free demo's sweep end is retried on the count's
// pass, which also completes the claim (Neon 6).
func TestDemoSweepEndRetriedOnCount(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.noStreamReq())
	require.NoError(t, err)
	v.room.err = errFault
	v.clock.t = friStart.Add(12 * time.Minute)
	_, err = v.f.sweepShow(t.Context(), v.show, dbo4qnastage.ShowStateLive)
	require.Error(t, err)
	v.room.err = nil
	v.clock.t = v.stored().SweepAt.Add(time.Second)
	_, err = v.f.sweepShow(t.Context(), v.show, dbo4qnastage.ShowStateEnded)
	require.NoError(t, err)
	require.NotNil(t, claimOf(t, v).EndedAt)
	require.GreaterOrEqual(t, v.room.terminalCalls, 2)
	end := *claimOf(t, v).EndedAt
	require.NoError(t, v.f.completeDemoClaim(t.Context(), v.show, v.stored())) // a completed claim is kept
	require.Equal(t, end, *claimOf(t, v).EndedAt)
}

// Cancel of an opened demo rechecks the opener's authority in its
// transaction (Neon 7).
func TestCancelOpenedDemoRechecksAuthority(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	v.f.roomMemberAccess = memberReadFunc(func(context.Context, dal.ReadSession, dal4qnastage.ShowRef, string) (RoomMemberAccess, error) {
		return RoomMemberAccess{}, nil // no longer a member
	})
	_, err := v.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
	require.ErrorIs(t, err, ErrShowNotFound)
	require.Equal(t, dbo4qnastage.ShowStateScheduled, v.stored().State)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = v.f.CancelShow(ctx, organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
	require.Error(t, err) // the lock is not taken on a cancelled context
}

// The call-in port's "no role on this show" (Calendarius's caller denial,
// ErrForbidden here) is no role, not a failure: a revoked outsider viewer is
// refused, not answered 503; a role-less contact before a demo opens is not
// found, not 403. A real read failure stays an error.
func TestNoCallerRoleIsARefusal(t *testing.T) {
	e, _, roles, _ := acceptedEnv(t)
	decide := func(uid string) (RoomEntryDecision, error) {
		var d RoomEntryDecision
		err := e.db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
			d, err = e.f.RoomEntry(ctx, tx, testShow, uid)
			return err
		})
		return d, err
	}
	roles.readErr = ErrForbidden // the viewer role was revoked
	d, err := decide(viewer2.UserID)
	require.NoError(t, err)
	require.False(t, d.Allowed)
	require.Equal(t, RoomRefusedNotFound, d.Reason)
	roles.readErr = errFault
	_, err = decide(viewer2.UserID)
	require.ErrorIs(t, err, errFault)

	roles.readErr = ErrForbidden
	key := dal4qnastage.NewShowKey(testShow)
	s := readRecord[dbo4qnastage.ShowDbo](t, e.db, key)
	s.State, s.Level = dbo4qnastage.ShowStateScheduled, &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Demo: true}
	e.setRecord(key, s)
	require.ErrorIs(t, e.f.openDemoRoom(t.Context(), viewer2, testShow), ErrShowNotFound)
}

type legacyRolesStub struct {
	roles []string
	err   error
}

func (legacyRolesStub) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	return nil, nil
}
func (s legacyRolesStub) ParticipantRoles(context.Context, coretypes.SpaceID, string, string) ([]string, error) {
	return s.roles, s.err
}
func (legacyRolesStub) MemberContactID(context.Context, coretypes.SpaceID, string) (string, error) {
	return "contact-1", nil
}

// Under the legacy role port, "no role on this show" and a role list without
// viewer are both no viewer (""), not a failure; a real read error stays one.
func TestLegacyViewerContactNoRole(t *testing.T) {
	ask := func(s legacyRolesStub) (string, error) {
		f := &Facade{roles: s, contacts: s}
		return f.legacyViewerContact(t.Context(), testShow, "u")
	}
	id, err := ask(legacyRolesStub{err: ErrForbidden})
	require.NoError(t, err)
	require.Empty(t, id)
	id, err = ask(legacyRolesStub{roles: []string{"host"}})
	require.NoError(t, err)
	require.Empty(t, id)
	_, err = ask(legacyRolesStub{err: errFault})
	require.ErrorIs(t, err, errFault)
	id, err = ask(legacyRolesStub{roles: []string{ParticipantRoleViewer}})
	require.NoError(t, err)
	require.Equal(t, "contact-1", id)
}

// Cancel of an opened paid demo moves no money, so a reversed charge does not
// block the owner or admin from ending it.
func TestCancelOpenedPaidDemoNeedsNoFunding(t *testing.T) {
	v := newDemoEnv(t)
	v.openDemo(t)
	s := v.stored()
	s.Charge = &dbo4qnastage.ShowCharge{ID: "dc_reversed", State: "reversed"}
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	_, err := v.f.CancelShow(t.Context(), organiser, ShowRequest{SpaceID: v.show.SpaceID, ShowID: v.show.ShowID})
	require.NoError(t, err)
	require.Equal(t, dbo4qnastage.ShowStateEnded, v.stored().State)
}
