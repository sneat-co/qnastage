package facade4qnastage

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
)

// Keep the fake host's booking inside the same DAL transaction as the show.
// It lets the tests observe failures after either participant has staged writes.
type reservationStore struct {
	publishErr, bindingErr, saveErr, evidenceErr error
	delivered                                    bool
	evidenceReads                                int
	seen                                         *dbo4qnastage.ShowDbo // the show ReadForPublish was given
}

func reservationKey(show dal4qnastage.ShowRef) *record.Key {
	return record.NewKeyWithParentAndID(dal4qnastage.NewShowKey(show), "testBooking", "booking")
}

func readReservation(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (Booking, error) {
	var b Booking
	err := tx.Get(ctx, record.NewRecordWithData(reservationKey(show), &b))
	return b, err
}

func (s *reservationStore) ReadForPublish(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, _ Caller, stored *dbo4qnastage.ShowDbo) (Booking, error) {
	s.seen = stored
	if s.publishErr != nil {
		return Booking{}, s.publishErr
	}
	return readReservation(ctx, tx, show)
}

func (s *reservationStore) ReadBooking(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (Booking, error) {
	if s.bindingErr != nil {
		return Booking{}, s.bindingErr
	}
	return readReservation(ctx, tx, show)
}

func (s *reservationStore) SaveBooking(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef, b Booking) error {
	if err := tx.Set(ctx, record.NewRecordWithData(reservationKey(show), &b)); err != nil {
		return err
	}
	return s.saveErr
}

func (s *reservationStore) Delivered(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (bool, error) {
	s.evidenceReads++
	return s.delivered, s.evidenceErr
}

type paidShowFixture struct {
	*videoEnv
	store *reservationStore
}

func newPaidPlan(t *testing.T) *paidShowFixture {
	t.Helper()
	e := newEnv(t)
	v := &videoEnv{env: e, show: testShow, room: &fakeShowRoom{}, stream: &fakeStreamer{}}
	e.calendar = newFakeCalendar(e.db)
	store := &reservationStore{}
	r, err := NewShowReservations(e.db, store)
	wantErr(t, err, nil)
	member := memberReadFunc(func(_ context.Context, _ dal.ReadSession, _ dal4qnastage.ShowRef, user string) (RoomMemberAccess, error) {
		if user != organiser.UserID {
			return RoomMemberAccess{}, nil
		}
		return RoomMemberAccess{Member: true, Owner: true, ContactID: "contact"}, nil
	})
	v.f = newFacade(e.db, Options{
		Now: e.clock.now, Roles: defaultRoles(), SpaceRoles: defaultSpaceRoles(),
		Happenings: e.calendar, ShowEntries: e.calendar, RoomMemberAccess: member,
		ShowRoom: v.room, TerminalRoom: v.room, Streamer: v.stream, PurchasedShows: r,
		RedemptionAudience: &RedemptionAudience{MaxAge: time.Minute, Resolver: redemptionResolver(func(_ context.Context, _ showpurchase.Scope, locator showpurchase.ChannelLocator) (showpurchase.VerifiedAudience, error) {
			return showpurchase.VerifiedAudience{Platform: locator.Platform, ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa", Handle: locator.Handle, Subscribers: 2_000, MeasuredAt: e.clock.now(), Source: "read"}, nil
		})},
	})
	k := dbo4qnastage.LevelVideo
	req := createReq(testRequestID)
	req.Level = &k
	req.Channel = &dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "studio_q"}
	_, _, err = v.f.CreateShow(t.Context(), organiser, req)
	wantErr(t, err, nil)
	_, err = v.f.SetShowDate(t.Context(), organiser, ShowDateRequest{ShowRequest: v.req().ShowRequest, Schedule: fri})
	wantErr(t, err, nil)
	scope := showpurchase.Scope{SpaceID: string(testShow.SpaceID), PayerUserID: organiser.UserID}
	offer, err := showpurchase.SelectOffer("pack5", "1")
	wantErr(t, err, nil)
	b := Booking{Scope: scope, Tier: offer.Tier}
	at := e.clock.now().AddDate(0, 0, -1)
	err = b.Book.ApplySettlement(showpurchase.Settlement{OrderID: "order", ID: "purchase", PaymentID: "payment", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: at.AddDate(1, 0, 0)})
	wantErr(t, err, nil)
	e.setRecord(reservationKey(testShow), &b)
	return &paidShowFixture{videoEnv: v, store: store}
}

func (v *paidShowFixture) booking() *Booking {
	return readRecord[Booking](v.t, v.db, reservationKey(v.show))
}

func (v *paidShowFixture) publish() {
	v.t.Helper()
	pub, err := v.f.PublishShow(v.t.Context(), organiser, v.req().ShowRequest)
	wantErr(v.t, err, nil)
	if pub.State != dbo4qnastage.ShowStateScheduled {
		v.t.Fatal(pub.State)
	}
	v.code = pub.Code
}

func (v *paidShowFixture) start() {
	v.t.Helper()
	v.clock.t = friStart
	p, err := v.f.StartVideoShow(v.t.Context(), organiser, v.req())
	wantErr(v.t, err, nil)
	if p.State != dbo4qnastage.ShowStateLive {
		v.t.Fatal(p.State)
	}
}

func TestPaidShowPublishAndRollback(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*paidShowFixture, *Booking)
		want  error
	}{
		{"checkout unavailable", func(v *paidShowFixture, _ *Booking) { v.f.terminalRoom = nil }, ErrVideoNotAvailable},
		{"lookup failure", func(v *paidShowFixture, _ *Booking) { v.store.publishErr = errFault }, errFault},
		{"wrong space", func(_ *paidShowFixture, b *Booking) { b.Scope.SpaceID = "other" }, ErrShowNotFound},
		{"wrong payer", func(_ *paidShowFixture, b *Booking) { b.Scope.PayerUserID = "other" }, ErrShowNotFound},
		{"no eligible unit", func(_ *paidShowFixture, b *Booking) { b.Book[0].Restricted = true }, showpurchase.ErrConflict},
		{"booking write failure", func(v *paidShowFixture, _ *Booking) { v.store.saveErr = errFault }, errFault},
		{"show write fails after reservation", func(v *paidShowFixture, _ *Booking) {
			v.setRecord(dal4qnastage.NewStampKey(stampIDOf(0)), &dbo4qnastage.StampDbo{})
			v.f.random = prefixReader(repeat(0, 20*const4qnastage.ShowCodeTries))
		}, ErrTryAgain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newPaidPlan(t)
			b := v.booking()
			tc.setup(v, b)
			v.setRecord(reservationKey(v.show), b)
			before := v.snapshot(reservationKey(v.show), entryKey(v.show))
			_, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest)
			wantErr(t, err, tc.want)
			after := v.snapshot(reservationKey(v.show), entryKey(v.show))
			if !maps.Equal(before, after) {
				t.Fatalf("failed publish changed stored state: before %v, after %v", before, after)
			}
		})
	}
	v := newPaidPlan(t)
	v.publish()
	v.publish()
	b := v.booking()
	if b.PurchaseID != b.Book[0].ID || len(b.Book[0].Uses) != 1 || b.Book[0].Uses[0] != (showpurchase.Use{ShowID: v.show.ShowID}) {
		t.Fatal(b)
	}
}

