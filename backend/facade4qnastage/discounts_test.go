package facade4qnastage

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	p "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/discount4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
)

const discChannelID = "UCaaaaaaaaaaaaaaaaaaaaaa"

var testRemote = dbmodels.RemoteClientInfo{HostOrApp: "qnastage.test", RemoteAddr: "127.0.0.1"}

var errDiscountTest = errors.New("discount test failure")

// channelFake is the videostreaming channel fact (D4) in memory.
type channelFake struct {
	claims            map[string]ChannelDiscountClaim
	unlinked          bool
	readErr, writeErr error
	writes            int
}

func (c *channelFake) ReadChannelFirstDiscountTx(_ context.Context, _ dal.ReadSession, platform, channelID, productID string) (*ChannelDiscountClaim, bool, error) {
	if c.readErr != nil {
		return nil, false, c.readErr
	}
	if productID != DiscountProductID {
		return nil, false, errDiscountTest
	}
	claim, ok := c.claims[platform+"/"+channelID]
	if !ok {
		return nil, !c.unlinked, nil
	}
	return &claim, !c.unlinked, nil
}

func (c *channelFake) WriteChannelFirstDiscountTx(_ context.Context, _ dal.ReadwriteTransaction, platform, channelID, _ string, claim ChannelDiscountClaim) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	if err := claim.Validate(); err != nil {
		return err
	}
	c.writes++
	c.claims[platform+"/"+channelID] = claim
	return nil
}

// invitusSpy is the real Invitus discount service with injectable failures.
type invitusSpy struct {
	*discount4invitus.Service
	readErr, reserveErr, consumeErr, releaseErr, markErr, fixErr error
	mintErr, createErr, revokeErr, listErr                       error
	enqueued                                                     int
	// invalid is a code whose invite reads as invalid in a transaction.
	invalid string
}

func (s *invitusSpy) MintVoucher(ctx facade.ContextWithUser, productID string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	if s.mintErr != nil {
		return facade4invitus.InviteEntry{}, s.mintErr
	}
	return s.Service.MintVoucher(ctx, productID, remote)
}
func (s *invitusSpy) CreateDiscountCode(ctx facade.ContextWithUser, productID, source string, remote func() dbmodels.RemoteClientInfo) (facade4invitus.InviteEntry, error) {
	if s.createErr != nil {
		return facade4invitus.InviteEntry{}, s.createErr
	}
	return s.Service.CreateDiscountCode(ctx, productID, source, remote)
}
func (s *invitusSpy) RevokeDiscount(ctx facade.ContextWithUser, productID, id string) (facade4invitus.InviteEntry, error) {
	if s.revokeErr != nil {
		return facade4invitus.InviteEntry{}, s.revokeErr
	}
	return s.Service.RevokeDiscount(ctx, productID, id)
}
func (s *invitusSpy) ListQnAStageDiscounts(ctx context.Context, userID string) (discount4invitus.QnAStageDiscounts, error) {
	if s.listErr != nil {
		return discount4invitus.QnAStageDiscounts{}, s.listErr
	}
	return s.Service.ListQnAStageDiscounts(ctx, userID)
}
func (s *invitusSpy) ReadFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, productID, payer, codeID string) (*discount4invitus.FirstDiscountState, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	if codeID != "" && codeID == s.invalid {
		return nil, discount4invitus.ErrInvalidDiscountInvite
	}
	return s.Service.ReadFirstDiscountTx(ctx, tx, productID, payer, codeID)
}
func (s *invitusSpy) PeekFirstDiscount(ctx context.Context, productID, payer, codeID string) (*discount4invitus.FirstDiscountState, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.Service.PeekFirstDiscount(ctx, productID, payer, codeID)
}
func (s *invitusSpy) ReserveFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim) error {
	if s.reserveErr != nil {
		return s.reserveErr
	}
	return s.Service.ReserveFirstDiscount(ctx, tx, st, claim)
}
func (s *invitusSpy) ConsumeFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error {
	if s.consumeErr != nil {
		return s.consumeErr
	}
	return s.Service.ConsumeFirstDiscount(ctx, tx, st, claim, at)
}
func (s *invitusSpy) FixReferrerFromDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error {
	if s.fixErr != nil {
		return s.fixErr
	}
	return s.Service.FixReferrerFromDiscount(ctx, tx, st, claim, at)
}
func (s *invitusSpy) ReleaseFirstDiscount(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, claim dbo4invitus.DiscountClaim, at time.Time) error {
	if s.releaseErr != nil {
		return s.releaseErr
	}
	return s.Service.ReleaseFirstDiscount(ctx, tx, st, claim, at)
}
func (s *invitusSpy) MarkFirstPurchase(ctx context.Context, tx dal.ReadwriteTransaction, st *discount4invitus.FirstDiscountState, at time.Time) error {
	if s.markErr != nil {
		return s.markErr
	}
	return s.Service.MarkFirstPurchase(ctx, tx, st, at)
}
func (s *invitusSpy) EnqueueCodeCount(ctx context.Context, st *discount4invitus.FirstDiscountState) {
	s.enqueued++
	s.Service.EnqueueCodeCount(ctx, st)
}

