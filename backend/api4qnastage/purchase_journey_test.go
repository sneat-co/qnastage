// Cross-product organizer journey using an isolated test administration and provider.
package api4qnastage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	a "github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type syntheticHost struct {
	afterMissing    func()
	actual          *a.Store
	hosted          *p.TestHostedCheckout
	wire            *testTransport
	admitted        p.TestHostedOrder
	service         *s.Service
	deliveryPending bool
	walletFail      bool
	paid            p.TestHostedPayment

	db      dal.DB
	now     func() time.Time
	order   s.Order
	returns *p.PurchaseReturnService
	key     *record.Key
}

// ownerPersonalSpace is the payer's Personal Space: the order froze it as the
// paying wallet. It is never the show space (spaceID).
const ownerPersonalSpace = "ownerpersonal1"

// registerQnAStageWallet registers the host's qnastage:EUR wallet product, as
// sneat-go does at composition (one identical spec for every test).
func registerQnAStageWallet(t *testing.T) {
	t.Helper()
	require.NoError(t, p.RegisterWalletProducts(p.WalletProductSpec{Product: "qnastage", Currencies: []string{"EUR"}, TopUpAllowed: true}))
}

// qnastageBalance is space's qnastage:EUR wallet balance.
func qnastageBalance(t *testing.T, db dal.DB, space string) int64 {
	t.Helper()
	var card p.WalletBalanceCard
	require.NoError(t, db.RunReadonlyTransaction(t.Context(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		card, err = p.WalletBalanceTx(ctx, tx, space, "qnastage", "EUR")
		return err
	}))
	return card.Balance
}

// PayerWallet is the paying wallet the synthetic order froze.
func (h *syntheticHost) PayerWallet(_ context.Context, _ dal.ReadTransaction, scope s.Scope, orderID string) (p.WalletRef, error) {
	if scope != h.order.Scope || orderID != h.order.ID {
		return p.WalletRef{}, s.ErrConflict
	}
	return p.SpaceWalletRef(ownerPersonalSpace), nil
}

type fixtureRail struct {
	OrderID, InvoiceID, PaymentID string
	Fenced                        bool
	Payment                       *p.TestHostedPayment
}

func railKey() *record.Key { return record.NewKeyWithID("testPurchaseRail", "original") }
func readRail(ctx context.Context, tx dal.ReadTransaction) (r fixtureRail, err error) {
	err = tx.Get(ctx, record.NewRecordWithData(railKey(), &r))
	return
}

type fixtureState struct {
	BookJSON string
	Receipt  *p.PurchaseReturnQuote
}

func (h *syntheticHost) load(ctx context.Context, tx dal.ReadTransaction) (s.Book, *p.PurchaseReturnQuote, error) {
	var state fixtureState
	if err := tx.Get(ctx, record.NewRecordWithData(h.key, &state)); err != nil {
		return nil, nil, err
	}
	var b s.Book
	if err := json.Unmarshal([]byte(state.BookJSON), &b); err != nil {
		return nil, nil, err
	}
	rail, err := readRail(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if rail.Fenced {
		for i := range b {
			if b[i].ID == rail.InvoiceID {
				b[i].Restricted = true
			}
		}
	}
	if state.Receipt != nil {
		q := state.Receipt
		purchase, err := b.Find(h.order.Scope, q.Ref.PurchaseID)
		if err != nil {
			return nil, nil, err
		}
		purchase.Closed, purchase.Renewing, purchase.Pending = true, false, nil
		receipt := appQuote(*q)
		purchase.Receipt = &receipt
	}
	return b, state.Receipt, nil
}
func (h *syntheticHost) save(ctx context.Context, tx dal.ReadwriteTransaction, b s.Book) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return tx.Set(ctx, record.NewRecordWithData(h.key, &fixtureState{BookJSON: string(raw)}))
}
func (h *syntheticHost) OpenOrder(_ context.Context, scope s.Scope, key string, o s.Offer) (s.Order, error) {
	order := s.Order{ID: key, Scope: scope, Offer: o}
	if h.order.ID != "" && order != h.order {
		return s.Order{}, s.ErrConflict
	}
	h.order = order
	return order, nil
}
func (h *syntheticHost) Order(_ context.Context, id string) (s.Order, error) {
	if id != h.order.ID {
		return s.Order{}, s.ErrConflict
	}
	return h.order, nil
}
func (h *syntheticHost) ApplyPaid(ctx context.Context, _ s.Order, invoice s.Invoice, apply func(*s.Book) error) error {
	return h.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		b, receipt, err := h.load(ctx, tx)
		if err != nil {
			return err
		}
		r, err := readRail(ctx, tx)
		if err != nil {
			return err
		}
		if r.Fenced || (r.Payment != nil && (r.Payment.PaymentID != invoice.PaymentID || r.Payment.InvoiceID != invoice.ID)) {
			return s.ErrConflict
		}
		if err := apply(&b); err != nil {
			return err
		}
		if receipt != nil {
			return nil
		}
		r.OrderID, r.InvoiceID, r.PaymentID = invoice.OrderID, invoice.ID, invoice.PaymentID
		copy := h.paid
		r.Payment = &copy
		if err = tx.Set(ctx, record.NewRecordWithData(railKey(), &r)); err != nil {
			return err
		}
		return h.save(ctx, tx, b)
	})
}
func (h *syntheticHost) ReadAvailability(ctx context.Context, scope s.Scope, _ time.Time) (s.Book, error) {
	return h.Read(ctx, scope)
}