func TestPaidShowRejectsInvalidReservation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Booking)
		want error
	}{
		{"wrong space", func(b *Booking) { b.Scope.SpaceID = "other" }, ErrInvalidState},
		{"missing payer", func(b *Booking) { b.Scope.PayerUserID = "" }, ErrInvalidState},
		{"unknown purchase", func(b *Booking) { b.PurchaseID = "other" }, ErrInvalidState},
		{"wrong tier", func(b *Booking) { b.Tier = "5" }, ErrInvalidState},
		{"other show", func(b *Booking) { b.Book[0].Uses[0].ShowID = "other" }, ErrInvalidState},
		{"restricted", func(b *Booking) { b.Book[0].Restricted = true }, showpurchase.ErrConflict},
		{"pending", func(b *Booking) { b.Book[0].Pending = &showpurchase.Quote{} }, showpurchase.ErrConflict},
		{"closed", func(b *Booking) { b.Book[0].Closed = true }, showpurchase.ErrConflict},
		{"outside period", func(b *Booking) { b.Book[0].End = friStart }, showpurchase.ErrConflict},
		{"delivered", func(b *Booking) { b.Book[0].Uses[0].Delivered = true }, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newPaidPlan(t)
			v.publish()
			b := v.booking()
			tc.edit(b)
			v.setRecord(reservationKey(v.show), b)
			err := v.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return v.f.purchasedShows.CheckReserved(ctx, tx, v.show, friStart)
			})
			wantErr(t, err, tc.want)
		})
	}
}

