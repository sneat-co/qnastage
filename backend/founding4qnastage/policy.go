package founding4qnastage

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/capabilities"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
	"github.com/sneat-co/paymentus/backend/moneymodule"
	"github.com/sneat-co/paymentus/backend/paymentreversal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// MembershipDecision captures the deterministic policy transition evaluated
// from one or more Paymentus PaymentStates matching a membership's founding PIs.
type MembershipDecision struct {
	Matched         bool
	Changed         bool
	NextStatus      string
	Frozen          bool
	Terminated      bool
	BlockRejoin     bool
	DeleteDirectory bool
	WithdrawSubs    bool
	Reason          string
	RefundedDeltaEU int64
	PerPIRefunded   map[string]int64
}

func severityOfStatus(status string) int {
	switch status {
	case StatusTerminatedDisputeLost:
		return 6
	case StatusTerminatedVoluntaryRefund:
		return 5
	case StatusWithdrawnStatutory:
		return 4
	case StatusSuspendedInvestigation:
		return 3
	case StatusSuspendedReview:
		return 2
	case StatusSuspendedPendingRefund:
		return 1
	default:
		return 0
	}
}

func computeRefundedProgressDelta(m *dbo4qnastage.FoundingMembershipDbo, matching []moneymodule.PaymentState) (int64, map[string]int64) {
	if m == nil || len(matching) == 0 || m.EurEquivalentCents <= 0 {
		return 0, nil
	}
	perPI := make(map[string]int64, len(m.RefundedEurByPI)+len(matching))
	for pi, amt := range m.RefundedEurByPI {
		perPI[pi] = amt
	}
	for _, st := range matching {
		var settledMinor int64
		for _, amt := range st.SucceededRequests {
			settledMinor += amt
		}
		for _, amt := range st.OutOfBand {
			settledMinor += amt
		}
		if st.OutsideOut > 0 && (!st.DisputeOpen || st.DisputeLost) {
			settledMinor += st.OutsideOut
		}
		if settledMinor <= 0 {
			continue
		}
		var origMinor, origEur int64
		if info, ok := m.PaymentAmounts[st.PaymentID]; ok && info.AmountMinor > 0 && info.EurEquivalentCents > 0 {
			origMinor, origEur = info.AmountMinor, info.EurEquivalentCents
		} else if m.QualifyingContributionMinor > 0 {
			origMinor, origEur = m.QualifyingContributionMinor, m.EurEquivalentCents
		}
		if origMinor <= 0 || origEur <= 0 {
			continue
		}
		if settledMinor > origMinor {
			settledMinor = origMinor
		}
		eurOut := (settledMinor * origEur) / origMinor
		if eurOut > perPI[st.PaymentID] {
			perPI[st.PaymentID] = eurOut
		}
	}
	var totalEurOut int64
	for _, amt := range perPI {
		totalEurOut += amt
	}
	if totalEurOut > m.EurEquivalentCents {
		totalEurOut = m.EurEquivalentCents
	}
	if totalEurOut <= m.RefundedEurCentsReported {
		return 0, nil
	}
	return totalEurOut - m.RefundedEurCentsReported, perPI
}

