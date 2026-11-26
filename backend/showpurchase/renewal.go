package showpurchase

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/sneat-co/qnastage/backend/const4qnastage"
)

const (
	RenewalAwaiting   = "awaiting_acceptance"
	RenewalAccepted   = "accepted"
	RenewalUnchanged  = "unchanged"
	RenewalAuthorized = "authorized"
)

var ErrRenewalUnavailable = errors.New("reviewed renewal is unavailable")
var ErrRenewalTooEarly = fmt.Errorf("%w: eligibility must be rechecked closer to the end of the period", ErrConflict)
var ErrRenewalNeedsAcceptance = fmt.Errorf("%w: the next price needs acceptance", ErrConflict)

// RenewalReference is the original channel to measure before another billing
// period. It does not constrain which qualifying show redeems a paid unit.
type RenewalReference struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelID"`
}

func (r RenewalReference) Valid() bool {
	return (ChannelIdentity{Platform: r.Platform, ID: r.ChannelID}).Valid()
}

type NextRenewal struct {
	PeriodStart                          time.Time
	QuotedRevision, Decision, AcceptedBy string
	AcceptedAt                           *time.Time
}

func (p Purchase) ValidRenewalState() bool {
	r, n := p.RenewalReference, p.NextRenewal
	if r == nil {
		return n == nil
	}
	if !p.Offer.Recurring() || !r.Valid() {
		return false
	}
	if n == nil {
		return true
	}
	if _, err := hex.DecodeString(n.QuotedRevision); err != nil || !n.PeriodStart.Equal(p.End) || len(n.QuotedRevision) != 64 {
		return false
	}
	consented := n.AcceptedBy == p.Scope.PayerUserID && n.AcceptedBy != "" && n.AcceptedAt != nil && !n.AcceptedAt.IsZero() && !n.AcceptedAt.Before(p.Start) && n.AcceptedAt.Before(n.PeriodStart)
	empty := n.AcceptedBy == "" && n.AcceptedAt == nil
	switch n.Decision {
	case RenewalAccepted:
		return consented
	case RenewalAwaiting, RenewalUnchanged:
		return empty
	case RenewalAuthorized:
		return empty || consented
	}
	return false
}

type RenewalStore interface {
	ReadRenewal(context.Context, Scope, string) (Purchase, error)
	// UpdateRenewal rereads the exact payer's receipt and original funding inside
	// its serializable transaction. The callback performs no network operation.
	UpdateRenewal(context.Context, Scope, string, func(*Purchase) error) error
}
type RenewalQuote struct {
	PurchaseID         string    `json:"purchaseID"`
	PeriodStart        time.Time `json:"periodStart"`
	Plan               string    `json:"plan"`
	CurrentAmountMinor int       `json:"currentAmountMinor"`
	AmountMinor        int       `json:"amountMinor"`
	Currency           string    `json:"currency"`
	Tier               string    `json:"tier"`
	Decision           string    `json:"decision"`
	Revision           string    `json:"revision"`
}
type RenewalReviews interface {
	Review(context.Context, Scope, string) (RenewalQuote, error)
	Accept(context.Context, Scope, string, string) (RenewalQuote, error)
}
type Renewals struct {
	store     RenewalStore
	resolver  PurchaseAudienceResolver
	now       func() time.Time
	maxAge    time.Duration
	admission AdmissionPolicy
}

func NewRenewals(store RenewalStore, resolver PurchaseAudienceResolver, now func() time.Time, maxAge time.Duration, admission ...AdmissionPolicy) (*Renewals, error) {
	if store == nil || resolver == nil || now == nil || maxAge <= 0 {
		return nil, ErrInvalid
	}
	return &Renewals{store, resolver, now, maxAge, admissionPolicy(admission)}, nil
}
func (p Purchase) renewable(at time.Time) bool {
	return p.RenewalReference != nil && p.ValidRenewalState() && p.Renewing && !p.Closed && !p.Restricted && p.Pending == nil && p.StoppedAt == nil && p.Covers(at)
}

