// Package founding4qnastage implements the AskStage Founding Membership domain:
// campaign allocations & milestone tracking, 30-minute checkout reservations,
// atomic settlement via Paymentus wallets & G5 referral holds, payment-matched
// termination/suspension policy through moneymodule, Personal-to-Business
// entitlement transfer, public member directory projection, and price resolution.
package founding4qnastage

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/stripeplumbing"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	ProductID         = "qnastage"
	DefaultCampaignID = "founding-v1"
)

// Campaign statuses.
const (
	CampaignDraft  = "draft"
	CampaignActive = "active"
	CampaignPaused = "paused"
	CampaignClosed = "closed"
)

// Membership statuses.
const (
	StatusActive                    = "active"
	StatusSuspendedPendingRefund    = "suspended_pending_refund"
	StatusSuspendedInvestigation    = "suspended_investigation"
	StatusSuspendedReview           = "suspended_review"
	StatusTerminatedVoluntaryRefund = "terminated_by_voluntary_refund"
	StatusTerminatedDisputeLost     = "terminated_dispute_lost"
	StatusWithdrawnStatutory        = "withdrawn_statutory"
)

// Order statuses.
const (
	OrderReserved    = "reserved"
	OrderSettled     = "settled"
	OrderExpired     = "expired"
	OrderLateSoldOut = "late_sold_out"
	OrderCanceled    = "canceled"
)

// OOB proposal statuses.
const (
	OOBStatusProposed = "proposed"
	OOBStatusApproved = "approved"
	OOBStatusRejected = "rejected"
	OOBStatusReversed = "reversed"
)

// Paymentus refund reasons attached to G3 / G9 requests and Stripe refund metadata.
const (
	ReasonVoluntaryFounding  = "voluntary_founding_refund"
	ReasonWithdrawnStatutory = "withdrawn_statutory"
	ReasonServiceCorrection  = "service_correction"
	ReasonLateSoldOut        = "late_sold_out"
)

// Programme limits and commercial parameters (E1).
const (
	MaxConcurrentDiscountedPeriods = 2
// ReservationTTL gives a >=120s cushion above Stripe Checkout's strict 1800s minimum expires_at floor.
	ReservationTTL                 = 32 * time.Minute
	MaxActiveHoldsPerUserHour      = 3
	ReferralRateBP                 = 600 // 6.00%
	ReferralDurationMonths         = 6
	ReferralHoldDays               = 120
	StatutoryWithdrawalDays        = 14
)

// Action and effect identifiers.
const (
	ActionSettleOrder        = "founding_settle"
	ActionReferralCommission = "founding_referral"
	ActionScheduleExpiry     = "founding_schedule_expiry"
	EffectExpireOrder        = "founding_expire_order"
	EffectRefreshProgress    = "founding_refresh_progress"
	EffectLateSoldOutRefund  = "founding_late_refund"
	EffectFoundingReferral   = "founding_referral_dispatch"
)

var (
	ErrInvalid               = fmt.Errorf("%w: invalid founding membership request", exactlyonce.ErrRefused)
	ErrConflict              = fmt.Errorf("%w: founding membership conflict", exactlyonce.ErrRefused)
	ErrNotFound              = errors.New("founding4qnastage: not found")
	ErrCampaignNotActive     = fmt.Errorf("%w: campaign is not active", exactlyonce.ErrRefused)
	ErrTierSoldOut           = fmt.Errorf("%w: founding tier allocation is exhausted", exactlyonce.ErrRefused)
	ErrAlreadyMember         = fmt.Errorf("%w: user already holds a founding membership", exactlyonce.ErrRefused)
	ErrRejoinBlocked         = fmt.Errorf("%w: rejoin blocked after voluntary refund or dispute loss", exactlyonce.ErrRefused)
	ErrUpgradeInvalid        = fmt.Errorf("%w: invalid founding tier upgrade", exactlyonce.ErrRefused)
	ErrTransferBlocked       = fmt.Errorf("%w: founding membership transfer blocked", exactlyonce.ErrRefused)
	ErrConcurrentPeriodCap   = fmt.Errorf("%w: concurrent discounted subscription limit reached", exactlyonce.ErrRefused)
	ErrConsentRequired       = fmt.Errorf("%w: explicit membership termination consent required", exactlyonce.ErrRefused)
	ErrFourEyesViolation     = fmt.Errorf("%w: four-eyes operator verification failed", exactlyonce.ErrRefused)
	ErrPendingShowBlocksRefund = fmt.Errorf("%w: active or scheduled shows block founding credit refund", exactlyonce.ErrRefused)
	ErrCurrencyMismatch      = fmt.Errorf("%w: billing country currency lock mismatch", exactlyonce.ErrRefused)
	ErrUnauthorized          = fmt.Errorf("%w: unauthorized founding membership operation", exactlyonce.ErrRefused)
	ErrVelocityLimit         = fmt.Errorf("%w: too many active checkout holds", exactlyonce.ErrRefused)
	ErrLiveUSDDisabled       = fmt.Errorf("%w: live USD founding checkout requires explicit enablement", exactlyonce.ErrRefused)
)