// EvaluateMembershipDecision computes the single deterministic Founding Membership
// transition across all matching Founding PaymentStates. Ordinary payments
// outside m.HasPaymentIntent are ignored (Matched=false).
func EvaluateMembershipDecision(m *dbo4qnastage.FoundingMembershipDbo, states []moneymodule.PaymentState) MembershipDecision {
	if m == nil {
		return MembershipDecision{}
	}
	var matching []moneymodule.PaymentState
	for _, st := range states {
		if m.HasPaymentIntent(st.PaymentID) {
			matching = append(matching, st)
		}
	}
	if len(matching) == 0 {
		return MembershipDecision{}
	}
	deltaEU, perPI := computeRefundedProgressDelta(m, matching)
	// Terminal states are strictly monotonic and never resurrected by later events,
	// yet additional settled partial refunds/disputes must still update progress.
	if IsTerminalStatus(m.Status) {
		return MembershipDecision{
			Matched:         true,
			Changed:         false,
			NextStatus:      m.Status,
			Terminated:      true,
			RefundedDeltaEU: deltaEU,
			PerPIRefunded:   perPI,
		}
	}

	worstStatus := StatusActive
	worstReason := ""
	setCandidate := func(status, reason string) {
		if severityOfStatus(status) > severityOfStatus(worstStatus) {
			worstStatus = status
			worstReason = reason
		}
	}

	for _, st := range matching {
		if st.DisputeLost {
			setCandidate(StatusTerminatedDisputeLost, "dispute_lost")
			continue
		}
		if st.ReasonAmounts.Succeeded[ReasonVoluntaryFounding] > 0 ||
			st.ReasonAmounts.Succeeded[moneymodule.ActionCashOut] > 0 {
			setCandidate(StatusTerminatedVoluntaryRefund, ReasonVoluntaryFounding)
			continue
		}
		if st.ReasonAmounts.Succeeded[ReasonWithdrawnStatutory] > 0 {
			setCandidate(StatusWithdrawnStatutory, ReasonWithdrawnStatutory)
			continue
		}
		if st.DisputeOpen {
			setCandidate(StatusSuspendedInvestigation, "dispute_open")
			continue
		}
		if st.OutsideOut > 0 {
			setCandidate(StatusSuspendedReview, "outside_refund")
			continue
		}
		if (st.ReasonAmounts.Active[ReasonVoluntaryFounding] > 0 && st.ReasonAmounts.Succeeded[ReasonVoluntaryFounding] == 0) ||
			(st.ReasonAmounts.Active[moneymodule.ActionCashOut] > 0 && st.ReasonAmounts.Succeeded[moneymodule.ActionCashOut] == 0) ||
			(st.ReasonAmounts.Active[ReasonWithdrawnStatutory] > 0 && st.ReasonAmounts.Succeeded[ReasonWithdrawnStatutory] == 0) {
			setCandidate(StatusSuspendedPendingRefund, "pending_refund")
			continue
		}
		// Only service_correction / late_sold_out or TargetOut == 0 && !DisputeOpen && !DisputeLost
		// allows remaining active / restoring from transient suspended states.
	}

	dec := MembershipDecision{
		Matched:         true,
		Changed:         worstStatus != m.Status,
		NextStatus:      worstStatus,
		Reason:          worstReason,
		RefundedDeltaEU: deltaEU,
		PerPIRefunded:   perPI,
	}
	switch worstStatus {
	case StatusSuspendedInvestigation, StatusSuspendedReview, StatusSuspendedPendingRefund:
		dec.Frozen = true
	case StatusTerminatedDisputeLost:
		dec.Frozen = true
		dec.Terminated = true
		dec.BlockRejoin = true
		dec.DeleteDirectory = true
		dec.WithdrawSubs = true
	case StatusTerminatedVoluntaryRefund:
		dec.Frozen = true
		dec.Terminated = true
		dec.BlockRejoin = true
		dec.DeleteDirectory = true
		dec.WithdrawSubs = true
	case StatusWithdrawnStatutory:
		dec.Frozen = true
		dec.Terminated = true
		dec.BlockRejoin = false // statutory withdrawal preserves future rejoin right
		dec.DeleteDirectory = true
		dec.WithdrawSubs = true
	}
	return dec
}

// PolicyApplyState carries validated Founding Membership policy writes from Load to Apply.
type PolicyApplyState struct {
	EntitlementSpace string
	Decision         MembershipDecision
	SpaceDirty       bool
	Space            dbo4qnastage.SpaceDbo
	UserExt          dbo4qnastage.UserExtDbo
	TierDoc          dbo4qnastage.FoundingTierDbo
	HasTierDoc       bool
	CampaignDoc      dbo4qnastage.FoundingConfigDbo
	HasCampaignDoc   bool
	SubWithdrawState any
	Now              time.Time
}

// ResolvePaymentMembershipTx resolves the canonical owning Founding Membership
// Space for a single PaymentState, returning ("", false, nil) for non-Founding PIs.
func (svc *Service) ResolvePaymentMembershipTx(ctx context.Context, tx dal.ReadTransaction, ps moneymodule.PaymentState) (string, bool, error) {
	entitleSpace := EntitlementSpaceFromMetadata(ps.Metadata, ps.SpaceID)
	resolvedSpace, m, err := resolveFoundingMembershipForPayment(ctx, tx, entitleSpace, ps.Metadata, ps.PaymentID)
	if err != nil || m == nil {
		return "", false, err
	}
	return resolvedSpace, true, nil
}

