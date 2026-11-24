package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/logus"
)

// First-purchase discounts (ruling L71; storage r3 D1-D4, S6 and r4 D2c,
// approved 2026-11-20). A creator's first purchase of a creator service (a
// single show or a show pack; never the demo, never a boost pack) may take a
// €15 gift voucher or a €10 public give-away code off, once per user ever and
// once per paid channel ever, when Paymentus's keep rule allows it. The
// voucher wins; there is no stacking. Invitus keeps the voucher, code and
// user claims (D1, D2c, D3); videostreaming keeps the channel's (D4).

// DiscountProductID is the product the discounts belong to.
const DiscountProductID = dbo4invitus.QnAStageProductID

// The amounts off, in euro cents.
const (
	VoucherAmountOffCents = 1500
	CodeAmountOffCents    = 1000
)

// SingleShowDiscountHold is how long a single show's checkout holds its
// reserved discount claim, within Invitus's MaxReservationHold; past it the
// claim counts as free. A voucher's hold ends at the voucher's expiry. The
// discounted charge's one checkout (DirectCheckoutLife) must expire by it:
// the charge's Discount.Until is the claim's expiresAt less ReleaseSkew.
const SingleShowDiscountHold = discount4invitus.MaxReservationHold - time.Hour

// DirectCheckoutLife is the lifetime of QnAStage's direct-charge checkout.
const DirectCheckoutLife = time.Hour

// SingleShowDiscountMinHold is the least a single show's voucher must still
// be valid for: its one checkout opens after preparation and lives
// DirectCheckoutLife. A voucher expiring sooner gets reason "expired".
const SingleShowDiscountMinHold = DirectCheckoutLife + time.Hour

// Reasons a presented discount does not apply (FirstDiscount.Reason).
const (
	DiscountReasonLinkChannel     = "link_channel"
	DiscountReasonAlreadyPurchase = "already_purchased"
	// DiscountReasonDiscountUsed: the payer's claim is consumed while no
	// first purchase is recorded. Invitus sets firstPurchaseAt with every
	// consume, so only a record from before that (or repaired by hand)
	// answers it; a reserved claim answers DiscountReasonHeldElsewhere.
	DiscountReasonDiscountUsed = "discount_used"
	DiscountReasonChannelUsed  = "channel_used"
	DiscountReasonVoucherUsed  = "voucher_used"
	DiscountReasonExpired      = "expired"
	DiscountReasonRevoked      = "revoked"
	DiscountReasonOwnDiscount  = "own_discount"
	DiscountReasonNotFound     = "not_found"
	DiscountReasonNotAllowed   = showpurchase.DiscountReasonNotAllowed
	DiscountReasonCheckoutOpen = "checkout_open"
	// DiscountReasonHeldElsewhere: another checkout holds the discount for
	// now (a reserved claim, not a used one); it may apply once that hold
	// ends.
	DiscountReasonHeldElsewhere = "checkout_open_elsewhere"
)

// LinkChannelMessage is what checkout says for DiscountReasonLinkChannel: a
// show whose channel is known only by its handle gets no discount.
const LinkChannelMessage = "Link your channel to use this discount"

var (
	// ErrDiscountsUnavailable answers when the feature is off.
	ErrDiscountsUnavailable = errors.New("qnastage: discounts are not available")
	// ErrDiscountNotFound refuses a voucher or code that is not the caller's.
	ErrDiscountNotFound = errors.New("qnastage: no such discount of yours")
	// ErrDiscountInUse refuses revoking a voucher that is used or held.
	ErrDiscountInUse = errors.New("qnastage: the voucher is used or held by a checkout")
)

// FirstDiscounts is the Invitus discount service; the host binds
// *discount4invitus.Service to it. Read before any write in a transaction.
type FirstDiscounts interface {
	MintVoucher(ctx facade.ContextWithUser, productID string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error)
	CreateDiscountCode(ctx facade.ContextWithUser, productID, source string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error)
	RevokeDiscount(ctx facade.ContextWithUser, productID, inviteID string) (facade4invitus.InviteEntry, error)
	ListQnAStageDiscounts(ctx context.Context, userID string) (discount4invitus.QnAStageDiscounts, error)
	ReadFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, productID, payerUserID, codeID string) (*discount4invitus.FirstDiscountState, error)
	// PeekFirstDiscount reads for a quote, outside the checkout's
	// transaction; its state can only be checked, never written.
	PeekFirstDiscount(ctx context.Context, productID, payerUserID, codeID string) (*discount4invitus.FirstDiscountState, error)
	ReserveFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim) error
	ConsumeFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error
	// FixReferrerFromDiscount fixes the payer's referrer from the claim just
	// consumed on st, when none is fixed yet (founder: "Also at first paid
	// purchase"). It writes only.
	FixReferrerFromDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error
	ReleaseFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error
	MarkFirstPurchase(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, at time.Time) error
	EnqueueCodeCount(ctx context.Context, st *discount4invitus.FirstDiscountState)
}

var _ FirstDiscounts = (*discount4invitus.Service)(nil)

// ChannelDiscountClaim is the claim object QnAStage stores on a channel: the
// shared claim's fields and names. The host converts it to videostreaming's
// identical DiscountClaim; QnAStage never imports videostreaming.
type ChannelDiscountClaim = dbo4invitus.DiscountClaim

// ChannelDiscounts is the paid channel's discount fact (D4) through the
// videostreaming contract (facade4videostreaming Read/WriteChannelFirstDiscountTx,
// videostreaming#6 f338471). Read applies no clock or liveness filter: it
// answers the product's claim whatever its status, and verified = the channel
// is a verified, linked channel (false for an absent, tombstoned or pending
// one). A new checkout gets a discount only when verified and the claim is nil
// or not live at QnAStage's clock; settlement and release act on any claim of
// their charge, verified or not. Write issues no read: Read first in the tx.
type ChannelDiscounts interface {
	ReadChannelFirstDiscountTx(ctx context.Context, tx dal.ReadSession, platform, channelID, productID string) (*ChannelDiscountClaim, bool, error)
	WriteChannelFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, platform, channelID, productID string, claim ChannelDiscountClaim) error
}

