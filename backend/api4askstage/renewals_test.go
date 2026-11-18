package api4askstage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	s "github.com/sneat-co/askstage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

// The HTTP contract uses the native pricing and consent logic with one
// in-memory paid period and one deterministic audience measurement.
type contractRenewalPeriod struct{ paid s.Purchase }

func (r *contractRenewalPeriod) ReadRenewal(_ context.Context, scope s.Scope, id string) (s.Purchase, error) {
	if r.paid.ID != id || r.paid.Scope != scope {
		return s.Purchase{}, s.ErrConflict
	}
	return r.paid, nil
}
func (r *contractRenewalPeriod) UpdateRenewal(ctx context.Context, scope s.Scope, id string, edit func(*s.Purchase) error) error {
	p, err := r.ReadRenewal(ctx, scope, id)
	if err != nil {
		return err
	}
	if err := edit(&p); err != nil {
		return err
	}
	r.paid = p
	return nil
}

func renewalScenario(t *testing.T) []recorded {
	t.Helper()
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	offer, err := s.SelectOffer("monthly", "1")
	require.NoError(t, err)
	clock := func() time.Time { return start }
	receipt := &contractRenewalPeriod{paid: s.Purchase{
		Settlement: s.Settlement{ID: "in_renewal", OrderID: "order_renewal",
			Scope: s.Scope{SpaceID: string(spaceID), PayerUserID: uidOwner}, Offer: offer,
			Start: start.AddDate(-1, 0, 1), End: start.AddDate(0, 0, 1)},
		Renewing: true, RenewalReference: &s.RenewalReference{Platform: "youtube", ChannelID: "UCaaaaaaaaaaaaaaaaaaaaaa"},
	}}
	o.PurchaseRenewals, err = s.NewRenewals(receipt, testRedemptionReader{now: clock}, clock, time.Hour)
	require.NoError(t, err)
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	body := fmt.Sprintf(`"spaceID":%q,"purchaseID":%q`, spaceID, receipt.paid.ID)
	review := e.must(http.MethodPost, PathReviewShowRenewal, uidOwner, "{"+body+"}")
	var quote s.RenewalQuote
	require.NoError(t, json.Unmarshal(review.Body.Bytes(), &quote))
	require.Equal(t, s.RenewalAwaiting, quote.Decision)
	require.Less(t, quote.AmountMinor, quote.CurrentAmountMinor)
	accept := e.must(http.MethodPost, PathAcceptShowRenewal, uidOwner, fmt.Sprintf(`{%s,"revision":%q}`, body, quote.Revision))
	require.Equal(t, s.RenewalAccepted, receipt.paid.NextRenewal.Decision)
	return []recorded{{PathReviewShowRenewal, review}, {PathAcceptShowRenewal, accept}}
}

type backedReview struct {
	scope        s.Scope
	id, revision string
}

func (r *backedReview) Review(_ context.Context, scope s.Scope, id string) (s.RenewalQuote, error) {
	r.scope = scope
	r.id = id
	return s.RenewalQuote{PurchaseID: id}, nil
}
func (r *backedReview) Accept(ctx context.Context, scope s.Scope, id, revision string) (s.RenewalQuote, error) {
	r.revision = revision
	return r.Review(ctx, scope, id)
}
func TestRenewalRoutesUseSignedOriginalPayer(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = contractPurchases{}
	db := func(context.Context) (dal.DB, error) { return e.db, nil }
	backend := new(backedReview)
	rev := strings.Repeat("a", 64)
	for _, enabled := range []bool{false, true} {
		if enabled {
			o.PurchaseRenewals = backend
		}
		e.api = New(db, o)
		for _, path := range []string{PathReviewShowRenewal, PathAcceptShowRenewal} {
			body := fmt.Sprintf(`{"spaceID":%q,"purchaseID":"in_private"}`, spaceID)
			if path == PathAcceptShowRenewal {
				body = fmt.Sprintf(`{"spaceID":%q,"purchaseID":"in_private","revision":%q}`, spaceID, rev)
			}
			require.Equal(t, 400, e.do(http.MethodPost, path, uidOwner, `{"spaceID":"?"}`).Code)
			require.Equal(t, 400, e.do(http.MethodPost, path, uidOwner, fmt.Sprintf(`{"spaceID":%q}`, spaceID)).Code)
			if !enabled {
				require.Equal(t, 503, e.do(http.MethodPost, path, uidOwner, body).Code)
				continue
			}
			e.must(http.MethodPost, path, uidOwner, body)
			require.Equal(t, string(spaceID), backend.scope.SpaceID)
			require.Equal(t, uidOwner, backend.scope.PayerUserID)
			require.Equal(t, "in_private", backend.id)
		}
	}
	require.Equal(t, rev, backend.revision)
}

type subscriptionsForReview struct{ contractPurchases }

func (subscriptionsForReview) BillingSubscriptions(context.Context, s.Scope) ([]s.BillingSubscription, error) {
	return []s.BillingSubscription{{PurchaseID: "in_current", Renewing: true, RenewalDecision: s.RenewalAwaiting}}, nil
}

type scopedReview struct {
	backedReview
	enrolled bool
}

func (s scopedReview) CanReview(string) bool { return s.enrolled }

func TestSubscriptionReviewAvailabilityFollowsSpaceEnrollment(t *testing.T) {
	e, o := purchaseEnv(t)
	o.ShowPurchases = subscriptionsForReview{}
	for _, tc := range []struct {
		service *scopedReview
		want    string
	}{{nil, "review_unavailable"}, {&scopedReview{}, "review_unavailable"}, {&scopedReview{enrolled: true}, s.RenewalAwaiting}} {
		if tc.service != nil {
			o.PurchaseRenewals = tc.service
		}
		e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
		res := e.must(http.MethodGet, PathShowBillingSubscriptions+"?spaceID="+string(spaceID), uidOwner, "")
		var body struct{ Subscriptions []s.BillingSubscription }
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
		require.Len(t, body.Subscriptions, 1)
		require.Equal(t, tc.want, body.Subscriptions[0].RenewalDecision)
		require.True(t, body.Subscriptions[0].Renewing)
	}
}
