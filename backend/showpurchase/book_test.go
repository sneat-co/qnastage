package showpurchase

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPurchasePeriodsAndBooking(t *testing.T) {
	start := time.Date(2024, 1, 31, 15, 34, 2, 0, time.UTC)
	scope := Scope{"s", "u"}
	pack, _ := SelectOffer("pack5", "0")
	invoice := Settlement{OrderID: "order", ID: "purchase", PaymentID: "payment", Scope: scope, Offer: pack, PaidAt: start, Start: start, End: anniversary(start, 12)}
	var b Book
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(b.ApplySettlement(invoice))
	check(b.ApplySettlement(invoice))
	duplicate := invoice
	duplicate.ID = "other"
	if !errors.Is(b.ApplySettlement(duplicate), ErrConflict) {
		t.Fatal("second pack granted")
	}
	for _, id := range []string{"a", "b", "c"} {
		source, err := b.Reserve(scope, id, "0", start, start)
		check(err)
		check(b.Finish(scope, source, id, true))
		check(b.Finish(scope, source, id, true))
	}
	p := &b[0]
	facts, err := p.ReturnFacts(start)
	check(err)
	if facts.Delivered != 3 || p.Summary(start).Available != 2 {
		t.Fatal(facts)
	}
	q := Quote{Remaining: 2, RefundCents: 1800, Revision: facts.Revision}
	_, err = b.Reserve(scope, "d", "0", start, start)
	check(err)
	if p.ApplyReturn(q, start) == nil {
		t.Fatal("stale refund")
	}
	check(b.Finish(scope, p.ID, "d", false))
	facts, err = p.ReturnFacts(start)
	check(err)
	q.Revision = facts.Revision
	check(p.ApplyReturn(q, start))
	check(p.ApplyReturn(q, start))
	if p.Summary(start).Available != 0 {
		t.Fatal("redeemable after refund")
	}

	monthly, _ := SelectOffer("monthly", "0")
	s := invoice
	s.OrderID = "sub"
	s.ID = "jan"
	s.PaymentID = "payment-jan"
	s.Offer = monthly
	check(b.ApplySettlement(s))
	if b[1].Summary(time.Date(2024, 2, 29, 15, 34, 2, 0, time.UTC)).Available != 2 {
		t.Fatal("leap month")
	}
	check(b.StopOrder(scope, s.OrderID, start))
	if b[1].Summary(start.AddDate(0, 6, 1)).Available != 7 || b[1].Renewing {
		t.Fatal("stop renewal lost granted rights")
	}
	s.ID = "jan-dup"
	if b.ApplySettlement(s) == nil {
		t.Fatal("double-granted same period")
	}
	s.Start = s.Start.AddDate(0, 1, 0)
	s.End = anniversary(s.Start, 12)
	if b.ApplySettlement(s) == nil {
		t.Fatal("overlapping paid periods")
	}
	s.Start = invoice.End
	s.End = anniversary(s.Start, 12)
	s.ID = "next"
	s.PaidAt = s.Start
	// Authoritative settlement of another period requires the host to check that
	// the provider's invoice can grant it before invoking this product transition.
	if b.ApplySettlement(s) == nil {
		t.Fatal("renewed stopped subscription")
	}
	if b[1].Summary(s.Start).Available != 0 {
		t.Fatal("rollover")
	}
}
func TestOldestEligiblePurchase(t *testing.T) {
	at := time.Now().UTC()
	scope := Scope{"s", "u"}
	p, _ := SelectOffer("pack5", "0")
	p10, _ := SelectOffer("pack10", "0")
	var b Book
	for _, s := range []Settlement{{"p2", "p2", "payment-2", scope, p10, at, at, anniversary(at, 12), 0, ""}, {"p1", "p1", "payment-1", scope, p, at, at.AddDate(0, 0, -1), anniversary(at.AddDate(0, 0, -1), 12), 0, ""}} {
		if err := b.ApplySettlement(s); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		id, err := b.Reserve(scope, "show", "0", at, at)
		if err != nil || id != "p1" {
			t.Fatal(id, err)
		}
	}
	if b[1].Summary(at).Reserved != 1 {
		t.Fatal("retry reserved multiple")
	}
	if _, err := b.Reserve(Scope{"s", "other"}, "show", "0", at, at); err == nil {
		t.Fatal("another payer")
	}
	if _, err := b.Reserve(scope, "free", "1", at, at); err == nil {
		t.Fatal("another tier")
	}

	// The account has both packs. Every completed show must charge the
	// five-show pack it reserved, including after a repeated delivery event.
	for _, showID := range []string{"show", "second", "third"} {
		id, err := b.Reserve(scope, showID, "0", at, at)
		require.NoError(t, err)
		require.Equal(t, "p1", id)
		require.NoError(t, b.Finish(scope, id, showID, true))
		require.NoError(t, b.Finish(scope, id, showID, true))
	}
	small, err := b.Find(scope, "p1")
	require.NoError(t, err)
	require.Equal(t, 2, small.Summary(at).Available)
	require.Equal(t, int64(1800), *small.refundEstimate(at))
	facts, err := small.ReturnFacts(at)
	require.NoError(t, err)
	quote := Quote{Revision: facts.Revision, Remaining: 2, RefundCents: 1800}
	require.NoError(t, small.ApplyReturn(quote, at))
	require.True(t, small.Closed)

	large, err := b.Find(scope, "p2")
	require.NoError(t, err)
	require.Equal(t, 10, large.Summary(at).Available)
	require.Equal(t, int64(11000), *large.refundEstimate(at))
	id, err := b.Reserve(scope, "after-refund", "0", at, at)
	require.NoError(t, err)
	require.Equal(t, "p2", id)
}

