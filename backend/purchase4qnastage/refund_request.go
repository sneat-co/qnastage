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
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/paymentus/backend/stripemeta"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	f "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/qnastage/backend/founding4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// G3 Sneat-started refund kinds handled by AskStage's moneymodule.RequestAction hook.
const (
	MaxAutoRefundsPerMonth    = 2
	RefundKindUndeliveredShow = "undelivered_show"
	RefundKindPack            = "pack_refund"
	RefundKindLateSoldOut     = "late_sold_out"
)

// G3 refund request refusals wrap exactlyonce.ErrRefused so RunAction answers
// 4xx and writes nothing.
var (
	ErrAutoRefundLimitReached = fmt.Errorf("%w: monthly automatic refund limit (%d) reached", exactlyonce.ErrRefused, MaxAutoRefundsPerMonth)
	ErrNothingToRefund        = fmt.Errorf("%w: nothing left to refund", exactlyonce.ErrRefused)
	ErrInvalidRefundTarget    = fmt.Errorf("%w: invalid refund target", exactlyonce.ErrRefused)
)

// UndeliveredShowRefundAction builds the G3 refund_request action for an
// undelivered single show.
func UndeliveredShowRefundAction(requestID, paymentID string, live bool, account string, show dal4qnastage.ShowRef) exactlyonce.Action {
	mode := "test"
	if live {
		mode = "live"
	}
	refs := map[string]string{
		"pi":    paymentID,
		"mode":  mode,
		"kind":  RefundKindUndeliveredShow,
		"space": string(show.SpaceID),
		"show":  show.ShowID,
	}
	if account != "" {
		refs["account"] = account
	}
	return exactlyonce.Action{
		ID:      hashActionID("rr", requestID),
		Product: ProductID,
		Type:    moneymodule.ActionRefundRequest,
		Refs:    refs,
	}
}

// PackRefundAction builds the G3 refund_request action for an AskStage pack
// card refund (subtracting consumed shows and any ReturnKey wallet return).
func PackRefundAction(requestID, paymentID string, live bool, account string, scope s.Scope, purchaseID string) exactlyonce.Action {
	mode := "test"
	if live {
		mode = "live"
	}
	refs := map[string]string{
		"pi":       paymentID,
		"mode":     mode,
		"kind":     RefundKindPack,
		"space":    scope.SpaceID,
		"payer":    scope.PayerUserID,
		"purchase": purchaseID,
	}
	if account != "" {
		refs["account"] = account
	}
	return exactlyonce.Action{
		ID:      hashActionID("rr", requestID),
		Product: ProductID,
		Type:    moneymodule.ActionRefundRequest,
		Refs:    refs,
	}
}

type autoRefundQuota struct {
	spaceKey    *record.Key
	counts      map[string]int
	createSpace bool
}

type refundRequestState struct {
	writeQuota bool
	quota      autoRefundQuota
	showKey    *record.Key
	showAt     time.Time
}

func planAutoRefundQuota(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, now time.Time) (autoRefundQuota, error) {
	key := dal4qnastage.NewSpaceRecordKey(spaceID)
	var space dbo4qnastage.SpaceDbo
	err := tx.Get(ctx, record.NewRecordWithData(key, &space))
	createSpace := false
	if record.IsNotFound(err) {
		createSpace = true
		err = nil
	}
	if err != nil {
		return autoRefundQuota{}, err
	}
	utc := now.UTC()
	month := utc.Format("2006-01")
	first := time.Date(utc.Year(), utc.Month()-12, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	counts := make(map[string]int, len(space.AutoRefunds)+1)
	for m, n := range space.AutoRefunds {
		if _, err := time.Parse("2006-01", m); err != nil || n < 0 || n > MaxAutoRefundsPerMonth || m > month {
			return autoRefundQuota{}, fmt.Errorf("%w: invalid space autoRefunds %q=%d", ErrInvalidRefundTarget, m, n)
		}
		if m >= first {
			counts[m] = n
		}
	}
	if counts[month] >= MaxAutoRefundsPerMonth {
		return autoRefundQuota{}, ErrAutoRefundLimitReached
	}
	counts[month]++
	return autoRefundQuota{spaceKey: key, counts: counts, createSpace: createSpace}, nil
}

func writeAutoRefundQuota(ctx context.Context, tx dal.ReadwriteTransaction, q autoRefundQuota) error {
	if q.createSpace {
		return tx.Set(ctx, record.NewRecordWithData(q.spaceKey, &dbo4qnastage.SpaceDbo{AutoRefunds: q.counts}))
	}
	return tx.Update(ctx, q.spaceKey, []update.Update{update.ByFieldName("autoRefunds", q.counts)})
}

func (p *Product) refundRequestHook() capabilities.Hook[moneymodule.RequestIn, moneymodule.Quoted[refundRequestState]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, in moneymodule.RequestIn) (moneymodule.Quoted[refundRequestState], error) {
			if in.Action.Refs["kind"] == RefundKindLateSoldOut || in.Action.Refs["reason"] == founding4qnastage.ReasonLateSoldOut {
				return p.loadLateSoldOutRefund(ctx, tx, in)
			}
			if in.Payment.Currency != "EUR" {
				return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: unsupported currency %q", ErrInvalidRefundTarget, in.Payment.Currency)
			}
			switch in.Action.Refs["kind"] {
			case RefundKindUndeliveredShow:
				return p.loadUndeliveredShowRefund(ctx, tx, in)
			case RefundKindPack:
				return p.loadPackRefund(ctx, tx, in)
			default:
				return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: unknown kind %q", ErrInvalidRefundTarget, in.Action.Refs["kind"])
			}
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, quoted moneymodule.Quoted[refundRequestState], _ *capabilities.Draft, _ capabilities.Effects) error {
			st := quoted.State
			if st.writeQuota {
				if err := writeAutoRefundQuota(ctx, tx, st.quota); err != nil {
					return err
				}
			}
			if st.showKey != nil {
				refund := &dbo4qnastage.ShowRefund{Reason: "not_delivered", State: "declared", At: st.showAt}
				return tx.Update(ctx, st.showKey, []update.Update{
					update.ByFieldName("refund", refund),
					update.ByFieldName(dbo4qnastage.FieldSweepAt, nil),
				})
			}
			// Pack refunds do not write PurchaseDbo here: moneymodule's policyHook
			// already sets Restricted=true atomically in this transaction and will
			// automatically unfreeze unused shows if Stripe refuses or the refund fails.
			return nil
		})
}

