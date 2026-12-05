package purchase4qnastage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	cp "github.com/sneat-co/paymentus/backend/contract4paymentus"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/sneat-co/sneat-core-modules/invitus/referral4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

type fakeReferrals struct {
	rec referral4invitus.Record
	err error
}

func (f fakeReferrals) ReadTx(context.Context, dal.ReadSession, string, string) (referral4invitus.Record, error) {
	return f.rec, f.err
}
func (fakeReferrals) WriteTx(context.Context, dal.ReadwriteTransaction, string, string, referral4invitus.Record) error {
	return nil
}

// fakeSpaces is the host's Personal Space resolver (PersonalSpaces).
type fakeSpaces struct {
	spaces map[string]string
	err    error
	calls  []string
}

func (f *fakeSpaces) Resolve(_ context.Context, uid string) (string, error) {
	f.calls = append(f.calls, uid)
	return f.spaces[uid], f.err
}

// partnerSpace is the referrer's Personal Space, never the show space.
const partnerSpace = "partnerpersonal"

func testSpaces() *fakeSpaces { return &fakeSpaces{spaces: map[string]string{"partner": partnerSpace}} }

var testIDKey = bytes.Repeat([]byte{7}, referral4invitus.MinIDKeyLength)

func testReferralConfig(store referral4invitus.Store) referral4invitus.Config {
	return referral4invitus.Config{IDKey: testIDKey, Products: []string{ReferralProductID}, Store: store}
}

func referrerCode(referrer string) string {
	return referral4invitus.InviteID(testIDKey, ReferralProductID, referrer)
}

// fixedReferrer is the creator's record: a server-dated winning code of partner.
func fixedReferrer(at time.Time) referral4invitus.Record {
	c := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: referrerCode("partner"), ReferrerID: "partner", At: at, RecordedAt: &at}
	return referral4invitus.Record{FixedAt: at.Add(time.Minute), Fixed: &c, Candidates: []referral4invitus.Candidate{c}}
}

type referralFixture struct {
	*paymentSetup
	src    *ReferralSource
	refs   *fakeReferrals
	spaces *fakeSpaces
	show   dal4qnastage.ShowRef
	row    dbo4qnastage.ShowDbo
	end    time.Time
}

func newReferralFixture(t *testing.T) *referralFixture {
	t.Helper()
	e := newPaymentSetup(t, "pack5")
	refs := &fakeReferrals{rec: fixedReferrer(e.lot.PaidAt.Add(-time.Hour))}
	spaces := testSpaces()
	src, err := e.ReferralSource(ReferralSourceConfig{Mode: "live", MerchantID: "acct_1", Referrals: testReferralConfig(refs), Spaces: spaces})
	require.NoError(t, err)
	end := e.lot.PaidAt.Add(time.Hour).Add(123 * time.Nanosecond)
	f := &referralFixture{paymentSetup: e, src: src, refs: refs, spaces: spaces, show: dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(e.lot.Scope.SpaceID), ShowID: "unit"}, end: end}
	f.row = dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, PurchaseID: e.lot.ID, EndedAt: &f.end}
	e.lot.Uses = []s.Use{{ShowID: "unit", Delivered: true}}
	e.save(t)
	f.saveShow(t)
	return f
}
func (f *referralFixture) saveShow(t *testing.T) {
	t.Helper()
	require.NoError(t, f.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(f.show), &f.row))
	}))
}

// resolve runs the claim's two steps as Paymentus does: the referrer's space
// is resolved first, outside any transaction, then the delivery in a read tx.
func (f *referralFixture) resolve(space, show string) (ev cp.ReferralEvidence, err error) {
	ctx, err := f.src.WithBeneficiarySpace(context.Background(), dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(space), ShowID: show})
	if err != nil {
		return ev, err
	}
	return f.resolveIn(ctx, space, show)
}

