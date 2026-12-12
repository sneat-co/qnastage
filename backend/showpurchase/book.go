package showpurchase

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Settlement comes from the authenticated Paymentus settlement consumer,
// matched to the original checkout payer, Space and immutable offer. A
// recurring invoice is one purchase period with a distinct ID. No HTTP
// handler accepts settlement or delivery assertions from the buyer.
type Settlement struct {
	OrderID            string
	ID                 string
	PaymentID          string
	Scope              Scope
	Offer              Offer
	PaidAt, Start, End time.Time
	// DiscountCents and DiscountCode are the order's first-purchase discount
	// (S6); the payment paid AmountPaidCents.
	DiscountCents int
	DiscountCode  string
}
type Use struct {
	ShowID    string
	Delivered bool
}
type ReferralHold struct {
	EarningID          string
	BeneficiarySpaceID string
	ShowID             string
}
type Purchase struct {
	RenewalReference *RenewalReference
	NextRenewal      *NextRenewal
	Settlement
	Receipt       *Quote
	Pending       *Quote
	Restricted    bool
	DisputeOpen   bool
	DisputeLost   bool
	ReferralHolds []ReferralHold
	PayingSpaceID string
	StoppedAt     *time.Time
	Uses          []Use
	Closed        bool
	Renewing      bool
	Revision      uint64
}
type Summary struct {
	RenewalStopped      bool        `json:"renewalStopped,omitempty"`
	PurchaseID          string      `json:"purchaseID"`
	Plan                string      `json:"plan"`
	Tier                string      `json:"tier"`
	Available           int         `json:"available"`
	Reserved            int         `json:"reserved"`
	Delivered           int         `json:"delivered"`
	Renewing            bool        `json:"renewing"`
	Closed              bool        `json:"closed"`
	PeriodEnd           time.Time   `json:"periodEnd"`
	PeriodStart         time.Time   `json:"periodStart"`
	ScheduledGrants     []time.Time `json:"scheduledGrants"`
	NextGrantAt         *time.Time  `json:"nextGrantAt,omitempty"`
	Expired             bool        `json:"expired"`
	RefundEstimateCents *int64      `json:"refundEstimateCents,omitempty"`
	PendingReturn       *Quote      `json:"pendingReturn,omitempty"`
	Restricted          bool        `json:"restricted"`
	DisputeOpen         bool        `json:"disputeOpen,omitempty"`
	DisputeLost         bool        `json:"disputeLost,omitempty"`
	TotalUnits          int         `json:"totalUnits"`
}
type Book []Purchase

// ApplySettlement is called inside the owning store's serialized transaction.
// Never re-price a historical purchase from today's catalogue on a retry.
func (b *Book) ApplySettlement(s Settlement) error {
	if s.OrderID == "" || s.ID == "" || s.PaymentID == "" || s.Scope.SpaceID == "" || s.Scope.PayerUserID == "" || s.PaidAt.IsZero() || s.Start.IsZero() || !s.End.After(s.Start) || !s.validDiscount() {
		return ErrInvalid
	}
	s.PaidAt, s.Start, s.End = s.PaidAt.UTC(), s.Start.UTC(), s.End.UTC()
	if !s.validPurchasePeriod() {
		return ErrInvalid
	}
	// Firestore truncates timestamps to microseconds. Validate the provider's full period above,
	// then retain the same precision for the initial grant and every replay.
	s.PaidAt = s.PaidAt.Truncate(time.Microsecond)
	s.Start = s.Start.Truncate(time.Microsecond)
	s.End = s.End.Truncate(time.Microsecond)
	for _, p := range *b {
		if p.ID == s.ID || p.PaymentID == s.PaymentID {
			if p.Settlement != s {
				return ErrConflict
			}
			return nil
		}
	}
	// A second provider receipt must not grant an order or billing period twice.
	var stop *time.Time
	for _, p := range *b {
		if p.OrderID != s.OrderID {
			continue
		}
		if p.Restricted {
			return ErrConflict
		}
		if p.StoppedAt != nil {
			stop = p.StoppedAt
			if !s.Start.Before(p.End) && !s.PaidAt.Before(*stop) {
				return ErrConflict
			}
		}
		if p.Scope != s.Scope || p.Offer != s.Offer || !p.Offer.Recurring() || (s.Start.Before(p.End) && p.Start.Before(s.End)) {
			return ErrConflict
		}
	}
	// The host has already verified these frozen commercial terms against the
	// initiating order, including the amount, currency, and period of the invoice.
	// Versioned terms were checked together with the period above.
	if s.Offer.OfferVersion == "" {
		units := map[string]int{"pack1": 1, "pack5": 5, "pack10": 10, "weekly": 4, "monthly": 12}
		if units[s.Offer.Plan] == 0 || s.Offer.Units != units[s.Offer.Plan] || s.Offer.SingleCents <= 0 || s.Offer.PaidCents <= 0 || len(s.Offer.Tier) != 1 || s.Offer.Tier[0] < '0' || s.Offer.Tier[0] > '5' {
			return ErrInvalid
		}
	}
	*b = append(*b, Purchase{Settlement: s, Revision: 1, Renewing: s.Offer.Recurring() && stop == nil, StoppedAt: stop})
	return nil
}

