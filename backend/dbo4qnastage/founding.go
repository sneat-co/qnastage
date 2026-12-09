package dbo4qnastage

import "time"

// UserExtDbo stores user-scoped AskStage extension state at users/{uid}/ext/qnastage.
type UserExtDbo struct {
	// FoundingSpaceID is the Space currently holding this user's single active
	// Founding Membership entitlement (empty if none or terminated).
	FoundingSpaceID string `json:"foundingSpaceId,omitempty" firestore:"foundingSpaceId,omitempty"`
	// FoundingTerminated records terminated or withdrawn memberships keyed by membershipId
	// to prevent hoarding and enforce cross-space rejoin bans.
	FoundingTerminated map[string]FoundingTerminatedRef `json:"foundingTerminated,omitempty" firestore:"foundingTerminated,omitempty"`
	// ActiveOrderID and RecentOrderTimes enforce per-user open reservation caps
	// atomically inside StartCheckout transactions (FM-G3-NEW-10).
	ActiveOrderID        string      `json:"activeOrderId,omitempty" firestore:"activeOrderId,omitempty"`
	ActiveOrderExpiresAt *time.Time  `json:"activeOrderExpiresAt,omitempty" firestore:"activeOrderExpiresAt,omitempty"`
	RecentOrderTimes     []time.Time `json:"recentOrderTimes,omitempty" firestore:"recentOrderTimes,omitempty"`
}

// FoundingTerminatedRef records a terminated or withdrawn membership for rejoin policy checks.
type FoundingTerminatedRef struct {
	TerminatedAt              time.Time `json:"terminatedAt" firestore:"terminatedAt"`
	Reason                    string    `json:"reason" firestore:"reason"`
	BlockRejoin               bool      `json:"blockRejoin,omitempty" firestore:"blockRejoin,omitempty"`
	HashedPaymentFingerprints []string  `json:"hashedPaymentFingerprints,omitempty" firestore:"hashedPaymentFingerprints,omitempty"`
}

// FoundingConfigDbo stores campaign configuration and asynchronously updated
// milestone totals at ext/qnastage/foundingConfig/{campaignID}.
type FoundingConfigDbo struct {
	CampaignID          string               `json:"campaignId" firestore:"campaignId"`
	OfferVersion        string               `json:"offerVersion" firestore:"offerVersion"`
	Status              string               `json:"status" firestore:"status"`
	MilestoneEurCents   int64                `json:"milestoneEurCents" firestore:"milestoneEurCents"`
	NetProgressEurCents int64                `json:"netProgressEurCents" firestore:"netProgressEurCents"`
	MilestoneAchievedAt *time.Time           `json:"milestoneAchievedAt,omitempty" firestore:"milestoneAchievedAt,omitempty"`
	Tiers               []FoundingConfigTier `json:"tiers" firestore:"tiers"`
	UpdatedAt          time.Time            `json:"updatedAt" firestore:"updatedAt"`
	BannedFingerprints map[string]bool      `json:"bannedFingerprints,omitempty" firestore:"bannedFingerprints,omitempty"`
}

// FoundingConfigTier holds immutable commercial tier terms for a campaign.
type FoundingConfigTier struct {
	ID                 string `json:"id" firestore:"id"`
	Name               string `json:"name" firestore:"name"`
	ContributionEUR    int    `json:"contributionCentsEur" firestore:"contributionCentsEur"`
	ContributionUSD    int    `json:"contributionCentsUsd" firestore:"contributionCentsUsd"`
	DiscountBP         int    `json:"discountBp" firestore:"discountBp"`
	InitialAllocation  int    `json:"initialAllocation" firestore:"initialAllocation"`
}

// FoundingTierDbo stores per-tier allocation counters at
// ext/qnastage/foundingTiers/{campaignID}_{tier}.
// Mutable termination counters are intentionally omitted (B.4-12).
type FoundingTierDbo struct {
	CampaignID        string    `json:"campaignId" firestore:"campaignId"`
	Tier              string    `json:"tier" firestore:"tier"`
	Allocated         int       `json:"allocated" firestore:"allocated"`
	Sold              int       `json:"sold" firestore:"sold"`
	Reserved          int       `json:"reserved" firestore:"reserved"`
	CollectedEurCents int64     `json:"collectedEurCents,omitempty" firestore:"collectedEurCents,omitempty"`
	RefundedEurCents  int64     `json:"refundedEurCents,omitempty" firestore:"refundedEurCents,omitempty"`
	UpdatedAt         time.Time `json:"updatedAt" firestore:"updatedAt"`
}

// FoundingPIAmount stores original minor and EUR-equivalent amounts per Founding PaymentIntent
// for exact partial refund / dispute progress accounting (FM-G3-NEW-04).
type FoundingPIAmount struct {
	AmountMinor        int64  `json:"amountMinor" firestore:"amountMinor"`
	EurEquivalentCents int64  `json:"eurEquivalentCents" firestore:"eurEquivalentCents"`
	Currency           string `json:"currency" firestore:"currency"`
}