// resolveIn resolves the delivery in a read tx with whatever ctx carries.
func (f *referralFixture) resolveIn(ctx context.Context, space, show string) (ev cp.ReferralEvidence, err error) {
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		ev, err = f.src.ResolveDelivery(ctx, tx, space, show)
		return err
	})
	return
}
func (f *referralFixture) funding(ref cp.ReferralFundingRef) (fu cp.ReferralFunding, err error) {
	err = f.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		fu, err = f.src.ResolveFunding(ctx, tx, ref)
		return err
	})
	return
}
func (f *referralFixture) delivery() (cp.ReferralEvidence, error) {
	return f.resolve(string(f.show.SpaceID), f.show.ShowID)
}

func TestReferralSourceConfig(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	ok := ReferralSourceConfig{Mode: "test", MerchantID: "acct_1", Referrals: testReferralConfig(fakeReferrals{}), Spaces: testSpaces()}
	for _, bad := range []ReferralSourceConfig{{MerchantID: "acct_1", Referrals: testReferralConfig(fakeReferrals{}), Spaces: testSpaces()}, {Mode: "test", Referrals: testReferralConfig(fakeReferrals{}), Spaces: testSpaces()},
		{Mode: "test", MerchantID: "acct_1", Spaces: testSpaces()}, {Mode: "test", MerchantID: "acct_1", Referrals: testReferralConfig(fakeReferrals{})}} {
		_, err := e.ReferralSource(bad)
		require.ErrorIs(t, err, s.ErrInvalid)
	}
	_, err := (*Store)(nil).ReferralSource(ok)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = e.ReferralSource(ok)
	require.NoError(t, err)
}

func TestResolveDeliveryForADeliveredPackShow(t *testing.T) {
	f := newReferralFixture(t)
	ev, err := f.delivery()
	require.NoError(t, err)
	paid := int64(f.lot.AmountPaidCents())
	require.Equal(t, paid/5, ev.BaseMinor)
	require.Equal(t, "partner", ev.PayeeUID)
	require.Equal(t, partnerSpace, ev.BeneficiarySpaceID)
	require.Equal(t, "invitus:qnastage:payer", ev.AttributionID)
	require.Equal(t, referrerCode("partner"), ev.Association.CodeID)
	require.Equal(t, f.end.UTC().Truncate(time.Microsecond), ev.EarnedAt)
	require.Equal(t, cp.ReferralFunding{PaymentID: "pi_1", PaidMinor: paid, Currency: "EUR", Mode: "live", MerchantID: "acct_1", PayerUID: "payer", SourceOrderID: "order", InvoiceID: "in_1", PaidAt: f.lot.PaidAt}, ev.Funding)
	require.False(t, ev.Free || ev.Plan || ev.WalletFunded)
}

func TestResolveDeliveryRefusals(t *testing.T) {
	f := newReferralFixture(t)
	_, err := f.resolve("bad space!", "unit")
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = f.resolve(string(f.show.SpaceID), "bad id!")
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = f.resolve(string(f.show.SpaceID), "absent")
	require.Error(t, err)

	f.row.State = dbo4qnastage.ShowStateLive
	f.saveShow(t)
	_, err = f.delivery()
	require.ErrorIs(t, err, ErrNotDelivered)
	f.row.State = dbo4qnastage.ShowStateEnded

	// Q11 (backstage#852): a direct-charge single show makes no claim.
	f.row.PurchaseID = ""
	f.saveShow(t)
	_, err = f.delivery()
	require.ErrorIs(t, err, ErrDirectChargeUnreported)

	f.row.PurchaseID = "missing"
	f.saveShow(t)
	_, err = f.delivery()
	require.Error(t, err)

	f.row.PurchaseID = f.lot.ID
	f.saveShow(t)
	f.lot.Uses = []s.Use{{ShowID: "unit"}}
	f.save(t)
	_, err = f.delivery()
	require.ErrorIs(t, err, ErrNotDelivered)
}

