package dbo4qnastage

import "time"

// PurchaseDbo is the Space-private entitlement from one paid invoice.
// The parent identifies the Space and the document ID identifies the invoice.
type PurchaseDbo struct {
	RenewalReference *PurchaseRenewalReference `json:"renewalReference,omitempty" firestore:"renewalReference,omitempty"`
	NextRenewal      *PurchaseNextRenewal      `json:"nextRenewal,omitempty" firestore:"nextRenewal,omitempty"`
	PayerUserID      string                    `json:"payerUserID" firestore:"payerUserID"`
	PayingSpaceID    string                    `json:"payingSpaceID,omitempty" firestore:"payingSpaceID,omitempty"`
	OrderID          string                    `json:"orderID" firestore:"orderID"`
	PaymentID        string                    `json:"paymentID" firestore:"paymentID"`
	Plan             string                    `json:"plan" firestore:"plan"`
	OfferVersion     string                    `json:"offerVersion,omitempty" firestore:"offerVersion,omitempty"`
	Currency         string                    `json:"currency,omitempty" firestore:"currency,omitempty"`
	Tier             string                    `json:"tier" firestore:"tier"`
	Units            int                       `json:"units" firestore:"units"`
	PaidCents        int                       `json:"paidCents" firestore:"paidCents"`
	SingleCents      int                       `json:"singleCents" firestore:"singleCents"`
	// DiscountCents and DiscountCode are S6: the first-purchase discount of
	// the pack's order. PaidCents stays the amount paid (S6); the pack's
	// list price is PaidCents + DiscountCents.
	DiscountCents int                    `json:"discountCents,omitempty" firestore:"discountCents,omitempty"`
	DiscountCode  string                 `json:"discountCode,omitempty" firestore:"discountCode,omitempty"`
	PaidAt        time.Time              `json:"paidAt" firestore:"paidAt"`
	PeriodStart   time.Time              `json:"periodStart" firestore:"periodStart"`
	PeriodEnd     time.Time              `json:"periodEnd" firestore:"periodEnd"`
	Reserved      int                    `json:"reserved" firestore:"reserved"`
	Delivered     int                    `json:"delivered" firestore:"delivered"`
	Uses          []PurchaseUse          `json:"uses" firestore:"uses"`
	Revision      int64                  `json:"revision" firestore:"revision"`
	Restricted    bool                   `json:"restricted" firestore:"restricted"`
	DisputeOpen   bool                   `json:"disputeOpen,omitempty" firestore:"disputeOpen,omitempty"`
	DisputeLost   bool                   `json:"disputeLost,omitempty" firestore:"disputeLost,omitempty"`
	Closed        bool                   `json:"closed" firestore:"closed"`
	StoppedAt     *time.Time             `json:"stoppedAt,omitempty" firestore:"stoppedAt,omitempty"`
	PendingReturn *PurchaseReturn        `json:"pendingReturn,omitempty" firestore:"pendingReturn,omitempty"`
	ReturnReceipt *PurchaseReturn        `json:"returnReceipt,omitempty" firestore:"returnReceipt,omitempty"`
	ReferralHolds []PurchaseReferralHold `json:"referralHolds,omitempty" firestore:"referralHolds,omitempty"`
}

// PurchaseReferralHold records the G5 payment-backed referral earning hold
// linked to this purchase's PaymentIntent so G2 LegSource discovers it on S1 creation.
type PurchaseReferralHold struct {
	EarningID          string `json:"earningID" firestore:"earningID"`
	BeneficiarySpaceID string `json:"beneficiarySpaceID" firestore:"beneficiarySpaceID"`
	ShowID             string `json:"showID" firestore:"showID"`
}
type PurchaseUse struct {
	ShowID    string `json:"showID" firestore:"showID"`
	Delivered bool   `json:"delivered" firestore:"delivered"`
}
type PurchaseReturn struct {
	Revision    string `json:"revision" firestore:"revision"`
	RefundCents int64  `json:"refundCents" firestore:"refundCents"`
	Remaining   int64  `json:"remaining" firestore:"remaining"`
}