func (s Settlement) validPurchasePeriod() bool {
	if s.Offer.OfferVersion != "" {
		term, err := s.Offer.versionedTerm()
		if err != nil {
			return false
		}
		if term.Interval == "" {
			return s.Offer.EffectiveCurrency() == packCurrency && s.Start.Equal(s.PaidAt) && s.End.Equal(PackPeriodEnd(s.PaidAt))
		}
		if term.Interval == "week" {
			return s.End.Equal(s.Start.AddDate(0, 0, 7*int(term.IntervalCount)))
		}
	} else if s.Offer.Plan == "weekly" {
		return s.End.Equal(s.Start.AddDate(0, 0, 28))
	}
	end := anniversary(s.Start, 12)
	leapDay := end.AddDate(0, 0, 1)
	return s.End.Equal(end) || ((s.Offer.Plan == "monthly" || s.Offer.OfferVersion != "") && s.Start.Month() == time.February &&
		s.Start.Day() == 28 && leapDay.Day() == 29 && s.End.Equal(leapDay))
}

func (p Purchase) Covers(at time.Time) bool { return !at.Before(p.Start) && at.Before(p.End) }

func (p Purchase) showCounts() (delivered, reserved int) {
	for _, u := range p.Uses {
		if u.Delivered {
			delivered++
		} else {
			reserved++
		}
	}
	return delivered, reserved
}

func (p Purchase) Summary(at time.Time) Summary {
	s := Summary{RenewalStopped: p.StoppedAt != nil, PurchaseID: p.ID, Plan: p.Offer.Plan, Tier: p.Offer.Tier, Renewing: p.Renewing && !at.Before(p.Start) && at.Before(p.End), Closed: p.Closed, PeriodEnd: p.End, PeriodStart: p.Start, Expired: !at.Before(p.End), TotalUnits: p.Offer.Units, PendingReturn: p.Pending, Restricted: p.Restricted, DisputeOpen: p.DisputeOpen, DisputeLost: p.DisputeLost, ScheduledGrants: []time.Time{}}
	s.Delivered, s.Reserved = p.showCounts()
	if p.Closed || p.Restricted || p.Pending != nil || at.Before(p.Start) || !at.Before(p.End) {
		return s
	}
	unlocked := p.Offer.Units
	if p.Offer.Recurring() {
		unlocked = 1
		for i := 1; i < p.Offer.Units; i++ {
			next := p.Start.AddDate(0, 0, 7*i)
			if p.Offer.Plan == "monthly" || p.Offer.Plan == "solo-monthly" || p.Offer.Plan == "studio-monthly" {
				next = anniversary(p.Start, i)
			}
			if at.Before(next) {
				if s.NextGrantAt == nil {
					s.NextGrantAt = &next
				}
				s.ScheduledGrants = append(s.ScheduledGrants, next)
				continue
			}
			unlocked++
		}
	}
	s.Available = max(0, unlocked-len(p.Uses))
	return s
}