type nilBookingRelease struct{ PurchasedShows }

func (nilBookingRelease) PrepareRelease(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (CallInRoleWrite, error) {
	return nil, nil
}

func TestPaidShowCancelRollbackAndRelease(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*paidShowFixture)
		want  error
	}{
		{"binding", func(v *paidShowFixture) { v.store.bindingErr = errFault }, errFault},
		{"missing release", func(v *paidShowFixture) { v.f.purchasedShows = nilBookingRelease{v.f.purchasedShows} }, ErrInvalidState},
		{"calendar", func(v *paidShowFixture) { v.calendar.failOn = "cancel" }, errFault},
		{"saving release", func(v *paidShowFixture) { v.store.saveErr = errFault }, errFault},
		{"already delivered", func(v *paidShowFixture) {
			b := v.booking()
			b.Book[0].Uses[0].Delivered = true
			v.setRecord(reservationKey(v.show), b)
		}, showpurchase.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := newPaidPlan(t)
			v.publish()
			tc.setup(v)
			before := v.snapshot(reservationKey(v.show), entryKey(v.show))
			_, err := v.f.CancelShow(t.Context(), organiser, v.req().ShowRequest)
			wantErr(t, err, tc.want)
			after := v.snapshot(reservationKey(v.show), entryKey(v.show))
			if !maps.Equal(before, after) {
				t.Fatalf("failed cancel changed stored state: before %v, after %v", before, after)
			}
		})
	}
	v := newPaidPlan(t)
	v.publish()
	_, err := v.f.CancelShow(t.Context(), organiser, v.req().ShowRequest)
	wantErr(t, err, nil)
	b := v.booking()
	if !b.Released || len(b.Book[0].Uses) != 0 || v.stored().State != dbo4qnastage.ShowStateCancelled || v.calendar.entry(t.Context(), v.show).Canceled == nil {
		t.Fatal("cancellation did not release both calendar and usage", b)
	}
}

func TestPaidShowResolutionAndReplay(t *testing.T) {
	for _, delivered := range []bool{true, false} {
		v := newPaidPlan(t)
		v.publish()
		v.start()
		v.clock.tick()
		v.store.evidenceErr = errFault
		_, err := v.f.EndShow(t.Context(), organiser, v.show)
		wantErr(t, err, errFault)
		if s := v.stored(); s.State != dbo4qnastage.ShowStateEnded || s.SweepAt == nil || v.booking().Book[0].Uses[0].Delivered {
			t.Fatal("failed evidence lookup must leave usage pending and terminal cleanup retryable")
		}
		v.store.evidenceErr = nil
		v.store.delivered = delivered
		_, err = v.f.EndShow(t.Context(), organiser, v.show)
		wantErr(t, err, nil)
		b := v.booking()
		if b.Released == delivered || (delivered && (len(b.Book[0].Uses) != 1 || !b.Book[0].Uses[0].Delivered)) || (!delivered && len(b.Book[0].Uses) != 0) {
			t.Fatal(b)
		}
		first := raw(t, v.db, reservationKey(v.show))
		v.store.evidenceErr = errFault
		_, err = v.f.EndShow(t.Context(), organiser, v.show)
		wantErr(t, err, nil)
		if raw(t, v.db, reservationKey(v.show)) != first || v.store.evidenceReads != 2 {
			t.Fatal("terminal replay changed or rechecked delivery")
		}
	}
}