type discountFixture struct {
	*paidShowFixture
	port *directPrepareStub
	req  OpenSingleShowCheckoutRequest
	inv  *invitusSpy
	ch   *channelFake
	ctx  context.Context
}

// newDiscountCheckout is a tier's single-show checkout on a linked channel
// with discounts on. Nothing is presented yet.
func newDiscountCheckout(t *testing.T, tier string) *discountFixture {
	t.Helper()
	v := newPaidPlan(t)
	port := &directPrepareStub{db: v.db, result: p.DirectChargeOpenResult{ChargeID: "dc_unit_original", State: "awaiting_payment", URL: "https://checkout.stripe.com/c/pay/cs_test_original"}}
	v.f.singleShowCheckout = &SingleShowCheckoutConfig{Preparation: port, TaxCode: "txcd_10000000", Terms: unitSingleTerms()}
	v.f.singleShowAudience = singleTierEvidence{tier: tier}
	req := OpenSingleShowCheckoutRequest{ShowRequest: testReq, Currency: "EUR", Terms: SingleShowConsent{Withdrawal: showpurchase.WithdrawalConsent{Accepted: true, Version: showpurchase.WithdrawalConsentVersion}, Accepted: true, Version: unitSingleTerms().Version, RefundTerms: unitSingleTerms().RefundTerms}}
	s := v.readShow()
	s.Channel.ChannelID = discChannelID
	v.setRecord(dal4qnastage.NewShowKey(v.show), s)
	svc, err := discount4invitus.NewService(discount4invitus.Config{IDKey: bytes.Repeat([]byte("k"), 32), Now: v.clock.now})
	require.NoError(t, err)
	x := &discountFixture{paidShowFixture: v, port: port, req: req, inv: &invitusSpy{Service: svc}, ch: &channelFake{claims: map[string]ChannelDiscountClaim{}},
		ctx: facade.WithSneatDB(t.Context(), v.db)}
	v.f.discounts = NewFirstDiscountDesk(v.db, x.inv, x.ch, v.f.clock)
	return x
}

func (x *discountFixture) as(user string) facade.ContextWithUser {
	return facade.NewContextWithUserID(x.ctx, user)
}

func (x *discountFixture) voucher(t *testing.T, inviter string) string {
	t.Helper()
	entry, err := x.inv.Service.MintVoucher(x.as(inviter), DiscountProductID, remoteOf(testRemote))
	require.NoError(t, err)
	return entry.ID
}

func (x *discountFixture) code(t *testing.T, creator string) string {
	t.Helper()
	entry, err := x.inv.Service.CreateDiscountCode(x.as(creator), DiscountProductID, "youtube", remoteOf(testRemote))
	require.NoError(t, err)
	return entry.ID
}

// quote is the quote for the presented codes, ready to open.
func (x *discountFixture) quote(t *testing.T, codes ...string) (SingleShowCheckoutQuote, OpenSingleShowCheckoutRequest) {
	t.Helper()
	q, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", codes)
	require.NoError(t, err)
	req := x.req
	req.Tier, req.PriceCents, req.QuoteRevision, req.Channel, req.DiscountCodes = q.Tier, q.PriceCents, q.QuoteRevision, q.Channel, codes
	return q, req
}