// Reserve binds a show to its oldest eligible purchase in the same transaction
// as booking. Retrying a reservation returns its original source. The caller
// obtains showID and tier from the authorized show, never from a participant.
func (b Book) Reserve(scope Scope, showID, tier string, at, scheduled time.Time) (string, error) {
	p, err := b.ReservePurchase(scope, showID, tier, at, scheduled)
	if err != nil {
		return "", err
	}
	return p.ID, nil
}

// ReservePurchase returns the bound purchase so its funding can be verified
// before the caller commits the reservation.
func (b Book) ReservePurchase(scope Scope, showID, tier string, at, scheduled time.Time) (*Purchase, error) {
	return b.ReserveFunded(scope, showID, tier, at, scheduled, func(*Purchase) error { return nil })
}

// ErrFundingRestricted identifies a confirmed reversal or quarantine of the
// exact original payment. A missing receipt, mismatched identity or failed read
// cannot establish this result.
var ErrFundingRestricted = fmt.Errorf("%w: original payment restricted", ErrConflict)

// coversShow is called only after the show's audience has been verified.
// Solo and Studio carry room limits on the purchase instead of an audience
// band. A subscription, an unknown offer or a repriced pack cannot substitute.
func (o Offer) coversShow(tier string) bool {
	if o.OfferVersion == "" {
		return o.CoversTier(tier)
	}
	term, err := o.versionedTerm()
	return err == nil && term.Interval == "" && o.EffectiveCurrency() == packCurrency
}

// ReserveFunded checks eligible candidates in purchase order inside the show
// transaction. A replay verifies its original binding and cannot switch payer
// or funding source.
func (b Book) ReserveFunded(scope Scope, showID, tier string, at, scheduled time.Time, check func(*Purchase) error) (*Purchase, error) {
	if showID == "" || at.IsZero() || scheduled.IsZero() || check == nil {
		return nil, ErrInvalid
	}
	if !(Offer{Tier: "5"}).CoversTier(tier) {
		return nil, ErrRedemptionAudienceUnverified
	}
	var candidates, smaller []*Purchase
	for i := range b {
		p := &b[i]
		for _, u := range p.Uses {
			if u.ShowID == showID && p.Scope.SpaceID == scope.SpaceID {
				if p.Scope != scope || !p.Offer.coversShow(tier) || !p.Covers(scheduled) || p.Restricted || p.Closed || p.Pending != nil {
					return nil, ErrConflict
				}
				if err := check(p); err != nil {
					return nil, err
				}
				return p, nil
			}
		}
		if p.Scope == scope && p.Summary(at).Available > 0 && p.Covers(scheduled) {
			if p.Offer.coversShow(tier) {
				candidates = append(candidates, p)
			} else {
				smaller = append(smaller, p)
			}
		}
	}
	slices.SortFunc(candidates, func(a, b *Purchase) int { return redemptionOrder(a, b, tier) })
	for _, p := range candidates {
		if err := check(p); err != nil {
			if errors.Is(err, ErrFundingRestricted) {
				continue
			}
			return nil, err
		}
		p.Uses = append(p.Uses, Use{ShowID: showID})
		p.Revision++
		return p, nil
	}
	for _, p := range smaller {
		if err := check(p); err != nil {
			if errors.Is(err, ErrFundingRestricted) {
				continue
			}
			return nil, err
		}
		return nil, ErrRedemptionAudienceExceedsBand
	}
	return nil, ErrConflict
}

