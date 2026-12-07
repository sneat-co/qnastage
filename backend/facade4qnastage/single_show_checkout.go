package facade4qnastage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SingleShowCheckoutTerms identifies the exact host-owned text accepted by the
// payer. There are no built-in production terms or placeholder legal defaults.
type SingleShowCheckoutTerms struct {
	Version        string `json:"version"`
	RefundTerms    string `json:"refundTerms"`
	Text           string `json:"text"`
	RefundText     string `json:"refundText"`
	TermsURL       string `json:"termsURL,omitempty"`
	RefundTermsURL string `json:"refundTermsURL,omitempty"`
}

// SingleShowCheckoutConfig is explicitly injected for isolated TEST checkout.
// Preparation must own the same configured TEST database as this Facade. Its
// native transaction is also the product transaction. Nil keeps issuance off.
type SingleShowCheckoutConfig struct {
	Preparation p.DirectChargePreparation
	TaxCode     string
	Terms       SingleShowCheckoutTerms
	// DemoTerms are the EUR 5 demo's (L40: delivered once its room is
	// opened; refunded in full only if never opened). Nil: no paid demo.
	DemoTerms *SingleShowCheckoutTerms
}

// termsFor is the checkout's terms for a demo or a single show.
func (c *SingleShowCheckoutConfig) termsFor(demo bool) (SingleShowCheckoutTerms, bool) {
	if !demo {
		return c.Terms, true
	}
	if c.DemoTerms == nil {
		return SingleShowCheckoutTerms{}, false
	}
	return *c.DemoTerms, true
}

type SingleShowConsent struct {
	Accepted    bool   `json:"accepted"`
	Version     string `json:"version"`
	RefundTerms string `json:"refundTerms"`
	// Withdrawal is the payer's withdrawal-right line, required with the terms.
	Withdrawal showpurchase.WithdrawalConsent `json:"withdrawal"`
}

type OpenSingleShowCheckoutRequest struct {
	ShowRequest
	Channel       dbo4qnastage.ShowChannel
	Tier          string
	PriceCents    int
	Currency      string
	QuoteRevision string
	Terms         SingleShowConsent
	// Demo must match the show: the EUR 5 demo (L37) has no tier.
	Demo bool
	// DiscountCodes are the first-purchase discount IDs presented (a voucher
	// and/or a code); the quote's Discount must have been read with them.
	DiscountCodes []string
}

type SingleShowCheckoutQuote struct {
	Show           dal4qnastage.ShowRef
	Channel        dbo4qnastage.ShowChannel
	Tier           string
	PriceCents     int
	Currency       string
	ScheduledStart time.Time
	QuoteRevision  string
	Terms          SingleShowCheckoutTerms
	Demo           bool
	// Discount is the first-purchase discount: PriceCents is the list price
	// and Discount.PaidCents is charged. Nil when none was presented or the
	// open checkout has none; with no discount its Reason says why.
	Discount *showpurchase.FirstDiscount
}

type SingleShowCheckoutAnswer struct {
	Show       dal4qnastage.ShowRef
	ChargeID   string
	State      string
	URL        string
	RetryAfter time.Duration
	ReturnPath string
	Terms      SingleShowCheckoutTerms
}

type singleShowCheckoutSnapshot struct {
	quote    SingleShowCheckoutQuote
	show     *dbo4qnastage.ShowDbo
	original p.DirectChargeOriginalRequest
	// discount is the decided first-purchase discount and its reads, nil
	// when none was asked or the feature is off.
	discount *discountPlan
	// charge is the show's charge this checkout continues, nil when it
	// prepares a new one (the first, or the next attempt after a lapse).
	charge  *dbo4qnastage.ShowCharge
	attempt int
}

func (c *SingleShowCheckoutConfig) valid() bool {
	if c == nil || c.Preparation == nil || c.TaxCode == "" || c.TaxCode == "txcd_00000000" || !c.Terms.valid() {
		return false
	}
	return c.DemoTerms == nil || c.DemoTerms.valid()
}

func (t SingleShowCheckoutTerms) valid() bool {
	if t.Version == "" || len(t.Version) > 100 || t.RefundTerms == "" || len(t.RefundTerms) > 100 ||
		strings.TrimSpace(t.Text) == "" || strings.TrimSpace(t.RefundText) == "" || len(t.Text)+len(t.RefundText) > 20000 {
		return false
	}
	for _, raw := range []string{t.TermsURL, t.RefundTermsURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return false
		}
	}
	return true
}