// FirstDiscountDesk decides, holds and settles first-purchase discounts over
// the two ports. A nil desk is the feature off: it decides nothing.
type FirstDiscountDesk struct {
	db       dal.TransactionCoordinator
	invitus  FirstDiscounts
	channels ChannelDiscounts
	now      func() time.Time
}

// unbound reports a port that is nil, a nil pointer in an interface (the
// typed-nil hazard) included: such a port binds nothing.
func unbound(port any) bool {
	if port == nil {
		return true
	}
	v := reflect.ValueOf(port)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// NewFirstDiscountDesk returns the desk, or nil (off) when a port is nil (a
// nil pointer included).
//
// Once discounts are live, do not turn them off (unset the Invitus discount
// key): a charge that reserved a discount and is paid while they are off
// settles without consuming it. Its voucher or code and its channel stay
// reserved until each claim's hold lapses, then can fund another payer's
// discount; the payer's first purchase and the incident are recorded only
// by a bound FirstPurchaseMarker (Options.FirstPurchases).
func NewFirstDiscountDesk(db dal.TransactionCoordinator, invitus FirstDiscounts, channels ChannelDiscounts, now func() time.Time) *FirstDiscountDesk {
	if unbound(db) || unbound(invitus) || unbound(channels) {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	return &FirstDiscountDesk{db: db, invitus: invitus, channels: channels, now: func() time.Time { return now().UTC().Truncate(time.Microsecond) }}
}

var _ showpurchase.PackDiscounts = (*FirstDiscountDesk)(nil)

// discountKind is the claim kind of a discount ID's shape.
func discountKind(codeID string) string {
	if dbo4invitus.IsVoucherID(codeID) {
		return dbo4invitus.DiscountKindVoucher
	}
	return dbo4invitus.DiscountKindCode
}

func amountOff(kind string) int64 {
	if kind == dbo4invitus.DiscountKindVoucher {
		return VoucherAmountOffCents
	}
	return CodeAmountOffCents
}

// discountInput is one purchase's discount question.
type discountInput struct {
	payer, spaceID string
	channel        showpurchase.ChannelIdentity
	codes          []string
	listCents      int
	units          int
	// chargeRef is the charge this purchase already holds a claim for, "" for none.
	chargeRef string
	// peek reads Invitus for a quote, outside the transaction; a plan read
	// so can not be reserved.
	peek bool
	// minHold is how long a voucher must still be valid to be used: the
	// claim's hold (a pack) or its checkout's window (a single show).
	minHold time.Duration
}

// discountPlan is a decision with what was read for it.
type discountPlan struct {
	in       discountInput
	discount showpurchase.FirstDiscount
	// request is the D1-D4 facts read, as Paymentus decides on them.
	request p.FirstDiscountRequest
	// state is the chosen discount's Invitus state, nil for none.
	state *discount4invitus.FirstDiscountState
	// channelHeld is true when the channel already holds this charge's claim.
	channelHeld bool
	// held is this charge's live reserved claim on the payer, nil for none:
	// a retry reuses it unchanged.
	held *dbo4invitus.DiscountClaim
}

// ours reports whether c is this charge's claim, in any status but
// released: settlement and release act on it whether live or not.
func (in discountInput) ours(c *dbo4invitus.DiscountClaim) bool {
	return c != nil && in.chargeRef != "" && c.ChargeRef == in.chargeRef && c.Status != dbo4invitus.DiscountClaimReleased
}

// holds reports whether c is this charge's claim still reserved and live at
// now: only such a claim is reused by a retry. An expired one is free, so a
// checkout decides afresh (Invitus reserves it again from scratch).
func (in discountInput) holds(c *dbo4invitus.DiscountClaim, now time.Time) bool {
	return in.ours(c) && c.Status == dbo4invitus.DiscountClaimReserved && c.IsLive(now)
}

// reasonOf names an Invitus refusal of a discount.
func reasonOf(err error) string {
	for _, r := range []struct {
		err    error
		reason string
	}{
		{discount4invitus.ErrAlreadyPurchased, DiscountReasonAlreadyPurchase},
		{discount4invitus.ErrUserDiscountUsed, DiscountReasonDiscountUsed},
		{discount4invitus.ErrSelfDiscount, DiscountReasonOwnDiscount},
		{discount4invitus.ErrDiscountRevoked, DiscountReasonRevoked},
		{discount4invitus.ErrDiscountExpired, DiscountReasonExpired},
		{discount4invitus.ErrVoucherUsed, DiscountReasonVoucherUsed},
	} {
		if errors.Is(err, r.err) {
			return r.reason
		}
	}
	return DiscountReasonNotFound
}

// decideTx reads, in tx and before any write, what deciding in's discount
// needs, and decides it. Nothing is read when no discount ID is presented.
func (d *FirstDiscountDesk) decideTx(ctx context.Context, tx dal.ReadwriteTransaction, in discountInput) (*discountPlan, error) {
	plan := &discountPlan{in: in, discount: showpurchase.FirstDiscount{ListCents: in.listCents, PaidCents: in.listCents},
		// The facts as far as read: no candidate, so no discount.
		request: p.FirstDiscountRequest{PayerUserID: in.payer, ListMinor: int64(in.listCents), Units: in.units}}
	if len(in.codes) == 0 {
		return plan, nil
	}
	if !in.channel.Valid() {
		plan.discount.Reason = DiscountReasonLinkChannel
		return plan, nil
	}
	channelClaim, linked, err := d.channels.ReadChannelFirstDiscountTx(ctx, tx, in.channel.Platform, in.channel.ID, DiscountProductID)
	if err != nil {
		return nil, err
	}
	now := d.now()
	plan.channelHeld = in.holds(channelClaim, now)
	channelUsed := channelClaim.IsLive(now) && !plan.channelHeld
	// Liveness first: a deleted or unverified channel's live claim (a
	// tombstone) still refuses; otherwise a channel not verified and linked
	// gets no discount ("Not until linked").
	switch {
	case channelUsed:
		plan.discount.Reason, plan.request.ChannelUsed = DiscountReasonChannelUsed, true
		return plan, nil
	case !linked:
		plan.discount.Reason = DiscountReasonLinkChannel
		return plan, nil
	}
	plan.request.ChannelLinked = true // an immutable channel ID, verified and linked
	states := map[string]*discount4invitus.FirstDiscountState{}
	var candidates []p.FirstDiscountCandidate
	reason := ""
	var user *discount4invitus.FirstDiscountState
	for _, code := range in.codes {
		st, err := d.readInvitus(ctx, tx, in, code)
		if err != nil {
			return nil, err
		}
		user = st
		if st.Kind == "" || states[st.Kind] != nil {
			reason = cmpOr(reason, DiscountReasonNotFound)
			continue
		}
		held := in.holds(st.User.DiscountClaim, now) && st.User.DiscountClaim.CodeID == st.CodeID
		if !held {
			if err := st.Check(now); err != nil {
				if heldElsewhere(st, err, now) {
					reason = cmpOr(reason, DiscountReasonHeldElsewhere)
				} else {
					reason = cmpOr(reason, reasonOf(err))
				}
				continue
			}
			if inv := st.Invite; !inv.Expires.IsZero() && inv.DiscountEnd().Before(now.Add(in.minHold)) {
				reason = cmpOr(reason, DiscountReasonExpired) // valid too briefly to hold for this checkout
				continue
			}
		}
		states[st.Kind] = st
		candidates = append(candidates, p.FirstDiscountCandidate{Kind: p.FirstDiscountKind(st.Kind), CodeID: st.CodeID, AmountOff: amountOff(st.Kind), ReferrerID: st.ReferrerUserID()})
	}
	held := in.holds(user.User.DiscountClaim, now)
	if held {
		plan.held = user.User.DiscountClaim
	}
	hadFirst := user.User.FirstPurchaseAt != nil || user.User.DiscountClaim.IsLive(now) && !held
	plan.request.HadFirstPurchase, plan.request.Eligible, plan.request.Candidates = hadFirst, true, candidates
	decision, err := p.DecideFirstPurchaseDiscount(p.FirstDiscountQnAStageRule(), plan.request)
	self := errors.Is(err, p.ErrFirstDiscountSelfReferral) // full price, with the reason
	if err != nil && !self {
		return nil, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	if decision.Kind == p.FirstDiscountNone {
		switch {
		case len(candidates) == 0: // reason is the presented discounts' refusal
		case self:
			reason = DiscountReasonOwnDiscount
		case hadFirst:
			reason = DiscountReasonAlreadyPurchase
		default:
			reason = DiscountReasonNotAllowed // the keep rule refuses it
		}
		plan.discount.Reason = reason
		return plan, nil
	}
	plan.state = states[string(decision.Kind)]
	plan.discount = showpurchase.FirstDiscount{Kind: string(decision.Kind), CodeID: decision.CodeID, ListCents: in.listCents,
		DiscountCents: int(decision.AmountOff), PaidCents: int(decision.PaidMinor)}
	return plan, nil
}

// heldElsewhere reports whether Check refused st only because another
// checkout holds a live reservation of it, on the payer or on the voucher:
// a hold, not a use.
func heldElsewhere(st *discount4invitus.FirstDiscountState, err error, now time.Time) bool {
	reserved := func(c *dbo4invitus.DiscountClaim) bool {
		return c != nil && c.Status == dbo4invitus.DiscountClaimReserved && c.IsLive(now)
	}
	consumed := func(c *dbo4invitus.DiscountClaim) bool {
		return c != nil && c.Status == dbo4invitus.DiscountClaimConsumed
	}
	switch {
	case errors.Is(err, discount4invitus.ErrUserDiscountUsed):
		user := st.User.DiscountClaim
		var code *dbo4invitus.DiscountClaim
		if st.CodeClaim != nil {
			code = &st.CodeClaim.DiscountClaim
		}
		return !consumed(user) && !consumed(code) && (reserved(user) || reserved(code))
	case errors.Is(err, discount4invitus.ErrVoucherUsed):
		return st.Invite.Status == dbo4invitus.InviteStatusPending && reserved(st.Invite.DiscountClaim)
	}
	return false
}

func (d *FirstDiscountDesk) readInvitus(ctx context.Context, tx dal.ReadwriteTransaction, in discountInput, code string) (*discount4invitus.FirstDiscountState, error) {
	if in.peek {
		return d.invitus.PeekFirstDiscount(ctx, DiscountProductID, in.payer, code)
	}
	return d.invitus.ReadFirstDiscountTx(ctx, tx, DiscountProductID, in.payer, code)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// recheck re-decides, with Paymentus, the discount want quoted before the
// transaction on the facts re-read in it (fresh): the payer's first purchase
// (D3), the channel's live claim (D4) and the candidates still usable (D1,
// D2). Any other result is a changed quote.
func recheck(want showpurchase.FirstDiscount, fresh *discountPlan) error {
	quoted := p.FirstDiscountDecision{ListMinor: int64(want.ListCents), PaidMinor: int64(want.PaidCents), Units: fresh.request.Units}
	if want.Applies() {
		quoted.Candidate = p.FirstDiscountCandidate{Kind: p.FirstDiscountKind(want.Kind), CodeID: want.CodeID, AmountOff: int64(want.DiscountCents)}
		for _, c := range fresh.request.Candidates {
			if c.Kind == quoted.Kind && c.CodeID == quoted.CodeID {
				quoted.ReferrerID = c.ReferrerID // the invite names it; a quote does not carry it
			}
		}
	}
	_, err := p.RecheckFirstPurchaseDiscount(p.FirstDiscountQnAStageRule(), quoted, fresh.request)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, p.ErrFirstDiscountQuoteChanged):
		return fmt.Errorf("%w: %v", showpurchase.ErrPurchaseQuoteChanged, err)
	}
	return fmt.Errorf("%w: %v", ErrBadRequest, err)
}

// holdUntil is when a claim reserved now for plan expires: hold from now,
// no later than a voucher's expiry. UTC, at Firestore's microseconds.
func (d *FirstDiscountDesk) holdUntil(plan *discountPlan, hold time.Duration) time.Time {
	return capped(plan, d.now().Add(hold))
}

// capped is at, no later than plan's voucher's expiry. UTC, at Firestore's
// microseconds.
func capped(plan *discountPlan, at time.Time) time.Time {
	if plan != nil && plan.state != nil {
		if inv := plan.state.Invite; inv != nil && !inv.Expires.IsZero() && at.After(inv.DiscountEnd()) {
			at = inv.DiscountEnd() // a voucher holds no longer than it is valid
		}
	}
	return at.UTC().Truncate(time.Microsecond)
}

// reserveTx writes plan's reserved claim on the payer (D3), the voucher or
// code claim (D1, D2c) and the channel (D4). It only writes. The claim is
// built once per charge: a held claim is reused, and otherwise *memo (kept
// across the transaction's retries) so a retry carries it byte-identical.
func (d *FirstDiscountDesk) reserveTx(ctx context.Context, tx dal.ReadwriteTransaction, plan *discountPlan, rail, chargeRef string, expiresAt time.Time, memo **dbo4invitus.DiscountClaim) error {
	if plan == nil || !plan.discount.Applies() {
		return nil
	}
	var claim dbo4invitus.DiscountClaim
	switch m := *memo; {
	case plan.held != nil:
		claim = *plan.held
		*memo = &claim
	case m != nil && m.ChargeRef == chargeRef && m.CodeID == plan.discount.CodeID:
		claim = *m
	default:
		claim = dbo4invitus.DiscountClaim{
			Kind: plan.discount.Kind, CodeID: plan.discount.CodeID, ReferrerUserID: plan.state.ReferrerUserID(), PayerUserID: plan.in.payer,
			Channel: dbo4invitus.DiscountChannel{Platform: plan.in.channel.Platform, ChannelID: plan.in.channel.ID}, SpaceID: plan.in.spaceID,
			AmountOffMinor: int64(plan.discount.DiscountCents), ListMinor: int64(plan.discount.ListCents), PaidMinor: int64(plan.discount.PaidCents),
			Units: plan.in.units, Rail: rail, ChargeRef: chargeRef, Status: dbo4invitus.DiscountClaimReserved, ReservedAt: d.now(), ExpiresAt: expiresAt.UTC().Truncate(time.Microsecond),
		}
		*memo = &claim
	}
	if claim.Channel != (dbo4invitus.DiscountChannel{Platform: plan.in.channel.Platform, ChannelID: plan.in.channel.ID}) {
		// The held claim names another channel than the one read now (the
		// Space's linked channel changed): it can not be held for this one.
		return fmt.Errorf("%w: the claim's channel is not the checkout's", showpurchase.ErrPurchaseQuoteChanged)
	}
	if err := d.invitus.ReserveFirstDiscount(ctx, tx, plan.state, claim); err != nil {
		if isRefusal(err) || errors.Is(err, discount4invitus.ErrClaimReleased) {
			// lost to a concurrent claim, or this charge's claim was released:
			// it is never armed again
			return fmt.Errorf("%w: %v", showpurchase.ErrPurchaseQuoteChanged, err)
		}
		return err
	}
	if plan.channelHeld {
		return nil
	}
	return d.channels.WriteChannelFirstDiscountTx(ctx, tx, claim.Channel.Platform, claim.Channel.ChannelID, DiscountProductID, claim)
}

// afterCommit enqueues the code count of plan's discount; call it after the
// transaction that reserved it committed.
func (d *FirstDiscountDesk) afterCommit(ctx context.Context, plan *discountPlan) {
	if plan != nil && plan.state != nil {
		d.invitus.EnqueueCodeCount(ctx, plan.state)
	}
}

// FirstPurchaseStep is a settlement's discount work, prepared (read) in the
// settlement's transaction: Write runs in it after the other writes, and
// AfterCommit once it committed. A nil step does nothing.
type FirstPurchaseStep struct {
	write func(context.Context, dal.ReadwriteTransaction) error
	state *discount4invitus.FirstDiscountState
	desk  *FirstDiscountDesk
}

// Write runs the step's writes in the settlement's transaction.
func (s *FirstPurchaseStep) Write(ctx context.Context, tx dal.ReadwriteTransaction) error {
	if s == nil {
		return nil
	}
	return s.write(ctx, tx)
}

// AfterCommit enqueues the code count the step's writes made due.
func (s *FirstPurchaseStep) AfterCommit(ctx context.Context) {
	if s != nil && s.desk != nil {
		s.desk.invitus.EnqueueCodeCount(ctx, s.state)
	}
}

// FirstPurchaseRecorder records a payer's first purchase (D3): Invitus's
// *discount4invitus.Service, bound whatever the discount key's state.
type FirstPurchaseRecorder interface {
	ReadFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, productID, payerUserID, codeID string) (*discount4invitus.FirstDiscountState, error)
	MarkFirstPurchase(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, at time.Time) error
}

var _ FirstPurchaseRecorder = (*discount4invitus.Service)(nil)

// FirstPurchaseMarker records first purchases while discounts are off (no
// desk): an eligible non-demo paid settlement still sets firstPurchaseAt,
// so a purchase made then counts once discounts are switched on.
type FirstPurchaseMarker struct{ recorder FirstPurchaseRecorder }

// NewFirstPurchaseMarker returns the marker, nil without a recorder (a nil
// pointer included).
func NewFirstPurchaseMarker(recorder FirstPurchaseRecorder) *FirstPurchaseMarker {
	if unbound(recorder) {
		return nil
	}
	return &FirstPurchaseMarker{recorder: recorder}
}

// PrepareFirstPurchaseTx prepares marking the payer's first purchase at
// `at` (purchase4qnastage.FirstPurchases). With discounts off nothing is
// consumed; a charge that still names a discount is logged. It reads now,
// in tx, before any write.
func (m *FirstPurchaseMarker) PrepareFirstPurchaseTx(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode, chargeRef string, at time.Time) (*FirstPurchaseStep, error) {
	if m == nil || payer == "" {
		return nil, nil
	}
	st, err := m.recorder.ReadFirstDiscountTx(ctx, tx, DiscountProductID, payer, "")
	if err != nil {
		return nil, err
	}
	at = at.UTC().Truncate(time.Microsecond)
	return &FirstPurchaseStep{state: st, write: func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if discountCode != "" {
			incident(ctx, "charge %s was paid with discount %s while discounts are off; settled without consuming it, its voucher or code and channel left reserved until their holds lapse (do not turn discounts off once live)", chargeRef, discountCode)
		}
		return m.recorder.MarkFirstPurchase(ctx, tx, st, at)
	}}, nil
}