func (h *syntheticHost) Read(ctx context.Context, scope s.Scope) (b s.Book, err error) {
	if scope != h.order.Scope {
		return nil, s.ErrConflict
	}
	err = h.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		var e error
		b, _, e = h.load(ctx, tx)
		return e
	})
	return
}
func (h *syntheticHost) Checkout(ctx context.Context, order s.Order) (string, error) {
	raw, err := h.hosted.Open(ctx, order.ID)
	if errors.Is(err, p.ErrTestHostedExpired) {
		return "", s.ErrCheckoutExpiredUnpaid
	}
	return raw, err
}
func returnRef(scope s.Scope, id string) p.PurchaseReturnRef {
	return p.PurchaseReturnRef{ProductID: "qnastage", SpaceID: scope.SpaceID, PayerUserID: scope.PayerUserID, PurchaseID: id}
}
func appQuote(q p.PurchaseReturnQuote) s.Quote {
	return s.Quote{RefundCents: q.AmountMinor, Remaining: q.Remaining, Revision: q.Revision}
}
func (h *syntheticHost) Quote(ctx context.Context, scope s.Scope, id string) (s.Quote, error) {
	if err := h.verifyReturn(ctx, scope, id); err != nil {
		return s.Quote{}, err
	}
	q, e := h.returns.Quote(ctx, returnRef(scope, id))
	return appQuote(q), returnError(e)
}
func (h *syntheticHost) Confirm(ctx context.Context, scope s.Scope, id, key, revision string) (s.Quote, error) {
	return s.ConfirmPurchaseReturn(ctx, h, scope, id, revision)
}