func TestRenewalHistoryAndStopBoundary(t *testing.T) {
	start := time.Date(2026, 1, 4, 17, 0, 0, 0, time.UTC)
	offer, _ := SelectOffer("weekly", "0")
	mid := start.AddDate(0, 0, 28)
	first := Settlement{OrderID: "o", ID: "first", PaymentID: "p1", Scope: Scope{"space", "user"}, Offer: offer, PaidAt: start, Start: start, End: mid}
	second := first
	second.ID, second.PaymentID, second.Start, second.End = "second", "p2", mid, mid.AddDate(0, 0, 28)
	var b Book
	if err := b.ApplySettlement(second); err != nil {
		t.Fatal(err)
	}
	if err := b.StopOrder(first.Scope, first.OrderID, start); err != nil {
		t.Fatal(err)
	}
	if err := b.ApplySettlement(first); err != nil {
		t.Fatalf("historical invoice delivered out of order: %v", err)
	}
	if err := b.ApplySettlement(first); err != nil {
		t.Fatal(err)
	}
	if len(b) != 2 {
		t.Fatal("replayed period granted twice")
	}
	for _, invalid := range []Settlement{
		{OrderID: "o", ID: "rebind", PaymentID: "p1", Scope: first.Scope, Offer: offer, PaidAt: start, Start: first.Start, End: first.End},
		{OrderID: "o", ID: "overlap", PaymentID: "other", Scope: first.Scope, Offer: offer, PaidAt: start, Start: start.AddDate(0, 0, 1), End: mid.AddDate(0, 0, 1)},
		{OrderID: "o", ID: "future", PaymentID: "other", Scope: first.Scope, Offer: offer, PaidAt: start, Start: second.End, End: second.End.AddDate(0, 0, 28)},
	} {
		if !errors.Is(b.ApplySettlement(invalid), ErrConflict) {
			t.Fatalf("unexpected grant for %s", invalid.ID)
		}
	}
	if s := b[0].Summary(mid); s.Renewing || len(s.ScheduledGrants) != 3 || s.Available != 1 {
		t.Fatal(s)
	}
	if s := b[1].Summary(mid); !s.Expired || s.NextGrantAt != nil || len(s.ScheduledGrants) != 0 {
		t.Fatal(s)
	}
}

func TestReturnClaimRecoveryAfterExpiry(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	offer, _ := SelectOffer("pack5", "0")
	lot := Purchase{Settlement: Settlement{OrderID: "order", ID: "invoice", PaymentID: "payment", Scope: Scope{"space", "user"}, Offer: offer, PaidAt: start, Start: start, End: anniversary(start, 12)}, Revision: 5}
	b := Book{lot}
	q := Quote{Revision: "5", RefundCents: 7500, Remaining: 5}
	if err := b[0].PrepareReturn(q, start); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reserve(lot.Scope, "new", "0", start, start); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err := b[0].ApplyReturn(q, lot.End); err != nil {
		t.Fatal(err)
	}
	if !b[0].Closed || b[0].Pending != nil {
		t.Fatal("completion lost")
	}
}