func TestPaidShowRejectsInvalidResolution(t *testing.T) {
	v := newPaidPlan(t)
	r := v.f.purchasedShows
	err := r.ResolveEnded(t.Context(), dal4qnastage.ShowRef{SpaceID: v.show.SpaceID, ShowID: "missing"})
	wantErr(t, err, ErrShowNotFound)
	wantErr(t, r.ResolveEnded(t.Context(), v.show), ErrInvalidState)
	v.publish()
	s := v.stored()
	s.State = dbo4qnastage.ShowStateEnded
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	v.store.bindingErr = errFault
	wantErr(t, r.ResolveEnded(t.Context(), v.show), errFault)
	v.store.bindingErr = nil
	for _, tc := range []struct {
		name string
		edit func(*Booking)
		want error
	}{
		{"mismatched space", func(b *Booking) { b.Scope.SpaceID = "other" }, ErrInvalidState},
		{"missing payer", func(b *Booking) { b.Scope.PayerUserID = "" }, ErrInvalidState},
		{"mismatched purchase", func(b *Booking) { b.PurchaseID = "absent" }, showpurchase.ErrConflict},
		{"absent show", func(b *Booking) { b.Book[0].Uses[0].ShowID = "other" }, ErrInvalidState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := v.booking()
			original := v.booking()
			tc.edit(b)
			v.setRecord(reservationKey(v.show), b)
			wantErr(t, r.ResolveEnded(t.Context(), v.show), tc.want)
			v.setRecord(reservationKey(v.show), original)
		})
	}
}

func TestPaidShowPayerScopesAndCheckout(t *testing.T) {
	v := newPaidPlan(t)
	_, err := NewShowReservations(nil, v.store)
	wantErr(t, err, ErrInvalidState)
	_, err = NewShowReservations(v.db, nil)
	wantErr(t, err, ErrInvalidState)
	_, err = PayerScope(Caller{}, testShow.SpaceID)
	wantErr(t, err, ErrUnauthenticated)
	_, err = PayerScope(organiser, "")
	wantErr(t, err, ErrBadRequest)
	scope, err := PayerScope(viewer1, testShow.SpaceID)
	wantErr(t, err, nil)
	if scope.PayerUserID != viewer1.UserID || scope.SpaceID != string(testShow.SpaceID) {
		t.Fatal(scope)
	}
	_, err = v.f.PurchaseScope(t.Context(), organiser, "")
	wantErr(t, err, ErrBadRequest)
	_, err = v.f.PurchaseScope(t.Context(), viewer1, testShow.SpaceID)
	wantErr(t, err, ErrShowNotFound)
	scope, err = v.f.PurchaseScope(t.Context(), organiser, testShow.SpaceID)
	wantErr(t, err, nil)
	if scope != v.booking().Scope {
		t.Fatal(scope)
	}
	wantErr(t, v.f.CheckPurchaseCheckout(testShow.SpaceID), nil)
	for _, tc := range []struct {
		name    string
		disable func(*Facade)
	}{
		{"reservations", func(f *Facade) { f.purchasedShows = nil }},
		{"membership", func(f *Facade) { f.roomMemberAccess = nil }},
		{"calendar", func(f *Facade) { f.showEntries = nil }},
		{"room", func(f *Facade) { f.showRoom = nil }},
		{"terminal room", func(f *Facade) { f.terminalRoom = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newPaidPlan(t)
			tc.disable(fixture.f)
			wantErr(t, fixture.f.CheckPurchaseCheckout(testShow.SpaceID), ErrVideoNotAvailable)
		})
	}
	wantErr(t, newVideoEnv(t).f.CheckPurchaseCheckout(testShow.SpaceID), ErrVideoNotAvailable)
}

