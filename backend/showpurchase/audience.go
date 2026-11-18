package showpurchase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/sneat-co/askstage/backend/const4askstage"
)

var ErrAudienceUnverified = errors.New("purchase audience requires verification")
var ErrAudienceUnavailable = errors.New("purchase audience service unavailable")
var ErrPurchaseQuoteChanged = errors.New("purchase audience or price changed")

type ChannelLocator struct {
	Platform string `json:"platform"`
	Handle   string `json:"handle"`
}

func (c ChannelLocator) Valid() bool {
	return channelText(c.Platform) && channelText(c.Handle)
}
func channelText(s string) bool {
	return s != "" && len(s) <= const4askstage.ChannelFieldMaxBytes && s == strings.TrimSpace(s) && strings.IndexFunc(s, unicode.IsControl) < 0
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

// AudienceOrder retains the original purchase terms through checkout retries,
// later delivery, and returns. It belongs to the authenticated creator Space.
type AudienceOrder struct {
	Order
	Locator  ChannelLocator
	Audience VerifiedAudience
	Revision string
}

// Admission must durably bind the original facts before issuing a provider URL.
// Concurrent admissions of a request must load or create the same original.
type AudienceOrderAuthority interface {
	OriginalAudienceOrder(context.Context, Scope, string) (AudienceOrder, bool, error)
	AdmitAudienceOrder(context.Context, Scope, string, AudienceOrder) (AudienceOrder, error)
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
}

type VerifiedCheckout interface {
	Quote(context.Context, Scope, ChannelLocator, string) (AudienceQuote, error)
	Confirm(context.Context, Scope, ChannelLocator, string, string, string) (string, error)
}

type HostedCheckout interface {
	Checkout(context.Context, Order) (string, error)
}

type AudienceCheckout struct {
	resolver       PurchaseAudienceResolver
	orders         AudienceOrderAuthority
	payments       HostedCheckout
	now            func() time.Time
	maxEvidenceAge time.Duration
}

func NewAudienceCheckout(r PurchaseAudienceResolver, o AudienceOrderAuthority, p HostedCheckout, now func() time.Time, maxEvidenceAge time.Duration) (*AudienceCheckout, error) {
	if r == nil || o == nil || p == nil || now == nil || maxEvidenceAge <= 0 {
		return nil, ErrInvalid
	}
	return &AudienceCheckout{r, o, p, now, maxEvidenceAge}, nil
}

func audienceRevision(scope Scope, locator ChannelLocator, evidence VerifiedAudience, offer Offer) string {
	// A new sample or small change within the agreed band may have the same price.
	// A different underlying channel, payer, locator, plan or price requires a new confirmation.
	payload, _ := json.Marshal([]any{"askstage-purchase-audience", scope, locator, evidence.Platform, evidence.ChannelID, offer})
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

func (c *AudienceCheckout) verified(ctx context.Context, scope Scope, locator ChannelLocator, plan string) (AudienceOrder, error) {
	if scope.SpaceID == "" || scope.PayerUserID == "" || !locator.Valid() {
		return AudienceOrder{}, ErrInvalid
	}
	if _, err := SelectOffer(plan, "0"); err != nil {
		return AudienceOrder{}, err
	}
	a, err := c.resolver.ResolvePurchaseAudience(ctx, scope, locator)
	if err != nil {
		return AudienceOrder{}, err
	}
	at := c.now()
	if err := a.CheckFresh(locator, at, c.maxEvidenceAge); err != nil {
		return AudienceOrder{}, err
	}
	_, tier := const4askstage.AudienceBand(a.Subscribers)
	offer, _ := SelectOffer(plan, tier)
	return AudienceOrder{Order: Order{Scope: scope, Offer: offer}, Locator: locator, Audience: a, Revision: audienceRevision(scope, locator, a, offer)}, nil
}

func (c *AudienceCheckout) Quote(ctx context.Context, scope Scope, locator ChannelLocator, plan string) (AudienceQuote, error) {
	o, err := c.verified(ctx, scope, locator, plan)
	if err != nil {
		return AudienceQuote{}, err
	}
	return AudienceQuote{Platform: o.Audience.Platform, Handle: o.Audience.Handle, Subscribers: o.Audience.Subscribers, Tier: o.Offer.Tier, AmountMinor: o.Offer.PaidCents, Currency: "EUR", Plan: plan, Revision: o.Revision}, nil
}

func (c *AudienceCheckout) Confirm(ctx context.Context, scope Scope, locator ChannelLocator, plan, revision, key string) (string, error) {
	if scope.SpaceID == "" || scope.PayerUserID == "" || !locator.Valid() || key == "" || len(revision) != sha256.Size*2 {
		return "", ErrInvalid
	}
	old, found, err := c.orders.OriginalAudienceOrder(ctx, scope, key)
	if err != nil {
		return "", err
	}
	if !found {
		want, err := c.verified(ctx, scope, locator, plan)
		if err != nil {
			return "", err
		}
		if want.Revision != revision {
			return "", ErrPurchaseQuoteChanged
		}
		old, err = c.orders.AdmitAudienceOrder(ctx, scope, key, want)
		if err != nil {
			return "", err
		}
	}
	_, originalTier := const4askstage.AudienceBand(old.Audience.Subscribers)
	if old.Audience.validate(locator, c.now()) != nil || old.Offer.Tier != originalTier || old.ID == "" || old.Scope != scope || old.Locator != locator || old.Offer.Plan != plan || old.Revision != revision || audienceRevision(scope, locator, old.Audience, old.Offer) != revision {
		return "", ErrPurchaseQuoteChanged
	}
	return c.payments.Checkout(ctx, old.Order)
}