// QuoteSingleShowCheckout rechecks current member, channel, calendar and audience
// in one snapshot. A prepared original keeps its price/level/consent; a fresh
// audience result must still fit its exact original bracket.
func (f *Facade) QuoteSingleShowCheckout(ctx context.Context, caller Caller, req ShowRequest, tier string) (SingleShowCheckoutQuote, error) {
	return f.QuoteSingleShowCheckoutDiscounted(ctx, caller, req, tier, nil)
}

// QuoteSingleShowCheckoutDiscounted is QuoteSingleShowCheckout with the
// first-purchase discount IDs the organizer presented: the quote shows the
// list price, the discount and what is paid, or why no discount applies.
func (f *Facade) QuoteSingleShowCheckoutDiscounted(ctx context.Context, caller Caller, req ShowRequest, tier string, codes []string) (SingleShowCheckoutQuote, error) {
	snapshot, err := f.singleShowCheckoutRead(ctx, caller, req, tier, codes)
	if err != nil {
		return SingleShowCheckoutQuote{}, err
	}
	return snapshot.quote, nil
}

func (f *Facade) singleShowCheckoutRead(ctx context.Context, caller Caller, req ShowRequest, tier string, codes []string) (out singleShowCheckoutSnapshot, err error) {
	if err = f.purchaseAdmission.Check(); err != nil {
		return out, err
	}
	if codes, err = presentedCodes(codes); err != nil {
		return out, err
	}
	if !f.singleShowCheckout.valid() {
		return out, ErrVideoNotAvailable
	}
	show, err := f.planShow(ctx, caller, req)
	if err != nil {
		return out, err
	}
	read := func() error {
		return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			var e error
			out, e = f.singleShowCheckoutTx(ctx, tx, caller, show, tier, codes, true)
			return e
		})
	}
	err = read()
	if lapsed := (lapsedChargeError{}); errors.As(err, &lapsed) {
		// The open charge's discount hold lapsed without its expiry event:
		// close it (releasing the claim) and quote the next attempt.
		if err = f.lapseSingleShowCharge(ctx, show, lapsed.chargeID, showpurchase.ReleaseHoldExpired); err != nil {
			return out, err
		}
		err = read()
	}
	return out, err
}

// lapsedChargeError is an open discounted charge whose payer claim is no
// longer held live (its hold ended, or a proven event released it):
// Paymentus caps its checkout at the hold, so it can never be paid or open
// again; it is closed and the next checkout is a new attempt. It is a
// changed quote.
type lapsedChargeError struct{ chargeID string }

func (e lapsedChargeError) Error() string {
	return "qnastage: the discount hold of charge " + e.chargeID + " lapsed"
}

func (lapsedChargeError) Unwrap() error { return showpurchase.ErrPurchaseQuoteChanged }

