package purchase4qnastage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

// ReferralProductID is the product key of the creator's Invitus referral record.
const ReferralProductID = "qnastage"

var (
	// ErrNotDelivered: the show has no delivered use of a purchase, so there is
	// nothing to report.
	ErrNotDelivered = errors.New("purchase4qnastage: show is not a delivered purchased show")
	// ErrDirectChargeUnreported: a single show paid by direct charge carries no
	// purchase and is deliberately not reported (founder question Q11, pending).
	ErrDirectChargeUnreported = errors.New("purchase4qnastage: direct-charge single shows earn no referral commission yet")
	// ErrNoReferrer: the creator has no positively server-dated winning referral
	// code, so nothing is owed. It is final for the delivery.
	ErrNoReferrer = errors.New("purchase4qnastage: the creator has no referrer to pay")
	// ErrBeneficiarySpaceUnresolved: the referrer's Personal Space was not
	// resolved before the claim (WithBeneficiarySpace). It is never final:
	// the sweep retries the show.
	ErrBeneficiarySpaceUnresolved = errors.New("purchase4qnastage: the referrer's Personal Space was not resolved before the claim")
	// ErrReferrerGone: the resolver reports the referrer as not found
	// (record.ErrRecordNotFound). It is final.
	ErrReferrerGone = errors.New("purchase4qnastage: the referrer's account is gone")
)

// ReferralSourceConfig configures ReferralSource. Mode and MerchantID name the
// bound payment account; both are required.
type ReferralSourceConfig struct {
	Mode       string // "test" | "live"
	MerchantID string // acct_...
	// Referrals is the canonical Invitus configuration (key, products and
	// store) that reads the creator's fixed, server-dated winning code.
	Referrals referral4invitus.Config
	// WalletFunded reports a purchase paid from the shared wallet. QnAStage has
	// no such purchase today (nil means none); Paymentus refuses it.
	WalletFunded func(s.Purchase) bool
	// Spaces resolves the referrer's Personal Space (sneat-go:
	// facade4auth.ResolvePersonalSpace). It may write, so it runs only in
	// WithBeneficiarySpace, before and outside any transaction. Required.
	Spaces cp.PersonalSpaces
}

// ReferralSource resolves a delivered hosted-pack show for Paymentus referral
// commissions. It reads only existing durable records and writes nothing.
type ReferralSource struct {
	store *Store
	cfg   ReferralSourceConfig
}

var _ cp.ReferralEvidenceSource = (*ReferralSource)(nil)

// ReferralSource builds the evidence source over this store's purchases and funding.
func (store *Store) ReferralSource(cfg ReferralSourceConfig) (*ReferralSource, error) {
	if store == nil || (cfg.Mode != "test" && cfg.Mode != "live") || cfg.MerchantID == "" || cfg.Referrals.Store == nil || cfg.Spaces == nil {
		return nil, s.ErrInvalid
	}
	return &ReferralSource{store, cfg}, nil
}