func isProvablyUndelivered(show *dbo4qnastage.ShowDbo) bool {
	if show.IsDemo() {
		return show.DemoClaimID == ""
	}
	if show.StreamMode() == dbo4qnastage.StreamModeNone {
		return show.LiveAt == nil || show.EndedAt.Sub(*show.LiveAt) < f.NoStreamDeliveredAfter
	}
	delivered, err := measuredDelivery(show)
	return err == nil && !delivered
}

func (p *Product) loadUndeliveredShowRefund(ctx context.Context, tx dal.ReadTransaction, in moneymodule.RequestIn) (moneymodule.Quoted[refundRequestState], error) {
	spaceID := coretypes.SpaceID(in.Action.Refs["space"])
	showID := in.Action.Refs["show"]
	if coretypes.ValidateSpaceID(spaceID) != nil || !validID(showID) {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: invalid show ref", ErrInvalidRefundTarget)
	}
	// Verify that in.Payment belongs to this exact single show and is never a hosted pack.
	if _, isHosted := p.cachedHostedTarget(in.Payment.ID); isHosted ||
		in.Payment.Metadata[stripemeta.KeyProduct] != ProductID ||
		in.Payment.Metadata[stripemeta.KeySpace] != string(spaceID) ||
		in.Payment.Metadata[stripemeta.KeyRef] != "show:"+showID {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: payment %s does not belong to show %s/%s", ErrInvalidRefundTarget, in.Payment.ID, spaceID, showID)
	}
	showKey := dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: showID})
	var show dbo4qnastage.ShowDbo
	if err := tx.Get(ctx, record.NewRecordWithData(showKey, &show)); err != nil {
		if record.IsNotFound(err) {
			return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: show not found", ErrInvalidRefundTarget)
		}
		return moneymodule.Quoted[refundRequestState]{}, err
	}
	if show.Kind != dbo4qnastage.ShowKind || show.State != dbo4qnastage.ShowStateEnded || show.EndedAt == nil ||
		show.PurchaseID != "" || show.Charge == nil || show.Charge.State != "paid" ||
		show.Level == nil || show.Level.Currency != "EUR" || show.PaidMinor() <= 0 {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: show not eligible for undelivered refund", ErrInvalidRefundTarget)
	}
	now := p.cfg.Now().UTC()
	var (
		writeQuota bool
		quota      autoRefundQuota
	)
	switch {
	case show.Refund != nil:
		if show.Refund.Reason != "not_delivered" || show.Refund.State != "toDeclare" {
			return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: show refund already %s", ErrInvalidRefundTarget, show.Refund.State)
		}
		// single_show_delivery already allocated SpaceDbo.AutoRefunds when setting toDeclare.
	default:
		if !isProvablyUndelivered(&show) {
			return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: show delivery not proven undelivered", ErrInvalidRefundTarget)
		}
		var err error
		if quota, err = planAutoRefundQuota(ctx, tx, spaceID, now); err != nil {
			return moneymodule.Quoted[refundRequestState]{}, err
		}
		writeQuota = true
	}
	amount := min(show.PaidMinor(), in.Payment.Captured)
	if amount <= 0 {
		return moneymodule.Quoted[refundRequestState]{}, ErrNothingToRefund
	}
	return moneymodule.Quoted[refundRequestState]{
		Quote: moneymodule.Quote{Minor: amount, Reason: "not_delivered"},
		State: refundRequestState{writeQuota: writeQuota, quota: quota, showKey: showKey, showAt: now},
	}, nil
}

