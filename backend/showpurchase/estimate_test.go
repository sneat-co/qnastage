package showpurchase

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLocalRefundEstimateUsesPaymentusAndPreservesZero(t *testing.T) {
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	scope := Scope{"space", "buyer"}
	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	lot := Purchase{Settlement: Settlement{ID: "invoice", Scope: scope, Offer: offer, Start: at, End: at.AddDate(1, 0, 0)}, Revision: 3, Uses: []Use{{ShowID: "1", Delivered: true}, {ShowID: "2", Delivered: true}, {ShowID: "3", Delivered: true}}}
	for _, tc := range []struct {
		name   string
		change func(*Purchase)
		quoted bool
		cents  int64
	}{
		{"paid subscription period", func(p *Purchase) { p.Offer, _ = SelectOffer("weekly", "0"); p.Uses = p.Uses[:1] }, true, 1700},
		{"two remaining", func(*Purchase) {}, true, 1800},
		{"one remaining without cash", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", true}) }, true, 0},
		{"no rights remaining", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", true}, Use{"5", true}) }, false, 0},
		{"future", func(p *Purchase) { p.Start = at.Add(time.Hour) }, false, 0},
		{"expired", func(p *Purchase) { p.End = at }, false, 0},
		{"closed", func(p *Purchase) { p.Closed = true }, false, 0},
		{"restricted", func(p *Purchase) { p.Restricted = true }, false, 0},
		{"pending", func(p *Purchase) { p.Pending = &Quote{} }, false, 0},
		{"reserved", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", false}) }, false, 0},
		{"missing price", func(p *Purchase) { p.Offer.SingleCents = 0 }, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := lot
			tc.change(&p)
			v := p.refundEstimate(at)
			if tc.quoted {
				require.NotNil(t, v)
				require.Equal(t, tc.cents, *v)
			} else {
				require.Nil(t, v)
			}
		})
	}
}
