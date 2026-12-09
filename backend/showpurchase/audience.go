package showpurchase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/sneat-co/qnastage/backend/const4qnastage"
)

var ErrAudienceUnverified = errors.New("purchase audience requires verification")
var ErrAudienceUnavailable = errors.New("purchase audience service unavailable")
var ErrPurchaseQuoteChanged = errors.New("purchase audience or price changed")

var checkoutRequestPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func ValidCheckoutRequestID(id string) bool {
	return checkoutRequestPattern.MatchString(id) && (!strings.HasPrefix(id, "__") || !strings.HasSuffix(id, "__"))
}

type ChannelLocator struct {
	Platform string `json:"platform"`
	Handle   string `json:"handle"`
}

func (c ChannelLocator) Valid() bool {
	return channelText(c.Platform) && channelText(c.Handle)
}
func channelText(s string) bool {
	return s != "" && len(s) <= const4qnastage.ChannelFieldMaxBytes && s == strings.TrimSpace(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// VerifiedAudience comes only from the server's current channel resolver.
// ChannelID identifies the provider channel across changes of handle.
type VerifiedAudience struct {
	Platform, ChannelID, Handle string
	Subscribers                 int64
	MeasuredAt                  time.Time
	Source, OperatorID          string
}

type PurchaseAudienceResolver interface {
	ResolvePurchaseAudience(context.Context, Scope, ChannelLocator) (VerifiedAudience, error)
}

// AudienceOrder is the verified input to a new admission. Its sample describes
// this request and is never inferred from a previously saved financial order.
type AudienceOrder struct {
	Order
	Locator  ChannelLocator
	Audience VerifiedAudience
	Revision string
	// Discount is the signed first-purchase discount reserved for this
	// admission, nil for none.
	Discount *FirstDiscount
	// AdmitBefore limits a new financial admission. Existing orders may be recovered afterwards.
	AdmitBefore time.Time
	// ConsentVersion is the withdrawal-right line the payer ticked for this
	// admission. Paymentus records it on the order with its admission time.
	ConsentVersion string
}

// consented reports whether a new admission carries the current
// withdrawal-right line: no rail admits a first purchase without it.
func (o AudienceOrder) consented() bool { return o.ConsentVersion == WithdrawalConsentVersion }

// The original is the Paymentus order for the exact authenticated payer, Space
// and request. Only a definitive miss permits new admission. Admission is
// create-or-load and must never change its frozen SKU or create another order.
// Packs need no durable record of which same-priced channel supplied a quote.
// Recurring admission also requires the host's durable renewal reference and
// precharge consent controls before selling a subscription.
type AudienceOrderAuthority interface {
	OriginalAudienceOrder(context.Context, Scope, string) (Order, bool, error)
	AdmitAudienceOrder(context.Context, Scope, string, AudienceOrder) (Order, error)
}

type AudienceQuote struct {
	Platform    string `json:"platform"`
	Handle      string `json:"handle"`
	Subscribers int64  `json:"subscribers"`
	Tier        string `json:"tier"`
	AmountMinor int    `json:"amountMinor"`
	Currency    string `json:"currency"`
	Plan        string `json:"plan"`
	Revision    string `json:"revision"`
	// Discount is the first-purchase discount decided for the presented IDs:
	// AmountMinor stays the list price and Discount.PaidCents is what is paid.
	// Nil when no discount ID was presented.
	Discount         *FirstDiscount    `json:"discount,omitempty"`
	PrivatePackOffer *PrivatePackOffer `json:"privatePackOffer,omitempty"`
	RequestID        string            `json:"requestID,omitempty"`
}

type VerifiedCheckout interface {
	Quote(context.Context, Scope, ChannelLocator, string, string) (AudienceQuote, error)
	Confirm(context.Context, Scope, ChannelLocator, string, string, string, WithdrawalConsent) (string, error)
}

type HostedCheckout interface {
	Checkout(context.Context, Order) (string, error)
}

// BoundedRenewalCheckout must ensure the first schedule expires after one paid
// period before Stripe can charge. Recovered checkouts preserve the first
// signed provider reference and never replace it with a later equivalent quote.
type BoundedRenewalCheckout interface {
	// BindRenewalReference atomically retains or reads the first signed original
	// setup terms on the Paymentus order. A retry cannot replace that channel.
	BindRenewalReference(context.Context, Order, RenewalReference) (RenewalReference, error)
	CheckoutReviewedSubscription(context.Context, Order, RenewalReference) (string, error)
}

type AudienceCheckout struct {
	resolver          PurchaseAudienceResolver
	orders            AudienceOrderAuthority
	payments          HostedCheckout
	now               func() time.Time
	maxEvidenceAge    time.Duration
	keys              *QuoteKeys
	admission         AdmissionPolicy
	discounts         PackDiscounts
	privateOffers     PrivatePackOffers
	foundingDiscounts FoundingPackDiscounts
}

func NewAudienceCheckout(r PurchaseAudienceResolver, o AudienceOrderAuthority, p HostedCheckout, now func() time.Time, maxEvidenceAge time.Duration, keys *QuoteKeys, admission ...AdmissionPolicy) (*AudienceCheckout, error) {
	if r == nil || o == nil || p == nil || now == nil || maxEvidenceAge <= 0 || keys == nil || len(keys.secrets[keys.active]) < 32 {
		return nil, ErrInvalid
	}
	return &AudienceCheckout{r, o, p, now, maxEvidenceAge, keys, admissionPolicy(admission), nil, nil, nil}, nil
}

func audienceRevision(scope Scope, locator ChannelLocator, evidence VerifiedAudience, offer Offer) string {
	// A new sample or small change within the agreed band may have the same price.
	// A different underlying channel, payer, locator, plan or price requires a new confirmation.
	return commitment([]any{"qnastage-purchase-audience", scope, locator, evidence.Platform, evidence.ChannelID, offer})
}
func commitment(parts []any) string {
	payload, _ := json.Marshal(parts)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func (a VerifiedAudience) validate(locator ChannelLocator, now time.Time) error {
	if a.Platform != locator.Platform || !(ChannelIdentity{Platform: a.Platform, ID: a.ChannelID}).Valid() || !channelText(a.Handle) || a.Subscribers < 0 || a.MeasuredAt.IsZero() || a.MeasuredAt.After(now) {
		return ErrAudienceUnverified
	}
	switch a.Source {
	case "read":
		if a.Platform != "youtube" || a.OperatorID != "" {
			return ErrAudienceUnverified
		}
	case "confirmed":
		if !channelText(a.OperatorID) {
			return ErrAudienceUnverified
		}
	default:
		return ErrAudienceUnverified
	}
	return nil
}

// CheckFresh verifies a new server measurement before an initial checkout or redemption.
func (a VerifiedAudience) CheckFresh(locator ChannelLocator, at time.Time, maxAge time.Duration) error {
	if maxAge <= 0 || !at.Before(a.MeasuredAt.Add(maxAge)) {
		return ErrAudienceUnverified
	}
	return a.validate(locator, at)
}

func isCheckoutPack(plan string) bool {
	if isPack(plan) {
		return true
	}
	family, suffix, ok := strings.Cut(plan, "-")
	return ok && (family == "solo" || family == "studio") && isPack(suffix)
}

func selectCheckoutOffer(plan, tier string) (Offer, error) {
	if family, suffix, ok := strings.Cut(plan, "-"); ok && (family == "solo" || family == "studio") && isPack(suffix) {
		return VersionedOffer(family+"-v1", suffix)
	}
	return SelectOffer(plan, tier)
}

func (c *AudienceCheckout) verified(ctx context.Context, scope Scope, locator ChannelLocator, plan string) (AudienceOrder, error) {
	if scope.SpaceID == "" || scope.PayerUserID == "" || !locator.Valid() {
		return AudienceOrder{}, ErrInvalid
	}
	offer, err := selectCheckoutOffer(plan, "0")
	if err != nil {
		return AudienceOrder{}, err
	}
	if offer.Recurring() {
		if _, ok := c.payments.(BoundedRenewalCheckout); !ok {
			return AudienceOrder{}, ErrCheckoutPlanUnavailable
		}
	}
	if availability, ok := c.orders.(interface{ CheckCheckoutPlan(string) error }); ok {
		if err := availability.CheckCheckoutPlan(plan); err != nil {
			return AudienceOrder{}, err
		}
	}
	a, err := c.resolver.ResolvePurchaseAudience(ctx, scope, locator)
	if err != nil {
		return AudienceOrder{}, err
	}
	at := c.now()
	if err := a.CheckFresh(locator, at, c.maxEvidenceAge); err != nil {
		return AudienceOrder{}, err
	}
	_, tier := const4qnastage.AudienceBand(a.Subscribers)
	offer, _ = selectCheckoutOffer(plan, tier)
	if available, ok := c.orders.(interface{ CheckCheckoutOffer(Offer) error }); ok {
		if err := available.CheckCheckoutOffer(offer); err != nil {
			return AudienceOrder{}, err
		}
	}
	return AudienceOrder{Order: Order{Scope: scope, Offer: offer}, Locator: locator, Audience: a, Revision: audienceRevision(scope, locator, a, offer)}, nil
}

func (c *AudienceCheckout) Quote(ctx context.Context, scope Scope, locator ChannelLocator, plan, request string) (AudienceQuote, error) {
	return c.quote(ctx, scope, locator, plan, request, nil, "")
}

func (c *AudienceCheckout) quote(ctx context.Context, scope Scope, locator ChannelLocator, plan, request string, codes []string, privateOfferID string) (AudienceQuote, error) {
	if err := c.admission.Check(); err != nil {
		return AudienceQuote{}, err
	}
	if !ValidCheckoutRequestID(request) {
		return AudienceQuote{}, ErrInvalid
	}
	o, err := c.verified(ctx, scope, locator, plan)
	if err != nil {
		return AudienceQuote{}, err
	}
	var promo *PrivatePackOffer
	if privateOfferID != "" {
		offer, effectiveRequest, err := c.privatePack(ctx, scope, o.Offer, privateOfferID, request)
		if err != nil {
			return AudienceQuote{}, err
		}
		promo, request = &offer, effectiveRequest
	}
	claims := quoteClaims{PrivatePackOffer: promo, Binding: requestBinding(scope, locator, plan, request), Terms: o.Revision, Offer: o.Offer, Expires: o.Audience.MeasuredAt.Add(c.maxEvidenceAge).UnixNano()}
	if o.Offer.Recurring() {
		claims.Reference = &RenewalReference{Platform: o.Audience.Platform, ChannelID: o.Audience.ChannelID}
	}
	var discount *FirstDiscount
	if promo == nil {
		var err error
		discount, err = c.packDiscount(ctx, o, codes)
		if err != nil {
			return AudienceQuote{}, err
		}
		if discount != nil && discount.Applies() {
			claims.Discount = discount
		}
	}
	token := c.keys.sign(claims)
	responseRequestID := ""
	if promo != nil {
		responseRequestID = request
	}
	return AudienceQuote{PrivatePackOffer: promo, RequestID: responseRequestID, Platform: o.Audience.Platform, Handle: o.Audience.Handle, Subscribers: o.Audience.Subscribers, Tier: o.Offer.Tier, AmountMinor: o.Offer.PaidCents, Currency: "EUR", Plan: plan, Revision: token, Discount: discount}, nil
}

// Confirm admits (or recovers) the order and opens its checkout. A new
// admission carries the payer's withdrawal-right consent, which must name a
// known version; a recovered original keeps the consent it was admitted with.
func (c *AudienceCheckout) Confirm(ctx context.Context, scope Scope, locator ChannelLocator, plan, revision, key string, consent WithdrawalConsent) (string, error) {
	if err := c.admission.Check(); err != nil {
		return "", err
	}
	if scope.SpaceID == "" || scope.PayerUserID == "" || !locator.Valid() || !ValidCheckoutRequestID(key) || !consent.Valid() {
		return "", ErrInvalid
	}
	claims, err := c.keys.verify(revision)
	if err != nil {
		return "", err
	}
	if claims.Binding != requestBinding(scope, locator, plan, key) || claims.Offer.Plan != plan {
		return "", ErrPurchaseQuoteChanged
	}
	bounded, ok := c.payments.(BoundedRenewalCheckout)
	if claims.Offer.Recurring() && (!ok || claims.Reference == nil || !claims.Reference.Valid()) {
		return "", ErrCheckoutPlanUnavailable
	}
	order, found, err := c.orders.OriginalAudienceOrder(ctx, scope, key)
	if err != nil {
		return "", err
	}
	if !found {
		if c.now().UnixNano() >= claims.Expires {
			return "", ErrPurchaseQuoteChanged
		}
		want, err := c.verified(ctx, scope, locator, plan)
		if err != nil {
			return "", err
		}
		if want.Revision != claims.Terms || want.Offer != claims.Offer || c.now().UnixNano() >= claims.Expires {
			return "", ErrPurchaseQuoteChanged
		}
		want.AdmitBefore = time.Unix(0, claims.Expires).UTC()
		want.ConsentVersion = consent.Version
		if promo := claims.PrivatePackOffer; promo != nil {
			if err := c.bindPrivatePack(ctx, &want, key, *promo); err != nil {
				return "", err
			}
		} else if err := c.reservePackDiscount(ctx, &want, key, claims.Discount); err != nil {
			return "", err
		}
		admitCtx, cancel := context.WithTimeout(ctx, want.AdmitBefore.Sub(c.now()))
		defer cancel()
		order, err = c.orders.AdmitAudienceOrder(admitCtx, scope, key, want)
		if err != nil {
			c.releaseUnadmitted(ctx, scope, key, want, err)
			return "", err
		}
	}
	if order.ID == "" || order.Scope != scope || order.Offer != claims.Offer || !matchesQuotedOrder(order, claims) {
		return "", ErrPurchaseQuoteChanged
	}
	if order.Offer.Recurring() {
		original, err := bounded.BindRenewalReference(ctx, order, *claims.Reference)
		if err != nil {
			return "", err
		}
		if original != *claims.Reference {
			return "", ErrConflict
		}
		return bounded.CheckoutReviewedSubscription(ctx, order, original)
	}
	return c.checkout(ctx, order)
}

// OpenPlans reports which catalogue plans this checkout instance can open.
// Packs are open unless orders rejects them; recurring plans require both a
// BoundedRenewalCheckout payment rail and an order authority that explicitly
// opens the plan.
func (c *AudienceCheckout) OpenPlans() []string {
	if c.admission.Check() != nil {
		return []string{}
	}
	_, canRecur := c.payments.(BoundedRenewalCheckout)
	checker, hasChecker := c.orders.(interface{ CheckCheckoutPlan(string) error })
	out := make([]string, 0, 5)
	for _, plan := range []string{"pack1", "pack5", "pack10", "weekly", "monthly"} {
		if (Offer{Plan: plan}).Recurring() {
			if !canRecur || !hasChecker || checker.CheckCheckoutPlan(plan) != nil {
				continue
			}
		} else if hasChecker && checker.CheckCheckoutPlan(plan) != nil {
			continue
		}
		out = append(out, plan)
	}
	if hasChecker {
		for _, plan := range []string{"solo-pack1", "solo-pack5", "solo-pack10", "studio-pack1", "studio-pack5", "studio-pack10"} {
			if checker.CheckCheckoutPlan(plan) == nil {
				out = append(out, plan)
			}
		}
	}
	return out
}
