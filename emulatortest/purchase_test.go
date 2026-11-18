//go:build emulator

package emulatortest

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	store "github.com/sneat-co/askstage/backend/purchase4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-core-modules/wallet/facade4wallet"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type emulatorFunding struct {
	order   s.Order
	invoice s.Invoice
	at      time.Time
	stopped bool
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
func TestPurchasePartialReturnOnFirestore(t *testing.T) {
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
			ports := &emulatorFunding{at: at, order: s.Order{ID: "order", Scope: scope, Offer: offer}, invoice: s.Invoice{OrderID: "order", ID: "in_paid", PaymentID: "pi_paid", PaidAt: at, AmountCents: offer.PaidCents, Currency: "EUR"}}
			if offer.Recurring() {
				ports.invoice.Start = at
				ports.invoice.End = at.AddDate(0, 0, 28)
			}
			user := dbo4userus.NewUserEntry(scope.PayerUserID)
			user.Data.ContactBase = briefs4contactus.ContactBase{ContactBrief: briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: "unknown", AgeGroup: "unknown", Names: &person.NameFields{FirstName: "Test"}}, Status: briefs4contactus.ContactStatusActive}
			user.Data.CountryID = with.UnknownCountryID
			user.Data.CreatedAt = at
			user.Data.CreatedBy = scope.PayerUserID
			user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "test", RemoteAddr: "127.0.0.1"}}
			ref := dal4askstage.ShowRef{SpaceID: "space1", ShowID: "show"}
			showKey := dal4askstage.NewShowKey(ref)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if err := tx.Insert(ctx, user.Record); err != nil {
					return err
				}
				return tx.Insert(ctx, record.NewRecordWithData(showKey, &dbo4askstage.ShowDbo{
					State: dbo4askstage.ShowStatePlanning, Channel: &dbo4askstage.ShowChannel{Platform: "youtube", Handle: "@pilot"},
					Level: &dbo4askstage.ShowLevel{Kind: dbo4askstage.LevelVideo, Source: "read", ReadAt: at, Band: "Up to 999"},
				}))
			}))
			credit := func(ctx context.Context, tx dal.ReadwriteTransaction, q p.PurchaseReturnQuote, key string) error {
				_, err := facade4wallet.CreditUserWalletTx(facade.NewContextWithUserID(ctx, q.Ref.PayerUserID), tx, facade4wallet.WalletMoveRequest{Currency: q.Currency, Amount: int(q.AmountMinor), Operation: "purchase-return", IdempotencyKey: key})
				return err
			}
			endedAt := at.Add(12 * time.Minute)
			finalized := false
			evidence := store.RecordedShowEvidence{Now: func() time.Time { return endedAt }, VerifyFinalMeasurement: func(_ context.Context, _ dal.ReadTransaction, show dal4askstage.ShowRef, snapshot *dbo4askstage.ShowDbo) error {
				if !finalized || show != ref || !snapshot.EndedAt.Equal(endedAt) {
					return store.ErrShowEvidencePending
				}
				return nil
			}}
			services, err := store.NewServices(db, ports, ports, ports, evidence, credit, func() time.Time { return at })
			require.NoError(t, err)
			_, err = services.Commerce.OpenCheckout(ctx, scope, ports.order.ID, offer)
			require.NoError(t, err)
			for range 2 {
				require.NoError(t, services.Commerce.Settle(ctx, ports.invoice))
			}
			reserve := func() error {
				return db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
					var show dbo4askstage.ShowDbo
					if err := tx.Get(ctx, record.NewRecordWithData(showKey, &show)); err != nil {
						return err
					}
					return services.Bookings.Reserve(ctx, tx, ref, f.Caller{UserID: scope.PayerUserID}, &show, at, at)
				})
			}
			require.ErrorIs(t, reserve(), store.ErrShowEvidencePending)
			require.Nil(t, read[dbo4askstage.ShowDbo](t, db, showKey).Level.Subscribers)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, showKey, []update.Update{update.ByFieldPath([]string{"level", "subscribers"}, int64(0))})
			}))
			require.Equal(t, new(int64(0)), read[dbo4askstage.ShowDbo](t, db, showKey).Level.Subscribers)
			require.NoError(t, reserve())
			_, err = services.Commerce.QuoteReturn(ctx, scope, ports.invoice.ID)
			require.ErrorIs(t, err, s.ErrConflict)
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, showKey, []update.Update{update.ByFieldName("state", dbo4askstage.ShowStateEnded),
					update.ByFieldName("liveAt", at), update.ByFieldName("endedAt", endedAt),
					update.ByFieldName("stream", dbo4askstage.ShowStream{Measurement: "complete", Intervals: []dbo4askstage.StreamInterval{{Start: at, Stop: &endedAt}}})})
			}))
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
			reloaded := dbo4userus.NewUserEntry(scope.PayerUserID)
			require.NoError(t, db.Get(ctx, reloaded.Record))
			require.EqualValues(t, tc.refund, reloaded.Data.Wallet["EUR"].Balance)
			lot := read[dbo4askstage.PurchaseDbo](t, db, dal4askstage.NewPurchaseKey(ref.SpaceID, ports.invoice.ID))
			require.True(t, lot.Closed)
			require.Equal(t, 1, lot.Delivered)
			require.Zero(t, lot.Reserved)
			require.Nil(t, lot.PendingReturn)
			require.Equal(t, tc.refund, lot.ReturnReceipt.RefundCents)
			require.Equal(t, offer.Recurring(), ports.stopped)
			require.Equal(t, ports.invoice.ID, read[dbo4askstage.ShowDbo](t, db, showKey).PurchaseID)
		})
	}
}
