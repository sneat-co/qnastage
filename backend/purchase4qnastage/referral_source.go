package purchase4qnastage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/paymentus/backend/capabilities"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/wallets"
	"github.com/sneat-co/paymentus/backend/wallets/walletdbo"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

// ReferralProductID is the product key of the creator's Invitus referral record.
const ReferralProductID = ProductID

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
	// resolved before the action. It is never final: the sweep retries the show.
	ErrBeneficiarySpaceUnresolved = errors.New("purchase4qnastage: the referrer's Personal Space was not resolved")
	// ErrReferrerGone: the resolver reports the referrer as not found
	// (record.ErrRecordNotFound). It is final.
	ErrReferrerGone = errors.New("purchase4qnastage: the referrer's account is gone")
	// ErrReferralRefused marks a final policy refusal of a G5 referral hold.
	ErrReferralRefused       = fmt.Errorf("%w: referral commission refused", exactlyonce.ErrRefused)
	ErrReferralSelf          = fmt.Errorf("%w: self-referral is not allowed", ErrReferralRefused)
	ErrReferralWindowExpired = fmt.Errorf("%w: referral window expired", ErrReferralRefused)
)

// ReferralHoldConfig configures AskStage's G5 referral commission action
// (moneymodule.WithEarningHold).
type ReferralHoldConfig struct {
	// Referrals is the canonical Invitus configuration reading the creator's
	// fixed, server-dated winning code.
	Referrals referral4invitus.Config
	// Spaces resolves the referrer's Personal Space outside any transaction.
	Spaces cp.PersonalSpaces
	// RateBP is the commission rate in basis points (1..10000).
	RateBP int64
	// HoldDays is the earning hold window in whole days (>= 1), ensuring
	// ReleaseAt > now + exactlyonce.MinTaskDelay.
	HoldDays int
	// DurationMonths is the referral attribution window in months (0 = unlimited).
	DurationMonths int
	// Account is the optional Stripe connected account passed to refund_reconcile.
	Account string
	// WalletFunded reports a purchase paid from the shared wallet (excluded).
	WalletFunded func(s.Purchase) bool
}

func (c ReferralHoldConfig) valid() bool {
	return c.Referrals.Store != nil && c.Spaces != nil &&
		c.RateBP >= 1 && c.RateBP <= walletdbo.MaxRateBasisPoints &&
		c.HoldDays >= 1 && c.DurationMonths >= 0
}

// ReferralEarningID returns the deterministic G5 earning ID for a delivered show
// (contains no colons, matches walletdbo document ID rules).
func ReferralEarningID(spaceID, showID string) string {
	return hashActionID("ref", spaceID, showID)
}

// ReferralCommissionAction builds the ActionReferralCommission action for a
// delivered show and its resolved referrer Personal Space.
func ReferralCommissionAction(show dal4qnastage.ShowRef, beneficiarySpaceID string) exactlyonce.Action {
	return exactlyonce.Action{
		ID:      ReferralEarningID(string(show.SpaceID), show.ShowID),
		Product: ProductID,
		Type:    ActionReferralCommission,
		Refs: map[string]string{
			"space":            string(show.SpaceID),
			"show":             show.ShowID,
			"beneficiarySpace": beneficiarySpaceID,
		},
	}
}

