package purchase4askstage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	f "github.com/sneat-co/askstage/backend/facade4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	paymentus "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/stretchr/testify/require"
)

type channelCase struct {
	original                map[string]s.ChannelIdentity
	current                 s.ChannelIdentity
	legacy                  bool
	originalErr, currentErr error
}

func (c *channelCase) OriginalPurchaseChannel(_ context.Context, _ dal.ReadTransaction, _ s.Scope, orderID string) (s.ChannelIdentity, bool, error) {
	channel, ok := c.original[orderID]
	return channel, ok && !c.legacy, c.originalErr
}
func (c *channelCase) ShowChannel(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (s.ChannelIdentity, error) {
	return c.current, c.currentErr
}

type changedAudienceEvidence struct{ bookingEvidence }

func (changedAudienceEvidence) AudienceTier(context.Context, dal.ReadTransaction, dal4askstage.ShowRef, *dbo4askstage.ShowDbo) (string, error) {
	return "", errFundingUnavailable
}

func TestThreeDeliveriesAfterAudienceGrowthUseOriginalFivePack(t *testing.T) {
	c := newStoreCase(t)
	c.funding = &paymentPorts{}
	ctx := t.Context()
	first := c.purchase
	lot := func(id, plan, tier string, earlier time.Duration) s.Purchase {
		o, err := s.SelectOffer(plan, tier)
		require.NoError(t, err)
		start := first.Start.Add(earlier)
		var b s.Book
		require.NoError(t, b.ApplySettlement(s.Settlement{Scope: first.Scope, ID: "in_" + id, OrderID: "order_" + id, PaymentID: "pi_" + id, Offer: o, PaidAt: start, Start: start, End: start.AddDate(1, 0, 0)}))
		return b[0]
	}
	foreign := lot("foreign", "pack10", "0", -time.Hour)
	newer := lot("larger", "pack10", "1", time.Hour)
	now := newer.Start
	a := s.ChannelIdentity{Platform: "youtube", ID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
	b := s.ChannelIdentity{Platform: "youtube", ID: "UCbbbbbbbbbbbbbbbbbbbbbb"}
	channels := &channelCase{current: a, original: map[string]s.ChannelIdentity{foreign.OrderID: b, first.OrderID: a, newer.OrderID: a}}
	// The current count is unnecessary for a bound order; attempting to read it here would abort the publication.
	booking, err := c.ShowReservations(&ChannelBookingEvidence{ShowEvidence: changedAudienceEvidence{}, Channels: channels})
	require.NoError(t, err)
	require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, p := range []s.Purchase{foreign, first, newer} {
			if err := writeOne(ctx, tx, p); err != nil {
				return err
			}
		}
		return nil
	}))
	for i := range 3 {
		ref := dal4askstage.ShowRef{SpaceID: "spacealpha", ShowID: fmt.Sprintf("show%d", i)}
		doc := &dbo4askstage.ShowDbo{State: dbo4askstage.ShowStatePlanning}
		key := dal4askstage.NewShowKey(ref)
		require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Insert(ctx, record.NewRecordWithData(key, doc))
		}))
		require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return booking.Reserve(ctx, tx, ref, f.Caller{UserID: first.Scope.PayerUserID}, doc, now, now)
		}))
		require.NoError(t, c.db.Get(ctx, record.NewRecordWithData(key, doc)))
		require.Equal(t, first.ID, doc.PurchaseID)
		doc.State = dbo4askstage.ShowStateEnded
		require.NoError(t, c.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(key, doc))
		}))
		// A successful terminal delivery uses the same original booked invoice.
		require.NoError(t, booking.ResolveEnded(ctx, ref))
	}
	book, err := c.Read(ctx, first.Scope)
	require.NoError(t, err)
	p, err := book.Find(first.Scope, first.ID)
	require.NoError(t, err)
	terms, err := p.PaymentusTerms(now)
	require.NoError(t, err)
	ref := paymentus.PurchaseReturnRef{ProductID: "askstage", SpaceID: first.Scope.SpaceID, PayerUserID: first.Scope.PayerUserID, PurchaseID: first.ID}
	quote, err := paymentus.QuotePurchaseReturn(ref, terms)
	require.NoError(t, err)
	require.EqualValues(t, 1800, quote.AmountMinor)
	require.Equal(t, 2, p.Summary(now).Available)
	for _, want := range []s.Purchase{foreign, newer} {
		untouched, err := book.Find(want.Scope, want.ID)
		require.NoError(t, err)
		require.Empty(t, untouched.Uses)
	}
}
func TestChannelBookingFailsClosedAndKeepsLegacyTier(t *testing.T) {
	c := newStoreCase(t)
	ctx := t.Context()
	p := &c.purchase
	a := s.ChannelIdentity{Platform: "youtube", ID: "UCaaaaaaaaaaaaaaaaaaaaaa"}
	ch := &channelCase{original: map[string]s.ChannelIdentity{}}
	e := &ChannelBookingEvidence{ShowEvidence: bookingEvidence{}, Channels: ch}
	for _, invalid := range []ShowEvidence{(*ChannelBookingEvidence)(nil), &ChannelBookingEvidence{}, &ChannelBookingEvidence{Channels: ch}, &ChannelBookingEvidence{Channels: ch, ShowEvidence: &RecordedShowEvidence{}}, &ChannelBookingEvidence{Channels: ch, ShowEvidence: e}} {
		_, err := c.ShowReservations(invalid)
		require.ErrorIs(t, err, s.ErrInvalid)
	}
	match := func(want bool, wantErr error) {
		t.Helper()
		got, err := e.matches(ctx, nil, dal4askstage.ShowRef{}, &dbo4askstage.ShowDbo{}, p)
		require.Equal(t, want, got)
		require.ErrorIs(t, err, wantErr)
	}
	match(true, nil)
	ch.originalErr = errFundingUnavailable
	match(false, errFundingUnavailable)
	ch.originalErr = nil
	ch.original[p.OrderID] = a
	ch.legacy = true
	match(false, s.ErrConflict)
	ch.legacy = false
	ch.original[p.OrderID] = s.ChannelIdentity{}
	match(false, s.ErrConflict)
	ch.original[p.OrderID] = a
	ch.currentErr = errFundingUnavailable
	match(false, errFundingUnavailable)
	ch.currentErr = nil
	match(false, ErrShowEvidencePending)
	ch.current = s.ChannelIdentity{Platform: "vimeo", ID: a.ID}
	match(false, nil)
}
