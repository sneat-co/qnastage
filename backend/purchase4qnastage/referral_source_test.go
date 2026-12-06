package purchase4qnastage

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/paymentus/backend/exactlyonce"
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

type fakeSpaces struct {
	spaces map[string]string
	err    error
	calls  []string
}

func (f *fakeSpaces) Resolve(_ context.Context, uid string) (string, error) {
	f.calls = append(f.calls, uid)
	return f.spaces[uid], f.err
}

const partnerSpace = "partnerpersonal"

func testSpaces() *fakeSpaces { return &fakeSpaces{spaces: map[string]string{"partner": partnerSpace}} }

var testIDKey = bytes.Repeat([]byte{7}, referral4invitus.MinIDKeyLength)

func testReferralConfig(store referral4invitus.Store) referral4invitus.Config {
	return referral4invitus.Config{IDKey: testIDKey, Products: []string{ReferralProductID}, Store: store}
}

func referrerCode(referrer string) string {
	return referral4invitus.InviteID(testIDKey, ReferralProductID, referrer)
}

func fixedReferrer(at time.Time) referral4invitus.Record {
	c := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: referrerCode("partner"), ReferrerID: "partner", At: at, RecordedAt: &at}
	return referral4invitus.Record{FixedAt: at.Add(time.Minute), Fixed: &c, Candidates: []referral4invitus.Candidate{c}}
}

type stubActionRunner struct {
	actions []exactlyonce.Action
	err     error
}

func (r *stubActionRunner) RunAction(_ context.Context, a exactlyonce.Action) (exactlyonce.Result, error) {
	r.actions = append(r.actions, a)
	return exactlyonce.Result{}, r.err
}