func micro(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

type referralDelivery struct {
	free     bool
	purchase s.Purchase
	code     referral4invitus.Candidate
	earnedAt time.Time
}

func readReferralDelivery(ctx context.Context, tx dal.ReadTransaction, cfg ReferralHoldConfig, spaceID, showID string) (referralDelivery, error) {
	if !validID(showID) || coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
		return referralDelivery{}, fmt.Errorf("%w: invalid show ref", ErrReferralRefused)
	}
	show := dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(spaceID), ShowID: showID}
	var row dbo4qnastage.ShowDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), &row)); err != nil {
		return referralDelivery{}, err
	}
	if row.Kind != dbo4qnastage.ShowKind || row.State != dbo4qnastage.ShowStateEnded || row.EndedAt == nil || row.EndedAt.IsZero() {
		return referralDelivery{}, fmt.Errorf("%w: %w", ErrReferralRefused, ErrNotDelivered)
	}
	if row.PurchaseID == "" {
		return referralDelivery{}, fmt.Errorf("%w: %w", ErrReferralRefused, ErrDirectChargeUnreported)
	}
	earnedAt := micro(*row.EndedAt)
	if IsGrantID(row.PurchaseID) {
		return referralDelivery{free: true, earnedAt: earnedAt}, nil
	}
	purchase, err := readOne(ctx, tx, spaceID, row.PurchaseID)
	if err != nil {
		return referralDelivery{}, err
	}
	if !deliveredUse(purchase, showID) {
		return referralDelivery{}, fmt.Errorf("%w: %w", ErrReferralRefused, ErrNotDelivered)
	}
	// Only permanently refuse on terminal DisputeLost (never on transient Restricted
	// during open disputes or partial refunds, so won disputes & partial refunds keep
	// commissions and OutcomeReferralHeldReconcile converges on S1).
	if purchase.Offer.Recurring() || (cfg.WalletFunded != nil && cfg.WalletFunded(purchase)) || purchase.DisputeLost {
		return referralDelivery{}, fmt.Errorf("%w: purchase %s ineligible", ErrReferralRefused, purchase.ID)
	}
	if !paymentreversal.ValidPaymentID(purchase.PaymentID) {
		return referralDelivery{}, fmt.Errorf("%w: invalid payment ID %q", ErrReferralRefused, purchase.PaymentID)
	}
	code, _, err := cfg.Referrals.FixedCodeRecording(ctx, tx, ReferralProductID, purchase.Scope.PayerUserID)
	if err != nil {
		return referralDelivery{}, err
	}
	if code.ReferrerID == "" {
		return referralDelivery{}, fmt.Errorf("%w: %w", ErrReferralRefused, ErrNoReferrer)
	}
	if cfg.DurationMonths > 0 && code.RecordedAt != nil && !earnedAt.Before(code.RecordedAt.UTC().AddDate(0, cfg.DurationMonths, 0)) {
		return referralDelivery{}, ErrReferralWindowExpired
	}
	return referralDelivery{purchase: purchase, code: code, earnedAt: earnedAt}, nil
}

func deliveredUse(p s.Purchase, showID string) bool {
	for _, u := range p.Uses {
		if u.ShowID == showID && u.Delivered {
			return true
		}
	}
	return false
}

func hasReferralHold(hs []s.ReferralHold, showID string) bool {
	for _, h := range hs {
		if h.ShowID == showID {
			return true
		}
	}
	return false
}

type referralHoldState struct {
	hasHold     bool
	purchaseKey *record.Key
	nextHolds   []dbo4qnastage.PurchaseReferralHold
	needRecord  bool
}

func (p *Product) referralCommissionRoute(cfg ReferralHoldConfig) (capabilities.ActionRoute, error) {
	if !cfg.valid() {
		return capabilities.ActionRoute{}, s.ErrInvalid
	}
	hook := moneymodule.WithEarningHold(
		func(ctx context.Context, tx dal.ReadTransaction, in capabilities.Message[capabilities.Action, struct{}]) (referralHoldState, moneymodule.EarningHoldSpec, error) {
			refs := in.Msg.Refs
			spaceID, showID, beneficiarySpace := refs["space"], refs["show"], refs["beneficiarySpace"]
			if coretypes.ValidateSpaceID(coretypes.SpaceID(beneficiarySpace)) != nil {
				return referralHoldState{}, moneymodule.EarningHoldSpec{}, fmt.Errorf("%w: invalid beneficiary space", ErrReferralRefused)
			}
			d, err := readReferralDelivery(ctx, tx, cfg, spaceID, showID)
			if err != nil {
				return referralHoldState{}, moneymodule.EarningHoldSpec{}, err
			}
			if d.free {
				return referralHoldState{}, moneymodule.EarningHoldSpec{}, nil
			}
			// Self-referral space guard: beneficiary space must never collide with
			// the show space or the payment's frozen paying space (S1 leg space).
			if beneficiarySpace == spaceID || (d.purchase.PayingSpaceID != "" && beneficiarySpace == d.purchase.PayingSpaceID) {
				return referralHoldState{}, moneymodule.EarningHoldSpec{}, ErrReferralSelf
			}
			baseMinor := int64(d.purchase.AmountPaidCents() / d.purchase.Offer.Units)
			amount := walletdbo.CommissionAmount(baseMinor, cfg.RateBP)
			if amount <= 0 {
				return referralHoldState{}, moneymodule.EarningHoldSpec{}, nil
			}
			now := p.cfg.Now()
			holdDur := time.Duration(cfg.HoldDays) * 24 * time.Hour
			releaseAt := d.earnedAt.Add(holdDur)
			if !releaseAt.After(micro(now.Add(exactlyonce.MinTaskDelay))) {
				releaseAt = micro(now.Add(holdDur))
			}
			earningID := ReferralEarningID(spaceID, showID)
			spec := moneymodule.EarningHoldSpec{
				BeneficiarySpaceID: beneficiarySpace,
				Actor:              wallets.System("qnastage_referral"),
				Product:            ProductID,
				Currency:           "EUR",
				AmountMinor:        amount,
				Operation:          "referral_commission",
				Account:            cfg.Account,
				Hold: wallets.HoldLeg{
					EarningID:      earningID,
					BeneficiaryUID: d.code.ReferrerID,
					Kind:           wallets.EarningKindReferralCommission,
					ProductRef:     spaceID + "/" + showID,
					BaseMinor:      baseMinor,
					BaseKind:       string(walletdbo.EarningBaseKindGrossPaid),
					RateBP:         cfg.RateBP,
					EarnedAt:       d.earnedAt,
					ReleaseAt:      releaseAt,
					PaymentID:      d.purchase.PaymentID,
				},
			}
			needRecord := !hasReferralHold(d.purchase.ReferralHolds, showID)
			var nextHolds []dbo4qnastage.PurchaseReferralHold
			if needRecord {
				nextHolds = append(storedReferralHolds(d.purchase.ReferralHolds), dbo4qnastage.PurchaseReferralHold{
					EarningID: earningID, BeneficiarySpaceID: beneficiarySpace, ShowID: showID,
				})
			}
			st := referralHoldState{
				hasHold:     true,
				purchaseKey: purchaseKey(spaceID, d.purchase.ID),
				nextHolds:   nextHolds,
				needRecord:  needRecord,
			}
			return st, spec, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, st referralHoldState, out moneymodule.HoldOutcome, d *capabilities.Draft, _ capabilities.Effects) error {
			if !st.hasHold {
				d.Outcome = OutcomeNoCommission
				return nil
			}
			if out.Reconcile {
				d.Outcome = OutcomeReferralHeldReconcile
			} else {
				d.Outcome = OutcomeReferralHeld
			}
			if !st.needRecord {
				return nil
			}
			return tx.Update(ctx, st.purchaseKey, []update.Update{update.ByFieldName("referralHolds", st.nextHolds)})
		},
	)
	return capabilities.OnAction[struct{}](ActionReferralCommission, nil, hook), nil
}