// PolicyLoadForSpaceTx evaluates Founding Membership transitions for resolvedSpace
// against all Founding PaymentStates mapped to that Space and syncs OOB proposal
// state into the single SpaceDbo write (G3-01, G3-06).
func (svc *Service) PolicyLoadForSpaceTx(ctx context.Context, tx dal.ReadTransaction, resolvedSpace string, states []moneymodule.PaymentState) (*PolicyApplyState, bool, error) {
	if len(states) == 0 || coretypes.ValidateSpaceID(coretypes.SpaceID(resolvedSpace)) != nil {
		return nil, false, nil
	}
	var space dbo4qnastage.SpaceDbo
	if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(resolvedSpace)), &space)); err != nil {
		if record.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if space.Founding == nil {
		return nil, false, nil
	}
	dec := EvaluateMembershipDecision(space.Founding, states)
	if !dec.Matched {
		return nil, false, nil
	}
	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	oobDirty := syncOOBProposals(space.Founding, states, now)
	if !dec.Changed && dec.RefundedDeltaEU <= 0 && !oobDirty {
		return nil, true, nil
	}
	st := &PolicyApplyState{
		EntitlementSpace: resolvedSpace,
		Decision:         dec,
		SpaceDirty:       dec.Changed || dec.RefundedDeltaEU > 0 || oobDirty,
		Space:            space,
		Now:              now,
	}
	if dec.RefundedDeltaEU > 0 {
		var td dbo4qnastage.FoundingTierDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(space.Founding.CampaignID, space.Founding.Tier), &td))
		if err != nil && !record.IsNotFound(err) {
			return nil, true, err
		}
		if err == nil {
			st.TierDoc = td
			st.HasTierDoc = true
		}
	}
	if dec.Changed && dec.Terminated {
		var u dbo4qnastage.UserExtDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(space.Founding.PayerUID), &u))
		if err != nil && !record.IsNotFound(err) {
			return nil, true, err
		}
		st.UserExt = u
		if dec.BlockRejoin && space.Founding.HashedCardFingerprint != "" {
			var cfg dbo4qnastage.FoundingConfigDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(space.Founding.CampaignID), &cfg))
			if err != nil && !record.IsNotFound(err) {
				return nil, true, err
			}
			if err == nil {
				st.CampaignDoc = cfg
				st.HasCampaignDoc = true
			}
		}
		if dec.WithdrawSubs && svc.cfg.SubWithdrawer != nil {
			subSt, err := svc.cfg.SubWithdrawer.LoadDiscountedApprovalsTx(ctx, tx, resolvedSpace)
			if err != nil {
				return nil, true, err
			}
			st.SubWithdrawState = subSt
		}
	}
	return st, true, nil
}

// syncOOBProposals folds S1 OOB recorded/reversed transitions onto SpaceDbo.Founding
// so PolicyApplyTx performs the sole Firestore write to SpaceDbo (eliminating G3-06
// duplicate-write failures in Cloud Firestore).
func syncOOBProposals(m *dbo4qnastage.FoundingMembershipDbo, states []moneymodule.PaymentState, now time.Time) bool {
	if m == nil || len(m.OOBProposals) == 0 {
		return false
	}
	dirty := false
	for id, prop := range m.OOBProposals {
		var matchingState *moneymodule.PaymentState
		for i := range states {
			if states[i].PaymentID == prop.PaymentIntentID {
				matchingState = &states[i]
				break
			}
		}
		if matchingState == nil {
			continue
		}
		hasRecorded := false
		hasReversed := false
		recordedApprovedBy := ""
		for _, oob := range matchingState.OutOfBandEntries {
			if oob.Reference != prop.Reference || oob.Amount != prop.AmountMinor {
				continue
			}
			switch oob.Status {
			case paymentreversal.OutOfBandStatusRecorded:
				hasRecorded = true
				recordedApprovedBy = oob.ApprovedBy
			case paymentreversal.OutOfBandStatusReversed:
				hasReversed = true
			}
		}
		if prop.Status == OOBStatusProposed && hasRecorded && recordedApprovedBy != "" && recordedApprovedBy != prop.ProposedBy {
			prop.Status = OOBStatusApproved
			prop.ApprovedBy = recordedApprovedBy
			ts := now
			prop.ApprovedAt = &ts
			m.OOBProposals[id] = prop
			dirty = true
		} else if prop.Status == OOBStatusApproved && !hasRecorded && hasReversed {
			prop.Status = OOBStatusReversed
			m.OOBProposals[id] = prop
			dirty = true
		}
	}
	return dirty
}

