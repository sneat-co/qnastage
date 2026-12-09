package showpurchase

import (
	"context"
	"errors"
	"reflect"
	"time"

	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
)

// MaxDiscountCodes is the most first-purchase discount IDs one checkout may
// present: a voucher and a code (no stacking; the voucher wins).
const MaxDiscountCodes = 2

// PackDiscountHold is how long a pack checkout holds its reserved discount
// claim, from its reservation just before admission: past the order's
// CreatedAt + 24 h (its one hosted session's expiry), within Invitus's 26 h
// MaxReservationHold. A voucher valid for less gets no pack discount
// (reason "expired"). A reserved claim past it counts as free, so a lost
// expiry event can not lock a payer or a channel forever.
const PackDiscountHold = 25 * time.Hour

// ReleaseSkew is the clock margin around a claim's hold: a checkout stops
// being payable this long before its claim stops being live (another
// checkout may then take it), and a hold-expired release waits this long
// past its end.
// Founder: 15 minutes covers a slow 3-D Secure confirmation after the
// checkout's own cap.
const ReleaseSkew = 15 * time.Minute

// HostedSessionLife is how long a pack order's one hosted session is
// payable after the order's CreatedAt.
const HostedSessionLife = 24 * time.Hour

// FirstDiscount is a first-purchase discount decided for a checkout: the
// list price, the amount off and what is paid. Kind is "" when none applies;
// Reason then says why a presented discount does not apply.
type FirstDiscount struct {
	Kind          string `json:"kind,omitempty"`
	CodeID        string `json:"codeID,omitempty"`
	ListCents     int    `json:"listCents"`
	DiscountCents int    `json:"discountCents"`
	PaidCents     int    `json:"paidCents"`
	Reason        string `json:"reason,omitempty"`
}

// Applies reports whether the discount takes money off.
func (d FirstDiscount) Applies() bool { return d.Kind != "" && d.DiscountCents > 0 }

// Paymentus is the checkout input for the discount over units, nil for none.
func (d FirstDiscount) Paymentus(units int) *p.FirstPurchaseDiscount {
	if !d.Applies() {
		return nil
	}
	return &p.FirstPurchaseDiscount{Kind: p.FirstDiscountKind(d.Kind), CodeID: d.CodeID, ListMinor: int64(d.ListCents), AmountOffMinor: int64(d.DiscountCents), Units: units}
}

// PackDiscountRequest is a one-off pack checkout's first-purchase discount
// question: who pays for which verified channel, with which presented IDs.
type PackDiscountRequest struct {
	Scope   Scope
	Channel ChannelIdentity
	Codes   []string
	Offer   Offer
	// OrderID is the pack order the claim is reserved for (its charge ref);
	// empty at quote.
	OrderID   string
	ExpiresAt time.Time
}

// ReleaseProof names the proof that a discount claim's checkout can never be
// paid: a claim is released on one of these only, never while a provider
// checkout for it may still be paid.
type ReleaseProof string

const (
	// ReleaseUnadmitted: a pack admission failed and the order is proven absent.
	ReleaseUnadmitted ReleaseProof = "unadmitted"
	// ReleaseHostedExpired: the hosted pack checkout expired unpaid
	// (Paymentus ErrTestHostedExpired).
	ReleaseHostedExpired ReleaseProof = "hosted_expired"
	// ReleaseCheckoutExpired: Paymentus's checkout_expired event of the charge.
	ReleaseCheckoutExpired ReleaseProof = "checkout_expired"
	// ReleaseCheckoutsExpired: the charge's one checkout is used up
	// (Paymentus exhausted) and every session it may have started expired
	// (its CheckoutExpiresAt, zero for none) more than ReleaseSkew ago.
	ReleaseCheckoutsExpired ReleaseProof = "checkouts_expired"
	// ReleaseHoldExpired: the claim's own hold ended, past a skew margin;
	// Paymentus caps the discounted checkout at it, so nothing can be paid
	// past it.
	ReleaseHoldExpired ReleaseProof = "hold_expired"
)

