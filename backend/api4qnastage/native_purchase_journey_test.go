package api4qnastage

import (
	"context"
	"fmt"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	a "github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
	"net/http"
	"testing"
	"time"
)

func (h *syntheticHost) AudienceTier(ctx context.Context, tx dal.ReadTransaction, ref dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo) (string, error) {
	return (a.RecordedShowEvidence{Now: h.now, MaxAudienceAge: time.Hour}).AudienceTier(ctx, tx, ref, s)
}
func (h *syntheticHost) CheckFunding(ctx context.Context, tx dal.ReadTransaction, scope s.Scope, orderID, invoiceID, paymentID string) error {
	r, err := readRail(ctx, tx)
	if err != nil {
		return err
	}
	if h.order.Scope != scope || r.Payment == nil || r.OrderID != orderID || r.InvoiceID != invoiceID || r.PaymentID != paymentID {
		return s.ErrConflict
	}
	if r.Fenced {
		return s.ErrFundingRestricted
	}
	return nil
}
func (h *syntheticHost) PrepareGrant(ctx context.Context, tx dal.ReadwriteTransaction, o s.Order, invoice s.Invoice) (func() error, error) {
	r, err := readRail(ctx, tx)
	if err != nil {
		return nil, err
	}
	if r.Fenced || o != h.order || h.paid.OrderID != o.ID || h.paid.InvoiceID != invoice.ID || h.paid.PaymentID != invoice.PaymentID {
		return nil, s.ErrConflict
	}
	if r.Payment != nil {
		if r.PaymentID != invoice.PaymentID || r.InvoiceID != invoice.ID {
			return nil, s.ErrConflict
		}
		return func() error { return nil }, nil
	}
	paid := h.paid
	r.OrderID, r.InvoiceID, r.PaymentID, r.Payment = o.ID, invoice.ID, invoice.PaymentID, &paid
	return func() error { return tx.Set(ctx, record.NewRecordWithData(railKey(), &r)) }, nil
}
func (h *syntheticHost) PrepareStop(ctx context.Context, tx dal.ReadwriteTransaction, scope s.Scope, id string) (time.Time, func() error, error) {
	if scope != h.order.Scope || h.order.ID != id {
		return time.Time{}, nil, s.ErrConflict
	}
	if _, err := readRail(ctx, tx); err != nil {
		return time.Time{}, nil, err
	}
	return h.now(), func() error { return nil }, nil
}

type nativeReturnRunner struct {
	db dal.DB
	h  *syntheticHost
}