func micro(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// ResolveDelivery maps a delivered show to its one purchase, payment and payee.
// The mapping is immutable: a show's purchaseID is bound once, the purchase's
// payment and payer never change, and a creator's fixed referrer is never
// overwritten.
//
// A payable delivery also names the referrer's Personal Space
// (BeneficiarySpaceID), which WithBeneficiarySpace resolved before the claim
// for this very show and ctx carries; without it the delivery is
// ErrBeneficiarySpaceUnresolved.
func (src *ReferralSource) ResolveDelivery(ctx context.Context, tx dal.ReadTransaction, spaceID, deliveryID string) (cp.ReferralEvidence, error) {
	d, err := src.readDelivery(ctx, tx, spaceID, deliveryID)
	if err != nil || d.code.ReferrerID == "" {
		return d.ev, err
	}
	b, ok := ctx.Value(beneficiaryKey{}).(beneficiary)
	if !ok || b != (beneficiary{spaceID, deliveryID, d.code.ReferrerID, b.beneficiarySpaceID}) {
		return cp.ReferralEvidence{}, ErrBeneficiarySpaceUnresolved
	}
	funding, err := src.funding(ctx, tx, d.purchase)
	if err != nil {
		return cp.ReferralEvidence{}, err
	}
	payer := d.purchase.Scope.PayerUserID
	return cp.ReferralEvidence{
		Funding: funding, PayeeUID: d.code.ReferrerID, BeneficiarySpaceID: b.beneficiarySpaceID, AttributionID: "invitus:" + ReferralProductID + ":" + payer,
		Association: cp.ReferralAssociation{CodeID: d.code.Code, RecordedAt: micro(*d.code.RecordedAt), FixedAt: micro(d.fixedAt)},
		// A stored purchase is validated on read: units are positive, and a
		// validated pack pays at least a cent per show (a zero base would be
		// refused by Paymentus, never claimed).
		BaseMinor: int64(d.purchase.AmountPaidCents() / d.purchase.Offer.Units), EarnedAt: d.earnedAt,
	}, nil
}

// beneficiaryKey carries the referrer's resolved Personal Space from
// WithBeneficiarySpace to ResolveDelivery through the claim's ctx, bound to
// the show it was resolved for.
type beneficiaryKey struct{}
type beneficiary struct{ spaceID, showID, uid, beneficiarySpaceID string }

// WithBeneficiarySpace resolves the show's referrer's Personal Space before
// the claim and returns ctx carrying it for ResolveDelivery. It reads only the
// referrer (show, purchase, fixed code; not the funding authority) in its own
// read-only transaction and calls the resolver outside any transaction (it may
// create the space). A delivery with no payee (free, plan, wallet-funded)
// resolves nothing; a delivery that cannot be reported returns the error
// ResolveDelivery would; a payment QnAStage already fenced is final
// (cp.ErrReferralPaymentFenced) before any resolve; a referrer the resolver
// does not find is final (ErrReferrerGone).
func (src *ReferralSource) WithBeneficiarySpace(ctx context.Context, show dal4qnastage.ShowRef) (context.Context, error) {
	var d delivery
	err := src.store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = src.readDelivery(ctx, tx, string(show.SpaceID), show.ShowID)
		return err
	})
	if err != nil || d.code.ReferrerID == "" {
		return ctx, err
	}
	if d.purchase.Restricted {
		return ctx, fmt.Errorf("show %s: %w", show.ShowID, cp.ErrReferralPaymentFenced)
	}
	spaceID, err := src.cfg.Spaces.Resolve(ctx, d.code.ReferrerID)
	if record.IsNotFound(err) {
		return ctx, fmt.Errorf("%w: %w", ErrReferrerGone, err)
	}
	if err != nil {
		return ctx, err
	}
	if spaceID == "" {
		return ctx, ErrBeneficiarySpaceUnresolved
	}
	return context.WithValue(ctx, beneficiaryKey{}, beneficiary{string(show.SpaceID), show.ShowID, d.code.ReferrerID, spaceID}), nil
}

// delivery is a delivered show's purchase and fixed referrer. ev is set, and
// code is empty, for a final no-payee outcome (free, plan, wallet-funded).
type delivery struct {
	ev       cp.ReferralEvidence
	purchase s.Purchase
	code     referral4invitus.Candidate
	fixedAt  time.Time
	earnedAt time.Time
}

// readDelivery reads the show, its purchase and the creator's fixed referrer;
// it does not read the funding authority.
func (src *ReferralSource) readDelivery(ctx context.Context, tx dal.ReadTransaction, spaceID, deliveryID string) (d delivery, err error) {
	if !validID(deliveryID) || coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return d, s.ErrInvalid
	}
	show := dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(spaceID), ShowID: deliveryID}
	var row dbo4qnastage.ShowDbo
	if err = tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), &row)); err != nil {
		return d, err
	}
	if row.Kind != dbo4qnastage.ShowKind || row.State != dbo4qnastage.ShowStateEnded || row.EndedAt == nil || row.EndedAt.IsZero() {
		return d, ErrNotDelivered
	}
	if row.PurchaseID == "" {
		// TODO(backstage#852, founder question Q11): a direct-charge single
		// show (ShowDbo.Charge) has its own refund fence and is not reported.
		return d, ErrDirectChargeUnreported
	}
	d.earnedAt = micro(*row.EndedAt)
	if IsGrantID(row.PurchaseID) {
		d.ev = cp.ReferralEvidence{Free: true, EarnedAt: d.earnedAt}
		return d, nil
	}
	if d.purchase, err = readOne(ctx, tx, spaceID, row.PurchaseID); err != nil {
		return d, err
	}
	if !deliveredUse(d.purchase, deliveryID) {
		return d, ErrNotDelivered
	}
	if d.purchase.Offer.Recurring() {
		d.ev = cp.ReferralEvidence{Plan: true}
		return d, nil
	}
	if src.cfg.WalletFunded != nil && src.cfg.WalletFunded(d.purchase) {
		d.ev = cp.ReferralEvidence{WalletFunded: true}
		return d, nil
	}
	if d.code, d.fixedAt, err = src.cfg.Referrals.FixedCodeRecording(ctx, tx, ReferralProductID, d.purchase.Scope.PayerUserID); err != nil {
		return d, err
	}
	if d.code.ReferrerID == "" {
		return d, ErrNoReferrer
	}
	return d, nil
}

func deliveredUse(p s.Purchase, showID string) bool {
	for _, u := range p.Uses {
		if u.ShowID == showID && u.Delivered {
			return true
		}
	}
	return false
}