// prepareFirstPurchaseTx is the desk's settlement step, or the marker's
// while discounts are off.
func (f *Facade) prepareFirstPurchaseTx(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode, chargeRef string, at time.Time) (*FirstPurchaseStep, error) {
	if f.discounts != nil {
		return f.discounts.PrepareFirstPurchaseTx(ctx, tx, payer, discountCode, chargeRef, at)
	}
	return f.firstPurchases.PrepareFirstPurchaseTx(ctx, tx, payer, discountCode, chargeRef, at)
}

// heldClaim reads chargeRef's claim of discountCode on the payer and its
// channel's copy. It only reads.
func (d *FirstDiscountDesk) heldClaim(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode, chargeRef string) (st *discount4invitus.FirstDiscountState, claim *dbo4invitus.DiscountClaim, channel *ChannelDiscountClaim, err error) {
	if st, err = d.invitus.ReadFirstDiscountTx(ctx, tx, DiscountProductID, payer, discountCode); err != nil {
		return nil, nil, nil, err
	}
	in := discountInput{chargeRef: chargeRef}
	if discountCode == "" || !in.ours(st.User.DiscountClaim) || st.User.DiscountClaim.CodeID != discountCode {
		return st, nil, nil, nil
	}
	held := *st.User.DiscountClaim
	c, _, err := d.channels.ReadChannelFirstDiscountTx(ctx, tx, held.Channel.Platform, held.Channel.ChannelID, DiscountProductID)
	if err != nil {
		return nil, nil, nil, err
	}
	if in.ours(c) {
		channel = c
	}
	return st, &held, channel, nil
}