func TestPaidShowRescheduleAndStartChecks(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	date := ShowDateRequest{ShowRequest: v.req().ShowRequest, Schedule: fri}
	date.Schedule.Date = "2028-11-21"
	_, err := v.f.ChangeShowDate(t.Context(), organiser, date)
	wantErr(t, err, showpurchase.ErrConflict)
	if v.calendar.entry(t.Context(), v.show).Schedule != fri {
		t.Fatal("rejected date persisted")
	}
	date.Schedule = fri
	_, err = v.f.ChangeShowDate(t.Context(), organiser, date)
	wantErr(t, err, nil)
	b := v.booking()
	b.Book[0].End = friStart
	v.setRecord(reservationKey(v.show), b)
	v.clock.t = friStart.Add(-time.Minute)
	_, err = v.f.StartVideoShow(t.Context(), organiser, v.req())
	wantErr(t, err, showpurchase.ErrConflict)
	if len(v.stream.starts) != 0 || v.stored().State != dbo4qnastage.ShowStateScheduled {
		t.Fatal("show started outside its purchased period")
	}
}

// A host can back ReadBooking with a local cache: copying a Booking copies
// the Book slice header, leaving its purchases shared with the adapter.
type refreshingBookingStore struct {
	*reservationStore
	cache showpurchase.Book
}

func (s *refreshingBookingStore) ReadBooking(ctx context.Context, tx dal.ReadwriteTransaction, show dal4qnastage.ShowRef) (Booking, error) {
	b, err := s.reservationStore.ReadBooking(ctx, tx, show)
	s.cache = b.Book
	return b, err
}

