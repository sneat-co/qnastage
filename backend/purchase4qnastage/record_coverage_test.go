package purchase4qnastage

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestPurchaseRecordRoundtrip(t *testing.T) {
	c := newStoreCase(t)
	b := s.Book{c.purchase}
	p := &b[0]
	at := c.now()
	roundTrip := func(reserved, delivered int) {
		t.Helper()
		row := fromPurchase(*p)
		require.Equal(t, reserved, row.Reserved)
		require.Equal(t, delivered, row.Delivered)
		got, e := toPurchase(p.Scope.SpaceID, p.ID, row)
		require.NoError(t, e)
		require.Equal(t, *p, got)
	}
	for _, id := range []string{"first", "second", "third", "reserved"} {
		_, e := b.Reserve(p.Scope, id, p.Offer.Tier, at, at)
		require.NoError(t, e)
	}
	for _, id := range []string{"first", "second", "third"} {
		require.NoError(t, b.Finish(p.Scope, p.ID, id, true))
	}
	roundTrip(1, 3)
	require.NoError(t, b.Finish(p.Scope, p.ID, "reserved", false))
	facts, e := p.ReturnFacts(at)
	require.NoError(t, e)
	// Paymentus quotes €18 of the €75 purchase after three €19 shows.
	q := s.Quote{Revision: facts.Revision, RefundCents: 1800, Remaining: 2}
	require.NoError(t, p.PrepareReturn(q, at))
	roundTrip(0, 3)
	require.NoError(t, p.ApplyReturn(q, at))
	roundTrip(0, 3)
}

func TestPurchaseRecordRejectsInvalidStoredFacts(t *testing.T) {
	c := newStoreCase(t)
	for _, tc := range []struct {
		name string
		bad  func(*dbo4qnastage.PurchaseDbo)
	}{
		{"negative reserved", func(r *dbo4qnastage.PurchaseDbo) { r.Reserved = -1 }},
		{"unusable revision", func(r *dbo4qnastage.PurchaseDbo) { r.Revision = math.MaxInt64 }},
		{"bad payment identity", func(r *dbo4qnastage.PurchaseDbo) { r.PaymentID = "" }},
		{"closed without receipt", func(r *dbo4qnastage.PurchaseDbo) { r.Closed = true }},
		{"wrong counted delivery", func(r *dbo4qnastage.PurchaseDbo) {
			r.Delivered = 1
			r.Uses = []dbo4qnastage.PurchaseUse{{ShowID: "still_reserved"}}
		}},
		{"duplicate show", func(r *dbo4qnastage.PurchaseDbo) {
			r.Reserved = 2
			r.Uses = []dbo4qnastage.PurchaseUse{{ShowID: "one"}, {ShowID: "one"}}
		}},
		{"malformed show", func(r *dbo4qnastage.PurchaseDbo) {
			r.Reserved = 1
			r.Uses = []dbo4qnastage.PurchaseUse{{ShowID: "foreign/path"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fromPurchase(c.purchase)
			tc.bad(r)
			p, err := toPurchase(c.purchase.Scope.SpaceID, c.purchase.ID, r)
			require.ErrorIs(t, err, s.ErrInvalid)
			require.Empty(t, p.ID)
		})
	}
}

func TestPurchaseRecordRetainsOptionalOfferVersion(t *testing.T) {
	c := newStoreCase(t)
	legacy := fromPurchase(c.purchase)
	raw, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "offerVersion")
	original, err := toPurchase(c.purchase.Scope.SpaceID, c.purchase.ID, legacy)
	require.NoError(t, err)
	require.Equal(t, c.purchase.Offer, original.Offer)

	row := c.purchase.Settlement
	row.Offer = s.Offer{Plan: "studio-monthly", Units: 12, PaidCents: 21000, SingleCents: 1900, OfferVersion: s.OfferStudioV1}
	row.PaidAt = time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)
	row.Start, row.End = row.PaidAt, row.PaidAt.AddDate(1, 0, 0)
	var book s.Book
	require.NoError(t, book.ApplySettlement(row))
	stored := fromPurchase(book[0])
	raw, err = json.Marshal(stored)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"offerVersion":"studio-v1"`)
	var reread dbo4qnastage.PurchaseDbo
	require.NoError(t, json.Unmarshal(raw, &reread))
	purchase, err := toPurchase(row.Scope.SpaceID, row.ID, &reread)
	require.NoError(t, err)
	require.Equal(t, row, purchase.Settlement)
	reread.OfferVersion = s.OfferSoloV1
	_, err = toPurchase(row.Scope.SpaceID, row.ID, &reread)
	require.ErrorIs(t, err, s.ErrInvalid)
}