// channelStatus writes the channel's reserved copy of the claim released;
// a consumed one is never released.
func (d *FirstDiscountDesk) channelStatus(ctx context.Context, tx dal.ReadwriteTransaction, c *ChannelDiscountClaim, status string, at time.Time) error {
	if c == nil || c.Status != dbo4invitus.DiscountClaimReserved {
		return nil
	}
	next := *c
	next.Status, next.ReleasedAt = status, &at
	return d.channels.WriteChannelFirstDiscountTx(ctx, tx, next.Channel.Platform, next.Channel.ChannelID, DiscountProductID, next)
}

// ReleaseSkew is showpurchase.ReleaseSkew: a checkout stops being payable
// that long before its claim stops being live, and a hold-expired release
// waits that long past it.
const ReleaseSkew = showpurchase.ReleaseSkew

// ErrReleaseUnproven refuses releasing a claim without proof that its
// checkout can never be paid (showpurchase.ReleaseProof): a claim is never
// released while a provider checkout for it may still be paid.
var ErrReleaseUnproven = fmt.Errorf("%w: a discount claim is released only on proof its checkout can not be paid", showpurchase.ErrPurchaseQuoteChanged)

// chargeClaim is chargeRef's claim of discountCode on the payer (D3), in
// any status, released included; nil for none.
func chargeClaim(st *discount4invitus.FirstDiscountState, discountCode, chargeRef string) *dbo4invitus.DiscountClaim {
	c := st.User.DiscountClaim
	if c == nil || discountCode == "" || chargeRef == "" || c.ChargeRef != chargeRef || c.CodeID != discountCode {
		return nil
	}
	return c
}