// quoting reads the discount for a quote (Invitus's peek); preparation
// re-reads it in the transaction so it can be reserved.
func (f *Facade) singleShowCheckoutTx(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, show dal4qnastage.ShowRef, selected string, codes []string, quoting bool) (singleShowCheckoutSnapshot, error) {
	var zero singleShowCheckoutSnapshot
	if f.roomMemberAccess == nil || f.showEntries == nil || f.unpaidVideo(show.SpaceID) {
		return zero, ErrVideoNotAvailable
	}
	if err := f.videoStartAuthority(ctx, tx, show, caller); err != nil {
		return zero, err
	}
	s, err := readShow(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	demo := s.IsDemo() // a demo needs no channel: it may stream nowhere (L35, L37)
	if !validCode(s.Code) || s.Kind != dbo4qnastage.ShowKind || s.State != dbo4qnastage.ShowStatePlanning || s.LevelKind() != dbo4qnastage.LevelVideo ||
		(!demo && (s.Channel == nil || strings.TrimSpace(s.Channel.Platform) == "" || strings.TrimSpace(s.Channel.Handle) == "")) ||
		s.PurchaseID != "" || s.Refund != nil || s.PublishedAt != nil || s.LiveAt != nil {
		return zero, ErrInvalidState
	}
	var channel dbo4qnastage.ShowChannel
	if s.Channel != nil {
		channel = *s.Channel
	}
	// A lapsed discounted charge is closed: the next checkout is a new
	// charge under the next attempt's key, decided afresh.
	charge, attempt := s.Charge, 0
	if charge != nil {
		attempt = charge.Attempt
		if charge.NeedsNewCharge(len(codes) > 0 && !demo) {
			charge, attempt = nil, attempt+1
		}
	}
	productKey, err := SingleShowChargeKeyAt(show, attempt)
	if err != nil {
		return zero, err
	}
	offerTerms, ok := f.singleShowCheckout.termsFor(demo)
	if !ok {
		return zero, ErrVideoNotAvailable // no demo terms configured: no paid demo
	}
	// A continued charge keeps its payer's consent; a new attempt is a new
	// charge, consented to afresh by whoever opens it.
	if charge != nil && (charge.ID == "" || charge.State != "checkout" && charge.State != "expired" ||
		s.Terms == nil || s.Terms.By != caller.UserID || s.Terms.Version != offerTerms.Version || s.Terms.RefundTerms != offerTerms.RefundTerms ||
		s.Terms.At.IsZero() || s.Terms.At.After(f.clock())) {
		return zero, showpurchase.ErrPurchaseQuoteChanged
	}
	entry, err := f.readEntry(ctx, tx, show)
	if err != nil {
		return zero, err
	}
	if entry.ID != show.ShowID {
		return zero, ErrCalendarUnavailable
	}
	if entry.Canceled {
		return zero, ErrInvalidState
	}
	if !entry.Start.After(f.clock()) {
		return zero, ErrStartPassed
	}
	var actual string
	var price int
	description := SingleShowChargeDescription
	if demo {
		// The paid demo is offered only when no free demo is; an open
		// checkout is not re-refused when a free slot frees meanwhile.
		if charge == nil {
			if err := f.checkPaidDemo(ctx, tx, caller); err != nil {
				return zero, err
			}
		}
		if err := f.checkDemoPlanCaps(ctx, tx, show, s); err != nil {
			return zero, err
		}
		price, description = showpurchase.DemoShowCents, DemoShowChargeDescription
	} else {
		if f.singleShowAudience == nil {
			return zero, ErrVideoNotAvailable
		}
		actual, err = f.singleShowAudience.AudienceTier(ctx, tx, show, s)
		if err != nil {
			return zero, err
		}
		price, err = showpurchase.SingleShowCents(actual)
		if err != nil {
			return zero, showpurchase.ErrAudienceUnverified
		}
		if selected != "" && selected != actual {
			return zero, showpurchase.ErrPurchaseQuoteChanged
		}
	}
	if charge != nil && (s.Level.PriceMinor != int64(price) || s.Level.Currency != "EUR") {
		return zero, showpurchase.ErrPurchaseQuoteChanged
	}
	// Freeze the existing level evidence, rather than a fresh verifier's current
	// evaluation timestamp. A same-bracket verification may safely refresh.
	level := *s.Level
	level.PriceMinor, level.Currency = int64(price), "EUR"
	level.ReadAt = level.ReadAt.UTC().Truncate(time.Microsecond)
	if level.ConfirmedAt != nil {
		at := level.ConfirmedAt.UTC().Truncate(time.Microsecond)
		level.ConfirmedAt = &at
	}
	s.Level = &level
	quote := SingleShowCheckoutQuote{Show: show, Channel: channel, Tier: actual, PriceCents: price, Currency: "EUR", ScheduledStart: entry.Start.UTC(), Terms: offerTerms, Demo: demo}
	plan, err := f.singleShowDiscount(ctx, tx, caller, show, s, charge, price, codes, quoting)
	if err != nil {
		return zero, err
	}
	type revision struct {
		Show    dal4qnastage.ShowRef
		Payer   string
		Channel dbo4qnastage.ShowChannel
		Level   dbo4qnastage.ShowLevel
		Terms   SingleShowCheckoutTerms
	}
	base := revision{show, caller.UserID, channel, level, quote.Terms}
	quote.QuoteRevision = singleShowDigest(base)
	paid, discount := int64(price), (*p.FirstPurchaseDiscount)(nil)
	if plan != nil {
		quote.Discount = &plan.discount
		if plan.discount.Applies() {
			// An undiscounted quote keeps its original revision.
			quote.QuoteRevision = singleShowDigest(struct {
				revision
				Discount showpurchase.FirstDiscount
				// ChannelID is the channel the claim names, resolved for a plan.
				ChannelID string
			}{base, plan.discount, plan.in.channel.ID})
			paid, discount = int64(plan.discount.PaidCents), plan.discount.Paymentus(1)
			if plan.held != nil {
				discount.Until = checkoutUntil(plan.held.ExpiresAt) // its checkout must expire before it
			}
		}
	}
	terms := s.Terms
	if charge == nil {
		if s.Charge == nil && terms != nil {
			return zero, ErrInvalidState
		} // never overwrite other consent; a lapsed charge's ended with it
		terms = &dbo4qnastage.ShowTerms{Version: quote.Terms.Version, RefundTerms: quote.Terms.RefundTerms, By: caller.UserID, At: f.clock().UTC().Truncate(time.Microsecond)}
	}
	return singleShowCheckoutSnapshot{quote: quote, show: s, discount: plan, charge: charge, attempt: attempt, original: p.DirectChargeOriginalRequest{
		DirectChargeOpenRequest: p.DirectChargeOpenRequest{Mode: p.DirectChargeTestMode, ProductKey: productKey, PayerUserID: terms.By,
			SpaceID: string(show.SpaceID), Amount: paid, Currency: "EUR", Description: description, Discount: discount,
			ProductRefs: map[string]string{"spaceID": string(show.SpaceID), "showID": show.ShowID, "quote": quote.QuoteRevision, "consent": singleShowDigest(*terms)}},
		Consumer: SingleShowChargeConsumer, TaxCode: f.singleShowCheckout.TaxCode,
	}}, nil
}

func singleShowDigest(value any) string {
	raw, _ := json.Marshal(value) // fixed DTOs, validated strings and UTC timestamps
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// OpenSingleShowCheckout prepares S1 and the show in one Paymentus-owned native
// transaction, then separately opens the exact original. Neither prepare nor
// product retries make provider calls. Eligibility is re-read before opening and
// after its reply; a changed/closed show or removed member receives no URL.
func (f *Facade) OpenSingleShowCheckout(ctx context.Context, caller Caller, req OpenSingleShowCheckoutRequest) (SingleShowCheckoutAnswer, error) {
	var zero SingleShowCheckoutAnswer
	snap, err := f.singleShowCheckoutRead(ctx, caller, req.ShowRequest, req.Tier, req.DiscountCodes)
	if err != nil {
		return zero, err
	}
	codes, _ := presentedCodes(req.DiscountCodes) // the read above validated them
	if !req.Terms.Accepted || !req.Terms.Withdrawal.Valid() || req.Terms.Version != snap.quote.Terms.Version || req.Terms.RefundTerms != snap.quote.Terms.RefundTerms {
		return zero, ErrBadRequest
	}
	if req.Demo != snap.quote.Demo || (req.Tier == "" && !snap.quote.Demo) || req.Tier != snap.quote.Tier || req.QuoteRevision != snap.quote.QuoteRevision || req.Channel != snap.quote.Channel || req.PriceCents != snap.quote.PriceCents || req.Currency != snap.quote.Currency {
		return zero, showpurchase.ErrPurchaseQuoteChanged
	}
	// This acceptance time remains fixed across preparation transaction retries.
	terms := snap.show.Terms
	if snap.charge == nil { // a new charge: this caller's consent
		terms = &dbo4qnastage.ShowTerms{Version: req.Terms.Version, RefundTerms: req.Terms.RefundTerms, Withdrawal: req.Terms.Withdrawal.Version, By: caller.UserID, At: f.clock().UTC().Truncate(time.Microsecond)}
	}
	snap.original.ProductRefs["consent"] = singleShowDigest(*terms)
	// The claim's expiry (the charge's Discount.Until + ReleaseSkew) is fixed once, so the
	// original and the claim stay identical across retries.
	until := f.discounts.holdUntilOf(snap.discount, SingleShowDiscountHold)
	withUntil(&snap, until)
	var held *discountPlan               // the discount reserved by the committed preparation
	var claim *dbo4invitus.DiscountClaim // built once, reused on retries
	prepared, err := f.singleShowCheckout.Preparation.PrepareTestCharge(ctx, caller.UserID, snap.original, func(ctx context.Context, tx dal.ReadwriteTransaction, prepared p.DirectChargePrepared) error {
		held = nil
		// Re-read everything, the discount's reads included, before any write.
		current, err := f.singleShowCheckoutTx(ctx, tx, caller, snap.quote.Show, req.Tier, codes, false)
		if err != nil {
			return err
		}
		withUntil(&current, until)
		if snap.discount != nil && current.discount != nil {
			if err = recheck(snap.discount.discount, current.discount); err != nil {
				return err
			}
		}
		if current.quote.QuoteRevision != snap.quote.QuoteRevision || current.attempt != snap.attempt || !reflect.DeepEqual(prepared.Original, snap.original) {
			return showpurchase.ErrPurchaseQuoteChanged
		}
		if current.charge != nil {
			if current.charge.ID != prepared.ChargeID || !reflect.DeepEqual(current.show.Terms, terms) {
				return showpurchase.ErrPurchaseQuoteChanged
			}
			// A reopened checkout keeps holding its discount, unchanged.
			held = current.discount
			return f.discounts.reserveTx(ctx, tx, current.discount, dbo4invitus.DiscountRailDirect, prepared.ChargeID, until, &claim)
		}
		charge := &dbo4qnastage.ShowCharge{ID: prepared.ChargeID, State: "checkout", Attempt: current.attempt}
		if d := current.quote.Discount; d != nil && d.Applies() {
			charge.DiscountCents, charge.DiscountCode = int64(d.DiscountCents), d.CodeID
		}
		held = current.discount
		if err = f.discounts.reserveTx(ctx, tx, current.discount, dbo4invitus.DiscountRailDirect, prepared.ChargeID, until, &claim); err != nil {
			return err
		}
		return tx.Update(ctx, dal4qnastage.NewShowKey(current.quote.Show), []update.Update{
			set(current.show.Level, dbo4qnastage.FieldLevel), set(terms, "terms"), set(charge, "charge"),
		})
	})
	if errors.Is(err, p.ErrDirectChargeDiscountWindow) {
		// Nothing was committed: the held claim ends too soon for a new
		// checkout. An earlier one may still be payable until the hold ends,
		// so nothing is released: once it ends, the next quote closes the
		// charge (ReleaseHoldExpired).
		return zero, showpurchase.ErrPurchaseQuoteChanged
	}
	if err != nil {
		return zero, singleShowPaymentError(err)
	}
	f.discounts.afterCommit(ctx, held)
	check := func() (singleShowCheckoutSnapshot, error) {
		current, err := f.singleShowCheckoutRead(ctx, caller, req.ShowRequest, req.Tier, codes)
		if err != nil {
			return current, err
		}
		if current.show.Charge == nil || current.show.Charge.ID != prepared.ChargeID || !reflect.DeepEqual(current.original, prepared.Original) {
			return current, showpurchase.ErrPurchaseQuoteChanged
		}
		return current, nil
	}
	if _, err = check(); err != nil {
		return zero, err
	}
	opened, err := f.singleShowCheckout.Preparation.OpenPreparedTestCharge(ctx, caller.UserID, prepared.ChargeID, prepared.Original)
	// An exhausted answer to a discounted open, per Paymentus #235
	// (8e7f29c6, directcharge service.go): every allocated generation stores
	// a non-zero ExpiresAt in the decide transaction, before the provider
	// call, so CheckoutExpiresAt (the latest payable expiry over non-rejected
	// generations) is zero only when every generation was rejected and no
	// session exists. A successful first open answers awaiting_payment with
	// its expiry, never exhausted. So a zero expiry releases at once, and a
	// live one only once it, plus ReleaseSkew, has passed.
	if discounted := prepared.Original.Discount != nil; discounted && opened.State == SingleShowChargeExhausted {
		// Its one checkout is used up (State, whatever the error). Once every
		// session it may have started has expired (CheckoutExpiresAt, zero
		// for none) plus ReleaseSkew, it can never be paid: close the charge
		// and release its claim, so the next quote is a new attempt. Before
		// that nothing is released.
		if expires := opened.CheckoutExpiresAt; expires.IsZero() || f.clock().After(expires.Add(ReleaseSkew)) {
			if lapseErr := f.lapseSingleShowCharge(ctx, snap.quote.Show, prepared.ChargeID, showpurchase.ReleaseCheckoutsExpired); lapseErr != nil {
				return zero, singleShowPaymentError(lapseErr)
			}
		}
		return zero, showpurchase.ErrPurchaseQuoteChanged
	}
	if err != nil {
		if errors.Is(err, p.ErrDirectChargeDiscountWindow) {
			// It can no longer fit in the hold: the hold's end (or Paymentus's
			// checkout_expired event) closes the charge.
			return zero, showpurchase.ErrPurchaseQuoteChanged
		}
		return zero, singleShowPaymentError(err)
	}
	current, err := check()
	if err != nil {
		return zero, err
	}
	code := current.show.Code
	returnTier := current.quote.Tier
	if current.quote.Demo {
		returnTier = "0" // the UI's return match falls back to tier 0 (no tier for a demo)
	}
	return SingleShowCheckoutAnswer{Show: current.quote.Show, ChargeID: prepared.ChargeID, State: opened.State, URL: opened.URL, RetryAfter: opened.RetryAfter, Terms: current.quote.Terms,
		// Studio manages the show (RELEASE.md step 6): every live app accepts
		// /studio/show/{code} since the Studio release.
		ReturnPath: fmt.Sprintf("/studio/show/%s?%s", code, url.Values{"singleTier": {returnTier}, "space": {string(current.quote.Show.SpaceID)}, "show": {current.quote.Show.ShowID}}.Encode())}, nil
}

// Provider/storage diagnostics can contain private request data. Only known
// product refusals cross back to the HTTP logger; a lost reply stays retryable.
func singleShowPaymentError(err error) error {
	for _, known := range []error{ErrShowNotFound, ErrBadRequest, ErrInvalidState, ErrVideoNotAvailable, ErrCalendarUnavailable, ErrShowEntryNotFound, ErrStartPassed, ErrStale, ErrDemoCohostLimit, ErrDemoViewerLimit, showpurchase.ErrPurchaseQuoteChanged, showpurchase.ErrAudienceUnverified, showpurchase.ErrAudienceUnavailable} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, p.ErrDirectChargePreparationClosed) {
		return ErrInvalidState
	}
	return ErrTryAgain
}

// singleShowDiscount decides a single show's first-purchase discount in the
// checkout's transaction, before any write. The demo never gets one. A show
// whose checkout is open (charge) keeps the discount frozen on its charge
// (S6), read again so it is held for that charge; codes then change nothing.
func (f *Facade) singleShowDiscount(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, charge *dbo4qnastage.ShowCharge, price int, codes []string, quoting bool) (*discountPlan, error) {
	if f.discounts == nil || s.IsDemo() || s.Channel == nil {
		return nil, nil
	}
	in := discountInput{payer: caller.UserID, spaceID: string(show.SpaceID), channel: showpurchase.ChannelIdentity{Platform: s.Channel.Platform, ID: s.Channel.ChannelID},
		codes: codes, listCents: price, units: 1, peek: quoting, minHold: SingleShowDiscountMinHold}
	code := ""
	if charge != nil {
		in.chargeRef, code = charge.ID, charge.DiscountCode
	}
	if code == "" && len(codes) == 0 {
		return nil, nil
	}
	if in.channel.ID == "" {
		// A plan's channel gets its ID only at go-live: until then it is the
		// Space's one linked channel on the show's platform, when that is
		// provably the show's channel (its verified handle). The show is not
		// rewritten; the claim names the channel, and go-live keeps a
		// discounted show on it (paidChannelGate).
		id, err := f.linkedChannelID(ctx, tx, caller, show.SpaceID, *s.Channel)
		if err != nil {
			return nil, err
		}
		in.channel.ID = id
	}
	if charge == nil {
		return f.discounts.decideTx(ctx, tx, in)
	}
	if code == "" {
		return &discountPlan{in: in, discount: showpurchase.FirstDiscount{ListCents: price, PaidCents: price, Reason: DiscountReasonCheckoutOpen},
			request: p.FirstDiscountRequest{PayerUserID: in.payer, ListMinor: int64(price), Units: in.units}}, nil
	}
	// Only the payer's claim itself not being live closes the charge; any
	// other refusal (a channel unlinked or unverified, a handle changed) is a
	// changed quote, and the claim stays held for the payable checkout.
	live, err := f.discounts.chargeHeld(ctx, tx, in, code)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, lapsedChargeError{chargeID: charge.ID}
	}
	in.codes = []string{code}
	plan, err := f.discounts.decideTx(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	frozen := showpurchase.FirstDiscount{Kind: discountKind(code), CodeID: code, ListCents: price, DiscountCents: int(charge.DiscountCents), PaidCents: price - int(charge.DiscountCents)}
	if plan.held == nil || plan.discount != frozen {
		return nil, showpurchase.ErrPurchaseQuoteChanged // the frozen discount can no longer be held
	}
	return plan, nil
}

// linkedChannelID is the immutable ID of the Space's only linked channel on
// the show's platform (the Space record's channels, kept by videostreaming's
// link and unlink) when its verified handle is the show's; "" (no proof:
// "Link your channel") when none or several are linked there, the stream
// channel port is off, or the handles differ.
func (f *Facade) linkedChannelID(ctx context.Context, tx dal.ReadwriteTransaction, caller Caller, spaceID coretypes.SpaceID, show dbo4qnastage.ShowChannel) (string, error) {
	space, _, _, err := readSpaceRecord(ctx, tx, spaceID)
	if err != nil {
		return "", err
	}
	id := ""
	for _, ch := range space.Channels {
		if ch.Platform != show.Platform {
			continue
		}
		if id != "" {
			return "", nil // several: the show must name its channel
		}
		id = ch.ChannelID
	}
	if id == "" || f.streamChannels == nil {
		return "", nil
	}
	linked, err := f.streamChannels.SpaceChannels(ctx, caller.UserID, string(spaceID))
	if err != nil {
		return "", channelPortError(err)
	}
	for _, ch := range linked {
		if ch.Platform == show.Platform && ch.ChannelID == id && sameHandle(ch.Handle, show.Handle) {
			return id, nil
		}
	}
	return "", nil
}

// sameHandle compares two channel handles, with or without their "@".
func sameHandle(a, b string) bool {
	a, b = strings.TrimPrefix(strings.TrimSpace(a), "@"), strings.TrimPrefix(strings.TrimSpace(b), "@")
	return a != "" && strings.EqualFold(a, b)
}

// SingleShowChargeExhausted is the direct charge's state once its checkouts
// are used up: a discounted charge's one checkout lapsed.
const SingleShowChargeExhausted = "exhausted"

// withUntil sets a discounted snapshot's Discount.Until, for a claim held
// until claimExpires, when no held claim set it.
func withUntil(s *singleShowCheckoutSnapshot, claimExpires time.Time) {
	if d := s.original.Discount; d != nil && d.Until.IsZero() {
		d.Until = checkoutUntil(claimExpires)
	}
}

// checkoutUntil is when a discounted checkout stops being payable for a
// claim live until claimExpires: ReleaseSkew earlier, so no payment lands
// once another checkout may take the claim.
func checkoutUntil(claimExpires time.Time) time.Time {
	return claimExpires.Add(-ReleaseSkew)
}

// holdUntilOf is holdUntil of a nil-able desk: zero when discounts are off.
func (d *FirstDiscountDesk) holdUntilOf(plan *discountPlan, hold time.Duration) time.Time {
	if d == nil {
		return time.Time{}
	}
	return d.holdUntil(plan, hold)
}

// lapseSingleShowCharge closes the show's charge chargeID on proof its one
// discounted checkout can never be paid: the charge becomes "expired" and
// its claim is released (read first), so a new attempt can be quoted.
func (f *Facade) lapseSingleShowCharge(ctx context.Context, show dal4qnastage.ShowRef, chargeID string, proof showpurchase.ReleaseProof) error {
	var release *FirstPurchaseStep
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		release = nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if s.Charge == nil || s.Charge.ID != chargeID || s.Charge.State != "checkout" {
			return nil // already closed, paid or replaced
		}
		if s.Terms != nil {
			if release, err = f.discounts.PrepareReleaseTx(ctx, tx, proof, s.Terms.By, s.Charge.DiscountCode, s.Charge.ID); err != nil {
				return err
			}
		}
		if err = release.Write(ctx, tx); err != nil {
			return err
		}
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set("expired", "charge", "state"))
	})
	if err == nil {
		release.AfterCommit(ctx)
	}
	return err
}