func (x *discountFixture) state(t *testing.T, user, code string) *discount4invitus.FirstDiscountState {
	t.Helper()
	var st *discount4invitus.FirstDiscountState
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var err error
		st, err = x.inv.Service.ReadFirstDiscountTx(ctx, tx, DiscountProductID, user, code)
		return err
	}))
	return st
}

func (x *discountFixture) channelClaim() ChannelDiscountClaim {
	return x.ch.claims["youtube/"+discChannelID]
}

func (x *discountFixture) payment(amount int64) SingleShowPayment {
	return SingleShowPayment{ChargeID: "dc_unit_original", EventID: "dc_unit_original:1", Consumer: SingleShowChargeConsumer, Mode: "test", SpaceID: string(x.show.SpaceID),
		ProductKey: "show:" + string(x.show.SpaceID) + ":" + x.show.ShowID + ":pay", Currency: "EUR", Seq: 1, AmountMinor: amount}
}

func TestDiscountedSingleShowCheckoutReservesPaysAndConsumes(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	code := x.code(t, "uAnn")
	q, req := x.quote(t, code, code) // a repeated ID counts once
	require.Equal(t, &showpurchase.FirstDiscount{Kind: "code", CodeID: code, ListCents: 1900, DiscountCents: 1000, PaidCents: 900}, q.Discount)
	plain, err := x.f.QuoteSingleShowCheckout(x.ctx, organiser, testReq, "")
	require.NoError(t, err)
	require.NotEqual(t, plain.QuoteRevision, q.QuoteRevision)
	require.Nil(t, plain.Discount)

	out, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, x.port.result.URL, out.URL)
	s := x.readShow()
	require.Equal(t, &dbo4qnastage.ShowCharge{ID: "dc_unit_original", State: "checkout", DiscountCents: 1000, DiscountCode: code}, s.Charge)
	require.Equal(t, int64(900), s.PaidMinor())
	original := x.port.prepared.Original.DirectChargeOpenRequest
	require.Equal(t, int64(900), original.Amount)
	until := x.clock.t.Add(SingleShowDiscountHold).UTC().Truncate(time.Microsecond)
	// The checkout stops being payable ReleaseSkew before the claim ends.
	require.Equal(t, &p.FirstPurchaseDiscount{Kind: "code", CodeID: code, ListMinor: 1900, AmountOffMinor: 1000, Units: 1, Until: until.Add(-ReleaseSkew)}, original.Discount)
	st := x.state(t, organiser.UserID, code)
	require.True(t, until.Equal(st.User.DiscountClaim.ExpiresAt))
	require.Equal(t, dbo4invitus.DiscountClaimReserved, st.User.DiscountClaim.Status)
	require.Equal(t, "uAnn", st.User.DiscountClaim.ReferrerUserID)
	require.Equal(t, dbo4invitus.DiscountRailDirect, st.User.DiscountClaim.Rail)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, st.CodeClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, x.channelClaim().Status)
	require.Equal(t, 1, x.ch.writes)
	require.Equal(t, 1, x.inv.enqueued)

	// A retried checkout holds the same claim again: nothing new is written.
	retry, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	require.Equal(t, out, retry)
	require.Equal(t, 1, x.ch.writes)

	// The paid amount is the stored charge's, never the list price.
	_, err = x.f.applyTestSingleShowPayment(x.ctx, x.payment(1900))
	require.ErrorIs(t, err, ErrInvalidState)
	got, err := x.f.applyTestSingleShowPayment(x.ctx, x.payment(900))
	require.NoError(t, err)
	require.Equal(t, "accepted", got.Answer)
	st = x.state(t, organiser.UserID, code)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.User.DiscountClaim.Status)
	require.NotNil(t, st.User.FirstPurchaseAt)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, st.CodeClaim.Status)
	require.Equal(t, dbo4invitus.DiscountClaimConsumed, x.channelClaim().Status)
	require.Equal(t, 3, x.inv.enqueued) // open, retried open, paid
	funding, err := (&Facade{singleShowLifecycle: &TestSingleShowLifecycle{Funding: fundingStub{}, SpaceID: x.show.SpaceID}, roomMemberAccess: x.f.roomMemberAccess, now: x.clock.now}).singleShowOriginal(x.show, x.readShow())
	require.NoError(t, err)
	require.Equal(t, int64(900), funding.Amount)
}