// readPayerTx reads the payer's discount state for discountCode in tx. When
// Invitus refuses a presented code (its invite can not be read), it reads
// the payer's record alone, which still names the claim and its channel,
// and answers the refusal.
func (d *FirstDiscountDesk) readPayerTx(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode string) (st *discount4invitus.FirstDiscountState, refusal, err error) {
	st, err = d.invitus.ReadFirstDiscountTx(ctx, tx, DiscountProductID, payer, discountCode)
	if discountCode != "" && isRefusal(err) {
		refusal = err
		st, err = d.invitus.ReadFirstDiscountTx(ctx, tx, DiscountProductID, payer, "")
	}
	if err != nil {
		return nil, nil, err
	}
	return st, refusal, nil
}

// incident logs a discount incident: a verified payment settled although
// its discount could not be consumed as reserved. A seam for tests.
var incident = func(ctx context.Context, format string, args ...any) {
	logus.Errorf(ctx, "qnastage: discount incident: "+format, args...)
}

// isRefusal is an Invitus refusal of the discount (Check's, or a claim that
// does not match), not a storage failure.
func isRefusal(err error) bool {
	return errors.Is(err, facade.ErrForbidden) || errors.Is(err, facade.ErrBadRequest)
}

// PrepareFirstPurchaseTx prepares a verified settlement of an eligible,
// non-demo creator purchase: it consumes chargeRef's claim of discountCode
// (when it has one) on the payer, the voucher or code and the channel, and
// marks the payer's first purchase at `at`. A verified payment always leaves
// its discount consumed, a claim released before a late payment included.
// Where another charge took the voucher, code or channel meanwhile, or the
// invite can not be read, the payment still settles and the incident is
// logged; the channel's discount is consumed whenever it is free or ours.
// It reads now, in tx, before any write; nil desk prepares nothing.
func (d *FirstDiscountDesk) PrepareFirstPurchaseTx(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode, chargeRef string, at time.Time) (*FirstPurchaseStep, error) {
	if d == nil || payer == "" {
		return nil, nil
	}
	st, refusal, err := d.readPayerTx(ctx, tx, payer, discountCode)
	if err != nil {
		return nil, err
	}
	// The payer's record names the charge's claim (and its channel) even
	// when the voucher or code can not be read.
	claim := chargeClaim(st, discountCode, chargeRef)
	var channel *ChannelDiscountClaim
	if claim != nil {
		if channel, _, err = d.channels.ReadChannelFirstDiscountTx(ctx, tx, claim.Channel.Platform, claim.Channel.ChannelID, DiscountProductID); err != nil {
			return nil, err
		}
	}
	now, at := d.now(), at.UTC().Truncate(time.Microsecond)
	return &FirstPurchaseStep{desk: d, state: st, write: func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		channelOutcome := "not touched: the payer holds no claim of it"
		if claim != nil {
			if refusal == nil { // Invitus consumes only a discount it can read
				if err := d.consumeTx(ctx, tx, st, *claim, at); err != nil {
					return err
				}
			}
			var err error
			if channelOutcome, err = d.consumeChannelTx(ctx, tx, *claim, channel, at, now); err != nil {
				return err
			}
		}
		switch {
		case refusal != nil:
			incident(ctx, "charge %s was paid with discount %s, whose invite can not be read (%v); settled, the voucher or code left as it is, the channel's discount %s", chargeRef, discountCode, refusal, channelOutcome)
		case claim == nil && discountCode != "":
			incident(ctx, "charge %s was paid with discount %s, but its payer %s holds no claim of it; settled without consuming it", chargeRef, discountCode, payer)
		}
		return d.invitus.MarkFirstPurchase(ctx, tx, st, at)
	}}, nil
}