// SpaceOwnerChecker verifies whether uid holds Spaceus "owner" role on spaceID.
type SpaceOwnerChecker interface {
	IsOwner(ctx context.Context, uid string, spaceID coretypes.SpaceID) (bool, error)
}

// SpaceOwnerFunc adapts a plain function to SpaceOwnerChecker.
type SpaceOwnerFunc func(ctx context.Context, uid string, spaceID coretypes.SpaceID) (bool, error)

func (f SpaceOwnerFunc) IsOwner(ctx context.Context, uid string, spaceID coretypes.SpaceID) (bool, error) {
	return f(ctx, uid, spaceID)
}

// CheckoutClient is the subset of *stripeplumbing.Client needed to open
// payment-mode Founding Checkout sessions with unified product-scoped customers.
type CheckoutClient interface {
	EnsureProductPayerCustomer(ctx context.Context, scope, product, space string) (string, error)
	CreateCheckoutSession(ctx context.Context, req stripeplumbing.CheckoutSessionRequest) (stripeplumbing.CheckoutSession, error)
}

var _ CheckoutClient = (*stripeplumbing.Client)(nil)

// SessionReader verifies completed Stripe Checkout Sessions on webhook settlement.
type SessionReader interface {
	GetCheckoutSession(ctx context.Context, sessionID string) (stripeplumbing.RetrievedSession, error)
}

var _ SessionReader = (*stripeplumbing.Client)(nil)

// TaskScheduler schedules Cloud Task callbacks (e.g. releasing expired holds).
type TaskScheduler interface {
	ScheduleOrderExpiry(ctx context.Context, spaceID, orderID string, expiresAt time.Time) error
}

// ActiveShowChecker reports whether a Space currently has reserved/unended paid shows.
type ActiveShowChecker interface {
	HasPendingShows(ctx context.Context, tx dal.ReadTransaction, spaceID string) (bool, error)
}

// DiscountedSubWithdrawer withdraws future pre-approved discounted subscription
// cycles in the same transaction as terminal membership revocation (B.4-11),
// split into Load (read phase) and Apply (write-only phase) to preserve
// Firestore read-before-write transaction ordering.
type DiscountedSubWithdrawer interface {
	LoadDiscountedApprovalsTx(ctx context.Context, tx dal.ReadTransaction, spaceID string) (any, error)
	ApplyDiscountedApprovalsTx(ctx context.Context, tx dal.ReadwriteTransaction, state any) error
}

// StripeProductCatalog maps EUR and USD Founding Checkout products to their
// verified Stripe Product IDs (G2-23 separate EUR & USD products).
type StripeProductCatalog struct {
	EURProductID string
	USDProductID string
	EURTaxBehavior string // defaults to "inclusive"
	USDTaxBehavior string // defaults to "exclusive"
	AllowLiveUSD   bool
}

// GrantReceiptKey returns the deterministic G9-discoverable Paymentus credit
// receipt key ("grant:{pi}:{CUR}") for a settled Founding payment.
func GrantReceiptKey(pi, cur string) string {
	return "grant:" + pi + ":" + strings.ToUpper(strings.TrimSpace(cur))
}

// HashPaymentFingerprint computes an HMAC-SHA256 hex digest of a raw payment
// fingerprint for privacy-preserving rejoin-ban enforcement.
func HashPaymentFingerprint(secret []byte, raw string) string {
	if raw == "" {
		return ""
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(raw))
	return hex.EncodeToString(mac.Sum(nil))
}

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var randReader io.Reader = rand.Reader

// GenerateID builds an identifier "{prefix}_{24 base62 chars}" matching DataTug
// regexes (^fo_[0-9A-Za-z]{16,32}$ / ^fm_[0-9A-Za-z]{16,32}$) and exactlyonce
// ref/action length rules.
func GenerateID(prefix string) (string, error) {
	var b strings.Builder
	b.Grow(len(prefix) + 1 + 24)
	b.WriteString(prefix)
	b.WriteByte('_')
	maxN := big.NewInt(int64(len(base62Alphabet)))
	for range 24 {
		n, err := rand.Int(randReader, maxN)
		if err != nil {
			return "", err
		}
		b.WriteByte(base62Alphabet[n.Int64()])
	}
	return b.String(), nil
}

// HashActionID builds a deterministic 32-hex-char suffixed exactlyonce action ID.
func HashActionID(prefix string, parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(part))
	}
	return prefix + "_" + hex.EncodeToString(h.Sum(nil)[:16])
}

// TierRank returns the monotonic rank of a Founding tier (backer=1 < believer=2 < champion=3).
func TierRank(tier string) int {
	switch tier {
	case "backer":
		return 1
	case "believer":
		return 2
	case "champion":
		return 3
	default:
		return 0
	}
}

// IsTerminalStatus reports whether status permanently ends the Founding Membership.
func IsTerminalStatus(status string) bool {
	return status == StatusTerminatedVoluntaryRefund ||
		status == StatusTerminatedDisputeLost ||
		status == StatusWithdrawnStatutory
}