type renewalSample struct {
	purchase Purchase
	locator  ChannelLocator
	audience VerifiedAudience
	offer    Offer
	revision string
}

func (r *Renewals) measure(ctx context.Context, scope Scope, id string) (renewalSample, error) {
	var sample renewalSample
	p, err := r.store.ReadRenewal(ctx, scope, id)
	if err != nil {
		return sample, err
	}
	if p.ID != id || p.Scope != scope || !p.renewable(r.now()) {
		return sample, ErrConflict
	}
	// Versioned offers remain readable after payment, but need approved
	// entitlement and renewal terms before a successor can be authorized.
	if p.Offer.OfferVersion != "" {
		return sample, ErrCheckoutPlanUnavailable
	}
	ref := *p.RenewalReference
	loc := ChannelLocator{Platform: ref.Platform, Handle: ref.ChannelID}
	a, err := r.resolver.ResolvePurchaseAudience(ctx, scope, loc)
	if err != nil {
		return sample, err
	}
	if a.ChannelID != ref.ChannelID || a.CheckFresh(loc, r.now(), r.maxAge) != nil {
		return sample, ErrAudienceUnverified
	}
	_, tier := const4qnastage.AudienceBand(a.Subscribers)
	offer, _ := SelectOffer(p.Offer.Plan, tier)
	revision := renewalRevision(p, ref, offer)
	return renewalSample{p, loc, a, offer, revision}, nil
}
func renewalRevision(p Purchase, ref RenewalReference, o Offer) string {
	return commitment([]any{"qnastage.renewal.review.1", p.Scope, p.OrderID, p.ID, p.End.UTC(), p.Offer, ref, o})
}
func (r *Renewals) apply(ctx context.Context, scope Scope, id, action, accepted string, onAuthorized func(Purchase, Offer, bool) error) (RenewalQuote, error) {
	var out RenewalQuote
	x, err := r.measure(ctx, scope, id)
	if err != nil {
		return out, err
	}
	err = r.store.UpdateRenewal(ctx, scope, id, func(p *Purchase) error {
		first := false // A database retry must replace the prior attempt’s result.
		at := r.now().UTC()
		if !p.renewable(at) || p.ID != x.purchase.ID || p.Scope != scope || p.OrderID != x.purchase.OrderID || !p.End.Equal(x.purchase.End) || *p.RenewalReference != *x.purchase.RenewalReference || p.Offer != x.purchase.Offer || x.audience.CheckFresh(x.locator, at, r.maxAge) != nil {
			return ErrConflict
		}
		n := p.NextRenewal
		if n != nil && n.Decision == RenewalAuthorized && n.QuotedRevision != x.revision {
			return ErrConflict
		}
		if action == "accept" && (accepted != x.revision || n == nil || n.QuotedRevision != accepted) {
			return ErrPurchaseQuoteChanged
		}
		if n == nil || n.QuotedRevision != x.revision {
			decision := RenewalAwaiting
			if x.offer == p.Offer {
				decision = RenewalUnchanged
			}
			n = &NextRenewal{PeriodStart: p.End, QuotedRevision: x.revision, Decision: decision}
			p.NextRenewal = n
		}
		if action == "accept" && n.Decision == RenewalAwaiting {
			n.Decision, n.AcceptedBy, n.AcceptedAt = RenewalAccepted, scope.PayerUserID, &at
		}
		if action == "authorize" && (n.Decision == RenewalAccepted || n.Decision == RenewalUnchanged) {
			// A current recheck is required close to the upcoming charge.
			if p.End.Sub(at) > r.maxAge {
				return ErrRenewalTooEarly
			}
			n.Decision = RenewalAuthorized
			first = true
		}
		if onAuthorized != nil && n.Decision == RenewalAuthorized {
			if err := onAuthorized(*p, x.offer, first); err != nil {
				return err
			}
		}
		out = RenewalQuote{id, p.End, x.offer.Plan, p.Offer.PaidCents, x.offer.PaidCents, "EUR", x.offer.Tier, n.Decision, n.QuotedRevision}
		return nil
	})
	if err != nil {
		return RenewalQuote{}, err
	}
	return out, nil
}
func (r *Renewals) Review(ctx context.Context, scope Scope, id string) (RenewalQuote, error) {
	return r.apply(ctx, scope, id, "review", "", nil)
}
func (r *Renewals) Accept(ctx context.Context, scope Scope, id, revision string) (RenewalQuote, error) {
	if err := r.admission.Check(); err != nil {
		return RenewalQuote{}, err
	}
	return r.apply(ctx, scope, id, "accept", revision, nil)
}