type fundingStub struct{ p.DirectChargeServiceFunding }

func TestDiscountedCheckoutVoucherWinsWhenTheKeepRuleAllows(t *testing.T) {
	x := newDiscountCheckout(t, "0")
	voucher, code := x.voucher(t, "uAnn"), x.code(t, "uCara")
	// At tier 0 (€19) €15 off leaves too little to keep: the code applies.
	q, _ := x.quote(t, voucher, code)
	require.Equal(t, "code", q.Discount.Kind)
	q, _ = x.quote(t, voucher)
	require.Equal(t, &showpurchase.FirstDiscount{ListCents: 1900, PaidCents: 1900, Reason: DiscountReasonNotAllowed}, q.Discount)
	x.f.singleShowAudience = singleTierEvidence{tier: "1"}
	q, req := x.quote(t, code, voucher)
	require.Equal(t, &showpurchase.FirstDiscount{Kind: "voucher", CodeID: voucher, ListCents: 2400, DiscountCents: 1500, PaidCents: 900}, q.Discount)
	ends := x.clock.t.Add(2 * time.Hour).Truncate(time.Second)
	x.editInvite(t, voucher, func(i *dbo4invitus.InviteDbo) { i.Expires = ends }) // the voucher ends before the session
	_, err := x.f.OpenSingleShowCheckout(x.ctx, organiser, req)
	require.NoError(t, err)
	st := x.state(t, organiser.UserID, voucher)
	require.Equal(t, dbo4invitus.DiscountClaimReserved, st.Invite.DiscountClaim.Status)
	require.True(t, ends.Add(time.Second).Equal(st.Invite.DiscountClaim.ExpiresAt)) // its DiscountEnd: Expires is its last usable second
	require.Equal(t, "uAnn", st.Invite.DiscountClaim.ReferrerUserID)                // the inviter is the referrer
	require.Equal(t, 1, x.inv.enqueued)                                             // Invitus enqueues nothing for a voucher
}

