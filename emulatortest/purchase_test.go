//go:build emulator

package emulatortest

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/hostedfundingdal"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	store "github.com/sneat-co/qnastage/backend/purchase4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type emulatorFunding struct {
	order     s.Order
	invoice   s.Invoice
	at        time.Time
	stopped   bool
	reference string
}

// These ports stand in only for the channel and payment providers. QnAStage
// performs quote signing, admission, reference validation and settlement.
var purchaseChannel = s.ChannelLocator{Platform: "youtube", Handle: "@pilot"}

const purchaseChannelID = "UCaaaaaaaaaaaaaaaaaaaaaa"
const merchant = "acct_emulator"

func (e *emulatorFunding) ResolvePurchaseAudience(_ context.Context, scope s.Scope, locator s.ChannelLocator) (s.VerifiedAudience, error) {
	if scope != e.order.Scope || locator != purchaseChannel {
		return s.VerifiedAudience{}, s.ErrAudienceUnverified
	}
	return s.VerifiedAudience{Platform: locator.Platform, Handle: locator.Handle, ChannelID: purchaseChannelID,
		Subscribers: 900, Source: "read", MeasuredAt: e.at}, nil
}
func (e *emulatorFunding) ReadBoundedOrder(_ context.Context, scope s.Scope, id string) (s.Order, bool, error) {
	if scope != e.order.Scope {
		return s.Order{}, false, s.ErrConflict
	}
	if e.order.ID == "" {
		return s.Order{}, false, nil
	}
	if id != e.order.ID {
		return s.Order{}, false, s.ErrConflict
	}
	return e.order, true, nil
}
func (e *emulatorFunding) admit(o s.Order, reference string) (s.Order, error) {
	if o.Scope != e.order.Scope || o.Offer != e.order.Offer || o.ID == "" || o.Offer.Recurring() != (reference != "") {
		return s.Order{}, s.ErrConflict
	}
	if e.order.ID != "" && (e.order != o || e.reference != reference) {
		return s.Order{}, s.ErrConflict
	}
	e.order, e.reference = o, reference
	return o, nil
}
func (e *emulatorFunding) AdmitPackOrder(_ context.Context, o s.Order) (s.Order, error) {
	return e.admit(o, "")
}
func (e *emulatorFunding) AdmitBoundedOrder(_ context.Context, o s.Order, ref string) (s.Order, error) {
	return e.admit(o, ref)
}
func (e *emulatorFunding) ReadBoundedReference(_ context.Context, o s.Order) (string, error) {
	if o != e.order || e.reference == "" {
		return "", s.ErrConflict
	}
	return e.reference, nil
}
func (e *emulatorFunding) OpenBoundedSetup(ctx context.Context, id string) (string, error) {
	if e.reference == "" {
		return "", s.ErrConflict
	}
	return e.Open(ctx, id)
}
func (e *emulatorFunding) OpenPackCheckout(ctx context.Context, id string) (string, error) {
	if e.order.Offer.Recurring() {
		return "", s.ErrConflict
	}
	return e.Open(ctx, id)
}

func (e *emulatorFunding) OpenOrder(_ context.Context, scope s.Scope, key string, offer s.Offer) (s.Order, error) {
	if scope != e.order.Scope || key != e.order.ID || offer != e.order.Offer {
		return s.Order{}, s.ErrConflict
	}
	return e.order, nil
}
func (e *emulatorFunding) Order(_ context.Context, id string) (s.Order, error) {
	if id != e.order.ID {
		return s.Order{}, s.ErrConflict
	}
	return e.order, nil
}
func (e *emulatorFunding) PrepareGrant(_ context.Context, _ dal.ReadwriteTransaction, o s.Order, in s.Invoice) (func() error, error) {
	if o != e.order || in.ID != e.invoice.ID || in.PaymentID != e.invoice.PaymentID {
		return nil, s.ErrConflict
	}
	return func() error { return nil }, nil
}
func (e *emulatorFunding) CheckFunding(_ context.Context, _ dal.ReadTransaction, scope s.Scope, order, invoice, payment string) error {
	if scope != e.order.Scope || order != e.order.ID || invoice != e.invoice.ID || payment != e.invoice.PaymentID {
		return s.ErrConflict
	}
	return nil
}