// FoundingMembershipDbo stores one Space's Founding Membership entitlement
// embedded on SpaceDbo at spaces/{space}/ext/qnastage.
type FoundingMembershipDbo struct {
	MembershipID                string                             `json:"membershipId" firestore:"membershipId"`
	CampaignID                  string                             `json:"campaignId" firestore:"campaignId"`
	OfferVersion                string                             `json:"offerVersion" firestore:"offerVersion"`
	Tier                        string                             `json:"tier" firestore:"tier"`
	DiscountBP                  int                                `json:"discountBp" firestore:"discountBp"`
	Status                      string                             `json:"status" firestore:"status"`
	Currency                    string                             `json:"currency" firestore:"currency"`
	PayingSpaceID               string                             `json:"payingSpaceId" firestore:"payingSpaceId"`
	QualifyingContributionMinor int64                              `json:"qualifyingContributionMinor" firestore:"qualifyingContributionMinor"`
	InitialPaymentIntentID      string                             `json:"initialPaymentIntentId" firestore:"initialPaymentIntentId"`
	UpgradePaymentIntentIDs     []string                           `json:"upgradePaymentIntentIds,omitempty" firestore:"upgradePaymentIntentIds,omitempty"`
	PaymentAmounts              map[string]FoundingPIAmount        `json:"paymentAmounts,omitempty" firestore:"paymentAmounts,omitempty"`
	HashedCardFingerprint       string                             `json:"hashedCardFingerprint,omitempty" firestore:"hashedCardFingerprint,omitempty"`
	EurEquivalentCents          int64                              `json:"eurEquivalentCents" firestore:"eurEquivalentCents"`
	PayerUID                    string                             `json:"payerUid" firestore:"payerUid"`
	ReferrerUID                 string                             `json:"referrerUid,omitempty" firestore:"referrerUid,omitempty"`
	ReferralHolds               []FoundingReferralHold             `json:"referralHolds,omitempty" firestore:"referralHolds,omitempty"`
	ActiveDiscountedPeriodKeys  []string                           `json:"activeDiscountedPeriodKeys,omitempty" firestore:"activeDiscountedPeriodKeys,omitempty"`
	DirectoryOptIn              bool                               `json:"directoryOptIn,omitempty" firestore:"directoryOptIn,omitempty"`
	DisplayName                 string                             `json:"displayName,omitempty" firestore:"displayName,omitempty"`
	ChannelHandle               string                             `json:"channelHandle,omitempty" firestore:"channelHandle,omitempty"`
	ActivatedAt                time.Time                          `json:"activatedAt" firestore:"activatedAt"`
	TerminatedAt               *time.Time                         `json:"terminatedAt,omitempty" firestore:"terminatedAt,omitempty"`
	TerminatedReason           string                             `json:"terminatedReason,omitempty" firestore:"terminatedReason,omitempty"`
	RefundedEurCentsReported   int64                              `json:"refundedEurCentsReported,omitempty" firestore:"refundedEurCentsReported,omitempty"`
	RefundedEurByPI            map[string]int64                   `json:"refundedEurByPi,omitempty" firestore:"refundedEurByPi,omitempty"`
	History                    []FoundingHistoryEntry             `json:"history,omitempty" firestore:"history,omitempty"`
	OOBProposals               map[string]FoundingOOBProposalDbo  `json:"oobProposals,omitempty" firestore:"oobProposals,omitempty"`
}

// HasPaymentIntent reports whether pi belongs to this membership's initial or
// upgrade Stripe PaymentIntents.
func (m *FoundingMembershipDbo) HasPaymentIntent(pi string) bool {
	if m == nil || pi == "" {
		return false
	}
	if m.InitialPaymentIntentID == pi {
		return true
	}
	for _, up := range m.UpgradePaymentIntentIDs {
		if up == pi {
			return true
		}
	}
	return false
}

// AllPaymentIntents returns all PaymentIntent IDs backing this membership.
func (m *FoundingMembershipDbo) AllPaymentIntents() []string {
	if m == nil {
		return nil
	}
	var out []string
	if m.InitialPaymentIntentID != "" {
		out = append(out, m.InitialPaymentIntentID)
	}
	out = append(out, m.UpgradePaymentIntentIDs...)
	return out
}

// FoundingReferralHold records a G5 payment-backed referral earning hold
// linked to a Founding PaymentIntent so G2 OriginLegs discovers it on S1 creation.
type FoundingReferralHold struct {
	EarningID          string `json:"earningId" firestore:"earningId"`
	BeneficiarySpaceID string `json:"beneficiarySpaceId" firestore:"beneficiarySpaceId"`
	OrderID            string `json:"orderId" firestore:"orderId"`
	PaymentID          string `json:"paymentId" firestore:"paymentId"`
}