func TestResolveDeliveryFreeAndNoCommissionShows(t *testing.T) {
	f := newReferralFixture(t)
	f.row.PurchaseID = GrantIDPrefix + "FREECODE"
	f.saveShow(t)
	ev, err := f.delivery()
	require.NoError(t, err)
	require.True(t, ev.Free)
	require.Zero(t, ev.BaseMinor)
	require.False(t, ev.EarnedAt.IsZero())

	f = newReferralFixture(t)
	f.refs.rec = referral4invitus.Record{}
	_, err = f.delivery()
	require.ErrorIs(t, err, ErrNoReferrer, "a paid show with no referrer is not Free")
	// An unowned code, an undated code and a self-referral give no payee either.
	for _, mutate := range []func(*referral4invitus.Record){
		func(r *referral4invitus.Record) { r.Fixed.Code = "mi_" + strings.Repeat("a", 32) },
		func(r *referral4invitus.Record) { r.Fixed.RecordedAt = nil },
		func(r *referral4invitus.Record) { r.Fixed.ReferrerID = "payer" },
	} {
		f.refs.rec = fixedReferrer(f.lot.PaidAt)
		mutate(&f.refs.rec)
		_, err = f.delivery()
		require.Error(t, err)
	}
	f.refs.rec = fixedReferrer(f.lot.PaidAt)
	f.refs.err = errors.New("read")
	_, err = f.delivery()
	require.ErrorContains(t, err, "read")
}

func TestResolveDeliveryPlansWalletAndBrokenUnits(t *testing.T) {
	m := newReferralFixture(t)
	weekly := newPaymentSetup(t, "weekly")
	weekly.lot.Uses = []s.Use{{ShowID: "unit", Delivered: true}}
	weekly.save(t)
	src, err := weekly.ReferralSource(ReferralSourceConfig{Mode: "live", MerchantID: "acct_1", Referrals: testReferralConfig(m.refs), Spaces: testSpaces()})
	require.NoError(t, err)
	w := &referralFixture{paymentSetup: weekly, src: src, show: m.show, row: m.row, end: m.end}
	w.row.PurchaseID = weekly.lot.ID
	w.saveShow(t)
	ev, err := w.delivery()
	require.NoError(t, err)
	require.True(t, ev.Plan)

	m.src.cfg.WalletFunded = func(p s.Purchase) bool { return p.ID == "in_1" }
	ev, err = m.delivery()
	require.NoError(t, err)
	require.True(t, ev.WalletFunded)
	m.src.cfg.WalletFunded = func(s.Purchase) bool { return false }
	_, err = m.delivery()
	require.NoError(t, err)

	m.lot.Offer.Units = 0
	m.save(t)
	_, err = m.delivery()
	require.Error(t, err) // an invalid stored purchase is never reported
}

func TestResolveDeliveryReadsTheFence(t *testing.T) {
	f := newReferralFixture(t)
	f.a.check = func(context.Context) error { return s.ErrFundingRestricted }
	ev, err := f.delivery()
	require.NoError(t, err)
	require.True(t, ev.Funding.Fenced)
	require.Nil(t, ev.Funding.FullReversal, "no reversal evidence is stored yet: the claim stays open")
	f.a.check = func(context.Context) error { return errRail }
	_, err = f.delivery()
	require.ErrorIs(t, err, errRail)
	f.a.check = nil
	// A stored fence: the pre-step retires it as final before any resolve
	// (TestReferralFinalOnOurSideSkipsTheResolver); evidence read with a
	// space prepared earlier still reports the fence to Paymentus.
	ctx, err := f.src.WithBeneficiarySpace(t.Context(), f.show)
	require.NoError(t, err)
	f.lot.Restricted = true
	f.save(t)
	ev, err = f.resolveIn(ctx, string(f.show.SpaceID), f.show.ShowID)
	require.NoError(t, err)
	require.True(t, ev.Funding.Fenced)
}