// PolicyLoadTx inspects PaymentStates for a Space's Founding Membership and prepares
// atomic termination/suspension updates when any Founding PaymentIntent is affected.
func (svc *Service) PolicyLoadTx(ctx context.Context, tx dal.ReadTransaction, entitleSpace string, states []moneymodule.PaymentState) (*PolicyApplyState, bool, error) {
	if len(states) == 0 {
		return nil, false, nil
	}
	for _, ps := range states {
		resolvedSpace, m, err := resolveFoundingMembershipForPayment(ctx, tx, EntitlementSpaceFromMetadata(ps.Metadata, entitleSpace), ps.Metadata, ps.PaymentID)
		if err != nil {
			return nil, false, err
		}
		if m != nil {
			return svc.PolicyLoadForSpaceTx(ctx, tx, resolvedSpace, states)
		}
	}
	return nil, false, nil
}

// PolicyApplyTx persists Founding Membership transitions atomically inside the
// Paymentus engine transaction (directory delete, rejoin ban, discounted sub
// withdrawal, and tier net EUR refund adjustment without seat recycling).
func (svc *Service) PolicyApplyTx(ctx context.Context, tx dal.ReadwriteTransaction, st *PolicyApplyState, fx capabilities.Effects) error {
	if st == nil || !st.SpaceDirty {
		return nil
	}
	m := st.Space.Founding
	if st.Decision.RefundedDeltaEU > 0 && st.Decision.PerPIRefunded != nil {
		if m.RefundedEurByPI == nil {
			m.RefundedEurByPI = map[string]int64{}
		}
		for pi, amt := range st.Decision.PerPIRefunded {
			if amt > m.RefundedEurByPI[pi] {
				m.RefundedEurByPI[pi] = amt
			}
		}
		m.RefundedEurCentsReported += st.Decision.RefundedDeltaEU
	}
	if st.HasTierDoc && st.Decision.RefundedDeltaEU > 0 {
		st.TierDoc.RefundedEurCents += st.Decision.RefundedDeltaEU
		st.TierDoc.UpdatedAt = st.Now
		if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingTierKey(m.CampaignID, m.Tier), &st.TierDoc)); err != nil {
			return err
		}
	}
	if st.Decision.Changed {
		m.Status = st.Decision.NextStatus
		m.History = append(m.History, dbo4qnastage.FoundingHistoryEntry{
			At:    st.Now,
			Event: "status_" + st.Decision.NextStatus,
			Tier:  m.Tier,
			Note:  st.Decision.Reason,
		})
		if st.Decision.Terminated {
			ts := st.Now
			m.TerminatedAt = &ts
			m.TerminatedReason = st.Decision.Reason
			m.DirectoryOptIn = false
			if st.UserExt.FoundingSpaceID == st.EntitlementSpace {
				st.UserExt.FoundingSpaceID = ""
			}
			if st.UserExt.FoundingTerminated == nil {
				st.UserExt.FoundingTerminated = map[string]dbo4qnastage.FoundingTerminatedRef{}
			}
			var fps []string
			if st.Decision.BlockRejoin && m.HashedCardFingerprint != "" {
				fps = []string{m.HashedCardFingerprint}
			}
			st.UserExt.FoundingTerminated[m.MembershipID] = dbo4qnastage.FoundingTerminatedRef{
				TerminatedAt:              ts,
				Reason:                    st.Decision.NextStatus,
				BlockRejoin:               st.Decision.BlockRejoin,
				HashedPaymentFingerprints: fps,
			}
			if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(m.PayerUID), &st.UserExt)); err != nil {
				return err
			}
			if st.HasCampaignDoc && st.Decision.BlockRejoin && m.HashedCardFingerprint != "" {
				if st.CampaignDoc.BannedFingerprints == nil {
					st.CampaignDoc.BannedFingerprints = map[string]bool{}
				}
				st.CampaignDoc.BannedFingerprints[m.HashedCardFingerprint] = true
				st.CampaignDoc.UpdatedAt = st.Now
				if err := tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewFoundingConfigKey(m.CampaignID), &st.CampaignDoc)); err != nil {
					return err
				}
			}
			if st.Decision.DeleteDirectory {
				if err := tx.Delete(ctx, dal4qnastage.NewFoundingDirectoryKey(m.MembershipID)); err != nil && !record.IsNotFound(err) {
					return err
				}
			}
			if st.Decision.WithdrawSubs && svc.cfg.SubWithdrawer != nil {
				if err := svc.cfg.SubWithdrawer.ApplyDiscountedApprovalsTx(ctx, tx, st.SubWithdrawState); err != nil {
					return err
				}
			}
		}
	}
	if fx != nil && (st.Decision.Terminated || st.Decision.RefundedDeltaEU > 0) {
		if err := fx.Enqueue(ctx, EffectRefreshProgress, exactlyonce.MinTaskDelay, map[string]string{"campaign": m.CampaignID}); err != nil {
			return err
		}
	}
	return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(st.EntitlementSpace)), &st.Space))
}