func (r nativeReturnRunner) RunAction(ctx context.Context, act exactlyonce.Action) (exactlyonce.Result, error) {
	scope := s.Scope{SpaceID: act.Refs["space"], PayerUserID: act.Refs["payer"]}
	id, rev := act.Refs["purchase"], act.Refs["rev"]
	b, err := r.h.actual.Read(ctx, scope)
	if err != nil {
		return exactlyonce.Result{}, err
	}
	lot, err := b.Find(scope, id)
	if err != nil {
		return exactlyonce.Result{}, err
	}
	if lot.Closed {
		if lot.Receipt == nil || lot.Receipt.Revision != rev {
			return exactlyonce.Result{}, exactlyonce.ErrRefused
		}
		return exactlyonce.Result{Outcome: exactlyonce.OutcomeProcessed}, nil
	}
	q, err := lot.QuoteReturn(r.h.now())
	if err != nil || q.Revision != rev || q.RefundCents <= 0 {
		return exactlyonce.Result{}, exactlyonce.ErrRefused
	}
	stopOrder := ""
	if lot.Offer.Recurring() {
		stopOrder = lot.OrderID
		if err := r.h.hosted.StopRenewal(ctx, stopOrder); err != nil {
			return exactlyonce.Result{}, err
		}
	}
	err = r.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ctx = wallets.WithTxScope(ctx)
		key := dal4qnastage.NewPurchaseKey(coretypes.SpaceID(scope.SpaceID), id)
		var row dbo4qnastage.PurchaseDbo
		if err := tx.Get(ctx, record.NewRecordWithData(key, &row)); err != nil {
			return err
		}
		if row.Closed {
			if row.ReturnReceipt == nil || row.ReturnReceipt.Revision != rev {
				return exactlyonce.ErrRefused
			}
			return nil
		}
		if err := r.h.CheckFunding(ctx, tx, scope, row.OrderID, id, row.PaymentID); err != nil {
			return err
		}
		plan, err := wallets.PlanMoves(ctx, tx, []wallets.SpaceWalletMove{{
			SpaceID: ownerPersonalSpace,
			Actor:   wallets.Person(scope.PayerUserID),
			Legs: []wallets.Leg{{
				Kind:           wallets.MoveCredit,
				Product:        "qnastage",
				Currency:       "EUR",
				Amount:         q.RefundCents,
				Operation:      "return",
				IdempotencyKey: hostedfundingdal.ReturnKey("qnastage", lot.PaymentID, "EUR"),
			}},
		}})
		if err != nil {
			return err
		}
		if stopOrder != "" {
			now := r.h.now()
			row.StoppedAt = &now
		}
		row.Closed = true
		row.PendingReturn = nil
		row.ReturnReceipt = &dbo4qnastage.PurchaseReturn{Revision: q.Revision, RefundCents: q.RefundCents, Remaining: q.Remaining}
		row.Revision++
		if err := tx.Set(ctx, record.NewRecordWithData(key, &row)); err != nil {
			return err
		}
		return wallets.WritePlan(ctx, tx, plan)
	})
	if err != nil {
		return exactlyonce.Result{}, err
	}
	return exactlyonce.Result{Outcome: exactlyonce.OutcomeProcessed}, nil
}

