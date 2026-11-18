package showpurchase

import (
	"errors"
	"testing"
	"time"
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
	for _, s := range []Settlement{{"p2", "p2", "payment-2", scope, p10, at, at, anniversary(at, 12)}, {"p1", "p1", "payment-1", scope, p, at, at.AddDate(0, 0, -1), anniversary(at.AddDate(0, 0, -1), 12)}} {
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
		if err := b.StopOrder(first.Scope, first.OrderID, ack); err != nil {
			t.Fatal(err)
		}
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