// FoundingHistoryEntry appends an immutable audit milestone on the membership.
type FoundingHistoryEntry struct {
	At         time.Time `json:"at" firestore:"at"`
	Event      string    `json:"event" firestore:"event"`
	Tier       string    `json:"tier,omitempty" firestore:"tier,omitempty"`
	DeltaMinor int64     `json:"deltaMinor,omitempty" firestore:"deltaMinor,omitempty"`
	Note       string    `json:"note,omitempty" firestore:"note,omitempty"`
}

// FoundingOOBProposalDbo records a persisted operator proposal for four-eyes
// out-of-band refund recording (A.2-7).
type FoundingOOBProposalDbo struct {
	ProposalID       string     `json:"proposalId" firestore:"proposalId"`
	PaymentIntentID  string     `json:"paymentIntentId" firestore:"paymentIntentId"`
	AmountMinor      int64      `json:"amountMinor" firestore:"amountMinor"`
	Currency         string     `json:"currency" firestore:"currency"`
	Reason           string     `json:"reason" firestore:"reason"`
	Reference        string     `json:"reference" firestore:"reference"`
	RefusedRequestID string     `json:"refusedRequestId,omitempty" firestore:"refusedRequestId,omitempty"`
	ProposedBy       string     `json:"proposedBy" firestore:"proposedBy"`
	ProposedAt       time.Time  `json:"proposedAt" firestore:"proposedAt"`
	ApprovedBy       string     `json:"approvedBy,omitempty" firestore:"approvedBy,omitempty"`
	ApprovedAt       *time.Time `json:"approvedAt,omitempty" firestore:"approvedAt,omitempty"`
	Status           string     `json:"status" firestore:"status"`
}

// FoundingOrderDbo stores a Space-bounded checkout reservation/order at
// spaces/{space}/ext/qnastage/foundingOrders/{orderID}.
type FoundingOrderDbo struct {
	OrderID             string                   `json:"orderId" firestore:"orderId"`
	CampaignID          string                   `json:"campaignId" firestore:"campaignId"`
	OfferVersion        string                   `json:"offerVersion" firestore:"offerVersion"`
	Tier                string                   `json:"tier" firestore:"tier"`
	UpgradeFromTier     string                   `json:"upgradeFromTier,omitempty" firestore:"upgradeFromTier,omitempty"`
	Currency            string                   `json:"currency" firestore:"currency"`
	AmountMinor         int64                    `json:"amountMinor" firestore:"amountMinor"`
	EurEquivalentCents  int64                    `json:"eurEquivalentCents" firestore:"eurEquivalentCents"`
	PayerUID            string                   `json:"payerUid" firestore:"payerUid"`
	PayingSpaceID       string                   `json:"payingSpaceId" firestore:"payingSpaceId"`
	PaymentusOrderID    string                   `json:"paymentusOrderId,omitempty" firestore:"paymentusOrderId,omitempty"`
	CheckoutSessionID   string                   `json:"checkoutSessionId,omitempty" firestore:"checkoutSessionId,omitempty"`
	PaymentIntentID     string                   `json:"paymentIntentId,omitempty" firestore:"paymentIntentId,omitempty"`
	CombinedHostingPlan *FoundingCombinedPlanDbo `json:"combinedHostingPlan,omitempty" firestore:"combinedHostingPlan,omitempty"`
	Status              string                   `json:"status" firestore:"status"`
	CreatedAt           time.Time                `json:"createdAt" firestore:"createdAt"`
	ExpiresAt           time.Time                `json:"expiresAt" firestore:"expiresAt"`
	SettledAt           *time.Time               `json:"settledAt,omitempty" firestore:"settledAt,omitempty"`
}

// FoundingCombinedPlanDbo captures optional hosting plan selected alongside a
// Founding Membership checkout.
type FoundingCombinedPlanDbo struct {
	OfferVersion string `json:"offerVersion" firestore:"offerVersion"`
	Plan         string `json:"plan" firestore:"plan"`
}

// FoundingDirectoryDbo stores public opt-in member directory entries at
// ext/qnastage/foundingDirectory/{membershipID}.
type FoundingDirectoryDbo struct {
	MembershipID  string    `json:"membershipId" firestore:"membershipId"`
	CampaignID    string    `json:"campaignId" firestore:"campaignId"`
	Tier          string    `json:"tier" firestore:"tier"`
	DisplayName   string    `json:"displayName" firestore:"displayName"`
	ChannelHandle string    `json:"channelHandle,omitempty" firestore:"channelHandle,omitempty"`
	ActivatedAt   time.Time `json:"activatedAt" firestore:"activatedAt"`
}
