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