// BatchPolicyHook returns a moneymodule.BatchPolicy hook enforcing atomic
// multi-part Founding cash-out transitions against the shared membership record (G2-02).
func (svc *Service) BatchPolicyHook() capabilities.Hook[[]moneymodule.PaymentState, any] {
	return moneymodule.BatchPolicyHook(capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, states []moneymodule.PaymentState) (any, error) {
			bySpace := map[string][]moneymodule.PaymentState{}
			for _, ps := range states {
				resolvedSpace, matched, err := svc.ResolvePaymentMembershipTx(ctx, tx, ps)
				if err != nil {
					return nil, err
				}
				if matched {
					bySpace[resolvedSpace] = append(bySpace[resolvedSpace], ps)
				}
			}
			var applied []*PolicyApplyState
			for sp, list := range bySpace {
				st, _, err := svc.PolicyLoadForSpaceTx(ctx, tx, sp, list)
				if err != nil {
					return nil, err
				}
				if st != nil {
					applied = append(applied, st)
				}
			}
			return applied, nil
		},
		func(ctx context.Context, tx dal.ReadwriteTransaction, raw any, _ *capabilities.Draft, fx capabilities.Effects) error {
			applied, _ := raw.([]*PolicyApplyState)
			for _, st := range applied {
				if err := svc.PolicyApplyTx(ctx, tx, st, fx); err != nil {
					return err
				}
			}
			return nil
		},
	))
}