func (s *refreshingBookingStore) Delivered(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (bool, error) {
	// Model a cache refresh during the destination lookup. By the time
	// delivery is confirmed the locally observed use is no longer reserved.
	s.cache[0].Uses = nil
	return true, nil
}

func TestPaidShowConflictingCachedEvidenceLeavesUsagePending(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	v.start()
	store := &refreshingBookingStore{reservationStore: v.store}
	r, err := NewShowReservations(v.db, store)
	wantErr(t, err, nil)
	v.f.purchasedShows = r
	v.store.saveErr = errFault // If attempted, saving would report a different error.
	before := raw(t, v.db, reservationKey(v.show))
	v.clock.tick()
	_, err = v.f.EndShow(t.Context(), organiser, v.show)
	wantErr(t, err, showpurchase.ErrConflict)
	if s := v.stored(); s.State != dbo4qnastage.ShowStateEnded || s.SweepAt == nil || raw(t, v.db, reservationKey(v.show)) != before {
		t.Fatal("inconsistent cached evidence must keep durable usage pending and eligible for retry")
	}
}

// A show a channel grant funds goes live only on the grant's channel: a
// pasted stream key is refused before anything starts.
func TestGrantFundedShowStaysOnItsChannel(t *testing.T) {
	v := newPaidPlan(t)
	v.publish()
	s := v.stored()
	s.PurchaseID = "fsg_CHANLGRANT"
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	at := v.clock.now()
	v.setRecord(dal4qnastage.NewFreeShowGrantKey(v.show.SpaceID, "CHANLGRANT"), &dbo4qnastage.FreeShowGrantDbo{
		CodeID: "CHANLGRANT", GrantedByUserID: "u-admin", ClaimantUserID: organiser.UserID,
		Target: dbo4qnastage.FreeShowTarget{Kind: "youtube", Platform: "youtube", ChannelID: "UCbob"}, Units: 1, Band: "0",
		Uses: []dbo4qnastage.PurchaseUse{}, Revision: 1, ClaimedAt: at, PeriodEnd: at.Add(time.Hour)})
	v.clock.t = friStart
	_, err := v.f.StartVideoShow(t.Context(), organiser, v.req())
	wantErr(t, err, ErrGrantChannel)
	if len(v.stream.starts) != 0 {
		t.Fatal("a grant-funded show streamed to a pasted key")
	}
}

// A plan's channel has no ID until go-live. When the caller holds a channel
// free-show grant on the show's platform, the reservation is given the
// grant's channel that is linked to the Space and whose verified handle is
// the show's, so that grant can fund it (several channels linked on the
// platform included). Without that proof the ID is "" (a stored one is never
// trusted). Without a channel grant the port is never asked. The stored show
// is not rewritten; a failing port fails the publish, writing nothing.
func TestPaidShowReservationSeesVerifiedChannel(t *testing.T) {
	link := func(v *paidShowFixture, ids ...string) {
		v.t.Helper()
		for _, id := range ids {
			wantErr(v.t, v.db.RunReadwriteTransaction(v.t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return LinkSpaceChannel(ctx, tx, v.show.SpaceID, dbo4qnastage.SpaceChannel{Platform: "youtube", ChannelID: id})
			}), nil)
		}
	}
	spentGrant := func(v *paidShowFixture, code, platform, id string, spend func(*dbo4qnastage.FreeShowGrantDbo)) {
		at := v.clock.now()
		g := &dbo4qnastage.FreeShowGrantDbo{
			CodeID: code, GrantedByUserID: "u-admin", ClaimantUserID: organiser.UserID,
			Target: dbo4qnastage.FreeShowTarget{Kind: platform, Platform: platform, ChannelID: id},
			Units:  2, Band: "1", Uses: []dbo4qnastage.PurchaseUse{}, Revision: 1, ClaimedAt: at, PeriodEnd: at.Add(dbo4qnastage.FreeShowGrantPeriod)}
		if spend != nil {
			spend(g)
		}
		v.setRecord(dal4qnastage.NewFreeShowGrantKey(v.show.SpaceID, code), g)
	}
	grant := func(v *paidShowFixture, code, platform, id string) { spentGrant(v, code, platform, id, nil) }
	bob := StreamChannel{Platform: "youtube", ChannelID: "UCbob", Handle: "@studio_q"}
	clips := StreamChannel{Platform: "youtube", ChannelID: "UCclips", Handle: "@clips"}
	down := &fakeChannels{listErr: errFault}

	for name, tc := range map[string]struct {
		setup func(*paidShowFixture)
		want  string
	}{
		"no grant: the port is never asked": {func(v *paidShowFixture) { link(v, "UCbob"); v.f.streamChannels = down }, ""},
		"another platform's grant":          {func(v *paidShowFixture) { grant(v, "TWITCHGRNT", "twitch", "tw1"); v.f.streamChannels = down }, ""},
		"verified": {func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			link(v, "UCbob")
			v.f.streamChannels = &fakeChannels{channels: []StreamChannel{bob}}
		}, "UCbob"},
		"two channels on the platform": {func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			link(v, "UCclips", "UCbob")
			v.f.streamChannels = &fakeChannels{channels: []StreamChannel{clips, bob}}
		}, "UCbob"},
		"the grant's channel not linked": {func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			link(v, "UCclips")
			v.f.streamChannels = down
		}, ""},
		"another handle": {func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			link(v, "UCbob")
			v.f.streamChannels = &fakeChannels{channels: []StreamChannel{{Platform: "youtube", ChannelID: "UCbob", Handle: "@other"}}}
		}, ""},
		"no port: no proof (no channel code is claimed then)": {func(v *paidShowFixture) { grant(v, "CHANLGRANT", "youtube", "UCbob"); link(v, "UCbob") }, ""},
		"a closed grant: the port is never asked": {func(v *paidShowFixture) {
			spentGrant(v, "CHANLGRANT", "youtube", "UCbob", func(g *dbo4qnastage.FreeShowGrantDbo) { g.Closed = true })
			link(v, "UCbob")
			v.f.streamChannels = down
		}, ""},
		"a used-up grant": {func(v *paidShowFixture) {
			spentGrant(v, "CHANLGRANT", "youtube", "UCbob", func(g *dbo4qnastage.FreeShowGrantDbo) {
				g.Units, g.Uses = 1, []dbo4qnastage.PurchaseUse{{ShowID: "other"}}
			})
			link(v, "UCbob")
			v.f.streamChannels = down
		}, ""},
		"a grant whose period ends before the show": {func(v *paidShowFixture) {
			spentGrant(v, "CHANLGRANT", "youtube", "UCbob", func(g *dbo4qnastage.FreeShowGrantDbo) { g.PeriodEnd = v.clock.now().Add(time.Hour) })
			link(v, "UCbob")
			v.f.streamChannels = down
		}, ""},
		"a stored ID is not trusted": {func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			s := readRecord[dbo4qnastage.ShowDbo](v.t, v.db, dal4qnastage.NewShowKey(v.show))
			s.Channel.ChannelID = "UCbob"
			v.setRecord(dal4qnastage.NewShowKey(v.show), s)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			v := newPaidPlan(t)
			tc.setup(v)
			v.publish()
			if v.store.seen == nil || v.store.seen.Channel.ChannelID != tc.want || v.store.seen.Channel.Handle != "studio_q" {
				t.Fatalf("reservation saw %+v, want ID %q", v.store.seen, tc.want)
			}
			if s := readRecord[dbo4qnastage.ShowDbo](t, v.db, dal4qnastage.NewShowKey(v.show)); tc.want != "" && s.Channel.ChannelID != "" {
				t.Fatalf("the show was rewritten: %+v", s.Channel)
			}
		})
	}

	for name, setup := range map[string]func(*paidShowFixture){
		"port down": func(v *paidShowFixture) {
			grant(v, "CHANLGRANT", "youtube", "UCbob")
			link(v, "UCbob")
			v.f.streamChannels = down
		},
		"grant read down": func(v *paidShowFixture) {
			v.setRecord(dal4qnastage.NewFreeShowGrantKey(v.show.SpaceID, "BADGRANT22"), map[string]any{"claimantUserID": organiser.UserID, "units": "not a number"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := newPaidPlan(t)
			setup(v)
			before := v.snapshot(reservationKey(v.show), entryKey(v.show))
			if _, err := v.f.PublishShow(t.Context(), organiser, v.req().ShowRequest); err == nil {
				t.Fatal("published without the channel's proof")
			}
			if after := v.snapshot(reservationKey(v.show), entryKey(v.show)); !maps.Equal(before, after) {
				t.Fatalf("failed publish changed stored state: before %v, after %v", before, after)
			}
			if v.store.seen != nil {
				t.Fatal("reserved without the channel's proof")
			}
		})
	}
}

func TestGrantChannelEdges(t *testing.T) {
	v := newPaidPlan(t)
	noChannel := &dbo4qnastage.ShowDbo{}
	wantErr(t, inTx(t, v.db, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		got, err := v.f.grantChannel(ctx, tx, organiser, v.show, noChannel, v.clock.now())
		if got != noChannel {
			t.Fatal("a show without a channel is as stored")
		}
		return err
	}), nil)
	err := inTx(t, spaceFaultDB{v.db}, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := v.f.verifiedGrantChannel(ctx, tx, organiser, v.show.SpaceID, dbo4qnastage.ShowChannel{Platform: "youtube"}, map[string]bool{"UCbob": true})
		return err
	})
	if err == nil || err.Error() != "space read down" {
		t.Fatal(err)
	}
}