// redemptionOrder is the order a show of tier draws on covering purchases
// (founder, 2026-11-20: "Matching tier first"): a purchase of the show's own
// tier first, then the cheapest that covers it (the lowest price per show),
// and only on a tie the oldest start, then the invoice ID.
func redemptionOrder(a, b *Purchase, tier string) int {
	if ownA, ownB := a.Offer.Tier == tier, b.Offer.Tier == tier; ownA != ownB {
		if ownA {
			return -1
		}
		return 1
	} else if !ownA {
		// a's price per show against b's, without division.
		if c := cmp.Compare(int64(a.Offer.PaidCents)*int64(b.Offer.Units), int64(b.Offer.PaidCents)*int64(a.Offer.Units)); c != 0 {
			return c
		}
	}
	if order := a.Start.Compare(b.Start); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

// Finish applies the authoritative outcome of the reserved show. The owning
// show transaction fences terminal outcomes so an old cancellation cannot
// race a later booking of the same show. A delivered unit cannot be restored.
func (b Book) Finish(scope Scope, purchaseID, showID string, delivered bool) error {
	for i := range b {
		p := &b[i]
		if p.ID != purchaseID || p.Scope != scope {
			continue
		}
		for j, u := range p.Uses {
			if u.ShowID != showID {
				continue
			}
			if u.Delivered {
				if delivered {
					return nil
				}
				return ErrConflict
			}
			if delivered {
				p.Uses[j].Delivered = true
			} else {
				p.Uses = slices.Delete(p.Uses, j, j+1)
			}
			p.Revision++
			return nil
		}
		if !delivered {
			return nil
		}
	}
	return ErrConflict
}

// Find confines every operation to the purchase's Space and original payer.
func (b Book) Find(scope Scope, id string) (*Purchase, error) {
	for i := range b {
		if b[i].ID == id && b[i].Scope == scope {
			return &b[i], nil
		}
	}
	return nil, ErrConflict
}

// ReturnFacts contains authoritative commercial terms for a Paymentus quote.
// The revision changes with each booking, delivery, release or renewal change.
// The host must additionally prove this settled payment is still eligible.
type ReturnFacts struct {
	PaidCents, SingleCents, Units, Delivered, Reserved int64
	Revision                                           string
	Recurring                                          bool
}

func (p Purchase) ReturnFacts(now time.Time) (ReturnFacts, error) {
	if p.Closed || p.Restricted || (p.Pending == nil && !p.Covers(now)) {
		return ReturnFacts{}, ErrConflict
	}
	delivered, reserved := p.showCounts()
	return ReturnFacts{int64(p.AmountPaidCents()), int64(p.Offer.SingleCents), int64(p.Offer.Units), int64(delivered), int64(reserved), strconv.FormatUint(p.Revision, 10), p.Offer.Recurring()}, nil
}

// PrepareReturn pins a validated Paymentus quote while its external provider
// stop and wallet settlement are reconciled. Bookings, renewal and unrelated
// confirmations cannot consume or change the locked entitlement.
func (p *Purchase) PrepareReturn(q Quote, now time.Time) error {
	if p.Closed && p.Receipt != nil && *p.Receipt == q {
		return nil
	}
	facts, err := p.ReturnFacts(now)
	if err != nil {
		return err
	}
	if (p.Pending != nil && *p.Pending != q) || q.Revision != facts.Revision || facts.Reserved != 0 || q.RefundCents <= 0 || q.Remaining != facts.Units-facts.Delivered || q.Remaining <= 0 {
		return ErrConflict
	}
	p.Pending = &q
	return nil
}

// ApplyReturn finalizes the confirmed Paymentus credit together with retirement.
func (p *Purchase) ApplyReturn(confirmed Quote, now time.Time) error {
	if p.Closed && p.Receipt != nil && *p.Receipt == confirmed {
		return nil
	}
	if err := p.PrepareReturn(confirmed, now); err != nil {
		return err
	}
	p.Closed, p.Renewing, p.Receipt, p.Pending = true, false, &confirmed, nil
	p.Revision++
	return nil
}

// StopOrder records the provider's acknowledged cut-off on the entire
// subscription without changing any paid invoice's entitlement window.
func (b Book) StopOrder(scope Scope, id string, at time.Time) error {
	if at.IsZero() {
		return ErrInvalid
	}
	found := false
	for i := range b {
		p := &b[i]
		if p.Scope != scope || p.OrderID != id {
			continue
		}
		if !p.Offer.Recurring() {
			return ErrInvalid
		}
		found = true
		if p.StoppedAt != nil {
			continue
		}
		utc := at.UTC().Truncate(time.Microsecond)
		p.StoppedAt = &utc
		p.Renewing = false
		if p.Pending == nil && !p.Closed {
			p.Revision++
		}
	}
	if !found {
		return ErrConflict
	}
	return nil
}