// CashOutHook enforces Founding Membership protection on G9 CashOutAction:
//   - Refuses if reserved/unended shows depend on wallet funds.
//   - Filters out Founding PaymentIntents unless explicit founding_consent=true.
//   - Sorts ordinary top-ups first and Founding PaymentIntents LAST.
//   - Assigns voluntary_founding_refund / withdrawn_statutory ONLY to Founding PIs,
//     and cash_out to ordinary top-ups (G2-02).
func (svc *Service) CashOutHook() capabilities.Hook[moneymodule.CashOutIn, moneymodule.CashOutPlan[string]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, in moneymodule.CashOutIn) (moneymodule.CashOutPlan[string], error) {
			refs := in.Action.Refs
			spaceID := refs["space"]
			if coretypes.ValidateSpaceID(coretypes.SpaceID(spaceID)) != nil {
				return moneymodule.CashOutPlan[string]{}, ErrInvalid
			}
			if svc.cfg.ActiveShows != nil {
				hasPending, err := svc.cfg.ActiveShows.HasPendingShows(ctx, tx, spaceID)
				if err != nil {
					return moneymodule.CashOutPlan[string]{}, err
				}
				if hasPending {
					return moneymodule.CashOutPlan[string]{}, ErrPendingShowBlocksRefund
				}
			}
			amountMinor := in.Quote.Total
			if rawAmt := refs["amount"]; rawAmt != "" {
				parsed, err := strconv.ParseInt(rawAmt, 10, 64)
				if err != nil || parsed <= 0 {
					return moneymodule.CashOutPlan[string]{}, ErrInvalid
				}
				amountMinor = parsed
			}

			// Locate Founding Membership on Space or via transferred UserExtDbo.
			entitleSpace := refs["entitle_space"]
			if entitleSpace == "" {
				entitleSpace = spaceID
			}
			foundingPIs, membership, err := svc.loadMembershipPIsForCashOut(ctx, tx, entitleSpace, spaceID, refs["payer_uid"])
			if err != nil {
				return moneymodule.CashOutPlan[string]{}, err
			}

			consent := refs["founding_consent"] == "true"
			foundingReason := refs["founding_reason"]
			if foundingReason == "" {
				foundingReason = ReasonVoluntaryFounding
			}
			if foundingReason != ReasonVoluntaryFounding && foundingReason != ReasonWithdrawnStatutory {
				return moneymodule.CashOutPlan[string]{}, ErrInvalid
			}
			if foundingReason == ReasonWithdrawnStatutory && membership != nil {
				if svc.cfg.Now().UTC().After(membership.ActivatedAt.Add(StatutoryWithdrawalDays * 24 * time.Hour)) {
					return moneymodule.CashOutPlan[string]{}, fmt.Errorf("%w: statutory withdrawal window expired", exactlyonce.ErrRefused)
				}
			}

			eligible := func(src moneymodule.CashOutSource) bool {
				if !foundingPIs[src.PaymentID] {
					return true
				}
				return consent
			}
			nonFoundingQuote := in.Quote.Filter(func(src moneymodule.CashOutSource) bool {
				return !foundingPIs[src.PaymentID]
			})
			if !consent && nonFoundingQuote.Total < amountMinor && in.Quote.Total >= amountMinor {
				return moneymodule.CashOutPlan[string]{}, ErrConsentRequired
			}
			order := func(srcs []moneymodule.CashOutSource) {
				slices.SortStableFunc(srcs, func(a, b moneymodule.CashOutSource) int {
					af, bf := foundingPIs[a.PaymentID], foundingPIs[b.PaymentID]
					if af != bf {
						if !af {
							return -1 // ordinary top-up / service grants BEFORE Founding PIs
						}
						return 1 // Founding PIs LAST
					}
					if a.CreatedAt.After(b.CreatedAt) {
						return -1
					}
					if a.CreatedAt.Before(b.CreatedAt) {
						return 1
					}
					if a.PaymentID < b.PaymentID {
						return -1
					}
					if a.PaymentID > b.PaymentID {
						return 1
					}
					return 0
				})
			}
			reasonFor := func(src moneymodule.CashOutSource) string {
				if foundingPIs[src.PaymentID] {
					return foundingReason
				}
				return moneymodule.ActionCashOut
			}
			return moneymodule.CashOutPlan[string]{
				AmountMinor: amountMinor,
				Eligible:    eligible,
				Order:       order,
				ReasonFor:   reasonFor,
				State:       "ok",
			}, nil
		},
		func(_ context.Context, _ dal.ReadwriteTransaction, _ moneymodule.CashOutPlan[string], _ *capabilities.Draft, _ capabilities.Effects) error {
			return nil
		},
	)
}

func (svc *Service) loadMembershipPIsForCashOut(ctx context.Context, tx dal.ReadTransaction, entitleSpace, payingSpaceID, payerUID string) (map[string]bool, *dbo4qnastage.FoundingMembershipDbo, error) {
	pis := map[string]bool{}
	var space dbo4qnastage.SpaceDbo
	err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(entitleSpace)), &space))
	if err != nil && !record.IsNotFound(err) {
		return nil, nil, err
	}
	m := space.Founding
	// Reject untrusted client entitle_space spoofing (G3-08): if space.Founding is
	// held by a different payer or paying space, ignore and resolve from UserExt.
	if m != nil && ((payerUID != "" && m.PayerUID != payerUID) || (payingSpaceID != "" && m.PayingSpaceID != payingSpaceID)) {
		m = nil
	}
	if m == nil && payerUID != "" {
		var u dbo4qnastage.UserExtDbo
		err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewUserExtKey(payerUID), &u))
		if err != nil && !record.IsNotFound(err) {
			return nil, nil, err
		}
		if u.FoundingSpaceID != "" && u.FoundingSpaceID != entitleSpace && coretypes.ValidateSpaceID(coretypes.SpaceID(u.FoundingSpaceID)) == nil {
			var sp2 dbo4qnastage.SpaceDbo
			err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(u.FoundingSpaceID)), &sp2))
			if err != nil && !record.IsNotFound(err) {
				return nil, nil, err
			}
			if sp2.Founding != nil && sp2.Founding.PayerUID == payerUID && (payingSpaceID == "" || sp2.Founding.PayingSpaceID == payingSpaceID) {
				m = sp2.Founding
			}
		}
	}
	if m != nil {
		for _, pi := range m.AllPaymentIntents() {
			pis[pi] = true
		}
	}
	return pis, m, nil
}