func TestDiscountedCheckoutReasons(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		setup        func(t *testing.T, x *discountFixture) []string
	}{
		{"handle only", DiscountReasonLinkChannel, func(t *testing.T, x *discountFixture) []string {
			s := x.readShow()
			s.Channel.ChannelID = ""
			x.setRecord(dal4qnastage.NewShowKey(x.show), s)
			return []string{x.code(t, "uAnn")}
		}},
		{"unlinked", DiscountReasonLinkChannel, func(t *testing.T, x *discountFixture) []string {
			x.ch.unlinked = true
			return []string{x.code(t, "uAnn")}
		}},
		{"unknown", DiscountReasonNotFound, func(t *testing.T, x *discountFixture) []string { return []string{"ABCDEFGH"} }},
		{"two codes", DiscountReasonOwnDiscount, func(t *testing.T, x *discountFixture) []string {
			return []string{x.code(t, organiser.UserID), x.code(t, organiser.UserID)}
		}},
		{"own", DiscountReasonOwnDiscount, func(t *testing.T, x *discountFixture) []string { return []string{x.code(t, organiser.UserID)} }},
		{"revoked", DiscountReasonRevoked, func(t *testing.T, x *discountFixture) []string {
			code := x.code(t, "uAnn")
			_, err := x.inv.Service.RevokeDiscount(x.as("uAnn"), DiscountProductID, code)
			require.NoError(t, err)
			return []string{code}
		}},
		{"expired", DiscountReasonExpired, func(t *testing.T, x *discountFixture) []string {
			v := x.voucher(t, "uAnn")
			x.editInvite(t, v, func(i *dbo4invitus.InviteDbo) { i.Expires = x.clock.t.Add(-time.Second) })
			return []string{v}
		}},
		// Another checkout's live hold is not a use: it may apply once that
		// hold ends.
		{"voucher held", DiscountReasonHeldElsewhere, func(t *testing.T, x *discountFixture) []string {
			v := x.voucher(t, "uAnn")
			x.holdFor(t, "uDan", v, "other_charge", "UCbbbbbbbbbbbbbbbbbbbbbb")
			return []string{v}
		}},
		{"voucher used", DiscountReasonVoucherUsed, func(t *testing.T, x *discountFixture) []string {
			v := x.voucher(t, "uAnn")
			x.holdFor(t, "uDan", v, "other_charge", "UCbbbbbbbbbbbbbbbbbbbbbb")
			x.consumeFor(t, "uDan", v, "other_charge")
			return []string{v}
		}},
		{"discount held", DiscountReasonHeldElsewhere, func(t *testing.T, x *discountFixture) []string {
			x.holdFor(t, organiser.UserID, x.code(t, "uCara"), "other_charge", "UCbbbbbbbbbbbbbbbbbbbbbb")
			return []string{x.code(t, "uAnn")}
		}},
		{"code held", DiscountReasonHeldElsewhere, func(t *testing.T, x *discountFixture) []string {
			code := x.code(t, "uCara")
			x.holdFor(t, organiser.UserID, code, "other_charge", "UCbbbbbbbbbbbbbbbbbbbbbb")
			return []string{code}
		}},
		{"purchased", DiscountReasonAlreadyPurchase, func(t *testing.T, x *discountFixture) []string {
			x.markFirst(t, organiser.UserID)
			return []string{x.code(t, "uAnn")}
		}},
		{"channel used", DiscountReasonChannelUsed, func(t *testing.T, x *discountFixture) []string {
			x.holdFor(t, "uDan", x.code(t, "uCara"), "other_charge", discChannelID)
			return []string{x.code(t, "uAnn")}
		}},
		{"tombstone", DiscountReasonChannelUsed, func(t *testing.T, x *discountFixture) []string {
			x.holdFor(t, "uDan", x.code(t, "uCara"), "other_charge", discChannelID)
			x.ch.unlinked = true // deleted, its live claim kept
			return []string{x.code(t, "uAnn")}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newDiscountCheckout(t, "0")
			codes := tc.setup(t, x)
			q, err := x.f.QuoteSingleShowCheckoutDiscounted(x.ctx, organiser, testReq, "", codes)
			require.NoError(t, err)
			require.Equal(t, &showpurchase.FirstDiscount{ListCents: 1900, PaidCents: 1900, Reason: tc.reason}, q.Discount)
		})
	}
}

func (x *discountFixture) editInvite(t *testing.T, id string, edit func(*dbo4invitus.InviteDbo)) {
	t.Helper()
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		entry := facade4invitus.NewMassInviteEntry(id)
		if err := tx.Get(ctx, entry.Record); err != nil {
			return err
		}
		edit(entry.Data)
		return tx.Set(ctx, entry.Record)
	}))
}

// holdFor reserves code for payer on another charge and channel.
func (x *discountFixture) holdFor(t *testing.T, payer, code, chargeRef, channelID string) {
	t.Helper()
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		plan, err := x.f.discounts.decideTx(ctx, tx, discountInput{payer: payer, spaceID: "space", channel: showpurchase.ChannelIdentity{Platform: "youtube", ID: channelID},
			codes: []string{code}, listCents: 2900, units: 1})
		if err != nil {
			return err
		}
		require.True(t, plan.discount.Applies(), plan.discount.Reason)
		var claim *dbo4invitus.DiscountClaim
		return x.f.discounts.reserveTx(ctx, tx, plan, dbo4invitus.DiscountRailDirect, chargeRef, x.clock.t.Add(time.Hour), &claim)
	}))
}

func (x *discountFixture) consumeFor(t *testing.T, payer, code, chargeRef string) {
	t.Helper()
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		step, err := x.f.discounts.PrepareFirstPurchaseTx(ctx, tx, payer, code, chargeRef, x.clock.t)
		if err != nil {
			return err
		}
		return step.Write(ctx, tx)
	}))
}

func (x *discountFixture) markFirst(t *testing.T, payer string) {
	t.Helper()
	require.NoError(t, x.db.RunReadwriteTransaction(x.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		st, err := x.inv.Service.ReadFirstDiscountTx(ctx, tx, DiscountProductID, payer, "")
		if err != nil {
			return err
		}
		return x.inv.Service.MarkFirstPurchase(ctx, tx, st, x.clock.t)
	}))
}