func TestResolveFunding(t *testing.T) {
	f := newReferralFixture(t)
	ref := cp.ReferralFundingRef{PaymentID: "pi_1", SourceOrderID: "order", InvoiceID: "in_1", PayerUID: "payer", SpaceID: string(f.show.SpaceID), Mode: "live", MerchantID: "acct_1"}
	got, err := f.funding(ref)
	require.NoError(t, err)
	require.Equal(t, "pi_1", got.PaymentID)
	require.False(t, got.Fenced)
	require.Nil(t, got.FullReversal)
	for _, mutate := range []func(*cp.ReferralFundingRef){
		func(r *cp.ReferralFundingRef) { r.PaymentID = "pi_2" }, func(r *cp.ReferralFundingRef) { r.SourceOrderID = "other" },
		func(r *cp.ReferralFundingRef) { r.PayerUID = "other" }, func(r *cp.ReferralFundingRef) { r.Mode = "test" },
		func(r *cp.ReferralFundingRef) { r.MerchantID = "acct_2" },
	} {
		bad := ref
		mutate(&bad)
		_, err = f.funding(bad)
		require.ErrorIs(t, err, s.ErrConflict)
	}
	bad := ref
	bad.InvoiceID = "in_missing"
	_, err = f.funding(bad)
	require.Error(t, err)
	f.a.check = func(context.Context) error { return s.ErrFundingRestricted }
	got, err = f.funding(ref)
	require.NoError(t, err)
	require.True(t, got.Fenced)
}

type fakeClaimer struct {
	calls [][2]string
	err   error
}

func (c *fakeClaimer) Claim(_ context.Context, space, delivery string) (cp.ReferralClaimResult, error) {
	c.calls = append(c.calls, [2]string{space, delivery})
	return cp.ReferralClaimResult{}, c.err
}

// passBeneficiaries leaves ctx as it is, or fails the pre-step with err.
type passBeneficiaries struct{ err error }

func (b *passBeneficiaries) WithBeneficiarySpace(ctx context.Context, _ dal4qnastage.ShowRef) (context.Context, error) {
	return ctx, b.err
}

func TestReferralReporter(t *testing.T) {
	_, err := NewReferralReporter(nil, &passBeneficiaries{})
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = NewReferralReporter(&fakeClaimer{}, nil)
	require.ErrorIs(t, err, s.ErrInvalid)
	claims := &fakeClaimer{}
	pre := &passBeneficiaries{}
	r, err := NewReferralReporter(claims, pre)
	require.NoError(t, err)
	show := dal4qnastage.ShowRef{SpaceID: "spaceabc", ShowID: "unit"}
	require.NoError(t, r.ReportDelivered(t.Context(), show))
	require.Equal(t, [][2]string{{"spaceabc", "unit"}}, claims.calls)
	// Final outcomes retire the show; wrapped sentinels count too.
	for _, final := range []error{ErrNotDelivered, ErrDirectChargeUnreported, ErrNoReferrer, cp.ErrReferralPaymentFenced, cp.ErrReferralWalletFunded,
		cp.ErrReferralPlanNotSupported, cp.ErrReferralAllocationFull, cp.ErrReferralWindowExpired, cp.ErrReferralSelfReferral, cp.ErrReferralClaimConflict, cp.ErrReferralOverAllocated} {
		claims.err = fmt.Errorf("claim: %w", final)
		require.NoError(t, r.ReportDelivered(t.Context(), show), final)
	}
	// The expired window and self-referral still match the general evidence
	// errors, yet are final; a generic evidence error is retried.
	require.ErrorIs(t, cp.ErrReferralWindowExpired, cp.ErrReferralPayoutEvidence)
	require.ErrorIs(t, cp.ErrReferralSelfReferral, cp.ErrReferralEvidenceInvalid)
	for _, retry := range []error{errRail, cp.ErrReferralEvidenceInvalid, cp.ErrReferralPayoutEvidence, cp.ErrReferralEvidenceChanged, cp.ErrReferralClaimInvalid, ErrBeneficiarySpaceUnresolved} {
		claims.err = retry
		require.ErrorIs(t, r.ReportDelivered(t.Context(), show), retry)
	}
	// The pre-step's outcome is classified like the claim's, and a failed
	// pre-step claims nothing.
	claims.err, claims.calls = nil, nil
	pre.err = fmt.Errorf("pre: %w", ErrNoReferrer)
	require.NoError(t, r.ReportDelivered(t.Context(), show))
	pre.err = errRail
	require.ErrorIs(t, r.ReportDelivered(t.Context(), show), errRail)
	require.Empty(t, claims.calls)
}

