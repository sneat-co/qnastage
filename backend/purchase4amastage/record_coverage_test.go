package purchase4amastage

import (
	"math"
	"testing"

	"github.com/sneat-co/amastage/backend/dbo4amastage"
	s "github.com/sneat-co/amastage/backend/showpurchase"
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
		bad  func(*dbo4amastage.PurchaseDbo)
	}{
		{"negative reserved", func(r *dbo4amastage.PurchaseDbo) { r.Reserved = -1 }},
		{"unusable revision", func(r *dbo4amastage.PurchaseDbo) { r.Revision = math.MaxInt64 }},
		{"bad payment identity", func(r *dbo4amastage.PurchaseDbo) { r.PaymentID = "" }},
		{"closed without receipt", func(r *dbo4amastage.PurchaseDbo) { r.Closed = true }},
		{"wrong counted delivery", func(r *dbo4amastage.PurchaseDbo) {
			r.Delivered = 1
			r.Uses = []dbo4amastage.PurchaseUse{{ShowID: "still_reserved"}}
		}},
		{"duplicate show", func(r *dbo4amastage.PurchaseDbo) {
			r.Reserved = 2
			r.Uses = []dbo4amastage.PurchaseUse{{ShowID: "one"}, {ShowID: "one"}}
		}},
		{"malformed show", func(r *dbo4amastage.PurchaseDbo) {
			r.Reserved = 1
			r.Uses = []dbo4amastage.PurchaseUse{{ShowID: "foreign/path"}}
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