// A completed receipt can be replayed if the provider later becomes unavailable.
func (h *syntheticHost) verifyReturn(ctx context.Context, scope s.Scope, id string) error {
	var paid *p.TestHostedPayment
	err := h.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		b, receipt, err := h.load(ctx, tx)
		if err != nil {
			return err
		}
		purchase, err := b.Find(scope, id)
		if err != nil {
			return err
		}
		if receipt != nil {
			return nil
		}
		if purchase.Restricted {
			return s.ErrConflict
		}
		rail, err := readRail(ctx, tx)
		if err != nil {
			return err
		}
		if rail.Payment == nil || rail.Payment.InvoiceID != id {
			return s.ErrConflict
		}
		paid = rail.Payment
		return nil
	})
	if err != nil || paid == nil {
		return err
	}
	return h.hosted.VerifyReturnEligible(ctx, *paid)
}
func (h *syntheticHost) Prepare(ctx context.Context, scope s.Scope, id, rev string) (intent s.ReturnIntent, err error) {
	if err := h.verifyReturn(ctx, scope, id); err != nil {
		return intent, err
	}
	ref := returnRef(scope, id)
	err = h.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		b, receipt, err := h.load(ctx, tx)
		if err != nil {
			return err
		}
		purchase, err := b.Find(scope, id)
		if err != nil {
			return err
		}
		intent.OrderID = purchase.OrderID
		if receipt != nil {
			if appQuote(*receipt).Revision != rev {
				return s.ErrConflict
			}
			intent.Quote, intent.Completed = appQuote(*receipt), true
			return nil
		}
		snap, err := h.LoadPurchaseReturn(ctx, tx, ref)
		if err != nil {
			return err
		}
		q, err := p.QuotePurchaseReturn(ref, snap.Terms)
		if err != nil {
			return returnError(err)
		}
		if q.Revision != rev {
			return s.ErrConflict
		}
		intent.Quote = appQuote(q)
		if err := purchase.PrepareReturn(intent.Quote, h.now()); err != nil {
			return err
		}
		intent.StopRenewal = purchase.Offer.Recurring()
		return h.save(ctx, tx, b)
	})
	return
}
func (h *syntheticHost) StopOrder(ctx context.Context, scope s.Scope, id string) error {
	if scope != h.order.Scope {
		return s.ErrConflict
	}
	if err := h.hosted.StopRenewal(ctx, id); err != nil {
		return err
	}
	return h.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		b, receipt, err := h.load(ctx, tx)
		if err != nil {
			return err
		}
		if receipt != nil {
			return nil
		}
		if err := b.StopOrder(scope, id, h.now()); err != nil {
			return err
		}
		return h.save(ctx, tx, b)
	})
}
func (h *syntheticHost) SettleReturn(ctx context.Context, scope s.Scope, id string, quote s.Quote) error {
	if err := h.verifyReturn(ctx, scope, id); err != nil {
		return err
	}
	ref := returnRef(scope, id)
	_, err := h.returns.Return(ctx, ref, p.PurchaseReturnQuote{Ref: ref, Currency: "EUR", Revision: quote.Revision, AmountMinor: quote.RefundCents, Remaining: quote.Remaining})
	return returnError(err)
}
func returnError(err error) error {
	if errors.Is(err, p.ErrPurchaseReturnReserved) || errors.Is(err, p.ErrPurchaseReturnChanged) || errors.Is(err, p.ErrPurchaseReturnZero) {
		return s.ErrConflict
	}
	return err
}
func (h *syntheticHost) Stop(ctx context.Context, scope s.Scope, orderID, key string) error {
	return h.StopOrder(ctx, scope, orderID)
}
func (h *syntheticHost) LoadPurchaseReturn(ctx context.Context, tx dal.ReadTransaction, ref p.PurchaseReturnRef) (snap p.PurchaseReturnSnapshot, err error) {
	b, receipt, err := h.load(ctx, tx)
	if err != nil {
		return snap, err
	}
	purchase, err := b.Find(s.Scope{SpaceID: ref.SpaceID, PayerUserID: ref.PayerUserID}, ref.PurchaseID)
	if err != nil || ref.ProductID != "qnastage" {
		return snap, s.ErrConflict
	}
	snap.Ref = ref
	snap.ClosedBy = receipt
	wallet, err := h.PayerWallet(ctx, tx, h.order.Scope, h.order.ID)
	if err != nil {
		return snap, err
	}
	snap.PayerWallet = &wallet
	if receipt != nil {
		return snap, nil
	}
	facts, err := purchase.ReturnFacts(h.now())
	if err != nil {
		return snap, err
	}
	kind := p.PurchaseReturnPack
	if facts.Recurring {
		kind = p.PurchaseReturnPeriod
	}
	snap.Terms = p.PurchaseReturnTerms{Kind: kind, Currency: "EUR", Revision: facts.Revision, PaidMinor: facts.PaidCents, UnitMinor: facts.SingleCents, Units: facts.Units, Used: facts.Delivered, Reserved: facts.Reserved}
	return snap, nil
}
func (h *syntheticHost) ClosePurchaseReturn(ctx context.Context, tx dal.ReadwriteTransaction, q p.PurchaseReturnQuote) error {
	return tx.Update(ctx, h.key, []update.Update{update.ByFieldName("Receipt", &q)})
}
func (h *syntheticHost) ReadForPublish(ctx context.Context, tx dal.ReadwriteTransaction, ref dal4qnastage.ShowRef, c f.Caller, _ *dbo4qnastage.ShowDbo) (f.Booking, error) {
	b, _, err := h.load(ctx, tx)
	return f.Booking{Scope: s.Scope{SpaceID: string(ref.SpaceID), PayerUserID: c.UserID}, Tier: "0", Book: b}, err
}
func (h *syntheticHost) ReadBooking(ctx context.Context, tx dal.ReadwriteTransaction, _ dal4qnastage.ShowRef) (f.Booking, error) {
	b, _, err := h.load(ctx, tx)
	return f.Booking{Scope: h.order.Scope, Tier: "0", PurchaseID: "in_one", Book: b}, err
}
func (h *syntheticHost) SaveBooking(ctx context.Context, tx dal.ReadwriteTransaction, _ dal4qnastage.ShowRef, b f.Booking) error {
	return h.save(ctx, tx, b.Book)
}
func (h *syntheticHost) Delivered(context.Context, dal.ReadwriteTransaction, dal4qnastage.ShowRef) (bool, error) {
	if h.deliveryPending {
		return false, s.ErrConflict
	}
	return true, nil
} // synthetic destination evidence
func TestOrganizerPaymentJourney(t *testing.T) {
	registerQnAStageWallet(t)
	for _, tc := range []struct {
		plan       string
		used       int
		refund     int64
		expiryStop bool
	}{
		{plan: "pack5", used: 3, refund: 1800},
		{plan: "pack10", used: 5, refund: 1500},
		{plan: "pack10"},
		{plan: "weekly", expiryStop: true},
		{plan: "weekly", used: 1, refund: 1700},
		{plan: "weekly", used: 2},
		{plan: "monthly", used: 3, refund: 3900},
		{plan: "pack5", used: 4},
	} {
		name := fmt.Sprintf("%s-%d-used", tc.plan, tc.used)
		if tc.expiryStop {
			name = "weekly-stop-after-expiry"
		}
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			ctx := t.Context()
			h := &syntheticHost{db: e.db, now: e.clock.now, key: record.NewKeyWithID("testShowPurchases", "only")}
			u := dbo4userus.NewUserEntry(uidOwner)
			u.Data.ContactBase = briefs4contactus.ContactBase{ContactBrief: briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: "unknown", AgeGroup: "unknown", Names: &person.NameFields{FirstName: "Test"}}, Status: briefs4contactus.ContactStatusActive}
			u.Data.CountryID = with.UnknownCountryID
			u.Data.CreatedAt = start
			u.Data.CreatedBy = uidOwner
			u.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "test", RemoteAddr: "127.0.0.1"}}
			require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if err := tx.Insert(ctx, u.Record); err != nil {
					return err
				}
				if err := tx.Set(ctx, record.NewRecordWithData(railKey(), &fixtureRail{})); err != nil {
					return err
				}
				return h.save(ctx, tx, s.Book{})
			}))
			paidAt := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
			h.setupProvider(t, tc.plan, paidAt)
			var err error
			h.returns, err = p.NewTransactionalPurchaseReturnService(e.db, h, func(ctx context.Context, tx dal.ReadwriteTransaction, space string, q p.PurchaseReturnQuote, key string) error {
				if h.walletFail {
					return errors.New("injected wallet transaction failure")
				}
				return p.PurchaseReturnCreditSpaceWallet(ctx, tx, space, q, key)
			})
			require.NoError(t, err)
			h.service, err = s.NewService(h, h, e.clock.now)
			require.NoError(t, err)
			booking, err := f.NewShowReservations(e.db, h)
			require.NoError(t, err)
			opts := options(e.clock, 3)
			opts.ShowEntries, opts.Happenings = journeyCalendar{e.cal}, e.cal
			ports := &videoStartPorts{videoRoomRehearsal: videoRoomRehearsal{clock: e.clock}}
			opts.ShowRoom, opts.Streamer, opts.TerminalRoom = ports, ports, ports
			opts.RoomMemberAccess = hostHTTPAuthority{}
			opts.PurchasedShows = booking
			opts.ShowPurchases = h.service
			opts.RedemptionAudience = testRedemption(e.clock.now, false)
			opts.PurchaseAudienceCheckout = newTestAudienceCheckout(t, opts.ShowPurchases, h)
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
			post := func(path, body string) string { return e.must(http.MethodPost, path, uidOwner, body).Body.String() }
			purchase := confirmedPurchaseBody(t, e, tc.plan, "order")
			if tc.plan == "weekly" {
				incomplete := opts
				incomplete.RoomMemberAccess = nil
				e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, incomplete)
				require.Equal(t, 409, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, purchase).Code)
				free := opts
				free.UnpaidVideoSpaces = append(free.UnpaidVideoSpaces, spaceID)
				e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, free)
				require.Equal(t, 409, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, purchase).Code)
				require.Zero(t, h.wire.opened)
				e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
			}
			require.Equal(t, 404, e.do(http.MethodPost, PathPurchaseCheckout, uidOutsider, purchase).Code)
			require.Contains(t, post(PathPurchaseCheckout, purchase), "checkout.stripe.com")
			require.Contains(t, e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String(), `"purchases":[]`)
			order := h.order
			require.Contains(t, post(PathPurchaseCheckout, purchase), "cs_test_order")
			require.Equal(t, 1, h.wire.opened)
			if tc.plan == "pack10" {
				session := h.wire.objects[testSession]
				session["status"] = "expired"
				require.Equal(t, 503, e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, purchase).Code)
				delete(session, "invoice")
				delete(session, "payment_intent")
				ended := e.do(http.MethodPost, PathPurchaseCheckout, uidOwner, purchase)
				require.Equal(t, 409, ended.Code)
				require.Contains(t, ended.Body.String(), "checkout_expired_unpaid")
				session["status"], session["invoice"], session["payment_intent"] = "open", "in_one", "pi_one"
			}
			h.completePayment(t)
			if tc.plan == "pack10" && tc.used == 0 {
				testRestrictedCleanup(t, e, h, paidAt)
				return
			}

			ref := fmt.Sprintf(`"spaceID":%q,"purchaseID":"in_one"`, spaceID)
			if tc.expiryStop {
				e.clock.t = paidAt.AddDate(0, 0, 29)
				listPath := PathShowBillingSubscriptions + "?spaceID=" + string(spaceID)
				require.Contains(t, e.must(http.MethodGet, listPath, uidOwner, "").Body.String(), `"renewing":true`)
				require.Contains(t, post(PathStopShowRenewal, "{"+ref+`,"requestID":"stop-expired"}`), `"renewing":false`)
				require.Equal(t, 1, h.wire.stopped)
				require.Contains(t, e.must(http.MethodGet, listPath, uidOwner, "").Body.String(), `"renewing":false`)
				return
			}
			for i := 0; i <= tc.used; i++ {
				day := paidAt.AddDate(0, 0, i+1)
				if tc.plan == "weekly" && i >= 2 {
					day = paidAt.AddDate(0, 0, 8)
				}
				if tc.plan == "monthly" && i >= 2 {
					day = paidAt.AddDate(0, i-1, 1)
				}
				day = time.Date(day.Year(), day.Month(), day.Day(), 18, 0, 0, 0, time.UTC)
				e.clock.t = day.Add(-time.Hour)
				id, code := e.plan(uidOwner, "rq-journey-"+fmt.Sprintf("%08d", i))
				post(PathEditShow, levelBody(id, "video"))
				slot := fmt.Sprintf(`"date":%q,"time":"18:00","timeZone":"UTC","utcOffset":"+00:00","durationMinutes":60`, day.Format("2006-01-02"))
				expiredSlot := strings.Replace(slot, day.Format("2006-01-02"), day.AddDate(2, 0, 0).Format("2006-01-02"), 1)
				if i == 0 {
					post(PathSetShowDate, dateBody(id, expiredSlot))
					require.Contains(t, e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(id)).Body.String(), "purchase_conflict")
					post(PathChangeShowDate, dateBody(id, slot))
				} else {
					post(PathSetShowDate, dateBody(id, slot))
				}
				post(PathPublishShow, refBody(id))
				post(PathPublishShow, refBody(id))
				require.Equal(t, 409, e.do(http.MethodPost, PathQuoteShowReturn, uidOwner, "{"+ref+"}").Code)
				if i == 0 {
					require.Contains(t, e.do(http.MethodPost, PathChangeShowDate, uidOwner, dateBody(id, expiredSlot)).Body.String(), "purchase_conflict")
					e.clock.t = day.AddDate(2, 0, 0)
					startBody := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmps://synthetic.invalid/live","key":"fixture"}}`, spaceID, id)
					require.Contains(t, e.do(http.MethodPost, PathStartVideoShow, uidOwner, startBody).Body.String(), "purchase_conflict")
					e.clock.t = day.Add(-time.Hour)
					post(PathCancelShow, refBody(id))
					continue
				}
				e.clock.t = day
				post(PathStartVideoShow, fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmps://synthetic.invalid/live","key":"fixture"}}`, spaceID, id))
				e.clock.t = day.Add(11 * time.Minute)
				endBody := fmt.Sprintf(`{"code":%q}`, code)
				if i == 1 && tc.plan == "weekly" {
					h.deliveryPending = true
					require.Equal(t, 409, e.do(http.MethodPost, PathEndShow, uidOwner, endBody).Code)
					e.clock.t = day.Add(13 * time.Minute)
					postLive := strings.ReplaceAll(PathLive, "{code}", code)
					e.must(http.MethodGet, postLive, "", "")
					af, err := e.api.getFacade(ctx)
					require.NoError(t, err)
					_, err = af.CountUsage(ctx, dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: id})
					require.NoError(t, err)
					require.NotNil(t, e.storedShow(id).SweepAt)
					h.deliveryPending = false
					_, err = e.api.SweepShows(ctx, e.clock.t)
					require.NoError(t, err)
					require.Nil(t, e.storedShow(id).SweepAt)
				} else {
					post(PathEndShow, endBody)
				}
				post(PathEndShow, endBody)
			}
			if tc.plan == "weekly" && tc.refund > 0 {
				roles := opts.SpaceRoles.(spaceRoles)
				previous := roles[uidOwner]
				delete(roles, uidOwner)
				billing := e.must(http.MethodGet, PathShowBillingSubscriptions+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
				require.Contains(t, billing, `"purchaseID":"in_one"`)
				require.NotContains(t, billing, "delivered")
				require.NotContains(t, billing, "available")
				require.Equal(t, 404, e.do(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Code)
				require.Equal(t, 409, e.do(http.MethodPost, PathStopShowRenewal, uidOutsider, "{"+ref+`,"requestID":"outsider"}`).Code)
				require.Contains(t, post(PathStopShowRenewal, "{"+ref+`,"requestID":"stop"}`), "false")
				roles[uidOwner] = previous
				e.clock.t = paidAt.AddDate(0, 0, 8)
				active := e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
				require.Contains(t, active, `"available":1`)
				require.Contains(t, active, `"renewing":false`)
				require.Contains(t, active, `"closed":false`)
			}
			if tc.plan == "monthly" {
				require.Zero(t, h.wire.stopped)
			}
			var q s.Quote
			require.NoError(t, json.Unmarshal([]byte(post(PathQuoteShowReturn, "{"+ref+"}")), &q))
			require.Equal(t, tc.refund, q.RefundCents)
			body := "{" + ref + `,"requestID":"confirm","revision":` + strconv.Quote(q.Revision) + "}"
			if tc.plan == "monthly" {
				bad := strings.Replace(body, strconv.Quote(q.Revision), `"stale"`, 1)
				require.Equal(t, 409, e.do(http.MethodPost, PathReturnShowPurchase, uidOwner, bad).Code)
				require.Zero(t, h.wire.stopped)
				h.walletFail = true
				require.Equal(t, 503, e.do(http.MethodPost, PathReturnShowPurchase, uidOwner, body).Code)
				require.Equal(t, 1, h.wire.stopped)
				require.Zero(t, qnastageBalance(t, e.db, ownerPersonalSpace))
				during, err := h.Read(ctx, h.order.Scope)
				require.NoError(t, err)
				require.NotNil(t, during[0].Pending)
				require.False(t, during[0].Closed)
				_, err = during.Reserve(h.order.Scope, "new-show", "0", e.clock.t, e.clock.t)
				require.ErrorIs(t, err, s.ErrConflict)
				h.walletFail = false
			}
			if tc.refund > 0 {
				post(PathReturnShowPurchase, body)
				post(PathReturnShowPurchase, body)
			} else {
				require.Equal(t, 409, e.do(http.MethodPost, PathReturnShowPurchase, uidOwner, body).Code)
			}
			if order.Offer.Recurring() && tc.refund > 0 {
				require.Equal(t, 1, h.wire.stopped)
			} else if order.Offer.Recurring() {
				require.Zero(t, h.wire.stopped)
			}
			// The return credits the payer's Personal Space, never the show space.
			require.Equal(t, tc.refund, qnastageBalance(t, e.db, ownerPersonalSpace))
			require.Zero(t, qnastageBalance(t, e.db, string(spaceID)))
			list := e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
			if tc.refund > 0 {
				require.Contains(t, list, `"closed":true`)
				require.Contains(t, list, `"available":0`)
			} else {
				require.Contains(t, list, `"closed":false`)
				if tc.plan == "pack5" {
					require.Contains(t, list, `"available":1`)
				} else {
					require.Contains(t, list, `"renewing":true`)
					require.Contains(t, list, `"scheduledGrants":["`)
				}
			}
			require.Contains(t, list, fmt.Sprintf(`"delivered":%d`, tc.used))
			if tc.plan == "pack5" && tc.refund == 0 {
				h.revokeFunding(t)
				require.Equal(t, 409, e.do(http.MethodPost, PathQuoteShowReturn, uidOwner, "{"+ref+"}").Code)
				list = e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
				require.Contains(t, list, `"restricted":true`)
				require.Contains(t, list, `"available":0`)
			}
			t.Logf("%s paid %d, delivered %d, canceled one booking, credited %d euro cents to the payer's Personal Space wallet", tc.plan, order.Offer.PaidCents, tc.used, tc.refund)
		})
	}
}