func TestReferralReporterConfigAndReportDelivered(t *testing.T) {
	e := newPaymentSetup(t, "pack5")
	refs := &fakeReferrals{rec: fixedReferrer(e.lot.PaidAt.Add(-time.Hour))}
	spaces := testSpaces()
	runner := &stubActionRunner{}
	validCfg := ReferralHoldConfig{
		Referrals:      testReferralConfig(refs),
		Spaces:         spaces,
		RateBP:         1000,
		HoldDays:       14,
		DurationMonths: 12,
	}
	for _, bad := range []ReferralHoldConfig{
		{Spaces: spaces, RateBP: 1000, HoldDays: 14},
		{Referrals: testReferralConfig(refs), RateBP: 1000, HoldDays: 14},
		{Referrals: testReferralConfig(refs), Spaces: spaces, RateBP: 0, HoldDays: 14},
		{Referrals: testReferralConfig(refs), Spaces: spaces, RateBP: 10001, HoldDays: 14},
		{Referrals: testReferralConfig(refs), Spaces: spaces, RateBP: 1000, HoldDays: 0},
		{Referrals: testReferralConfig(refs), Spaces: spaces, RateBP: 1000, HoldDays: 14, DurationMonths: -1},
	} {
		_, err := NewReferralReporter(e.Store, bad, runner)
		require.ErrorIs(t, err, s.ErrInvalid)
	}
	_, err := NewReferralReporter(nil, validCfg, runner)
	require.ErrorIs(t, err, s.ErrInvalid)
	_, err = NewReferralReporter(e.Store, validCfg, nil)
	require.ErrorIs(t, err, s.ErrInvalid)

	rep, err := NewReferralReporter(e.Store, validCfg, runner)
	require.NoError(t, err)

	end := e.lot.PaidAt.Add(time.Hour)
	show := dal4qnastage.ShowRef{SpaceID: coretypes.SpaceID(e.lot.Scope.SpaceID), ShowID: "unit"}
	row := dbo4qnastage.ShowDbo{Kind: dbo4qnastage.ShowKind, State: dbo4qnastage.ShowStateEnded, PurchaseID: e.lot.ID, EndedAt: &end}
	saveShow := func() {
		require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), &row))
		}))
	}
	e.lot.Uses = []s.Use{{ShowID: "unit", Delivered: true}}
	e.save(t)
	saveShow()

	// Happy path: resolves beneficiary space outside tx, then runs ActionReferralCommission.
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	require.Len(t, runner.actions, 1)
	require.Equal(t, ActionReferralCommission, runner.actions[0].Type)
	require.Equal(t, partnerSpace, runner.actions[0].Refs["beneficiarySpace"])

	// Free-show grant retires cleanly without calling Spaces or Runner.
	row.PurchaseID = GrantIDPrefix + "free1"
	saveShow()
	runner.actions = nil
	spaces.calls = nil
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	require.Empty(t, runner.actions)
	require.Empty(t, spaces.calls)

	// Direct-charge show (PurchaseID == "") is a final refusal -> retired (returns nil).
	row.PurchaseID = ""
	saveShow()
	require.NoError(t, rep.ReportDelivered(t.Context(), show))

	// Invalid show ref is final -> retired.
	require.NoError(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: "bad/space", ShowID: "unit"}))

	// Missing show is transient (not ErrRefused) -> returned for retry.
	require.Error(t, rep.ReportDelivered(t.Context(), dal4qnastage.ShowRef{SpaceID: show.SpaceID, ShowID: "missing"}))

	// Restore valid show for space/runner error tests.
	row.PurchaseID = e.lot.ID
	saveShow()

	// Referrer gone (record.ErrRecordNotFound) -> final, retired.
	spaces.err = record.ErrRecordNotFound
	require.NoError(t, rep.ReportDelivered(t.Context(), show))

	// Empty beneficiary space -> transient (ErrBeneficiarySpaceUnresolved).
	spaces.err = nil
	spaces.spaces["partner"] = ""
	require.ErrorIs(t, rep.ReportDelivered(t.Context(), show), ErrBeneficiarySpaceUnresolved)

	// Transient space error -> returned for retry.
	spaces.err = errRail
	require.ErrorIs(t, rep.ReportDelivered(t.Context(), show), errRail)

	// Restore space; test runner returning final ErrRefused vs transient error.
	spaces.err = nil
	spaces.spaces["partner"] = partnerSpace
	runner.err = ErrReferralSelf
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	runner.err = errRail
	require.ErrorIs(t, rep.ReportDelivered(t.Context(), show), errRail)
	runner.err = nil

	// Final policy refusals inside readReferralDelivery: not delivered, no referrer,
	// self-referral, expired window, restricted, recurring, wallet-funded, invalid PI.
	row.State = dbo4qnastage.ShowStateLive
	saveShow()
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	row.State = dbo4qnastage.ShowStateEnded
	saveShow()

	e.lot.Uses[0].Delivered = false
	e.save(t)
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	e.lot.Uses[0].Delivered = true
	e.save(t)

	// Missing purchase record is transient (returned for retry).
	row.PurchaseID = "missing_inv"
	saveShow()
	require.Error(t, rep.ReportDelivered(t.Context(), show))
	row.PurchaseID = e.lot.ID
	saveShow()

	// Transient Restricted purchase is NOT permanently refused; terminal DisputeLost IS.
	e.lot.Restricted = true
	e.save(t)
	runner.actions = nil
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	require.Len(t, runner.actions, 1)
	e.lot.DisputeLost = true
	e.save(t)
	runner.actions = nil
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	require.Empty(t, runner.actions)
	e.lot.Restricted = false
	e.lot.DisputeLost = false

	// Invalid PaymentID -> final refusal.
	e.lot.PaymentID = "not_a_pi"
	e.save(t)
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	e.lot.PaymentID = "pi_1"
	e.save(t)

	// Referral store read error -> transient.
	refs.err = errRail
	require.ErrorIs(t, rep.ReportDelivered(t.Context(), show), errRail)
	refs.err = nil

	// No referrer -> final.
	savedRec := refs.rec
	refs.rec = referral4invitus.Record{}
	require.NoError(t, rep.ReportDelivered(t.Context(), show))

	// Self-referral -> final.
	selfAt := e.lot.PaidAt.Add(-time.Hour)
	selfCand := referral4invitus.Candidate{Kind: referral4invitus.CandidateReferral, Code: referrerCode("payer"), ReferrerID: "payer", At: selfAt, RecordedAt: &selfAt}
	refs.rec = referral4invitus.Record{FixedAt: selfAt.Add(time.Minute), Fixed: &selfCand, Candidates: []referral4invitus.Candidate{selfCand}}
	require.NoError(t, rep.ReportDelivered(t.Context(), show))

	// Expired attribution window (> 12 months) -> final.
	oldAt := end.AddDate(-1, 0, -1)
	refs.rec = fixedReferrer(oldAt)
	require.NoError(t, rep.ReportDelivered(t.Context(), show))
	refs.rec = savedRec

	// WalletFunded exclusion -> final.
	wfCfg := validCfg
	wfCfg.WalletFunded = func(s.Purchase) bool { return true }
	wfRep, err := NewReferralReporter(e.Store, wfCfg, runner)
	require.NoError(t, err)
	require.NoError(t, wfRep.ReportDelivered(t.Context(), show))
}