// consumeTx consumes the payer's claim and the voucher's or code's. Invitus
// consumes this charge's claim whether reserved, past its hold or released.
// When another claim holds a copy (ErrClaimNotFound, ErrDiscountClaimTaken,
// ErrClaimConsumed), the incident is logged and the payment settles
// regardless. The discount's creator then becomes the buyer's referrer, if
// none is fixed yet (packs and single shows alike; idempotent on replay).
//
// Known gap (founder-confirmed): a payment after its claim was released or
// taken is impossible by construction (a claim is released only on proof
// its checkout can not be paid, and the discounted checkout stops being
// payable ReleaseSkew before the claim's hold ends); should one still arrive
// after another charge took the voucher, code or channel, it settles with
// the incident logged and nothing else.
func (d *FirstDiscountDesk) consumeTx(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error {
	err := d.invitus.ConsumeFirstDiscount(ctx, tx, st, claim, at)
	if errors.Is(err, discount4invitus.ErrClaimNotFound) || errors.Is(err, discount4invitus.ErrDiscountClaimTaken) || errors.Is(err, discount4invitus.ErrClaimConsumed) || isRefusal(err) {
		incident(ctx, "charge %s was paid, but another claim holds %s (%v); settled without consuming it", claim.ChargeRef, claim.CodeID, err)
		return nil
	}
	if err != nil {
		return err
	}
	if err = d.invitus.FixReferrerFromDiscount(ctx, tx, st, claim, at); err != nil && isRefusal(err) {
		incident(ctx, "charge %s consumed %s, but its referrer was not fixed (%v)", claim.ChargeRef, claim.CodeID, err)
		return nil
	}
	return err
}

// consumeChannelTx leaves the channel's discount (D4) consumed by this
// charge: its own copy is consumed, or a free one re-asserted as consumed.
// A live claim of another charge is left alone and logged as an incident.
// It answers what it did, for an incident report.
func (d *FirstDiscountDesk) consumeChannelTx(ctx context.Context, tx dal.ReadwriteTransaction, claim dbo4invitus.DiscountClaim, channel *ChannelDiscountClaim, at, now time.Time) (string, error) {
	mine := channel != nil && channel.ChargeRef == claim.ChargeRef && channel.CodeID == claim.CodeID
	switch {
	case mine && channel.Status == dbo4invitus.DiscountClaimConsumed:
		return "already consumed", nil
	case !mine && channel.IsLive(now):
		incident(ctx, "charge %s was paid, but channel %s/%s holds charge %s's discount; settled, the channel left as it is", claim.ChargeRef, claim.Channel.Platform, claim.Channel.ChannelID, channel.ChargeRef)
		return "not touched: another charge holds it", nil
	}
	next, outcome := claim, "re-asserted as consumed"
	if mine {
		next, outcome = *channel, "consumed"
	}
	next.Status, next.ConsumedAt, next.ReleasedAt = dbo4invitus.DiscountClaimConsumed, &at, nil
	return outcome, d.channels.WriteChannelFirstDiscountTx(ctx, tx, next.Channel.Platform, next.Channel.ChannelID, DiscountProductID, next)
}

// PrepareReleaseTx prepares releasing chargeRef's reserved claim of
// discountCode, on proof that its checkout can never be paid; there is no
// other release. ReleaseHoldExpired is checked here: the claim must no
// longer be live. It reads now, in tx, before any write; with no held claim,
// or a paid one, it prepares nothing.
func (d *FirstDiscountDesk) PrepareReleaseTx(ctx context.Context, tx dal.ReadwriteTransaction, proof showpurchase.ReleaseProof, payer, discountCode, chargeRef string) (*FirstPurchaseStep, error) {
	if d == nil || discountCode == "" || payer == "" {
		return nil, nil
	}
	if !proof.Valid() {
		return nil, ErrReleaseUnproven
	}
	st, claim, channel, err := d.heldClaim(ctx, tx, payer, discountCode, chargeRef)
	if err != nil || claim == nil || claim.Status == dbo4invitus.DiscountClaimConsumed {
		return nil, err // nothing held, or paid: a paid claim is never released
	}
	at := d.now()
	if proof == showpurchase.ReleaseHoldExpired && claim.ExpiresAt.Add(ReleaseSkew).After(at) {
		return nil, ErrReleaseUnproven // still held, or just ended: its checkout may be paid
	}
	return &FirstPurchaseStep{desk: d, state: st, write: func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := d.invitus.ReleaseFirstDiscount(ctx, tx, st, *claim, at); err != nil {
			return err
		}
		return d.channelStatus(ctx, tx, channel, dbo4invitus.DiscountClaimReleased, at)
	}}, nil
}