// paymentusClaimer stands in for the Paymentus referral service's evidence
// read: it resolves the delivery inside its own read transaction with the
// reporter's ctx, as cp.ReferralService.Claim does (twice).
type paymentusClaimer struct {
	f  *referralFixture
	ev []cp.ReferralEvidence
}

func (c *paymentusClaimer) Claim(ctx context.Context, space, delivery string) (cp.ReferralClaimResult, error) {
	for range 2 {
		ev, err := c.f.resolveIn(ctx, space, delivery)
		if err != nil {
			return cp.ReferralClaimResult{}, err
		}
		c.ev = append(c.ev, ev)
	}
	return cp.ReferralClaimResult{Outcome: cp.ReferralClaimRecorded}, nil
}

// TestReferralCarriesBeneficiarySpace: the referral evidence names the
// referrer's Personal Space beside the referrer's UID. The space is resolved
// once, before Paymentus's transactions, and both evidence reads carry it.
func TestReferralCarriesBeneficiarySpace(t *testing.T) {
	f := newReferralFixture(t)
	claims := &paymentusClaimer{f: f}
	r, err := NewReferralReporter(claims, f.src)
	require.NoError(t, err)
	require.NoError(t, r.ReportDelivered(t.Context(), f.show))
	require.Len(t, claims.ev, 2)
	for _, ev := range claims.ev {
		require.Equal(t, "partner", ev.PayeeUID)
		require.Equal(t, partnerSpace, ev.BeneficiarySpaceID)
		require.NotEqual(t, string(f.show.SpaceID), ev.BeneficiarySpaceID)
	}
	require.Equal(t, []string{"partner"}, f.spaces.calls)

	// Evidence read without the pre-step, or for another referrer, never
	// guesses a space: it is retried.
	_, err = f.resolveIn(t.Context(), string(f.show.SpaceID), f.show.ShowID)
	require.ErrorIs(t, err, ErrBeneficiarySpaceUnresolved)
	other := newReferralFixture(t)
	ctx, err := other.src.WithBeneficiarySpace(t.Context(), other.show)
	require.NoError(t, err)
	at := f.lot.PaidAt.Add(-time.Hour)
	c := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: referrerCode("stranger"), ReferrerID: "stranger", At: at, RecordedAt: &at}
	f.refs.rec = referral4invitus.Record{FixedAt: at.Add(time.Minute), Fixed: &c, Candidates: []referral4invitus.Candidate{c}}
	ev, err := f.resolveIn(ctx, string(f.show.SpaceID), f.show.ShowID) // ctx carries partner's space
	require.ErrorIs(t, err, ErrBeneficiarySpaceUnresolved)
	require.Empty(t, ev.BeneficiarySpaceID)

	// A resolver failure or an empty space is retried; nothing is claimed.
	for name, set := range map[string]func(*fakeSpaces){
		"error": func(s *fakeSpaces) { s.err = errRail },
		"empty": func(s *fakeSpaces) { s.spaces = nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newReferralFixture(t)
			set(f.spaces)
			claims := &paymentusClaimer{f: f}
			r, err := NewReferralReporter(claims, f.src)
			require.NoError(t, err)
			require.Error(t, r.ReportDelivered(t.Context(), f.show))
			require.Empty(t, claims.ev)
		})
	}

	// Outcomes with no payee resolve no space.
	for name, set := range map[string]func(*referralFixture){
		"no referrer": func(f *referralFixture) { f.refs.rec = referral4invitus.Record{} },
		"free show": func(f *referralFixture) {
			f.row.PurchaseID = GrantIDPrefix + "FREECODE"
		},
		"wallet funded": func(f *referralFixture) { f.src.cfg.WalletFunded = func(s.Purchase) bool { return true } },
	} {
		t.Run(name, func(t *testing.T) {
			f := newReferralFixture(t)
			set(f)
			f.saveShow(t)
			r, err := NewReferralReporter(&paymentusClaimer{f: f}, f.src)
			require.NoError(t, err)
			_ = r.ReportDelivered(t.Context(), f.show)
			require.Empty(t, f.spaces.calls)
		})
	}
}

