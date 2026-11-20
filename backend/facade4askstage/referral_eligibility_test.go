package facade4askstage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/sneat-go-core/slugs"
	"github.com/stretchr/testify/require"
)

// eligibilityPort is a Referrals port that asks FirstShowReferralEligibility
// in create_show's transaction, as referral4invitus's fix points do.
type eligibilityPort struct {
	answers []bool
	err     error
}

func (p *eligibilityPort) PrepareFirstShowReferral(ctx context.Context, tx dal.ReadSession, userID string, _ ReferralCodes, _ time.Time) (ReferralWriter, error) {
	ok, err := FirstShowReferralEligibility(ctx, tx, DiscountProductID, userID)
	if err != nil {
		p.err = err
		return nil, err
	}
	p.answers = append(p.answers, ok)
	return nil, nil
}

func TestFirstShowReferralEligibility(t *testing.T) {
	e := planEnv(t)
	ctx := context.Background()
	port := &eligibilityPort{}
	e.f.referrals = port

	// The first ever new show is eligible; the second is not.
	first := e.plan("referral-eligible-001")
	second := e.plan("referral-eligible-002")
	require.Equal(t, []bool{true, false}, port.answers)

	// A creator whose shows were all deleted stays ineligible: the released
	// code keeps its creator.
	for _, c := range e.claims() {
		require.Equal(t, organiser.UserID, c.ClaimedBy)
	}
	for _, p := range []*PlannedShow{first, second} {
		require.NoError(t, e.f.DeleteShow(ctx, organiser, ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}))
	}
	for _, c := range e.claims() {
		require.True(t, c.Tombstoned) // no show is left
	}
	ok, err := inTxEligible(t, e.db, DiscountProductID, organiser.UserID)
	require.NoError(t, err)
	require.False(t, ok)

	// Someone who never created a show is eligible; another product, or no
	// user, never is.
	ok, err = inTxEligible(t, e.db, DiscountProductID, "never_created")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = inTxEligible(t, e.db, "other_product", "never_created")
	require.NoError(t, err)
	require.False(t, ok)
	ok, err = inTxEligible(t, e.db, DiscountProductID, "")
	require.NoError(t, err)
	require.False(t, ok)

	// A failed read is an error, never an eligible answer.
	_, err = inTxEligible(t, &faultyDB{inner: e.db, failAt: 1}, DiscountProductID, "never_created")
	require.ErrorIs(t, err, errFault)
}

func inTxEligible(t *testing.T, db dal.TransactionCoordinator, productID, userID string) (ok bool, err error) {
	t.Helper()
	txErr := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		ok, err = FirstShowReferralEligibility(ctx, tx, productID, userID)
		return nil
	})
	require.NoError(t, txErr)
	return ok, err
}

// The query names slugs' storage by hand (it exports no collection or field
// name): a claim made through slugs, live or released, must be found.
func TestFirstShowReferralEligibilityFollowsSlugsStorage(t *testing.T) {
	e := planEnv(t)
	for i, release := range []bool{false, true} {
		user, code := fmt.Sprintf("creator_%d", i), fmt.Sprintf("bcdfg%d", i+2)
		require.NoError(t, e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if _, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, "space/show", const4askstage.ShowSlugKind, slugs.WithClaimedBy(user)); err != nil {
				return err
			}
			if release {
				return slugs.Release(ctx, tx, showSlugNamespace(), code)
			}
			return nil
		}))
		ok, err := inTxEligible(t, e.db, DiscountProductID, user)
		require.NoError(t, err)
		require.False(t, ok, "a %s claim by %s must make them ineligible", map[bool]string{false: "live", true: "released"}[release], user)
	}
}
