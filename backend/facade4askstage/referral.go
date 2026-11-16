package facade4askstage

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/dal-go/dalgo/dal"
)

// Referral attribution (backstage spec videoroomius-referrals; owner,
// 2026-11-16): the referred creator is the account, and it is fixed at the
// creator's FIRST "New show", not at sign-up. The client sends the public
// referral codes its browser kept (never a join invite or a PIN) with
// create_show; the Referrals port, wired by the host over Invitus, fixes the
// last valid one. Without the port nothing is read or written.

// Limits of the referral codes create_show accepts.
const (
	// MaxReferralCodes is the most codes one create_show may present.
	MaxReferralCodes = 10
	// MaxReferralSourceBytes is the longest channel tag, e.g. "whatsapp".
	MaxReferralSourceBytes = 32
)

var (
	// A referral code is a reserved Invitus mass invite ID: "mi_" + 32
	// URL-safe base64 characters.
	referralCodePattern   = regexp.MustCompile(`^mi_[A-Za-z0-9_-]{32}$`)
	referralSourcePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
)

// ReferralCode is one public referral code the creator opened before.
type ReferralCode struct {
	Code   string
	Source string
	At     time.Time
}

// ReferralCodes is the list a client presents, oldest first.
type ReferralCodes []ReferralCode

// Validate enforces at most MaxReferralCodes well-formed, distinct codes.
// Refused values are not echoed: they are untrusted client text.
func (v ReferralCodes) Validate() error {
	if len(v) > MaxReferralCodes {
		return fmt.Errorf("%w: at most %d referral codes", ErrBadRequest, MaxReferralCodes)
	}
	seen := make(map[string]bool, len(v))
	for i, c := range v {
		switch {
		case !referralCodePattern.MatchString(c.Code):
			return fmt.Errorf("%w: referralCodes[%d] is not a referral code", ErrBadRequest, i)
		case c.Source != "" && !referralSourcePattern.MatchString(c.Source):
			return fmt.Errorf("%w: referralCodes[%d].source is 1 to %d characters of [a-z0-9_-]", ErrBadRequest, i, MaxReferralSourceBytes)
		case c.At.IsZero():
			return fmt.Errorf("%w: referralCodes[%d].at is required", ErrBadRequest, i)
		case seen[c.Code]:
			return fmt.Errorf("%w: referralCodes[%d] is a duplicate", ErrBadRequest, i)
		}
		seen[c.Code] = true
	}
	return nil
}

// ReferralWriter stages the referral fix in create_show's transaction.
type ReferralWriter = func(ctx context.Context, tx dal.ReadwriteTransaction) error

// Referrals fixes a creator's referrer at their first new show. The host
// implements it over Invitus (sneat-go wiring). It is called for every new
// show, before any write: it may read, must not write, and returns the writer
// to run after the show is written, or nil. An error from either step aborts
// that transaction, then AskStage retries without this port.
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
	return f.referrals.PrepareFirstShowReferral(ctx, tx, userID, codes, now)
}