// TestReferralFinalOnOurSideSkipsTheResolver: a delivery whose payment is
// already fenced in QnAStage's own record is final before the referrer's space
// is resolved, so a failing resolver cannot keep it retrying and no Personal
// Space is created for a claim Paymentus would refuse.
func TestReferralFinalOnOurSideSkipsTheResolver(t *testing.T) {
	f := newReferralFixture(t)
	f.lot.Restricted = true
	f.save(t)
	f.spaces.err = errRail
	claims := &paymentusClaimer{f: f}
	r, err := NewReferralReporter(claims, f.src)
	require.NoError(t, err)
	require.NoError(t, r.ReportDelivered(t.Context(), f.show))
	require.Empty(t, f.spaces.calls)
	require.Empty(t, claims.ev)
	_, err = f.src.WithBeneficiarySpace(t.Context(), f.show)
	require.ErrorIs(t, err, cp.ErrReferralPaymentFenced)
}

// TestReferrerGoneIsFinal: a resolver "not found" (the referrer's account is
// gone) retires the show; any other resolver failure is retried.
func TestReferrerGoneIsFinal(t *testing.T) {
	f := newReferralFixture(t)
	f.spaces.err = fmt.Errorf("user partner: %w", record.ErrRecordNotFound)
	claims := &paymentusClaimer{f: f}
	r, err := NewReferralReporter(claims, f.src)
	require.NoError(t, err)
	require.NoError(t, r.ReportDelivered(t.Context(), f.show))
	require.Empty(t, claims.ev)
	_, err = f.src.WithBeneficiarySpace(t.Context(), f.show)
	require.ErrorIs(t, err, ErrReferrerGone)
	require.ErrorIs(t, err, record.ErrRecordNotFound)
	f.spaces.err = errRail
	require.ErrorIs(t, r.ReportDelivered(t.Context(), f.show), errRail)
}

// TestBeneficiaryPreStepReadsOnlyTheReferrer: the pre-step needs only the
// referrer's UID; it does not read the funding authority (Paymentus reads it
// twice in the claim itself).
func TestBeneficiaryPreStepReadsOnlyTheReferrer(t *testing.T) {
	f := newReferralFixture(t)
	var checks int
	f.a.check = func(context.Context) error { checks++; return nil }
	_, err := f.src.WithBeneficiarySpace(t.Context(), f.show)
	require.NoError(t, err)
	require.Zero(t, checks)
}

// TestBeneficiarySpaceIsBoundToItsShow: a ctx prepared for one show never
// supplies the space for another, even with the same referrer.
func TestBeneficiarySpaceIsBoundToItsShow(t *testing.T) {
	f := newReferralFixture(t)
	ctx, err := f.src.WithBeneficiarySpace(t.Context(), f.show)
	require.NoError(t, err)
	f.lot.Uses = append(f.lot.Uses, s.Use{ShowID: "unit2", Delivered: true})
	f.save(t)
	other := f.show
	other.ShowID = "unit2"
	require.NoError(t, f.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(other), &f.row))
	}))
	_, err = f.resolveIn(ctx, string(other.SpaceID), other.ShowID)
	require.ErrorIs(t, err, ErrBeneficiarySpaceUnresolved)
	ev, err := f.resolveIn(ctx, string(f.show.SpaceID), f.show.ShowID)
	require.NoError(t, err)
	require.Equal(t, partnerSpace, ev.BeneficiarySpaceID)
}
