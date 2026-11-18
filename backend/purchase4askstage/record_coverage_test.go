package purchase4askstage

import (
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
	"math"
	"testing"
)

func TestPurchaseRecordRoundtrip(t *testing.T) {
	c := newStoreCase(t)
	p := c.purchase
	p.Uses = []s.Use{{ShowID: "reserved"}, {ShowID: "delivered", Delivered: true}}
	p.Restricted = true
	p.Revision = 7
	q := s.Quote{Revision: "5", RefundCents: 1800, Remaining: 2}
	for _, closed := range []bool{false, true} {
		p.Closed = closed
		if closed {
			p.Pending = nil
			p.Receipt = &q
		} else {
			p.Pending = &q
			p.Receipt = nil
		}
		row := fromPurchase(p)
		require.Equal(t, 1, row.Reserved)
		require.Equal(t, 1, row.Delivered)
		got, err := toPurchase(p.Scope.SpaceID, p.ID, row)
		require.NoError(t, err)
		require.Equal(t, p, got)
	}
}
func TestPurchaseRecordRejectsInvalidStoredFacts(t *testing.T) {
	c := newStoreCase(t)
	for _, tc := range []struct {
		name string
		bad  func(*dbo4askstage.PurchaseDbo)
	}{
		{"negative reserved", func(r *dbo4askstage.PurchaseDbo) { r.Reserved = -1 }},
		{"unusable revision", func(r *dbo4askstage.PurchaseDbo) { r.Revision = math.MaxInt64 }},
		{"bad payment identity", func(r *dbo4askstage.PurchaseDbo) { r.PaymentID = "" }},
		{"closed without receipt", func(r *dbo4askstage.PurchaseDbo) { r.Closed = true }},
		{"wrong counted delivery", func(r *dbo4askstage.PurchaseDbo) {
			r.Delivered = 1
			r.Uses = []dbo4askstage.PurchaseUse{{ShowID: "still_reserved"}}
		}},
		{"duplicate show", func(r *dbo4askstage.PurchaseDbo) {
			r.Reserved = 2
			r.Uses = []dbo4askstage.PurchaseUse{{ShowID: "one"}, {ShowID: "one"}}
		}},
		{"malformed show", func(r *dbo4askstage.PurchaseDbo) {
			r.Reserved = 1
			r.Uses = []dbo4askstage.PurchaseUse{{ShowID: "foreign/path"}}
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