// payerPersonalSpace is the payer's Personal Space, frozen by the order as its
// paying wallet; never the show space.
const payerPersonalSpace = "payerpersonal1"

func (e *emulatorFunding) PayerWallet(_ context.Context, _ dal.ReadTransaction, scope s.Scope, order string) (p.WalletRef, error) {
	if scope != e.order.Scope || order != e.order.ID {
		return p.WalletRef{}, s.ErrConflict
	}
	return p.SpaceWalletRef(payerPersonalSpace), nil
}
func (e *emulatorFunding) PrepareStop(_ context.Context, _ dal.ReadwriteTransaction, scope s.Scope, order string) (time.Time, func() error, error) {
	if !e.stopped || scope != e.order.Scope || order != e.order.ID {
		return time.Time{}, nil, s.ErrConflict
	}
	return e.at, func() error { return nil }, nil
}
func (e *emulatorFunding) Open(_ context.Context, id string) (string, error) {
	if id != e.order.ID {
		return "", s.ErrConflict
	}
	return "https://checkout.stripe.com/c/pay/synthetic", nil
}
func (e *emulatorFunding) VerifyReturnEligible(_ context.Context, paid p.TestHostedPayment) error {
	if paid.InvoiceID != e.invoice.ID || paid.PaymentID != e.invoice.PaymentID || paid.OrderID != e.order.ID {
		return s.ErrConflict
	}
	return nil
}
func (e *emulatorFunding) StopRenewal(_ context.Context, id string) error {
	if id != e.order.ID {
		return s.ErrConflict
	}
	e.stopped = true
	return nil
}

type emulatorReturnRunner struct {
	db    dal.DB
	ports *emulatorFunding
	store **store.Store
	now   func() time.Time
}