func TestNativePurchaseStoreJourney(t *testing.T) {
	registerQnAStageWallet(t)
	for _, scenario := range []string{"pack5", "weekly", "before-settlement", "grant-during-fence", "reserved-reversal", "live-reversal"} {
		plan := "pack5"
		if scenario == "weekly" {
			plan = "weekly"
		}
		t.Run(scenario, func(t *testing.T) {
			e := newEnv(t)
			ctx := t.Context()
			at := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
			h := &syntheticHost{db: e.db, now: e.clock.now}
			h.setupProvider(t, plan, at)
			u := dbo4userus.NewUserEntry(uidOwner)
			u.Data.ContactBase = briefs4contactus.ContactBase{ContactBrief: briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: "unknown", AgeGroup: "unknown", Names: &person.NameFields{FirstName: "Test"}}, Status: briefs4contactus.ContactStatusActive}
			u.Data.CountryID = with.UnknownCountryID
			u.Data.CreatedAt = at
			u.Data.CreatedBy = uidOwner
			u.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "test", RemoteAddr: "127.0.0.1"}}
			require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if err := tx.Insert(ctx, u.Record); err != nil {
					return err
				}
				return tx.Insert(ctx, record.NewRecordWithData(railKey(), &fixtureRail{}))
			}))
			services, err := a.NewServices(e.db, h, h, h.hosted, h, nativeReturnRunner{db: e.db, h: h}, e.clock.now)
			require.NoError(t, err)
			h.actual, h.service = services.Store, services.Commerce
			opts := options(e.clock, 3)
			opts.ShowEntries, opts.Happenings = journeyCalendar{e.cal}, e.cal
			ports := &videoStartPorts{videoRoomRehearsal: videoRoomRehearsal{clock: e.clock}}
			opts.ShowRoom, opts.Streamer, opts.TerminalRoom = ports, ports, ports
			opts.RoomMemberAccess = hostHTTPAuthority{}
			opts.PurchasedShows, opts.ShowPurchases = services.Bookings, services.Commerce
			opts.RequireAudienceOperator = func(_ context.Context, _ dal.ReadTransaction, uid string, staffSpace coretypes.SpaceID, role string) error {
				if uid != "pilot-operator" || staffSpace != "qnastage" || role != "audience_verifier" {
					return f.ErrForbidden
				}
				return nil
			}
			opts.RedemptionAudience = testRedemption(e.clock.now, true)
			opts.PurchaseAudienceCheckout = newTestAudienceCheckout(t, opts.ShowPurchases, h)
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
			post := func(path, body string) string { return e.must(http.MethodPost, path, uidOwner, body).Body.String() }
			e.clock.t = at
			post(PathPurchaseCheckout, confirmedPurchaseBody(t, e, plan, "order"))
			if scenario == "before-settlement" {
				h.revokeFunding(t)
				raw, sig := h.paidEvent(t)
				require.Error(t, h.hosted.HandleWebhook(ctx, raw, sig))
				book, err := services.Store.Read(ctx, h.order.Scope)
				require.NoError(t, err)
				require.Empty(t, book)
				return
			}
			if scenario == "grant-during-fence" {
				h.afterMissing = func() { h.completePayment(t) }
				h.revokeFunding(t)
			} else {
				h.completePayment(t)
			}
			book, err := services.Store.Read(ctx, h.order.Scope)
			require.NoError(t, err)
			require.Len(t, book, 1)
			key := dal4qnastage.NewPurchaseKey(spaceID, "in_one")
			getLot := func() *dbo4qnastage.PurchaseDbo {
				row := new(dbo4qnastage.PurchaseDbo)
				require.NoError(t, e.db.Get(ctx, record.NewRecordWithData(key, row)))
				return row
			}
			require.Equal(t, "order", getLot().OrderID)
			day := at.AddDate(0, 0, 1)
			day = time.Date(day.Year(), day.Month(), day.Day(), 18, 0, 0, 0, time.UTC)
			e.clock.t = day.Add(-time.Hour)
			id, code := e.plan(uidOwner, "rq-durable-00000001")
			post(PathEditShow, levelBody(id, "video"))
			slot := fmt.Sprintf(`"date":%q,"time":"18:00","timeZone":"UTC","utcOffset":"+00:00","durationMinutes":60`, day.Format("2006-01-02"))
			post(PathSetShowDate, dateBody(id, slot))
			confirmBody := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"channel":{"platform":"youtube","handle":"@example-channel"},"subscribers":999}`, spaceID, id)
			require.Equal(t, http.StatusForbidden, e.do(http.MethodPost, PathConfirmShowAudience, uidOwner, confirmBody).Code)
			require.Empty(t, e.storedShow(id).Level.Source)
			e.must(http.MethodPost, PathConfirmShowAudience, "pilot-operator", confirmBody)
			snapshot := e.storedShow(id).Level
			require.Equal(t, "up to 999", snapshot.Band)
			require.Equal(t, "pilot-operator", *snapshot.ConfirmedBy)
			e.must(http.MethodPost, PathConfirmShowAudience, "pilot-operator", confirmBody)
			require.Equal(t, snapshot, e.storedShow(id).Level)
			if scenario == "grant-during-fence" {
				require.True(t, getLot().Restricted)
				require.Equal(t, 409, e.do(http.MethodPost, PathPublishShow, uidOwner, refBody(id)).Code)
				require.Empty(t, e.storedShow(id).PurchaseID)
				return
			}
			post(PathPublishShow, refBody(id))
			require.Equal(t, "in_one", e.storedShow(id).PurchaseID)
			require.Equal(t, http.StatusConflict, e.do(http.MethodPost, PathConfirmShowAudience, "pilot-operator", confirmBody).Code)
			require.Equal(t, snapshot, e.storedShow(id).Level)
			require.Equal(t, 1, getLot().Reserved)
			list := func() string {
				return e.must(http.MethodGet, PathShowPurchases+"?spaceID="+string(spaceID), uidOwner, "").Body.String()
			}
			require.NotContains(t, list(), "refundEstimateCents")
			ref := fmt.Sprintf(`"spaceID":%q,"purchaseID":"in_one"`, spaceID)
			require.Equal(t, 409, e.do(http.MethodPost, PathQuoteShowReturn, uidOwner, "{"+ref+"}").Code)
			e.clock.t = day
			startBody := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmps://synthetic.invalid/live","key":"fixture"}}`, spaceID, id)
			if scenario == "reserved-reversal" {
				// Funding fence alone denies Start even before the local purchase
				// quarantine appears. Terminating a reservation remains safe.
				require.NoError(t, e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					r, err := readRail(ctx, tx)
					if err != nil {
						return err
					}
					r.Fenced = true
					return tx.Set(ctx, record.NewRecordWithData(railKey(), &r))
				}))
				require.False(t, getLot().Restricted)
				require.Equal(t, 409, e.do(http.MethodPost, PathStartVideoShow, uidOwner, startBody).Code)
				h.revokeFunding(t)
				post(PathCancelShow, refBody(id))
				require.Zero(t, getLot().Reserved)
				require.True(t, getLot().Restricted)
				return
			}
			post(PathStartVideoShow, startBody)
			if scenario == "live-reversal" {
				h.revokeFunding(t)
			}
			e.clock.t = day.Add(11 * time.Minute)
			post(PathEndShow, fmt.Sprintf(`{"code":%q}`, code))
			post(PathEndShow, fmt.Sprintf(`{"code":%q}`, code))
			require.Equal(t, 1, getLot().Delivered)
			require.Zero(t, getLot().Reserved)
			if scenario == "live-reversal" {
				require.True(t, getLot().Restricted)
				require.Equal(t, 409, e.do(http.MethodPost, PathQuoteShowReturn, uidOwner, "{"+ref+"}").Code)
				return
			}
			q := post(PathQuoteShowReturn, "{"+ref+"}")
			amount := int64(5600)
			if plan == "weekly" {
				amount = 1700
			}
			require.Contains(t, list(), fmt.Sprintf(`"refundEstimateCents":%d`, amount))
			require.Contains(t, q, fmt.Sprintf(`"refundCents":%d`, amount))
			body := "{" + ref + fmt.Sprintf(`,"requestID":"confirm","revision":"%d"}`, getLot().Revision)
			post(PathReturnShowPurchase, body)
			post(PathReturnShowPurchase, body)
			lot := getLot()
			require.True(t, lot.Closed)
			require.NotContains(t, list(), "refundEstimateCents")
			require.Nil(t, lot.PendingReturn)
			require.Equal(t, amount, lot.ReturnReceipt.RefundCents)
			// The return credits the payer's Personal Space the order froze,
			// never the show space.
			require.Equal(t, amount, qnastageBalance(t, e.db, ownerPersonalSpace))
			require.Zero(t, qnastageBalance(t, e.db, string(spaceID)))
			if plan == "weekly" {
				require.NotNil(t, lot.StoppedAt)
				require.Equal(t, 1, h.wire.stopped)
			}
		})
	}
}

// These regression fixtures explicitly import the original hosted-payment rail.
func (h *syntheticHost) VerifyLegacyRecurringPayment(_ context.Context, _ dal.ReadTransaction, o s.Order, i s.Invoice) error {
	if o != h.order || i.ID != h.paid.InvoiceID || i.PaymentID != h.paid.PaymentID || i.OrderID != h.admitted.ID || h.admitted.Interval == "" {
		return s.ErrConflict
	}
	return nil
}
func (h *syntheticHost) ApplyLegacyRecurringPayment(ctx context.Context, o s.Order, i s.Invoice, apply func(*s.Book) error) error {
	if err := h.VerifyLegacyRecurringPayment(ctx, nil, o, i); err != nil {
		return err
	}
	return h.ApplyPaid(ctx, o, i, apply)
}