// Valid reports whether p is one of the proofs.
func (p ReleaseProof) Valid() bool {
	switch p {
	case ReleaseUnadmitted, ReleaseHostedExpired, ReleaseCheckoutExpired, ReleaseCheckoutsExpired, ReleaseHoldExpired:
		return true
	}
	return false
}

// PackDiscounts decides and holds first-purchase discounts of one-off packs.
// The host binds it (facade4qnastage.FirstDiscountDesk); nil means no pack
// discount and nothing changes.
type PackDiscounts interface {
	// QuotePackDiscount reads and decides; it never writes.
	QuotePackDiscount(context.Context, PackDiscountRequest) (FirstDiscount, error)
	// ReservePackDiscount re-reads, rechecks and reserves in one transaction,
	// answering the held claim's expiry (a retry reuses the claim and its
	// expiry). A decision other than want is ErrPurchaseQuoteChanged.
	ReservePackDiscount(ctx context.Context, req PackDiscountRequest, want FirstDiscount) (time.Time, error)
	// ReleasePackDiscount releases the order's reserved claim on proof it can
	// never be paid (ReleaseUnadmitted or ReleaseHostedExpired).
	ReleasePackDiscount(ctx context.Context, order Order, proof ReleaseProof) error
	// HeldPackDiscountUntil reads the order's claim of its discount: when it
	// expires, and false when the order holds none (absent or released).
	HeldPackDiscountUntil(ctx context.Context, order Order) (time.Time, bool, error)
}

// audienceOrderIDs names the order an admission would create, so a discount
// is reserved for that order before Paymentus admits it.
type audienceOrderIDs interface {
	AudienceOrderID(Scope, string) string
}

// WithDiscounts enables first-purchase discounts on one-off packs. Without
// it, or when the order authority cannot name its order before admission, a
// quote carries no discount and checkout is exactly as before.
func (c *AudienceCheckout) WithDiscounts(d PackDiscounts) *AudienceCheckout {
	if v := reflect.ValueOf(d); v.Kind() == reflect.Pointer && v.IsNil() {
		d = nil // a nil desk is no discounts, not a desk that refuses every quote
	}
	c.discounts = d
	return c
}

func (c *AudienceCheckout) discountIDs() (audienceOrderIDs, bool) {
	ids, ok := c.orders.(audienceOrderIDs)
	return ids, ok && c.discounts != nil
}

// QuoteDiscounted is Quote with the first-purchase discount IDs the buyer
// presented. A one-off pack's quote then carries the decided discount (or
// the reason none applies) and signs it into the revision.
func (c *AudienceCheckout) QuoteDiscounted(ctx context.Context, scope Scope, locator ChannelLocator, plan, request string, codes []string) (AudienceQuote, error) {
	if len(codes) > MaxDiscountCodes {
		return AudienceQuote{}, ErrInvalid
	}
	return c.quote(ctx, scope, locator, plan, request, codes, "")
}

// FoundingPackDiscounts resolves server-side Founding Membership percentage
// discounts for standard one-off packs.
type FoundingPackDiscounts interface {
	QuoteFoundingPackDiscount(ctx context.Context, scope Scope, offer Offer) (FirstDiscount, error)
}

// WithFoundingPackDiscounts attaches Founding Membership pack discount quoting
// and confirmation checks onto this AudienceCheckout.
func (c *AudienceCheckout) WithFoundingPackDiscounts(d FoundingPackDiscounts) *AudienceCheckout {
	c.foundingDiscounts = d
	return c
}