type PurchaseRenewalReference struct {
	Platform  string `json:"platform" firestore:"platform"`
	ChannelID string `json:"channelID" firestore:"channelID"`
}
type PurchaseNextRenewal struct {
	PeriodStart    time.Time  `json:"periodStart" firestore:"periodStart"`
	QuotedRevision string     `json:"quotedRevision" firestore:"quotedRevision"`
	Decision       string     `json:"decision" firestore:"decision"`
	AcceptedBy     string     `json:"acceptedBy,omitempty" firestore:"acceptedBy,omitempty"`
	AcceptedAt     *time.Time `json:"acceptedAt,omitempty" firestore:"acceptedAt,omitempty"`
}

// SubscriptionDbo is the Space-private G7 bounded subscription record
// (plan generic-paymentus, lane C-Q2), stored under
// spaces/{space}/ext/qnastage/purchases/sub_{startRef}.
// It intentionally omits PurchaseDbo query fields (payerUserID, orderID,
// periodEnd) so PurchaseDbo queries never match it.
type SubscriptionDbo struct {
	StartRef           string                    `json:"startRef" firestore:"startRef"`
	SubscriberUserID   string                    `json:"subscriberUserID" firestore:"subscriberUserID"`
	PayingSpaceID      string                    `json:"payingSpaceID,omitempty" firestore:"payingSpaceID,omitempty"`
	Currency           string                    `json:"currency,omitempty" firestore:"currency,omitempty"`
	FoundingDiscountBP int                       `json:"foundingDiscountBp,omitempty" firestore:"foundingDiscountBp,omitempty"`
	Live               bool                      `json:"live,omitempty" firestore:"live,omitempty"`
	Plan               string                    `json:"plan" firestore:"plan"`
	OfferVersion       string                    `json:"offerVersion,omitempty" firestore:"offerVersion,omitempty"`
	Tier               string                    `json:"tier" firestore:"tier"`
	Units              int                       `json:"units" firestore:"units"`
	PaidCents          int                       `json:"paidCents" firestore:"paidCents"`
	SingleCents        int                       `json:"singleCents" firestore:"singleCents"`
	PriceID            string                    `json:"priceID,omitempty" firestore:"priceID,omitempty"`
	StripeProductID    string                    `json:"stripeProductID,omitempty" firestore:"stripeProductID,omitempty"`
	Interval           string                    `json:"interval,omitempty" firestore:"interval,omitempty"`
	IntervalCount      int                       `json:"intervalCount,omitempty" firestore:"intervalCount,omitempty"`
	RenewalChannel     *PurchaseRenewalReference `json:"renewalChannel,omitempty" firestore:"renewalChannel,omitempty"`
	StartLater         bool                      `json:"startLater,omitempty" firestore:"startLater,omitempty"`
	SetupSessionID     string                    `json:"setupSessionID,omitempty" firestore:"setupSessionID,omitempty"`
	CustomerID         string                    `json:"customerID,omitempty" firestore:"customerID,omitempty"`
	SubscriptionID     string                    `json:"subscriptionID,omitempty" firestore:"subscriptionID,omitempty"`
	Status             string                    `json:"status,omitempty" firestore:"status,omitempty"`
	CancelAtPeriodEnd  bool                      `json:"cancelAtPeriodEnd,omitempty" firestore:"cancelAtPeriodEnd,omitempty"`
	CancelAt           *time.Time                `json:"cancelAt,omitempty" firestore:"cancelAt,omitempty"`
	CanceledAt         *time.Time                `json:"canceledAt,omitempty" firestore:"canceledAt,omitempty"`
	EndedAt            *time.Time                `json:"endedAt,omitempty" firestore:"endedAt,omitempty"`
	CurrentPeriodStart *time.Time                `json:"currentPeriodStart,omitempty" firestore:"currentPeriodStart,omitempty"`
	CurrentPeriodEnd   *time.Time                `json:"currentPeriodEnd,omitempty" firestore:"currentPeriodEnd,omitempty"`
	LatestInvoiceID    string                    `json:"latestInvoiceID,omitempty" firestore:"latestInvoiceID,omitempty"`
	PaidPeriods        int                       `json:"paidPeriods,omitempty" firestore:"paidPeriods,omitempty"`
	LastPaidPeriodEnd  *time.Time                `json:"lastPaidPeriodEnd,omitempty" firestore:"lastPaidPeriodEnd,omitempty"`
	PaymentFailed      bool                      `json:"paymentFailed,omitempty" firestore:"paymentFailed,omitempty"`
	ActionRequired     bool                      `json:"actionRequired,omitempty" firestore:"actionRequired,omitempty"`
	ActionInvoiceID    string                    `json:"actionInvoiceID,omitempty" firestore:"actionInvoiceID,omitempty"`
	GateCanceled       bool                      `json:"gateCanceled,omitempty" firestore:"gateCanceled,omitempty"`
	GateStamp          string                    `json:"gateStamp,omitempty" firestore:"gateStamp,omitempty"`
	Ended              bool                      `json:"ended,omitempty" firestore:"ended,omitempty"`
	StoppedAt          *time.Time                `json:"stoppedAt,omitempty" firestore:"stoppedAt,omitempty"`
	RefusalCode        string                    `json:"refusalCode,omitempty" firestore:"refusalCode,omitempty"`
	StripeObservedAt   time.Time                 `json:"stripeObservedAt,omitempty" firestore:"stripeObservedAt,omitempty"`
	Gate               *SubscriptionGateDbo      `json:"gate,omitempty" firestore:"gate,omitempty"`
}