func (r emulatorReturnRunner) RunAction(ctx context.Context, act exactlyonce.Action) (exactlyonce.Result, error) {
	scope := s.Scope{SpaceID: act.Refs["space"], PayerUserID: act.Refs["payer"]}
	id, rev := act.Refs["purchase"], act.Refs["rev"]
	b, err := (*r.store).Read(ctx, scope)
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
	q, err := lot.QuoteReturn(r.now())
	if err != nil || q.Revision != rev || q.RefundCents <= 0 {
		return exactlyonce.Result{}, exactlyonce.ErrRefused
	}
	stopOrder := ""
	if lot.Offer.Recurring() {
		stopOrder = lot.OrderID
		if err := r.ports.StopRenewal(ctx, stopOrder); err != nil {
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
		if err := r.ports.CheckFunding(ctx, tx, scope, row.OrderID, id, row.PaymentID); err != nil {
			return err
		}
		plan, err := wallets.PlanMoves(ctx, tx, []wallets.SpaceWalletMove{{
			SpaceID: payerPersonalSpace,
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
			now := r.now()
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

func TestPurchasePartialReturnOnFirestore(t *testing.T) {
	require.NoError(t, p.RegisterWalletProducts(p.WalletProductSpec{Product: "qnastage", Currencies: []string{"EUR"}, TopUpAllowed: true}))
	for _, tc := range []struct {
		plan   string
		refund int64
	}{{"pack5", 5600}, {"weekly", 1700}} {
		t.Run(tc.plan, func(t *testing.T) {
			ctx := t.Context()
			db := emulatorDB(t)
			scope := s.Scope{SpaceID: "space1", PayerUserID: "payer"}
			offer, err := s.SelectOffer(tc.plan, "0")
			require.NoError(t, err)
			at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
			invoiceAt := at.Add(123456789 * time.Nanosecond)
			ports := &emulatorFunding{at: at, order: s.Order{Scope: scope, Offer: offer}, invoice: s.Invoice{ID: "in_paid", PaymentID: "pi_paid", PaidAt: invoiceAt, AmountCents: offer.PaidCents, Currency: "EUR"}}
			if offer.Recurring() {
				ports.invoice.Start = invoiceAt
				ports.invoice.End = invoiceAt.AddDate(0, 0, 28)
			}
			user := dbo4userus.NewUserEntry(scope.PayerUserID)
			user.Data.ContactBase = briefs4contactus.ContactBase{ContactBrief: briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: "unknown", AgeGroup: "unknown", Names: &person.NameFields{FirstName: "Test"}}, Status: briefs4contactus.ContactStatusActive}
			user.Data.CountryID = with.UnknownCountryID
			user.Data.CreatedAt = at
			user.Data.CreatedBy = scope.PayerUserID
			user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "test", RemoteAddr: "127.0.0.1"}}
			ref := dal4qnastage.ShowRef{SpaceID: "space1", ShowID: "show"}
			showKey := dal4qnastage.NewShowKey(ref)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if err := tx.Insert(ctx, user.Record); err != nil {
					return err
				}
				return tx.Insert(ctx, record.NewRecordWithData(showKey, &dbo4qnastage.ShowDbo{
					State: dbo4qnastage.ShowStatePlanning, Channel: &dbo4qnastage.ShowChannel{Platform: "youtube", Handle: "@secondchannel"},
					Level: &dbo4qnastage.ShowLevel{Kind: dbo4qnastage.LevelVideo, Source: "read", ReadAt: at, Band: "Up to 999"},
				}))
			}))
			liveAt := at.Add(5 * time.Minute)
			endedAt := liveAt.Add(12 * time.Minute)
			observedAt := at
			now := func() time.Time { return observedAt }
			finalized := false
			evidence := store.RecordedShowEvidence{Now: now, MaxAudienceAge: 5 * time.Minute, VerifyFinalMeasurement: func(_ context.Context, _ dal.ReadTransaction, show dal4qnastage.ShowRef, snapshot *dbo4qnastage.ShowDbo) error {
				if !finalized || show != ref || !snapshot.EndedAt.Equal(endedAt) {
					return store.ErrShowEvidencePending
				}
				return nil
			}}
			var svcStore *store.Store
			services, err := store.NewServices(db, ports, ports, ports, evidence, emulatorReturnRunner{db: db, ports: ports, store: &svcStore, now: now}, now)
			require.NoError(t, err)
			svcStore = services.Store
			keys, err := s.NewQuoteKeys("local", map[string][]byte{"local": bytes.Repeat([]byte{7}, 32)})
			require.NoError(t, err)
			orders, err := s.NewBoundedOrders(ports, keys, "test", merchant, now)
			require.NoError(t, err)
			checkout, err := s.NewAudienceCheckout(ports, orders, orders, now, 5*time.Minute, keys)
			require.NoError(t, err)
			const request = "buy-shows"
			quote, err := checkout.Quote(ctx, scope, purchaseChannel, tc.plan, request)
			require.NoError(t, err)
			require.Equal(t, offer.PaidCents, quote.AmountMinor)
			_, err = checkout.Confirm(ctx, scope, purchaseChannel, tc.plan, quote.Revision, "other-request", consented)
			require.ErrorIs(t, err, s.ErrPurchaseQuoteChanged)
			require.Empty(t, ports.order.ID)
			url, err := checkout.Confirm(ctx, scope, purchaseChannel, tc.plan, quote.Revision, request, consented)
			require.NoError(t, err)
			require.NotEmpty(t, url)
			ports.invoice.OrderID = ports.order.ID
			if offer.Recurring() {
				_, err = services.Commerce.OpenCheckout(ctx, scope, request, offer)
				require.ErrorIs(t, err, s.ErrCheckoutPlanUnavailable)
				require.ErrorIs(t, services.Commerce.Settle(ctx, ports.invoice), s.ErrConflict)
				original, err := keys.OpenRenewalReference("test", merchant, ports.order, ports.reference)
				require.NoError(t, err)
				require.Equal(t, s.ProviderRenewalReference{Channel: s.RenewalReference{Platform: purchaseChannel.Platform, ChannelID: purchaseChannelID}}, original)
				for range 2 {
					require.NoError(t, services.Commerce.SettleReviewed(ctx, ports.invoice, original))
				}
			} else {
				require.Empty(t, ports.reference)
				for range 2 {
					require.NoError(t, services.Commerce.Settle(ctx, ports.invoice))
				}
			}
			reserve := func() error {
				return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					var show dbo4qnastage.ShowDbo
					if err := tx.Get(ctx, record.NewRecordWithData(showKey, &show)); err != nil {
						return err
					}
					return services.Bookings.Reserve(ctx, tx, ref, f.Caller{UserID: scope.PayerUserID}, &show, observedAt, liveAt)
				})
			}
			require.ErrorIs(t, reserve(), store.ErrShowEvidencePending)
			require.Nil(t, read[dbo4qnastage.ShowDbo](t, db, showKey).Level.Subscribers)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, showKey, []update.Update{update.ByFieldPath([]string{"level", "subscribers"}, int64(0))})
			}))
			require.Equal(t, new(int64(0)), read[dbo4qnastage.ShowDbo](t, db, showKey).Level.Subscribers)
			observedAt = liveAt
			require.ErrorIs(t, reserve(), s.ErrAudienceUnverified)
			lotKey := dal4qnastage.NewPurchaseKey(ref.SpaceID, ports.invoice.ID)
			require.Zero(t, read[dbo4qnastage.PurchaseDbo](t, db, lotKey).Reserved)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, showKey, []update.Update{update.ByFieldPath([]string{"level", "readAt"}, observedAt)})
			}))
			require.NoError(t, reserve())
			_, err = services.Commerce.QuoteReturn(ctx, scope, ports.invoice.ID)
			require.ErrorIs(t, err, s.ErrConflict)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, showKey, []update.Update{update.ByFieldName("state", dbo4qnastage.ShowStateEnded),
					update.ByFieldName("liveAt", liveAt), update.ByFieldName("endedAt", endedAt),
					update.ByFieldName("stream", dbo4qnastage.ShowStream{Measurement: "complete", Intervals: []dbo4qnastage.StreamInterval{{Start: liveAt, Stop: &endedAt}}})})
			}))
			observedAt = endedAt
			require.ErrorIs(t, services.Bookings.ResolveEnded(ctx, ref), store.ErrShowEvidencePending)
			finalized = true
			for range 2 {
				require.NoError(t, services.Bookings.ResolveEnded(ctx, ref))
			}
			q, err := services.Commerce.QuoteReturn(ctx, scope, ports.invoice.ID)
			require.NoError(t, err)
			require.EqualValues(t, tc.refund, q.RefundCents)
			for range 2 {
				confirmed, err := services.Commerce.ConfirmReturn(ctx, scope, ports.invoice.ID, "confirm", q.Revision)
				require.NoError(t, err)
				require.Equal(t, q, confirmed)
			}
			// The return credits the payer's Personal Space, never the show space.
			balance := func(space string) int64 {
				var card p.WalletBalanceCard
				require.NoError(t, db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
					card, err = p.WalletBalanceTx(ctx, tx, space, "qnastage", "EUR")
					return err
				}))
				return card.Balance
			}
			require.Equal(t, tc.refund, balance(payerPersonalSpace))
			require.Zero(t, balance(scope.SpaceID))
			lot := read[dbo4qnastage.PurchaseDbo](t, db, dal4qnastage.NewPurchaseKey(ref.SpaceID, ports.invoice.ID))
			require.True(t, lot.Closed)
			require.True(t, lot.PaidAt.Equal(invoiceAt.Truncate(time.Microsecond)))
			require.True(t, lot.PeriodStart.Equal(invoiceAt.Truncate(time.Microsecond)))
			wantEnd := invoiceAt.AddDate(1, 0, 0)
			if offer.Recurring() {
				wantEnd = ports.invoice.End
			}
			require.True(t, lot.PeriodEnd.Equal(wantEnd.Truncate(time.Microsecond)))
			if offer.Recurring() {
				require.Equal(t, &dbo4qnastage.PurchaseRenewalReference{Platform: purchaseChannel.Platform, ChannelID: purchaseChannelID}, lot.RenewalReference)
			}
			require.Equal(t, 1, lot.Delivered)
			require.Zero(t, lot.Reserved)
			require.Nil(t, lot.PendingReturn)
			require.Equal(t, tc.refund, lot.ReturnReceipt.RefundCents)
			require.Equal(t, offer.Recurring(), ports.stopped)
			require.Equal(t, ports.invoice.ID, read[dbo4qnastage.ShowDbo](t, db, showKey).PurchaseID)
		})
	}
}

// consented is the ticked current withdrawal-right line a new checkout carries.
var consented = s.WithdrawalConsent{Accepted: true, Version: s.WithdrawalConsentVersion}