// packDiscount decides o's discount, nil when none is asked or possible.
func (c *AudienceCheckout) packDiscount(ctx context.Context, o AudienceOrder, codes []string) (*FirstDiscount, error) {
	if o.Offer.Recurring() { // a subscription takes no pack discount: say why if a code was asked
		if _, ok := c.discountIDs(); ok && len(codes) > 0 {
			return &FirstDiscount{ListCents: o.Offer.PaidCents, PaidCents: o.Offer.PaidCents, Reason: DiscountReasonNotAllowed}, nil
		}
		return nil, nil
	}
	var firstDisc *FirstDiscount
	if _, ok := c.discountIDs(); ok && len(codes) > 0 {
		d, err := c.discounts.QuotePackDiscount(ctx, PackDiscountRequest{Scope: o.Scope, Channel: ChannelIdentity{Platform: o.Audience.Platform, ID: o.Audience.ChannelID}, Codes: codes, Offer: o.Offer})
		if err != nil {
			return nil, err
		}
		firstDisc = &d
	}
	var foundingDisc *FirstDiscount
	if c.foundingDiscounts != nil && o.Offer.DiscountEligible() {
		d, err := c.foundingDiscounts.QuoteFoundingPackDiscount(ctx, o.Scope, o.Offer)
		if err != nil {
			return nil, err
		}
		if d.Applies() {
			foundingDisc = &d
		}
	}
	if foundingDisc != nil && (firstDisc == nil || !firstDisc.Applies() || foundingDisc.DiscountCents >= firstDisc.DiscountCents) {
		return foundingDisc, nil
	}
	return firstDisc, nil
}

// DiscountReasonNotAllowed is FirstDiscount.Reason for a purchase that takes
// no first-purchase discount (a subscription), or that the keep rule refuses.
const DiscountReasonNotAllowed = "not_allowed"

// reservePackDiscount holds the signed discount for the order admission will
// create, before it is admitted. A discounted admission must happen soon
// enough for the claim to outlive the order's session: within
// PackDiscountHold - HostedSessionLife of the reservation (want.AdmitBefore).
func (c *AudienceCheckout) reservePackDiscount(ctx context.Context, want *AudienceOrder, key string, d *FirstDiscount) error {
	if d == nil || !d.Applies() {
		return nil
	}
	if d.Kind == p.HostedFoundingDiscount {
		if c.foundingDiscounts == nil || want.Offer.Recurring() || !want.Offer.DiscountEligible() {
			return ErrPurchaseQuoteChanged
		}
		fresh, err := c.foundingDiscounts.QuoteFoundingPackDiscount(ctx, want.Scope, want.Offer)
		if err != nil {
			return err
		}
		if !fresh.Applies() || fresh != *d {
			return ErrPurchaseQuoteChanged
		}
		want.Discount = d
		want.DiscountCents, want.DiscountCode = d.DiscountCents, d.CodeID
		return nil
	}
	ids, ok := c.discountIDs()
	if !ok || want.Offer.Recurring() {
		return ErrPurchaseQuoteChanged
	}
	req := PackDiscountRequest{Scope: want.Scope, Channel: ChannelIdentity{Platform: want.Audience.Platform, ID: want.Audience.ChannelID},
		Codes: []string{d.CodeID}, Offer: want.Offer, OrderID: ids.AudienceOrderID(want.Scope, key), ExpiresAt: c.now().Add(PackDiscountHold)}
	until, err := c.discounts.ReservePackDiscount(ctx, req, *d)
	if err != nil {
		return err
	}
	if latest := until.Add(-HostedSessionLife - ReleaseSkew); want.AdmitBefore.After(latest) {
		want.AdmitBefore = latest
	}
	want.Discount = d
	want.DiscountCents, want.DiscountCode = d.DiscountCents, d.CodeID
	return nil
}

// sameDiscount reports whether an order carries exactly the signed discount.
func sameDiscount(order Order, d *FirstDiscount) bool {
	if d == nil || !d.Applies() {
		return order.DiscountCents == 0 && order.DiscountCode == ""
	}
	return order.DiscountCents == d.DiscountCents && order.DiscountCode == d.CodeID
}