// funding reads the purchase's payment and its fence. FullReversal stays nil:
// a hosted payment's durable record keeps only the fence bool, so a fenced
// payment refuses new claims and cancels none (TODO: founder approval for
// reversal evidence storage, backstage#852).
func (src *ReferralSource) funding(ctx context.Context, tx dal.ReadTransaction, p s.Purchase) (cp.ReferralFunding, error) {
	f := cp.ReferralFunding{
		PaymentID: p.PaymentID, PaidMinor: int64(p.AmountPaidCents()), Currency: "EUR", Mode: src.cfg.Mode, MerchantID: src.cfg.MerchantID,
		PayerUID: p.Scope.PayerUserID, SourceOrderID: p.OrderID, InvoiceID: p.ID, PaidAt: micro(p.PaidAt), Fenced: p.Restricted,
	}
	err := src.store.funding.CheckFunding(ctx, tx, p.Scope, p.OrderID, p.ID, p.PaymentID)
	if errors.Is(err, s.ErrFundingRestricted) {
		f.Fenced = true
	} else if err != nil {
		return f, err
	}
	return f, nil
}

// ResolveFunding reads the payment of one claim's purchase.
func (src *ReferralSource) ResolveFunding(ctx context.Context, tx dal.ReadTransaction, ref cp.ReferralFundingRef) (cp.ReferralFunding, error) {
	var none cp.ReferralFunding
	purchase, err := readOne(ctx, tx, ref.SpaceID, ref.InvoiceID)
	if err != nil {
		return none, err
	}
	if purchase.ID != ref.InvoiceID || purchase.PaymentID != ref.PaymentID || purchase.OrderID != ref.SourceOrderID ||
		purchase.Scope.PayerUserID != ref.PayerUID || ref.Mode != src.cfg.Mode || ref.MerchantID != src.cfg.MerchantID {
		return none, s.ErrConflict
	}
	return src.funding(ctx, tx, purchase)
}

// ReferralClaimer is the Paymentus referral service.
type ReferralClaimer interface {
	Claim(ctx context.Context, spaceID, deliveryID string) (cp.ReferralClaimResult, error)
}

// ReferralBeneficiaries resolves a show's referrer's Personal Space before the
// claim (*ReferralSource).
type ReferralBeneficiaries interface {
	WithBeneficiarySpace(ctx context.Context, show dal4qnastage.ShowRef) (context.Context, error)
}

// ReferralReporter reports a delivered show to Paymentus. It is idempotent
// (Claim replays are safe) and must run after the QnAStage transaction commits.
type ReferralReporter struct {
	claims        ReferralClaimer
	beneficiaries ReferralBeneficiaries
}

// NewReferralReporter builds the reporter; both ports are required.
func NewReferralReporter(claims ReferralClaimer, beneficiaries ReferralBeneficiaries) (*ReferralReporter, error) {
	if claims == nil || beneficiaries == nil {
		return nil, s.ErrInvalid
	}
	return &ReferralReporter{claims, beneficiaries}, nil
}

// ReportDelivered claims the show's commission. Final outcomes are logged and
// return nil, so the sweep retires the show: nothing to report (not delivered,
// a direct-charge single show, no referrer), a payment that cannot earn (fenced,
// wallet-funded, plan) and a verified permanent refusal (expired window,
// self-referral, a competing claim, an exhausted payment). Every other failure,
// a generic evidence error included, is logged as an error and returned so the
// sweep retries it.
func (r *ReferralReporter) ReportDelivered(ctx context.Context, show dal4qnastage.ShowRef) error {
	claimCtx, err := r.beneficiaries.WithBeneficiarySpace(ctx, show)
	if err == nil {
		_, err = r.claims.Claim(claimCtx, string(show.SpaceID), show.ShowID)
	}
	if err == nil {
		return nil
	}
	for _, final := range finalReferralRefusals {
		if errors.Is(err, final) {
			logus.Warningf(ctx, "referral commission of show %s is final, not retried: %v", show.ShowID, err)
			return nil
		}
	}
	logus.Errorf(ctx, "referral report of show %s failed: %v", show.ShowID, err)
	return err
}

var finalReferralRefusals = []error{
	ErrNotDelivered, ErrDirectChargeUnreported, ErrNoReferrer, ErrReferrerGone,
	cp.ErrReferralPaymentFenced, cp.ErrReferralWalletFunded, cp.ErrReferralPlanNotSupported,
	cp.ErrReferralWindowExpired, cp.ErrReferralSelfReferral, cp.ErrReferralClaimConflict, cp.ErrReferralOverAllocated,
	// The claims map is full.
	cp.ErrReferralAllocationFull,
}
