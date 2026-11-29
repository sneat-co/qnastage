package purchase4qnastage

import (
	"context"
	"errors"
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

func fixedReferrer(at time.Time) referral4invitus.Record {
	c := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: "CODE1", ReferrerID: "partner", RecordedAt: &at}
	return referral4invitus.Record{FixedAt: at.Add(time.Minute), Fixed: &c}
}

type referralFixture struct {
	*paymentSetup
	src  *ReferralSource
	refs *fakeReferrals
	show dal4qnastage.ShowRef
	row  dbo4qnastage.ShowDbo
	end  time.Time
}

func newReferralFixture(t *testing.T) *referralFixture {
	t.Helper()
	e := newPaymentSetup(t, "pack5")
	refs := &fakeReferrals{rec: fixedReferrer(e.lot.PaidAt.Add(-time.Hour))}
	src, err := e.ReferralSource(ReferralSourceConfig{Mode: "live", MerchantID: "acct_1", Referrals: refs})
	require.NoError(t, err)
	end := e.lot.PaidAt.Add(time.Hour).Add(123 * time.Nanosecond)
	f := &referralFixture{paymentSetup: e, src: src, refs: refs, show: dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(e.lot.Scope.SpaceID), ShowID: "unit"}, end: end}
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
func (f *referralFixture) resolve(space, show string) (ev cp.ReferralEvidence, err error) {
	err = f.db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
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
	ok := ReferralSourceConfig{Mode: "test", MerchantID: "acct_1", Referrals: fakeReferrals{}}
	for _, bad := range []ReferralSourceConfig{{MerchantID: "acct_1", Referrals: fakeReferrals{}}, {Mode: "test", Referrals: fakeReferrals{}}, {Mode: "test", MerchantID: "acct_1"}} {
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
	require.Equal(t, "invitus:qnastage:payer", ev.AttributionID)
	require.Equal(t, "CODE1", ev.Association.CodeID)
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
	ev, err = f.delivery()
	require.NoError(t, err)
	require.True(t, ev.Free, "no fixed referrer: nothing owed")
	f.refs.rec = fixedReferrer(f.lot.PaidAt)
	f.refs.rec.Fixed.RecordedAt = nil
	ev, err = f.delivery()
	require.NoError(t, err)
	require.True(t, ev.Free)
	f.refs.err = errors.New("read")
	_, err = f.delivery()
	require.ErrorContains(t, err, "read")
}

func TestResolveDeliveryPlansWalletAndBrokenUnits(t *testing.T) {
	m := newReferralFixture(t)
	weekly := newPaymentSetup(t, "weekly")
	weekly.lot.Uses = []s.Use{{ShowID: "unit", Delivered: true}}
	weekly.save(t)
	src, err := weekly.ReferralSource(ReferralSourceConfig{Mode: "live", MerchantID: "acct_1", Referrals: m.refs})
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
	f.lot.Restricted = true
	f.save(t)
	ev, err = f.delivery()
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

func TestReferralReporter(t *testing.T) {
	_, err := NewReferralReporter(nil)
	require.ErrorIs(t, err, s.ErrInvalid)
	claims := &fakeClaimer{}
	r, err := NewReferralReporter(claims)
	require.NoError(t, err)
	show := dal4qnastage.ShowRef{SpaceID: "spaceabc", ShowID: "unit"}
	require.NoError(t, r.ReportDelivered(t.Context(), show))
	require.Equal(t, [][2]string{{"spaceabc", "unit"}}, claims.calls)
	for _, benign := range []error{ErrNotDelivered, ErrDirectChargeUnreported, cp.ErrReferralPaymentFenced, cp.ErrReferralWalletFunded, cp.ErrReferralPlanNotSupported} {
		claims.err = benign
		require.NoError(t, r.ReportDelivered(t.Context(), show), benign)
	}
	claims.err = errRail
	require.ErrorIs(t, r.ReportDelivered(t.Context(), show), errRail)
}