// ActionCashOut builds an exactlyonce action for G9 Founding-aware cash-out.
func ActionCashOut(actionID, payingSpaceID, currency string, live bool, amountMinor int64, foundingConsent bool, foundingReason, entitleSpace, payerUID string) exactlyonce.Action {
	mode := "test"
	if live {
		mode = "live"
	}
	refs := map[string]string{
		"space": payingSpaceID,
		"cur":   currency,
		"mode":  mode,
	}
	if amountMinor > 0 {
		refs["amount"] = strconv.FormatInt(amountMinor, 10)
	}
	if foundingConsent {
		refs["founding_consent"] = "true"
	}
	if foundingReason != "" {
		refs["founding_reason"] = foundingReason
	}
	if entitleSpace != "" {
		refs["entitle_space"] = entitleSpace
	}
	if payerUID != "" {
		refs["payer_uid"] = payerUID
	}
	return exactlyonce.Action{
		ID:      actionID,
		Product: ProductID,
		Type:    moneymodule.ActionCashOut,
		Refs:    refs,
	}
}

// ProposeOOBRequest contains operator A's authenticated out-of-band refund proposal.
type ProposeOOBRequest struct {
	ProposalID       string
	OperatorUID      string
	PaymentIntentID  string
	AmountMinor      int64
	Currency         string
	Reason           string
	Reference        string
	RefusedRequestID string
}

// ProposeOutOfBandRefund records an authenticated operator's OOB refund proposal
// before a second distinct operator approves it through moneymodule.RecordOutOfBandRefundAction (A.2-7).
func (svc *Service) ProposeOutOfBandRefund(ctx context.Context, entitleSpace string, req ProposeOOBRequest) (dbo4qnastage.FoundingOOBProposalDbo, error) {
	if coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) != nil || req.ProposalID == "" ||
		req.OperatorUID == "" || !paymentreversal.ValidPaymentID(req.PaymentIntentID) ||
		req.AmountMinor <= 0 || req.Reason == "" || req.Reference == "" {
		return dbo4qnastage.FoundingOOBProposalDbo{}, ErrInvalid
	}
	var prop dbo4qnastage.FoundingOOBProposalDbo
	now := svc.cfg.Now().UTC().Truncate(time.Microsecond)
	err := svc.cfg.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		sKey := dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(entitleSpace))
		var space dbo4qnastage.SpaceDbo
		if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil {
			if record.IsNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if space.Founding == nil || !space.Founding.HasPaymentIntent(req.PaymentIntentID) {
			return ErrNotFound
		}
		if existing, exists := space.Founding.OOBProposals[req.ProposalID]; exists {
			if existing.PaymentIntentID == req.PaymentIntentID && existing.ProposedBy == req.OperatorUID && existing.AmountMinor == req.AmountMinor {
				prop = existing
				return nil
			}
			return ErrConflict
		}
		prop = dbo4qnastage.FoundingOOBProposalDbo{
			ProposalID:       req.ProposalID,
			PaymentIntentID:  req.PaymentIntentID,
			AmountMinor:      req.AmountMinor,
			Currency:         req.Currency,
			Reason:           req.Reason,
			Reference:        req.Reference,
			RefusedRequestID: req.RefusedRequestID,
			ProposedBy:       req.OperatorUID,
			ProposedAt:       now,
			Status:           OOBStatusProposed,
		}
		if space.Founding.OOBProposals == nil {
			space.Founding.OOBProposals = map[string]dbo4qnastage.FoundingOOBProposalDbo{}
		}
		space.Founding.OOBProposals[req.ProposalID] = prop
		return tx.Set(ctx, record.NewRecordWithData(sKey, &space))
	})
	return prop, err
}

type oobApplyState struct {
	spaceKey *record.Key
	prop     dbo4qnastage.FoundingOOBProposalDbo
	approver string
	now      time.Time
}