// ActionRunner runs a Paymentus product action (*exactlyonce.Runner).
type ActionRunner interface {
	RunAction(ctx context.Context, a exactlyonce.Action) (exactlyonce.Result, error)
}

// ReferralReporter reports a delivered show to AskStage's G5
// referral_commission action on the Paymentus engine. It resolves the
// referrer's Personal Space outside the transaction and retires final
// policy refusals (exactlyonce.ErrRefused) so the sweep does not retry them.
type ReferralReporter struct {
	store  *Store
	cfg    ReferralHoldConfig
	runner ActionRunner
}

// NewReferralReporter builds a G5 referral reporter.
func NewReferralReporter(store *Store, cfg ReferralHoldConfig, runner ActionRunner) (*ReferralReporter, error) {
	if store == nil || !cfg.valid() || runner == nil {
		return nil, s.ErrInvalid
	}
	return &ReferralReporter{store: store, cfg: cfg, runner: runner}, nil
}

// ReportDelivered resolves the referrer's Personal Space outside any
// transaction and runs ActionReferralCommission on the Paymentus engine.
// Final refusals (exactlyonce.ErrRefused, ErrReferrerGone) are logged and
// return nil so the sweep retires the show; transient failures return err.
func (r *ReferralReporter) ReportDelivered(ctx context.Context, show dal4qnastage.ShowRef) error {
	var d referralDelivery
	err := r.store.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		d, err = readReferralDelivery(ctx, tx, r.cfg, string(show.SpaceID), show.ShowID)
		return err
	})
	if err == nil && d.free {
		return nil
	}
	var beneficiarySpace string
	if err == nil {
		beneficiarySpace, err = r.cfg.Spaces.Resolve(ctx, d.code.ReferrerID)
		if record.IsNotFound(err) {
			err = fmt.Errorf("%w: %w", ErrReferrerGone, err)
		} else if err == nil && beneficiarySpace == "" {
			err = ErrBeneficiarySpaceUnresolved
		}
	}
	if err == nil {
		_, err = r.runner.RunAction(ctx, ReferralCommissionAction(show, beneficiarySpace))
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, exactlyonce.ErrRefused) || errors.Is(err, ErrReferrerGone) {
		logus.Warningf(ctx, "referral commission of show %s is final, not retried: %v", show.ShowID, err)
		return nil
	}
	logus.Errorf(ctx, "referral report of show %s failed: %v", show.ShowID, err)
	return err
}