func TestPaidRenewalRacingOriginalPeriodReturn(t *testing.T) {
	firstStart := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	nextStart := firstStart.AddDate(0, 0, 28)
	offer, _ := SelectOffer("weekly", "0")
	first := Settlement{OrderID: "order", ID: "first", PaymentID: "p1", Scope: Scope{"space", "payer"}, Offer: offer, PaidAt: firstStart, Start: firstStart, End: nextStart}
	next := first
	next.ID, next.PaymentID, next.PaidAt, next.Start, next.End = "second", "p2", nextStart, nextStart, nextStart.AddDate(0, 0, 28)
	ack := nextStart.Add(time.Minute)
	for _, lateDelivery := range []bool{false, true} {
		var b Book
		if err := b.ApplySettlement(first); err != nil {
			t.Fatal(err)
		}
		q := Quote{Remaining: 4, Revision: "1", RefundCents: 3600}
		if err := b[0].PrepareReturn(q, nextStart.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		if !lateDelivery {
			if err := b.ApplySettlement(next); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.StopOrder(first.Scope, first.OrderID, ack.Add(222*time.Nanosecond)); err != nil {
			t.Fatal(err)
		}
		later := next
		later.ID, later.PaymentID = "after-stop", "after-stop-payment"
		require.Equal(t, ack, *b[0].StoppedAt)
		// The receipt and stop occupy the same stored microsecond.
		later.PaidAt = ack.Add(100 * time.Nanosecond)
		require.ErrorIs(t, b.ApplySettlement(later), ErrConflict)
		if err := b[0].ApplyReturn(q, ack); err != nil {
			t.Fatal(err)
		}
		if lateDelivery {
			if err := b.ApplySettlement(next); err != nil {
				t.Fatal(err)
			}
		}
		if b[1].Closed || b[1].Renewing || b[1].Summary(ack).Available != 1 {
			t.Fatal("lost the paid second period")
		}
	}
}

func TestPurchaseRefusesMalformedAndRestrictedGrants(t *testing.T) {
	at := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	scope := Scope{"space", "buyer"}
	_, err := SelectOffer("pack5", "6")
	require.ErrorIs(t, err, ErrInvalid)
	_, err = SelectOffer("single", "0")
	require.ErrorIs(t, err, ErrInvalid)
	offer, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	invoice := Settlement{OrderID: "order", ID: "first", PaymentID: "cash1", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: at.AddDate(0, 0, 28)}
	for _, tc := range []struct {
		name   string
		change func(*Settlement)
	}{
		{"missing payment identity", func(p *Settlement) { p.PaymentID = "" }},
		{"wrong billing cadence", func(p *Settlement) { p.End = p.End.AddDate(0, 0, 1) }},
		{"wrong number of shows", func(p *Settlement) { p.Offer.Units++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var book Book
			bad := invoice
			tc.change(&bad)
			require.ErrorIs(t, book.ApplySettlement(bad), ErrInvalid)
			require.Empty(t, book)
		})
	}
	var book Book
	require.NoError(t, book.ApplySettlement(invoice))
	book[0].Restricted = true
	next := invoice
	next.ID, next.PaymentID = "next", "cash2"
	next.Start, next.End = invoice.End, invoice.End.AddDate(0, 0, 28)
	require.ErrorIs(t, book.ApplySettlement(next), ErrConflict)
	require.Len(t, book, 1)
	_, err = book[0].ReturnFacts(at)
	require.ErrorIs(t, err, ErrConflict)
	require.ErrorIs(t, book[0].PrepareReturn(Quote{Revision: "1", RefundCents: 3600, Remaining: 4}, at), ErrConflict)
}

func TestReservationReleaseAndFinalizedReceipts(t *testing.T) {
	at := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)
	scope := Scope{"space", "buyer"}
	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	invoice := Settlement{OrderID: "pack", ID: "one", PaymentID: "cash", Scope: scope, Offer: offer, PaidAt: at, Start: at, End: anniversary(at, 12)}
	var book Book
	require.NoError(t, book.ApplySettlement(invoice))
	_, err = book.Reserve(scope, "", "0", at, at)
	require.ErrorIs(t, err, ErrInvalid)
	require.ErrorIs(t, book.Finish(scope, "other", "show", true), ErrConflict)
	require.ErrorIs(t, book.Finish(scope, "one", "unbooked", true), ErrConflict)
	require.NoError(t, book.Finish(scope, "one", "released", false))
	_, err = book.Reserve(scope, "delivered", "0", at, at)
	require.NoError(t, err)
	require.NoError(t, book.Finish(scope, "one", "delivered", true))
	require.ErrorIs(t, book.Finish(scope, "one", "delivered", false), ErrConflict)
	receipt := Quote{Revision: "3", RefundCents: 5600, Remaining: 4}
	require.NoError(t, book[0].ApplyReturn(receipt, at))
	require.NoError(t, book[0].PrepareReturn(receipt, at))
	require.Equal(t, receipt, *book[0].Receipt)
	require.ErrorIs(t, book.StopOrder(scope, "pack", at), ErrInvalid)
	require.ErrorIs(t, book.StopOrder(scope, "missing", at), ErrConflict)
	require.ErrorIs(t, book.StopOrder(scope, "pack", time.Time{}), ErrInvalid)
	weekly, err := SelectOffer("weekly", "0")
	require.NoError(t, err)
	sub := Settlement{OrderID: "sub", ID: "two", PaymentID: "paid", Scope: scope, Offer: weekly, PaidAt: at, Start: at, End: at.AddDate(0, 0, 28)}
	require.NoError(t, book.ApplySettlement(sub))
	require.NoError(t, book.StopOrder(scope, sub.OrderID, at))
	require.NoError(t, book.StopOrder(scope, sub.OrderID, at.Add(time.Hour)))
	require.Equal(t, &at, book[1].StoppedAt)
}

func TestReserveFundedSkipsOnlyConclusiveRestrictions(t *testing.T) {
	at := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	scope := Scope{"space", "payer"}
	offer, err := SelectOffer("pack5", "0")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		replay  bool
		failure error
		want    string
	}{
		{"oldest fenced, next wins", false, ErrFundingRestricted, "second"},
		{"ambiguous conflict aborts", false, ErrConflict, ""},
		{"failed read aborts", false, errors.New("funding lookup failed"), ""},
		{"fenced replay keeps binding", true, ErrFundingRestricted, ""},
		{"healthy replay keeps binding", true, nil, "oldest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b Book
			for i, id := range []string{"latest", "second", "oldest"} {
				start := at.AddDate(0, 0, -i)
				if err := b.ApplySettlement(Settlement{OrderID: "order" + id, ID: id, PaymentID: "pay" + id, Scope: scope, Offer: offer, PaidAt: start, Start: start, End: start.AddDate(1, 0, 0)}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.replay {
				b[2].Uses = []Use{{ShowID: "target"}}
			}
			var calls []string
			p, err := b.ReserveFunded(scope, "target", "0", at, at, func(p *Purchase) error {
				calls = append(calls, p.ID)
				if p.ID == "oldest" {
					return tc.failure
				}
				return nil
			})
			if tc.want == "" {
				if p != nil || !errors.Is(err, tc.failure) || len(calls) != 1 || len(b[1].Uses) != 0 {
					t.Fatalf("source=%v err=%v calls=%v", p, err, calls)
				}
			} else if err != nil || p.ID != tc.want {
				t.Fatalf("source=%v err=%v calls=%v", p, err, calls)
			}
			if !tc.replay && len(b[2].Uses) != 0 {
				t.Fatal("rejected source mutated")
			}
		})
	}
}

func TestReserveFundedEqualStartUsesOriginalInvoiceID(t *testing.T) {
	at := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	scope := Scope{"space", "payer"}
	offer, err := SelectOffer("pack5", "0")
	require.NoError(t, err)
	var b Book
	for _, id := range []string{"b", "a"} {
		require.NoError(t, b.ApplySettlement(Settlement{OrderID: "order" + id, ID: id, PaymentID: "pay" + id, Scope: scope, Offer: offer, PaidAt: at, Start: at, End: at.AddDate(1, 0, 0)}))
	}
	id, err := b.Reserve(scope, "target", "0", at, at)
	require.NoError(t, err)
	require.Equal(t, "a", id)
}

func TestRedemptionUsesFundedCapacityWithoutChannelAffinity(t *testing.T) {
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	scope := Scope{"creator", "payer"}
	var book Book
	add := func(id, tier string, offset time.Duration) {
		offer, err := SelectOffer("pack5", tier)
		require.NoError(t, err)
		start := at.Add(offset)
		require.NoError(t, book.ApplySettlement(Settlement{ID: id, PaymentID: "pi" + id, OrderID: "order" + id, Scope: scope, Offer: offer, Start: start, End: start.AddDate(1, 0, 0), PaidAt: start}))
	}
	add("small", "0", -time.Hour)
	add("medium", "1", 0)
	check := func(*Purchase) error { return nil }
	for _, tc := range []struct{ show, tier, want string }{{"first-channel", "0", "small"}, {"another-channel", "1", "medium"}, {"third-channel", "0", "small"}} {
		p, err := book.ReserveFunded(scope, tc.show, tc.tier, at, at, check)
		require.NoError(t, err)
		require.Equal(t, tc.want, p.ID)
	}
	_, err := book.ReserveFunded(scope, "too-big", "2", at, at, check)
	require.ErrorIs(t, err, ErrRedemptionAudienceExceedsBand)
	_, err = book.ReserveFunded(scope, "bad-tier", "", at, at, check)
	require.ErrorIs(t, err, ErrRedemptionAudienceUnverified)
	// A larger pack also serves a smaller channel after the cheaper pack is exhausted.
	for i := 0; i < 3; i++ {
		_, err = book.ReserveFunded(scope, string(rune('a'+i)), "0", at, at, check)
		require.NoError(t, err)
	}
	p, err := book.ReserveFunded(scope, "fourth-channel", "0", at, at, check)
	require.NoError(t, err)
	require.Equal(t, "medium", p.ID)
	offline := errors.New("payment authority unavailable")
	_, err = book.ReserveFunded(scope, "large", "5", at, at, func(*Purchase) error { return offline })
	require.ErrorIs(t, err, offline)
	_, err = book.ReserveFunded(scope, "large", "5", at, at, func(*Purchase) error { return ErrFundingRestricted })
	require.ErrorIs(t, err, ErrConflict)
	require.NotErrorIs(t, err, ErrRedemptionAudienceExceedsBand)
	// Cross-payer, inaccessible and invalid credit are never counted as insufficient paid capacity.
	_, err = book.ReserveFunded(Scope{"creator", "other"}, "large", "5", at, at, check)
	require.NotErrorIs(t, err, ErrRedemptionAudienceExceedsBand)
	for _, tier := range []string{"", "6", "00", "/"} {
		require.False(t, (Offer{Tier: tier}).CoversTier("0"))
	}
	require.False(t, (Offer{Tier: "5"}).CoversTier("6"))
}

// A show draws on a purchase of its own tier first, then the cheapest that
// covers it, and only on a tie the oldest (founder: "Matching tier first").
func TestRedemptionMatchesTierFirstThenCheapest(t *testing.T) {
	at := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	scope := Scope{"creator", "payer"}
	check := func(*Purchase) error { return nil }
	book := func(t *testing.T, packs ...[3]string) Book { // plan, tier, id; older first
		t.Helper()
		var b Book
		for i, p := range packs {
			offer, err := SelectOffer(p[0], p[1])
			require.NoError(t, err)
			start := at.Add(time.Duration(i-len(packs)) * time.Hour)
			require.NoError(t, b.ApplySettlement(Settlement{ID: p[2], PaymentID: "pi" + p[2], OrderID: "order" + p[2], Scope: scope, Offer: offer, Start: start, End: start.AddDate(1, 0, 0), PaidAt: start}))
		}
		return b
	}
	t.Run("own tier before an older larger pack", func(t *testing.T) {
		b := book(t, [3]string{"pack5", "4", "older-tier4"}, [3]string{"pack5", "0", "tier0"})
		for i := range 5 {
			p, err := b.ReserveFunded(scope, "show"+strconv.Itoa(i), "0", at, at, check)
			require.NoError(t, err)
			require.Equal(t, "tier0", p.ID, "the tier-0 pack has units left")
		}
		p, err := b.ReserveFunded(scope, "show5", "0", at, at, check)
		require.NoError(t, err)
		require.Equal(t, "older-tier4", p.ID) // only once the own tier is used up
	})
	t.Run("cheapest covering pack when none matches", func(t *testing.T) {
		b := book(t, [3]string{"pack5", "4", "tier4"}, [3]string{"pack5", "2", "tier2"}, [3]string{"pack5", "3", "tier3"})
		p, err := b.ReserveFunded(scope, "show", "1", at, at, check)
		require.NoError(t, err)
		require.Equal(t, "tier2", p.ID)
	})
	t.Run("a tie falls back to the oldest", func(t *testing.T) {
		b := book(t, [3]string{"pack5", "3", "old"}, [3]string{"pack5", "3", "new"})
		p, err := b.ReserveFunded(scope, "show", "1", at, at, check)
		require.NoError(t, err)
		require.Equal(t, "old", p.ID)
		own := book(t, [3]string{"pack10", "1", "old-own"}, [3]string{"pack5", "1", "new-own"})
		p, err = own.ReserveFunded(scope, "show", "1", at, at, check)
		require.NoError(t, err)
		require.Equal(t, "old-own", p.ID) // own tier: oldest first, whatever the pack size
	})
}
