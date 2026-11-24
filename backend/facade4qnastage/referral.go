package facade4qnastage

import (
	"context"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
)

// Referral attribution (backstage spec videoroomius-referrals; owner,
// 2026-11-16): the referred creator is the account, and it is fixed at the
// creator's FIRST "New show", not at sign-up. The client sends the public
// referral codes its browser kept (never a join invite or a PIN) with
// create_show; the Referrals port, wired by the host over Invitus, fixes the
// last valid one. Without the port nothing is read or written.

// MaxReferralCodes is the most referral observations one create_show may present.
const MaxReferralCodes = 10

// ReferralCode is one public referral code the creator opened before.
type ReferralCode struct {
	Code   string
	Source string
	At     time.Time // zero for an absent or invalid timestamp
}

// ReferralCodes is the list a client presents, oldest first.
type ReferralCodes []ReferralCode

// Validate limits the whole request. Invitus validates each observation
// independently so a rejected candidate does not discard the others.
func (v ReferralCodes) Validate() error {
	if len(v) > MaxReferralCodes {
		return fmt.Errorf("%w: at most %d referral codes", ErrBadRequest, MaxReferralCodes)
	}
	return nil
}

// ReferralWriter stages the referral fix in create_show's transaction.
type ReferralWriter = func(ctx context.Context, tx dal.ReadwriteTransaction) error

// Referrals fixes a creator's referrer at their first new show. The host
// implements it over Invitus (sneat-go wiring). It is called for every new
// show, before any write: it may read, must not write, and returns the writer
// to run after the show is written, or nil. An error from either step aborts
// that transaction, then QnAStage retries without this port.
//
// Before wiring this port, the host must verify first-ever show eligibility
// using durable product history in the same transaction. An account whose
// first show succeeded without referral work remains ineligible on later
// shows even if no attribution record was written.
type Referrals interface {
	PrepareFirstShowReferral(ctx context.Context, tx dal.ReadSession, userID string, codes ReferralCodes, now time.Time) (ReferralWriter, error)
}

// prepareReferral calls the port when one is configured.
func (f *Facade) prepareReferral(ctx context.Context, tx dal.ReadSession, userID string, codes ReferralCodes, now time.Time) (ReferralWriter, error) {
	if f.referrals == nil {
		return nil, nil
	}
	var dated ReferralCodes
	for _, code := range codes {
		if !code.At.IsZero() {
			dated = append(dated, code)
		}
	}
	return f.referrals.PrepareFirstShowReferral(ctx, tx, userID, dated, now)
}