func (p *Product) loadPackRefund(ctx context.Context, tx dal.ReadTransaction, in moneymodule.RequestIn) (moneymodule.Quoted[refundRequestState], error) {
	scope := s.Scope{SpaceID: in.Action.Refs["space"], PayerUserID: in.Action.Refs["payer"]}
	purchaseID := in.Action.Refs["purchase"]
	if !validScope(scope) || !validID(purchaseID) {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: invalid pack ref", ErrInvalidRefundTarget)
	}
	lot, err := readScoped(ctx, tx, scope, purchaseID)
	if errors.Is(err, s.ErrConflict) || errors.Is(err, s.ErrInvalid) {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: %v", ErrInvalidRefundTarget, err)
	}
	if err != nil {
		return moneymodule.Quoted[refundRequestState]{}, err
	}
	if lot.PaymentID != in.Payment.ID || lot.Offer.Recurring() || lot.Restricted || lot.Pending != nil {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: pack not eligible", ErrInvalidRefundTarget)
	}
	if lot.Closed {
		return moneymodule.Quoted[refundRequestState]{}, ErrNothingToRefund
	}
	now := p.cfg.Now().UTC()
	quote, err := lot.QuoteReturn(now)
	if err != nil {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: %v", ErrInvalidRefundTarget, err)
	}
	// Subtract both consumed shows AND any ReturnKey wallet return credit already
	// booked on the frozen paying space (Paymentus G8/G3 requirement).
	payingSpace := lot.PayingSpaceID
	if payingSpace == "" {
		if target, ok := p.cachedHostedTarget(in.Payment.ID); ok {
			payingSpace = target.payingSpace
		} else {
			payingSpace = scope.SpaceID
		}
	}
	if p.cfg.GrantSource == nil {
		return moneymodule.Quoted[refundRequestState]{}, s.ErrInvalid
	}
	hd := paymentreversal.Header{Product: ProductID, SpaceID: payingSpace, Live: in.Payment.Live}
	paidLegs, err := p.cfg.GrantSource.PaidLegs(ctx, tx, hd, in.Payment)
	if err != nil {
		return moneymodule.Quoted[refundRequestState]{}, err
	}
	var returnedMinor int64
	for _, leg := range paidLegs {
		returnedMinor += leg.Minor()
	}
	refundable := int64(lot.AmountPaidCents()) - lot.ConsumedCents() - returnedMinor
	if refundable <= 0 || quote.Remaining <= 0 {
		return moneymodule.Quoted[refundRequestState]{}, ErrNothingToRefund
	}
	quota, err := planAutoRefundQuota(ctx, tx, coretypes.SpaceID(scope.SpaceID), now)
	if err != nil {
		return moneymodule.Quoted[refundRequestState]{}, err
	}
	return moneymodule.Quoted[refundRequestState]{
		Quote: moneymodule.Quote{Minor: refundable, Reason: "pack_refund"},
		State: refundRequestState{writeQuota: true, quota: quota},
	}, nil
}

func (p *Product) loadLateSoldOutRefund(ctx context.Context, tx dal.ReadTransaction, in moneymodule.RequestIn) (moneymodule.Quoted[refundRequestState], error) {
	entitleSpace := founding4qnastage.EntitlementSpaceFromMetadata(in.Payment.Metadata, in.Action.Refs["space"])
	orderID := in.Action.Refs["order"]
	if orderID == "" {
		orderID = in.Payment.Metadata["founding_order"]
	}
	if coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) != nil || orderID == "" || in.Payment.Captured <= 0 {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: invalid late-sold-out refund refs", ErrInvalidRefundTarget)
	}
	var ord dbo4qnastage.FoundingOrderDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingOrderKey(coretypes.SpaceID(entitleSpace), orderID), &ord)); err != nil {
		if record.IsNotFound(err) {
			return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: founding order not found", ErrInvalidRefundTarget)
		}
		return moneymodule.Quoted[refundRequestState]{}, err
	}
	if ord.Status != founding4qnastage.OrderLateSoldOut || ord.PaymentIntentID != in.Payment.ID {
		return moneymodule.Quoted[refundRequestState]{}, fmt.Errorf("%w: order is not late-sold-out", ErrInvalidRefundTarget)
	}
	return moneymodule.Quoted[refundRequestState]{
		Quote: moneymodule.Quote{Minor: in.Payment.Captured, Reason: founding4qnastage.ReasonLateSoldOut},
	}, nil
}
