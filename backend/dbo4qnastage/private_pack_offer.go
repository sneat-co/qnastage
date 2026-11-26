package dbo4qnastage

import "time"

// PrivatePackOfferDbo is never read or written by clients.
type PrivatePackOfferDbo struct {
	Plan       string                  `firestore:"plan"`
	PaidMinor  int                     `firestore:"paidMinor"`
	AssignedBy string                  `firestore:"assignedBy"`
	AssignedAt time.Time               `firestore:"assignedAt"`
	Checkout   *PrivatePackCheckoutDbo `firestore:"checkout,omitempty"`
}

type PrivatePackCheckoutDbo struct {
	SpaceID   string `firestore:"spaceID"`
	RequestID string `firestore:"requestID"`
	OrderID   string `firestore:"orderID"`
	InvoiceID string `firestore:"invoiceID,omitempty"`
}