func testRestrictedCleanup(t *testing.T, e *env, h *syntheticHost, paidAt time.Time) {
	t.Helper()
	day := paidAt.AddDate(0, 0, 1)
	day = time.Date(day.Year(), day.Month(), day.Day(), 18, 0, 0, 0, time.UTC)
	e.clock.t = day.Add(-time.Hour)
	ids := []string{}
	for i := range 3 {
		id, _ := e.plan(uidOwner, fmt.Sprintf("rq-reversal-%08d", i))
		ids = append(ids, id)
		e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
		slot := fmt.Sprintf(`"date":%q,"time":"18:00","timeZone":"UTC","utcOffset":"+00:00","durationMinutes":60`, day.Format("2006-01-02"))
		e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, slot))
		e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	}
	e.clock.t = day
	e.must(http.MethodPost, PathStartVideoShow, uidOwner, fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmps://synthetic.invalid/live","key":"fixture"}}`, spaceID, ids[0]))
	h.revokeFunding(t)
	e.must(http.MethodPost, PathCancelShow, uidOwner, refBody(ids[1]))
	e.clock.t = day.AddDate(0, 0, 2)
	_, err := e.api.SweepShows(t.Context(), e.clock.t)
	require.NoError(t, err)
	require.Equal(t, dbo4qnastage.ShowStateEnded, e.storedShow(ids[0]).State)
	require.Equal(t, dbo4qnastage.ShowStateCancelled, e.storedShow(ids[1]).State)
	require.Equal(t, dbo4qnastage.ShowStateCancelled, e.storedShow(ids[2]).State)
	book, err := h.Read(t.Context(), h.order.Scope)
	require.NoError(t, err)
	sum := book[0].Summary(e.clock.t)
	require.True(t, sum.Restricted)
	require.Zero(t, sum.Reserved)
	require.Zero(t, sum.Available)
}

type journeyCalendar struct{ *calendar }

func (c journeyCalendar) CancelShowEntryBySystem(_ context.Context, _ dal.ReadwriteTransaction, show dal4qnastage.ShowRef, reason string) error {
	if reason != f.CancelReasonNoStart {
		return s.ErrInvalid
	}
	return c.change(show, true, nil, nil, func() { c.canceled[show.ShowID] = reason })
}