// checkout opens the order's payment. A discounted order opens only while
// it holds its claim past its session (CreatedAt + HostedSessionLife). The
// claim is released (best effort: an unreleased claim expires) only once the
// order is proven unpaid and closed; any other Open error keeps it, since a
// session may exist and be paid.
func (c *AudienceCheckout) checkout(ctx context.Context, order Order) (string, error) {
	if order.PrivatePackOffer {
		if c.privateOffers == nil {
			return "", ErrPrivatePackOfferUnavailable
		}
		url, err := c.payments.Checkout(ctx, order)
		if errors.Is(err, ErrCheckoutExpiredUnpaid) {
			if e := c.privateOffers.ReleaseExpired(ctx, order.Scope, order.DiscountCode, order.ID); e != nil {
				return "", e
			}
		}
		return url, err
	}
	if order.DiscountCents > 0 && order.DiscountCode != DiscountCodeFounding {
		if c.discounts == nil {
			return "", ErrPurchaseQuoteChanged
		}
		until, held, err := c.discounts.HeldPackDiscountUntil(ctx, order)
		if err != nil {
			return "", err
		}
		if !held || order.CreatedAt.IsZero() || !until.After(c.now()) || until.Before(order.CreatedAt.Add(HostedSessionLife+ReleaseSkew)) {
			return "", ErrPurchaseQuoteChanged // never open with an unheld discount
		}
	}
	url, err := c.payments.Checkout(ctx, order)
	if errors.Is(err, ErrCheckoutExpiredUnpaid) {
		c.releasePackDiscount(ctx, order, ReleaseHostedExpired)
	}
	return url, err
}

// ErrNotAdmitted wraps an admission refusal made before the rail was asked
// to admit: it proves this call admitted nothing.
var ErrNotAdmitted = errors.New("showpurchase: refused before admission")

// releaseUnadmitted releases the claim reserved for an admission that was
// definitively refused (ErrNotAdmitted), once the order is also proven
// absent: a concurrent admission of the same request may hold the claim for
// a live session. After a timeout or any other error the claim stays held
// and its hold expires by itself.
func (c *AudienceCheckout) releaseUnadmitted(ctx context.Context, scope Scope, key string, want AudienceOrder, admitErr error) {
	if want.Discount == nil || want.Discount.Kind == p.HostedFoundingDiscount || !errors.Is(admitErr, ErrNotAdmitted) {
		return
	}
	ids, ok := c.discountIDs()
	if !ok {
		return
	}
	if _, found, err := c.orders.OriginalAudienceOrder(context.WithoutCancel(ctx), scope, key); err != nil || found {
		return // admitted after all, or unknown: the claim expires by itself
	}
	c.releasePackDiscount(ctx, Order{ID: ids.AudienceOrderID(scope, key), Scope: scope, DiscountCents: want.DiscountCents, DiscountCode: want.DiscountCode}, ReleaseUnadmitted)
}

// releasePackDiscount releases a discounted order's claim, best effort and
// past the caller's cancellation.
func (c *AudienceCheckout) releasePackDiscount(ctx context.Context, order Order, proof ReleaseProof) {
	if order.DiscountCents > 0 && order.DiscountCode != DiscountCodeFounding && c.discounts != nil {
		_ = c.discounts.ReleasePackDiscount(context.WithoutCancel(ctx), order, proof)
	}
}

// DiscountCodeFounding marks a recurring or pack settlement whose price was
// reduced by a Founding Membership lifetime discount.
const DiscountCodeFounding = "founding"

// validDiscount checks a settlement's frozen discount: none, a Founding
// membership discount, or a first-purchase pack discount with its code.
func (s Settlement) validDiscount() bool {
	if s.DiscountCents == 0 && s.DiscountCode == "" {
		return true
	}
	if s.DiscountCode == DiscountCodeFounding {
		return s.DiscountCents > 0 && s.DiscountCents < s.Offer.PaidCents && s.Offer.DiscountEligible()
	}
	return s.DiscountCents > 0 && s.DiscountCents < s.Offer.PaidCents && s.DiscountCode != "" && !s.Offer.Recurring()
}

// AmountPaidCents is what the purchase's payment paid: the offer's price less
// its first-purchase discount. Settlement, receipts and refunds use it.
func (s Settlement) AmountPaidCents() int { return s.Offer.PaidCents - s.DiscountCents }