// ApproveOutOfBandRefundHook enforces server-authenticated four-eyes verification
// against a persisted OOB proposal before recording on S1 (A.2-7, G2-14).
func (svc *Service) ApproveOutOfBandRefundHook() capabilities.Hook[moneymodule.OutOfBandIn, moneymodule.OutOfBandQuoted[oobApplyState]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, in moneymodule.OutOfBandIn) (moneymodule.OutOfBandQuoted[oobApplyState], error) {
			refs := in.Action.Refs
			entitleSpace := refs["entitle_space"]
			proposalID := refs["proposal_id"]
			approverUID := refs["approver_uid"]
			if coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) != nil || proposalID == "" || approverUID == "" {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, ErrInvalid
			}
			sKey := dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(entitleSpace))
			var space dbo4qnastage.SpaceDbo
			if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, err
			}
			if space.Founding == nil {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, ErrNotFound
			}
			prop, ok := space.Founding.OOBProposals[proposalID]
			if !ok {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, ErrNotFound
			}
			if prop.Status != OOBStatusProposed || prop.PaymentIntentID != in.Payment.ID {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, ErrConflict
			}
			if prop.ProposedBy == "" || approverUID == prop.ProposedBy {
				return moneymodule.OutOfBandQuoted[oobApplyState]{}, ErrFourEyesViolation
			}
			return moneymodule.OutOfBandQuoted[oobApplyState]{
				Quote: moneymodule.OutOfBandQuote{
					Amount:           prop.AmountMinor,
					Reason:           prop.Reason,
					Reference:        prop.Reference,
					RecordedBy:       prop.ProposedBy,
					ApprovedBy:       approverUID,
					RefusedRequestID: prop.RefusedRequestID,
				},
				State: oobApplyState{
					spaceKey: sKey,
					prop:     prop,
					approver: approverUID,
					now:      svc.cfg.Now().UTC().Truncate(time.Microsecond),
				},
			}, nil
		},
		func(_ context.Context, _ dal.ReadwriteTransaction, _ moneymodule.OutOfBandQuoted[oobApplyState], _ *capabilities.Draft, _ capabilities.Effects) error {
			// Proposal transition is persisted atomically in PolicyApplyTx's single SpaceDbo write (G3-06).
			return nil
		},
	)
}

type oobReverseState struct {
	spaceKey *record.Key
	prop     dbo4qnastage.FoundingOOBProposalDbo
	hasProp  bool
}

// ReverseOutOfBandRefundHook enforces distinct four-eyes operator identities when
// reversing an approved OOB entry.
func (svc *Service) ReverseOutOfBandRefundHook() capabilities.Hook[moneymodule.OutOfBandIn, moneymodule.OutOfBandReverseQuote[oobReverseState]] {
	return capabilities.HookFuncs(
		func(ctx context.Context, tx dal.ReadTransaction, in moneymodule.OutOfBandIn) (moneymodule.OutOfBandReverseQuote[oobReverseState], error) {
			refs := in.Action.Refs
			entitleSpace := refs["entitle_space"]
			entryID := refs["entry_id"]
			recordedBy := refs["recorded_by"]
			approvedBy := refs["approved_by"]
			if coretypes.ValidateSpaceID(coretypes.SpaceID(entitleSpace)) != nil || entryID == "" ||
				recordedBy == "" || approvedBy == "" {
				return moneymodule.OutOfBandReverseQuote[oobReverseState]{}, ErrInvalid
			}
			if recordedBy == approvedBy {
				return moneymodule.OutOfBandReverseQuote[oobReverseState]{}, ErrFourEyesViolation
			}
			sKey := dal4qnastage.NewSpaceRecordKey(coretypes.SpaceID(entitleSpace))
			var st oobReverseState
			st.spaceKey = sKey
			if proposalID := refs["proposal_id"]; proposalID != "" {
				var space dbo4qnastage.SpaceDbo
				if err := tx.Get(ctx, record.NewRecordWithData(sKey, &space)); err != nil {
					return moneymodule.OutOfBandReverseQuote[oobReverseState]{}, err
				}
				if space.Founding != nil {
					if prop, ok := space.Founding.OOBProposals[proposalID]; ok {
						st.prop = prop
						st.hasProp = true
					}
				}
			}
			return moneymodule.OutOfBandReverseQuote[oobReverseState]{
				EntryID:    entryID,
				RecordedBy: recordedBy,
				ApprovedBy: approvedBy,
				State:      st,
			}, nil
		},
		func(_ context.Context, _ dal.ReadwriteTransaction, _ moneymodule.OutOfBandReverseQuote[oobReverseState], _ *capabilities.Draft, _ capabilities.Effects) error {
			// Reversal transition is persisted atomically in PolicyApplyTx's single SpaceDbo write (G3-06).
			return nil
		},
	)
}