// chargeHeld reports whether in.chargeRef still holds a live reserved claim
// of code on the payer: read for a quote (peek) or in the transaction.
func (d *FirstDiscountDesk) chargeHeld(ctx context.Context, tx dal.ReadwriteTransaction, in discountInput, code string) (bool, error) {
	st, err := d.readInvitus(ctx, tx, in, code)
	if err != nil {
		return false, err
	}
	c := chargeClaim(st, code, in.chargeRef)
	return in.holds(c, d.now()), nil
}

// paidChannel is the channel chargeRef's claim of discountCode names on
// the payer (D3), reserved or consumed; false when the payer holds none for
// it (released, replaced or never made). It only reads.
func (d *FirstDiscountDesk) paidChannel(ctx context.Context, tx dal.ReadwriteTransaction, payer, discountCode, chargeRef string) (dbo4invitus.DiscountChannel, bool, error) {
	if d == nil {
		return dbo4invitus.DiscountChannel{}, false, ErrDiscountsUnavailable
	}
	st, _, err := d.readPayerTx(ctx, tx, payer, discountCode) // a refused invite still names its channel
	if err != nil {
		return dbo4invitus.DiscountChannel{}, false, err
	}
	c := st.User.DiscountClaim
	if !(discountInput{chargeRef: chargeRef}).ours(c) || c.CodeID != discountCode {
		return dbo4invitus.DiscountChannel{}, false, nil
	}
	return c.Channel, true, nil
}

// ErrDiscountedChannel refuses streaming a discounted show anywhere but on
// the channel its first-purchase discount was claimed for.
var ErrDiscountedChannel = fmt.Errorf("%w: a discounted show streams only on the channel it was paid for", ErrBadRequest)

// paidChannelGate keeps a show whose charge took a first-purchase discount
// on the channel the discount was claimed for (one discount per paid
// channel; founder: "Confirm (Recommended)"). Every destination must be a
// saved destination of that channel: a pasted stream key (landscape, second
// or vertical) is refused, even beside the named channel, since it can
// point anywhere. Going live without a stream is allowed. asked is the
// go-live as the host sent it, before saved destinations are resolved. It
// only reads.
func (f *Facade) paidChannelGate(ctx context.Context, tx dal.ReadwriteTransaction, s *dbo4qnastage.ShowDbo, asked VideoStartRequest) error {
	pasted := asked.Target != nil || asked.SecondTarget != nil || asked.VerticalTarget != nil
	if s.Charge == nil || s.Charge.DiscountCode == "" || !pasted && len(asked.DestinationIDs) == 0 {
		return nil // undiscounted, or no stream
	}
	if pasted {
		return ErrDiscountedChannel
	}
	if s.Terms == nil {
		return ErrInvalidState
	}
	ch, found, err := f.discounts.paidChannel(ctx, tx, s.Terms.By, s.Charge.DiscountCode, s.Charge.ID)
	if err != nil || !found {
		return err // no claim names a channel (released before a late payment)
	}
	if asked.Channel == nil || asked.Channel.Platform != ch.Platform || asked.Channel.ChannelID != ch.ChannelID {
		return ErrDiscountedChannel
	}
	return nil
}

func packInput(req showpurchase.PackDiscountRequest, peek bool) discountInput {
	return discountInput{payer: req.Scope.PayerUserID, spaceID: req.Scope.SpaceID, channel: req.Channel, codes: req.Codes,
		listCents: req.Offer.PaidCents, units: req.Offer.Units, chargeRef: req.OrderID, peek: peek, minHold: showpurchase.PackDiscountHold}
}

// QuotePackDiscount decides a one-off pack's discount (showpurchase.PackDiscounts).
func (d *FirstDiscountDesk) QuotePackDiscount(ctx context.Context, req showpurchase.PackDiscountRequest) (out showpurchase.FirstDiscount, err error) {
	if d == nil || req.Offer.Recurring() {
		return out, ErrDiscountsUnavailable
	}
	if req.Codes, err = presentedCodes(req.Codes); err != nil {
		return out, showpurchase.ErrInvalid
	}
	err = d.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := d.decideTx(ctx, tx, packInput(req, true))
		if err == nil {
			out = plan.discount
		}
		return err
	})
	return out, err
}

// ReservePackDiscount re-reads, rechecks and reserves want for the pack
// order req.OrderID, in one transaction (showpurchase.PackDiscounts).
func (d *FirstDiscountDesk) ReservePackDiscount(ctx context.Context, req showpurchase.PackDiscountRequest, want showpurchase.FirstDiscount) (time.Time, error) {
	if d == nil || req.OrderID == "" || req.Offer.Recurring() {
		return time.Time{}, ErrDiscountsUnavailable
	}
	var err error
	if req.Codes, err = presentedCodes(req.Codes); err != nil {
		return time.Time{}, showpurchase.ErrInvalid
	}
	var plan *discountPlan
	var claim *dbo4invitus.DiscountClaim // built once, reused on retries
	err = d.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		if plan, err = d.decideTx(ctx, tx, packInput(req, false)); err != nil {
			return err
		}
		if err = recheck(want, plan); err != nil {
			return err
		}
		// Held from now for the order's session, no later than the voucher.
		return d.reserveTx(ctx, tx, plan, dbo4invitus.DiscountRailHosted, req.OrderID, capped(plan, req.ExpiresAt), &claim)
	})
	if err != nil {
		return time.Time{}, err
	}
	if claim == nil {
		return time.Time{}, showpurchase.ErrPurchaseQuoteChanged // want takes nothing off: nothing to hold
	}
	d.afterCommit(ctx, plan)
	return claim.ExpiresAt, nil // the held claim's, reused or new
}