// Authorize is called by the provider's bounded-phase coordinator. It approves
// exactly one upcoming cycle. A changed price cannot produce a permit until
// this payer has accepted that specific offer and it is still current.
type RenewalPermit struct {
	RenewalQuote
	// Only the caller that committed the original dispatch fence may send.
	// Replays identify the existing operation for read-only reconciliation.
	FirstSend bool
}

func (r *Renewals) Authorize(ctx context.Context, scope Scope, id string) (RenewalPermit, error) {
	if err := r.admission.Check(); err != nil {
		return RenewalPermit{}, err
	}
	var first bool
	q, err := r.authorize(ctx, scope, id, func(_ Purchase, _ Offer, acquired bool) error {
		first = acquired
		return nil
	})
	return RenewalPermit{q, first && err == nil}, err
}

func (r *Renewals) authorize(ctx context.Context, scope Scope, id string, prepare func(Purchase, Offer, bool) error) (RenewalQuote, error) {
	q, err := r.apply(ctx, scope, id, "authorize", "", prepare)
	if err == nil && q.Decision != RenewalAuthorized {
		err = ErrRenewalNeedsAcceptance
	}
	return q, err
}

// MatchesAuthorizedRenewal connects the verified successor invoice to one
// existing owner's authorized period. Duplicate settlement retains that same binding.
func MatchesAuthorizedRenewal(parent Purchase, order Order, paid Invoice, ref ProviderRenewalReference) bool {
	n := parent.NextRenewal
	return parent.ValidRenewalState() && parent.RenewalReference != nil && *parent.RenewalReference == ref.Channel && parent.ID == ref.PreviousInvoice && parent.Scope == order.Scope && order.ID == NextRenewalOrderID(parent) && paid.OrderID == order.ID && n != nil && n.Decision == RenewalAuthorized && (order.Offer == parent.Offer || n.AcceptedBy == parent.Scope.PayerUserID && n.AcceptedAt != nil) && n.PeriodStart.Truncate(time.Microsecond).Equal(paid.Start.Truncate(time.Microsecond)) && n.QuotedRevision == renewalRevision(parent, ref.Channel, order.Offer)
}

// Reconcile recovers an earlier dispatch decision for the original financial
// order without another channel lookup. It never releases a new send right,
// including when the period expired or the creator's audience has since grown.
// Paymentus separately verifies the original provider object and stop fence.
func (r *Renewals) Reconcile(ctx context.Context, scope Scope, previousInvoice string, frozen Order) (RenewalPermit, error) {
	p, err := r.store.ReadRenewal(ctx, scope, previousInvoice)
	if err != nil {
		return RenewalPermit{}, err
	}
	if p.ID != previousInvoice || p.Scope != scope || p.RenewalReference == nil {
		return RenewalPermit{}, ErrConflict
	}
	ref := ProviderRenewalReference{Channel: *p.RenewalReference, PreviousInvoice: previousInvoice}
	if !MatchesAuthorizedRenewal(p, frozen, Invoice{OrderID: frozen.ID, Start: p.End}, ref) {
		return RenewalPermit{}, ErrConflict
	}
	q := RenewalQuote{PurchaseID: p.ID, PeriodStart: p.End, Plan: frozen.Offer.Plan, CurrentAmountMinor: p.Offer.PaidCents, AmountMinor: frozen.Offer.PaidCents, Currency: "EUR", Tier: frozen.Offer.Tier, Decision: RenewalAuthorized, Revision: p.NextRenewal.QuotedRevision}
	return RenewalPermit{RenewalQuote: q}, nil
}
