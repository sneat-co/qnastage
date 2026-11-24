package purchase4qnastage

import (
	"strings"
	"testing"
	"time"

	s "github.com/sneat-co/qnastage/backend/showpurchase"
	"github.com/stretchr/testify/require"
)

func TestRenewalNoticeRequiresCommittedReview(t *testing.T) {
	scope := s.Scope{SpaceID: "studio", PayerUserID: "buyer"}
	q := s.RenewalQuote{PurchaseID: "in_original", Plan: "weekly", PeriodStart: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC), CurrentAmountMinor: 3600, AmountMinor: 7600, Currency: "EUR", Revision: strings.Repeat("a", 64), Decision: s.RenewalAwaiting}
	n, err := NewRenewalNotice(scope, q)
	require.NoError(t, err)
	require.Equal(t, "buyer", n.PayerID)
	require.Contains(t, n.Body, "€36.00 to €76.00")
	require.Contains(t, n.Body, "/purchases?billing=1&space=studio#plan-in_original")
	for _, change := range []func(*s.RenewalQuote){
		func(q *s.RenewalQuote) { q.Revision = "bad" }, func(q *s.RenewalQuote) { q.Decision = s.RenewalUnchanged }, func(q *s.RenewalQuote) { q.PurchaseID = "../other" }, func(q *s.RenewalQuote) { q.Currency = "USD" },
	} {
		invalid := q
		change(&invalid)
		_, err = NewRenewalNotice(scope, invalid)
		require.ErrorIs(t, err, s.ErrInvalid)
	}
}