// SubscriptionGateDbo holds AskStage's committed K7b RenewalGate decision for
// one upcoming billing period. RevisionSeq increments on every approval,
// price change or withdrawal so stripesubs converges on the latest decision.
type SubscriptionGateDbo struct {
	PeriodStart       time.Time  `json:"periodStart,omitempty" firestore:"periodStart,omitempty"`
	RevisionSeq       int64      `json:"revisionSeq,omitempty" firestore:"revisionSeq,omitempty"`
	Approved          bool       `json:"approved,omitempty" firestore:"approved,omitempty"`
	Consumed          bool       `json:"consumed,omitempty" firestore:"consumed,omitempty"`
	Plan              string     `json:"plan,omitempty" firestore:"plan,omitempty"`
	OfferVersion      string     `json:"offerVersion,omitempty" firestore:"offerVersion,omitempty"`
	Tier              string     `json:"tier,omitempty" firestore:"tier,omitempty"`
	Units             int        `json:"units,omitempty" firestore:"units,omitempty"`
	PaidCents         int        `json:"paidCents,omitempty" firestore:"paidCents,omitempty"`
	SingleCents       int        `json:"singleCents,omitempty" firestore:"singleCents,omitempty"`
	PriceID           string     `json:"priceID,omitempty" firestore:"priceID,omitempty"`
	StripeProductID   string     `json:"stripeProductID,omitempty" firestore:"stripeProductID,omitempty"`
	Interval           string     `json:"interval,omitempty" firestore:"interval,omitempty"`
	IntervalCount      int        `json:"intervalCount,omitempty" firestore:"intervalCount,omitempty"`
	Currency           string     `json:"currency,omitempty" firestore:"currency,omitempty"`
	FoundingDiscountBP int        `json:"foundingDiscountBp,omitempty" firestore:"foundingDiscountBp,omitempty"`
	ApprovedBy         string     `json:"approvedBy,omitempty" firestore:"approvedBy,omitempty"`
	ApprovedAt        *time.Time `json:"approvedAt,omitempty" firestore:"approvedAt,omitempty"`
	LastRefusalCode   string     `json:"lastRefusalCode,omitempty" firestore:"lastRefusalCode,omitempty"`
	LastRefusalPeriod *time.Time `json:"lastRefusalPeriod,omitempty" firestore:"lastRefusalPeriod,omitempty"`
}