// HeldPackDiscountUntil reads the pack order's claim of its discount: its
// expiry, and false when the payer holds none for the order (showpurchase.PackDiscounts).
func (d *FirstDiscountDesk) HeldPackDiscountUntil(ctx context.Context, order showpurchase.Order) (time.Time, bool, error) {
	if d == nil {
		return time.Time{}, false, ErrDiscountsUnavailable
	}
	st, err := d.invitus.PeekFirstDiscount(ctx, DiscountProductID, order.Scope.PayerUserID, order.DiscountCode)
	if err != nil {
		return time.Time{}, false, err
	}
	c := st.User.DiscountClaim
	if !(discountInput{chargeRef: order.ID}).ours(c) || c.CodeID != order.DiscountCode {
		return time.Time{}, false, nil
	}
	return c.ExpiresAt, true, nil
}

// ReleasePackDiscount releases a pack order's claim on proof it can never
// be paid: its admission failed with the order proven absent, or its hosted
// checkout expired unpaid (showpurchase.PackDiscounts).
func (d *FirstDiscountDesk) ReleasePackDiscount(ctx context.Context, order showpurchase.Order, proof showpurchase.ReleaseProof) error {
	if d == nil {
		return ErrDiscountsUnavailable
	}
	if proof != showpurchase.ReleaseUnadmitted && proof != showpurchase.ReleaseHostedExpired {
		return ErrReleaseUnproven
	}
	var step *FirstPurchaseStep
	err := d.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		if step, err = d.PrepareReleaseTx(ctx, tx, proof, order.Scope.PayerUserID, order.DiscountCode, order.ID); err != nil {
			return err
		}
		return step.Write(ctx, tx)
	})
	if err == nil {
		step.AfterCommit(ctx)
	}
	return err
}

// The Studio routes: the signed-in creator's voucher of this month and codes.

func (f *Facade) discountCaller(caller Caller) error {
	if f.discounts == nil {
		return ErrDiscountsUnavailable
	}
	if caller.UserID == "" {
		return ErrUnauthenticated
	}
	return nil
}

// remoteOf is the creating client of a new voucher or code, as Invitus
// records it (the HTTP layer's apicore.GetRemoteClientInfo).
func remoteOf(remote dbmodels.RemoteClientInfo) func() dbmodels.RemoteClientInfo {
	return func() dbmodels.RemoteClientInfo { return remote }
}

// discountError maps an Invitus refusal to QnAStage's.
func discountError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, discount4invitus.ErrDiscountNotFound), errors.Is(err, discount4invitus.ErrWrongTargetType), errors.Is(err, discount4invitus.ErrNotDiscountOwner):
		return ErrDiscountNotFound
	case errors.Is(err, discount4invitus.ErrDiscountInUse):
		return ErrDiscountInUse
	case errors.Is(err, facade.ErrUnauthenticated):
		return ErrUnauthenticated
	}
	return err
}

// ListDiscounts is the caller's voucher of this UTC month and codes.
func (f *Facade) ListDiscounts(ctx context.Context, caller Caller) (discount4invitus.QnAStageDiscounts, error) {
	if err := f.discountCaller(caller); err != nil {
		return discount4invitus.QnAStageDiscounts{}, err
	}
	out, err := f.discounts.invitus.ListQnAStageDiscounts(ctx, caller.UserID)
	return out, discountError(err)
}

// CreateVoucher mints the caller's €15 voucher of this UTC month (replaying
// it when it exists) and returns its state.
func (f *Facade) CreateVoucher(ctx context.Context, caller Caller, remote dbmodels.RemoteClientInfo) (discount4invitus.VoucherSummary, error) {
	if err := f.discountCaller(caller); err != nil {
		return discount4invitus.VoucherSummary{}, err
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus voucher/code invite (founder-approved storage r3 D1/D2; definition: sneat-co/sneat-datatug#28)
	if _, err := f.discounts.invitus.MintVoucher(facade.NewContextWithUserID(ctx, caller.UserID), DiscountProductID, remoteOf(remote)); err != nil {
		return discount4invitus.VoucherSummary{}, discountError(err)
	}
	out, err := f.discounts.invitus.ListQnAStageDiscounts(ctx, caller.UserID)
	return out.Voucher, discountError(err)
}

// CreateDiscountCode creates a new €10 give-away code tagged source
// ([a-z0-9_-]{1,32}, for tracking only).
func (f *Facade) CreateDiscountCode(ctx context.Context, caller Caller, source string, remote dbmodels.RemoteClientInfo) (discount4invitus.DiscountCodeSummary, error) {
	if err := f.discountCaller(caller); err != nil {
		return discount4invitus.DiscountCodeSummary{}, err
	}
	if !dbo4invitus.DiscountSourcePattern.MatchString(source) {
		return discount4invitus.DiscountCodeSummary{}, ErrBadRequest
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus voucher/code invite (founder-approved storage r3 D1/D2; definition: sneat-co/sneat-datatug#28)
	entry, err := f.discounts.invitus.CreateDiscountCode(facade.NewContextWithUserID(ctx, caller.UserID), DiscountProductID, source, remoteOf(remote))
	if err != nil {
		return discount4invitus.DiscountCodeSummary{}, discountError(err)
	}
	return discount4invitus.DiscountCodeSummary{ID: entry.ID, Source: source, Status: entry.Data.Status, CreatedAt: entry.Data.CreatedAt}, nil
}

// RevokeDiscount revokes the caller's voucher or code.
func (f *Facade) RevokeDiscount(ctx context.Context, caller Caller, id string) error {
	if err := f.discountCaller(caller); err != nil {
		return err
	}
	if !dbo4invitus.IsDiscountInviteID(id) {
		return ErrDiscountNotFound
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus voucher/code invite (founder-approved storage r3 D1/D2; definition: sneat-co/sneat-datatug#28)
	_, err := f.discounts.invitus.RevokeDiscount(facade.NewContextWithUserID(ctx, caller.UserID), DiscountProductID, id)
	return discountError(err)
}

// presentedCodes keeps the distinct, well-formed discount IDs, in order.
func presentedCodes(codes []string) ([]string, error) {
	if len(codes) > showpurchase.MaxDiscountCodes {
		return nil, ErrBadRequest
	}
	var out []string
	for _, c := range codes {
		if !dbo4invitus.IsDiscountInviteID(c) {
			return nil, ErrBadRequest
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}
