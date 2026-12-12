package showpurchase

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQuoteReturnAndRefundEstimate(t *testing.T) {
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	scope := Scope{"space", "buyer"}
	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	lot := Purchase{
		Settlement: Settlement{ID: "invoice", Scope: scope, Offer: offer, Start: at, End: at.AddDate(1, 0, 0)},
		Revision:   3,
		Uses:       []Use{{ShowID: "1", Delivered: true}, {ShowID: "2", Delivered: true}, {ShowID: "3", Delivered: true}},
	}
	for _, tc := range []struct {
		name   string
		change func(*Purchase)
		quoted bool
		cents  int64
	}{
		{"paid subscription period", func(p *Purchase) { p.Offer, _ = SelectOffer("weekly", "0"); p.Uses = p.Uses[:1] }, true, 1700},
		{"two remaining", func(*Purchase) {}, true, 1800},
		{"five shows EUR 2500 two used", func(p *Purchase) {
			p.Offer = Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 2500, SingleCents: 500}
			p.Uses = p.Uses[:2]
		}, true, 1500},
		{"one remaining without cash", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", true}) }, true, 0},
		{"no rights remaining", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", true}, Use{"5", true}) }, false, 0},
		{"future", func(p *Purchase) { p.Start = at.Add(time.Hour) }, false, 0},
		{"expired", func(p *Purchase) { p.End = at }, false, 0},
		{"closed", func(p *Purchase) { p.Closed = true }, false, 0},
		{"restricted", func(p *Purchase) { p.Restricted = true }, false, 0},
		{"pending", func(p *Purchase) { p.Pending = &Quote{} }, false, 0},
		{"reserved", func(p *Purchase) { p.Uses = append(p.Uses, Use{"4", false}) }, false, 0},
		{"missing price", func(p *Purchase) { p.Offer.SingleCents = 0 }, false, 0},
		{"paid exceeds units times single", func(p *Purchase) { p.Offer.PaidCents = p.Offer.Units*p.Offer.SingleCents + 1 }, false, 0},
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
	// Closed purchase replays its saved receipt on QuoteReturn.
	saved := Quote{Revision: "3", RefundCents: 1800, Remaining: 2}
	closed := lot
	closed.Closed = true
	closed.Receipt = &saved
	got, err := closed.QuoteReturn(at)
	require.NoError(t, err)
	require.Equal(t, saved, got)
	require.Nil(t, closed.refundEstimate(at))
}

func TestConsumedCents(t *testing.T) {
	p := Purchase{
		Settlement: Settlement{Offer: Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 2500, SingleCents: 500}},
		Uses:       []Use{{ShowID: "1", Delivered: true}, {ShowID: "2", Delivered: true}, {ShowID: "3", Delivered: false}},
	}
	require.Equal(t, int64(1000), p.ConsumedCents())
	// Clamped at paid amount when delivered * single > paid.
	over := Purchase{
		Settlement: Settlement{Offer: Offer{Plan: "pack5", Tier: "0", Units: 5, PaidCents: 7500, SingleCents: 1900}},
		Uses:       []Use{{ShowID: "1", Delivered: true}, {ShowID: "2", Delivered: true}, {ShowID: "3", Delivered: true}, {ShowID: "4", Delivered: true}},
	}
	require.Equal(t, int64(7500), over.ConsumedCents())
	// Applying the cap must not overflow when an old receipt's unit price
	// is too large to multiply by the number of delivered shows.
	over.Offer.SingleCents = math.MaxInt
	require.Equal(t, int64(7500), over.ConsumedCents())
	// Zero/missing single price returns paid.
	bad := Purchase{Settlement: Settlement{Offer: Offer{PaidCents: 2500, SingleCents: 0}}}
	require.Equal(t, int64(2500), bad.ConsumedCents())
	// PackPeriodEnd matches 12-month UTC anniversary (including leap-day clamp).
	leap := time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
	require.Equal(t, time.Date(2025, 2, 28, 12, 0, 0, 0, time.UTC), PackPeriodEnd(leap))
}
